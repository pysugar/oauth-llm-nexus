# 模型目录快照化与路由解耦方案（第一版）

> 状态：本文的目录快照层（§3.2–3.5）、同步等待边界（§4.2–4.3）和目录指标（§7）作为 [模型路由统一方案](model-routing-unification-2026-12-10.zh-CN.md) 的阶段 1 实施。§4.1 的路由器流程只做最小改动，最终由统一方案的路由表和规划器取代。
>
> 实施结果（2026-12-12）：已上线，`c1bbe0b` 于 2026-12-10 部署到 pn51。Hermes 自检的网关总耗时从 9,479 ms 降到 1,810 ms，目录等待 0 ms，派发延迟 0.8 ms。与本文不同或在本文之后补充的部分：
>
> - **前缀消歧（§4.2 第三行）。** 按本文「未知时视为快照中不存在」实现后，`nvidia/nemotron-x` 在 openrouter 目录未就绪时被误路由到 nvidia。已改为：前缀没有任何正面证据时，并行等待调用方允许、尚无首份快照的后端，与后续发现共用同一个截止时间；截止后仍无法判定且仍有这类后端时，返回 503 `model_catalog_unavailable`，不按前缀猜测。
> - **列表的同步等待**固定为 5 s，与推理的 `NEXUS_CATALOG_SYNC_WAIT` 分开。
> - **请求日志**另加 `route_us`（微秒）；`route_ms` 继续写入，保持兼容。
> - **收尾提交**（`acd17b2`..`864d3d0`）：持久化的 provider 覆盖和 key 增删改为通过 `Catalog.ApplyProviderPatch` 应用；Gemini 原生透传动作接入调用记录和上游计时；后台刷新间隔可配置，`StartBackground` 返回结束信号，便于测试。

日期：2026-12-10
范围：`internal/gateway/provider`、`internal/gateway/router`、`internal/gateway/server`、`cmd/nexus`
目标：已知模型的推理请求不再等待任何上游 `/models` 刷新；保留显式路由优先级、隐式候选顺序、故障转移、冷却和客户端权限语义。

---

## 1. 结论

初步方向（按模型名读已发布的内存快照，目录刷新转后台，配置变更精准失效）正确，建议采纳，并补三点：

1. **刷新与请求上下文脱钩。** 目录刷新一律在独立的后台上下文里运行，用 singleflight 去重。请求只「加入等待」，并受自身预算约束。客户端断开或超时不能取消刷新，也不能把错误写进目录状态。
2. **按调用方权限限定 I/O。** 只读快照可以覆盖所有后端，这样保留现有 403 语义。会触发网络请求的同步发现只针对调用方允许的后端。
3. **区分三种未命中。** 「快照已过期」直接用旧快照；「冷启动 / 失效后尚无快照」在预算内限时等待，超时返回可重试的 503；「快照完整但确实没有」返回 404。只有第二种情况才返回 503。

第一版只用内存，加上启动预加载和周期后台刷新，不做持久化。每家后端保留现有索引，不建全局索引。

---

## 2. 现状根因（代码定位）

| # | 问题 | 位置 | 后果 |
|---|---|---|---|
| R1 | 隐式精确匹配**串行**遍历全部可用后端，每家 `HasExactModel → EnsureFresh` 在过期时同步刷新 | `router/router.go:230-244`，`provider/catalog.go:114-142,248-259` | 8 家都过期时串行刷新 8 次，对应 11:03:23–30 的刷新序列和约 7.6 s 差值 |
| R2 | 调用方权限在解析**之后**才过滤（`applyCallerPolicy`） | `server/server.go:298-304` | 刷新了调用方根本不能用的后端：推理刷新 8 家，而 Hermes 列表只刷新 3 家 |
| R3 | `Refresh` 直接使用请求上下文 | `provider/catalog.go:173` | 客户端 499 或超时会取消刷新，`recordError` 写入 `lastErr`，并把 `fetchedAt` 改成 60 s 后重试 |
| R4 | 刷新锁 `sync.Mutex.Lock()` 不感知上下文 | `provider/catalog.go:128-130` | 等待者无法在自身截止时间放弃，只能等持有者跑完（每把 key 10 s，Workers AI 分页 15 s） |
| R5 | 单家刷新没有总预算 | `catalog.go:169-243` | 多 key 轮换时，最坏情况是 key 数 × 10 s |
| R6 | 其他路径有同样的阻塞模式 | `router/embeddings.go:52,99-104`（嵌入/重排逐家 `auxModels→EnsureFresh`）；`router.go:332-377`（前缀消歧 `hasCatalogModel` 扫描全部后端）；`server/text_chat.go:64-66`；`server/models.go:196`（聊天目录对每个模型调用 `Resolve`）；`provider/workers_ai.go:154` | 修完主路径后仍有慢路径 |
| R7 | 管理端配置变更用请求上下文同步 `Refresh` | `server/admin.go:305-307,342` | 旧配置下启动的刷新如果更晚完成，会覆盖新配置的结果（例如 `free_only` 切换） |
| R8 | 路由解析和目录等待没有独立计时 | `server/prometheus.go` | 只能靠总耗时减去推理尝试耗时来推断 |

