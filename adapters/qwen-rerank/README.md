# Ollama 本地 Qwen3 重排

该服务在 Linux amd64 CPU 上读取 `dengcao/Qwen3-Reranker-4B:Q4_K_M` 的现有 GGUF。启动时校验权重 SHA-256，每个请求按 Qwen 模型卡拼接问题和段落，用最后一个位置的 `yes`、`no` 两个 logits 计算二分类 softmax。相关性分数降序排列，同分时保留输入顺序，`index` 从 0 起始。[Qwen 模型卡](https://huggingface.co/Qwen/Qwen3-Reranker-4B)

截至 2026-11-21，Ollama 官方稳定版 v0.40.17 的路由包含生成和向量接口，未注册 `/v1/rerank`。生成 API 提供 `top_logprobs`。pn51 的 0.20.2 对公开正反样例均未同时返回这两个 token，原生重排地址返回 404。Magpie 在检索入口透传后端的重排协议。Nexus 同样保留客户端的 `POST /v1/rerank`，通过可选的 `NEXUS_OLLAMA_RERANK_URL` 把这项操作交给本地推理服务。Ollama 继续负责模型发现、聊天和向量。[Ollama 稳定版路由](https://github.com/ollama/ollama/blob/v0.40.17/server/routes.go) · [生成 API](https://docs.ollama.com/api/generate) · [Magpie 检索处理](https://github.com/yetone/magpie/blob/f0b58041df3c5031b42c788429288cf95b6c4e11/internal/gateway/embeddings.go)

在 Gateway 部署目录运行以下命令。`OLLAMA_RERANK_GGUF` 应指向 `ollama show --modelfile` 输出的 `FROM` 本地文件。Compose 只读挂载这一文件，服务通过专用内部 Docker 网络接收请求。部署使用 HTTP 代理时，在现有 `NO_PROXY` 名单中追加 `ollama-rerank`，让请求直达内部服务。

```sh
export OLLAMA_RERANK_GGUF="$(ollama show --modelfile 'dengcao/Qwen3-Reranker-4B:Q4_K_M' | awk '/^FROM / {print $2; exit}')"
docker compose -f docker-compose.yml -f docker-compose.rerank.yml up -d --build ollama-rerank
docker compose -f docker-compose.yml -f docker-compose.rerank.yml exec -T ollama-rerank \
  python check.py http://127.0.0.1:8187/v1/rerank 'dengcao/Qwen3-Reranker-4B:Q4_K_M'
docker compose -f docker-compose.yml -f docker-compose.rerank.yml up -d nexus
```

网关需运行包含 `NEXUS_<PROVIDER>_RERANK_URL` 支持的构建。管理后台选 Ollama 的完整 4B 模型名运行重排专项，通过后将 `pkm-rerank` 固定到该成员。适配器接受 `query`、1–32 个 `documents` 和可选 `top_n`，默认返回全排列。每对问题与段落的上限是包含模板在内的 4096 tokens，超限返回 HTTP 413，同一时间已有推理则返回 HTTP 503。
