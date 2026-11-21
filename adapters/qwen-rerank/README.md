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

网关需运行包含 `NEXUS_<PROVIDER>_RERANK_URL` 支持的构建。管理后台选 Ollama 的完整 4B 模型名运行重排专项，通过后将 `pkm-rerank-4b` 固定到该成员。适配器接受 `query`、1–32 个 `documents` 和可选 `top_n`，默认返回全排列。每对问题与段落的上限是包含模板在内的 4096 tokens，超限返回 HTTP 413，同一时间已有推理则返回 HTTP 503。

### 原有社区版 0.6B 权重

可在上述 Compose 文件后叠加 `-f docker-compose.rerank-small.yml`，并把 `OLLAMA_RERANK_SMALL_GGUF` 指向 `ollama show --modelfile 'dengcao/Qwen3-Reranker-0.6B:Q8_0'` 给出的现有文件。启动时按完整模型名分别核验 SHA-256、中文相关性和换序。内部 `GET /healthz` 的 `models` 列出可用模型，`rejected_models` 给出未通过检查的模型。请求被拒模型返回 HTTP 422；未挂载或未知模型返回 HTTP 404。

2026-11-21 在 pn51 对同一问题“法国的首都是哪里？”验证了两段原文。4B 对“巴黎是法国的首都。”打分 0.998703，对“太阳是一颗恒星。”打分 0.000013，两种输入顺序均把巴黎排第一。0.6B 的已装 GGUF（SHA-256 `ad693e485b0b193e1fa84c92c1fc195c05958d7b836fcb201c3828a31a3eb8ea`）对两段均返回 0.5。按官方模板独立计算，两段的 yes/no logits 均为 0，该文件的整个 `token_embd.weight` 张量为零。此结果针对这一个文件。[Qwen 0.6B 官方模型卡](https://huggingface.co/Qwen/Qwen3-Reranker-0.6B)

### 从 Qwen 官方 0.6B 重建 Q8_0

使用 [Qwen 模型仓库的固定版本](https://huggingface.co/Qwen/Qwen3-Reranker-0.6B/tree/e61197ed45024b0ed8a2d74b80b4d909f1255473) 和 [llama.cpp v1.0.0 转换器](https://github.com/ggml-org/llama.cpp/tree/b1b770d90d94cad9e9ea5b993bdbc383a522fb28)。保留源目录的 README、分词器和配置。转换器会识别重排架构，从共享词嵌入提取 `yes` 和 `no` 两行，写入 `cls.output.weight`。适配器读取 RANK 分类头已经归一化的 `yes` 概率。

```sh
shasum -a 256 Qwen3-Reranker-0.6B/model.safetensors
uv run --no-project /opt/local/.venv/bin/python llama.cpp/convert_hf_to_gguf.py \
  Qwen3-Reranker-0.6B --outtype q8_0 --outfile Qwen3-Reranker-0.6B-Q8_0.gguf
shasum -a 256 Qwen3-Reranker-0.6B-Q8_0.gguf
```

| 核对项 | 此次构建 |
| --- | --- |
| 官方 safetensors SHA-256 | `27cd75a405b9c1b46b59abfd88aaa209e6fed2a1972cde9b70e7659537c5e65b` |
| Q8_0 GGUF SHA-256 | `4769cfdfc3abc9c6bcbc8aa8a96c654a017a75252d6bf1b2e37062affbddff7a` |
| 大小、分类输出 | 639150080 字节，按 `yes`、`no` 排列 |

pn51 的中文换序专项中，两种输入顺序下巴黎均得 0.998607，太阳均得 0.000023。`top_n=1` 和 `2` 都返回了正确的原始序号。原始 safetensors 在官方 Transformers 评分流程中分别给出 0.998497 和 0.000019。

在 Ollama 把该 GGUF 导入为 `nexus/Qwen3-Reranker-0.6B:rebuilt-q8_0`。在重排 Compose 配置后叠加 `-f docker-compose.rerank-qwen06.yml`，令 `QWEN_RERANK_REBUILT_GGUF` 指向已校验的文件。用 `check.py` 和新模型的完整名称做中文换序验收。将默认公共名 `pkm-rerank` 和显式公共名 `pkm-rerank-0.6b` 都固定到该模型。需要 4B 时使用 `pkm-rerank-4b`。