另外两点已确认的事实：

- **显式 DB 路由完全不访问目录**（`router.go:150-206`）。所以给常用模型加显式绑定，是新代码上线前可用的临时缓解（见 §10）。
- **上游 404/410 会故障转移，且不冷却**（`router/classify.go:136-142`）。因此用旧快照选中一个已下架模型的后端，代价只是一次快速失败，然后转到下一个候选。这是「允许使用旧快照」的安全基础。

---

## 3. 第一版架构

### 3.1 分层

```
L0 配置层（已在内存，按请求读取）
   ├─ Registry：后端顺序、启停、key、端点           provider/config.go
   ├─ 显式路由与策略缓存                             db/sqlite.go (orderedRoutesCache)
   ├─ 调用方权限（每请求解析，禁止做按调用方的缓存）  clientkey
   └─ 标签 / chat 规则（每请求读 DB，保持不变）
L1 每家后端的目录快照（不可变，原子替换）           provider/catalog.go
   └─ 上次成功的 inventory + 预计算索引 + 状态
L2 刷新调度器（后台）                               provider/catalog_refresh.go（新）
   └─ singleflight、并发上限、超时、退避、代际号、周期刷新
```

读路径（推理、列表）只读 L0 和 L1，不做任何同步 I/O。唯一例外是 §4 定义的「限时加入等待」。

### 3.2 内存索引：沿用每家后端的索引，不建全局索引

**推荐：每家后端一份不可变快照，内含预计算索引；路由时按 `Registry.Available()` 顺序逐家查 map。**

理由：

- 后端只有约 8–15 家，逐家 map 查找是纳秒到微秒级，和全局索引没有可感知的差异。
- 候选顺序、启停、冷却、调用方权限都是请求时状态。全局索引要么在每次启停、改顺序时重建，要么查完还得按这些状态重排，失效逻辑反而更复杂。
- 精确优先于规范化的跨后端语义（先查全部后端的精确匹配，再查规范化匹配）用逐家查找最容易原样保留。

全局索引在后端数量上到几十家、或需要「模型名 → 所有后端」的反查 UI 时再做。届时它只是 L1 快照的派生视图，不改变本方案的读写模型。

快照结构（示意，字段名可调整）：

```go
type catalogSnapshot struct {
    gen       uint64      // 产生该快照时的配置代际号
    fetchedAt time.Time   // 上次成功拉取时间；纯静态后端为构建时间
    static    bool        // 无 /models 端点，仅静态模型
    inventory []ModelInfo // 发现的全部类型（原 entry.inventory）
    routing   []ModelInfo // routingModels(inventory) 合并静态，保持原有顺序
    byID      map[string]ModelInfo // inventory ∪ 静态 inventory（ModelDetails 用）
    route     modelIndex  // 基于 routing 列表
    inv       modelIndex  // 基于 inventory ∪ 静态 inventory（测试台、嵌入、重排用）
}

type modelIndex struct {
    exact     map[string]struct{}
    fold      map[string]string // strings.ToLower(id) -> 列表中第一个 id
    canon     map[string]string // CanonicalModelID(id) -> 第一个非 ":free" id
    canonFree map[string]string // CanonicalModelID(id) -> 第一个 ":free" id
    // 嵌入/重排：可另建按 Operations 过滤后的 modelIndex，或在 inv 上附加 kind 过滤
}
```

`match(clientModel)` 的查找顺序是 `exact → fold[lower] → canon[c] → canonFree[c]`。构建索引时按原列表顺序遍历，先写入者生效。这样与 `matchCanonicalInList`（`catalog.go:284-311`）的结果**逐项等价**。必须用表驱动测试对比新旧实现在同一列表上的输出。

