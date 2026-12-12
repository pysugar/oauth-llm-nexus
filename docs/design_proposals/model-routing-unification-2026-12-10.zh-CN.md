# 模型路由统一方案：名字绑定、编译路由表与请求规划（2026-12-10）

> 范围：`internal/gateway/{provider,router,server}`、`internal/db`、`internal/ui/assets`、`cmd/nexus`
> 关系：取代 [目录快照方案](catalog-snapshot-routing-2026-12-10.zh-CN.md) 中关于路由器的部分（§4.1）。该文档的目录快照层（§3.2–3.5）、同步等待边界（§4.2–4.3）和目录指标（§7）保留，作为本方案的阶段 1。
> 关联：[控制台改版](console-redesign-2026-12-02.zh-CN.md) §4.1、[交接](handoff-2026-11-20.md) §7.1 第 5 项（只读路由预演）与 §7.3（同名模型首选后端）
> 实施状态（2026-12-12）　P1 已上线（`c1bbe0b` 至 `864d3d0`）。P2a 在 pn51 主动采样 5 次，全部 match（§9）。P2b 已上线（`3409c47`）。P3 已完成（`4b11e01` 至 `6498b69`），P4 已完成（`b274ba1` 至 `59e49e6`）。收尾（`e4ca6b1` 至 `b97dc25`）随后完成，本方案 P1–P4 全部上线，P5 按需。

---

## 0. 结论

显式路由和隐式匹配不应是两套代码路径，而是**同一个概念的两种绑定来源**：一个公开模型名，指向一组有序的后端模型。

把路由拆成两个时间尺度：

- **控制面（分钟级变化）**：后端配置、目录快照、显式绑定和策略。它们被**编译**成一张不可变的路由表，变化时整表重建。在当前规模下，整表重建只需毫秒，比精细失效简单可靠。
- **数据面（毫秒级）**：请求只做三件事：查表、按请求过滤、按策略和健康排序。整个过程是一个纯函数，产出计划和**决策轨迹**（每个候选被选中或跳过的原因）。

推理、模型列表、控制台视图、路由预演、测试台都调用同一个规划函数。现在散落在 7 处、各自「模仿路由器」的逻辑全部删除。

在名字的数据模型上只加一个开关和一种行：每个名字有「自动发现」开关；绑定行分为「成员」和「排除」。这样「调整一个自动发现名字的首选后端」不再需要把它冻结成手动别名。

不做规则引擎或流程图式路由。扩展点以过滤器、排序器和编译期规则的形式预留。

---

## 1. 第一性原理：路由回答四个问题

| 问题 | 输入 | 变化频率 | 应在哪一层解决 |
|---|---|---|---|
| **Q1 这个名字指向什么？**（绑定） | 显式绑定、策略、目录快照、后端注册表 | 分钟到天 | 控制面编译 |
| **Q2 这次请求能用哪些？**（资格） | 调用方权限、后端启停与凭据、协议、操作类型、text-chat 规则、联网搜索 | 每请求 | 数据面过滤 |
| **Q3 按什么顺序试？**（排序） | 策略、冷却与 key 健康、上下文与视觉需求、联网层级、会话亲和 | 每请求 | 数据面排序 |
| **Q4 失败怎么办？**（执行） | 上游响应分类、key 轮换、冷却 | 每次尝试 | 执行器（现有，不动） |

由此得出四条设计约束：

1. **Q1 不做 I/O。** 名字解析只读已编译的表。目录刷新是控制面的事（见阶段 1）。
2. **Q2 和 Q3 是同一个纯函数的两个阶段。** 它们输出带原因的轨迹。所有需要回答「会走哪、为什么」的地方都调用它，不再各自模仿。
3. **请求时状态和配置分开。** 冷却、启停、key 健康是活状态，在规划时读取，不编进表里。注册关系、绑定、目录内容才编进表。
4. **只读调用无副作用。** 列表、预览、控制台视图不得消耗冷却探测配额，也不得推进轮询计数。

---

## 2. 现状诊断（按四个问题对照）

### 2.1 Q1 绑定：两套语义、三层别名

| # | 现象 | 位置 |
|---|---|---|
| B1 | 显式路由和隐式发现是两条分支，优先级规则不同：显式按 priority，隐式按注册顺序，并分「精确层」和「规范化层」 | `router/router.go:142-219,230-287` |
| B2 | 「显式 vs 隐式」是全有或全无。想调整一个发现名字的首选后端，只能「保存为路由」（`HandleSyncModelFailover`），这会**冻结候选集**：之后新出现的后端不会加入，已下线的绑定留下，需要专门的清理接口 | `server/admin.go:572-634`、`admin.go:528` |
| B3 | 只有策略、没有路由的名字（policy-only），其策略会作用于隐式候选。这是隐藏语义，UI 无法表达 | `db/sqlite.go:401-414` + `router.go:143-148` |
| B4 | 第三层别名 `providers.yaml: model_aliases`（`MapModel`）：只能改文件，并且在匹配**之后**才改写，语义别扭；随附配置里没有使用 | `provider/provider.go:305-313` |
| B5 | 矩阵按规范化 ID 分组并显示「多后端」，但运行时规范化只在没有任何精确命中时才生效。UI 暗示的故障转移在运行时并不存在 | `admin.go:636-788` 与 `router.go:245-261` |
| B6 | 名字解析会同步刷新目录，而且不感知调用方（即性能问题的根源） | 见目录快照方案 §2 |

