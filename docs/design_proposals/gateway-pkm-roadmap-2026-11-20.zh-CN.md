# Nexus Gateway 与 PKM Front App 的产品边界和实施规划

2026-11-20 初稿，2026-11-21 修订。Nexus 基线为 `d5c3a8f`。本轮核对了 GeoPilot 的本机交接与 `geopilot-saas@0d55562` 源码，以及 Magpie 本地和上游一致的 `b704e4f9d`。独立的 `pkm-app` 已有本地起步版。按任务和数据边界分成 15 组的模型预置保存在配置文件中，由各 Gateway 管理员确认并发布。[Nexus 工程交接](handoff-2026-11-20.md) · [Magpie 对照版本](https://github.com/yetone/magpie/tree/b704e4f9d835e410af35737b137cb6891c4f8391)

## 两个产品，各自解决一个问题

**Gateway 负责按模型名兑现一次推理请求。** 运维者注册后端、核实能力、发布模型名，设定谁可以用、允许什么替代、如何计费。普通客户端只配置网关地址、自己的调用密钥和模型名。模型换后端由网关处理。已有的四个对话入口、向量和重排入口继续给任意 SDK、脚本或 Agent 使用。

**PKM Front App 负责把个人资料变成可追溯的知识。** 它拥有资料工作区、检索、引用、笔记、任务、授权和人工复核。一次提问可以直接调用 Gateway。需要读文件、运行工具或反复修改草稿的任务，交给工作区所在设备的 Agent。现有网关管理台继续随 Gateway 发布，前台可以只凭普通调用密钥工作。

Gateway 在 `oauth-llm-nexus` 独立发布。Front 使用全新的 `pkm-app` 项目，自有源码、工作区标识、数据目录、迁移、测试和发布版本，使用者只需准备自己的资料。两个产品以版本化 HTTP 接口和跨产品验收样例协作。安装包可以一起分发，升级和故障恢复分别进行。

| 由谁维护 | 持久数据与接口 | 用户能完成什么 |
| --- | --- | --- |
| Gateway | Provider 配置与凭据、模型目录、发布名及绑定、调用方策略、用量和路由审计 | 用一个模型名调用、替换故障后端、解释这一次请求、限制预算和数据去向 |
| PKM Front App | 资料引用、解析版本、索引清单、知识草稿与版本、Agent 任务与产物。浏览器经 Front 服务端访问 Gateway | 导入、检索、带出处问答、比较修改、批准知识入库 |
| Front 所属的本地执行器 | 设备配对、工作区授权、能力探测、任务租约、子进程与结果回执。工具能力库由执行器调用，也可独立离线自检 | 指定 Codex、Claude Code 或 Pi 执行任务，查看进度、中断、复核结果 |

```mermaid
flowchart LR
    SDK["其他 SDK / Agent"] --> GW["Nexus Gateway"]
    User["用户"] --> Front["PKM Front App"]
    Front -->|"公共模型名"| GW
    Front -->|"检索、引用、版本"| KB["知识库与索引"]
    Front -->|"任务、权限、进度"| Run["工作区设备上的执行器"]
    Run --> CLI["Codex / Claude Code / Pi"]
    CLI -->|"选用网关配置时"| GW
    CLI -->|"授权的知识工具"| KBTools["Front 的 MCP 接口"]
    KBTools --> KB
    GW --> Back["注册的 API Provider 与本地模型服务"]
```

## 部署契约

| 交付形态 | 连接与生命周期 | 验收 |
| --- | --- | --- |
| Gateway 单独部署 | 沿用 Nexus 服务，可放 pn51。单独升级、备份和恢复，SDK 直接访问 | 没有 Front 进程也能完成四协议对话和可用的向量、重排请求 |
| Front 单独部署 | Front 配置 `GATEWAY_URL` 和一把普通调用密钥，例如 Mac 上的 Front 访问 pn51。工作区和 Agent 留在 Mac | 更换网关地址后仍可打开原工作区。网关中断时还能阅读、关键词检索和看任务记录，依赖模型的步骤显示等待或可重试 |
| 同机启动 | 起步版 `python -m pkm_app serve --workspace "$NOTES" --with-gateway "$NEXUS_BINARY" --gateway-state "$PKM_GATEWAY_STATE"` 启动两个回环服务，分别使用笔记目录和 Gateway 状态目录 | 临时数据库签发限定公共名的密钥后可重复启动。同一状态目录只由一个启动器使用。关闭 Front 时只停止本次一并启动的 Gateway |

两个产品有独立的数据目录和健康检查，同机也通过 HTTP 通信。起步版可离线读 Markdown。配置 `GATEWAY_URL` 和 `PKM_GATEWAY_KEY` 后，Front 服务端按需访问模型目录并发起问答。网关中断时仍可检索和阅读。后续在此接口增加契约版本及可用操作协商，并接入本地 Agent。跨机凭据留在服务端，通过受保护的连接访问 Gateway。

首版优先覆盖「Mac 上的 Front 和 CLI + pn51 网关」与全本机两种使用方式。若以后 Front Web 服务也放 pn51，持有工作区的 Mac 另装经配对的执行器，由它主动连接 Front。浏览器本身没有启动本地 CLI 的能力，容器化 Front 也只看得到容器内安装的工具。远程配对可独立于首版交付。

### macOS 桌面与网页版

`pkm-app` 提供同一套 Web 界面和工作区能力。浏览器可单独连接 Front。Mac 桌面用 AppKit 窗口与系统 WKWebView 打开内嵌的同一界面，每个窗口进程启动自己的回环 Front。系统目录选择器授予本次阅读的工作区，原文定位、模型名和资料发送都复用同一服务。切换工作区或退出时关闭控制管道，由本次 Front 退出。独立运行的网页、Gateway 和 Agent 保有各自的生命周期。[Apple WKWebView](https://developer.apple.com/documentation/webkit/wkwebview) · [选择目录](https://developer.apple.com/documentation/appkit/nsopenpanel)

当前可在开发 Mac 构建本地 `PKM.app`，首次打开即有示例，Gateway 地址和普通调用密钥可以在窗口中按会话设置。本机构建使用已安装的 uv 和 Python。面向其他 Mac 分发时再内置运行时、增加钥匙串凭据和最近工作区，再做 Developer ID 签名、公证及干净 Mac 上的离线启动验收。首批只交付 macOS 桌面，Linux 等平台继续使用网页。[Apple 分发与公证](https://developer.apple.com/documentation/security/notarizing-macos-software-before-distribution)

## 当前实现提供的起点

- 2026-11-20 对 pn51 版本、后端清单和矩阵做了只读抽查。运行版本为 `d5c3a8f`，8 个注册后端中 7 个可用，合计 255 个后端模型条目。矩阵有 236 行，其中 5 行覆盖多个 Provider。两组数分别统计后端原始条目和按名称归并的行。此次可用清单有 15 条向量模型，重排后端 Voyage 当时不可用。目录会随供应商和配置刷新。
- Nexus 已有调用方密钥与白名单、预算、优先级、固定后端和故障切换、会话亲和，以及按模型类型选择的测试。聊天路由、向量及重排路由、测试计划、公开列表、管理矩阵各有独立的候选构造逻辑。公开列表已经考虑调用方，Gemini 列表也会补充其原生向量模型。这些能力可作为迁移起点。[路由](../../internal/gateway/router/router.go) · [向量和重排选路](../../internal/gateway/router/embeddings.go) · [公开模型列表](../../internal/gateway/server/models.go) · [测试计划](../../internal/gateway/server/test_plan.go)
- 当前 `CanonicalModelID` 去掉部分厂商前缀及 `:free`、`:beta` 等后缀，并将 `deepseek-reasoner` 归为 `deepseek-r1`。管理矩阵每组按 Provider 留一项，库里的绑定唯一键也是「客户端模型名、Provider」。同一 Provider 的两个不同上游版本或部署因此难以同时表达。当前对图像、上下文不足的处理主要是调低排序，严格能力承诺需要在选路前验证。[名称归并](../../internal/gateway/provider/normalize.go) · [矩阵构造](../../internal/gateway/server/admin.go) · [绑定结构](../../internal/db/models/model_route.go) · [候选排序](../../internal/gateway/server/order.go)
- `pkm-app` 已在同级独立项目中实现只读 Markdown 搜索、行号定位、SHA-256 修订校验和所选片段问答。网页和 CLI 共用 `search_notes`、`read_excerpt` 两项带 schema 的能力。`doctor` 可发现已安装的 Codex、Claude Code 和 Pi。PDF、旧修订归档、混合检索、草稿写入和 Agent 执行是下一阶段。未来与现有 PKM、PRM 整合时，再约定来源命名空间、只读导入和删除语义。
- 起步版集成测试在临时状态目录启动真实 Nexus。限定模型与 Provider 的普通密钥访问 `pkm-chat` 时，同机 Front 与独立 Front 都能把选定片段交给登记的模拟后端；访问 `pkm-private` 时，受限入口拒绝同一个模拟后端。退出独立 Front 后网关继续服务，退出启动器后子进程随之关闭，数据库可用于下次启动。网页与 macOS 窗口均以受控 Markdown 验证了原文定位。

## 客户端只用模型名

### 名字分别承诺什么

| 客户端看见的名字 | 管理员承诺 | 允许的替换 |
| --- | --- | --- |
| 具体模型的公共 ID | 对应明确的模型、修订版本及所需能力。一个稳定的、协议路径可用的 ID | 经确认提供相同修订和请求语义的多个部署。厂商滚动别名、量化变体或未知版本要单独标记 |
| 用途别名，如 `pkm-chat`、`pkm-fast` | 管理员发布任务所需的最低能力、成本和数据边界 | 只在预先列出的成员中选。只有用途别名明确允许时才能换模型家族 |
| `pkm-private` | 允许选中的私有片段交给 OpenAI 官方 API | 固定官方 OpenAI。当前 Front 使用受限数据面入口，Gateway 在发请求前核对最终主机和路径，关闭重定向并强制 `store:false` |
| `pkm-local` | 资料留在授权设备 | 固定本地模型，通过部署位置和禁云验收后开放。等待期间可离线搜索、读原文 |
| 两套 embedding、本地 `pkm-rerank` | 各索引固定其向量空间，重排返回原文档序号 | 两个空间独立建库与查询。重排只在核准的本地服务间切换，池为空时保留初排及来源 |

### 第一批任务预置

Gateway 按实际命中的 OpenAI 模型家族设置初始推理强度。Luna 为 `xhigh`，Terra 为 `medium`，Sol 为 `high`，Astra 为 `xhigh`。管理员可在「路由与矩阵」即时调整，调用方显式传入的强度优先。Gemini 的默认候选选用支持文本与图片输入的 Hydrogen。[OpenAI 强度选项](https://developers.openai.com/api/docs/models) · [Gemini 4 Hydrogen](https://aistudio.google.com/docs/models/gemini-4-hydrogen)

2026-11-21 更新为 15 组。日常任务选 Terra，只有复杂推理、疑难排错和跨资料冲突才选 Sol。Astra 的 `selection` 为 `manual_only`，任务列表为空，其他组的候选均不含 Astra。简单、可批量验收的分类用 Luna。Front 默认发送 `pkm-chat`；文本长短、队列繁忙和当月剩余额度都不触发升档。公共名需由 Gateway 发布，`members` 定义可用候选次序。[机器可读预置](../../config/pkm_model_presets.json) · [OpenAI API 发布记录](https://developers.openai.com/api/docs/changelog)

| 公共名 | 用途 | 首选及备选 | 验收与边界 |
| --- | --- | --- | --- |
| `pkm-chat` | 日常问答、带出处摘要、草稿 | `gpt-6.1-terra` → `gemini-4-hydrogen` | 普通资料允许跨厂商时使用，答案须能定位原文。[Terra](https://developers.openai.com/api/docs/models/gpt-6.1-terra) · [Gemini 4 Hydrogen](https://aistudio.google.com/docs/models/gemini-4-hydrogen) |
| `pkm-fast` | 批量标签、标题、分类 | `gpt-6-luna` | 短文本样本核对质量、延迟与单件成本。[Luna](https://developers.openai.com/api/docs/models/gpt-6-luna) |
| `pkm-reason` | 多来源矛盾、难题、复杂代码审阅 | `gpt-6.2-sol` | 工作流标明高难任务或用户主动选择。失败后返回状态。[Sol](https://developers.openai.com/api/docs/models/gpt-6.2-sol) |
| `pkm-astra` | 用户点名的深度复核 | `gpt-6.2-astra` | 仅原请求明确选此公共名时使用。可记录复核是否改变结论及增量费用。[Astra](https://developers.openai.com/api/docs/models/gpt-6.2-astra) |
| `pkm-code` | 常规转换脚本、单步工具任务 | `gpt-6.1-terra` | 需要工具时使用原生 Responses API，验证一次工具调用和结果回传。Sol/Astra 的工具调用也走 Responses。[Terra 工具能力](https://developers.openai.com/api/docs/models/gpt-6.1-terra) |
| `pkm-vision` | 读扫描页、截图、图表，输出文字 | `gpt-6.1-terra` → `gemini-4-hydrogen` | 用行列位置可核查的图表检查数字、单位和位置 |
| `pkm-image` | 出图、笔记配图、快速迭代 | `gpt-image-2.6-flare` | 规划走 `/v1/images/generations`，检查输出图片能解码、尺寸与用量。[Flare](https://developers.openai.com/api/docs/models/gpt-image-2.6-flare) |
| `pkm-image-edit` | 参考图精修、定稿 | `gpt-image-2.6-sunburst` | 规划走 `/v1/images/edits`，用受控参考图验收局部改动。当前两款图片模型均在 pn51 目录中；统一 Images 路由与专项测试待交付。[Sunburst](https://developers.openai.com/api/docs/models/gpt-image-2.6-sunburst) |
| `pkm-private` | 允许发送给官方 OpenAI 的私有笔记问答 | 固定 `gpt-6.1-terra` | 源文件在本机。Front 只发问题和选中的片段，沿用普通调用密钥和限额。旧 Gateway 缺少受限入口时显示失败 |
| `pkm-local` | 明确要求不出设备的问答 | 固定 Ollama `gemma4:e4b` | 保留原本地政策，待模型摘要、运行设备及断网验收通过后启用。[Ollama 本地模式](https://docs.ollama.com/faq) |
| `pkm-embed`（同空间名 `pkm-embed-openai`） | OpenAI 文档及查询向量 | 固定 `text-embedding-3-small`，1536 维，cosine | 沿用已有空间 ID。两个公共名应发布到同一绑定，已建索引可继续读取。[OpenAI Embeddings](https://developers.openai.com/api/docs/guides/embeddings) |
| `pkm-embed-local` | 本地开源向量 | 固定 Ollama `nomic-embed-text:latest`，768 维，cosine | 以本机模型摘要锁定 v1.5；文档和查询分别加 `search_document: `、`search_query: `。模型卡标注英语，用相同中文检索题单独比较召回率。[Ollama 目录](https://ollama.com/library/nomic-embed-text) · [Nomic 模型卡](https://huggingface.co/nomic-ai/nomic-embed-text-v1.5) |
| `pkm-rerank` | 默认本地重排 | 固定 Ollama 的 `nexus/Qwen3-Reranker-0.6B:rebuilt-q8_0` | 从 Qwen 官方权重转换的 Q8_0。显式模型名为 `pkm-rerank-0.6b`。[适配器及验收方法](../../adapters/qwen-rerank/README.md) |
| `pkm-rerank-4b` | 手动本地重排 | 固定 Ollama 的 `dengcao/Qwen3-Reranker-4B:Q4_K_M` | 与默认模型共用本地重排接口和原始段落编号。 |
| `pkm-rerank-cloudflare` | 允许发往云端的候选段落重排 | 固定 Cloudflare Workers AI `@cf/baai/bge-reranker-base` | 客户端显式选用，返回候选原始序号、相关分数及上游报告的 Neurons。[Cloudflare 模型说明](https://developers.cloudflare.com/workers-ai/models/bge-reranker-base/) |
| `pkm-rerank-voyage` | 允许发往 Voyage 的候选段落重排 | 固定 Voyage AI `rerank-3` | 与其他重排方式共用问题和候选集合，返回原始序号及相关分数。pn51 使用 Atlas 密钥，`NEXUS_VOYAGE_BASE_URL` 配为 `https://ai.mongodb.com/v1`；限定地域的密钥使用对应地域入口。[MongoDB 官方入口说明](https://www.mongodb.com/docs/voyageai/api-and-clients/) |

**数据使用。** OpenAI 官方 API 的输入和输出默认不用于训练，组织主动加入数据共享时例外。常规滥用监控日志通常最长保留 30 天，官方列有例外情形。应用采用的 `store:false` 用于关闭该请求的存储选项。受限入口只允许最终请求发向 `https://api.openai.com/v1/chat/completions`，沿用 Gateway 的密钥、模型和预算校验；正文不进入 Gateway 的可选请求监控。严格离线资料选择本地阅读和本地空间。[OpenAI API 数据控制](https://developers.openai.com/api/docs/guides/your-data)

**每月 100 美元的使用建议。** 以用户提供的额度为基准，可先给 Terra 日常问答和读图留 35 美元、Flare 草图和 Sunburst 精修留 40 美元、Sol 难题与手动 Astra 复核共留 15 美元、Luna 与 OpenAI 向量共留 5 美元、剩余 5 美元机动。未用额度优先留给当月确有需要的资料图和难题。按实际 `usage` 回看，标准短上下文每百万输入/输出 token，Terra 约 1/5 美元、Sol 2/10 美元、Astra 8/40 美元。图片取决于尺寸、复杂度及输入输出 token。订阅附带的 API 额度用于其绑定的 API 组织，月度额度随订阅账期到期。这里的分配是规划，运行时限额沿用管理员的 Gateway 配置。[OpenAI API 价格](https://developers.openai.com/api/docs/pricing) · [图像费用](https://developers.openai.com/api/docs/guides/image-generation) · [API 额度说明](https://help.openai.com/en/articles/20001626-api-credits-benefit-for-eligible-chatgpt-subscriptions)

pn51 目录中的 10 个不同模型与预置 ID 和类型相符。8 个对话或向量候选有对应的类型测试计划；两款 GPT Image 单列为 `listed_no_test_profile`。Ollama 的只读元数据报告本地向量模型为 768 维，完整权重摘要保存在预置中。目录和元数据核对使用只读请求，模型质量、工具往返及图像生成需按任务实测。[目录比对工具](../../scripts/smoke/pkm_preset_inventory.jq)

```sh
curl -fsS "$GATEWAY_URL/api/gateway/providers" |
  jq --slurpfile presets config/pkm_model_presets.json -f scripts/smoke/pkm_preset_inventory.jq
```

本地重排服务由用户安装。对每个实际服务，登记 Provider ID、精确模型名与版本、数据所在设备及 API 基址。同一 Ollama 服务返回多个重排模型时保留所有原始 ID。独立服务可用独立 Provider ID 加入 `discovery.providers`。Nexus 优先使用显式配置的 `endpoints.rerank` 或 `NEXUS_<ID>_RERANK_URL`，缺省时在 OpenAI 风格基址后追加 `/rerank`，普通自定义服务的测试请求使用 `model`、`query`、`documents`、`top_n`。本地实现须提供相应接口，只有模型权重或聊天打分接口时，需要本地适配器。专项验收用两篇相关性明确的中文文档，交换输入顺序，用 `top_n=1` 确认首项始终指向同一原文，再用 `top_n=2` 验证原始索引、数量和有限分数。记录实际处理位置、模型版本与回执后才加入成员。当前路由表对同一别名和 Provider 只能存一条绑定，多个同 Provider 原始 ID 的自动切换随绑定结构升级交付。Front 设计为每次只使用单次重排的排序，跨重排器的原始分数不做合并。

公开 ID 采用能直接放进 Gemini 模型路径的短名。厂商带斜线、冒号或大小写的原始 ID 完整保存在后端绑定。比如某个 ID 末尾的 `:free` 可以提示目录里有相关部署，免费额度和数据策略仍附在该绑定。对相似名只自动生成建议，跨后端等价由厂商版本资料、部署清单或管理员确认。能力探测可证明工具或向量接口可用，模型权重和版本仍需要独立证据。

为了避免逐条手填模型，管理员可给可信目录启用自动发布。类型明确、公共 ID 唯一且符合发布规则时，首次发现即可发布为单部署模型，并标出版本是固定还是滚动。后来出现同名候选时，保留原公共名及绑定，新成员进入待审。有厂商提供的同版本映射时可按已批准的映射规则自动加入。已撤销的公共名保留撤销记录，过期目录刷新也不能将它意外复活。

Front 的一次对话请求可以是下面这样。将同一别名用在 OpenAI Responses、Anthropic Messages 或 Gemini 的模型位置时，由对应入口识别协议。向量与重排仍使用各自的操作入口。

```sh
curl "$GATEWAY_URL/v1/chat/completions" \
  -H "Authorization: Bearer $PKM_GATEWAY_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"model":"pkm-chat","messages":[{"role":"user","content":"把这句话缩写成标题：今天整理了三份关于城市历史的访谈。"}]}'
```

### 用同一份绑定解释和执行请求

1. **把目录项、公共名与部署分开。** 目录项记录 Provider 报告的原始 ID、类型、声明能力、来源与刷新时间。公共名记录操作、模型身份或用途契约。绑定指向具体的 `provider_id + upstream_model_id`，保存优先级、等价证据、启停和策略版本。数据库允许一个公共名在同一 Provider 下有多个明确成员。后端的多把 Key 在成员选定后轮换。
2. **先确定身份和资格。** 按调用方可见的公共名精确匹配，从请求端点和内容提取操作、工具、图像、上下文及协议特性，再过滤启用状态、调用权限、数据去向、生命周期、预算和端到端能力。把原生支持、可保真翻译和能力未知分别记录。比如带 `previous_response_id` 的请求还须有归属相同的会话状态。受限调用方的后端提示不能绕过这些约束。
3. **再选择部署。** 默认使用可解释的有序故障切换，固定策略始终只访问指定成员。在符合条件的成员之间保留轮换、用量和延迟策略。会话亲和只在仍然合格时生效，平手按持久绑定 ID 保持稳定。首版复用已有统计，将来样本足够后可按部署和操作比较首内容延迟。公开目录有刷新时限，临时冷却与永久退役分别处理。
4. **明确失败和重试。** 未发布或对调用方不可见的名按同一外观返回。已知模型不支持请求操作时返回客户端可处理的能力错误，可用成员全部离线时返回暂不可用。流在首段实际内容交付前可按策略切换，交付后在原协议内结束并报告错误。原生状态或已产生外部副作用的工具调用须能证明可恢复才可重放。向量空间、隐私或固定后端约束没有合格成员时，请求就地失败。
5. **让选择可解释。** 公共端只需公共名、协议相符的模型元数据和请求 ID。管理端凭请求 ID 看到配置版本、候选、排除理由、实际部署、次数、费用和首内容延迟。配置先持久化再切换版本，进行中的请求沿用开始时的版本。预览基于同一版本和候选过滤器，只报告当时的可选集合，真实流量记录实际选择。

### 矩阵面向两种读者

| 页面或接口 | 看见什么 | 可以做什么 |
| --- | --- | --- |
| 客户端模型目录 | 调用方可使用的公共名、操作和能力。保持已有 SDK 的默认响应结构，建议增加 `GET /v1/models?kind=embedding,rerank` 等显式过滤，并维持 Anthropic、Gemini 各自的发现格式 | Front 按任务选名，普通 SDK 直接发送标准请求。公共列表读取和推理使用同一权限与模型定义 |
| 管理端「已发布模型」 | 每行一个公共名，按类型、生命周期和稳定 ID 排序。展开显示具体绑定、固定或备选、能力证据、近期探测、已知上线或预计下线日期及来源 | 配置一个具体模型或用途别名，预览主后端停用时、私有调用方或工具请求的候选，发布或回退配置版本 |
| 管理端「发现的部署」 | 每行一个原始部署。同一 Provider 有两个候选时显示两行。保留正式上线、后端开始提供、预计退役三种日期，来源未知留空 | 审阅近似名称、冲突、未确认能力和不可用项，确认后才加入公共名 |

运维矩阵展开后可以像下面这样读。各列是示意部署。「对话 A」和「对话 B」允许是两个不同家族，只有发布 `pkm-chat` 时才明确批准这种替换。

| 公共名 | 云端对话 A | 云端对话 B | 本地对话 | 向量部署 V1 | 主成员离线后 |
| --- | --- | --- | --- | --- | --- |
| `pkm-chat` | 首选 | 备选 |  |  | 请求满足 B 的工具及上下文能力时转 B |
| `pkm-private` | 固定官方 OpenAI |  |  |  | 官方端点不可用时报告失败 |
| `pkm-local` |  |  | 固定 |  | 保持本地阅读，零外发 |
| `pkm-embed` |  |  |  | 固定空间 V1 | 返回暂不可用，已有索引仍保留 |

管理端可在现有模型矩阵旁提供只读 `POST /api/gateway/routes/preview`。输入为公共模型名、操作、模拟调用方与请求特征，输出绑定 ID、可用或排除原因和策略版本。预览不推理、不消费配额、不推进轮换游标。公开列表、测试台和线上推理共享资格判断，测试台另保留管理员指定原始部署的诊断入口。四种对话协议的通过状态与工具、流、续接等细分能力分别展示。向量只验数值、维度及索引兼容，重排只验文档索引、相对次序及分值结构。[现有类型目录](../../internal/gateway/provider/model_inventory.go) · [现有测试返回检查](../../internal/gateway/server/test_result.go) · [Magpie 按类型发现的回归](https://github.com/yetone/magpie/blob/b704e4f9d835e410af35737b137cb6891c4f8391/internal/gateway/retrieval_listed_test.go)

**迁移先做影子比对。** 从已有 `ModelRoute`、`ModelPolicy` 和已注册 Provider 生成草案，保留现有优先级与固定语义。多对一归并、浮动版本、裸名和厂商前缀冲突进入待审列表。用脱敏的请求特征比较新旧候选，不重复发送推理。先为 PKM 专用密钥启用已发布名，旧客户端继续按原模式验收，随后逐个迁移现有别名。保留上一版配置与解析开关，回退不依赖恢复知识库或覆盖用量台账。

跨调用方开放前，沿用上一轮评审的验收项。普通密钥只访问数据面，管理操作单独认证。两把密钥的 Responses 续接、亲和与脱敏还原状态相互隔离，`store:false` 按调用方要求执行。原生 Gemini 向量和统一向量入口遵守同一预算与计量。将这些场景放进共享离线回归。[既有评审与待验收项](gateway-review-2026-11-20.zh-CN.md)

## PKM 的首个可用工作流

首批真实资料来自独立 `localkb` 仓库的 `dedao/`。站点实际配置 `janus.config.toml` 将它指定为文章根目录。在 `8834e1e4` 修订下有 19,111 份 Markdown；应用按原相对路径、行号和内容摘要只读引用。浏览器和 Mac 桌面共用这个工作区。导入或生成知识草稿时另写到 Front 所有的数据目录。向量索引和图像任务按资料权限另行发起。

首轮中文检索评估可从不同课程抽取概念释义、跨课程同义词和人名三类问题，人工标出可支持答案的段落。在相同切分下比较关键词、已安装的 Nomic 与 OpenAI 两个空间的 Recall@10 和出处正确率。若本地 Nomic 的中文召回不足，可在本机另建实验索引评估多语种开源模型 `qwen3-embedding:0.6b`，达标后再迁移。这一候选独立于当前两套预置。[Qwen 模型卡](https://huggingface.co/Qwen/Qwen3-Embedding-0.6B) · [Ollama 模型标签](https://ollama.com/library/qwen3-embedding:0.6b)

**让用户从两篇本地资料得到一条带原文定位的答案，并把选中的段落交给 Agent 整理为可审阅草稿。** 这条路径同时检验模型接入、检索质量、数据边界和本地工具权限。

1. **入库。** 先支持 Markdown 和含文本的 PDF。记录来源引用、内容摘要、版本、页码或标题锚点。用内容摘要、解析器版本和分块配置做幂等入库。源文件更新产生新修订，旧引用仍能指向当时的片段。
2. **检索。** 按资料库和权限先限定候选，再做关键词与向量召回、合并排名，按需调用重排。已有 PostgreSQL 的场景可先验证全文索引与 pgvector。用中英文书名、人名及跨语言问题测召回后决定分词和索引选型。界面显示实际采用的检索步骤，重排离线时仍可返回初排及出处。[pgvector 混合检索](https://github.com/pgvector/pgvector#hybrid-search)
3. **索引互通。** 每个索引记录向量空间 ID、模型修订、维度、归一化方式、距离度量，以及文档端和查询端的预处理版本。写入和查询要求一致的契约，两个维度相同的不同模型仍要分库。切换 `pkm-embed` 到新空间时并建新索引、验证召回、原子切换读指针，再按保留期处理旧索引。首批 OpenAI 与本地 Nomic 两个空间分别建索引、生成查询向量。需要两路同时召回时按文档标识做排名融合；各自的相似度只在本空间比较。每次写入先核对维度、前缀和模型修订，Ollama 滚动标签的摘要变化时暂停写入并建新空间。
4. **问答和写回。** 仅把获准的必要片段及引用 ID 交给模型。答案中的引文可以打开对应原件并定位。生成的摘要和 Agent 修改先保存为草稿，批准后写入新修订。资料删除或撤权时同步失效检索缓存、索引和可见引用。历史审计保留事件标识，展示仍受现行权限约束。
5. **私有资料。** 隐私等级覆盖解析、向量、重排、生成、Agent 工具和日志整条链路。只允许本地处理的任务使用受限密钥和经核实的本地模型。Agent 在本机启动仍可能请求云模型，执行器必须能实施该任务的网络和工具限制。能力不足时保留本地阅读和词法检索。

### 两种任务入口

| 路径 | 适合的工作 | 契约与可观测性 |
| --- | --- | --- |
| Front 直接调用 Gateway | 摘要、标签、向量、重排、带引用问答 | 记录任务 ID、公共模型名、提示词版本、来源和请求 ID。用量归 Gateway |
| Front 调用本地 Agent | 浏览指定目录、整理多份资料、更新草稿、运行用户允许的工具 | 保存 `run_id`、工作区、Agent/版本、原生 session ID、工具授权与产物。Agent 通过网关请求模型时关联同一次调用，原生供应商路径单独注明计量来源 |

本地执行器先提供启动、事件流、中断、结果四项，按适配器公布续接、工具批准等可选能力。队列保留任务状态和事件序号。重连按序号补读，中断或进程退出后核对原生会话及已写产物，再决定继续或新开任务。执行目录和工具权限由用户授权，写入正式知识库统一走 Front 的草稿确认接口。

### GeoTools、执行器和 Magpie 插件怎样对应

GeoPilot 的 `packages/geotools` 定义版本化能力、输入输出 schema、所需条件、副作用、时限、幂等键和对账能力。`packages/geopilot-runner` 是另一个可独立安装的包，主动出站领取任务，续租并在隔离目录运行子进程。对结果不明的外部写入，凭回执只读核对。应用拥有任务状态。对应源码位于 `geotools/contracts.py`、`geopilot_runner/daemon.py` 和 `geopilot_runner/tool_worker.py`。此处借鉴接口和运行方式，PKM 的能力实现放在自己的项目中。

| 边界 | 在 PKM 的落点 | 首个验收案例 |
| --- | --- | --- |
| GeoTools 的能力声明，对应 Magpie 插件声明工具与 schema | 在 `pkm-app` 中登记 `read_excerpt`、`search_notes`、`propose_note` 等内置能力。每项声明版本、权限、输入、输出、时限和副作用。在同一适配层映射到 CLI 或 MCP | 对同一份样本，CLI 与 MCP 读取同一片段，越过工作区的读取被拒绝 |
| GeoPilot runner 的会话与租约 | 执行器只领取匹配设备、工作区和能力版本的任务。携带 `run_id`、`attempt_id`、租约、输入摘要及取消信号。确认不足的能力不上报为可执行 | 设备断线时租约到期，旧进程迟交的结果不能覆盖新尝试 |
| Magpie 的插件宿主与 MCP 工具发现 | 工具用命名空间与版本登记，通过 MCP 提供给获准的 Codex、Claude Code、Pi。宿主负责启停、超时与取消，PKM 服务端根据已认证主体和工作区校验访问权限 | 停用一个工具后它从可用目录移除，已开始的写操作按任务回执核对 |
| GeoPilot 的副作用确认及只读对账 | `propose_note` 创建审阅草稿。正式入库由 Front 单次提交，操作 ID 和目标修订作为幂等依据。结果不明先查草稿或修订 ID | 写入完成后断线，再连接和重复上报只留一份草稿、一条已批准修订 |

Magpie 还支持 UI 插槽、策略插件和 Gateway 请求中间件。本期只采用工具注册、生命周期和可授权的 MCP 暴露。当前版本把可信调用方传到中间件和请求钩子的 `ctx.caller`，用户提供的同名标头会被清除。PKM 同样由宿主产生调用方身份，模型访问密钥留在 Gateway 或 Front 服务端，Agent 插件只拿给定任务所需的上下文。MCP 工具调用可返回长任务的 ID，由 Front 展示进度、取消和恢复。[Magpie 工具宿主](https://github.com/yetone/magpie/blob/b704e4f9d835e410af35737b137cb6891c4f8391/internal/plugin/tools.go) · [插件生命周期](https://github.com/yetone/magpie/blob/b704e4f9d835e410af35737b137cb6891c4f8391/docs/subsystems/plugin-runtime.md) · [调用方身份](https://github.com/yetone/magpie/blob/b704e4f9d835e410af35737b137cb6891c4f8391/internal/gateway/plugin_caller.go)

| 本地 Agent | 建议的第一条集成路径 | 升级条件 |
| --- | --- | --- |
| Codex CLI | 单次只读任务跑 `codex exec --json`，消费结构化事件 | 需要交互审批、多轮或中断时接 Codex App Server 的 stdio 协议，按安装版本协商。[非交互模式](https://learn.chatgpt.com/docs/non-interactive-mode) · [App Server](https://learn.chatgpt.com/docs/app-server) |
| Claude Code | `claude -p --output-format stream-json --verbose` 承载受限任务，记录 session 和完成状态 | 需要双向审批时接 Agent SDK 的权限回调。第三方产品的认证按 Anthropic 官方 Agent SDK 规则设计，使用受支持的 API 认证或明确取得的授权。[CLI](https://code.claude.com/docs/en/headless) · [Agent SDK 认证](https://code.claude.com/docs/en/agent-sdk/overview) |
| Pi Coding Agent | `pi --mode rpc` 运行子进程，通过 stdin/stdout 上的 JSONL 对接命令、响应与会话事件 | 按实际版本测试取消、扩展 UI 请求和断线恢复，支持的能力再对用户开放。[Pi RPC](https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/rpc.md) |

三个适配器分别走官方结构化接口。将来有多个适配器能可靠协商 ACP 时，再用 ACP 复用会话与授权层。MCP 适合让它们调用同一组知识工具，首批只需搜索资料、读取选定片段、提交草稿。工具调用沿用工作区与资料权限。[ACP 适用范围](https://agentclientprotocol.com/overview/introduction) · [MCP 架构](https://modelcontextprotocol.io/docs/learn/architecture)

## 从 Magpie 取哪些设计

| Magpie 的具体做法 | Nexus 或 PKM 的取舍 |
| --- | --- |
| 路由组作为一个模型名，调用密钥可影响组内策略，手动固定有优先权 | Gateway 吸收公开别名、固定成员和调用方策略。调用方可以收紧成本与隐私偏好，管理员定义候选上限。首版以显式成员和有序切换为主。[路由实现](https://github.com/yetone/magpie/blob/b704e4f9d835e410af35737b137cb6891c4f8391/internal/gateway/key_routing.go) |
| 目录可按 embedding、rerank 发现，回归还检查「按列出的 ID 实际调用」 | Gateway 为每个公开名验证发现、测试和实际路由的一致性，覆盖四协议及辅助模型，同时提供 Provider 无关的公共 ID。[检索模型回归](https://github.com/yetone/magpie/blob/b704e4f9d835e410af35737b137cb6891c4f8391/internal/gateway/retrieval_listed_test.go) |
| Agent 配置有连接、差异检测和断开流程。会话列表聚合原生会话与网关记录 | Front 先使用任务级配置。需要持久接线时才提供变更预览、恢复原值与漂移检测。用显式任务或会话 ID 关联记录，保留来源与实际调用方。[Agent 接线](https://github.com/yetone/magpie/blob/b704e4f9d835e410af35737b137cb6891c4f8391/docs/subsystems/agent-wiring.md) · [会话归属](https://github.com/yetone/magpie/blob/b704e4f9d835e410af35737b137cb6891c4f8391/docs/subsystems/gateway-sessions.md) |
| 记忆有可检查的源文件、可重建缓存和跨文件变更日志，可经 MCP 提供给不同 Agent | PKM 吸收原件优先、可重建索引、草稿与知识分层。通用插件市场、后台记忆提炼、跨设备同步等，等真实工作流证明需要后逐项引入。[记忆存储与索引](https://github.com/yetone/magpie/blob/b704e4f9d835e410af35737b137cb6891c4f8391/docs/subsystems/memory.md) |

Provider 认证优先使用官方 API Key 和明确支持的服务身份。引入委托 OAuth 前须能指明厂商允许的代理场景、凭据归属和受众，再实现授权范围、刷新、撤销与租户隔离。OAuth 技术规范解决凭据安全，代理服务的许可需由平台给出。Gemini 保留官方 API Key 和四协议，用户在 CLI 中登录的个人会话留在该 CLI。[Gemini 认证](https://ai.google.dev/gemini-api/docs/api-key) · [OAuth 安全实践](https://www.rfc-editor.org/rfc/rfc9700)

## 按可验收的增量交付

| 顺序 | 交付 | 退出条件 |
| --- | --- | --- |
| 1 · Gateway 公共名 | 写下最小契约，复用现有绑定与类型目录，实现公共名、精确绑定、影子解析和只读预览。先覆盖一个具体模型及 `pkm-chat`、`pkm-embed` | 标准客户端只传模型名。模拟主后端离线、同名异版、两把权限不同的密钥、私有请求和向量空间不符。预览与派发的合格集合一致，拒绝路径对上游零请求。保留 1.0+ 核心回归 |
| 2 · 网关矩阵与受控切换 | 交付已发布名和发现部署两个视图、按类型发现、版本化配置及实际请求追踪。在 pn51 先用单独测试密钥验收 | 四协议使用同一公共对话名，向量和重排分别通过对应探测。固定主后端失效按策略报错，停用、重启、退役日期未知和同 Provider 多部署均可解释。原客户端能按开关恢复旧解析 |
| 3 · Front 首个闭环与两种部署 | 建立独立 Front，完成两篇资料的导入、关键词与向量检索、带定位问答。交付独立启动和同机一键启动 | 同一份受控工作区在全本机与「Mac + pn51」各跑一次。重复入库零重复、旧引用可定位、缺重排仍可用、网关离线仍可读。用少量人工标注题对比关键词、混合检索和可选重排的 Recall@k 与引用正确率 |
| 4 · 本地 Agent | 先交付 Codex 的只读整理与草稿，再用同一组任务契约接 Claude Code、Pi。提供取消、权限确认、产物审阅 | 三种已安装适配器分别验收一次成功、一次取消和一次权限拒绝。中断重连不会重复写笔记，缺少某个 CLI 只影响该适配器。即使没有安装 CLI，Front 也能通过 Gateway 完成问答 |
| 5 · 有数据后优化 | 按部署与操作观测首内容延迟、失败类型、切换次数、费用及未知费用。评估调用方策略、资料库规模、跨设备执行器需求 | 回放实际脱敏请求特征并用批准的样本集验证。用请求成功率、P95 首内容延迟、每个完成任务的费用和检索质量衡量策略改善，再安排动态路由、桌面正式分发或同步 |

第一项开发建议从一个离线契约用例开始。同一个 `pkm-chat` 由两个已登记的模拟后端服务，普通请求能顺序切换。私有调用方只允许官方 OpenAI 或单独核准的本地边界。对仅限本地的请求，成员下线时保留离线阅读。同一份客户端代码分别指向独立 Gateway 和同机 Gateway，应得到相同的选择语义。以此约束路由器、模型目录、矩阵与 Front 的接口。