需要重建索引（无网络 I/O）的时机：`SetStaticModels`、`include_non_chat` 切换、`ModelCapabilities` 变化。

### 3.3 每家后端的目录状态

```go
type providerCatalog struct {
    snap        *catalogSnapshot // nil = 当前配置代际下从未成功
    gen         uint64           // 配置代际号，失效时递增
    attempted   bool             // 当前代际下是否已有一次尝试结束（成功或失败）
    lastAttempt time.Time
    lastErr     string
    failures    int
    nextRetry   time.Time        // 退避截止时间
    inflight    *refreshCall
}

type refreshCall struct {
    done    chan struct{}
    gen     uint64
    trigger string
    cancel  context.CancelFunc
    err     error
    published bool
}
```

对外的状态分类（读路径用）：

| 状态 | 条件 | 读路径行为 |
|---|---|---|
| `Fresh` | `snap != nil` 且 `age < TTL` | 直接用 |
| `Stale` | `snap != nil` 且 `age ≥ TTL` | 直接用旧快照；不在退避期且无在途刷新时，异步触发刷新（trigger=`stale_read`） |
| `Cold` | `snap == nil` 且当前代际**尚无尝试结束**（启动中或刚失效） | 符合 §4 条件时限时等待；超时按「未就绪」处理 |
| `Unavailable` | `snap == nil` 且当前代际已有尝试失败 | 视为「该后端没有此模型」，不等待；在 404 消息里列出，按退避自动重试 |

`fetchedAt` 只表示上次成功时间，不再像 `recordError`（`catalog.go:333-334`）那样借它实现 60 s 重试，改用显式的 `nextRetry`。

### 3.4 刷新调度器

- **singleflight（感知上下文）。** `c.refresh(p, trigger) *refreshCall`：同一后端已有在途调用时直接返回它，否则新建。等待方使用 `select { case <-call.done: case <-ctx.Done(): case <-timer: }`，替换现在的 `sync.Mutex`。
- **独立上下文。** 刷新使用 `context.Background()` 派生、带总超时的上下文，**不继承请求上下文**，也就不会被请求追踪记成推理尝试。
- **超时。** 单个 HTTP 请求保留 10 s，单家刷新总预算 20 s（覆盖多 key 轮换和 Workers AI 分页）。
- **并发上限。** 全局信号量 4。启动预加载、周期刷新和读时触发共用这个上限；管理端手动刷新也走信号量，但排队不受预算限制。
- **退避。** 失败后按 30 s → 60 s → 2 min → 5 min → 10 min（上限）重试，带 ±20% 抖动，成功后清零。失败**保留旧快照**。
- **代际号（防止晚到覆盖）。** 发起调用时记录 `gen`。发布结果时在锁内检查 `entry.gen == call.gen`，不一致就丢弃结果，并计入 `result="discarded"`。`Invalidate` 递增 `gen`、取消旧调用，并按需发起新调用。旧调用的等待者被唤醒后重新读状态；如果预算还有剩余，再加入新调用。
- **周期刷新。** 后台 ticker 每 60 s 扫描一次，对 `age ≥ TTL`（带抖动）、不在退避期、没有在途刷新的可用后端发起刷新（trigger=`periodic`）。这样低流量场景（如 3 小时一次的自检）的快照通常不超过 10 分钟，而且刷新始终在后台进行。
- **启动预加载。** 改为通过调度器对所有可用后端发起 `trigger=startup`，取代 `main.go:65-78` 里共享 10 s 上下文的直接 `Refresh`。启动期间的请求会加入这些在途调用。
- **旧快照无硬过期。** 用于路由时，旧快照最坏只会多一次上游 404 并转移到下一个候选，所以不设硬过期。通过指标和控制台展示快照年龄与 `lastErr`，并设置告警。

### 3.5 主动失效矩阵