### 2.2 Q2/Q3：资格和排序散落各处，没有统一轨迹

- 资格判断分布在 `applyCallerPolicy`、`resolveTextChat`/`chatCatalogView.exclude`、`filterWebSearchCandidates`、`resolveAux`（端点类型）、`router.bucket`（冷却）、`Provider.Available()` 等 6 处，每处都有自己的错误出口。
- 排序一半在 `router.bucket`（健康分组），另一半在 `server/order.go:160`（策略、能力、联网、亲和）。

### 2.3 同一逻辑的多处模仿

`servingHealth`（`admin.go:941`）的注释直接写着它「mirrors Router.resolve」。同类的复刻还有：`activeBackend`、`buildModelViewWithData`、`HandleModelsMatrix`、`collectModelsForCaller`、`catalogIndex` 的别名回填（`model_catalog.go:87-108`）和 `writeChatModelDirectory`。每改一次路由语义，就要同步改 7 处。

### 2.4 副作用泄漏

`Cooldown.ProbeCandidate` 会写 `lastProbe`（`router/cooldown.go:129`）。`writeChatModelDirectory` 对每个模型调用 `Router.Resolve`（`server/models.go:196`），因此**列出聊天目录就可能耗掉冷却后端的探测配额**，真实请求反而拿不到探测机会。

### 2.5 遗留代码

`db.ResolveModelWithProviderForProtocol` 只被 `internal/proxy/handlers/openai.go`、`claude.go` 引用，而这两个处理器在 `cmd/nexus/main.go` 中未挂载。`/api/model-routes`（旧 CRUD）和 `/api/gateway/*` 同时操作同一张表，UI 两套都在用（`app.js:2308,2390`）。

---

## 3. 目标模型

### 3.1 概念

| 概念 | 定义 | 现有对应 |
|---|---|---|
| **Offering（后端模型）** | `(provider, upstream_id)`，来自目录快照或静态配置，带操作类型和元数据 | `ModelInfo` |
| **Name（公开名）** | 客户端使用的模型名 | `client_model` |
| **NamePolicy** | 名字级配置：`strategy`、`discovery`（自动发现开关） | `model_policies`（扩展） |
| **Binding** | 名字到 Offering 的显式行：`role=member`（成员，带 priority 和推理强度）或 `role=exclude`（排除某个后端） | `model_routes`（扩展） |
| **Entry（路由表项）** | 编译结果：名字 → 有序 Target 列表，以及元信息 | 新 |
| **Plan + Trace** | 规划结果：候选顺序，以及每个 Target 的决策和原因 | `router.Plan`（扩展） |

### 3.2 编译规则（Q1 的精确语义）

对每个名字 `n`：

```
mode(n) =
  policy.discovery 显式设置时         → 按设置（manual | auto）
  未设置且 n 有成员绑定               → manual   // 等同今天的显式别名
  其他                                → auto     // 等同今天的隐式发现（含 policy-only）

members(n)    = role=member 的绑定，按 (priority, id) 排序
excludes(n)   = role=exclude 的绑定的后端集合
discovered(n) = 按注册顺序遍历后端，其快照中 id == n 的 Offering   // 精确层

manual: targets = members
        若 members 全部指向未注册后端，且策略不是 pinned
           → 按 auto 处理并标记 stale_bindings          // 保留现有回退语义
auto:   targets = members ++ (discovered − excludes − 已在 members 中的 (provider, upstream))
```

P3 边界语义

- auto 名字先使用有序成员，再按注册顺序追加精确匹配。按后端和上游模型组成的二元组去重。排除只影响发现项，同后端的显式成员保留。目录新出现同名模型时自动重建，不需要改写配置。
- 命中带排除规则的名字后不走规范化回退。排除导致 targets 为空时，规划返回 404 `model_not_found`，Trace 记录 `excluded`，模型列表隐藏该名字，管理端 problems 视图保留它。
- 显式 manual 且没有成员时同样返回 404，不进模型列表，problems 标为 `empty_manual`。manual 忽略排除规则但保留存储，切回 auto 时重新生效。
- 两种模式下 pinned 都只使用第一个目标。非空 manual 的成员全部未注册且策略非 pinned 时按 auto 处理，标记 `StaleFallback`。未显式设置 discovery 且没有排除的旧名字保留原有分层查找语义。

规范化匹配（如 `deepseek-r1` → `deepseek-ai/DeepSeek-R1`）**不编译成表项**。它是名字查不到时的查询期回退，按后端逐家查预建索引，详见 §4.3。原因：它依赖客户端输入的原始大小写，并且只对非 published 请求开放。

后端的启停、凭据和冷却**不参与编译**，在规划时读活状态。注册关系参与编译，因为 stale 回退依赖它。

### 3.3 与现有行为的对应（兼容性证明清单）

| 今天的配置 | 新模型下的编译结果 | 行为 |
|---|---|---|
| 有路由的别名，无策略行或策略行未设 discovery | manual，targets = 路由 | 相同 |
| 策略行但无路由（policy-only） | auto + 该策略 | 相同 |
| 无任何配置的上游 ID | auto，targets = discovered | 相同 |
| 别名的路由全部指向未注册后端 | manual → 回退 auto，标记 stale | 相同（并在 UI 暴露） |
| pinned 别名 | manual，规划时只取第一个 | 相同 |
| `X-Nexus-Provider` / `provider/model` 前缀 | 查询期覆盖，不查表项（§4.3） | 相同 |
| `providers.yaml: model_aliases` | 编译时 `upstream = p.MapModel(id)` | 相同（标记为待废弃） |

