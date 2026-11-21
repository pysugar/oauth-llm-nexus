"""Serve a documents-based reranker from the existing pn51 Qwen GGUF."""

import hashlib
import json
import logging
import math
import os
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

import llama_cpp


MODEL = "dengcao/Qwen3-Reranker-4B:Q4_K_M"
WEIGHTS = "143cbc3a4b2ebbd0b4022931c22a257c1c501cf20eeae0e65b1131183506ce65"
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


class Reranker:
    def __init__(self, path):
        with open(path, "rb") as weights:
            if hashlib.file_digest(weights, "sha256").hexdigest() != WEIGHTS:
                raise RuntimeError("GGUF digest does not match the configured 4B model")
        threads = int(os.environ.get("CPU_THREADS", "8"))
        self.llm = llama_cpp.Llama(model_path=path, n_ctx=4096, n_batch=256, n_threads=threads,
                                   n_threads_batch=threads, n_gpu_layers=0, verbose=False)
        self.prefix = self.tokens(SYSTEM, special=True)
        self.suffix = self.tokens(SUFFIX, special=True)
        self.yes, = self.tokens("yes")
        self.no, = self.tokens("no")
        self.lock = threading.Lock()

    def tokens(self, value, special=False):
        return self.llm.tokenize(value.encode("utf-8"), add_bos=False, special=special)

    def rank(self, query, documents, top_n, include_docs):
        if not self.lock.acquire(blocking=False):
            raise RequestError(503, "Local reranker is busy")
        try:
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
                # Use identical batch boundaries for a document in every input position.
                self.llm.n_tokens = len(self.prefix)
                self.llm.eval(tokens)
                logits = llama_cpp.llama_get_logits_ith(self.llm.ctx, -1)
                delta = float(logits[self.yes]) - float(logits[self.no])
                if not math.isfinite(delta):
                    raise RuntimeError("Non-finite model logits")
                exp = math.exp(-abs(delta))
                score = (1.0 if delta >= 0 else exp) / (1.0 + exp)
                row = {"index": index, "relevance_score": score}
                if include_docs:
                    row["document"] = {"text": doc}
                ranked.append(row)
                count += token_count
            ranked.sort(key=lambda row: -row["relevance_score"])
            return {"model": MODEL, "results": ranked[:top_n], "usage": {"total_tokens": count}}
        finally:
            self.lock.release()


def inputs(data):
    if not isinstance(data, dict):
        raise RequestError(400, "Expected a JSON object")
    if data.get("model") != MODEL:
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
    return query, docs, top, include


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
            self.respond(200, {"model": MODEL, "weights_sha256": WEIGHTS})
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
            result = self.server.reranker.rank(*inputs(request))
        except RequestError as exc:
            self.respond(exc.status, {"error": str(exc)})
        except (ValueError, TimeoutError):
            self.respond(400, {"error": "Invalid request"})
        except Exception:
            logging.exception("Local rerank evaluation failed")
            self.respond(500, {"error": "Local rerank evaluation failed"})
        else:
            self.respond(200, result)


if __name__ == "__main__":
    model = Reranker("/models/model.gguf")
    server = ThreadingHTTPServer(("0.0.0.0", 8187), Handler)
    server.reranker = model
    server.serve_forever()