| 变化 | 影响层 | 动作 |
|---|---|---|
| 显式路由、策略增删改 | L0 路由缓存（已有 `RefreshModelRouteCache`） | 目录不动。可选（延后）：目标后端处于 Cold 时异步预热 |
| 模型标签、chat 规则 | 每请求读 DB | 无 |
| 客户端权限收紧或放宽 | 每请求的 caller | 无。**约束：禁止引入以调用方为键的路由或目录缓存**，下一请求立即生效 |
| 后端启用 | Registry 标志 | 快照不动；若 Stale，异步刷新（trigger=`config`） |
| 后端停用 | Registry 标志 | 快照保留（`Available()` 已过滤），取消在途刷新 |
| `include_non_chat` 切换 | 快照的 routing 视图 | `gen++`，从现有 inventory 同步重建 routing 索引（无 I/O），再异步刷新 |
| `free_only` 打开 | 快照内容失效（ModelInfo 未保留价格，无法本地过滤） | `gen++`，**丢弃快照 → Cold**，取消在途刷新，异步刷新 |
| `free_only` 关闭 | 旧快照是子集，仍然安全 | `gen++`，保留快照（标为 Stale），取消在途刷新，异步刷新 |
| 增删 API key | 凭据 | `gen++`，保留快照（标为 Stale），取消在途刷新，异步刷新 |
| 端点、preset、协议、凭据来源变化（目前仅重启或 `Registry.Reload`） | 后端身份 | `Reload` 时计算指纹（端点 URL、模型列表 URL、协议、key 集合指纹、`free_only`、`include_non_chat`、`no_chat`）；有变化就丢弃快照并 `gen++`；删除已移除后端的条目；重建静态索引 |
| `static_models`、`model_capabilities` | 静态部分 | 重建索引 |

管理端 `PATCH` 的处理（`admin.go:305-307`）改为先 `Invalidate(p, kind)`，再 `RefreshNow`。`RefreshNow` 加入或发起调用，并用请求上下文等待结果，保留现有交互体验；刷新本身脱离请求，不会被关闭页面打断。`HandleRefreshProvider`（`admin.go:342`）同样改用 `RefreshNow`。

---

## 4. 读路径流程

### 4.1 推理：`Resolve`（OpenAI、Anthropic、Gemini、Responses 共用）

```
1. 显式覆盖（X-Nexus-Provider 或 <provider>/<model> 前缀）
   - 前缀消歧 shouldTreatAsProviderPrefix / hasCatalogModel：只查快照
   - 只有涉及的那一家处于 Cold 时，才对它单独限时等待
2. 显式 DB 路由：逻辑不变，零目录访问
3. 隐式发现（providers := Registry.Available()，顺序保持）
   A. 精确匹配：遍历全部 providers 的快照 route.exact（无 I/O）
      命中 → bucket() 构建候选（冷却和顺序逻辑不变）→ 返回
   B. 冷后端：cold := 调用方允许且处于 Cold 的 providers
      若非空且预算 > 0 → 并行加入或发起刷新，限时等待 → 对它们重做 A
      （保证「某家精确命中」优先于「另一家规范化命中」）
   C. 规范化匹配（publishedOnly 跳过）：遍历快照 route.fold/canon → 命中即返回
   D. 未命中刷新：eligible := 调用方允许、快照年龄 ≥ 60 s、不在退避期、尚未在本请求等待过的 providers
      若非空且预算剩余 → 并行加入或发起刷新（trigger=miss），限时等待 → 对它们重做 A、C
   E. 结论
      - 调用方允许的 providers 中仍有 Cold（本请求预算内未完成）→ 503 model_catalog_unavailable
      - 否则 → 404 model_not_found（消息附上 Unavailable 后端列表）
4. 调用方权限过滤 applyCallerPolicy：位置和语义不变
```

调用方范围的传递：`Resolve` 增加一个显式参数，例如 `router.Scope{AllowProvider func(string) bool; Wait time.Duration}`。也可以新增 `ResolveScoped`，旧签名保留为 `Scope{Wait: 默认}`。不要让 router 包从 ctx 里隐式读取 caller。

- 推理入口（`server.go:301`）：`AllowProvider = caller.AllowsProvider`，`Wait = 3s`。
- text-chat（`text_chat.go:54`）：`textChatCaller` 的权限，`Wait = 3s`。另外 DB 候选的 `EnsureFresh`（`text_chat.go:64-66`）改为「读快照；仅在 Cold 时对这一家限时等待」。
- 聊天目录、模型目录列表中逐个模型调用 `Resolve` 的地方（`models.go:196`）：`Wait = 0`，即只读快照。避免 180 个模型各触发一次未命中刷新。
- 测试台 `ResolveTest`：走同一流程，`Wait = testTimeout`，使用 inventory 视图。
- 嵌入、重排 `resolveAux`：`auxModels` 改为读快照的 inv 索引，未命中和冷启动处理同上。
- Workers AI 资格检查 `CheckWorkersModel`：**保持现有严格语义**，即当前代际有成功快照且最近一次尝试没有错误；只把阻塞等待换成「加入在途调用 + 限时」。原因是它涉及免费计划资格，不宜放宽。