新增、且只在用户主动操作后才出现的语义：

- **auto + 成员**：在某个发现名字上「设为首选」，只写一条 member 行，其余后端仍自动跟随目录。这解决 B2，也关闭交接 §7.3。
- **auto + 排除**：「不要用 openrouter 跑这个名字」。原来只能用 chat-hidden 标签（只对 text-chat 生效）或客户端 key 白名单绕过。

### 3.4 实施中确认的旧路径隐含语义（P2a，2026-12-12）

P2a 把旧路由器逐项复刻进规划器时，确认了下面 7 条文档没有写明的行为。P2a 复刻了全部行为；合成语料 60,480 次、pn51 真实语料 904,608 次比对均为零差异。P2b 单独修正了第 1 条。

| # | 旧路径的实际行为 | 位置 | 处置 |
|---|---|---|---|
| 1 | 冷却探测曾发生在调用方白名单过滤之前，被拒绝的请求可能消耗其他调用方的探测配额。 | `routing/planner.go`、`routing/aux.go` | **已修正**（`8f702b3`）。阶段 5 先过滤后端，阶段 7 再分组并探测。`TestDeniedCallerDoesNotSpendCoolingProbe` 覆盖聊天、嵌入和重排。 |
| 2 | 普通 Chat 不在路由阶段剔除协议不兼容的候选，由执行器在尝试时判定。 | `server/attempt.go` `executePlan` | 保留。提前过滤会改变 failover 顺序和错误优先级。规划器在 Trace 中把它记为阶段 3 的诊断信息（`Detail=protocol_unsupported`），不剔除候选。 |
| 3 | text-chat 先过滤调用方权限，再判断能力和隐藏规则。 | `server/text_chat.go` `classifyTextChat` | 保留。只影响「两种原因同时成立」时返回哪个错误码。§4.4 已按实际顺序更正。 |
| 4 | 嵌入和重排先走普通 Chat 解析，只有它给不出兼容候选时，才进入辅助模型目录发现；辅助目录可以同时保留精确和规范化候选。 | `router/embeddings.go` `resolveAux` | 保留。规划器 `routing/aux.go` 按同样顺序实现。 |
| 5 | 嵌入和重排没有独立的 Published 语义，也不经过 Chat 的 `orderPlan`。 | `resolveAux`、`server/embeddings.go`、`server/rerank.go` | 保留。text-chat 只覆盖对话，没有对应的嵌入目录需求。 |
| 6 | 非 pinned 别名的绑定全部失效时会回退到目录发现，但目录也未命中时返回 503 `no_available_backend`，不是 404。 | `router.resolve` 显式路由分支 | 保留（§11 第 3 条）。P4 在路由页「有问题」分组中提示这类名字。 |
| 7 | 只要可用后端里有精确命中，就不看规范化匹配；即使精确候选正在冷却，也不会改用其他后端的规范化名字。 | `router.resolveCatalogTier` | 保留，与 §4.3 的分层规则一致。 |

---

## 4. 架构

### 4.1 包结构

```
internal/gateway/provider/        目录快照层（阶段 1）：Snapshot、刷新调度、代际号
internal/gateway/routing/         新包，取代 router 中的名字解析部分
  table.go       Table/Entry/Target、编译器、版本号
  compile.go     Inputs → Table；纯函数，可单测
  planner.go     Plan(Request) → Plan + Trace；按阶段组合
  filters.go     资格阶段（Filter 接口及内置实现）
  order.go       排序阶段（从 server/order.go 迁出，依赖以接口注入）
  errors.go      轨迹 → 错误码映射（保持现有错误码与优先级）
internal/gateway/router/          保留执行期仍需要的：Cooldown、classify、KeysCooling
internal/gateway/server/          适配层：构造 Request、调用 Planner、执行
internal/db/                      只负责持久化：LoadRoutingConfig(tx)；不再持有全局缓存（阶段 2 末）
```

P2a 的实际落地（2026-12-12）：`routing/table.go`（编译器、版本、原子发布、合并重建）、`lookup.go`（前缀消歧、分层查询、目录等待）、`planner.go`（资格阶段与 Trace）、`aux.go`（嵌入和重排）、`order.go`（新旧路径共用的排序与冷却分组）、`compare.go`（计划等价判定）；`server/shadow.go`（影子比对）、`server/routing_inputs.go`（无凭据的路由输入导出）。编译、过滤和错误映射没有拆成 `compile.go`、`filters.go`、`errors.go`。`Candidate`/`Plan` 类型移到 `routing`，`router` 以类型别名引用，依赖方向是 `router` → `routing`。P2a 期间路由与策略仍从 `db` 全局缓存读取一致拷贝（`db.RoutingSnapshot`），`LoadRoutingConfig(tx)` 留到 P2b。

### 4.2 数据结构（示意）

