"""Check relevance, original indices, top_n and order invariance with public examples."""

import json
import math
import sys
from urllib.request import ProxyHandler, Request, build_opener


def check(url, model):
    http = build_opener(ProxyHandler({}))
    docs = ["太阳是一颗恒星。", "巴黎是法国的首都。"]
    observations = []
    by_text = {}
    for order in (docs, docs[::-1]):
        expected = order.index(docs[1])
        for top in (2, 1):
            body = {"model": model, "query": "法国的首都是哪里？", "documents": order, "top_n": top}
            req = Request(url, json.dumps(body).encode(), {"Content-Type": "application/json"})
            with http.open(req, timeout=90) as response:
                reply = json.load(response)
                assert reply["model"] == model, reply["model"]
                rows = reply["results"]
            assert [row["index"] for row in rows] == [expected, 1 - expected][:top], (expected, top, rows)
            for row in rows:
                score = row["relevance_score"]
                assert type(row["index"]) is int and type(score) in (int, float) and math.isfinite(score) and 0 <= score <= 1
                text = order[row["index"]]
                baseline = by_text.setdefault(text, score)
                assert math.isclose(baseline, score, rel_tol=1e-4, abs_tol=1e-6), (expected, row["index"], baseline, score)
            assert top == 1 or rows[0]["relevance_score"] > rows[1]["relevance_score"]
            observations.append({"relevant_index": expected, "top_n": top, "results": rows})
    print(json.dumps(observations))


if __name__ == "__main__":
    check(*sys.argv[1:])
