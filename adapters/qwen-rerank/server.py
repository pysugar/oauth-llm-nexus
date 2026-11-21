"""Serve a documents-based reranker from the existing pn51 Qwen GGUF."""

import hashlib
import json
import logging
import math
import os
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

import llama_cpp


DEFAULT_MODEL = "dengcao/Qwen3-Reranker-4B:Q4_K_M"
SMALL_MODEL = "dengcao/Qwen3-Reranker-0.6B:Q8_0"
REBUILT_MODEL = "nexus/Qwen3-Reranker-0.6B:rebuilt-q8_0"
WEIGHTS = {
    DEFAULT_MODEL: ("/models/model.gguf", "143cbc3a4b2ebbd0b4022931c22a257c1c501cf20eeae0e65b1131183506ce65"),
    SMALL_MODEL: ("/models/0.6b.gguf", "ad693e485b0b193e1fa84c92c1fc195c05958d7b836fcb201c3828a31a3eb8ea"),
    REBUILT_MODEL: ("/models/qwen3-0.6b-q8_0.gguf", "4769cfdfc3abc9c6bcbc8aa8a96c654a017a75252d6bf1b2e37062affbddff7a"),
}
SYSTEM = (
    '<|im_start|>system\nJudge whether the Document meets the requirements based on the Query '
    'and the Instruct provided. Note that the answer can only be "yes" or "no".'
    '<|im_end|>\n<|im_start|>user\n'
)
INSTRUCTION = "<Instruct>: Given a web search query, retrieve relevant passages that answer the query\n"
SUFFIX = "<|im_end|>\n<|im_start|>assistant\n<think>\n\n</think>\n\n"
MAX_BODY = 1024 * 1024
MAX_DOCUMENTS = 32


class RequestError(Exception):
    def __init__(self, status, message):
        super().__init__(message)
        self.status = status


def verify_relevance(ranker):
    documents = ["太阳是一颗恒星。", "巴黎是法国的首都。"]
    for order in (documents, documents[::-1]):
        rows = ranker.rank("法国的首都是哪里？", order, 2, False)["results"]
        if rows[0]["index"] != order.index(documents[1]) or rows[0]["relevance_score"] <= rows[1]["relevance_score"]:
            raise ValueError("GGUF failed the Chinese relevance and order check")


class Reranker:
    def __init__(self, model, path, digest):
        self.model = model
        with open(path, "rb") as weights:
            if hashlib.file_digest(weights, "sha256").hexdigest() != digest:
                raise RuntimeError(f"GGUF digest does not match {model}")
        threads = int(os.environ.get("CPU_THREADS", "8"))
        self.rank_head = model == REBUILT_MODEL
        pooling = llama_cpp.LLAMA_POOLING_TYPE_RANK if self.rank_head else llama_cpp.LLAMA_POOLING_TYPE_UNSPECIFIED
        self.llm = llama_cpp.Llama(model_path=path, n_ctx=4096, n_batch=256, n_threads=threads,
                                   n_threads_batch=threads, n_gpu_layers=0, verbose=False,
                                   embedding=self.rank_head, pooling_type=pooling)
        if self.rank_head:
            labels = [llama_cpp.llama_model_cls_label(self.llm.model, i)
                      for i in range(llama_cpp.llama_model_n_cls_out(self.llm.model))]
            if labels != [b"yes", b"no"]:
                raise ValueError("Expected the Qwen yes/no classifier head")
        self.prefix = self.tokens(SYSTEM, special=True)
        self.suffix = self.tokens(SUFFIX, special=True)
        self.yes, = self.tokens("yes")
        self.no, = self.tokens("no")
        self.lock = threading.Lock()

    def tokens(self, value, special=False):
        return self.llm.tokenize(value.encode("utf-8"), add_bos=False, special=special)

    def score(self, tokens):
        if self.rank_head:
            self.llm.reset()
            self.llm.eval(self.prefix + tokens)
            probabilities = llama_cpp.llama_get_embeddings_seq(self.llm.ctx, 0)
            if not probabilities:
                raise RuntimeError("Missing Qwen classifier output")
            yes, no = probabilities[:2]
            if not (0 <= yes <= 1 and 0 <= no <= 1 and math.isclose(yes + no, 1, abs_tol=1e-5)):
                raise RuntimeError("Invalid Qwen classifier probabilities")
            return yes
        # Use identical batch boundaries for a document in every input position.
        self.llm.n_tokens = len(self.prefix)
        self.llm.eval(tokens)
        logits = llama_cpp.llama_get_logits_ith(self.llm.ctx, -1)
        delta = float(logits[self.yes]) - float(logits[self.no])
        if not math.isfinite(delta):
            raise RuntimeError("Non-finite model logits")
        exp = math.exp(-abs(delta))
        return (1.0 if delta >= 0 else exp) / (1.0 + exp)

    def rank(self, query, documents, top_n, include_docs):
        if not self.lock.acquire(blocking=False):
            raise RequestError(503, "Local reranker is busy")
        try:
            if not self.rank_head:
                self.llm.reset()
                self.llm.eval(self.prefix)
            ranked = []
            count = 0
            for index, doc in enumerate(documents):
                body = INSTRUCTION + "<Query>: " + query + "\n<Document>: " + doc
                tokens = self.tokens(body) + self.suffix
                token_count = len(self.prefix) + len(tokens)
                if token_count > self.llm.n_ctx():
                    raise RequestError(413, "Query and document exceed the model context")
                row = {"index": index, "relevance_score": self.score(tokens)}
                if include_docs:
                    row["document"] = {"text": doc}
                ranked.append(row)
                count += token_count
            ranked.sort(key=lambda row: -row["relevance_score"])
            return {"model": self.model, "results": ranked[:top_n], "usage": {"total_tokens": count}}
        finally:
            self.lock.release()