```go
type Table struct {
    Version   uint64
    BuiltAt   time.Time
    Inputs    InputStamp            // routes 版本、注册表版本、各后端快照代际，用于诊断与 ETag
    Providers []ProviderSlot        // 注册顺序；含指向不可变目录快照的指针及就绪状态
    names     map[string]*Entry     // 精确名字（大小写敏感，与今天一致）
    listed    []*Entry              // /v1/models 的固定输出顺序：别名按名排序，再按后端顺序列发现名
}

type Entry struct {
    Name     string
    Mode     Mode       // Manual | Auto
    Origin   Origin     // Alias | Discovered | PolicyOnly | StaleFallback
    Strategy string
    Targets  []Target   // 编译后的顺序
    Excluded []string   // 供 UI 展示
    Stale    []uint     // 指向未注册后端的绑定 ID
    Siblings []string   // 规范化等价的其他名字（只用于 UI 建议，不参与路由）
    Rev      uint64     // 该名字配置的修订号（乐观并发）
}

type Target struct {
    ProviderIdx int      // 指向 Table.Providers
    Upstream    string
    Source      Source   // Member | Discovered
    RouteID     uint     // Member 才有
    Priority    int
    Effort      string   // 成员级推理强度
    Ops         OpSet    // 来自快照；成员且快照无此 ID 时为 Trusted（不做类型过滤，与今天一致）
}

type ProviderSlot struct {
    P       *provider.Provider
    Snap    *provider.CatalogSnapshot // 阶段 1 的不可变快照：exact/fold/canon/canonFree/byOp 索引
    State   provider.CatalogState     // Fresh|Stale|Cold|Unavailable
}
```

读路径：`atomic.Pointer[Table]`。`Entry` 和 `Target` 在发布后不可变。

### 4.3 查询（Q1 运行期）

```
lookup(name, mode):
  1. 覆盖：header 指定后端，或 name 形如 <provider>/<rest>，且按今天的消歧规则判定为前缀
     → 单 Target（Forced）。消歧规则只读 Table 和 Snapshot。
  2. e := names[name]；存在 → 返回 e
  3. mode == Published → 未命中
  4. 规范化回退：按注册顺序，对每个后端查
     Snap.fold[lower(name)] → Snap.canon[canon(name)] → Snap.canonFree[canon(name)]
     （与 matchCanonicalInList 的优先顺序逐项一致），合成临时 Entry（Auto, Origin=Canonical）
  5. 仍未命中 → 交给 §4.6 的冷启动与未命中处理
```

精确层和规范化层的分隔要和今天一致：只要**可用**后端里有精确命中，就不看规范化。名字存在于表中、但所有 Discovered Target 的后端都不可用时，必须继续走第 4 步（今天 `Registry.Available()` 就是这样过滤的）。规划器用 `tierAvailable(e)` 判断，规则写死在一个函数里，并配专门的测试。

### 4.4 规划器（Q2 + Q3）

```go
type Request struct {
    Name             string
    Kind             Kind               // Chat | Embedding | Rerank
    Protocol         ir.Protocol
    Caller           CallerPolicy       // AllowsModel / AllowsProvider
    ProviderOverride string             // X-Nexus-Provider
    Mode             LookupMode         // Full | Published | Inventory(测试台)
    TextChat         *TextChatView      // 非 nil 时启用 text-chat 规则
    WebSearch        *ir.WebSearchConfig
    HasTools, FirstParty bool
    Hints            OrderHints         // 估算 token、是否有图、session、是否工具续轮
    Wait             time.Duration      // 冷启动/未命中的目录等待预算；0 = 只读快照
    DryRun           bool               // 不消耗探测配额、不推进轮询计数
}

func (p *Planner) Plan(ctx context.Context, req Request) (*Plan, *ir.GatewayError)
// Plan.Trace: []Decision{Target, Stage, Outcome(selected|skipped|demoted|promoted), Reason, Detail}
```

阶段的顺序固定，这也是错误优先级（与今天一致）：

| 序 | 阶段 | 现有代码来源 | 跳过原因码 |
|---|---|---|---|
| 0 | 名字权限 `AllowsModel` | `checkCallerModel` | → 403 |
| 1 | 查询 + 分层 | `router.resolve` | `model_not_found` / `model_catalog_unavailable` |
| 2 | 后端状态：注册、启停、凭据 | `router.go:154-164` | `not_registered`、`disabled`、`no_credentials` |
| 3 | 操作类型和端点 | `resolveAux`、`TargetFor` | `kind_unsupported`、`protocol_unsupported` |
| 4 | text-chat 规则 | `classifyTextChat` | `capability`、`provider`、`model`、`pattern` |
| 5 | 调用方后端白名单 | `applyCallerPolicy` | `caller_denied` → 403 |
| 6 | 联网搜索 | `filterWebSearchCandidates` | `web_search_unsupported` |
| 7 | 健康分组：健康 / key 冷却 / 冷却（探测） | `router.bucket`、`pickCoolingProbe` | `cooling`、`keys_cooling`、`probe` |
| 8 | 策略 | `orderPlan` switch | — |
| 9 | 能力降级（上下文、视觉） | `orderPlan` rank | `demoted:context`、`demoted:vision` |
| 10 | 联网层级 | `orderPlan` | `demoted:web_tier` |
| 11 | 会话亲和 | `orderPlan` | `promoted:affinity` |

注：今天的 `checkCallerCap`（花费上限）介于 5 和 6 之间。它和路由无关，留在 server 层原位置，不进规划器。