### 4.2 什么时候保留同步发现

| 触发条件 | 涉及后端 | 最多等待 | 超时后的返回 |
|---|---|---|---|
| 隐式解析时，调用方允许的后端处于 Cold（启动预热中或失效后） | 仅这些 Cold 后端，并行 | 默认 3 s，与 D 共享同一请求预算；同时受请求 ctx 约束 | 精确或规范化已命中 → 正常返回；否则 503 `model_catalog_unavailable`，带 `Retry-After: 2` |
| 快照里没有该模型，且有调用方允许的后端快照年龄 ≥ 60 s | 仅这些后端，并行 | 同一请求预算的剩余部分 | 404 `model_not_found`（这些后端已有完整的旧快照，旧快照判定不存在；刷新在后台继续） |
| 前缀消歧或显式 provider 时，那一家是 Cold | 单家；**已更正**：前缀无正面证据时，改为等待调用方允许的全部 Cold 后端（见文首「实施结果」） | 同上 | ~~按现有消歧规则处理：未知时视为「快照中不存在」~~ 仍无法判定且仍有 Cold 后端时返回 503 `model_catalog_unavailable` |
| `/v1/models` 等列表，有调用方允许的后端是 Cold | 这些后端，并行 | 5 s（保持现值） | 见 §4.3 |
| 管理端手动刷新、PATCH | 单家 | 请求 ctx | 返回刷新结果（与现在一致） |
| 测试台 | 计划内后端 | `testTimeout` | 与现在一致 |

**已知模型（任一后端的快照精确命中）永远不会进入同步等待。** 这是核心验收点。

预算取 3 s 的理由：Hermes 的客户端超时为 12 s，推理首字节约 1.5–2 s。3 s 的上限即使在冷启动时也能留出足够的推理余量。这个值通过 `NEXUS_CATALOG_SYNC_WAIT` 可调，`0` 表示纯快照。

为了防止拼写错误的模型名刷屏：未命中刷新受「快照年龄 ≥ 60 s」限制，并且去重。同一后端每分钟最多因未命中刷新一次。

### 4.3 区分「不存在」和「未就绪」，避免客户端误缓存

- **推理**：只有「Cold 且本次预算内没等到」才返回 503 `model_catalog_unavailable`，错误类型按各协议的服务端错误编码，并带 `Retry-After`。兼容 SDK 会自动重试 5xx，也不会把 503 当作模型不存在。快照完整时才返回 404。后端一旦完成过一次尝试（哪怕失败），就转为 Unavailable，不再导致 503，避免长期坏掉的后端让所有拼写错误的请求都变成 503。
- **`/v1/models`、`/anthropic/v1/models`、`/v1beta/models`**：
  - 读快照；Stale 的后端照常输出，并在后台刷新。
  - 调用方允许的后端里有 Cold 的，先并行限时等待。仍有 Cold 时返回 200 的部分列表，同时加 `Cache-Control: no-store` 和 `X-Nexus-Catalog-Incomplete: <provider,...>`。
  - 如果调用方允许、带发现端点的后端**全部**仍是 Cold，并且没有显式别名可列，返回 503，**不返回空列表**。空列表最容易被客户端缓存成「没有模型」。

---

## 5. 兼容性取舍

| 变化 | 影响 | 处理 |
|---|---|---|
| 隐式候选集来自最多「TTL + 刷新耗时」之前的快照 | 上游新上线的模型：有一次未命中刷新兜底。已下架的模型：上游 404 后故障转移（已有逻辑） | 接受。可延后：候选来源为 catalog 且上游返回 unserved 404 时，触发一次异步刷新（hint） |
| 规范化匹配可能先于「过期后端新增的精确 ID」 | 只在 Stale 窗口内出现，且仅限规范化别名请求 | 接受，下一次刷新后自愈；Cold 后端仍会先等待（步骤 B） |
| 同步 I/O 只针对调用方允许的后端 | 模型只存在于**不允许且 Cold** 的后端时，原来是 403，现在是 404 或 503 | 接受（只出现在冷启动窗口）。快照存在时 403 语义不变 |
| 新错误码 `model_catalog_unavailable`（503） | 冷启动窗口里，原来是长时间阻塞，或刷新失败后返回 404 | 文档说明；SDK 会自动重试 |
| 列表接口可能返回部分结果 | 只在冷启动窗口 | 加 `no-store` 头和标记头；全部未就绪时返回 503 |
| 刷新失败保留旧快照并退避 | 与现在一致（`recordError` 本来就保留 models），只是把固定 60 s 改为指数退避 | — |
| 客户端取消不再写入目录错误 | 修复 R3 | — |
| Workers AI 资格检查 | 语义不变 | — |

