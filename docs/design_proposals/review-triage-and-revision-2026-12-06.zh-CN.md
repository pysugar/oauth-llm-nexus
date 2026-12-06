# 对抗性代码审查评估与修订方案（2026-12-06）

- **评估对象**：
  - `oauth-llm-nexus`（基准 `06ba4d7` + Web Search OCP 重构与可靠性未提交改动）
  - `pkm-app`（基准 `4f0f063` + 桌面拖拽 / 灵感 slug 命名 / 收件箱编辑 / 联网聊天未提交改动）
- **参考审查记录**（保留原文供对比复核，未修改或删除）：
  - `/opt/foundry/projects/pysugar/oauth-llm-nexus/docs/plans/2026-12-06-websearch-review-fixes.md`
  - `/opt/foundry/projects/pysugar/pkm-app/docs/plans/2026-12-06-review-fixes.md`
- **评估与交叉验证方法**：逐条对照两仓库实际源码、OpenAI Responses API / Anthropic Messages API / Google Gemini API / OpenRouter 官方最新文档完成核实。

---

## 一、19 条审查发现评估矩阵

| ID | 仓库 | 问题现象简述 | 判定分类 | 核实依据与关键判断 | 最终修订动作 |
| --- | --- | --- | --- | --- | --- |
| **P0-1** | `oauth-llm-nexus` | Responses 带 `web_search_preview` / `web_search_2025_08_26` 路由到 Anthropic 产生非法 tool `type` 并 400 | **真问题（立即修复）** | `openairesp/parse.go:177` 写入了 OpenAI 的 `t.Type`，`websearch/adapters.go:252` 仅判 `web_search_` 前缀即沿用 | `openairesp/parse.go` 停止写入 `ws.ToolVersion`；`anthropicAdapter` 仅在 `SourceDialect == "anthropic"` 且匹配 `^web_search_\d{8}$` 时沿用，否则统一用 `web_search_20250305` |
| **P1-1** | `pkm-app` | 大小写敏感卷上仅改大小写的重命名会覆盖已存在的同名异大小写文件 | **真问题（立即修复，且增强）** | `inbox.py:408-411` 仅用 `casefold()` 判同后直接 `os.replace`+`os.rename`，在大小写敏感卷会覆盖同名异大小写文件 | 删除 `casefold()` 提前分支；统一先 `os.link`，遇到 `FileExistsError` 时校验 `dst_name.casefold() == src_name.casefold()` **且** `(st_dev, st_ino)` 相等（防误合外部无关硬链接），不满足则抛 `NoteConflict` |
| **P1-2** | `oauth-llm-nexus` | Anthropic 流式编码器在 `Ann(A)→Text→Ann(B)→Text` 或文本块后到达引用时丢 citation | **真问题（立即修复；二轮收口优化）** | `anthropic/encode.go:144` 将 `emittedAnnot = len(e.annotations)` 跳过未发条目，且需要补发文本块前的引用；一轮新增末尾空文本块有被 Anthropic 多轮校验拒绝的风险 | 抽出 `flushAnnotations(w)` 逐条递增 `emittedAnnot`；`EventAnnotation`（文本块活跃）与 `closeBlock` 均调用；二轮复核后移除 `finishWith` / `EncodeResult` 补开空 `{"type":"text","text":""}` 块逻辑，孤立引用直接丢弃 |
| **P1-3** | `oauth-llm-nexus` | Responses 解析 `[x_search, web_search]` 时后者整体覆盖丢失 `IncludeSocial` | **真问题（立即修复）** | `openairesp/parse.go:139-180` 直接重写 `req.WebSearch` | 在 `openrouter:web_search` 与 `web_search*` 两分支均保留已有 `IncludeSocial` 并做 OR 合并 |
| **P1-4** | `oauth-llm-nexus` | 非 Anthropic 后端翻译成 Anthropic 响应缺 `encrypted_index`，多轮回传有 400 风险（且发现 `Collector` 去重覆盖缺陷） | **真问题（立即修复，并补全修复范围）** | Anthropic 官方多轮回传要求 `web_search_result_location` 带原样 `encrypted_index`；同时检查发现 `ir/collector.go` 仅按 `URL` 去重会导致无 `encrypted_index` 的 `web_search_tool_result` 先到时覆盖后续 `citations_delta` | 1) `ir.URLCitation` 增 `EncryptedIndex`；`anthropic/decode.go` 解析 `citations_delta.citation.encrypted_index`；2) `ir/collector.go` 改用 `URL + "\x00" + EncryptedIndex` 去重，并在 OpenAI Chat/Resp/Gemini 编码侧按 `URL` 去重；3) `anthropic/encode.go` 仅输出带 `EncryptedIndex` 的引用，按复合键去重并输出完整 `title`/`cited_text`/`encrypted_index` |
| **P1-5** | `oauth-llm-nexus` | OpenRouter 预设默认 `FreeOnly: true`，带联网可能触发 402 并拖垮整个 provider 30 分钟冷却 | **真问题（立即修复，双保险）** | OpenRouter 官方明确免费模型开启 `openrouter:web_search` 仍会产生 search 费用（如 Exa 或 native 透传计费），零余额/欠费可触发 402；`cooldown.go:190` 对 402 施加 30m 起无探活冷却 | 1) `websearch.RouteContext` 增加 `FreeOnly`，`openrouterAdapter.Plan` 对 `FreeOnly` 返回不支持；2) `attempt.go` 兜底：若 `irReq.WebSearch != nil && status == 402`，跳过 key 失败记账与 provider 冷却，直接将 402 返回客户端 |
| **P1-6** | `oauth-llm-nexus` | Responses 直通被形状拒绝降级到 Chat 时，将 `web_search_options` 错注入普通模型 | **真问题（立即修复）** | `server/attempt.go:100,189` 两处降级未检查 `irReq.WebSearch == nil` | 两处 Resp→Chat 降级条件均增加 `&& irReq.WebSearch == nil` 守卫 |
| **P2-1** | `oauth-llm-nexus` | Reviewer 怀疑 OpenAI Responses 的 `filters.blocked_domains` 不被支持 | **判断错误（不改）** | 核实 OpenAI 官方 Responses API `web_search` 文档：`filters` 原生同时支持 `allowed_domains`（≤100）和 `blocked_domains`（≤100），仅部分老版本客户端 SDK 类型定义滞后 | **保留** `websearch/adapters.go:215-217` 现有 `blocked_domains` 逻辑 |
| **P2-2** | `oauth-llm-nexus` | 原生适配器与 `litellm` 的 `Plan` 未与 `ctx.Passthrough` 取与，越过 provider 的 `Native` 声明 | **真问题（立即修复）** | `TargetFor` 可能已降级到 fallback 端点或 `ctx.Passthrough == false` | 5 个原生适配器及 `litellmAdapter` Chat 分支的 `pass` 均严格约束 `ctx.Passthrough && ctx.TargetProto == ... && 方言条件` |
| **P2-3** | `oauth-llm-nexus` | `SearchCalls` 每次 status 事件重复计数且无消费方 | **真问题（立即清理）** | `SearchCalls` 在 `stream.go:253` 仅自增、`attemptOutcome` 无任何读取方 | 删除 `attemptOutcome.SearchCalls` 及 `streamReader.searchCalls`（保留 `sawActivity = true` 解除 FTT） |
| **P2-4** | `oauth-llm-nexus` | `native` 排序后的会话粘性会把 Tier 2 重新提到 Tier 1 前面 | **真问题（立即修复）** | `server/order.go:222-231` 粘性置顶在 Tier 排序之后且未判 Tier | `Engine == "native"` 时仅当粘性候选 `Tier <= avail[0]` 的 `Tier` 才置顶 |
| **P2-5a** | `oauth-llm-nexus` | Gemini 解析只认驼峰 `googleSearch`，漏掉蛇形 `google_search` | **真问题（立即修复）** | `gemini/schema.go` `snakeToCamelTop` 未收录 `google_search` 等搜索字段 | `snakeToCamelTop` 补充 `google_search`、`include_server_side_tool_invocations`、`grounding_metadata`、`grounding_chunks` |
| **P2-5b** | `oauth-llm-nexus` | Gemini 混用 `functionDeclarations` + `google_search` 的支持范围与调用模式问题 | **已按官方文档二轮纠偏修复** | 二轮交叉核实 `ai.google.dev/gemini-api/docs/tool-combination`：内置工具与自定义函数混用（`includeServerSideToolInvocations`）为预览能力，**仅支持 Gemini 3 / Gemini 4**（Gemini 2.5 不支持）；且启用后 `functionCallingConfig.mode` 默认 `VALIDATED`，不支持 `AUTO` | 1) `supportsGeminiMixedTools` 收紧为白名单（仅 `gemini-3` / `gemini-4`），`HasTools && !supportsGeminiMixedTools` 在 `Plan` 与 `ApplyRequest` 拒绝；2) 注入 `includeServerSideToolInvocations = true` 时，若 `functionCallingConfig.mode` 为 `AUTO` 自动改写为 `VALIDATED` |
| **P2-6** | `oauth-llm-nexus` | Anthropic `max_uses` 直接复用 OpenRouter `max_total_results`，语义不同易放大搜索次数 | **真问题（立即修复，且拆分字段）** | `anthropic/parse.go` 将 `t.MaxUses` 存入 `MaxTotalResults`，导致无法区分原生显式 `max_uses` 与跨方言映射结果数 | `ir.WebSearchConfig` 拆分 `MaxUses` 与 `MaxTotalResults`：Anthropic 原生 `MaxUses` 原样保留，非 Anthropic 来源 `MaxTotalResults` 映射到 `max_uses` 时截断上限为 `5` |
| **P2-7** | `oauth-llm-nexus` | Anthropic `pause_turn` 被映射为正常 `FinishStop` | **真问题（立即修复）** | `anthropic/decode.go:342` 将 `pause_turn` 归入 `FinishStop` | 翻译路径 `mapAnthStopReason` 将 `pause_turn` 映射为 `ir.FinishLength`（标明未完结截断；Anthropic 直通仍原样透传） |
| **P2-8** | `pkm-app` | `pick_naming_model` 在 `web.py` 绕过了统一的 `outbound_model` | **真问题（立即修复）** | 两个灵感命名入口需统一经过 `outbound_model` 控制隐私层边界 | 重构为仅处理云端候选选择的 `Gateway.cloud_naming_model()`，`web.py` 两处统一由 `privacy_tier()` + `outbound_model(..., tier=tier)` 决断 |
| **P2-9** | `pkm-app` | 聊天引用无上限，每次增量推送全量引用（O(n²)）且无限写入 SQLite `route` | **真问题（立即修复）** | `gateway.py:527-537` 无长度上限 | 新增 `MAX_WEB_CITATIONS = 20`，达上限后截断停止追加与推送 |
| **P2-10** | `pkm-app` | `pkm-private` 绑定推理模型时保存灵感自动命名 2.5s 易超时退回本地 slug | **已知权衡（本期保持现状，待后续产品决策）** | 已确认 OpenAI 官方 API 属于白名单后端，绑定非推理轻量模型时可 2.5s 内返回，绑定推理模型时也能安全静默降级（零隐私泄露）。是否禁用取决于模型绑定习惯 | 本期不禁用，见下方第三节产品选型建议 |
| **P2-11** | `pkm-app` | Swift 顶栏拖拽仅读 `NSApp.currentEvent`，异步消息可能读到已松开的过期事件 | **真问题（立即修复）** | `macos/PKM.swift:546` 未校验物理按键状态和事件新鲜度 | 增加 `NSEvent.pressedMouseButtons & 1 == 1` 与 `ProcessInfo.processInfo.systemUptime - event.timestamp < 0.5` 双重校验 |
| **P2-12** | `pkm-app` | `os.link` 成功后 `os.unlink(src)` 失败会残留双份文件 | **真问题（合并 P1-1 修复）** | `inbox.py:417` 缺少回滚逻辑 | `os.unlink(src)` 抛 `OSError` 时尝试 `os.unlink(dst)` 回滚后再抛出异常 |

