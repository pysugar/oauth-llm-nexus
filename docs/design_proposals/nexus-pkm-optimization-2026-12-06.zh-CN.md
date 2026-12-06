# Nexus + PKM App 优化总结与下一阶段规划（2026-12-06）

> 基线与参考：`oauth-llm-nexus` 与独立客户端 `pkm-app` 协同演进；参考了 [`yetone/magpie`](/Volumes/github.com/yetone/magpie) 的工程实践与 [OpenRouter Quickstart / Web Search](https://openrouter.ai/docs/quickstart) 文档。
>
> **产品边界坚守**：`oauth-llm-nexus` 坚持个人多协议 API 网关定位（不引入 OAuth 网页抓号、JS 插件运行时、客户端配置入侵或 Gateway 侧长记忆）；`pkm-app` 坚持本地优先、隐私分档、轻量化（零第三方 Python 运行时依赖，前端单文件 `<= 600` 行）。

---

## 一、本轮已完成优化（Wave 1：PKM App 桌面壳与收件箱工作流）

### 1. macOS 桌面壳体验与稳定性修复
- **顶部栏拖拽与双击缩放**：
  - [PKM.swift](file:///opt/foundry/projects/pysugar/pkm-app/macos/PKM.swift)：新增 `desktopAction("dragWindow")` 调用 `window.performDrag(with: event)`，补齐 `MouseDown`/`LeftMouseDragged` 事件类型校验与 `AppleActionOnDoubleClick` 缩放支持。
  - [shell.js](file:///opt/foundry/projects/pysugar/pkm-app/pkm_app/assets/shell.js) 与 [app.css](file:///opt/foundry/projects/pysugar/pkm-app/pkm_app/assets/app.css)：为 `#studio-bar` 与侧边栏顶部 42px 区域绑定左键拖拽触发，交互按钮/链接/输入框保持可点击，`studio-bar` 禁用误选文本（`user-select: none`）。
- **原生弹窗与菜单补全**：
  - 实现完整 `WKUIDelegate`（`alert` / `confirm` / `prompt` 通过原生 `NSAlert` sheet 呈现，避免 `window.prompt` 静默失效）。
  - 为 macOS Edit 菜单补齐撤销/重做（Undo/Redo），并新增「窗口」菜单（最小化 / 缩放 / 全部置于顶层）。
  - 捕获 Python 服务子进程 `stderr` 末尾 4KB，崩溃弹窗直接呈现可诊断日志。
- **快速捕获窗口（⌘J）增强与回执校验**：
  - [QuickTools.swift](file:///opt/foundry/projects/pysugar/pkm-app/macos/QuickTools.swift)：严格校验 `/api/vault/capture` 返回的 `Receipt`（匹配 `id`、`Inbox/*.md` 路径与可选 `title`）；新增可选标题输入与保存后的「在收件箱打开」深链按钮（`#/inbox/<path>`）。

### 2. 收件箱灵感命名 Slug 化（保存前小模型 / 本地确定性兜底）
- **命名规则（已确认）**：收件箱快速灵感统一落盘为 `Inbox/YYYYMMDD-<slug>.md`（例如 `Inbox/20261206-openrouter-web-search.md`），兼顾按创建日期浏览与语义可读性，显著降低文件名冲突。
- **隐私分档严格尊重**：
  - `local`（仅本机）：零外发，直接使用本地确定性 `local_idea_slug` / `local_idea_title`。
  - `private`（私有 API）：调用官方 OpenAI API 白名单通道 `pkm-private`（`store: false`，`/v1/policies/openai-api/chat/completions`）。
  - `cloud`（标准云端）：优先选用目录中的小型模型 `pkm-fast`，不可用时降级到 `pkm-chat`。
- **高可靠保存流程**：[vault.py](file:///opt/foundry/projects/pysugar/pkm-app/pkm_app/vault.py)、[gateway.py](file:///opt/foundry/projects/pysugar/pkm-app/pkm_app/gateway.py)、[web.py](file:///opt/foundry/projects/pysugar/pkm-app/pkm_app/web.py) 协同实现 2.5s 硬超时兜底（AI 超时或失败不阻塞保存，无缝退回本地 slug）、基于 frontmatter `id` 的重试幂等去重，以及 `os.link` 独占创建下的 `-2`..`-50` 序号防冲突后缀。

### 3. 收件箱灵感在线编辑、多条切换与人工触发 AI 命名
- **原子编辑与乐观锁**：[inbox.py](file:///opt/foundry/projects/pysugar/pkm-app/pkm_app/inbox.py) 新增 `update_item`，[web.py](file:///opt/foundry/projects/pysugar/pkm-app/pkm_app/web.py) 暴露 `POST /api/inbox/update`。
  - 支持「结构化模式」（标题、文件名、正文独立编辑，自动保留 frontmatter 与摘录 `## 出处` JSON 元数据）与「源码模式」（全文直接编辑）。
  - 使用 SHA-256 `base_revision` 乐观并发锁防止覆盖冲突（冲突返回 HTTP 409 并保留草稿）；文件改名通过同目录硬链接/替换与 APFS 大小写改名兼容安全完成。
- **保存后人工触发 `✨ AI 命名`**：新增 `POST /api/inbox/suggest-name`（`local` 档拒绝返回 403），保留原始 `YYYYMMDD-` 日期前缀，在前端 [inbox.js](file:///opt/foundry/projects/pysugar/pkm-app/pkm_app/assets/inbox.js) 弹出可编辑确认卡片，支持手动微调后再「✓ 应用并保存」或「↻ 重新生成」。
- **顺手可及的 UI 打磨**：
  - [inbox.js](file:///opt/foundry/projects/pysugar/pkm-app/pkm_app/assets/inbox.js)：同源聚合（Cluster）支持顶部 Pill 切换编辑组内任意条目；转笔记表单新增可选目标文件名输入；支持 `#/inbox/<path>` 深链精准定位。
  - [library.js](file:///opt/foundry/projects/pysugar/pkm-app/pkm_app/assets/library.js)：用 HTML `<dialog>` 替换 `window.prompt` 新建笔记。
  - [tasks.js](file:///opt/foundry/projects/pysugar/pkm-app/pkm_app/assets/tasks.js)：「今天」视图的收件箱条目改为可直接点击跳转至收件箱对应条目的按钮。

---

## 二、本轮已完成优化（Wave 2：Nexus OpenRouter Web Search 与可靠性 + PKM 联网对话）

### 1. Nexus 统一联网搜索兼容与 OCP 架构重构（原厂 + 中转全通）
- **IR 与参数校验**：[ir.go](file:///opt/foundry/projects/pysugar/oauth-llm-nexus/internal/gateway/ir/ir.go) 新增 `WebSearchConfig`、`WebSearchLocation`、`ParseWebSearchEngine`、`URLCitation`、`EventAnnotation` 与 `EventServerActivity`。显式约束 `openrouter:web_search` 仅接受 `auto`、`native` 或省略（默认 `auto`）；其余引擎（如 `exa`、`firecrawl`、`perplexity`）返回 `400 unsupported_web_search_engine`（同时兼容既有的 `plugins: [{id: "web"}]`，不新增逐步废弃的 `:online`）。
- **OCP 搜索中心 `internal/gateway/websearch`**：
  - [registry.go](file:///opt/foundry/projects/pysugar/oauth-llm-nexus/internal/gateway/websearch/registry.go) 与 [adapters.go](file:///opt/foundry/projects/pysugar/oauth-llm-nexus/internal/gateway/websearch/adapters.go) 按开闭原则抽象 `Adapter`（`TierNative` 原厂层级 vs `TierRelay` 中转层级）与注册表，彻底消除 `order` / `attempt` / 4 个 codec 中分散的 `switch`。
  - **多入口方言自动归一（[ingress.go](file:///opt/foundry/projects/pysugar/oauth-llm-nexus/internal/gateway/websearch/ingress.go) & 4 Codec Parse）**：统一解析 OpenRouter `openrouter:web_search`、LiteLLM / OpenAI Chat `web_search_options`（含 `search_context_size` 与嵌套/扁平 `user_location`）、OpenAI Responses `web_search*` / xAI `x_search`（含旧 `search_parameters` 升级）、Anthropic `web_search_20250305` / `web_search_20260209`、Gemini `googleSearch` / `google_search`、Perplexity `search_domain_filter` / `search_recency_filter` 与阿里 `enable_search`，并参考 Magpie `siteOf` 在入站时统一清洗域名。
  - **一等原厂 & 中转 Adapters 与内置 Presets**：
    - 在 [presets.go](file:///opt/foundry/projects/pysugar/oauth-llm-nexus/internal/gateway/provider/presets.go) 与 [providers.yaml](file:///opt/foundry/projects/pysugar/oauth-llm-nexus/config/providers.yaml) 新增内置 **`anthropic`**、**`xai`** 与 **`perplexity`** preset（兼容 Perplexity 无 `/v1` 的 `/chat/completions` 路径与顶层 `search_results[]`/`citations[]` 去重解码）。
    - **原厂 Adapter（Tier 1）**：`openai`（普通模型自动升迁 stateless `/v1/responses`，`*-search-preview`/`*-search-api` 保持 Chat 透传）、`anthropic`（支持 LiteLLM `low/medium/high -> max_uses 1/5/10` 映射）、`gemini`（支持 `google_search` 与 Gemini 3/4 混合函数工具 `includeServerSideToolInvocations`）、`xai`（Chat 自动升迁 `/v1/responses`、域名上限 5 个、可选 `x_search`）、`perplexity`。
    - **中转 Adapter（Tier 2，组合委托）**：`openrouter`、`cloudflare-aig`（按协议与模型自动委托对应原厂透传）、`litellm` / `new-api`。
- **原生优先调度与搜索观测头**：[order.go](file:///opt/foundry/projects/pysugar/oauth-llm-nexus/internal/gateway/server/order.go) 在 `engine == "native"` 时将 `TierNative` 优先排在 `TierRelay`（如 OpenRouter）之前；[attempt.go](file:///opt/foundry/projects/pysugar/oauth-llm-nexus/internal/gateway/server/attempt.go) 统一依据 `adapter.Plan` 决定透传/升迁/翻译并输出 `X-Nexus-Search-Adapter` 与 `X-Nexus-Search-Mode` 观测响应头。
- **四协议引用双向翻译**：[openaichat](file:///opt/foundry/projects/pysugar/oauth-llm-nexus/internal/gateway/codec/openaichat/decode.go)、[openairesp](file:///opt/foundry/projects/pysugar/oauth-llm-nexus/internal/gateway/codec/openairesp/decode.go)、[anthropic](file:///opt/foundry/projects/pysugar/oauth-llm-nexus/internal/gateway/codec/anthropic/decode.go)（含 [anthropic/encode.go](file:///opt/foundry/projects/pysugar/oauth-llm-nexus/internal/gateway/codec/anthropic/encode.go) 前置引用刷写）与 [gemini](file:///opt/foundry/projects/pysugar/oauth-llm-nexus/internal/gateway/codec/gemini/decode.go) 统一输出 `url_citation` / `citations_delta` / `groundingMetadata`；[stream.go](file:///opt/foundry/projects/pysugar/oauth-llm-nexus/internal/gateway/server/stream.go) 累计 `SearchCalls` 供追踪。

### 2. Nexus 流式与可靠性增强（借鉴 Magpie 实践）
- **搜索活动感知与首字超时豁免**：[stream.go](file:///opt/foundry/projects/pysugar/oauth-llm-nexus/internal/gateway/server/stream.go) 在收到 `EventServerActivity`（服务端搜索调用进行中）后解除 `first_token_timeout` 倒计时，并对启用 `webSearch` 的请求提供至少 45s 的 FTT 宽限窗口。
- **空回复 Token 诊断**：`errEmptyReply(outTok, reasonTok)` 在 `empty_reply` 错误中附带 `(output_tokens=..., reasoning_tokens=...)`，一眼区分模型纯思考耗尽额度还是上游零返回。
- **GPT-6 Thinking Room**：[thinkroom.go](file:///opt/foundry/projects/pysugar/oauth-llm-nexus/internal/gateway/server/thinkroom.go) 与 [codec.go](file:///opt/foundry/projects/pysugar/oauth-llm-nexus/internal/gateway/codec/codec.go) 新增 `gpt-6` 系列默认推理判断与严格推理参数剥离。
- **30 秒退避恢复探测**：[cooldown.go](file:///opt/foundry/projects/pysugar/oauth-llm-nexus/internal/gateway/router/cooldown.go) 与 [router.go](file:///opt/foundry/projects/pysugar/oauth-llm-nexus/internal/gateway/router/router.go) 新增 `ProbeCandidate` 与 `pickCoolingProbe`：当所有候选后端都处于冷却时，对非 401/402/403 且非显式 `Retry-After` 的瞬态故障，冷却 15s 后每隔 30s 允许 1 个探针请求尝试恢复，成功后立即解除冷却，不再死等完整退避窗口。

### 3. PKM App 日常对话「联网搜索」开关（严格限定标准云端档）
- **隐私硬隔离**：[chat_api.py](file:///opt/foundry/projects/pysugar/pkm-app/pkm_app/chat_api.py) 与 [gateway.py](file:///opt/foundry/projects/pysugar/pkm-app/pkm_app/gateway.py) 强制校验证书/对话有效隐私档为 `cloud` 才允许发送 `openrouter:web_search`（`engine: "auto"`）；`local` 或 `private` 档位请求 `web_search=true` 直接拦截返回 HTTP 403 且零外发。
- **引用来源安全渲染与持久化**：在 [chat.js](file:///opt/foundry/projects/pysugar/pkm-app/pkm_app/assets/chat.js)（保持 543 行 `< 600` 行上限）与 [index.html](file:///opt/foundry/projects/pysugar/pkm-app/pkm_app/assets/index.html) 新增仅在标准云端可见的 `🌐 联网搜索` 切换按钮；仅提取并持久化 `http://` / `https://` `url_citation` 来源至现有 `messages.route` JSON 中（无需改动 SQLite 表结构），重启后完整回显。

---

## 三、Wave 3 下一阶段优先级规划（待推进）

| 优先级 | 方向 | 具体内容 | 参考依据与收益 |
| --- | --- | --- | --- |
| **P1** | 非原生模型联网补齐（Web Search Phase 2） | 在已预留的 `websearch.TierAugmented` 上新增 `SearchProvider` 接口（首选 Cloudflare Web Search API + SearXNG），通过服务端 `agentic_loop` / `pre_search` 为 DeepSeek、Ollama 等补齐联网与引用 | 核心路由与 4 个 Codec 无需改代码即可开闭扩展 |
| **P1** | Anthropic `count_tokens` 端点 | 为 `/v1/messages/count_tokens` 与 `/anthropic/v1/messages/count_tokens` 提供本地近似统计或原生透传 | Claude Code / Anthropic SDK 在长上下文预算阶段频繁调用，当前会 404 |
| **P1** | OpenAI `/v1/responses/compact` | 转发或本地摘要压缩 Responses API 长对话状态，配合 `ResponseStore` 降低 token 消耗 | 对齐 Codex / Agents SDK 长会话工作流（参考 Magpie `compact` 处理） |
| **P1** | 单 Key 并发信号量 `MaxConcurrency` | 在 `provider.KeyRing` 上为单个 Key 增加可配置并发上限与队列排队，区分并发限流（429 排队）与配额耗尽 | 减少多协程并发触发 OpenRouter/free 与官方 Key 瞬时 429 误伤冷却 |
| **P2** | OpenRouter `/v1/models` 实时定价提取 | 解析 OpenRouter 模型响应中的 `pricing.prompt` / `pricing.completion` / `context_length` 补充到本地 `modelmeta` | 让 PKM 与 Agent 客户端调用非主流/新上架 OpenRouter 模型也能准确计费与排 context 序 |
| **P2** | Console 管理台体验打磨（UI P2） | `#overview` 实时配额与冷却探针状态卡片、`#logs` 按 `request_id`/`provider`/错误码筛选、`#routing` 能力标签（`web_search` / `vision` / `reasoning`）可视化 | 提升路由排障与日常可观测性 |
| **P2** | PKM App `chat.js` / `research.js` 模块梳理与批量分拣 | 若后续对话功能继续增长，提前拆出 citations/model-picker 独立模块以严守 600 行红线；补齐收件箱批量精选入库 | 保持前端代码可读性与低维护成本 |