---

## 6. 改动清单

### 6.1 第一版必须做

| 模块 | 改动 |
|---|---|
| `provider/catalog.go` | 引入 `catalogSnapshot`、`modelIndex`、`providerCatalog` 状态；`Snapshot`、`ModelEntries`、`ModelDetails` 改读快照；`HasExactModel`、`MatchCanonicalModel` 改为纯快照查询（或删除，改用新 API）；删除 `refreshLocks`；`recordError` 不再修改 `fetchedAt` |
| `provider/catalog_refresh.go`（新） | `refresh`（singleflight、独立上下文、信号量、20 s 总预算、退避、代际号）、`Await(ctx, providers, trigger, budget)`、`RefreshNow`、`Invalidate(p, kind)`、`StartBackground(ctx)`（周期 ticker 和启动预热）、观测钩子 |
| `provider/embeddings.go`、`workers_ai.go`、`model_inventory.go` | `auxModels`、`InventoryLookup`、`CheckWorkersModel` 改为读快照 + 限时等待 |
| `provider/provider.go`、`config.go` | `ApplyRuntimePatchOptions` 返回细分的失效类型（`include_non_chat`、`free_only` 开或关、key 变化、启用），而不只是 bool；`Reload` 计算指纹并通知目录 |
| `router/router.go` | 增加 `Scope`；`resolve` 按 §4.1 实现 A–E；前缀消歧和 `resolveExplicit` 只读快照；结论区分 503 和 404 |
| `router/embeddings.go` | `resolveAux` 使用同一套快照与等待逻辑 |
| `server/server.go`、`text_chat.go`、`test_plan.go`、`embeddings.go`、`rerank.go` | 传入调用方范围和等待预算 |
| `server/models.go` | 快照优先，Cold 时限时等待，部分结果加标记头，全部未就绪返回 503；逐个模型 `Resolve` 使用 `Wait=0` |
| `server/admin.go` | PATCH 和手动刷新改为 `Invalidate` + `RefreshNow` |
| `cmd/nexus/main.go` | 预加载改为 `Catalog.StartBackground`，并接上优雅停机 |
| `server/prometheus.go` + 请求日志 | 见 §7 |
| README / README_CN | 说明 `NEXUS_CATALOG_SYNC_WAIT`、新错误码和列表标记头 |

### 6.2 可以延后

- 持久化上次成功的目录，用于重启恢复（见 §8）。
- 上游 unserved 404 触发异步刷新（hint）。
- 显式路由保存后，若目标后端是 Cold，则预热该后端。
- 全局「模型 → 后端」索引和反查 UI。
- 控制台展示每家后端的快照年龄、状态、退避倒计时；测试卡片展示 `route_ms`。
- `NEXUS_CATALOG_TTL` 等更多可调参数。第一版用常量，只暴露一个 `NEXUS_CATALOG_SYNC_WAIT`。

---

## 7. 指标与日志（低基数）

标签取值都是有限枚举，`provider` 约 8–15 个，**不带模型名或调用方**。