---

## 二、相对原 Review 方案的 5 处关键改进说明

1. **P2-1 官方文档证伪**：已核实 OpenAI 官方 Responses API 文档，确认 `web_search` 的 `filters` 同时支持 `allowed_domains` 与 `blocked_domains`（各上限 100），保留该能力不被误删。
2. **P2-5b 二轮修正为 Gemini 3/4 白名单 + `VALIDATED`（纠偏）**：二轮对照 `ai.google.dev/gemini-api/docs/tool-combination` 确认工具组合能力（`includeServerSideToolInvocations`）目前仅支持 Gemini 3 / Gemini 4，Gemini 2.5 并不在支持之列；同时 `includeServerSideToolInvocations: true` 要求函数调用模式不能为 `AUTO`（默认/需改为 `VALIDATED`），否则客户端 `tool_choice: "auto"` 透传后会触发上游 400。已在二轮将 `geminiAdapter` 收紧为 Gemini 3/4 白名单并自动将 `AUTO` 改写为 `VALIDATED`。
3. **P1-4 修复 `Collector` 层潜藏覆盖漏洞**：Anthropic 真实流中 `web_search_tool_result`（无 `encrypted_index`）往往在文本块和 `citations_delta`（带 `encrypted_index`）之前到达。若 `ir/collector.go` 仍仅按 `URL` 去重，则会吞掉后到但携带 `encrypted_index` 的真正引用，连累非流式 `EncodeResult` 输出为空。本次将 `Collector` 改为 `URL + "\x00" + EncryptedIndex` 复合去重，同时在 OpenAI Chat/Responses/Gemini 编码侧补充按 `URL` 去重，兼顾 Anthropic 多轮完整性与非 Anthropic 客户端阅读体验。
4. **P2-6 拆分配置字段保留原生语义**：单独增加 `WebSearchConfig.MaxUses`，使 Anthropic 客户端直接发送 `max_uses: 8` 时完整保留，而不被跨方言 `MaxTotalResults` 的上限 `5` 误伤。
5. **P1-1 强化冲突判定条件**：仅当 `dst_name.casefold() == src_name.casefold()` **且** `(st_dev, st_ino)` 相同时才视作大小写不敏感卷同一文件覆盖，避免在目标路径恰好是另一个硬链接别名时绕过冲突检查。