更正（P2a，2026-12-12）：上表序号是 Trace 中使用的阶段编号，但旧路径的实际执行顺序有三处不同，P2a 保留了实际顺序，详见 §3.4：

- P2b 已将调用方白名单过滤（阶段 5）移到健康分组和冷却探测（阶段 7）之前。
- text-chat 先执行阶段 5，再执行阶段 4（§3.4 第 3 条）。
- 普通 Chat 的阶段 3 只记录诊断信息，不剔除协议不兼容的候选（§3.4 第 2 条）。

Filter 和 Orderer 都是接口，依赖（冷却、指标、元数据、亲和存储）通过构造函数注入。规划器单测不需要 HTTP 或数据库。

`DryRun=true` 时：阶段 7 用 `Cooldown.PeekProbe`（新增的只读版本），阶段 8 的 rotate 不推进计数。列表、预览、控制台一律使用 DryRun。

### 4.5 编译器

- **输入**：`Registry`（顺序、注册关系、`MapModel`、`IncludeNonChat`、`NoChat`）、各后端 `CatalogSnapshot`、`RoutingConfig`（路由、策略，由 db 一次事务读出）。
- **触发**（全部调用同一个 `Rebuild()`）：路由或策略写入（**在写事务提交后同步重建**，以保证管理端响应读到新状态）；目录快照发布；`Registry.Reload`；静态模型变化；`include_non_chat` 切换。
- **并发**：重建由单个互斥锁串行化。读方无锁，读 `atomic.Pointer`。快照发布可能密集到达（启动时 8 家），用「脏标记 + 单个后台 goroutine」合并，最多每 100 ms 重建一次；写路由时直接同步重建。
- **代价**：约 15 个后端 × 约 300 个模型 + 几十条绑定，构建为亚毫秒到毫秒级，内存为数百 KB。**整表重建**，不做增量，也不做表项级失效。验收时用基准测试给出数字。
- **版本**：`Table.Version` 单调递增。控制台响应带上它，便于诊断「我看到的是哪一版」。

### 4.6 冷启动与未命中（与目录层的衔接）

沿用目录快照方案 §4.2–4.3 的预算和返回语义。在新结构里，它们落在规划器的阶段 1：

```
lookup 未命中 且 req.Wait > 0：
  waitSet := 调用方允许、且 State ∈ {Cold} 的后端
           ∪ 调用方允许、快照年龄 ≥ 60s、不在退避期的后端（未命中刷新）
  Catalog.Await(waitSet, budget) → 期间若有快照发布，编译器会重建
  读取新 Table，重做 lookup
  仍未命中：waitSet 中仍有 Cold 的 → 503 model_catalog_unavailable；否则 404
```

已在表中的名字永远不等待。这是阶段 1 的核心验收点，在新结构里由「查表成功即返回」天然保证。

### 4.7 各入口如何调用

| 入口 | Request 关键字段 | 说明 |
|---|---|---|
| 推理（四协议） | Kind=Chat, Mode=Full, Wait=3s, Caller | 取代 `resolveRequestPlan` + `applyCallerPolicy` + `filterWebSearchCandidates` + `orderPlan` |
| 嵌入、重排 | Kind=Embedding/Rerank | 取代 `resolveAux` |
| text-chat 发送 | Mode=Published, TextChat=view | 取代 `classifyTextChat`/`resolveTextChat` |
| `/v1/models` 等列表 | 不逐个规划：遍历 `Table.listed`，按 `AllowsModel` 和「至少一个 Target 通过阶段 2/5」过滤 | 输出顺序与今天一致 |
| 聊天目录、text-chat 目录 | 对 listed 逐个 `Plan(DryRun, Wait=0)` | 不再消耗探测配额（修复 §2.4） |
| 控制台名字视图、健康、「现在会走」 | `Plan(DryRun)` + `Entry` | 删除 `servingHealth`、`activeBackend` 和 `buildModelViewWithData` 的路由部分 |
| 路由预演（新） | 指定 key、协议、Kind、stream/联网/有图，`DryRun` | 返回完整 Trace |
| 测试台 | Mode=Inventory，或用候选 ID 强制 | 保留「先验证再派发」 |
| 矩阵、模型目录 | 只读 Table 和快照，不规划 | 规范化分组只出现在目录页 |

---

## 5. 数据模型与 API

### 5.1 Schema（最小变更，无数据迁移）

- `model_policies` 增加 `discovery TEXT NULL`：`NULL` 表示按 §3.2 推导，即今天的行为；`'manual'` / `'auto'` 表示显式设置。
- `model_routes` 增加 `role TEXT NOT NULL DEFAULT 'member'`：`'member'` 或 `'exclude'`。exclude 行的 `target_model` 为空字符串，沿用现有唯一索引 `(client_model, target_provider, target_model)`。
- 现有数据**不需要迁移**：新列取默认值时，编译结果与今天逐项相同。P3 已通过两份 P2b 黄金快照回放。回滚至 `sha-3409c4790df4` 必须同时恢复部署前的数据库，以免旧程序误用 exclude 行。
- `db` 包的全局缓存 `orderedRoutesCache`/`modelPolicyCache` 在阶段 2 末移除，由 `LoadRoutingConfig(tx)` 加编译器取代。

### 5.2 名字文档 API（新）

