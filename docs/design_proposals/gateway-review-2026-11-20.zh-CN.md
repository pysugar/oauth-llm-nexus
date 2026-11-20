# OAuth-LLM-Nexus v1.2.1 实现评审与迭代规划

审查日期为 2026-11-20，基线为 Nexus 本地 `main` 的 `d25be73`（`v1.2.1`），设计对照为本地 Magpie 的 `03ae057b8`。建议保留四种前端协议、同协议透传、跨协议中间表示（IR）和现有 Go/SQLite 架构。编码代理与个人知识管理应用（PKM）共用网关前，优先修正凭据边界、会话归属、固定路由和调用结果。控制台可并行改进，把模型能力用于选择测试、排列后端模型和解释生命周期日期。

阶段 0 已在工作区实现。启动、模型发现、主备切换、透明代理和 Gemini 原生动作共用已注册的 API Provider。旧绑定保留给管理员修正，固定主用失效时请求返回 503。下文的问题描述与源码行号对应评审基线。阶段 1b 已在工作区实现。测试台、探测 API 和后端详情共用模型能力目录，按类型选择对话、向量及重排测试。[当前实现与核心回归](handoff-2026-11-20.md#4-verification-playbook)

本阶段交付 v1.0 以来的核心能力。网关管理后端 API Provider，向客户端提供统一协议。Gemini 的 `/v1beta` 前端、官方 API Key 后端，以及自托管的本地模型均在范围内。旧个人账户 OAuth 转 API 链路退出产品规划、兼容承诺和回归范围。今后仅在平台官方明确支持这种代理服务模式时，才单独评估接入。[阶段交接](handoff-2026-11-20.md) · [Gemini API Provider](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/provider/presets.go#L161)

`v1.2.0` 已为 DeepSeek、Ollama、OpenRouter、AMD 加入原生 Responses，`v1.2.1` 已处理思考模型在小输出上限下答空的问题。下列建议针对这两个版本已交付的实现。[v1.2.0 记录](../release-v1.2.0.md) · [v1.2.1 记录](../release-v1.2.1.md)

## 优先修复的实现问题

下列 P1 项影响共享实例的隔离，或影响编码代理、PKM 会依赖的路由、协议和用量约定。建议按文末列出的依赖顺序拆成小补丁。

### P1 管理面与调用凭据

- **默认 Compose 会把无密码的 Provider 管理面发布到宿主机网络。** 容器监听所有接口，端口映射未限定宿主地址，管理密码是注释项。管理中间件在密码为空时放行，浏览器 Host/Origin 检查接受 IP 字面量。能否从外部到达取决于实际网络和防火墙。建议示例默认映射宿主回环地址，共享部署显式配置管理认证，覆盖供应商配置、密钥和模型路由。[Compose](../../docker-compose.yml#L18) · [管理入口](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/cmd/nexus/main.go#L213)
- **客户端凭据可能被发给供应商或写进日志。** 鉴权接受查询参数 `key` 和请求头 `x-goog-api-key`。通用兼容代理复制查询参数，其请求头过滤也未剔除后一项。全局访问日志记录原始请求 URI，启用请求监控后，统一推理入口还会把完整 URL 写入 SQLite。旧主密钥在初始化、重新生成时也会记录，默认格式化分支返回完整值。建议认证后仅让调用方身份进入业务逻辑，所有出口统一移除客户端认证字段，再注入供应商自己的凭据。访问日志与请求监控共用只含路径和获准参数的 URL 表示，密钥生成日志仅记录事件。[认证入口](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/proxy/middleware/auth.go#L19) · [上游转发](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/upstream/openaicompat/provider.go#L98) · [头过滤](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/upstream/openaicompat/provider.go#L181) · [主密钥日志格式](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/db/sqlite.go#L267) · [访问日志](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/cmd/nexus/main.go#L192) · [监控记录](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/server/server.go#L460)
- **首次启动与认证存储故障需要分开处理。** 缓存未命中时，旧主密钥查询忽略数据库错误，命名密钥读取失败可返回空集合。如果两处同时读不到值，鉴权会进入首次启动的放行分支。建议让查询同时返回状态与错误，读取失败时返回服务不可用。只有确知存储可用且符合初始化约定时，才接纳未认证流量。[鉴权分支](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/proxy/middleware/auth.go#L39) · [主密钥读取](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/db/sqlite.go#L93) · [命名密钥读取](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/auth/clientkey/store.go#L269)

### P1 Responses 历史与脱敏还原的归属

`ResponseStore` 是全实例共享的 `response_id → 历史` 表。缓存记录了供应商 ID，却缺少调用方和实际使用的上游密钥。不同调用方持有相同 ID 时，应用层无法区分归属。同一供应商轮换到另一把密钥后，也可能向不拥有该历史的上游账户发送原生 ID。`store:false` 已进入 IR，但透传和翻译的保存分支只检查内部标记 `SkipRespStore`。脱敏还原器同样使用实例级映射，能还原的占位符范围大于当前调用方。[缓存键](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/ir/respstore.go#L21) · [续接判断](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/server/attempt.go#L492) · [透传保存](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/server/passthrough.go#L63) · [翻译保存](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/server/translate.go#L114) · [还原器](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/server/masking.go#L154) · [占位符查找](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/redact/restore.go#L39)

建议以稳定的调用方 ID 划分历史和可还原的占位符，给旧版主密钥单独的命名空间。历史额外记录真实供应商、上游凭据指纹和上游响应 ID。选定凭据后再决定传原生 ID 或展开本调用方的历史。共享凭据池中，归属不明的 ID 返回统一错误。`store:false` 和未完整结束的轮次应跳过续接缓存。为明文例外的轮次定义保存规则，给历史设置总字节上限，重放时应用当前隐私策略。Magpie 的 `prevScope`、`prevRoute` 与按字节计量的历史缓存可以分别借鉴。[Magpie 的归属与容量设计](https://github.com/yetone/magpie/blob/03ae057b8e23180de501aec246e8d222558c02f3/internal/gateway/prev_response.go#L30) · [调用方与上游密钥判断](https://github.com/yetone/magpie/blob/03ae057b8e23180de501aec246e8d222558c02f3/internal/gateway/prev_response.go#L215) · [Responses 存储参数](https://developers.openai.com/api/reference/resources/responses/methods/create)

### P1 固定路由与实际执行的后端

- **`pinned` 会选中备选。** 解析器先跳过不可用供应商，再对第一个可用候选应用固定策略。模拟测试中 A、B 同属一个固定别名，停用主后端 A 后，解析结果为 B。私有别名可能改变数据去向，向量别名可能改变索引使用的模型。应先选定配置中的主候选，再检查凭据、能力及调用方权限。主候选不可用时返回明确错误，备选调用数应为零。[固定路由约定](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/docs/design_proposals/api-aggregation-gateway.md?plain=1#L141) · [当前解析顺序](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/router/router.go#L137) · [向量路由复用点](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/router/embeddings.go#L52) · [Magpie 的路由与密钥约束交集](https://github.com/yetone/magpie/blob/03ae057b8e23180de501aec246e8d222558c02f3/docs/subsystems/gateway-routing.md?plain=1#L627)
- **已有账户会改变统一协议请求的去向。** 目前主程序启动账户刷新并尝试初始化 Codex 个人凭据。出厂路由含 22 条 `google`、5 条 `codex` 映射，路由记录的空供应商还会被补为 `google`。模型目录读取活跃路由别名，路由器在候选未命中时还会检查 Google 账户，已有路由也能把请求转给旧委托。建议让启动、管理员可选目标、公开模型发现和推理共同以 API Provider 注册表为准，取消个人账户初始化、路由种子和隐式兜底。新建路由绑定应显式选择注册项。已有数据库里的失效绑定应显示具体配置问题，保留原始记录供操作者处理。供应商目录中的 `google/gemma-…` 等原始模型 ID 继续按其实际后端匹配。请求指定未知模型时返回未找到，指定已停用的后端时返回不可用，两种情形的非预期上游调用数都应为零。[启动接线](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/cmd/nexus/main.go#L45) · [默认映射](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/config/model_routes.yaml#L18) · [路由默认值](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/db/provider_policy.go#L115) · [数据库字段](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/db/models/model_route.go#L15) · [旧数据加载](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/db/sqlite.go#L132) · [隐式兜底](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/router/router.go#L206) · [公开目录](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/server/models.go#L34)
- **控制台与透明代理可使用不同版本的配置。** 启动时把当前密钥和启用状态复制到旧目录，透明代理从该目录读取。运行时 PATCH 更新网关注册表，停用或移除密钥后，透明入口可能继续使用启动快照。另一个分歧发生在持久化失败时，PATCH 已改内存并返回带 `persist_error` 的 200，UI 仍提示成功。建议两类入口实时读取同一供应商状态，序列化同一供应商的更新，SQLite 提交成功后发布新状态。用停用、换钥、写入失败及重启四种场景验收。[启动快照](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/cmd/nexus/main.go#L114) · [透明代理读取](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/proxy/handlers/compat_proxy.go#L155) · [PATCH 提交流程](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/server/admin.go#L230) · [UI 提示](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/ui/assets/app.js#L445)
- **Gemini API Key 也有两份运行时状态。** 统一 `/v1beta` 的 `countTokens`、原生向量等动作先读取 `gemini` 注册项。该项停用或缺少端点时，如果启动时另行初始化了 AI Studio API Key 处理器，请求还可以进入它。建议让直接调用 Gemini 的动作遵守注册项的启用状态、密钥池和调用方策略。Gemini 对话协议仍可通过已有编解码器路由到其他已配置的 API 后端。[独立 Key 初始化](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/cmd/nexus/main.go#L75) · [动作分派](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/server/server.go#L111) · [可用性检查](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/server/server.go#L144)

### P1 原生 Responses 在第二轮丢失协议语义

同一无状态供应商继续处理下一轮时，网关为了展开历史将 `passthrough` 置为 `false`，再经 IR 重建整个请求。模拟上游收到的请求仍走 `/responses` 且返回 200，但这一轮的内建工具和 `metadata` 都已消失。另一个检查中，展开后的请求遇到原生接口的形状拒绝，直接返回 400。现有转 Chat 条件仅覆盖 `passthrough == true` 的尝试。[展开条件](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/server/attempt.go#L56) · [工具解析](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/codec/openairesp/parse.go#L124) · [退回 Chat 的条件](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/server/attempt.go#L139)

长流另有一条丢历史的路径。原生流超过 512 KiB 后，代码用滚动尾段重建整轮历史。模拟流的 SSE 编码长度为 942,861 字节，客户端正常收到完成事件，随后用返回的 ID 在本地缓存查不到该轮。应在读取每个事件时单独维护真实 ID、文本与工具调用，日志截断仅影响日志。对同协议续接，只改需要展开的 `input`、`previous_response_id` 和已有供应商补丁。可等价表达的形状才转 Chat，无法表达的原生工具应明确报错。拒绝缓存按已确认的特性设失效条件，避免一次拒绝永久改变整个模型的路由。[流捕获与历史保存](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/server/passthrough.go#L183) · [拒绝缓存](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/server/attempt.go#L526) · [Magpie 的原生增量请求](https://github.com/yetone/magpie/blob/03ae057b8e23180de501aec246e8d222558c02f3/internal/gateway/prev_response.go#L532)

### P1 流式切换的提交点早于有效内容

当首 token 超时未配置时，默认等待 15 秒即可结束暂存。透传积累 1 MiB 协议帧也会结束暂存。即使只有角色或状态帧，调用侧仍会提交该供应商。缩短等待窗的模拟检查得到 HTTP 200 和流内 `empty_reply`，可用的备选没有交付内容。应把“已发保活”“已得到有效内容”“该次尝试已结束”分别处理，只有文本、思考或工具调用开始才确定服务方。等待或缓冲达到上限时可结束本次尝试、继续下一候选。首内容超时还应覆盖等响应头、探测响应格式和读错误体的时间，当前部分读取发生在流计时器建立之前。[等待上限](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/server/stream.go#L307) · [提交位置](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/server/passthrough.go#L95) · [响应头与错误体](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/server/attempt.go#L240) · [格式探测](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/server/translate.go#L198)

### P1 用量与预算在不同入口含义不同

- **同一 Gemini 向量能力，从两个入口调用，额度约束不同。** 统一 `/v1/embeddings` 会检查调用方预算并记录结果。原生 `/v1beta/models/{model}:embedContent` 检查供应商和模型权限后直接转发，返回时缺少同等的额度检查与台账写入。部分透明 API 推理入口也有类似缺口。建议将所有对外开放的计费操作接入同一套准入与结算逻辑。用量未知时单列，给预算受限的密钥定义可执行的准入规则。[统一向量额度检查](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/server/embeddings.go#L107) · [Gemini 动作](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/server/server.go#L111) · [原生转发返回点](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/server/server.go#L215) · [透明入口限制](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/proxy/middleware/auth.go#L81)
- **原生 Anthropic 用量少计。** 普通输入 5、缓存读取 7、缓存写入 11 的样本，应记录总输入 23、未缓存输入 5。原生 JSON 路径得到总输入 5、未缓存输入 0、缓存写入 0。原生流也漏传解码器给出的缓存写入数，翻译路径已有正确的归一化逻辑。优先复用该逻辑，验收同一响应在直通与翻译、流式与非流式下产生相同账目。Gemini 翻译向量用量目前固定为 0，Cohere 的搜索计费单位被当作 token，也应分别表达未知量和非 token 单位。[原生用量](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/server/passthrough.go#L231) · [原生流赋值](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/server/passthrough.go#L188) · [现有 Anthropic 归一化](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/codec/anthropic/decode.go#L291) · [向量用量](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/server/embeddings.go#L356) · [重排用量](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/server/rerank.go#L95) · [Anthropic 计量定义](https://platform.claude.com/docs/en/build-with-claude/prompt-caching#understanding-the-token-breakdown)

当前预算适合作为**软额度**。支出查询缓存 10 秒，进行中的请求尚未结算，队列满会丢记录，数据库批量写失败后也会清空该批。仅凭这 10 秒缓存无法给出最大超额金额。先对写失败和丢记录计数、暴露预算数据是否完整，并为暂时写失败提供有界重试。若产品需要硬额度，再增加预占与结算，并保存调用时价格。每个客户端请求仍只计一次，关联的供应商尝试可有多条，从而解释切换、取消和流内错误。[额度检查](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/server/caps.go#L79) · [台账写入](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/usage/ledger.go#L46) · [当前计价](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/usage/query.go#L152) · [Magpie 的尝试记录](https://github.com/yetone/magpie/blob/03ae057b8e23180de501aec246e8d222558c02f3/internal/gateway/observe.go#L122)

## 可用后端的模型目录、测试与生命周期

### P1 四协议测试只适用于支持文本对话的模型

“可用后端”给每个模型同样的两个按钮。单测固定发送 OpenAI Chat，“四协议”立即发送四个对话请求，手输模型和测试台默认选中的路由也没有能力检查。模拟后端只接受向量请求，给测试台指定 `text-embedding-3-small` 后，四个协议各向它发送一次推理请求。此外，工具测试的模拟回答只有普通文本，也被计为通过。结果页会把不适用的模型判为不兼容，也会把未发生的工具调用判为成功。[模型行按钮](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/ui/assets/app.js#L1237) · [默认模型](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/ui/assets/app.js#L716) · [四协议并发](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/ui/assets/app.js#L1904) · [构造测试请求](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/server/test_api.go#L87) · [通过判定](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/server/test_api.go#L121)

建议让目录以“后端 ID + 原始模型 ID”保存一条记录，列出它支持的操作、输入输出模态及判断依据。显式配置可校正私有后端，优先读取上游声明，再用已知预设与窄范围的 ID 规则补充，证据不足保留“待确认”。能看图、能返回文本的对话模型仍可选四协议。纯生图、向量、重排和实时语音各有自己的操作。别名解析到具体候选后再判断，避免 `pkm-embed`、自定义名称或同名异构后端被分错。现有目录已经分别缓存了向量和重排模型，但管理接口最后只输出普通快照中的 ID，Voyage 这样的纯向量与重排预设也会因此漏项。可在保留旧 `models: string[]` 的同时，给管理接口增加带能力的条目，让这两个入口消费同一份数据。[现有三类缓存](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/provider/catalog.go#L197) · [管理接口](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/server/admin.go#L132) · [静态辅助模型](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/provider/embeddings.go#L68) · [Magpie 的模型元数据](https://github.com/yetone/magpie/blob/03ae057b8e23180de501aec246e8d222558c02f3/internal/catalog/catalog.go#L31)

| 模型能力 | 控制台提供的测试 | 通过条件 |
| --- | --- | --- |
| 文本对话，含支持图像输入的对话模型 | 在同一指定后端测 Chat Completions、Responses、Anthropic Messages、Gemini generateContent，标明直通或翻译。按已声明能力提供流式、工具及看图测试。 | 文本请求得到非空回答。流有有效内容和正常终态。工具模式返回指定函数及可解析参数。看图用固定小图验证其内容。 |
| 向量 | 向 `POST /v1/embeddings` 发送两段固定短文本。已声明可选维度或编码的模型再测相应选项。 | 两条向量对应输入位置，分量有限，实际维度相同且符合声明或请求值。 |
| 重排 | 向 `POST /v1/rerank` 发送一条查询和两段相关性明显不同的文本，限制返回条数。 | 返回正确数量的结果，索引有效且无重复，分值有限，相关文本排在前面。 |
| 图像、视频生成 | 后端已有可用适配时提供独立测试。用固定短提示生成最小样本，异步接口按任务 ID 查到终态。 | 图片可解码，视频在任务成功后有可读取的媒体结果。 |
| 语音、实时会话 | 语音合成读固定短句，转写使用已知内容的短音频，实时模型测试握手与一个输入输出回合。 | 合成的音频可解码，转写命中目标词，实时回合收到对应输出和完成事件。 |
| 审核、类型未知或网关尚无执行适配 | 审核使用一条中性样本核验其结果结构。未知类型供管理员补录，缺少适配时显示“暂无对应测试”。 | 审核结果与输入一一对应，含规定的布尔判定。不适用和未实现单列，不发送推理请求，也不计入协议通过率。 |

`/ui` 的后端详情、路由矩阵和测试台应共用服务端的能力判断。两项首发专测可复用网关已有的 embeddings 和 rerank 处理器。测试结果应记录请求的能力、实际后端及实际模型，并按模型、后端和测试模式归属。模型发现也应按协议公开真实方法。当前 Gemini 列表为所有条目声明 `generateContent` 和 `streamGenerateContent`，模拟目录中的纯向量模型也被声明可对话。Magpie 为媒体模型提供按类型查询，可借鉴这一做法来兼容只消费聊天目录的客户端。[现有两个推理入口](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/cmd/nexus/main.go#L350) · [Gemini 模型输出](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/server/models.go#L128) · [Google 的方法字段](https://aistudio.google.com/api-reference/models) · [Magpie 的分类列表测试](https://github.com/yetone/magpie/blob/03ae057b8e23180de501aec246e8d222558c02f3/internal/gateway/models_kind_test.go#L11)

### P2 为每个后端的模型列表定义稳定顺序

模型目录按供应商返回顺序去重、追加静态项，UI 搜索后直接遍历。用同一组模型倒序刷新，管理 API 也随之倒序。另一个“模型矩阵”视图已有独立规则，先排后端覆盖数，再排规范 ID。这解释了为什么两个视图看起来不同。[目录合并](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/provider/catalog.go#L573) · [后端列表渲染](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/ui/assets/app.js#L1166) · [矩阵排序](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/server/admin.go#L669)

建议“可用后端”详情默认按以下顺序显示，多能力模型在默认列表只占一行，可从每个适用的能力筛选中找到。

1. 按主要用途分组，依次为对话、向量、重排、图像、语音、视频、审核、其他或待确认。
2. 组内先列正常在供，再列已公告下线但仍能调用和状态待确认的条目。已下线单独折叠。临时限流显示在状态栏，刷新不改变位置。
3. 同状态按本后端上架日期从新到旧。缺少上架日期时可用厂商上线日期参与排序，并注明来源。两者均未知的排末尾。日期相同或均未知时按模型 ID 自然升序排列，如 `model-2` 在 `model-10` 前，最后用原始 ID 逐字节打破平局。

比较规则只作用于展示副本，执行路由仍读取配置的优先级。自动化验收使用同一批乱序输入，覆盖数字版本、相同日期、缺失日期、近期下线和多能力模型。每次刷新与搜索结果的相对顺序应一致。

### P2 上线与预计下线日期要能追溯到具体后端

目前 OpenAI 格式的 `created` 和 Anthropic 格式的 `created_at` 都是在客户端列模型时现场生成。模拟上游明确返回固定创建时间和 `shutdown_date`，经过 Nexus 后，创建时间变成查询时刻，下线日期丢失。应先修这条数据链，再让 UI 按日期排序。[上游字段解析](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/provider/catalog.go#L318) · [OpenAI 列表](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/server/models.go#L84) · [Anthropic 列表](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/server/models.go#L104)

| 显示字段 | 取值与展示规则 |
| --- | --- |
| 厂商上线日期 | 指具体模型版本正式发布的日期。采用厂商发布记录或明确定义为发布日期的字段。Anthropic 的 `created_at` 是发布时刻，其未知日期可能用 epoch 表示。OpenAI 的 `created` 表示创建时刻，应保留这个原义。[Anthropic Models API](https://platform.claude.com/docs/en/api/models/list) · [OpenAI Models API](https://developers.openai.com/api/reference/resources/models/methods/list) |
| 本后端上架日期 | 记录该模型在当前供应商端点开放的日期。OpenRouter 的 `created` 明确表示加入 OpenRouter 的时间。网关第一次发现条目的时间可另存为 `first_seen_at`，供刷新和诊断使用。[OpenRouter 模型字段](https://openrouter.ai/docs/guides/overview/models) |
| 预计下线日期 | 优先读当前端点公布的 `shutdown_date`、`retires_at` 或官方停服公告，保留来源、核验时间、精度和可用的替代模型。OpenRouter 的 `expiration_date` 按其端点弃用日期标注。Google 若只公布最早日期，显示“最早 YYYY-MM-DD”。已核验尚无公告显示“未公布”，缺少资料显示“未知”。实际停服以供应商状态为准。[OpenAI 停服公告](https://developers.openai.com/api/docs/deprecations) · [Anthropic 生命周期](https://platform.claude.com/docs/en/api/models/list) · [OpenRouter 端点定义](https://openrouter.ai/docs/guides/overview/models) · [Google 下线日历](https://aistudio.google.com/docs/deprecations) |

供应商目录负责本后端的能力、上架和停服信息。Nexus 已有 `modelmeta` 的 models.dev 缓存、离线开关与来源字段，可扩展为跨后端通用模态和厂商发布日期的补充来源。按字段合并元数据，使价格覆盖只影响价格，跨后端的规范 ID 匹配只补通用信息。官方改期时更新相应供应商和版本的记录。兼容 API 按各自协议输出可用字段，未知日期遵守对应协议与 SDK 约定。验收要覆盖两次查询时间不同、同一模型在两个后端日期不同、公告延期、只有月份和历史数据无日期的情况。[已有元数据结构](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/modelmeta/modelmeta.go#L220) · [覆盖与跨后端查找](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/modelmeta/modelmeta.go#L302)

## 建议保留与调整的产品取舍

| 议题 | 建议 |
| --- | --- |
| 思考额度 | 保留解决短回答答空的能力，改为供应商与模型或别名显式启用。OpenAI 接口的显式输出上限包含思考 token。本仓库已有测试断言 50 会被发成 16,434，这是获准生成的上限，实际消费另计。Magpie 当前仅对特定 Tencent MaaS DeepSeek 条件扩容，还尊重用户设置的模型上限。建议对严格上限和兼容模式各保留一组测试，并记录请求值与生效值。[Nexus 测试](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/server/thinkroom_test.go#L93) · [Magpie 条件](https://github.com/yetone/magpie/blob/03ae057b8e23180de501aec246e8d222558c02f3/internal/gateway/maxoutput.go#L347) · [OpenAI token 定义](https://developers.openai.com/api/docs/guides/token-counting#understand-output-token-counts) |
| 交互延迟 | 先把单次上游尝试和客户端整次请求的首内容时间分别计准，之后再改 `fastest`。现有排序依据是供应商整体完成耗时，长回答会影响同一供应商上其他模型的排序。可借鉴 Magpie 按候选记录首 token 延迟、生成速率和样本距今的时间。先观测，再用真实分布决定权重。[Nexus 排序](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/server/order.go#L139) · [Magpie 速度统计](https://github.com/yetone/magpie/blob/03ae057b8e23180de501aec246e8d222558c02f3/internal/gateway/speed.go#L11) |
| PKM 首次接入 | 先交付 `/v1/chat/completions` 与 `/v1/embeddings`。用 `pkm-chat` 做主对话、`pkm-fast` 做短任务，`pkm-embed` 固定 OpenAI `text-embedding-3-small`。索引保存实际模型、维度和脱敏配置版本，查询复用同一配置，切换时重建索引。全局脱敏与向量脱敏是两个开关，当前 rerank 不在覆盖范围。保留 Voyage 可选预设，有实际重排需求时启用。[向量处理](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/server/embeddings.go#L70) · [隐私覆盖范围](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/docs/design_proposals/api-aggregation-gateway.md?plain=1#L248) · [OpenAI 向量维度](https://developers.openai.com/api/docs/guides/embeddings) |
| 本地私有请求 | 给 `pkm-private` 单独密钥，同时限制模型别名和本地供应商，绑定明确安装的本地模型。Ollama 的本地 API 也能运行云模型，私有实例应关闭其云能力。模型发现应按调用方过滤，并区分对话、向量和重排。当前公共模型列表合并路由别名及聊天目录，不能据此判断哪些模型可用于向量索引。[Ollama 预设](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/provider/presets.go#L123) · [模型目录](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/server/models.go#L34) · [Ollama 本地与云](https://docs.ollama.com/cloud#use-only-local-models) |
| 应用边界 | 网关继续负责凭据、路由、翻译、隐私与计量。索引、检索和笔记生命周期交给 PKM。网页抓取有实际使用方后做成独立 MCP 服务。加密配置导出排在运行时配置一致性修复之后。桌面壳、网关内记忆、JS 插件运行时与跨机器同步可继续暂缓。[产品目标](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/docs/design_proposals/handoff-2026-11-20.md?plain=1#L7) |

## 按依赖推进的规划

| 顺序 | 交付范围 | 验收条件 |
| --- | --- | --- |
| 0　API Provider 边界（本地已实现） | 从默认服务的启动、路由种子、发现、故障切换和管理导航中退出个人账户链路，把 Gemini API Key 操作统一接入注册表。 | 新库只列 API Provider。已有库中的失效绑定在管理端可识别。缺模型或停用后端时，四协议返回明确错误。选定 `gemini` 的原生动作只用该后端当前的密钥。 |
| 1a　共享边界 | 分小补丁修管理面默认配置、客户端凭据清洗、认证存储故障、会话缓存与还原器隔离。为 PR 和发布加入同一套网关核心离线检查。 | 默认仅本机可管理。日志和外发请求不携带网关凭据。认证存储故障时拒绝放行。两把客户端密钥的历史与还原表隔离，`store:false` 不进入续接缓存。 |
| 1b　目录与测试台（本地已实现） | 在测试 API 和 UI 共用能力判断，先过滤四协议并交付向量、重排专测，再为后端详情加入稳定排序和有来源的生命周期日期。 | 对指定向量后端运行四协议时上游请求数为零，向量、重排模型均能通过自己的测试。打乱目录输入后展示顺序一致，日期未知、供应商改期及别名都能正确处理。 |
| 2　固定路由与配置 | 修正主候选选择，让统一协议和仍开放的 API 直通入口共同读取注册表，配置提交成功后才对外生效。 | 主候选停用时备选收不到请求。配置换钥、写入失败和服务重启后，UI 显示与实际接收请求的后端一致。 |
| 3　代理协议与流 | 独立提交 Responses 同协议历史拼接、长流历史保存、形状拒绝处理和首内容提交点修复。 | 单轮、跨轮、工具、额外字段、大于 512 KiB 的流均可验证。首内容前可切换，首内容后断流只发一次协议错误。 |
| 4　用量与额度 | 对齐统一向量入口和 Gemini 原生向量入口的预算与记录，统一 Anthropic 缓存 token 口径，补尝试记录与台账失败指标。按模型配置思考额度。 | 已超额的客户端从两个向量入口都会在调用上游前得到拒绝。缓存、取消、重试有可解释的计量。价格未知、用量未知与实际为零可区分。 |
| 5　PKM 首次接入 | 用独立密钥交付四个别名的接入指南与最小样例。在允许的 Web/Tauri Origin 下做入库、检索、问答和本地私有问答。 | 同一索引模型与维度可写可查。私有后端离线时请求明确失败。按调用方能核对路由和用量。随后再评估按首 token 选路、额度冷却跨重启恢复及可选 MCP。 |

发布流程当前只在版本标签触发，构建矩阵指定 Go 1.23，模块声明 Go 1.24。宜从 `go.mod` 选择工具链，让同一提交的核心测试通过后再发布。2026-11-20 只读查询 GHCR 时，`latest` 与 `1.2.1` 的镜像索引摘要相同（`sha256:7ec6e7b43970…`）。稳定 SemVer 已会触发 metadata-action v5 默认的 `latest` 规则。可复现部署仍可固定版本或 digest。[发布配置](../../.github/workflows/release.yml#L101) · [模块版本](../../go.mod#L3) · [metadata-action 的 latest 规则](https://github.com/docker/metadata-action/blob/v5/README.md#latest-tag)

## 阶段 0 交付验证

Go 1.24.13 的核心 race 回归通过 130 个测试项（含子测试），涵盖 21 个有测试的包。实际二进制对接本机模拟 Gemini，四协议的同步与 SSE、管理发现和路由切换共 11/11 项通过。空注册表、带旧账户和路由默认值的 SQLite 升级、停用后端、已保存配置重启也已验证。这轮测试使用临时数据库与模拟密钥。[回归入口](../../cmd/nexus/main_test.go) · [命令](handoff-2026-11-20.md#4-verification-playbook)

## 评审基线的验证范围

- 本机使用 `/opt/local/go/current/bin/go` 的 Go 1.24.13，与模块声明的 Go 1.24 系列一致。交互式终端可用 `use go 1.24` 选择该系列。在网关、客户端密钥和公共中间件上执行 `go vet` 及 race 套件，排除了旧账户委托用例。15 个有测试的包、111 个测试项通过，含子测试。CLI 构建和 UI 的 `node --check` 通过。[模块声明](../../go.mod#L3) · [可复用的验证命令](handoff-2026-11-20.md#4-verification-playbook)
- 用 Go overlay、模拟 HTTP transport 与内存 SQLite 检查固定路由、流提交、原生续接字段、续接回退、长流保存和缓存计量。六项额外的 API Provider 断言揭示了上文的偏差。凭据、隔离、默认路由和 Gemini 原生动作的结论来自源码审查，厂商在线兼容性沿用既有发布记录。
- 针对模型目录又运行了三项离线观察测试，分别确认非对话模型触发四次外发、乱序与日期及 Gemini 方法声明的处理、普通文本被工具测试判为通过。上述外发全部由内存模拟后端接收。
- 单独重复运行路由优先级测试两次，第二次继承第一次的 `pinned` 状态而失败。修复测试数据库的生命周期，把重复执行加入该用例的回归检查。[路由测试夹具](https://github.com/pysugar/oauth-llm-nexus/blob/d25be7313665e10597c17ae1755fb642aa30c6f4/internal/gateway/router/router_test.go#L80)

## 阶段 1b 交付验证

测试 API 先解析后端和原始模型。非对话模型请求四种聊天协议均返回 HTTP 422，模拟上游收到零次推理调用。向量专测核对两条等维向量，重排专测核对两篇文档的索引、分值与顺序。普通文本无法通过工具调用测试。浏览器实测覆盖对话、向量、重排、待确认四种状态，以及后端详情的排序、日期和已下线分组。Go 1.24.13 核心 race 回归通过 149 项测试及子测试，构建出的网关二进制通过 11 项本地 Gemini 冒烟检查。[使用说明](../../README_CN.md#后端目录与模型测试) · [核心回归](handoff-2026-11-20.md#4-verification-playbook)