---

## 三、运维与后续产品决策提示

- **关于 P1-5（OpenRouter 联网使用前置条件）**：
  - `openrouter` 默认预设与示例 `providers.yaml` 配置为 `free_only: true`，避免零余额免费账户因开启联网搜索触发 HTTP 402 并连累全站免费对话。`pkm` 的云端联网仅在路由中存在原生支持联网的 provider（如配置 OpenAI）时可用。
  - 若需要通过 OpenRouter 使用云端联网搜索，请在本地有效配置中将对应 OpenRouter 条目显式设为 `free_only: false`（费用自负，确保账户有正余额）；即便余额不足返回 402，Gateway 也已屏蔽对 `WebSearch != nil` 请求的 402 长冷却惩罚。
- **关于 P2-10（`pkm-private` 灵感自动命名延时权衡，待后续决策）**：
  - 方案 A（推荐若 `pkm-private` 常绑推理模型）：`capture` 保存灵感在 `private` 档位直接走本地确定性 slug 实现零等待；仅在收件箱人工点击 `✨ AI 命名` 时走 `pkm-private`（18s 超时）。
  - 方案 B（当前保持）：`pkm-private` 可绑定快速轻量模型（或后续扩展独立 `pkm-private-fast` 别名），保持自动命名能力并在超时时静默回退本地 slug。