把一个名字的全部配置当成**一份小文档**整体读写，用修订号做乐观并发。这样就不需要用 6 个细粒度端点拼装状态，也就不会出现顺序不一致需要回 409 的问题。

```
GET    /api/gateway/routing/names?view=aliases|auto|multi|problems&q=   摘要列表（来自 Table）
GET    /api/gateway/routing/names/{name}                                 Entry + DryRun Plan + Trace + rev
PUT    /api/gateway/routing/names/{name}   If-Match: "<rev>"
       { "strategy": "failover", "discovery": "auto"|"manual"|null,
         "members":  [{ "provider": "openai", "model": "gpt-6-luna", "reasoning_effort": "" }],
         "excludes": ["openrouter"] }
       → 单事务替换该名字的策略与全部绑定；同步重建；返回新视图
DELETE /api/gateway/routing/names/{name}                                 同样要求 If-Match，删除策略与绑定（回到纯发现）
POST   /api/gateway/routing/preview                                      { name, key_id, protocol, kind, stream, web_search, images } → Plan + Trace
GET    /api/gateway/routing/catalog                                      各后端快照状态、年龄、退避、最近错误
```

GET 详情同时返回 `config`、`entry`、`plan`、`trace` 和 `rev`。新建名字先 GET，使用 404 响应中的空配置 ETag。PUT 和 DELETE 缺少 If-Match 返回 428，修订号过期返回 412。名字中的斜杠可编码为 `%2F`。预演支持 `text_chat`、`provider`、`tools` 和 `input_tokens`，采用 DryRun 和零等待。

P4 已删除旧路由写端点和按行管理的 CRUD。名字文档为唯一写入口，另有 `POST /api/gateway/routing/cleanup` 按名字返回清理的失效行数。保留模型列表和矩阵。

---

## 6. 控制台（路由页）

延续 12-02 改版的主从布局，但信息架构改为以「名字」为中心，不再区分「显式」和「目录」两类页面。

```
┌ 模型名 ──────────────────┐ ┌ gpt-6-luna   [自动]  策略 故障转移 ▾   测试  预演  ⋯ ┐
│ 🔍 全表搜索（至少两字）      + │ │ ● 正常：请求先到 #1 openai → gpt-6-luna   │
│ [我的别名][已调整][多后端][有问题] │ │                                                    │
│ 我的别名 (16)              │ │ 实际顺序                         自启动以来成功率  p50   来源    │
│  ● pkm-chat   2 → openai   │ │ ⠿ 1 openai  gpt-6-luna           99%   1.8s  固定 ⋯   │
│ 已调整 (3)                 │ │   2 azure   gpt-6-luna           97%   2.3s  自动 ⋯   │
│  ● gpt-6-luna 2 → openai   │ │   ─ 已排除 openrouter                       [恢复]   │
│ 多后端 (8) · 有问题 (2)     │ │ [✓] 自动加入目录中新出现的同名后端                       │
│ ───────────────────────    │ │ 同类模型（规范化等价，仅建议）：nvidia/gpt-6-luna [加入] │
│ 目录：8 家就绪 · 最旧 6 分钟 │ │ ▸ 路由预演：密钥[hermes▾] 协议[Responses▾] [联网][有图] │
│       anthropic 刷新失败 ⚠  │ │   #1 选中 · #2 跳过：caller_denied                    │
└────────────────────────────┘ └──────────────────────────────────────────────────┘
```

要点：

- **一个开关取代两种对象。**「自动加入新出现的后端」即 `discovery`。自定义名字（上游并不存在的名字，如 `pkm-chat`）没有发现目标，开关自然无效，默认关闭。
- **行内操作只表达意图**：拖动排序、「固定在前」写 member 行，「排除」写 exclude 行，「恢复」删除 exclude 行。前端在本地修改名字文档，再一次 PUT 提交，不再连续调用多个接口。
- **「实际顺序」来自 DryRun Plan**。健康横幅、徽标和来源都由服务端轨迹给出，前端不再推断。
- **左栏分组按语义**：我的别名（manual）、已调整（有配置的 auto 名字）、多后端（运行时 Target ≥ 2，**不再按规范化分组**，修复 B5）、有问题（失效绑定、手动空名字、排除后为空或全部不可用）。纯发现的单后端名字默认隐藏，可以搜索到。
- 名字搜索使用 `view=all&q=…`，最多 50 条。统计按后端和上游模型聚合，显示启动或重置以来的调用数、成功率、p50（毫秒桶，最大 600 秒）。草稿顺序与已保存的预演分开显示。
- **目录状态条**放在左栏底部，数据来自阶段 1：解释「为什么某个名字刚出现或消失」。
- **路由预演**：选定密钥、协议和请求特征后，逐行显示选中、跳过、降级的原因。只读，对应交接 §7.1 第 5 项。
- **联动**：目录页的「加入路由 / 设为首选」直接 PUT 名字文档；测试台卡片额外显示路由阶段耗时（来自同一次调用的 `route_us` 与 `catalog_wait_ms`）。

---

## 7. 扩展点（本方案不做，但结构上已就位）