def inputs(data, models, rejected):
    if not isinstance(data, dict):
        raise RequestError(400, "Expected a JSON object")
    model = data.get("model")
    if isinstance(model, str) and model in rejected:
        raise RequestError(422, rejected[model])
    if not isinstance(model, str) or model not in models:
        raise RequestError(404, "Unknown rerank model")
    query, docs = data.get("query"), data.get("documents")
    if not isinstance(query, str) or not query.strip() or not isinstance(docs, list) or not 1 <= len(docs) <= MAX_DOCUMENTS:
        raise RequestError(400, "Provide a query and 1 to 32 documents")
    docs = [item.get("text") if isinstance(item, dict) else item for item in docs]
    if any(not isinstance(doc, str) or not doc.strip() for doc in docs):
        raise RequestError(400, "Each document must have non-empty text")
    top = data.get("top_n", data.get("top_k", len(docs)))
    if type(top) is not int or top < 1 or ("top_k" in data and data["top_k"] != top):
        raise RequestError(400, "Invalid top_n or top_k")
    include = data.get("return_documents", False)
    if type(include) is not bool:
        raise RequestError(400, "return_documents must be a boolean")
    return models[model], (query, docs, top, include)


class Handler(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def respond(self, status, payload):
        raw = json.dumps(payload, allow_nan=False).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(raw)))
        self.end_headers()
        self.wfile.write(raw)

    def do_GET(self):
        if self.path == "/healthz":
            self.respond(200, {"model": DEFAULT_MODEL, "weights_sha256": WEIGHTS[DEFAULT_MODEL][1],
                               "models": {model: WEIGHTS[model][1] for model in self.server.models},
                               "rejected_models": self.server.rejected})
        else:
            self.respond(404, {"error": "Unknown path"})

    def do_POST(self):
        try:
            if self.path != "/v1/rerank":
                raise RequestError(404, "Unknown path")
            length = int(self.headers.get("Content-Length", "0"))
            if not 0 < length <= MAX_BODY:
                raise RequestError(413, "Invalid request size")
            self.connection.settimeout(15)
            request = json.loads(self.rfile.read(length))
            model, args = inputs(request, self.server.models, self.server.rejected)
            result = model.rank(*args)
        except RequestError as exc:
            self.respond(exc.status, {"error": str(exc)})
        except (ValueError, TimeoutError):
            self.respond(400, {"error": "Invalid request"})
        except Exception:
            logging.exception("Local rerank evaluation failed")
            self.respond(500, {"error": "Local rerank evaluation failed"})
        else:
            self.respond(200, result)


def load_models():
    models, rejected = {}, {}
    for name, (path, digest) in WEIGHTS.items():
        if name != DEFAULT_MODEL and not os.path.exists(path):
            continue
        try:
            ranker = Reranker(name, path, digest)
            verify_relevance(ranker)
        except (OSError, ValueError, RuntimeError) as exc:
            if name == DEFAULT_MODEL:
                raise
            logging.warning("Rejected %s: %s", name, exc)
            rejected[name] = "The installed GGUF failed reranker validation"
            continue
        models[name] = ranker
    return models, rejected


if __name__ == "__main__":
    server = ThreadingHTTPServer(("0.0.0.0", 8187), Handler)
    server.models, server.rejected = load_models()
    server.serve_forever()