| 指标 | 类型 | 标签 | 用途 |
|---|---|---|---|
| `nexus_route_resolve_duration_seconds` | Histogram | `path`∈{explicit,db,catalog,aux}，`result`∈{ok,not_found,catalog_unavailable,cooling,error} | 路由解析总耗时 |
| `nexus_catalog_wait_duration_seconds` | Histogram | `reason`∈{cold,miss,listing,admin,test} | 请求因目录被阻塞的时长（按请求计，不按后端） |
| `nexus_catalog_waits_total` | Counter | `reason`，`outcome`∈{completed,budget_exceeded,canceled} | 同步等待次数和超时次数 |
| `nexus_catalog_refresh_duration_seconds` | Histogram | `provider`，`result`∈{success,error,timeout,discarded} | 每家 `/models` 实际耗时 |
| `nexus_catalog_refreshes_total` | Counter | `provider`，`trigger`∈{startup,periodic,stale_read,cold,miss,config,admin}，`result` | 刷新来源与结果 |
| `nexus_catalog_snapshot_age_seconds` | Gauge（采集时计算） | `provider` | 快照新鲜度；Cold 时不输出该序列 |
| `nexus_catalog_models` | Gauge | `provider` | 快照中的模型数 |
| `nexus_catalog_refresh_inflight` | Gauge | — | 在途刷新数 |
| `nexus_gateway_dispatch_delay_seconds` | Histogram | `protocol` | **请求开始 → 第一次上游推理尝试发出**，是核心验收指标 |

实现约束：`provider` 包不引入 prometheus。目录对外暴露观测钩子（`OnRefresh func(RefreshEvent)`、`OnWait func(WaitEvent)`）和 `Stats()`，由 `server/prometheus.go` 注册 collector。

请求日志：在 `RequestLog` 中增加 `route_ms`、`catalog_wait_ms`、`catalog_wait_reason`（可空列，GORM 自动迁移），由 `callInfo` 带到 monitor。这样 11:03 那种分析可以逐笔精确拆分。

目录刷新日志：每次刷新结束输出一行，包含 provider、trigger、耗时、模型数、result 和截断后的错误；脱敏沿用 `p.SafeError`。

---

## 8. 持久化：第一版不做

内存 + 启动预热 + 冷启动限时等待已经够用：

- 重启很少（仅部署时），并行预热约 1–2 s（参考 `/v1/models` 首次耗时 1.65 s）。
- 预热期间到达的请求会加入在途刷新，最多等 3 s；超时返回可重试的 503。
- 显式绑定的模型完全不受影响。

满足以下任一条件时再做持久化：

1. 部署后 `nexus_catalog_waits_total{reason="cold",outcome="budget_exceeded"}` 持续非零。
2. 有后端的 `/models` 在启动时经常不可用或很慢（例如分页多的 Workers AI），导致它承载的隐式模型在启动后数分钟不可用。
3. 重启频率明显上升（例如自动更新或 OOM）。

届时的做法：用 SQLite 表 `provider_catalog_snapshots(provider_id, fingerprint, fetched_at, inventory_json)` 保存每次成功的结果。启动时只加载**指纹一致**的记录，作为 **Stale** 快照（不当作 Fresh），然后立即后台刷新。

---

## 9. 验收

### 9.1 自动化测试（`go test ./... -race`）

用 `httptest.Server` 模拟 `/models` 和推理端点，并给目录注入可控时钟（或可设置 `fetchedAt`）。

| 编号 | 场景 | 断言 |
|---|---|---|
| T1 | **慢目录**：快照 Stale，`/models` 睡 10 s | 已知模型 `Resolve` < 50 ms；推理端点收到请求的时刻**早于** `/models` 处理函数返回（用 channel 判定先后）；推理成功 |
| T2 | 目录报错：Stale 时 `/models` 返回 500 | 继续使用旧快照路由；`lastErr` 被记录；退避期内再次读取不触发新刷新；旧快照未被清空 |
| T3 | 并发遇到过期：50 个 goroutine 同时解析 | 每家 `/models` 恰好被调用 1 次；所有解析都不阻塞 |
| T4 | 全冷启动：`/models` 延迟 1 s / 10 s | 1 s：请求等待约 1 s 后成功。10 s：约 3 s 返回 503 `model_catalog_unavailable` 并带 `Retry-After`；刷新继续完成并发布；下一次请求成功。等待中客户端取消：刷新不被取消，也不写 `lastErr` |
| T5 | 首次未命中 | 快照年龄 > 60 s，上游新增 X → 本次请求在预算内找到 X。快照年龄 < 60 s → 立即 404，无 `/models` 调用。100 次拼写错误的请求 → 每家每分钟 ≤ 1 次刷新 |
| T6 | 配置切换与晚到覆盖 | gen1 的慢刷新在途时切换 `free_only` → gen2；gen1 结果晚到后被丢弃（`discarded`），最终快照来自 gen2。`include_non_chat` 切换后无需 I/O，routing 视图立即变化。`free_only` 打开后，Cold 期间不使用旧的付费模型快照 |
| T7 | 权限收紧 | 允许列表 [gemini]，模型只在 openai 的快照中 → 仍返回 403 `forbidden_by_key_policy`。openai 为 Cold 且不在允许列表 → 对 openai 的 `/models` 调用为 0。两次请求之间修改允许列表 → 立即生效 |
| T8 | 同名多后端故障转移 | A、B 都有该模型：顺序按注册顺序；A 冷却时 B 在前、A 兜底；A 返回 404 → 转到 B。旧快照里 A 仍列出已下架模型 → 上游 404 → 转到 B 成功 |
| T9 | 显式绑定 | 所有目录 Cold 且 `/models` 很慢时，DB 路由的请求不产生任何目录调用和等待 |
| T10 | 精确优先于规范化 | A（Fresh）有规范化命中，B（Cold）有精确命中 → 等 B，选 B |
| T11 | 列表 | Stale 时 < 50 ms 返回快照并后台刷新；部分 Cold 时带 `no-store` 和 `X-Nexus-Catalog-Incomplete`；全部 Cold 时返回 503 |
| T12 | 索引等价 | 对多组列表（含大小写、`:free`、带命名空间的 ID），新 `modelIndex.match` 的结果与旧 `matchCanonicalInList` 完全一致 |
| T13 | 回归 | 现有 `router_test.go`、`provider_test.go`、`server/*_test.go` 全部通过 |