---

## 四、二轮复核反馈评估与最终收口修订

Reviewer 复核确认一轮 P0 与 6 个 P1 已全部修复，并新提出 1 个 P1 + 3 个 P2。经逐项核实源码与官方规范，**4 项全部确认为真问题**，本轮仅需调整 `oauth-llm-nexus`（`pkm-app` 无需改动）：

| ID | 现象与根因 | 判定 | 最终收口修订 |
| --- | --- | --- | --- |
| **二轮 P1** | 1) `supportsGeminiMixedTools` 误包含 `gemini-2.5`，导致 Gemini 2.5 混用工具发往上游后 400（且不触发 failover）；2) OpenAI 风格客户端传 `tool_choice: "auto"` 时，`codec/gemini/build.go:108` 生成 `functionCallingConfig.mode: "AUTO"`，在 Gemini 3 上与 `includeServerSideToolInvocations: true` 冲突（应为 `VALIDATED`） | **真问题（纠偏并立即修复）** | 1) 删除 `isLegacyGeminiNoMixedTools`，`supportsGeminiMixedTools` 改为仅认 `gemini-3` / `gemini-4`；`Plan` 与 `ApplyRequest` 对 `HasTools && !supportsGeminiMixedTools(model)` 返回不支持/400；2) `ApplyRequest` 注入 `includeServerSideToolInvocations = true` 时，若 `functionCallingConfig.mode` 大小写无关为 `AUTO`，改写为 `VALIDATED` |
| **二轮 P2-1** | `server/order.go:131` 与 `server/attempt.go:75` 无锁直读 `Provider.FreeOnly`，而管理后台 `ApplyRuntimePatchOptions` 在 `p.mu` 锁内修改 `p.FreeOnly`，存在真实 Go 数据竞态 | **真问题（立即修复）** | 两处全部改用 `Provider.IsFreeOnly()`，并在 `server/websearch_test.go` 补充 `-race` 并发读写验证 |
| **二轮 P2-2** | `server/order.go:229-232` 对 `native` 模式的 Tier 判断未豁免工具调用续传回合，导致 `shouldStick` 在最后一条消息为 `RoleTool` 时仍可能切换后端 | **真问题（立即修复）** | 提取 `isMidToolTurn(req)` 复用至 `shouldStick` 与 `orderPlan`；最后一条消息为 `ir.RoleTool` 时跳过 `native` Tier 覆盖，确保工具回合留在原后端 |
| **二轮 P2-3** | `anthropic/encode.go` 的 `finishWith` 与 `EncodeResult` 在无非空文本块/末尾孤立引用时补开 `{"type":"text","text":""}` 空文本块，违反 Anthropic Messages API 非空文本块约束，导致多轮回传有 400 风险 | **真问题（立即修复）** | 移除 `finishWith` 补开空文本块及 `EncodeResult` 追加空文本块的兜底（`EncodeResult` 仅挂载到最后一个非空 `text` 块）；孤立引用直接丢弃 |