| 未来需求 | 落点 |
|---|---|
| 按 key 覆盖路由（LiteLLM 式 key 级 router settings） | 规划器阶段 1 后加一个 Overlay Filter，或在 Request 上带 overlay；表不变 |
| 按能力的虚拟名字（如 `auto:vision`，对应 PKM `requires`） | 编译期规则：从快照元数据生成 Entry（Origin=Virtual） |
| 声明式导入导出（PKM presets、配置即代码） | 名字文档就是导入导出格式；`pkm_model_presets.json` 的 members 和 strategy 可以直接映射 |
| 成本或吞吐感知排序 | 新增 Orderer，与 fastest/usage 并列 |
| 目录快照持久化（重启恢复） | 只影响 ProviderSlot.Snap 的来源，编译器和规划器不变 |
| 加权分流、灰度 | 新策略（Orderer）；Target 增加 weight 字段 |
| 路由变更审计与撤销 | 名字文档天然可序列化，可以保存最近 N 版并支持回滚 |

不做：条件表达式规则引擎、可视化流程图。在当前用户规模下，这些的复杂度远高于收益，而且会破坏「一个名字一份文档」的可解释性。

---

## 8. 兼容性与风险

| 项 | 处理 |
|---|---|
| 路由语义回归 | 阶段 2 是**纯重构**：黄金等价测试，加生产影子比对（§9） |
| 错误码与优先级 | 阶段顺序 = 今天的检查顺序；`errors.go` 集中映射，并有逐项测试 |
| 列表输出顺序 | 编译时固定 `listed` 顺序，用黄金测试比对 `/v1/models` 全量输出 |
| 精确层和规范化层的细节（大小写、`:free`、带命名空间的 ID、不可用后端视为不存在） | `tierAvailable` 与快照索引分别有表驱动测试，对照旧的 `matchCanonicalInList` |
| 显式绑定的模型不在目录中 | 成员 Target 标为 Trusted，不按操作类型过滤（与今天一致） |
| 旧 API 的客户端（控制台以外的脚本） | P4 切换 UI 时同步切换脚本并删除旧端点 |
| 遗留代码删除 | 先确认依赖 `ResolveModelWithProvider*` 的处理器未挂载、测试不依赖，再删除。引用不止 `proxy/handlers/openai.go`、`claude.go`，还有 `genai.go`、`responses.go`、`test.go` 和 `db/sqlite_test.go`（P2a 时核对） |

---

## 9. 验证策略

1. **黄金等价语料。** 新增一个只读诊断端点，导出 pn51 的路由输入（注册顺序、各后端模型 ID 与类型、绑定、策略；**不含 key 和端点凭据**），作为 `internal/gateway/routing/testdata/` 夹具。语料包括：全部名字、大小写变体、规范化变体、前缀形式、`:free` 变体、随机未知名字。每个名字分别在若干调用方白名单 × 冷却状态 × 协议 × Kind 组合下，比较旧路由器（阶段 1 后已不阻塞）与新规划器的候选 `(provider, upstream, source, effort)` 序列和错误码。要求**完全一致**；如有差异，必须列入 §3.3 并经确认。
2. **生产影子比对。** 在 pn51 上用 P2a 主动采样。出现任何 mismatch 即停止发布。
3. **规划器单测。** 每个阶段独立测试，冷却、指标、元数据、亲和用假实现。DryRun 不改变 `Cooldown` 或轮询计数（断言状态前后相等）。
4. **编译器基准测试。** 15 个后端 × 500 个模型 + 100 条绑定时，重建 < 5 ms；查找 + 规划 p99 < 50 µs。
5. **阶段 1 的验收全部保留**（慢 `/models`、并发过期、全冷启动、首次未命中、配置切换、权限收紧、同名故障转移）。
6. **新语义测试**：auto+成员（新后端出现后自动跟随）、auto+排除、名字文档 PUT 的修订号冲突、stale 回退、policy-only。
7. **UI**：Playwright 冒烟测试覆盖路由页的固定在前、排除、恢复、切换开关、预演；断言页面上的「实际顺序」与 `POST /routing/preview` 一致。

P2a 的实际结果（2026-12-12）：

- **黄金语料。** 导出端点为 `GET /api/gateway/routing/inputs`，与其他 `/api/gateway/*` 管理接口使用相同的访问控制。仓库只提交合成语料（140 个名字 × 432 种组合 = 60,480 次比对）。pn51 的真实语料只存放在本地被 git 忽略的 `internal/gateway/routing/testdata/local/pn51.json`（2,094 个名字，904,608 次比对），由 `TestRoutingGoldenLocal` 读取，文件不存在时跳过。两份语料均零差异。组合维度：调用方白名单 3 × 冷却状态 3 × 协议 4 × Kind 3 × Mode 2 × header 覆盖 2。
- **P2a 影子比对。** 指标名改为 `nexus_route_shadow_total{kind,result}`，result 取 `match`、`mismatch`、`skipped_wait`、`skipped_stale_table`、`skipped_forced`。影子计划在旧路径之前、以 `DryRun=true`、`Wait=0` 计算，因此探测配额和 rotate 计数仍由旧路径消耗。以下情况跳过比对：需要等待目录；旧路径实际等待过目录；Table 落后于当前快照代际或路由版本；测试台强制计划；被花费上限提前终止的请求。差异日志 `[RoutingShadow]` 每分钟最多 5 条，不记录调用方、key 或请求体。影子计算和旧路径之间有极短的间隔，rotate、usage、fastest 策略的计数或分数，以及冷却、亲和状态，可能在这段时间内变化，造成假差异；pn51 目前只有 failover 和 pinned 策略。
- **基准测试**（Apple M1 Max，15 × 500 + 100 条绑定）：重建 1.27 ms，查找 + 规划平均 2.0 µs、p99 5–6 µs。