### 9.2 线上验收（pn51）

部署后观察下一轮 Hermes 自检，以及至少 24 小时的数据：

- 单笔：`gpt-6-luna` 的「网关总耗时 − 推理尝试耗时」< 100 ms；请求日志中 `catalog_wait_ms = 0`。
- `histogram_quantile(0.99, sum by (le, protocol) (rate(nexus_gateway_dispatch_delay_seconds_bucket[1h])))` < 0.1 s。
- `sum by (reason, outcome) (increase(nexus_catalog_waits_total[24h]))`：`cold` 只出现在部署时间点附近，`budget_exceeded` 接近 0。
- `max by (provider) (nexus_catalog_snapshot_age_seconds)` 一般 < 15 min；对 > 1 h 设告警，表示某家持续刷新失败。
- `sum by (provider, result) (increase(nexus_catalog_refreshes_total[1h]))`：`periodic` 约每家每小时 6 次，`discarded` 只在配置变更时出现。
- 可选故障演练：临时加一个 OpenAI 兼容后端，指向本机慢 `/models` mock（睡 10 s），确认其他模型的推理不受影响。

---

## 10. 上线前的临时缓解（可选，不依赖代码改动）

在控制台为 Hermes 自检的两个模型添加显式路由（failover 策略，按现有隐式顺序列出目标后端）。DB 路由路径完全不访问目录，可以立即消除这 7 秒多的等待。

副作用：显式绑定会固定候选集，并在列表中让同名的发现条目让位（`models.go:59,104`）。新代码上线后可以按需删除这些绑定。

---

## 11. 实施顺序（建议拆成小提交）

1. **目录核心**：快照、索引、状态、singleflight、退避、代际号，以及 `RefreshNow`、`Invalidate`、`Await`。保留旧方法作为薄封装，测试 T2、T3、T6、T12。
2. **路由**：`Scope`、A–E 流程、503 与 404 的区分、前缀消歧和 aux 路径，测试 T1、T4、T5、T7–T10。
3. **服务端调用点**：推理、text-chat、列表、聊天目录、测试台、管理端，测试 T11。
4. **后台调度**：周期刷新和启动预热接入，并处理优雅停机。
5. **观测**：Prometheus 指标、请求日志字段、刷新日志。
6. **文档**：README 中的环境变量、错误码和标记头。

## 12. 给实施方的约束

- 读路径（推理、列表）中**不得**出现不受预算约束的阻塞调用；`EnsureFresh` 不得再出现在 `router` 和 `server` 的热路径中。
- 刷新**不得**使用请求上下文；请求取消不得写入目录错误状态。
- 不得引入以调用方或 key 为键的路由或目录缓存。
- 候选顺序必须来自 `Registry.Available()` 的顺序，并且只经过 `bucket()`、`orderPlan()` 调整；不得因为快照遍历方式而改变。
- 不改变显式 DB 路由、`pinned` / `failover` 策略、冷却与探测、`applyCallerPolicy` 的现有语义。
- 新增指标不得带模型名、调用方或 key 指纹等高基数标签。
