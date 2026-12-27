# OAuth-LLM-Nexus

[![Release](https://img.shields.io/github/v/release/pysugar/oauth-llm-nexus)](https://github.com/pysugar/oauth-llm-nexus/releases)
[![Go](https://img.shields.io/badge/Go-1.24+-00ADD8?logo=go)](https://go.dev)
[![License](https://img.shields.io/badge/license-Sustainable%20Use-green.svg)](LICENSE)

**OAuth-LLM-Nexus** 管理已注册的模型 API 后端，统一提供 OpenAI Chat Completions、OpenAI Responses、Anthropic Messages 和 Gemini 四种协议。服务端配置上游 API Key 或自托管后端，客户端使用单独的 Nexus 密钥。

## ✨ 特性

-   **多协议支持**：
    -   **OpenAI 兼容**：`/v1/chat/completions`、`/v1/responses`（支持 Cursor、Open WebUI 等）
    -   **Anthropic 兼容**：`/anthropic/v1/messages`、`/v1/messages`（支持 Claude Code、Aider 等）
    -   **Gemini API 统一前端 / 透明代理**：`/v1beta/models/*`（支持原样透传或跨后端协议转换）
    -   **Vertex AI 透明代理**：`/v1/publishers/google/models/*`（服务端注入 Vertex key）
-   **多后端 API 聚合与运行时切换**：将 **OpenAI**、**OpenRouter**、**NVIDIA NIM**、**AMD Radeon Token Factory**、**Ollama**、**DeepSeek API** 与 **Google Gemini API** 统一接入 4 种客户端协议（`config/providers.yaml`），支持多 Key 轮询、指数冷却、有序故障转移 / 固定策略，以及通过 Dashboard 与 Admin API 实时切换后端（详见 [设计文档](docs/design_proposals/api-aggregation-gateway.md)）。
-   **统一检索接口**：`/v1/embeddings`（OpenAI 兼容后端直通、Gemini 自动翻译、`input_type` 检索提示）与 `/v1/rerank`（Cohere / Jina / Voyage 请求体），与聊天共用路由与故障转移；内置 Voyage AI 预设。
-   **用量、成本与花费上限**：持久化用量账本，按 [models.dev](https://models.dev)（或自定义价格）计算成本；`/ui`「总览」列出需要处理的问题，「请求与用量」页可查看用量、成本和每个请求的完整经过；支持按客户端 key、上游 key 设置每日/每月美元或 token 上限。
-   **可靠流式**：首个内容到达前先缓冲（期间发送协议正确的保活），空回复、截断、迟迟不出首字的上游都会自动故障转移；已提交后的截断以流内错误告知，不再伪造完成；可按 provider 设置 `first_token_timeout`。
-   **更聪明的路由**：`failover`、`pinned`、`rotate`、`usage`（最少使用）、`fastest` 五种策略；会话粘住持有提示缓存的后端；带图请求优先视觉模型；翻译到 Claude 的请求自动打提示缓存标记。
-   **隐私脱敏**（可选开启）：请求离开网关前把提示中的密钥与个人信息替换为占位符，回复中自动还原（含流式工具调用参数）；无法脱敏时直接拒绝发送。另支持声明式请求改写（`extra_body`、按模型追加系统提示）。
-   **按应用发放的客户端 Key**：带 provider / 模型白名单的命名 key（例如让笔记 App 只能访问本地或可信后端）。
-   **智能模型映射**：通过 Dashboard 配置客户端模型名到后端模型的路由。
-   **控制台**　在 `/ui` 管理后端、路由、用量和客户端密钥。
-   **请求监控**：实时请求监控，包含详细日志、延迟追踪和错误分析。
-   **安全性**：API Key 认证保护客户端访问。
-   **Homebrew 支持**：通过 `brew tap` 轻松安装，支持服务管理。

[客户端接入指南](docs/client-integration.md) · [Claude Code](docs/client-integration.md#claude-code) · [Codex](docs/client-integration.md#codex) · [Antigravity CLI](docs/client-integration.md#agy) · [OpenCode](docs/client-integration.md#opencode) · [OpenClaw](docs/client-integration.md#openclaw) · [English](README.md)

## 🖼️ 界面预览

### 请求监控
**实时请求历史与隐私脱敏**
![Monitor 演示](docs/monitor_fluent.webp)

> **🔒 隐私保护**：所有敏感信息（邮箱和 API Key）**默认脱敏显示**。鼠标悬停可查看完整内容。

## 🚀 安装

### 方式一：Homebrew (macOS/Linux)

```bash
# 添加 tap
brew tap pysugar/tap

# 安装
brew install oauth-llm-nexus

# 启动服务
brew services start oauth-llm-nexus
```

### 方式二：下载预编译二进制

从 [Releases](https://github.com/pysugar/oauth-llm-nexus/releases) 下载适合你平台的最新版本。

```bash
# macOS Apple Silicon
curl -LO https://github.com/pysugar/oauth-llm-nexus/releases/latest/download/nexus-darwin-arm64
chmod +x nexus-darwin-arm64
./nexus-darwin-arm64
```

### 方式三：从源码构建

```bash
git clone https://github.com/pysugar/oauth-llm-nexus.git
cd oauth-llm-nexus

# 使用 Make 构建 (自动注入版本号)
make build

# 或者手动构建
# go build -ldflags "-X github.com/pysugar/oauth-llm-nexus/internal/version.Version=dev" -o nexus ./cmd/nexus

./nexus
```

### 方式四：Docker

```bash
# 从 GitHub Container Registry 拉取
docker pull ghcr.io/pysugar/oauth-llm-nexus:latest

# 运行（先创建目录以确保权限正确）
mkdir -p ~/.oauth-llm-nexus
docker run -d \
  --name oauth-llm-nexus \
  -p 8086:8080 \
  -v ~/.oauth-llm-nexus:/home/nexus \
  ghcr.io/pysugar/oauth-llm-nexus:latest

# 或使用 Docker Compose
curl -O https://raw.githubusercontent.com/pysugar/oauth-llm-nexus/main/docker-compose.yml
docker-compose up -d
```

## ⚙️ 快速开始

直接运行二进制文件即可，大多数用户无需任何配置：

```bash
./nexus
```

服务器默认在 `127.0.0.1:8080` 启动。访问 `http://localhost:8080` 打开仪表盘。

在 Gateway 的「后端与模型 → OpenAI → 模型默认参数」可以分别设置 Luna、Terra、Sol 和 Astra。初始值依次为 `xhigh`、`medium`、`high`、`xhigh`。设置按实际绑定的 OpenAI 模型家族匹配，别名和原生模型名共用，保存后即刻生效并在重启后保留。客户端明确指定的强度优先。选择「上游默认」可交给 OpenAI 决定。管理员也可读取 `GET /api/gateway/reasoning-defaults`，或向 `PUT /api/gateway/reasoning-defaults/terra` 提交 `{"effort":"high"}`。

### 环境变量

| 变量 | 默认值 | 说明 |
|:---------|:--------|:------------|
| `PORT` | `8080` (开发) / `8086` (发布) | 服务端口 |
| `HOST` | `127.0.0.1` | 绑定地址。设置为 `0.0.0.0` 可供局域网访问 |
| `NEXUS_MODE` | - | 设置为 `release` 启用生产模式（默认端口改为 8086） |
| `NEXUS_ADMIN_PASSWORD` | - | 可选密码，用于保护 Dashboard 和 API 端点 |
| `NEXUS_VERBOSE` | - | 设置为 `1` 或 `true` 启用详细的请求/响应日志 |
| `NEXUS_ADMIN_HOSTS` | - | 允许访问 `/ui`、`/api` 的额外主机名（逗号分隔，支持 `*.后缀`）；回环名与 IP 地址始终允许（防 DNS rebinding） |
| `NEXUS_CORS_ORIGINS` | - | 为 `/v1`、`/v1beta`、`/anthropic` 开启 CORS（如 `http://localhost:*,tauri://localhost`） |
| `NEXUS_MASKING` | 关闭 | 设为 `on` 后在请求离开网关前脱敏密钥与个人信息（也可用 `PUT /api/gateway/masking`） |
| `NEXUS_USAGE_RETENTION_DAYS` | `90` | 用量账本保留天数（`0` 为永久） |
| `NEXUS_REQUEST_LOGGING` | 开启 | 请求日志（每个请求的经过和报文，存于 `request_logs`）的默认状态，`off` 为默认关闭；控制台里的开关会保存，重启后以它为准 |
| `NEXUS_REQUEST_LOG_RETENTION_DAYS` | `7` | 请求日志保留天数，启动时及每 6 小时删除更早的记录（`0` 为永久） |
| `NEXUS_CATALOG_SYNC_WAIT` | `3s` | 推理请求等待模型发现的时限，设为 `0` 时路由只读现有快照 |
| `NEXUS_MODELS_DEV` / `NEXUS_MODELS_DEV_URL` | 开启 / `https://models.dev/api.json` | 模型价格与上下文窗口数据源（`off` 关闭联网） |
| `NEXUS_<ID>_FIRST_TOKEN_TIMEOUT` | - | 上游迟迟不出首个 token 时故障转移（如 `20s`） |
| `NEXUS_<ID>_CACHE_TTL` | - | 设为 `1h` 时为翻译到 Claude 的请求使用一小时提示缓存 |
| `NEXUS_ANTHROPIC_ADAPTIVE_MODELS` | - | 额外指定只接受 adaptive thinking 的模型前缀 |
| `NEXUS_VERTEX_API_KEY` | — | 显式注册 `vertex` 后端后使用。发布者路径需要配置 `preset: gemini` 和 `endpoints.gemini: https://aiplatform.googleapis.com/v1/publishers/google`。 |
| `NEXUS_GEMINI_API_KEYS` | - | 逗号分隔的多 key 列表，Gemini API 代理支持 429 自动切换 |
| `NEXUS_GEMINI_API_KEY` | - | Gemini API 透明代理单 key（`/v1beta/models/*`） |
| `GEMINI_API_KEY` | — | 官方 Gemini API Key，注册表会合并并去重各环境变量中的密钥。 |
| `NEXUS_GEMINI_BASE_URL` | `https://generativelanguage.googleapis.com/v1beta` | Gemini API 上游基地址覆盖 |
| `NEXUS_GEMINI_TIMEOUT` | `3m` | Gemini API 透明代理上游超时 |

模型目录在后台刷新。推理未找到模型且允许的后端仍在加载首份快照时，网关返回 HTTP 503 `model_catalog_unavailable` 和 `Retry-After: 2`。模型列表接口首次加载最多等 5 秒。返回部分列表时会带 `Cache-Control: no-store` 和 `X-Nexus-Catalog-Incomplete`，后者列出仍在加载的后端 ID。若所有可发现的后端仍在加载且没有模型可返回，列表接口同样返回 503。

**示例：带密码保护的局域网共享**
```bash
export HOST=0.0.0.0
export PORT=8086
export NEXUS_ADMIN_PASSWORD=mysecret
./nexus
# 现在可以从局域网其他设备访问，需要密码验证
```

**示例：启用详细日志进行调试**
```bash
NEXUS_VERBOSE=1 ./nexus
# 日志将包含完整的请求体和 API 响应内容
```

### 🔐 仪表盘安全

当设置了 `NEXUS_ADMIN_PASSWORD` 时，Dashboard 和 `/api/*` 端点会启用 HTTP Basic 认证：

- **用户名**：任意值（如 `admin`、你的邮箱，或留空）
- **密码**：`NEXUS_ADMIN_PASSWORD` 的值

如果未设置，Dashboard 可以无需认证直接访问（本地开发默认行为）。

### 无头服务与 Docker 配置

将上游密钥传入服务进程的环境。可以用 `NEXUS_PROVIDERS_FILE` 指定注册清单，`providers: []` 会启动一个没有后端的控制台。自定义主清单如需合并另一份兼容 API 配置，可显式设置 `NEXUS_OPENAI_COMPAT_PROVIDERS_FILE`。

## 📖 使用方法

打开 `/ui`，在「模型与后端」为目标后端配置上游 API Key。需要稳定名称时，在「路由」定义对话别名。

「模型与后端」（`/ui#models`）一个模型一行，最近 7 天用得多的排在前面。带日期的快照和不能对话的模型默认隐藏，勾选后显示。点左侧的后端可管理密钥和设置。行菜单可以做体检、看请求、取别名、从聊天目录隐藏和改标签。标签按后端和原始模型 ID 保存在 SQLite，除 `chat-hidden` 外不影响路由。

### 多家后端提供同一个模型

两家以上后端都列出同一个对话或向量模型时，Nexus 把它当成一个模型，只有一个名字和一份路由配置。`glm-5.3-flash`、`z-ai/glm-5.3-flash`、`glm-5.3-flash:cloud` 都按同一个选择走，`GET /v1/models` 里只列一次。展开这一行可以比较各家的价格、上下文、近期失败、耗时和体检结果，并把每家设为「使用中」「备用」或「停用」。

- 没选过时由 Nexus 自动排序。修改后从下一个请求起生效，只有正在进行的工具调用留在原后端。
- 向量模型只走一家，失败时也不换后端，因为不同后端算出的向量可能对不上。换后端后要重建索引。
- 某个请求要强制走某一家时，带上 `X-Nexus-Provider`，或把模型写成 `<后端>/<模型>`。

在「试用」（`/ui#tester`）选择一个对话模型，点「测四种协议」，即可用同一条消息依次对比 Chat、Responses、Messages 和 Gemini。支持流式、图片和函数工具，可随时停止。自定义工具只对比 Chat 和 Responses。快测显示各协议的实际去向、首字耗时、回复和工具请求，不会执行工具或改写体检结论。

「协议体检」使用固定样例验证文字、工具、图片、JSON Schema 和自定义工具，并保存结果。也可以单次发送、对比两个模型或重放日志请求。以上操作都会调用实际后端并计费。

### 配置客户端

1. 打开 `/ui#connect`，默认进入「密钥与配置」。选择已有密钥，或点「新建接入」签发独立密钥，限制可用的模型与后端。也可在「客户端目录」`/ui#connect?clients` 按工具名、别名或协议筛选模板。
2. 在「密钥与配置」核对客户端版本和协议。页面会按实际授权列出对话模型，并预演客户端协议、上游协议和候选后端。预演不发推理请求。
3. 按[接入指南](docs/client-integration.md)合并对应配置。复制默认保留 `YOUR_NEXUS_KEY`，刚签发时可勾选带密钥复制。发送短消息后在「接入验证」核对模型、协议和状态。

| 客户端 | 网关地址 |
| --- | --- |
| [Claude Code](docs/client-integration.md#claude-code) | 根地址 + `/anthropic` |
| [Codex CLI](docs/client-integration.md#codex) / [Codex App](docs/client-integration.md#codex-app) | 根地址 + `/v1`，使用 Responses |
| [Antigravity CLI](docs/client-integration.md#agy) | 根地址，按网关模式选 Gemini 或 Chat。旧 [Gemini CLI](docs/client-integration.md#gemini-cli) 单独保留 |
| [OpenCode](docs/client-integration.md#opencode)、[Pi](docs/client-integration.md#pi-coding-agent)、[Hermes](docs/client-integration.md#hermes-agent)、[OpenClaw](docs/client-integration.md#openclaw) | 按客户端的协议模板填写，避免重复版本路径 |
| [DeepSeek Harness](docs/client-integration.md#deepseek-harness)、[Oh My Pi](docs/client-integration.md#oh-my-pi)、[MiniMax Code](docs/client-integration.md#minimax-code) | 根据协议合并各自的 YAML 配置，注意环境变量和配置目录 |
| [CodeBuddy](docs/client-integration.md#codebuddy)、[WorkBuddy](docs/client-integration.md#workbuddy)、[TRAE](docs/client-integration.md#trae) | 填写完整请求 URL。TRAE 需打开「完整 URL」开关 |
| [其他支持自定义地址的客户端](docs/client-integration.md#custom) | 先核对协议，再按表单要求选用基址或完整请求 URL |

## 模型路由

在 `/ui#routing` 按名字查看别名、已调整的名字、多后端和问题名。输入至少两个字符可搜索全部目录，最多返回 50 个名字。拖动、固定、排除和推理强度修改先进入草稿，一次保存。预演使用已保存的配置，可选择客户端密钥检查权限和实际顺序。每个目标显示最近 7 天的请求、失败和体检结果。

预演显示首试协议。若后端通过 `endpoint_not_supported` 明确要求使用 Chat，符合条件的 Messages 或无状态 Responses 请求可在输出前向同一后端换协议重试一次。网关按后端、模型和被拒协议记住成功的切换，最长 24 小时。刷新后端或清理冷却可提前清除记忆。模型目录里的协议声明只用于提示。

路由把客户端别名绑定到上游模型。可在 `/ui` 创建绑定，或用 `config/model_routes.yaml` 初始化新库。将示例中的目标替换为当前后端实际提供的模型 ID。

```yaml
routes:
  - client: team-chat
    provider: gemini
    target: your-gemini-model-id
```

未显式绑定的模型从可用后端目录发现。`pinned` 只使用首个绑定。旧库中的未注册绑定可在管理端查看和修正。公开模型列表只展示当前客户端获准使用、且有可用后端的别名和模型。

## 🍺 Homebrew 服务

如果通过 Homebrew 安装：

```bash
# 启动服务（开机自启）
brew services start oauth-llm-nexus

# 停止服务
brew services stop oauth-llm-nexus

# 查看日志
tail -f /opt/homebrew/var/log/oauth-llm-nexus.log
```

**自定义环境变量**：编辑 `$(brew --prefix)/etc/oauth-llm-nexus.env`：

```bash
# 创建/编辑环境文件
echo 'export NEXUS_VERBOSE="true"' >> $(brew --prefix)/etc/oauth-llm-nexus.env
echo 'export NEXUS_ADMIN_PASSWORD="yourpassword"' >> $(brew --prefix)/etc/oauth-llm-nexus.env

# 重启服务以应用
brew services restart oauth-llm-nexus
```

## 🌐 离线 / 受限环境

如果在隔离网络或防火墙受限环境中运行：

1. **模型路由**：下载 [`config/model_routes.yaml`](https://github.com/pysugar/oauth-llm-nexus/blob/main/config/model_routes.yaml) 并放置到以下位置之一：
   - `./config/model_routes.yaml`
   - `~/.config/nexus/model_routes.yaml`
   - `/etc/nexus/model_routes.yaml`

2. **控制台资源** 已嵌入二进制文件。

## 📝 API 端点

| 端点 | 协议 | 描述 |
|:---------|:---------|:------------|
| `GET /ui` | - | 网关控制台（总览、请求与用量、模型与后端、路由、试用、接入） |
| `GET /api/gateway/model-catalog` | 管理 | 全部注册后端的模型目录、实际绑定的别名及管理标签。`snapshot_of` 是快照对应的正式名，`shared` 是多家共有模型的统一名字；顶层 `shared` 给出每个统一名字的策略和目标顺序。 |
| `PATCH /api/gateway/model-catalog/tags` | 管理 | 对 `models: [{provider_id, id}]` 批量执行 `add` 或 `remove` 标签增量 |
| `GET /api/gateway/chat-catalog` | 管理 | 聊天目录规则，以及每个已发布文本对话模型是否列出、各后端路由被哪条规则剔除 |
| `PUT /api/gateway/chat-catalog/rules` | 管理 | 设置 `disabled_providers` 和 `hide: [{pattern, provider?}]`（`*` 通配，默认隐藏 `*:free`），未提供的字段保持不变。模型目录标签 `chat-hidden` 隐藏单个后端模型。规则只作用于文本对话策略接口。 |
| `DELETE /api/gateway/chat-catalog/rules` | 管理 | 恢复默认聊天目录规则 |
| `GET /` | — | 跳转到 `/ui` 控制台 |
| `POST /v1/chat/completions` | OpenAI | 聊天补全 |
| `POST /v1/policies/openai-api/chat/completions` | OpenAI | 用普通密钥、预算和公开模型名发起私有问答。仅调用 OpenAI 官方 Chat Completions 端点，强制 `store:false` 并拒绝重定向。 |
| `POST /v1/responses` | OpenAI | Responses API（支持跨后端 `previous_response_id` 会话桥接） |
| `POST /v1/responses/compact` | OpenAI | 压缩对话。原样发给模型的首选后端，只支持 OpenAI，其他后端返回 400 `compact_not_supported`。 |
| `GET /v1/models` | OpenAI | 列出模型 |
| `GET /v1/policies/text-chat/models` | Nexus | 列出该密钥可见的已发布文本对话模型，附首选 Provider 和路由策略。支持「完整聊天目录」授权和 `?id=` 查询，`hidden` 为聊天目录规则隐藏的数量。 |
| `POST /v1/policies/text-chat/chat/completions` | OpenAI | 按配置的路由，对合格的已发布模型 ID 执行聊天补全，并执行聊天目录规则。 |
| `POST /anthropic/v1/messages` | Anthropic | Messages API（亦支持 `POST /v1/messages`） |
| `POST /anthropic/v1/messages/count_tokens` | Anthropic | 计算消息的输入 Token（亦支持 `POST /v1/messages/count_tokens`）。Anthropic、Gemini 由上游计数，其他后端返回估算值；响应头 `X-Nexus-Token-Count` 为 `upstream` 或 `estimated`。 |
| `GET /anthropic/v1/models` | Anthropic | 列出 Claude 模型 |
| `POST /v1/publishers/google/models/{model}:generateContent` | Vertex AI | 透明代理到 Vertex `generateContent` |
| `POST /v1/publishers/google/models/{model}:streamGenerateContent` | Vertex AI | 透明代理到 Vertex `streamGenerateContent` |
| `POST /v1/publishers/google/models/{model}:countTokens` | Vertex AI | 透明代理到 Vertex `countTokens` |
| `GET /v1beta/models` | Gemini API | 列出 Gemini API 模型 |
| `GET /v1beta/models/{model}` | Gemini API | 获取 Gemini API 模型详情 |
| `POST /v1beta/models/{model}:generateContent` | Gemini API | 生成内容 |
| `POST /v1beta/models/{model}:streamGenerateContent` | Gemini API | 流式生成内容 |
| `POST /v1beta/models/{model}:countTokens` | Gemini API | 计算 token |
| `POST /v1beta/models/{model}:embedContent` | Gemini API | 单条向量嵌入 |
| `POST /v1beta/models/{model}:batchEmbedContents` | Gemini API | 批量向量嵌入 |
| `POST /v1beta/openai/chat/completions` | Gemini API | `/v1beta` 下 OpenAI Chat 兼容入口 |
| `GET /api/gateway/providers` | 内部 | 列出聚合网关后端、每把 Key 健康状态、冷却、实时统计及缓存模型 |
| `PATCH /api/gateway/providers/{id}` | 内部 | 热更新后端开关（`enabled`/`free_only`/`include_non_chat`/`prefer`/`key_strategy`）与密钥池 |
| `POST /api/gateway/providers/{id}/refresh` | 内部 | 刷新指定后端的线上模型目录 |
| `GET /api/gateway/routing/names` | 内部 | 按 `view` 和 `q` 查询别名、已配置的自动发现名、多目标名或问题名。`view=all` 返回全部名字；`q` 匹配名字或后端。 |
| `GET/PUT/DELETE /api/gateway/routing/names/{name}` | 内部 | 读取、替换或删除名字文档。写入时用 GET 返回的 ETag 作为 If-Match，新建时取 404 响应的 ETag。 |
| `GET /api/gateway/keys/{id}/models` | 管理 | 当前命名密钥的对话模型建议，含别名标记、目录是否完整、密钥是否停用。 |
| `POST /api/gateway/routing/preview` | 管理 | 按可选 `key_id` 和协议预演候选顺序与决策轨迹。对话候选含 `upstream_protocol`、`route` 及可选的 `protocol_reason` 和 `advertised_protocols`，不消耗探测配额。 |
| `GET /api/gateway/routing/catalog` | 内部 | 查看目录新鲜度、刷新失败和下次重试时间。 |
| `POST /api/gateway/routing/cleanup` | 内部 | 清理已删除后端的成员与排除项，返回总行数和每个名字的删除行数。 |
| `GET /api/gateway/routing/inputs` | 内部 | 导出路由输入（后端顺序、目录模型 ID 与类型、绑定、策略），不含 Key、URL 和请求头，用于路由等价测试 |
| `GET /api/gateway/stats` / `POST /api/gateway/stats/reset` | 内部 | 查询或重置内存里的请求 / 延迟 / Token 计数，重启后清零。历史数据用下面的账本接口。 |
| `GET /api/gateway/models/matrix` | 内部 | 按归一化模型 ID 聚合列出所有支持的后端矩阵 |
| `POST /api/gateway/cooldown/clear` | 内部 | 清除后端及每把 Key 的冷却状态 |
| `GET /api/gateway/usage` | 内部 | 用量账本汇总。`group_by=target` 按后端和它自己的模型名分组；`upstream` 按该模型名过滤，`/api/gateway/requests` 同样支持。 |
| `GET /api/gateway/test/plan?model=…&provider=…` | 内部 | 解析可用后端与原始模型 ID，返回类型和适用测试 |
| `POST /api/gateway/test` | 内部 | 经网关发一次真实请求：`model`、`provider`、`protocol`、`prompt`、`system`、`image`（data URL）、`effort`、`tool`（`function` 或 `custom`）、`stream`。`replay` 重发某个请求 ID 的日志报文，`check` 执行一项体检并保存结果。 |
| `GET /api/gateway/model-checks` | 内部 | 体检项目、各项适用的协议和最近一次结果 |
| `GET /monitor` | 内部 | 请求监控面板 |

### 后端目录与模型测试

`GET /api/gateway/providers` 和后端刷新接口都返回 `model_entries`。每个条目含原始 ID、`kind`、`operations`、`type_source`、`test_profiles` 及可追溯的日期。`models` 保留同序的 ID 列表。“可用后端”先按对话、向量、重排、图像、语音、视频、审核及其他类型分组。组内按在供、已公告下线、状态待确认、已下线排序。同状态优先按本后端上架日期倒序，缺少时用厂商上线日期，两者未知时排在有日期的模型后。最后按 ID 自然升序，再按原始 ID 打破平局。路由仍使用配置的优先级。

对话模型可测四协议，向量测试核对两条向量的索引、维度和数值，重排测试核对两篇文档的相关性顺序。手动输入接受路由别名，后端详情按该后端的原始 ID 测试。请求示例为 `{"model":"my-search","protocol":"auto"}`。显式指定不适用的协议或模式会返回 HTTP 422 和 `not_applicable`。私有后端可在对应的 `providers.yaml` 条目用 `model_capabilities: {internal-v2: [embedding]}` 声明原始 ID 的操作。类型待确认的模型留在目录中。

日期对象包含 `date` 和 `source`。`released_on` 表示厂商上线，`listed_on` 表示当前后端上架，`retires_on` 保留该后端公布的计划或最早日期。界面按官方精度显示日期，未知字段留空。OpenRouter 的 `expiration_date` 单独标为后端弃用。官方日历按实际 API 主机和原始模型 ID 匹配。私有后端自己公布的日期标明其目录来源。[Google 下线日历](https://aistudio.google.com/docs/deprecations) · [Anthropic 模型字段](https://platform.claude.com/docs/en/api/models/list) · [OpenRouter 字段定义](https://openrouter.ai/docs/guides/overview/models)

### 请求与响应头

| 请求/响应头 | 方向 | 描述 |
|:-------|:---------|:------------|
| `Authorization` | 请求（必需） | API key，格式 `Bearer sk-xxx` |
| `X-Nexus-Provider` | 请求（可选） | 强制指定上游后端（如 `openai`、`openrouter`、`nvidia`、`amd`、`ollama`、`deepseek`、`gemini` 等） |
| `X-Request-ID` | 请求（可选） | 自定义请求 ID 用于追踪 |
| `X-Nexus-Provider` | 响应 | 实际命中的上游后端 ID |
| `X-Nexus-Upstream-Model` | 响应 | 实际发送到上游的模型名 |
| `X-Nexus-Route` | 响应 | 路由执行模式（`passthrough`、`translated:<proto>`） |
| `X-Nexus-Route-Source` | 响应 | 路由决策来源（`header`、`prefix`、`db`、`catalog`） |
| `X-Nexus-Conversion` | 响应 | 协议转换后的请求有几处没有原样送达，并列出前几项：`2; seed=dropped, tools.custom=rewritten` |

厂商托管的工具（`file_search`、`code_execution` 等）如果所选后端的协议表达不了，不会被悄悄丢掉：请求换下一个候选，都不行时返回 HTTP 400 `tool_not_convertible`。

## 🔀 多后端 API 聚合网关

`oauth-llm-nexus` 支持将 4 种客户端入口协议（`/v1/chat/completions`、`/v1/responses`、`/anthropic/v1/messages` 与 `/v1/messages`、`/v1beta/models/*`）统一路由或跨协议转换到已注册的内置后端（配置文件见 [`config/providers.yaml`](config/providers.yaml)，支持从 `NEXUS_<ID>_API_KEYS`、`<ID>_API_KEYS`（如 `GEMINI_API_KEYS`）、`NEXUS_<ID>_API_KEY`、`<ID>_API_KEY` 合并去重加载多把密钥，并支持 `round-robin` 轮询分摊与 `sticky` 接力及 `/ui` 多后端矩阵视图）：

| 后端 ID | 默认地址 | 密钥环境变量 | 原生协议 |
|:--------|:---------|:-------------|:---------|
| `openai` | `https://api.openai.com/v1` | `NEXUS_OPENAI_API_KEY` | `openai-chat`, `openai-responses` |
| `openrouter` | `https://openrouter.ai/api/v1` | `NEXUS_OPENROUTER_API_KEY` | `openai-chat`, `anthropic` |
| `nvidia` | `https://integrate.api.nvidia.com/v1` | `NEXUS_NVIDIA_API_KEY` | `openai-chat` |
| `amd` | `https://developer.amd.com.cn/radeon/api/v1` | `NEXUS_AMD_API_KEY` / `AMD_API_KEY` | `openai-chat`, `anthropic` |
| `ollama` | `http://localhost:11434/v1` | *（无需密钥）* | `openai-chat`, `anthropic` |
| `deepseek` | `https://api.deepseek.com/v1` | `NEXUS_DEEPSEEK_API_KEY` / `DEEPSEEK_API_KEY` | `openai-chat`, `anthropic` |
| `gemini` | `https://generativelanguage.googleapis.com/v1beta` | `NEXUS_GEMINI_API_KEYS` / `GEMINI_API_KEYS` / `GEMINI_API_KEY` | `gemini` |
| `cloudflare` | Cloudflare Workers AI 账户接口 | `CF_ACCOUNT_ID` 和 `CF_API_TOKEN` | `openai-chat`、向量、BGE 原生重排 |

Workers AI 目录按 Cloudflare 托管来源查询，再逐条核对来源、`@cf/` 模型名和 `require_workers_paid` 标志。实际转发也要通过目录和模型类型校验。发布后，客户端可向 `POST /v1/rerank` 传入 `pkm-rerank-cloudflare`。每账户每天共享 10,000 Neurons，台北时间 08:00 重置。Workers Free 达限即停，Workers Paid 超额按量计费。[Workers AI 计费](https://developers.cloudflare.com/workers-ai/platform/pricing/)

更多关于 IR 协议转换架构、运行时切换与故障转移的细节请参阅 [`docs/design_proposals/api-aggregation-gateway.md`](docs/design_proposals/api-aggregation-gateway.md)。

## 🤝 贡献

欢迎提交 Pull Request。对于重大更改，请先开 Issue 讨论你想要更改的内容。

## 📄 许可证

[Sustainable Use License](LICENSE) - 仅供教育和研究用途。详见 LICENSE 文件。