**P2b 验证**

- 2026-12-12 19:10（UTC+8），pn51 的 `sha-158a56fea92a` 主动采样 5 次，全部 match。Hermes 自检 `gpt-6-luna` 两次和 Gemini 前缀调用一次计入 `chat=3`，另有 `embedding=1` 和 `text_chat=1`。全部 HTTP 200，零跳过、零差异，无 `[RoutingShadow]` 日志。
- 删除旧解析器前已冻结旧计划。合成和本地语料分别回放 60,480 和 904,608 次。按 §3.4 第 1 条调整预期后全部通过。无授权后端时分别有 636 和 32,776 例从冷却错误改为 403。仅获准后端处于冷却时分别有 28 和 56 例从返回候选改为 503。原始快照保留，真实语料及其快照仅存于被忽略的本地目录。
- 同一基准下，含 SQLite 事务读取的重建为 1.11 ms，规划平均 2.01 µs，p99 为 6.17 µs。

---

## 10. 分阶段实施

| 阶段 | 内容 | 可独立上线 | 删除的代码 | 状态（2026-12-12） |
|---|---|---|---|---|
| **P0 运维** | 给 Hermes 自检的两个模型加显式路由（可选） | 是 | — | 未做，P1 上线后不再需要 |
| **P1 目录快照层** | 按[目录快照方案](catalog-snapshot-routing-2026-12-10.zh-CN.md) §3.2–3.5、§4.2–4.3、§7 实施；路由器只做最小改动：查找只读快照，冷启动和未命中限时等待，I/O 按调用方限定 | 是，修复线上 7 秒 | `refreshLocks`、`recordError` 改写 `fetchedAt` 的做法 | **已上线**：`c1bbe0b`，收尾 `acd17b2`..`864d3d0` |
| **P2a 路由表 + 规划器并行** | `routing` 包、编译器、规划器、轨迹、DryRun、`PeekProbe`；黄金测试；影子比对；入口不切换 | 是，行为不变 | — | **已上线**：`91e1d6f`..`158a56f`，主动采样见 §9 |
| **P2b 切换并删除旧路径** | 全部入口按 §4.7 切换到规划器；`LoadRoutingConfig(tx)`；最后用一个单独的行为变更提交修正 §3.4 第 1 条 | 是，除最后一个提交外行为不变 | `servingHealth`、`activeBackend`、`buildModelViewWithData` 的路由部分、`resolveAux` 的发现部分、`router` 的名字解析、`db` 路由全局缓存、遗留 `ResolveModelWithProvider*`（见 §8） | **已完成**（`1e811ff` 至 `8f702b3`） |
| **P3 语义扩展 + 新 API** | `discovery`、`role` 两列；名字文档 API；预演 API；目录状态 API；缓存隐藏标签 | 是 | — | **已完成**（`4b11e01` 至 `6498b69`） |
| **P4 控制台** | 路由页按 §6 改版；目录页联动；测试台显示路由耗时 | 是 | 旧路由写接口、按行 CRUD 和单名字旧读接口 | **已完成**（`b274ba1` 至 `59e49e6`） |
| **P5 按需** | 快照持久化、key 级覆盖、虚拟名字、导入导出、加权 | — | — | — |


建议的提交粒度：每个阶段拆成 3–6 个原子提交，每个提交都能单独通过 `go test ./... -race`。

---

## 11. 已定稿的决策（2026-12-10）

1. **规范化等价不自动并入故障转移。** 只在 UI 中作为「同类模型」建议，由用户一键加入成员。理由：等价变体可能是不同版本，上下文长度和价格也不同；`:free` 端点可能保留提示词，与默认私有的隐私要求冲突。
2. **`providers.yaml: model_aliases` 保留读取、标记废弃。** 编译时继续生效，在 UI 只读展示，并提示改用名字文档。加载时若发现非空配置，输出一次废弃警告日志。
3. **manual 别名的绑定全部失效时，保留回退到自动发现。** 前提是策略不是 pinned。在路由页「有问题」分组中显式提示，Entry 带 `Origin=StaleFallback`。
4. **采用名字文档 PUT**，带修订号做乐观并发。所有者于 2026-12-12 决定保留独立的旧端点，不做适配，不加弃用头，P4 切换 UI 时已一起删除。

---

## 12. 给实施方的约束

- P2b 仅调整 §3.4 第 1 条。其他语义由冻结的黄金快照验证，部署门槛见 §9。
- 规划器是纯函数：除非 `DryRun=false` 且处于推理路径，否则不得写冷却、探测、轮询、亲和或用量状态。
- 名字解析和规划不得出现任何网络 I/O；目录等待只能通过阶段 1 的 `Catalog.Await`，并受 `Request.Wait` 约束。
- 不得引入以调用方或 key 为键的路由缓存。
- 阶段顺序和错误优先级必须与 §4.4 表一致；新增阶段只能追加到相应位置，并配测试。
- Table、Entry、Target 发布后不可变；任何修改都必须走 `Rebuild()`。
- 新指标只用低基数标签：`result`、`stage`、`reason`、`provider`，不带模型名或调用方。
