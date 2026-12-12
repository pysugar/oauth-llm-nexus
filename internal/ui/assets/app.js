// Standalone Magpie-inspired console for oauth-llm-nexus (/ui).
(function () {
  "use strict";

  const TEXT = {
    zh: {
      nav_providers: "后端与模型",
      nav_catalog: "模型目录",
      nav_routing: "路由",
      nav_tester: "模型测试台",
      nav_connect: "客户端接入",
      nav_logs: "调用日志",
      guide_model: "示例模型",
      nav_usage: "用量与成本",
      usage_title: "用量与成本",
      usage_sub: "持久化账本：每次调用的 token、缓存与按 models.dev / 自定义价格计算的成本（美元）",
      usage_requests: "请求",
      usage_errors: "错误",
      usage_input: "输入",
      usage_output: "输出",
      usage_cache: "缓存读/写",
      usage_cost: "成本",
      usage_latency: "平均延迟",
      usage_empty: "所选时间段内没有记录",
      usage_unpriced: "未定价",
      sync: "同步状态",
      clear_all_cd: "恢复冷却中的后端（{n}）",
      clear_cd_hint: "出错的后端和密钥会被暂时跳过（冷却）。点此让它们立即重新参与路由；密钥过期、余额不足等问题需先修复，否则下次调用会再次冷却。",
      providers_title: "可用后端",
      ready_count: "{n}/{total} 个后端可用",
      ready_stats: "{n}/{total} 可用 · {req} 次 · {tok} tok",
      free_only_hint: "OpenRouter 已默认开启仅免费模型过滤（free_only）。",
      refresh_models: "刷新模型",
      clear_cd: "立即恢复",
      endpoints: "接入端点",
      protocols: "原生协议",
      keys: "凭据状态",
      catalog_status: "目录同步",
      free_only_banner: "已开启仅显示免费模型（free_only: true），仅列出 0 费用文本模型；可在下方运行时开关直接切换。",
      sw_enabled: "启用后端",
      sw_free_only: "仅免费模型",
      workers_catalog: "仅显示 Cloudflare 托管且可使用 Workers Free 的模型。每日额度由 Cloudflare 账户共享，Workers Paid 超额按量计费。",
      sw_include_non_chat: "客户端目录包含非对话模型",
      lbl_prefer_proto: "首选协议",
      add_key_placeholder: "追加 API Key…",
      btn_add_key: "+ 添加",
      lbl_key_strategy: "Key 调度策略",
      remove_key_confirm: "从内存密钥环移除 {masked}？",
      key_active_tag: "当前",
      provider_updated: "已更新 {id} 配置",
      stats_title: "实时用量与延迟指标",
      reset_stats: "重置统计",
      stats_reset_ok: "已重置网关统计计数",
      stat_requests: "请求数 (成功率)",
      stat_latency: "平均 / EWMA 延迟",
      stat_tokens: "输入 / 输出 Token",
      stat_cache_reason: "缓存 / 推理 Token",
      search_models: "搜索当前后端模型名称…",
      showing_models: "显示 {shown} / {total} 个模型",
      no_models: "暂无可用模型，请检查密钥与端点后点击刷新。",
      no_matches: "未找到匹配 “{q}” 的模型。",
      btn_test: "测试",
      btn_testing: "测试中…",
      btn_chat_protocols: "4 协议测试 →",
      btn_bind: "路由 →",
      btn_hide: "收起详情",
      effort_title: "模型默认参数 · 推理强度",
      effort_help: "按实际命中的模型家族生效。客户端可按请求指定强度。修改后即刻保存。",
      effort_candidate: "默认推理 {effort}",
      effort_candidate_label: "默认推理",
      effort_candidate_help: "仅此路由候选使用。请求显式指定档位时，以请求档位为准。",
      effort_inherit: "继承 · {effort}",
      effort_candidate_saved: "{model} 的候选推理档位已保存",
      effort_unconfigured: "未配置",
      candidate_count: "{count} 个候选",
      effort_upstream: "上游默认",
      effort_saved: "{family} 已保存",
      effort_error: "推理强度设置不可用",
      synced_failover: "已把 {model} 的目录匹配保存为路由",
      tester_title: "模型测试台",
      tester_sub: "对话模型可验证四种协议、流式输出和工具调用。向量与重排模型使用固定样例。",
      lbl_test_model: "模型 ID",
      lbl_test_provider: "指定后端（可选）",
      lbl_test_prompt: "测试提示词",
      no_model_test: "暂无对应测试",
      resolving_model: "正在识别模型…",
      test_embeddings: "向量测试",
      test_rerank: "重排测试",
      endpoint_deprecation: "后端弃用",
      released_on: "上线",
      listed_on: "本后端上架",
      retires_on: "预计下线",
      earliest: "最早",
      select_test_model: "选择模型以查看适用测试。",

      auto_provider: "自动路由（按映射 / 归一化目录）",
      btn_test_all_chat: "🚀 一键测齐四大协议",
      mode_sync: "同步 JSON",
      mode_stream: "流式 SSE",
      mode_tools: "工具调用",
      idle_proto_hint: "等待运行测试。",
      wire_inspect: "查看报文详情（Request / Response）",
      activity_title: "网关调用日志",
      activity_sub: "记录每次调用的路由、状态与请求报文，重启后保留。关闭后不再写入新记录，已有记录不受影响。",
      logs_search: "搜索调用方、IP、模型或后端",
      logs_search_submit: "搜索",
      logs_source_unknown: "来源未知",
      logs_peer_ip: "连接来源 IP",
      logs_upstream: "上游请求",
      logs_connection_reused: "复用连接",
      logs_connection_new: "新建连接",
      logs_connection_ms: "连接获取",
      logs_first_byte: "请求写完到首字节",
      logs_body_ms: "首字节到读完响应体",
      logs_body_partial_ms: "首字节到停止读取",
      logs_upstream_total: "上游总耗时",
      logs_routing: "路由 {us} µs · 目录等待 {ms} ms",
      logs_cancel_stage: "取消于 {stage}",
      logs_stage_before_upstream: "发起上游请求前",
      logs_stage_connection: "获取连接",
      logs_stage_dns: "DNS 解析",
      logs_stage_tcp_connect: "TCP 建连",
      logs_stage_tls_handshake: "TLS 握手",
      logs_stage_request_write: "发送请求",
      logs_stage_response_first_byte: "等待首字节",
      logs_stage_response_headers: "读取响应头",
      logs_stage_response_body: "读取响应体",
      logs_stage_after_upstream: "读完上游响应后",
      enable_logging: "开启请求记录",
      disable_logging: "关闭请求记录",
      logging_off_hint: "请求记录已关闭：新的调用不会写入，下面是关闭前的记录。",
      no_logs: "暂无调用记录。",
      logs_more: "加载更多（已显示 {n} / {total}）",
      logs_retention: "只保留最近 {n} 天，更早的记录会自动删除。",
      copied: "已复制到剪贴板",
      switched: "已设为首选：{model} → {provider}",
      added_route: "已添加候选：{model} → {provider}",
      removed_route: "已移除候选",
      routes_rail_title: "公开模型名",
      new_alias_btn: "+ 新建",
      routes_search: "搜索模型名、上游模型或后端",
      routes_group_aliases: "我的别名",
      routes_group_multi: "多后端同名",
      routes_group_catalog: "目录中的模型",
      routes_group_stale: "只剩失效路由的别名",
      routes_catalog_more: "还有 {n} 个，请缩小搜索范围",
      routes_no_match: "没有匹配的模型名",
      routes_stale_banner: "{n} 条路由指向已删除的后端",
      routes_stale_view: "查看",
      routes_stale_hide: "收起",
      routes_stale_cleanup: "清理",
      routes_cleanup_confirm: "删除 {n} 条指向已删除后端的路由？删除后不能恢复。",
      routes_cleaned: "已删除 {n} 条失效路由",
      routes_cleanup_failed: "清理失败",
      routes_empty: "在左侧选一个模型名，或点「+ 新建」创建别名。",
      route_nowhere: "无处可去",
      route_kind_alias: "别名",
      route_kind_catalog: "目录自动匹配",
      health_ok: "正常",
      health_degraded: "降级",
      health_down: "不可用",
      route_goes: "请求会走 #{n} {provider} → {model}",
      route_goes_now: "首选不可用，现在会走 #{n} {provider} → {model}",
      route_rotating: "按「{how}」在 {ok} 个健康候选之间分配",
      route_pinned_down: "固定在 {provider}，它现在不可用，请求会失败",
      route_last_resort: "没有健康的候选；请求仍会先试 #{n} {provider}，很可能同样失败",
      route_down: "没有可用的候选，请求会失败",
      state_keys_cooling: "密钥全部冷却",
      state_cooling: "冷却中",
      state_off: "后端已停用",
      state_no_credentials: "缺少密钥或地址",
      state_unregistered: "后端已删除",
      state_recover_in: "，{t} 后恢复",
      keys_cooling_label: "密钥冷却",
      serving_here: "当前走这里",
      latency_hint: "近期平均延迟",
      source_route: "已保存",
      source_catalog: "目录",
      match_canonical: "规范名匹配",
      cand_title: "候选",
      cand_order_hint: "按顺序尝试，用 ↑↓ 调整。",
      cand_others: "这些后端也提供此模型，但不在候选里：",
      catalog_unsaved: "还没有保存路由：按后端配置顺序自动匹配。保存后可以调整顺序、增删候选。",
      save_as_routes: "保存为路由",
      save_routes_failed: "保存路由失败",
      show_advanced: "高级",
      move_up: "上移",
      move_down: "下移",
      reordered: "已调整顺序",
      reorder_failed: "调整顺序失败，已重新加载",
      set_preferred: "设为首选",
      remove_cand: "移除",
      remove_cand_confirm: "从 {model} 移除候选 {provider} → {target}？",
      remove_cand_failed: "移除失败",
      add_cand_title: "添加候选",
      add_cand_provider: "后端",
      add_cand_model: "上游模型",
      add_cand_model_ph: "默认与模型名相同",
      add_cand_btn: "添加",
      add_cand_failed: "添加候选失败",
      already_candidate: "已在候选中",
      delete_alias: "删除别名",
      delete_alias_confirm: "删除别名 {model} 的 {n} 条路由和策略？之后客户端再用这个名字，会回到按目录自动匹配，没有匹配时报错。",
      delete_alias_failed: "删除别名失败",
      alias_deleted: "已删除别名 {model}",
      alias_created: "已创建别名 {model}",
      new_alias_title: "新建别名",
      new_alias_sub: "客户端用这个名字调用，网关按候选顺序转发。先选第一个候选，创建后可继续添加。",
      new_alias_name: "别名",
      new_alias_create: "创建",
      new_alias_need: "请填写别名并选择后端",
      cancel: "取消",
      strategy_label: "策略",
      strategy_failover: "故障转移",
      strategy_pinned: "固定",
      strategy_rotate: "轮询",
      strategy_usage: "最少使用",
      strategy_fastest: "最快",
      strategy_failover_desc: "按顺序用第一个健康的候选，出错依次转下一个。",
      strategy_pinned_desc: "只用第 1 个候选，它不可用时直接报错。",
      strategy_rotate_desc: "在健康的候选之间轮流使用。",
      strategy_usage_desc: "优先用近一小时用量最少的候选。",
      strategy_fastest_desc: "优先用平均延迟最低的候选。",
      switch_failed: "设为首选失败",
      policy_failed: "修改策略失败",
      refreshed: "已刷新 {id} 模型目录（{n} 个）",
      cleared_cd: "已恢复，冷却中的后端和密钥重新参与路由",
      catalog_tab_models: "全部模型",
      catalog_tab_rules: "聊天目录规则",
      keys_title: "客户端密钥",
      btn_new_access: "+ 新建接入",
      new_access_rail: "新建接入…",
      new_access_title: "新建客户端接入",
      new_access_sub: "每个客户端一把命名密钥：用量和日志按名称统计，停用时只吊销这一把。签发后明文只显示一次，下方给出已填入密钥的配置。",
      new_access_tool: "客户端工具（可选，用于命名和给出对应配置）",
      key_name: "名称",
      key_name_hint: "字母、数字、. _ -，最多 64 个字符；建议用客户端名，如 claude-code、pkm-app。",
      key_perm_title: "权限",
      key_perm_sub: "限定这把密钥能调用的模型和后端；都不选即不限制。",
      key_models_label: "允许的模型",
      key_models_placeholder: "不限；输入模型名或 前缀*，回车添加",
      key_models_add_more: "继续添加，回车确认",
      key_models_all: "不限，可调用全部 {total} 个模型",
      key_models_match: "当前匹配 {n} / {total} 个模型",
      key_models_none: "当前没有匹配的模型，这把密钥的请求都会被拒绝。",
      key_providers: "允许的后端（不选 = 全部）",
      key_full_chat_catalog: "允许完整聊天目录",
      key_full_chat_hint: "文本对话接口可使用全部已发布的聊天路由。其他接口继续按原有白名单授权。",
      btn_create_key: "签发密钥",
      key_issued: "密钥「{name}」的明文只显示这一次，请立即保存。下方接入配置已填入该密钥，刷新页面后改为占位符。",
      btn_dismiss: "我已保存",
      btn_copy: "复制",
      btn_remove: "移除",
      btn_reset: "撤销修改",
      key_legacy: "旧版密钥 · 不受限",
      key_legacy_rail: "不要发给客户端",
      key_admin_group: "旧版密钥",
      key_admin_tag: "旧版",
      key_admin_title: "旧版（Legacy）密钥",
      key_admin_warn: "这把推理密钥可调用所有模型和后端。为每个客户端签发一把命名密钥，再撤销此密钥。",
      key_admin_in_use: "过去 7 天有 {n} 次调用使用旧版密钥。可到「调用日志」搜索 legacy，查看新记录的连接 IP 和 User-Agent。",
      key_legacy_issued: "旧版密钥已轮换。旧密钥已失效，请复制新密钥。",
      confirm_delete_legacy: "删除旧版密钥？使用它的客户端会立即失效。如果没有可用的命名密钥，推理接口会拒绝所有请求。",
      key_disabled: "已停用",
      key_active: "启用中",
      key_disabled_banner: "已停用：使用这把密钥的请求会被拒绝，启用后恢复。",
      key_used_ago: "{ago}使用",
      ago_now: "刚刚",
      ago_min: "{n} 分钟前",
      ago_hour: "{n} 小时前",
      ago_day: "{n} 天前",
      key_never_used: "从未使用",
      key_last_used: "最近使用",
      key_calls_7d: "7 天调用",
      key_calls_7d_short: "7天 {n} 次",
      key_calls_err: "{n}（{e} 次出错）",
      key_tokens_7d: "7 天 tokens",
      key_created: "创建于",
      btn_rotate_key: "轮换密钥",
      btn_save: "保存",
      btn_cancel: "取消",
      btn_disable: "停用",
      btn_enable: "启用",
      btn_delete: "删除",
      confirm_rotate_key: "轮换「{name}」？旧密钥立即失效，使用它的客户端要换成新密钥。名称、权限和用量记录保持不变。",
      confirm_delete_key: "确定删除密钥「{name}」？使用它的客户端将立即失效，且无法恢复。",
      confirm_cleanup_keys: "删除这 {n} 把超过 {days} 天未用的密钥？\n{names}\n使用它们的客户端将立即失效，且无法恢复。",
      keys_stale_banner: "{n} 把密钥超过 {days} 天未用",
      keys_stale_cleanup: "清理…",
      keys_cleaned_toast: "已删除 {n} 把密钥",
      key_created_toast: "已签发密钥 {name}",
      key_updated_toast: "已更新密钥 {name}",
      key_deleted_toast: "已删除密钥 {name}",
      key_rotated_toast: "已轮换密钥 {name}",
      no_client_keys: "尚未签发客户端密钥。",
      key_name_required: "请填写密钥名称",
      key_limits_title: "花费上限",
      key_limits_sub: "按模型单价估算（没有单价的模型不计入），按 UTC 自然日 / 月统计。超出后这把密钥的请求返回 429，到期自动恢复。",
      cap_day: "每日",
      cap_month: "每月",
      cap_none: "不限",
      cap_spent: "本期已用 {spent}，{reset} 重置",
      btn_save_limits: "保存上限",
      cap_invalid: "上限必须是不小于 0 的数字",
      cap_unchanged: "上限没有变化",
      cap_saved: "已更新 {name} 的花费上限",
      access_title: "接入配置",
      access_sub: "选择客户端工具，配置里已填入本实例地址、这把密钥和示例模型。",
      access_key_filled: "配置已填入刚签发的密钥：页面上打码显示，复制得到完整值。",
      access_key_placeholder: "密钥只保存哈希，配置里用 <{name} 的密钥> 占位，请换成保存的明文；丢失了可以轮换。",
      btn_show_key: "显示密钥",
      btn_hide_key: "隐藏密钥",
      access_generic: "按协议的通用片段（环境变量 / curl / Python）",
      access_sop: "接入说明",
      key_placeholder: "<{name} 的密钥>"
    },
    en: {
      nav_providers: "Providers",
      nav_catalog: "Model catalog",
      nav_routing: "Routing",
      nav_tester: "Model Test Bench",
      nav_connect: "Connect",
      nav_logs: "Logs",
      guide_model: "Example model",
      nav_usage: "Usage & Cost",
      usage_title: "Usage & Cost",
      usage_sub: "Persisted ledger: tokens, cache and cost per call, priced from models.dev or your overrides (USD)",
      usage_requests: "Requests",
      usage_errors: "Errors",
      usage_input: "Input",
      usage_output: "Output",
      usage_cache: "Cache R/W",
      usage_cost: "Cost",
      usage_latency: "Avg latency",
      usage_empty: "No records in this range",
      usage_unpriced: "unpriced",
      sync: "Sync",
      clear_all_cd: "End cooldowns ({n})",
      clear_cd_hint: "Backends and keys that fail are skipped for a while (cooldown). This puts them back into routing now; fix expired keys or exhausted credit first, or the next call cools them down again.",
      providers_title: "Backends",
      ready_count: "{n}/{total} ready",
      ready_stats: "{n}/{total} ready · {req} req · {tok} tok",
      free_only_hint: "OpenRouter defaults to free models only (free_only).",
      refresh_models: "Refresh Models",
      clear_cd: "End cooldown",
      endpoints: "Endpoints",
      protocols: "Native Protocols",
      keys: "Credentials",
      catalog_status: "Catalog",
      free_only_banner: "OpenRouter free-only filtering is active (free_only: true). Toggle Free Only below to list paid catalog models.",
      sw_enabled: "Enabled",
      sw_free_only: "Free Only",
      workers_catalog: "Cloudflare-hosted models available on Workers Free. The daily allowance is shared across the account. Workers Paid charges for overages.",
      sw_include_non_chat: "Include non-chat in client catalogs",
      lbl_prefer_proto: "Preferred",
      add_key_placeholder: "Append API key…",
      btn_add_key: "+ Add",
      lbl_key_strategy: "Key Relay Mode",
      remove_key_confirm: "Remove {masked} from active key ring?",
      key_active_tag: "active",
      provider_updated: "Updated {id} config",
      stats_title: "Live Telemetry & Latency",
      reset_stats: "Reset Stats",
      stats_reset_ok: "Gateway stats reset",
      stat_requests: "Requests (OK)",
      stat_latency: "Avg / EWMA Latency",
      stat_tokens: "In / Out Tokens",
      stat_cache_reason: "Cached / Reasoning",
      search_models: "Filter models on this provider…",
      showing_models: "Showing {shown} / {total} models",
      no_models: "No discovered models yet. Check credentials/endpoints and click Refresh.",
      no_matches: "No models matching “{q}”.",
      btn_test: "Test",
      btn_testing: "Testing…",
      btn_chat_protocols: "Test 4 APIs →",
      btn_bind: "Routing →",
      btn_hide: "Hide Details",
      effort_title: "Model defaults · reasoning effort",
      effort_help: "Applies to the resolved model family. Clients can specify effort per request. Changes save immediately.",
      effort_candidate: "Default reasoning {effort}",
      effort_candidate_label: "Default reasoning",
      effort_candidate_help: "Applies only to this route candidate. An explicit request effort takes precedence.",
      effort_inherit: "Inherit · {effort}",
      effort_candidate_saved: "Reasoning saved for the {model} candidate",
      effort_unconfigured: "Not configured",
      candidate_count: "{count} candidates",
      effort_upstream: "Upstream default",
      effort_saved: "{family} saved",
      effort_error: "Reasoning settings unavailable",
      synced_failover: "Saved the catalog matches of {model} as routes",
      tester_title: "Model Test Bench",
      tester_sub: "Check chat protocols, embedding vectors or document ranking on the selected backend.",
      lbl_test_model: "Model ID",
      lbl_test_provider: "Backend Pin (optional)",
      lbl_test_prompt: "Prompt",
      no_model_test: "No applicable test",
      resolving_model: "Identifying model…",
      test_embeddings: "Test embeddings",
      test_rerank: "Test reranking",
      endpoint_deprecation: "Endpoint deprecation",
      released_on: "Released",
      listed_on: "Listed here",
      retires_on: "Retirement",
      earliest: "Earliest",
      select_test_model: "Select a model to see available tests.",

      auto_provider: "Auto (Follow Route / Canonical Catalog)",
      btn_test_all_chat: "🚀 Test All 4 Protocols",
      mode_sync: "Sync JSON",
      mode_stream: "Stream SSE",
      mode_tools: "Tool Call",
      idle_proto_hint: "Ready to test.",
      wire_inspect: "Inspect Wire (Request / Response)",
      activity_title: "Gateway Call Log",
      activity_sub: "Each call with its route, status and payloads, kept across restarts. Turning logging off stops new records; existing ones stay.",
      logs_search: "Search caller, IP, model, or backend",
      logs_search_submit: "Search",
      logs_source_unknown: "Unknown caller",
      logs_peer_ip: "Connection IP",
      logs_upstream: "Upstream attempts",
      logs_connection_reused: "Reused connection",
      logs_connection_new: "New connection",
      logs_connection_ms: "Connection acquisition",
      logs_first_byte: "Request sent to first byte",
      logs_body_ms: "First byte to body read",
      logs_body_partial_ms: "First byte to read stop",
      logs_upstream_total: "Upstream total",
      logs_routing: "Routing {us} µs · Catalog wait {ms} ms",
      logs_cancel_stage: "Canceled during {stage}",
      logs_stage_before_upstream: "upstream setup",
      logs_stage_connection: "connection acquisition",
      logs_stage_dns: "DNS lookup",
      logs_stage_tcp_connect: "TCP connect",
      logs_stage_tls_handshake: "TLS handshake",
      logs_stage_request_write: "request write",
      logs_stage_response_first_byte: "first-byte wait",
      logs_stage_response_headers: "response headers",
      logs_stage_response_body: "response body read",
      logs_stage_after_upstream: "gateway processing after the upstream response",
      enable_logging: "Enable Logging",
      disable_logging: "Disable Logging",
      logging_off_hint: "Request logging is off: new calls are not recorded. The records below are from before.",
      no_logs: "No requests logged yet.",
      logs_more: "Load more ({n} of {total} shown)",
      logs_retention: " Only the last {n} days are kept; older records are deleted automatically.",
      copied: "Copied to clipboard",
      switched: "Now first: {model} → {provider}",
      added_route: "Candidate added: {model} → {provider}",
      removed_route: "Candidate removed",
      routes_rail_title: "Model names",
      new_alias_btn: "+ New",
      routes_search: "Search names, upstream models or backends",
      routes_group_aliases: "My aliases",
      routes_group_multi: "Same name, several backends",
      routes_group_catalog: "Catalog models",
      routes_group_stale: "Aliases with only dead routes",
      routes_catalog_more: "{n} more; narrow the search",
      routes_no_match: "No matching model names",
      routes_stale_banner: "{n} routes point at deleted backends",
      routes_stale_view: "Show",
      routes_stale_hide: "Hide",
      routes_stale_cleanup: "Clean up",
      routes_cleanup_confirm: "Delete {n} routes that point at deleted backends? This cannot be undone.",
      routes_cleaned: "Deleted {n} dead routes",
      routes_cleanup_failed: "Cleanup failed",
      routes_empty: "Pick a model name on the left, or create an alias with + New.",
      route_nowhere: "nowhere to go",
      route_kind_alias: "Alias",
      route_kind_catalog: "Catalog match",
      health_ok: "Healthy",
      health_degraded: "Degraded",
      health_down: "Down",
      route_goes: "requests go to #{n} {provider} → {model}",
      route_goes_now: "the first choice is unavailable; requests now go to #{n} {provider} → {model}",
      route_rotating: "{how} across {ok} healthy candidates",
      route_pinned_down: "pinned to {provider}, which is unavailable, so requests fail",
      route_last_resort: "no healthy candidate; requests still try #{n} {provider} first and will likely fail the same way",
      route_down: "no usable candidate, so requests fail",
      state_keys_cooling: "All keys cooling",
      state_cooling: "Cooling down",
      state_off: "Backend disabled",
      state_no_credentials: "Missing key or endpoint",
      state_unregistered: "Backend deleted",
      state_recover_in: ", back in {t}",
      keys_cooling_label: "Keys cooling",
      serving_here: "Serving",
      latency_hint: "Recent average latency",
      source_route: "Saved",
      source_catalog: "Catalog",
      match_canonical: "canonical match",
      cand_title: "Candidates",
      cand_order_hint: "Tried in order; use ↑↓ to change it.",
      cand_others: "These backends also serve this model but are not candidates:",
      catalog_unsaved: "No saved routes: backends are matched from catalogs in configuration order. Save them as routes to reorder, add or remove.",
      save_as_routes: "Save as routes",
      save_routes_failed: "Saving routes failed",
      show_advanced: "Advanced",
      move_up: "Move up",
      move_down: "Move down",
      reordered: "Order saved",
      reorder_failed: "Reordering failed; reloaded",
      set_preferred: "Make first",
      remove_cand: "Remove",
      remove_cand_confirm: "Remove candidate {provider} → {target} from {model}?",
      remove_cand_failed: "Removing failed",
      add_cand_title: "Add a candidate",
      add_cand_provider: "Backend",
      add_cand_model: "Upstream model",
      add_cand_model_ph: "Defaults to the model name",
      add_cand_btn: "Add",
      add_cand_failed: "Adding the candidate failed",
      already_candidate: "already a candidate",
      delete_alias: "Delete alias",
      delete_alias_confirm: "Delete the {n} routes and the strategy of {model}? Clients using this name fall back to catalog matching, or get an error when nothing matches.",
      delete_alias_failed: "Deleting the alias failed",
      alias_deleted: "Deleted alias {model}",
      alias_created: "Created alias {model}",
      new_alias_title: "New alias",
      new_alias_sub: "Clients call this name and the gateway forwards to its candidates in order. Pick the first candidate now and add more after.",
      new_alias_name: "Alias",
      new_alias_create: "Create",
      new_alias_need: "Enter an alias and pick a backend",
      cancel: "Cancel",
      strategy_label: "Strategy",
      strategy_failover: "Failover",
      strategy_pinned: "Pinned",
      strategy_rotate: "Rotate",
      strategy_usage: "Least used",
      strategy_fastest: "Fastest",
      strategy_failover_desc: "Use the first healthy candidate in order; on errors move to the next.",
      strategy_pinned_desc: "Use only candidate #1; fail when it is unavailable.",
      strategy_rotate_desc: "Take turns across healthy candidates.",
      strategy_usage_desc: "Prefer the candidate with the least use in the last hour.",
      strategy_fastest_desc: "Prefer the candidate with the lowest average latency.",
      switch_failed: "Making it first failed",
      policy_failed: "Changing the strategy failed",
      refreshed: "Refreshed {id} catalog ({n} models)",
      cleared_cd: "Cooldowns ended; those backends and keys are back in routing",
      catalog_tab_models: "All models",
      catalog_tab_rules: "Chat catalog rules",
      keys_title: "Client keys",
      btn_new_access: "+ New client",
      new_access_rail: "New client…",
      new_access_title: "Connect a new client",
      new_access_sub: "One named key per client: usage and logs are counted by name, and retiring a client revokes only its key. The plaintext is shown once after issuing, with setup filled in below.",
      new_access_tool: "Client tool (optional; names the key and picks its setup)",
      key_name: "Name",
      key_name_hint: "Letters, digits, . _ -, up to 64 characters; name it after the client, such as claude-code or pkm-app.",
      key_perm_title: "Permissions",
      key_perm_sub: "Limit the models and backends this key may call; leave both empty for no limit.",
      key_models_label: "Allowed models",
      key_models_placeholder: "Any; type a model or prefix*, Enter to add",
      key_models_add_more: "Add more, Enter to confirm",
      key_models_all: "Any of all {total} models",
      key_models_match: "Matches {n} of {total} models",
      key_models_none: "Nothing matches right now, so every request with this key is refused.",
      key_providers: "Allowed backends (none = all)",
      key_full_chat_catalog: "Allow full chat catalog",
      key_full_chat_hint: "The text-chat API can use all published chat routes. Other APIs continue to use the key's allowlists.",
      btn_create_key: "Issue key",
      key_issued: "The plaintext of key \"{name}\" is shown only once; store it now. The setup below has it filled in until the page reloads.",
      btn_dismiss: "I've saved it",
      btn_copy: "Copy",
      btn_remove: "Remove",
      btn_reset: "Discard changes",
      key_legacy: "Legacy key · unrestricted",
      key_legacy_rail: "Do not give to clients",
      key_admin_group: "Legacy key",
      key_admin_tag: "legacy",
      key_admin_title: "Legacy key",
      key_admin_warn: "This inference key can call every model and backend. Issue named keys to clients before revoking it.",
      key_admin_in_use: "{n} calls used the legacy key in the last 7 days. Search for legacy in Logs to see connection IPs and user agents on new records.",
      key_legacy_issued: "Legacy key rotated. The previous key has expired. Copy the new key.",
      confirm_delete_legacy: "Delete the legacy key? Clients using it stop working immediately. Without a usable named key, inference rejects all requests.",
      key_disabled: "Disabled",
      key_active: "Active",
      key_disabled_banner: "Disabled: requests with this key are refused until it is enabled again.",
      key_used_ago: "used {ago}",
      ago_now: "just now",
      ago_min: "{n} min ago",
      ago_hour: "{n} h ago",
      ago_day: "{n} d ago",
      key_never_used: "never used",
      key_last_used: "Last used",
      key_calls_7d: "Calls, 7 days",
      key_calls_7d_short: "{n} in 7d",
      key_calls_err: "{n} ({e} failed)",
      key_tokens_7d: "Tokens, 7 days",
      key_created: "Created",
      btn_rotate_key: "Rotate key",
      btn_save: "Save",
      btn_cancel: "Cancel",
      btn_disable: "Disable",
      btn_enable: "Enable",
      btn_delete: "Delete",
      confirm_rotate_key: "Rotate \"{name}\"? The old key stops working at once and clients using it need the new one. Name, permissions and usage history stay.",
      confirm_delete_key: "Delete key \"{name}\"? Clients using it stop working immediately; this cannot be undone.",
      confirm_cleanup_keys: "Delete these {n} keys unused for over {days} days?\n{names}\nClients using them stop working immediately; this cannot be undone.",
      keys_stale_banner: "{n} keys unused for over {days} days",
      keys_stale_cleanup: "Clean up…",
      keys_cleaned_toast: "Deleted {n} keys",
      key_created_toast: "Issued key {name}",
      key_updated_toast: "Updated key {name}",
      key_deleted_toast: "Deleted key {name}",
      key_rotated_toast: "Rotated key {name}",
      no_client_keys: "No client keys issued yet.",
      key_name_required: "Key name is required",
      key_limits_title: "Spend limits",
      key_limits_sub: "Estimated from model prices (models without a price are not counted), per UTC day / month. Over the limit, this key's requests get 429 until the period resets.",
      cap_day: "Daily",
      cap_month: "Monthly",
      cap_none: "No limit",
      cap_spent: "{spent} spent, resets {reset}",
      btn_save_limits: "Save limits",
      cap_invalid: "A limit must be a number of 0 or more",
      cap_unchanged: "Limits unchanged",
      cap_saved: "Updated spend limits of {name}",
      access_title: "Setup",
      access_sub: "Pick the client tool; its config has this instance's address, this key and an example model filled in.",
      access_key_filled: "Filled in with the key just issued: masked on screen, copied in full.",
      access_key_placeholder: "Only a hash of the key is kept, so the config shows <{name} key>; replace it with the plaintext you stored, or rotate the key if it is lost.",
      btn_show_key: "Show key",
      btn_hide_key: "Hide key",
      access_generic: "Generic snippets by protocol (env / curl / Python)",
      access_sop: "Setup notes",
      key_placeholder: "<{name} key>"
    }
  };

  const PROTOCOL_CARDS = [
    { id: "openai-chat", name: "OpenAI Chat Completions", path: "POST /v1/chat/completions" },
    { id: "openai-responses", name: "OpenAI Responses API", path: "POST /v1/responses" },
    { id: "anthropic", name: "Anthropic Messages API", path: "POST /anthropic/v1/messages" },
    { id: "gemini", name: "Google Gemini API", path: "POST /v1beta/models/{model}:generateContent" },
    { id: "embeddings", name: "Embeddings", path: "POST /v1/embeddings" },
    { id: "rerank", name: "Rerank", path: "POST /v1/rerank" }
  ];

  const DEFAULT_PROMPT_TEXT = "Reply briefly with OK.";
  const DEFAULT_TOOL_PROMPT = "Check the weather in Tokyo using the get_weather tool.";

  const state = {
    view: "providers",
    lang: readPref("nexus.ui.lang", "zh"),
    theme: readPref("nexus.ui.theme", "auto"),
    providers: [],
    models: [],
    matrix: [],
    matrixMultiCount: 0,
    stats: null,
    selectedProviderId: "",
    providerQueries: {},
    modelProbes: {},
    probeExpanded: {},
    routing: { selected: "", query: "", creating: false, showStale: false, advanced: false, addProvider: "", addModel: "" },
    familyEfforts: null,
    catalogTab: "models", // "models" or "rules" (chat catalog rules)
    tester: {
      model: "",
      provider: "",
      prompt: DEFAULT_PROMPT_TEXT,
      mode: "sync",
      results: {},
      plan: null,
      revision: 0,
      pending: null,
      timer: null,
      planError: "",
      selected: false,
      autoSeeded: false,
      candidateID: 0,
      native: false
    },
    connect: {
      flavor: "openai-chat",
      lang: "shell",
      apiKey: "", // the legacy key, used by the tester's curl
      masked: false,
      loggingEnabled: false,
      logs: [],
      logsPage: 0,
      logsTotal: 0,
      logsQuery: "",
      logsRevision: 0,
      logRetentionDays: 0,
      expandedLogs: {}
    },
    keys: {
      list: [],
      loaded: false,
      caps: [],
      selected: "",
      creating: false,
      create: null, // new-access form values
      draft: null, // permission edits of the selected key
      secrets: {}, // key name -> plaintext issued by this page; kept in memory only
      issued: "", // key name whose one-time plaintext banner is showing
      harness: {}, // key name -> harness shown in its setup section
      guideModel: "",
      reveal: false,
      open: {},
      busy: false
    }
  };

  const chatCatalog = window.createChatCatalog({
    el, apiJSON, chinese: () => state.lang === "zh", togglePill: renderTogglePill
  });
  const modelCatalog = window.createModelCatalog({
    el, apiJSON, kindLabel, modelDate, chinese: () => state.lang === "zh",
    openTester: (model, provider) => jumpToTester(model, provider, false, true),
    onTagsChanged: () => chatCatalog.load(),
    aliasNames: () => state.models.filter((m) => m.explicit).map((m) => m.client_model).sort(),
    addToRoute: (alias, provider, model) => jumpToRoutingEditor(alias, provider, model)
  });
  let toastTimer = null;

  function readPref(key, fallback) {
    try {
      return localStorage.getItem(key) || fallback;
    } catch (_) {
      return fallback;
    }
  }

  function writePref(key, value) {
    try {
      localStorage.setItem(key, value);
    } catch (_) {}
  }

  function t(key, vars) {
    const table = TEXT[state.lang] || TEXT.zh;
    let str = table[key] || TEXT.en[key] || key;
    if (vars) {
      Object.keys(vars).forEach((k) => {
        str = str.replace("{" + k + "}", String(vars[k]));
      });
    }
    return str;
  }

  function $(sel) {
    return document.querySelector(sel);
  }

  function el(tag, attrs, ...children) {
    const node = document.createElement(tag);
    if (attrs) {
      Object.keys(attrs).forEach((k) => {
        const val = attrs[k];
        if (val === null || val === undefined || val === false) return;
        if (k === "class") {
          node.className = val;
        } else if (k === "text") {
          node.textContent = String(val);
        } else if (k.startsWith("on") && typeof val === "function") {
          node.addEventListener(k.slice(2).toLowerCase(), val);
        } else if (k === "value" && ("value" in node)) {
          node.value = val;
        } else if (k === "hidden") {
          node.hidden = !!val;
        } else if (k === "disabled") {
          node.disabled = !!val;
        } else {
          node.setAttribute(k, String(val));
        }
      });
    }
    children.flat(Infinity).forEach((ch) => {
      if (ch === null || ch === undefined || ch === false) return;
      node.appendChild(typeof ch === "string" ? document.createTextNode(ch) : ch);
    });
    return node;
  }

  function showToast(msg) {
    const box = $("#toast");
    if (!box) return;
    box.textContent = msg;
    box.hidden = false;
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => {
      box.hidden = true;
    }, 2400);
  }

  async function copyText(str, okMsg) {
    try {
      if (navigator.clipboard && window.isSecureContext) {
        await navigator.clipboard.writeText(str);
      } else {
        const ta = el("textarea", { value: str });
        ta.style.position = "fixed";
        ta.style.opacity = "0";
        document.body.appendChild(ta);
        ta.select();
        document.execCommand("copy");
        document.body.removeChild(ta);
      }
      showToast(okMsg || t("copied"));
    } catch (_) {
      showToast("Copy failed");
    }
  }

  function formatDurationSec(sec) {
    const n = Number(sec || 0);
    if (!Number.isFinite(n) || n <= 0) return "0s";
    if (n < 60) return Math.ceil(n) + "s";
    const m = Math.floor(n / 60);
    const s = Math.ceil(n % 60);
    return m + "m" + (s > 0 ? s + "s" : "");
  }

  function formatCompactNum(v) {
    const n = Number(v || 0);
    if (!Number.isFinite(n) || n <= 0) return "0";
    if (n >= 1000000) return (n / 1000000).toFixed(1) + "M";
    if (n >= 10000) return (n / 1000).toFixed(1) + "k";
    return n.toLocaleString("en-US");
  }

  const EP_KEY_TO_PROTO = {
    openai_chat: "openai-chat",
    openai_responses: "openai-responses",
    anthropic: "anthropic",
    gemini: "gemini"
  };

  async function patchProvider(providerId, patch, toastMsg) {
    const res = await apiJSON("/api/gateway/providers/" + encodeURIComponent(providerId), {
      method: "PATCH",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(patch || {})
    });
    if (!res.ok) {
      showToast((res.data && res.data.error) || "Update failed");
      return false;
    }
    showToast(toastMsg || t("provider_updated", { id: providerId }));
    await syncAll();
    return true;
  }

  async function resetGatewayStats() {
    const res = await apiJSON("/api/gateway/stats/reset", { method: "POST" });
    if (!res.ok) {
      showToast((res.data && res.data.error) || "Reset failed");
      return;
    }
    state.stats = res.data || null;
    showToast(t("stats_reset_ok"));
    await syncAll();
  }

  async function refreshStatsOnly() {
    const res = await apiJSON("/api/gateway/stats");
    if (!res.ok || !res.data) return;
    state.stats = res.data;
    const byProv = new Map((res.data.providers || []).map((item) => [item.provider_id, item]));
    state.providers.forEach((prov) => {
      prov.stats = byProv.get(prov.id) || null;
    });
    renderGlobalStatus();
    const mount = $("#providerStatsMount");
    const active = state.providers.find((item) => item.id === state.selectedProviderId);
    if (mount && active) {
      const strip = renderProviderStatsStrip(active);
      mount.replaceChildren(...(strip ? [strip] : []));
    }
  }

  function renderTogglePill(label, active, onClick) {
    return el("button", {
      type: "button",
      class: "toggle-pill" + (active ? " on" : ""),
      "aria-pressed": active ? "true" : "false",
      onClick
    },
      el("i", { class: "toggle-dot" }),
      el("span", { text: label })
    );
  }

  function prettyJSON(raw) {
    if (!raw) return "";
    try {
      const parsed = typeof raw === "string" ? JSON.parse(raw) : raw;
      return JSON.stringify(parsed, null, 2);
    } catch (_) {
      return String(raw);
    }
  }

  async function apiJSON(path, opts) {
    const res = await fetch(path, Object.assign({ cache: "no-cache" }, opts || {}));
    const text = await res.text();
    let data = {};
    try {
      data = text ? JSON.parse(text) : {};
    } catch (_) {
      data = { error: text };
    }
    return { ok: res.ok, status: res.status, data };
  }

  // Theme & Language
  function applyTheme() {
    const root = document.documentElement;
    if (state.theme === "light" || state.theme === "dark") {
      root.setAttribute("data-theme", state.theme);
    } else {
      root.removeAttribute("data-theme");
    }
    const labels = { auto: "Auto", light: "Light", dark: "Dark" };
    const btn = $("#themeToggleBtn");
    if (btn) btn.textContent = "◐ " + (labels[state.theme] || "Auto");
  }

  function cycleTheme() {
    const order = ["auto", "dark", "light"];
    const next = order[(order.indexOf(state.theme) + 1) % order.length];
    state.theme = next;
    writePref("nexus.ui.theme", next);
    applyTheme();
  }

  function toggleLang() {
    state.lang = state.lang === "zh" ? "en" : "zh";
    writePref("nexus.ui.lang", state.lang);
    applyStaticTranslations();
    renderGlobalStatus();
    renderAll();
  }

  function applyStaticTranslations() {
    const navMap = {
      providers: t("nav_providers"),
      catalog: t("nav_catalog"),
      routing: t("nav_routing"),
      tester: t("nav_tester"),
      usage: t("nav_usage"),
      connect: t("nav_connect"),
      logs: t("nav_logs")
    };
    document.querySelectorAll("#mainNav [data-view]").forEach((btn) => {
      btn.textContent = navMap[btn.dataset.view] || btn.dataset.view;
    });
    $("#syncBtnLabel").textContent = t("sync");
    $("#langToggleBtn").textContent = state.lang === "zh" ? "中 / EN" : "EN / 中";

    $("#providersRailTitle").textContent = t("providers_title");
    $("#providersRailFoot").textContent = t("free_only_hint");

    $("#routesRailTitle").textContent = t("routes_rail_title");
    $("#newAliasBtn").textContent = t("new_alias_btn");
    $("#routingSearchInput").placeholder = t("routes_search");

    $("#testerTitle").textContent = t("tester_title");
    $("#testerSub").textContent = t("tester_sub");
    $("#lblTesterModel").textContent = t("lbl_test_model");
    $("#lblTesterProvider").textContent = t("lbl_test_provider");
    $("#lblTesterPrompt").textContent = t("lbl_test_prompt");
    $("#testChatProtocols").textContent = t("btn_test_all_chat");

    const modeLabels = { sync: t("mode_sync"), stream: t("mode_stream"), tools: t("mode_tools") };
    document.querySelectorAll("#testerModeSeg [data-tmode]").forEach((btn) => {
      btn.textContent = modeLabels[btn.dataset.tmode] || btn.dataset.tmode;
    });

    $("#usageTitle").textContent = t("usage_title");
    $("#usageSub").textContent = t("usage_sub");
    $("#activityTitle").textContent = t("activity_title");
    $("#activitySub").textContent = activitySubText();
    $("#logsSearchInput").placeholder = t("logs_search");
    $("#logsSearchInput").setAttribute("aria-label", t("logs_search"));
    $("#logsSearchSubmit").textContent = t("logs_search_submit");
    $("#keysRailTitle").textContent = t("keys_title");
    $("#newKeyBtn").textContent = t("btn_new_access");
  }

  function viewHash() {
    let sel = "";
    if (state.view === "routing" && !state.routing.creating) sel = state.routing.selected;
    if (state.view === "connect" && !state.keys.creating) sel = state.keys.selected;
    if (state.view === "catalog" && state.catalogTab === "rules") sel = "rules";
    return "#" + state.view + (sel ? "/" + encodeURIComponent(sel) : "");
  }

  function setView(viewName, syncHash = true) {
    const slash = viewName.indexOf("/");
    if (slash > 0) {
      let arg = "";
      try { arg = decodeURIComponent(viewName.slice(slash + 1)); } catch (_) { arg = ""; }
      viewName = viewName.slice(0, slash);
      if (viewName === "routing" && arg) {
        state.routing.selected = arg;
        state.routing.creating = false;
      }
      if (viewName === "catalog") state.catalogTab = arg === "rules" ? "rules" : "models";
      if (viewName === "connect" && arg && arg !== state.keys.selected) {
        state.keys.selected = arg;
        state.keys.creating = false;
        state.keys.draft = null;
        state.keys.guideModel = "";
      }
    }
    const allowed = ["providers", "routing", "tester", "usage", "connect", "logs", "catalog"];
    if (!allowed.includes(viewName)) viewName = "providers";
    state.view = viewName;
    if (syncHash && window.location.hash !== viewHash()) {
      window.location.hash = viewHash();
    }
    document.querySelectorAll("#mainNav [data-view]").forEach((btn) => {
      btn.classList.toggle("on", btn.dataset.view === viewName);
    });
    document.querySelectorAll("[data-view-panel]").forEach((sec) => {
      sec.hidden = sec.dataset.viewPanel !== viewName;
    });
    if (viewName === "routing") renderRoutingView();
    if (viewName === "catalog") { renderCatalogTabs(); modelCatalog.load(); chatCatalog.load(); }
    if (viewName === "tester") loadTesterPlan();
    if (viewName === "connect") {
      loadConnectData();
    }
    if (viewName === "logs") {
      loadLogsData();
    }
    if (viewName === "usage") {
      loadUsage();
    }
  }

  function renderCatalogTabs() {
    const rules = state.catalogTab === "rules";
    $("#catalogTabModels").textContent = t("catalog_tab_models");
    $("#catalogTabRules").textContent = t("catalog_tab_rules");
    document.querySelectorAll("#catalogTabs [data-ctab]").forEach((b) => {
      const on = b.dataset.ctab === state.catalogTab;
      b.classList.toggle("on", on);
      b.setAttribute("aria-selected", on ? "true" : "false");
    });
    $("#catalogRulesPanel").hidden = !rules;
    $("#catalogModelsPanel").hidden = rules;
  }

  function formatUSD(v) {
    const n = Number(v || 0);
    if (n === 0) return "$0";
    if (n < 0.01) return "$" + Number(n.toPrecision(2)).toString();
    return "$" + n.toFixed(2);
  }

  async function loadUsage() {
    const range = $("#usageRange").value || "24h";
    const group = $("#usageGroup").value || "provider";
    const res = await apiJSON("/api/gateway/usage?from=" + encodeURIComponent(range) + "&group_by=" + encodeURIComponent(group));
    if (!res.ok || !res.data) {
      showToast((res.data && res.data.error) || "Usage load failed");
      return;
    }
    renderUsage(res.data.summary || {});
  }

  function renderUsage(sum) {
    const total = sum.total || {};
    const tile = (label, value) => el("div", { class: "usage-tile" }, el("span", { class: "sub" }, label), el("strong", {}, value));
    $("#usageTotals").replaceChildren(
      tile(t("usage_requests"), formatCompactNum(total.requests)),
      tile(t("usage_errors"), formatCompactNum(total.errors)),
      tile(t("usage_input"), formatCompactNum(total.input_tokens)),
      tile(t("usage_output"), formatCompactNum(total.output_tokens)),
      tile(t("usage_cache"), formatCompactNum(total.cache_read_tokens) + " / " + formatCompactNum(total.cache_write_tokens)),
      tile(t("usage_cost"), formatUSD(total.cost_usd))
    );
    const rows = sum.rows || [];
    const head = el("tr", {}, ...["", t("usage_requests"), t("usage_errors"), t("usage_input"), t("usage_output"), t("usage_cache"), t("usage_latency"), t("usage_cost")].map((h) => el("th", {}, h)));
    if (rows.length === 0) {
      $("#usageTable").replaceChildren(el("thead", {}, head), el("tbody", {}, el("tr", {}, el("td", { colspan: "8", class: "sub" }, t("usage_empty")))));
      return;
    }
    const body = rows.map((r) => el("tr", {},
      el("td", { class: "mono" }, r.key || "—"),
      el("td", {}, formatCompactNum(r.requests)),
      el("td", {}, formatCompactNum(r.errors)),
      el("td", {}, formatCompactNum(r.input_tokens)),
      el("td", {}, formatCompactNum(r.output_tokens)),
      el("td", {}, formatCompactNum(r.cache_read_tokens) + " / " + formatCompactNum(r.cache_write_tokens)),
      el("td", {}, (r.avg_latency_ms || 0) + " ms"),
      el("td", {}, formatUSD(r.cost_usd) + (r.unpriced_requests ? " (" + r.unpriced_requests + " " + t("usage_unpriced") + ")" : ""))
    ));
    $("#usageTable").replaceChildren(el("thead", {}, head), el("tbody", {}, ...body));
  }

  // Data loading
  async function syncAll() {
    const syncBtn = $("#syncAllBtn");
    if (syncBtn) syncBtn.disabled = true;
    try {
      const [provRes, modRes, matrixRes, statsRes, keyRes] = await Promise.all([
        apiJSON("/api/gateway/providers"),
        apiJSON("/api/gateway/models"),
        apiJSON("/api/gateway/models/matrix"),
        apiJSON("/api/gateway/stats"),
        state.connect.apiKey ? Promise.resolve({ ok: false }) : apiJSON("/api/config/apikey")
      ]);
      if (keyRes && keyRes.ok) {
        state.connect.apiKey = keyRes.data.api_key || "";
        state.connect.masked = !!keyRes.data.masked;
      }
      if (provRes.ok) {
        state.providers = sortProvidersForDisplay(provRes.data.providers || []);
        if (!state.selectedProviderId || !state.providers.some((p) => p.id === state.selectedProviderId)) {
          const firstAvail = state.providers.find((p) => p.available) || state.providers[0];
          state.selectedProviderId = firstAvail ? firstAvail.id : "";
        }
      }
      if (modRes.ok) {
        state.models = modRes.data.models || [];
      }
      if (matrixRes && matrixRes.ok) {
        state.matrix = matrixRes.data.models || [];
        state.matrixMultiCount = Number(matrixRes.data.multi_count || 0);
      }
      if (statsRes && statsRes.ok) {
        state.stats = statsRes.data || null;
      }
      if (state.tester.plan || state.tester.pending) resetTesterPlan();
      seedDefaultTesterModel();
      populateProviderSelects();
      populateModelDatalist();
      renderGlobalStatus();
      renderAll();
      if (state.view === "tester") loadTesterPlan();
    } finally {
      if (syncBtn) syncBtn.disabled = false;
    }
  }

  function seedDefaultTesterModel(providerId = "") {
    if (!providerId && state.tester.selected) return;
    const preferred = { openai: "gpt-6.1-terra", gemini: "gemini-4-hydrogen" };
    const candidates = state.providers.filter((p) => p.available && (!providerId || p.id === providerId)).flatMap((p) =>
      (p.model_entries || []).filter((m) => m.test_profiles.length && m.status !== "retired" && m.status !== "scheduled" &&
        !/(?:^|[-/])astra(?:-|$)/i.test(m.id)).map((m) => ({ p, m })));
    const first = candidates.find(({ p, m }) => preferred[p.id] === m.id) ||
      candidates.find(({ m }) => m.test_profiles.includes("openai-chat")) || candidates[0];
    if (!first) {
      if (providerId) {
        state.tester.model = "";
        $("#testerModelInput").value = "";
      }
      return;
    }
    state.tester.model = first.m.id;
    state.tester.provider = first.p.id;
    state.tester.candidateID = 0;
    state.tester.native = true;
    state.tester.selected = true;
    state.tester.autoSeeded = true;
    const input = $("#testerModelInput");
    if (input) input.value = state.tester.model;
    const provSel = $("#testerProviderSelect");
    if (provSel && state.tester.provider) provSel.value = state.tester.provider;
  }

  function hasCoolingKey(p) {
    return Array.isArray(p && p.key_statuses) && p.key_statuses.some((ks) => !ks.healthy);
  }

  // Every key cooling: requests would replay the failure, so the backend is not ready.
  function allKeysCooling(p) {
    return !p.no_key && Array.isArray(p.key_statuses) && p.key_statuses.length > 0 && p.key_statuses.every((ks) => !ks.healthy);
  }

  function renderGlobalStatus() {
    const total = state.providers.length;
    const ready = state.providers.filter((p) => p.available && !(p.cooldown && p.cooldown.cooling_down) && !allKeysCooling(p)).length;
    const coolingCount = state.providers.filter((p) => (p.cooldown && p.cooldown.cooling_down) || hasCoolingKey(p)).length;
    const cooling = coolingCount > 0;
    const dot = $("#globalStatusPill .dot");
    if (dot) {
      dot.className = "dot " + (ready > 0 ? (cooling ? "warn" : "ok") : "err");
    }
    const st = state.stats;
    if (st && st.requests > 0) {
      const tok = Number(st.input_tokens || 0) + Number(st.output_tokens || 0);
      $("#globalStatusText").textContent = t("ready_stats", {
        n: ready,
        total,
        req: formatCompactNum(st.requests),
        tok: formatCompactNum(tok)
      });
    } else {
      $("#globalStatusText").textContent = t("ready_count", { n: ready, total });
    }
    const clearBtn = $("#clearAllCooldownsBtn");
    clearBtn.hidden = !cooling;
    clearBtn.textContent = t("clear_all_cd", { n: coolingCount });
    clearBtn.title = t("clear_cd_hint");
  }

  function populateProviderSelects() {
    const testerSel = $("#testerProviderSelect");
    if (testerSel) {
      const prev = state.tester.provider || testerSel.value;
      testerSel.replaceChildren(el("option", { value: "", text: t("auto_provider") }));
      state.providers.forEach((p) => {
        testerSel.appendChild(el("option", {
          value: p.id,
          text: p.id + " (" + (p.display_name || p.id) + (p.available ? "" : " · unavailable") + ")"
        }));
      });
      testerSel.value = prev || "";
    }
  }

  // Model names a client can request right now: routed aliases and served catalog models.
  function routableModelIds() {
    const ids = new Set();
    state.models.forEach((model) => {
      if (model.active_provider) ids.add(model.client_model);
    });
    state.matrix.forEach((model) => {
      if (model.active_provider) ids.add(model.primary_model || model.canonical_id);
    });
    ids.delete(undefined);
    ids.delete("");
    return Array.from(ids);
  }

  function populateModelDatalist() {
    const dl = $("#allModelOptions");
    if (!dl) return;
    dl.replaceChildren(...routableModelIds().map((id) => el("option", { value: id })));
  }

  function renderAll() {
    if (state.view === "catalog") { renderCatalogTabs(); modelCatalog.render(); chatCatalog.render(); }
    renderProvidersRail();
    renderProviderDetail();
    renderRoutingView();
    renderTesterResults();
    if (state.view === "connect") renderConnectView();
  }

  // View 1: Providers & Model Catalog
  function providerStatusState(p) {
    if (!p.enabled) return { cls: "", label: "Disabled", tag: "tag" };
    if (p.cooldown && p.cooldown.cooling_down) {
      return { cls: "warn", label: "CD " + formatDurationSec(p.cooldown.remaining_seconds), tag: "tag warn" };
    }
    if (p.available && allKeysCooling(p)) return { cls: "warn", label: t("keys_cooling_label"), tag: "tag warn" };
    if (p.available) return { cls: "ok", label: p.no_key ? "Ready (Local)" : "Ready", tag: "tag ok" };
    return { cls: "err", label: "No Key", tag: "tag err" };
  }

  // Display order only (routing keeps providers.yaml order): the paid first-party APIs configured in
  // pn51's .env lead, then the aggregator, special-purpose services, free hosted tiers and local models.
  const PROVIDER_DISPLAY_ORDER = ["openai", "gemini", "deepseek", "openrouter", "voyage", "cloudflare", "nvidia", "amd", "ollama"];
  function sortProvidersForDisplay(list) {
    const rank = (p) => {
      const i = PROVIDER_DISPLAY_ORDER.indexOf(p.id);
      return i === -1 ? PROVIDER_DISPLAY_ORDER.length : i;
    };
    return list.map((p, i) => [p, i]).sort((a, b) => rank(a[0]) - rank(b[0]) || a[1] - b[1]).map(([p]) => p);
  }

  function renderProvidersRail() {
    const list = $("#providersList");
    if (!list) return;
    $("#providersRailCount").textContent = String(state.providers.length);
    list.replaceChildren();

    state.providers.forEach((p) => {
      const st = providerStatusState(p);
      const countText = String(p.model_count || 0) + (p.free_only ? " free" : " models");
      const item = el("button", {
        type: "button",
        class: "rail-item" + (p.id === state.selectedProviderId ? " on" : ""),
        onClick: () => {
          state.selectedProviderId = p.id;
          renderProvidersRail();
          renderProviderDetail();
        }
      },
        el("div", null,
          el("div", { class: "rail-item-title" },
            el("i", { class: "dot " + st.cls }),
            el("span", { text: p.display_name || p.id })
          ),
          el("div", { class: "rail-item-sub", text: p.id + " · " + (p.prefer || "-") })
        ),
        el("div", { class: "rail-item-right" },
          el("span", { class: st.tag, text: st.label }),
          el("span", { class: "muted-count", text: countText })
        )
      );
      list.appendChild(item);
    });
  }

  function renderProviderStatsStrip(p) {
    const ps = p.stats;
    if (!ps || !ps.requests) return null;
    const pct = ps.requests > 0 ? Math.round((Number(ps.success || 0) / Number(ps.requests)) * 100) : 0;
    const avgMs = Math.round(Number(ps.avg_latency_ms || 0));
    const ewmaMs = Math.round(Number(ps.ewma_latency_ms || 0));
    const statusTag = ps.last_status
      ? el("span", { class: "tag " + (ps.last_status >= 200 && ps.last_status < 300 ? "ok" : "err"), text: "HTTP " + ps.last_status })
      : null;

    return el("div", { class: "stats-strip" },
      el("div", { class: "stats-strip-head" },
        el("div", { style: "display:flex;align-items:center;gap:8px;flex-wrap:wrap" },
          el("span", { class: "stats-strip-title", text: t("stats_title") }),
          statusTag
        ),
        el("button", {
          type: "button",
          class: "btn sm subtle",
          text: t("reset_stats"),
          onClick: resetGatewayStats
        })
      ),
      el("div", { class: "stats-grid" },
        el("div", { class: "stat-tile" },
          el("div", { class: "stat-k", text: t("stat_requests") }),
          el("div", { class: "stat-v", text: formatCompactNum(ps.requests) + " (" + pct + "%)" }),
          el("div", { class: "stat-sub", text: Number(ps.errors || 0) + " err" })
        ),
        el("div", { class: "stat-tile" },
          el("div", { class: "stat-k", text: t("stat_latency") }),
          el("div", { class: "stat-v", text: avgMs + " / " + ewmaMs + " ms" }),
          ps.last_error ? el("div", { class: "stat-sub", text: String(ps.last_error).slice(0, 48) }) : null
        ),
        el("div", { class: "stat-tile" },
          el("div", { class: "stat-k", text: t("stat_tokens") }),
          el("div", { class: "stat-v", text: formatCompactNum(ps.input_tokens) + " / " + formatCompactNum(ps.output_tokens) })
        ),
        el("div", { class: "stat-tile" },
          el("div", { class: "stat-k", text: t("stat_cache_reason") }),
          el("div", { class: "stat-v", text: formatCompactNum(ps.cached_tokens) + " / " + formatCompactNum(ps.reasoning_tokens) })
        )
      )
    );
  }

  function renderProviderDetail() {
    const pane = $("#providerDetailPane");
    if (!pane) return;
    const p = state.providers.find((item) => item.id === state.selectedProviderId);
    if (!p) {
      pane.replaceChildren(el("div", { class: "card empty-state", text: "No gateway backend selected." }));
      return;
    }

    const st = providerStatusState(p);
    const cd = p.cooldown && p.cooldown.cooling_down ? p.cooldown : null;
    const epEntries = Object.entries(p.endpoints || {}).filter(([, v]) => !!v);
    const epProtos = epEntries.map(([k]) => EP_KEY_TO_PROTO[k]).filter(Boolean);
    const epNodes = epEntries.length
      ? el("div", { class: "ep-list" }, epEntries.map(([k, v]) =>
          el("div", { class: "ep-row" },
            el("span", { class: "tag", text: k }),
            el("button", { type: "button", class: "ep-url", title: "Click to copy URL", text: v, onClick: () => copyText(v) })
          )
        ))
      : el("span", { text: "-" });
    const keysStr = p.no_key
      ? "No key required"
      : ((p.key_count || 0) + " key(s)" + (p.key_count > 1 ? " · " + (p.key_strategy || "sticky") : ""));

    let keyPillsNode = null;
    if (!p.no_key && Array.isArray(p.key_statuses) && p.key_statuses.length > 0) {
      keyPillsNode = el("div", { class: "key-pills" }, p.key_statuses.map((ks) => {
        const cls = "key-pill" + (!ks.healthy ? " cooling" : (ks.active ? " active" : ""));
        const infoParts = [];
        if (ks.requests > 0) infoParts.push(ks.requests + "r");
        if (!ks.healthy && ks.cooldown_seconds) infoParts.push("CD " + formatDurationSec(ks.cooldown_seconds));
        if (ks.last_status && ks.last_status >= 400) infoParts.push("HTTP " + ks.last_status);
        return el("span", { class: cls, title: ks.last_error || ks.masked },
          el("i", { class: "dot " + (ks.healthy ? "ok" : "warn") }),
          el("span", { text: ks.masked }),
          infoParts.length ? el("span", { class: "muted-count", text: infoParts.join("·") }) : null,
          ks.active && p.key_count > 1 && ks.healthy ? el("span", { class: "muted-count", text: "★" }) : null,
          el("button", {
            type: "button",
            class: "key-rm-btn",
            title: "Remove key " + ks.masked,
            text: "×",
            onClick: () => {
              if (!window.confirm(t("remove_key_confirm", { masked: ks.masked }))) return;
              patchProvider(p.id, { remove_api_key: ks.masked, refresh: true });
            }
          })
        );
      }));
    }

    let inlineKeyNode = null;
    if (!p.no_key) {
      const keyInput = el("input", {
        type: "password",
        class: "inline-key-input",
        placeholder: t("add_key_placeholder"),
        autocomplete: "off"
      });
      const addKeyBtn = el("button", {
        type: "submit",
        class: "btn sm",
        text: t("btn_add_key")
      });
      inlineKeyNode = el("form", {
        class: "inline-key-form",
        onSubmit: async (ev) => {
          ev.preventDefault();
          const val = keyInput.value.trim();
          if (!val) return;
          addKeyBtn.disabled = true;
          try {
            if (await patchProvider(p.id, { add_api_key: val, refresh: true })) {
              keyInput.value = "";
            }
          } finally {
            addKeyBtn.disabled = false;
          }
        }
      }, keyInput, addKeyBtn);
    }

    const refreshBtn = el("button", {
      type: "button",
      class: "btn",
      text: "↻ " + t("refresh_models"),
      onClick: async (e) => {
        const b = e.currentTarget;
        b.disabled = true;
        try {
          const r = await apiJSON("/api/gateway/providers/" + encodeURIComponent(p.id) + "/refresh", { method: "POST" });
          if (r.ok) {
            showToast(t("refreshed", { id: p.id, n: r.data.model_count || 0 }));
          } else {
            showToast((r.data && r.data.error) || "Refresh failed");
          }
          await syncAll();
        } finally {
          b.disabled = false;
        }
      }
    });

    const headerActions = [refreshBtn];
    if (cd || hasCoolingKey(p)) {
      headerActions.push(el("button", {
        type: "button",
        class: "btn warn",
        text: t("clear_cd"),
        title: t("clear_cd_hint"),
        onClick: () => clearCooldown(p.id)
      }));
    }

    const switches = [
      renderTogglePill(t("sw_enabled"), !!p.enabled, (ev) => {
        ev.currentTarget.disabled = true;
        patchProvider(p.id, { enabled: !p.enabled });
      }),
      (p.id === "openrouter" || p.free_only) ? renderTogglePill(t("sw_free_only"), !!p.free_only, (ev) => {
        ev.currentTarget.disabled = true;
        patchProvider(p.id, { free_only: !p.free_only, refresh: true });
      }) : null,
      renderTogglePill(t("sw_include_non_chat"), !!p.include_non_chat, (ev) => {
        ev.currentTarget.disabled = true;
        patchProvider(p.id, { include_non_chat: !p.include_non_chat, refresh: true });
      })
    ].filter(Boolean);

    let preferCtl = null;
    if (epProtos.length > 1) {
      const sel = el("select", { class: "select-sm", "aria-label": t("lbl_prefer_proto") },
        epProtos.map((proto) => el("option", { value: proto, text: proto }))
      );
      sel.value = epProtos.includes(p.prefer) ? p.prefer : epProtos[0];
      sel.addEventListener("change", () => {
        sel.disabled = true;
        patchProvider(p.id, { prefer: sel.value });
      });
      preferCtl = el("label", { class: "prefer-ctl" },
        el("span", { text: t("lbl_prefer_proto") }),
        sel
      );
    }

    let keyStratCtl = null;
    if (!p.no_key && (p.key_count || 0) > 1) {
      const ksel = el("select", { class: "select-sm", "aria-label": t("lbl_key_strategy") }, [
        el("option", { value: "round-robin", text: "round-robin" }),
        el("option", { value: "sticky", text: "sticky" })
      ]);
      ksel.value = p.key_strategy === "round-robin" ? "round-robin" : "sticky";
      ksel.addEventListener("change", () => {
        ksel.disabled = true;
        patchProvider(p.id, { key_strategy: ksel.value });
      });
      keyStratCtl = el("label", { class: "prefer-ctl" },
        el("span", { text: t("lbl_key_strategy") }),
        ksel
      );
    }

    const summaryCard = el("div", { class: "card detail-card" },
      el("div", { class: "panel-head" },
        el("div", null,
          el("div", { style: "display:flex;align-items:center;gap:8px;flex-wrap:wrap" },
            el("h2", { style: "margin:0;font-size:16px", text: p.display_name || p.id }),
            el("span", { class: "tag mono", text: p.id }),
            el("span", { class: st.tag, text: st.label }),
            p.free_only ? el("span", { class: "tag ok", text: "Free Only" }) : null,
            p.include_non_chat ? el("span", { class: "tag purple", text: "+Non-Chat" }) : null
          )
        ),
        el("div", { class: "top-actions" }, headerActions)
      ),
      el("div", { class: "kv-grid" },
        el("div", { class: "kv-box" },
          el("div", { class: "kv-label", text: t("protocols") }),
          el("div", { class: "kv-val", text: (p.native || []).join(", ") || p.prefer || "-" })
        ),
        el("div", { class: "kv-box" },
          el("div", { class: "kv-label", text: t("keys") }),
          el("div", { class: "kv-val", text: keysStr }),
          keyPillsNode,
          inlineKeyNode
        ),
        el("div", { class: "kv-box" },
          el("div", { class: "kv-label", text: t("endpoints") }),
          epNodes
        )
      ),
      el("div", { class: "runtime-controls" },
        el("div", { class: "runtime-switches" }, switches),
        el("div", { class: "runtime-switches" }, [keyStratCtl, preferCtl].filter(Boolean))
      ),
      el("div", { id: "providerStatsMount" }, renderProviderStatsStrip(p)),
      p.preset === "cloudflare" ? el("div", { class: "notice-banner", text: t("workers_catalog") }) :
        p.free_only ? el("div", { class: "notice-banner", text: t("free_only_banner") }) : null,
      cd && cd.reason ? el("div", { class: "notice-banner warn", text: "Cooldown (" + (cd.failures || 1) + "x): " + cd.reason }) : null,
      p.catalog_error ? el("div", { class: "notice-banner err", text: "Catalog error: " + p.catalog_error }) : null
    );

    const searchInput = el("input", {
      type: "search",
      class: "models-search",
      placeholder: t("search_models"),
      value: state.providerQueries[p.id] || ""
    });
    searchInput.addEventListener("input", () => {
      state.providerQueries[p.id] = searchInput.value;
      renderProviderModelRows(p);
    });
    searchInput.addEventListener("keydown", (ev) => {
      if (ev.key === "Escape" && searchInput.value) {
        ev.stopPropagation();
        searchInput.value = "";
        state.providerQueries[p.id] = "";
        renderProviderModelRows(p);
      }
    });

    const modelsCard = el("div", { class: "card" },
      el("div", { class: "models-head" },
        el("div", null,
          el("strong", { text: p.display_name || p.id }),
          " ",
          el("span", { class: "muted-count", id: "providerModelsCountLabel" })
        ),
        searchInput
      ),
      el("div", { class: "model-rows", id: "providerModelsRows" })
    );

    pane.replaceChildren(...[summaryCard, isOpenAIProvider(p) ? renderFamilyEffortCard() : null, modelsCard].filter(Boolean));
    renderProviderModelRows(p);
  }

  function isOpenAIProvider(p) {
    return p.preset === "openai" || p.id === "openai";
  }

  async function loadFamilyEfforts() {
    const res = await apiJSON("/api/gateway/reasoning-defaults");
    if (!res.ok) throw new Error(res.data.error || t("effort_error"));
    state.familyEfforts = res.data.families || [];
    return state.familyEfforts;
  }

  // OpenAI family defaults (Luna/Terra/Sol/Astra) live with the OpenAI backend they apply to.
  function renderFamilyEffortCard() {
    const fields = el("div", { class: "form-grid" });
    const status = el("div", { class: "sub", role: "status" });
    const draw = (families) => {
      fields.replaceChildren(...families.map((row) => {
        const name = row.family[0].toUpperCase() + row.family.slice(1);
        const id = "effort-" + row.family;
        const select = el("select", { id }, row.options.map((effort) =>
          el("option", { value: effort, text: effort === "upstream" ? t("effort_upstream") : effort })));
        select.value = row.effort;
        select.addEventListener("change", async () => {
          select.disabled = true;
          try {
            const saved = await apiJSON("/api/gateway/reasoning-defaults/" + encodeURIComponent(row.family), {
              method: "PUT", headers: { "Content-Type": "application/json" },
              body: JSON.stringify({ effort: select.value })
            });
            if (!saved.ok) throw new Error(saved.data.error || t("effort_error"));
            row.effort = saved.data.effort;
            showToast(t("effort_saved", { family: name }));
            syncAll().catch((err) => showToast(err.message));
          } catch (e) {
            select.value = row.effort;
            status.textContent = e.message;
          } finally {
            select.disabled = false;
          }
        });
        return el("div", { class: "field" }, el("label", { for: id, text: name }), select);
      }));
    };
    if (state.familyEfforts) draw(state.familyEfforts);
    else loadFamilyEfforts().then(draw).catch((e) => { status.textContent = e.message; });
    return el("div", { class: "card detail-card", id: "familyEffortCard" },
      el("div", { class: "panel-head" },
        el("div", null,
          el("h2", { style: "margin:0;font-size:14px", text: t("effort_title") }),
          el("p", { class: "sub", text: t("effort_help") })
        )
      ),
      fields,
      status
    );
  }

  function kindLabel(kind) {
    const zh = { chat: "对话", embedding: "向量", rerank: "重排", image: "图像", audio: "语音", video: "视频", moderation: "审核", other: "其他", unknown: "类型待确认" };
    return state.lang === "zh" ? zh[kind] || zh.unknown : (kind || "unknown");
  }

  function modelDate(label, value) {
    if (!value || !value.date) return null;
    const date = el("time", { datetime: value.date, text: (value.earliest ? t("earliest") + " " : "") + value.date });
    const source = value.source || "";
    return el("span", { class: "model-date", title: source }, t(value.event === "endpoint_deprecation" ? "endpoint_deprecation" : label) + " ",
      source.startsWith("https://") ? el("a", { href: source, target: "_blank", rel: "noopener noreferrer" }, date) : date);
  }

  function renderProviderModelRows(p) {
    const container = $("#providerModelsRows");
    const countLabel = $("#providerModelsCountLabel");
    if (!container) return;

    const allModels = p.model_entries || [];
    const q = (state.providerQueries[p.id] || "").trim().toLowerCase();
    const words = q ? q.split(/\s+/).filter(Boolean) : [];
    const filtered = words.length
      ? allModels.filter((m) => words.every((w) => [m.id, m.kind, kindLabel(m.kind)].join(" ").toLowerCase().includes(w)))
      : allModels;

    if (countLabel) {
      countLabel.textContent = "(" + t("showing_models", { shown: filtered.length, total: allModels.length }) + ")";
    }

    if (allModels.length === 0) {
      container.replaceChildren(el("div", { class: "empty-state", text: t("no_models") }));
      return;
    }
    if (filtered.length === 0) {
      container.replaceChildren(el("div", { class: "empty-state", text: t("no_matches", { q: q }) }));
      return;
    }

    const frag = document.createDocumentFragment();
    const openGroups = new Set(Array.from(container.querySelectorAll("details[data-retired-group][open]"), (node) => node.dataset.retiredGroup));
    const retiredGroups = new Map();
    filtered.forEach((entry) => {
      const modelId = entry.id;
      const profiles = entry.test_profiles;
      const canChat = profiles.includes("openai-chat");
      const probeKey = p.id + "|" + modelId;
      const probe = state.modelProbes[probeKey];
      const isExpanded = !!state.probeExpanded[probeKey];

      let dotCls = "";
      let statusTag = null;
      if (probe) {
        if (probe.busy) {
          dotCls = "busy";
          statusTag = el("span", { class: "tag warn", text: t("btn_testing") });
        } else if (probe.code === "not_applicable" || probe.code === "test_target_changed") {
          statusTag = el("span", { class: "tag", text: probe.code === "not_applicable" ? t("no_model_test") : probe.error });
        } else if (probe.ok) {
          dotCls = "ok";
          statusTag = el("span", { class: "tag ok mono", text: "HTTP " + probe.status_code + " · " + probe.duration_ms + "ms" });
        } else {
          dotCls = "err";
          statusTag = el("span", { class: "tag err mono", text: "HTTP " + (probe.status_code || 0) + " ERR" });
        }
      }

      const detailBox = probe && isExpanded ? buildInlineProbeDetail(p.id, modelId, probe) : null;

      const row = el("div", { class: "model-row" },
        el("div", { class: "model-row-main" },
          el("div", { class: "model-row-id" },
            el("i", { class: "dot " + dotCls }),
            el("button", {
              type: "button",
              class: "model-id-btn",
              title: "Click to copy model ID",
              text: modelId,
              onClick: () => copyText(modelId)
            }),
            el("span", { class: "tag", title: entry.type_source, text: (entry.operations || [entry.kind]).map(kindLabel).join(" / ") }),
            entry.status === "retired" ? el("span", { class: "tag", text: state.lang === "zh" ? "已下线" : "Retired" }) : null,
            statusTag
          ),
          el("div", { class: "model-row-actions" },
            probe && !probe.busy ? el("button", {
              type: "button",
              class: "btn sm subtle",
              text: isExpanded ? t("btn_hide") : "Details",
              onClick: () => {
                state.probeExpanded[probeKey] = !isExpanded;
                renderProviderModelRows(p);
              }
            }) : null,
            el("button", {
              type: "button",
              class: "btn sm",
              disabled: !p.available || !profiles.length || !!(probe && probe.busy),
              text: probe && probe.busy ? t("btn_testing") : !profiles.length ? t("no_model_test") : canChat ? t("btn_test") : t("test_" + profiles[0]),
              onClick: () => probeProviderModel(p, entry)
            }),
            el("button", {
              type: "button",
              class: "btn sm primary",
              hidden: !canChat && profiles.length <= 1,
              disabled: !p.available,
              text: canChat ? t("btn_chat_protocols") : t("nav_tester"),
              onClick: () => jumpToTester(modelId, p.id, true, true)
            }),
            el("button", {
              type: "button",
              class: "btn sm subtle",
              text: t("btn_bind"),
              onClick: () => jumpToRoutingEditor(modelId, p.id, modelId)
            })
          )
        ),
        el("div", { class: "model-dates" }, modelDate("released_on", entry.released_on), modelDate("listed_on", entry.listed_on), modelDate("retires_on", entry.retires_on)),
        detailBox
      );
      if (entry.status === "retired") {
        let group = retiredGroups.get(entry.kind);
        if (!group) {
          const label = state.lang === "zh" ? "已下线" : "Retired";
          const key = p.id + "|" + entry.kind;
          group = el("details", { class: "retired-models", "data-retired-group": key, open: !!q || openGroups.has(key) }, el("summary", { text: kindLabel(entry.kind) + " · " + label }));
          retiredGroups.set(entry.kind, group);
          frag.appendChild(group);
        }
        group.appendChild(row);
      } else {
        frag.appendChild(row);
      }
    });
    container.replaceChildren(frag);
  }

  function buildInlineProbeDetail(providerId, modelId, probe) {
    if (probe.busy) {
      return el("div", { class: "model-probe-detail", text: t("btn_testing") });
    }
    const routeTxt = probe.route ? ("route: " + probe.route + (probe.route_source ? " (" + probe.route_source + ")" : "")) : "";
    const msg = probe.ok ? (probe.text || probe.summary || "OK") : (probe.error || probe.summary || probe.snippet || "Failed");
    return el("div", { class: "model-probe-detail" + (probe.ok ? "" : " err") },
      el("div", { class: "model-probe-meta" },
        el("span", { class: "mono", text: (probe.provider || providerId) + " → " + (probe.upstream_model || modelId) }),
        routeTxt ? el("span", { class: "tag " + (probe.route === "passthrough" ? "ok" : "purple"), text: routeTxt }) : null,
        el("span", { class: "mono", text: String(probe.duration_ms || 0) + " ms" }),
        el("button", {
          type: "button",
          class: "btn sm primary",
          style: "margin-left:auto",
          text: t("nav_tester"),
          onClick: () => jumpToTester(modelId, providerId, false, true)
        })
      ),
      el("div", { style: "white-space:pre-wrap;overflow-wrap:anywhere;word-break:break-word", text: msg })
    );
  }

  async function probeProviderModel(p, entry) {
    const modelId = entry.id;
    if (!entry.test_profiles.length) return;
    const key = p.id + "|" + modelId;
    state.modelProbes[key] = { busy: true };
    state.probeExpanded[key] = true;
    renderProviderModelRows(p);

    try {
      const { data } = await apiJSON("/api/gateway/test", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          protocol: entry.test_profiles[0],
          native: true,
          expected_model: modelId,
          model: modelId,
          provider: p.id,
          prompt: DEFAULT_PROMPT_TEXT
        })
      });
      state.modelProbes[key] = Object.assign({ busy: false }, data);
    } catch (err) {
      state.modelProbes[key] = { ok: false, error: err.message };
    }
    state.probeExpanded[key] = true;
    if (state.selectedProviderId === p.id) {
      renderProviderModelRows(p);
    }
    refreshStatsOnly();
  }

  // View 2: Routing — where a public model name goes, and why
  const STRATEGIES = ["failover", "pinned", "rotate", "usage", "fastest"];

  function healthDot(health) {
    return health === "ok" ? "ok" : health === "degraded" ? "warn" : "err";
  }

  function stateDot(st) {
    return st === "ok" ? "ok" : st === "keys_cooling" || st === "cooling" ? "warn" : "err";
  }

  function stateLabel(c) {
    switch (c.state) {
      case "ok": return t("health_ok");
      case "keys_cooling": return t("state_keys_cooling");
      case "cooling": return t("state_cooling");
      case "disabled": return t(c.state_detail === "off" ? "state_off" : "state_no_credentials");
      case "unregistered": return t("state_unregistered");
      default: return c.state || "?";
    }
  }

  // Punctuation follows the UI language.
  function colon() {
    return state.lang === "zh" ? "：" : ": ";
  }

  function stateText(c) {
    let text = stateLabel(c);
    if (c.state_detail && (c.state === "keys_cooling" || c.state === "cooling")) {
      text += state.lang === "zh" ? "（" + c.state_detail + "）" : " (" + c.state_detail + ")";
    }
    if (c.state_seconds > 0) text += t("state_recover_in", { t: formatDurationSec(c.state_seconds) });
    return text;
  }

  function routeCandidates(m) {
    return (m && m.candidates) || [];
  }

  function savedRoutes(m) {
    return routeCandidates(m).filter((c) => c.source === "db");
  }

  function routeMatches(m, q) {
    if ((m.client_model || "").toLowerCase().includes(q)) return true;
    if ((m.canonical_id || "").toLowerCase().includes(q)) return true;
    return routeCandidates(m).some((c) =>
      (c.provider || "").toLowerCase().includes(q) || (c.target_model || "").toLowerCase().includes(q));
  }

  function routeGroups() {
    const q = state.routing.query.trim().toLowerCase();
    const groups = { aliases: [], multi: [], catalog: [], catalogTotal: 0, stale: [], staleRoutes: 0 };
    state.models.forEach((m) => {
      const routes = savedRoutes(m);
      const dead = routes.filter((c) => c.unregistered).length;
      groups.staleRoutes += dead;
      const hit = !q || routeMatches(m, q);
      if (m.explicit && dead === routes.length) {
        if (hit) groups.stale.push(m);
      } else if (m.explicit) {
        if (hit) groups.aliases.push(m);
      } else if (m.multi_backend) {
        if (hit) groups.multi.push(m);
      } else if (q && hit) {
        groups.catalog.push(m);
      }
    });
    groups.catalogTotal = groups.catalog.length;
    groups.catalog = groups.catalog.slice(0, 20);
    return groups;
  }

  function currentRouteModel() {
    return state.models.find((m) => m.client_model === state.routing.selected) || null;
  }

  function selectRoute(name) {
    state.routing.selected = name;
    state.routing.creating = false;
    state.routing.addProvider = "";
    state.routing.addModel = "";
    const hash = "#routing/" + encodeURIComponent(name);
    if (state.view === "routing" && window.location.hash !== hash) history.replaceState(null, "", hash);
    renderRoutingView();
  }

  function routeRailItem(m) {
    const cands = routeCandidates(m);
    const serving = m.serving_index >= 0 ? cands[m.serving_index] : null;
    const count = m.explicit ? savedRoutes(m).length : cands.length;
    return el("button", {
      type: "button",
      class: "rail-item" + (m.client_model === state.routing.selected && !state.routing.creating ? " on" : ""),
      title: m.client_model,
      onClick: () => selectRoute(m.client_model)
    },
      el("div", { class: "rail-item-main" },
        el("div", { class: "rail-item-title" },
          el("i", { class: "dot " + healthDot(m.health) }),
          el("span", { class: "rail-item-name mono", text: m.client_model })
        ),
        el("div", { class: "rail-item-sub", text: serving ? "→ " + serving.provider : t("route_nowhere") })
      ),
      el("div", { class: "rail-item-right" },
        el("span", { class: "muted-count", text: t("candidate_count", { count }) }),
        m.explicit && m.strategy !== "failover" ? el("span", { class: "muted-count", text: t("strategy_" + m.strategy) }) : null
      )
    );
  }

  function renderRoutesRail(groups) {
    const list = $("#routesRailList");
    const foot = $("#routesRailFoot");
    if (!list) return;
    const section = (key, items, extra) => items.length ? [
      el("div", { class: "rail-group", text: t(key) + " (" + items.length + ")" }),
      items.map(routeRailItem),
      extra || null
    ] : null;
    const nodes = [
      section("routes_group_aliases", groups.aliases),
      section("routes_group_multi", groups.multi),
      section("routes_group_catalog", groups.catalog, groups.catalogTotal > groups.catalog.length
        ? el("div", { class: "rail-note", text: t("routes_catalog_more", { n: groups.catalogTotal - groups.catalog.length }) }) : null),
      state.routing.showStale ? section("routes_group_stale", groups.stale) : null
    ].flat(Infinity).filter(Boolean);
    list.replaceChildren(...(nodes.length ? nodes : [el("div", { class: "rail-note", text: t("routes_no_match") })]));

    foot.hidden = groups.staleRoutes === 0;
    if (groups.staleRoutes > 0) {
      foot.replaceChildren(el("div", { class: "rail-stale" },
        el("span", { text: "⚠ " + t("routes_stale_banner", { n: groups.staleRoutes }) }),
        groups.stale.length ? el("button", {
          type: "button",
          class: "btn sm subtle",
          text: t(state.routing.showStale ? "routes_stale_hide" : "routes_stale_view"),
          onClick: () => { state.routing.showStale = !state.routing.showStale; renderRoutingView(); }
        }) : null,
        el("button", { type: "button", class: "btn sm", text: t("routes_stale_cleanup"), onClick: () => cleanupStaleRoutes(groups.staleRoutes) })
      ));
    }
  }

  function routeHealthBanner(m) {
    const cands = routeCandidates(m);
    const serving = m.serving_index >= 0 ? cands[m.serving_index] : null;
    const goes = (key) => serving ? t(key, { n: m.serving_index + 1, provider: serving.provider, model: serving.target_model }) : "";
    const skipped = cands
      .map((c, i) => ({ c, i }))
      .filter(({ c }) => c.state !== "ok" && (!m.explicit || c.source === "db"))
      .map(({ c, i }) => el("li", { text: "#" + (i + 1) + " " + c.provider + colon() + stateText(c) }));
    let lead;
    if (m.health === "ok") {
      lead = t("health_ok") + colon() + goes("route_goes");
    } else if (m.health === "degraded") {
      const rotating = ["rotate", "usage", "fastest"].includes(m.strategy);
      lead = t("health_degraded") + colon() + (rotating
        ? t("route_rotating", { how: t("strategy_" + m.strategy), ok: cands.filter((c) => c.state === "ok").length })
        : goes("route_goes_now"));
    } else if (serving && m.strategy === "pinned") {
      lead = t("health_down") + colon() + t("route_pinned_down", { provider: serving.provider });
    } else if (serving) {
      lead = t("health_down") + colon() + t("route_last_resort", { n: m.serving_index + 1, provider: serving.provider });
    } else {
      lead = t("health_down") + colon() + t("route_down");
    }
    const cls = m.health === "ok" ? "notice-banner" : m.health === "degraded" ? "notice-banner warn" : "notice-banner err";
    return el("div", { class: cls + " route-health", role: "status" },
      el("div", { text: lead }),
      skipped.length ? el("ul", null, skipped) : null
    );
  }

  function renderRouteCandidateRow(m, c, idx, routes) {
    const isRoute = c.source === "db";
    const pos = isRoute ? routes.indexOf(c) : -1;
    const advanced = state.routing.advanced;
    const serving = idx === m.serving_index;
    const recoverable = c.state === "cooling" || c.state === "keys_cooling";
    const first = m.explicit ? pos === 0 : idx === 0;
    return el("div", { class: "cand-row" + (serving ? " active" : "") },
      el("div", { class: "cand-left" },
        m.explicit && isRoute ? el("span", { class: "cand-move" },
          el("button", { type: "button", class: "btn sm subtle", text: "↑", title: t("move_up"), "aria-label": t("move_up") + " " + c.provider, disabled: pos <= 0, onClick: () => moveRoute(m, pos, -1) }),
          el("button", { type: "button", class: "btn sm subtle", text: "↓", title: t("move_down"), "aria-label": t("move_down") + " " + c.provider, disabled: pos >= routes.length - 1, onClick: () => moveRoute(m, pos, 1) })
        ) : null,
        el("span", { class: "tag mono", text: "#" + (idx + 1) }),
        el("i", { class: "dot " + stateDot(c.state), title: stateText(c) }),
        el("strong", { text: c.provider }),
        el("span", { class: "mono", text: "→ " + (c.target_model || m.client_model) }),
        serving ? el("span", { class: "tag accent", text: t("serving_here") }) : null,
        c.state !== "ok" ? el("span", { class: "tag " + (stateDot(c.state) === "warn" ? "warn" : "err"), text: stateLabel(c) + (c.state_seconds > 0 ? " · " + formatDurationSec(c.state_seconds) : ""), title: stateText(c) }) : null,
        c.latency_ms > 0 ? el("span", { class: "tag", text: c.latency_ms + " ms", title: t("latency_hint") }) : null,
        c.free_only ? el("span", { class: "tag ok", text: "free" }) : null,
        advanced ? [
          el("span", { class: "tag", text: isRoute ? t("source_route") : t("source_catalog") + (c.match_kind === "canonical" ? " · " + t("match_canonical") : "") }),
          Array.isArray(c.native) && c.native.length ? el("span", { class: "tag", text: c.native.join(" / ") }) : null,
          c.reasoning?.options?.length || c.default_reasoning_effort ? renderCandidateReasoning(c) : null
        ] : null
      ),
      el("div", { class: "cand-right" },
        recoverable ? el("button", { type: "button", class: "btn sm subtle", text: t("clear_cd"), title: t("clear_cd_hint"), onClick: () => clearCooldown(c.provider) }) : null,
        el("button", {
          type: "button",
          class: "btn sm subtle",
          text: t("btn_test"),
          disabled: !c.available,
          onClick: () => isRoute
            ? jumpToTester(c.client_model || m.client_model, c.provider, true, false, c.id)
            : jumpToTester(c.target_model || m.client_model, c.provider, true, true)
        }),
        !first && c.available ? el("button", {
          type: "button",
          class: "btn sm",
          text: t("set_preferred"),
          onClick: () => m.explicit
            ? selectPrimaryBackend(m.client_model, c.provider, c.target_model || m.client_model)
            : promoteCatalogCandidate(m, c)
        }) : null,
        isRoute && c.id ? el("button", {
          type: "button",
          class: "btn sm danger",
          text: t("remove_cand"),
          onClick: () => {
            if (!window.confirm(t("remove_cand_confirm", { model: m.client_model, provider: c.provider, target: c.target_model }))) return;
            deleteRouteCandidate(c.id);
          }
        }) : null
      )
    );
  }

  function providerModelIds(p) {
    if (!p) return [];
    if (Array.isArray(p.models) && p.models.length) return p.models;
    return (p.model_entries || []).map((e) => e.id);
  }

  function renderAddCandidate(m) {
    const taken = new Set(routeCandidates(m).filter((c) => m.explicit ? c.source === "db" : true).map((c) => c.provider));
    const providers = state.providers.filter((p) => p.available);
    const provSel = el("select", { "aria-label": t("add_cand_provider") },
      providers.map((p) => el("option", { value: p.id, text: p.id + (taken.has(p.id) ? " · " + t("already_candidate") : "") })));
    const fallback = providers.find((p) => !taken.has(p.id)) || providers[0];
    provSel.value = state.routing.addProvider && providers.some((p) => p.id === state.routing.addProvider)
      ? state.routing.addProvider : (fallback ? fallback.id : "");
    const listId = "routeAddModels";
    const datalist = el("datalist", { id: listId });
    const modelInput = el("input", { type: "text", list: listId, placeholder: t("add_cand_model_ph"), autocomplete: "off", spellcheck: "false", "aria-label": t("add_cand_model") });
    const fillModels = () => {
      const p = state.providers.find((x) => x.id === provSel.value);
      const ids = providerModelIds(p);
      datalist.replaceChildren(...ids.slice(0, 500).map((id) => el("option", { value: id })));
      if (!modelInput.value || modelInput.dataset.auto === "1") {
        const guess = ids.includes(m.client_model) ? m.client_model : (ids.find((id) => id.endsWith("/" + m.client_model)) || "");
        modelInput.value = state.routing.addModel || guess;
        modelInput.dataset.auto = "1";
      }
    };
    provSel.addEventListener("change", () => { state.routing.addProvider = provSel.value; state.routing.addModel = ""; modelInput.dataset.auto = "1"; fillModels(); });
    modelInput.addEventListener("input", () => { modelInput.dataset.auto = ""; });
    fillModels();
    const addBtn = el("button", {
      type: "button",
      class: "btn primary",
      text: t("add_cand_btn"),
      onClick: async () => {
        addBtn.disabled = true;
        try {
          await addRouteCandidate(m, provSel.value, modelInput.value.trim() || m.client_model);
          state.routing.addProvider = "";
          state.routing.addModel = "";
        } finally {
          addBtn.disabled = false;
        }
      }
    });
    return el("div", { class: "add-cand" },
      el("div", { class: "field" }, el("label", { text: t("add_cand_provider") }), provSel),
      el("div", { class: "field" }, el("label", { text: t("add_cand_model") }), modelInput, datalist),
      el("div", { class: "field form-actions" }, addBtn)
    );
  }

  function renderNewAliasCard() {
    const providers = state.providers.filter((p) => p.available);
    const nameInput = el("input", { type: "text", placeholder: "pkm-chat", autocomplete: "off", spellcheck: "false", value: state.routing.query.trim() });
    const provSel = el("select", null, providers.map((p) => el("option", { value: p.id, text: p.id })));
    if (state.routing.addProvider) provSel.value = state.routing.addProvider;
    const datalist = el("datalist", { id: "newAliasModels" });
    const modelInput = el("input", { type: "text", list: "newAliasModels", placeholder: t("add_cand_model_ph"), autocomplete: "off", spellcheck: "false", value: state.routing.addModel || "" });
    const fill = () => {
      const p = state.providers.find((x) => x.id === provSel.value);
      datalist.replaceChildren(...providerModelIds(p).slice(0, 500).map((id) => el("option", { value: id })));
    };
    provSel.addEventListener("change", fill);
    fill();
    const stratSel = el("select", null, STRATEGIES.map((s) => el("option", { value: s, text: t("strategy_" + s) })));
    const create = el("button", {
      type: "button",
      class: "btn primary",
      text: t("new_alias_create"),
      onClick: async () => {
        const name = nameInput.value.trim();
        if (!name || !provSel.value) {
          showToast(t("new_alias_need"));
          return;
        }
        create.disabled = true;
        const ok = await selectPrimaryBackend(name, provSel.value, modelInput.value.trim() || name, stratSel.value);
        create.disabled = false;
        if (ok) {
          state.routing.addProvider = "";
          state.routing.addModel = "";
          selectRoute(name);
          showToast(t("alias_created", { model: name }));
        }
      }
    });
    const field = (label, ctl) => el("div", { class: "field" }, el("label", { text: label }), ctl);
    return el("div", { class: "card detail-card" },
      el("div", { class: "panel-head" },
        el("div", null,
          el("h2", { style: "margin:0;font-size:16px", text: t("new_alias_title") }),
          el("p", { class: "sub", text: t("new_alias_sub") })
        )
      ),
      el("div", { class: "form-grid" },
        field(t("new_alias_name"), nameInput),
        field(t("add_cand_provider"), provSel),
        el("div", { class: "field" }, el("label", { text: t("add_cand_model") }), modelInput, datalist),
        field(t("strategy_label"), stratSel),
        el("div", { class: "field form-actions" },
          create,
          el("button", { type: "button", class: "btn", text: t("cancel"), onClick: () => { state.routing.creating = false; renderRoutingView(); } })
        )
      )
    );
  }

  function renderRouteDetail() {
    const pane = $("#routeDetailPane");
    if (!pane) return;
    if (state.routing.creating) {
      pane.replaceChildren(renderNewAliasCard());
      return;
    }
    const m = currentRouteModel();
    if (!m) {
      pane.replaceChildren(el("div", { class: "card empty-state", text: t("routes_empty") }));
      return;
    }
    const cands = routeCandidates(m);
    const routes = savedRoutes(m);
    const stratSel = el("select", { "aria-label": t("strategy_label") },
      STRATEGIES.map((s) => el("option", { value: s, text: t("strategy_" + s) })));
    stratSel.value = m.strategy || "failover";
    stratSel.addEventListener("change", () => {
      stratSel.disabled = true;
      updateModelPolicy(m.client_model, stratSel.value);
    });

    const head = el("div", { class: "card detail-card" },
      el("div", { class: "panel-head" },
        el("div", { class: "route-head-row" },
          el("h2", { class: "mono", style: "margin:0;font-size:16px", text: m.client_model }),
          el("span", { class: "tag " + healthDot(m.health), text: t("health_" + (m.health || "down")) }),
          el("span", { class: "tag", text: m.explicit ? t("route_kind_alias") : t("route_kind_catalog") })
        ),
        el("div", { class: "top-actions" },
          el("button", { type: "button", class: "btn sm primary", text: t("btn_test"), disabled: m.serving_index < 0, onClick: () => jumpToTester(m.client_model, "", true) }),
          m.explicit ? el("button", { type: "button", class: "btn sm danger", text: t("delete_alias"), onClick: () => deleteAlias(m) }) : null
        )
      ),
      el("div", { class: "strategy-row" },
        el("label", { class: "prefer-ctl" }, el("span", { text: t("strategy_label") }), stratSel),
        el("span", { class: "sub", text: t("strategy_" + (m.strategy || "failover") + "_desc") })
      ),
      routeHealthBanner(m)
    );

    const advBtn = el("button", {
      type: "button",
      class: "toggle-pill" + (state.routing.advanced ? " on" : ""),
      "aria-pressed": String(!!state.routing.advanced),
      onClick: () => { state.routing.advanced = !state.routing.advanced; renderRouteDetail(); }
    }, el("i", { class: "toggle-dot" }), el("span", { text: t("show_advanced") }));

    // Saved routes come first in the view; catalog matches beside them are not used, so they are only offered.
    const shown = m.explicit ? routes : cands;
    const unused = m.explicit ? cands.filter((c) => c.source !== "db" && c.available) : [];
    const list = el("div", { class: "route-candidates" },
      shown.length ? shown.map((c, idx) => renderRouteCandidateRow(m, c, idx, routes)) : el("div", { class: "empty-state", text: t("route_down") }));

    const candCard = el("div", { class: "card detail-card" },
      el("div", { class: "panel-head" },
        el("div", null,
          el("h2", { style: "margin:0;font-size:14px", text: t("cand_title") + " (" + shown.length + ")" }),
          el("p", { class: "sub", text: m.explicit ? t("cand_order_hint") : t("catalog_unsaved") })
        ),
        el("div", { class: "top-actions" },
          !m.explicit && cands.some((c) => c.available) ? el("button", { type: "button", class: "btn sm", text: t("save_as_routes"), onClick: () => syncModelFailover(m.client_model) }) : null,
          advBtn
        )
      ),
      list,
      unused.length ? el("div", { class: "cand-others" },
        el("span", { class: "sub", text: t("cand_others") }),
        unused.map((c) => el("button", {
          type: "button",
          class: "btn sm subtle",
          text: "+ " + c.provider + " → " + c.target_model,
          onClick: () => addRouteCandidate(m, c.provider, c.target_model)
        }))
      ) : null,
      el("h3", { class: "add-cand-title", text: t("add_cand_title") }),
      renderAddCandidate(m)
    );

    pane.replaceChildren(head, candCard);
  }

  function renderRoutingView() {
    if (!$("#routesRailList")) return;
    const groups = routeGroups();
    if (!state.routing.creating && !currentRouteModel() && state.models.length) {
      const first = groups.aliases[0] || groups.multi[0] || groups.catalog[0];
      state.routing.selected = first ? first.client_model : "";
    }
    $("#routesRailCount").textContent = String(groups.aliases.length);
    renderRoutesRail(groups);
    renderRouteDetail();
  }

  function jumpToRoutingEditor(clientModel, providerId, targetModel) {
    state.routing.addProvider = providerId || "";
    state.routing.addModel = targetModel || "";
    if (state.models.some((m) => m.client_model === clientModel)) {
      state.routing.selected = clientModel;
      state.routing.creating = false;
    } else {
      state.routing.creating = true;
    }
    setView("routing");
  }

  async function moveRoute(m, pos, dir) {
    const ids = savedRoutes(m).map((c) => c.id);
    const to = pos + dir;
    if (to < 0 || to >= ids.length) return;
    [ids[pos], ids[to]] = [ids[to], ids[pos]];
    const r = await apiJSON("/api/gateway/candidates/order", {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ client_model: m.client_model, ids })
    });
    if (!r.ok) {
      showToast((r.data && r.data.error) || t("reorder_failed"));
      await syncAll();
      return;
    }
    const i = state.models.findIndex((x) => x.client_model === m.client_model);
    if (i >= 0) state.models[i] = r.data;
    renderRoutingView();
    showToast(t("reordered"));
  }

  async function addRouteCandidate(m, provider, targetModel) {
    if (!provider) return;
    if (!m.explicit && routeCandidates(m).some((c) => c.available)) {
      if (!(await syncModelFailover(m.client_model, true))) return;
    }
    const r = await apiJSON("/api/model-routes", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ client_model: m.client_model, target_provider: provider, target_model: targetModel, priority: 50 })
    });
    if (!r.ok) {
      showToast((r.data && r.data.error) || t("add_cand_failed"));
      return;
    }
    showToast(t("added_route", { model: m.client_model, provider }));
    await syncAll();
  }

  async function promoteCatalogCandidate(m, c) {
    if (!(await syncModelFailover(m.client_model, true))) return;
    await selectPrimaryBackend(m.client_model, c.provider, c.target_model || m.client_model);
  }

  async function deleteAlias(m) {
    if (!window.confirm(t("delete_alias_confirm", { model: m.client_model, n: savedRoutes(m).length }))) return;
    const r = await apiJSON("/api/gateway/alias?model=" + encodeURIComponent(m.client_model), { method: "DELETE" });
    if (!r.ok) {
      showToast((r.data && r.data.error) || t("delete_alias_failed"));
      return;
    }
    showToast(t("alias_deleted", { model: m.client_model }));
    state.routing.selected = "";
    if (state.view === "routing") history.replaceState(null, "", "#routing");
    await syncAll();
  }

  async function cleanupStaleRoutes(n) {
    if (!window.confirm(t("routes_cleanup_confirm", { n }))) return;
    const r = await apiJSON("/api/gateway/routing/cleanup", { method: "POST" });
    if (!r.ok) {
      showToast((r.data && r.data.error) || t("routes_cleanup_failed"));
      return;
    }
    state.routing.showStale = false;
    showToast(t("routes_cleaned", { n: r.data.deleted || 0 }));
    await syncAll();
  }

  async function syncModelFailover(clientModel, quiet) {
    const r = await apiJSON("/api/gateway/models/" + encodeURIComponent(clientModel) + "/failover", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ client_model: clientModel, strategy: "failover" })
    });
    if (!r.ok) {
      showToast((r.data && r.data.error) || t("save_routes_failed"));
      return false;
    }
    if (!quiet) {
      showToast(t("synced_failover", { model: clientModel }));
      await syncAll();
    }
    return true;
  }

  async function selectPrimaryBackend(clientModel, provider, targetModel, strategy) {
    const r = await apiJSON("/api/gateway/select", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        client_model: clientModel,
        provider: provider,
        target_model: targetModel || clientModel,
        clear_cooldown: false,
        strategy
      })
    });
    if (!r.ok) {
      showToast((r.data && r.data.error) || t("switch_failed"));
      return false;
    }
    showToast(t("switched", { model: clientModel, provider }));
    await syncAll();
    return true;
  }

  async function deleteRouteCandidate(id) {
    const r = await apiJSON("/api/model-routes/" + encodeURIComponent(id), { method: "DELETE" });
    if (!r.ok) {
      showToast((r.data && r.data.error) || t("remove_cand_failed"));
      return;
    }
    showToast(t("removed_route"));
    await syncAll();
  }

  async function updateModelPolicy(clientModel, strategy) {
    const r = await apiJSON("/api/gateway/policy", {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ client_model: clientModel, strategy })
    });
    if (!r.ok) {
      showToast((r.data && r.data.error) || t("policy_failed"));
    }
    await syncAll();
  }

  function effortText(effort) {
    return effort === "upstream" ? t("effort_upstream") : effort || t("effort_unconfigured");
  }

  function renderCandidateReasoning(candidate) {
    const settings = candidate.reasoning;
    if (!candidate.id || !settings?.options?.length) {
      return el("span", { class: "tag", text: t("effort_candidate", { effort: effortText(candidate.default_reasoning_effort) }) });
    }
    const select = el("select", { "aria-label": t("effort_candidate_label") + " · " + candidate.target_model },
      el("option", { value: "", text: t("effort_inherit", { effort: effortText(settings.inherited_effort) }) }),
      settings.options.map((effort) => el("option", { value: effort, text: effortText(effort) }))
    );
    select.value = settings.effort;
    select.addEventListener("change", async () => {
      select.disabled = true;
      try {
        const result = await apiJSON("/api/gateway/candidates/" + encodeURIComponent(candidate.id) + "/reasoning", {
          method: "PUT",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ effort: select.value })
        });
        if (!result.ok) throw new Error(result.data.error || t("effort_error"));
        settings.effort = result.data.reasoning.effort;
        showToast(t("effort_candidate_saved", { model: candidate.target_model }));
        syncAll().catch((err) => showToast(err.message));
      } catch (err) {
        select.value = settings.effort;
        showToast(err.message);
      } finally {
        select.disabled = false;
      }
    });
    return el("label", { class: "cand-reasoning", title: t("effort_candidate_help") },
      el("span", { text: t("effort_candidate_label") }), select);
  }

  async function clearCooldown(providerId) {
    const payload = providerId ? { provider: providerId } : {};
    const r = await apiJSON("/api/gateway/cooldown/clear", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(payload)
    });
    if (r.ok) {
      showToast(t("cleared_cd"));
      await syncAll();
    }
  }

  // View 3: Protocol Tester
  function resetTesterPlan() {
    const tester = state.tester;
    clearTimeout(tester.timer);
    tester.revision++;
    tester.selected = true;
    tester.results = {};
    tester.plan = null;
    tester.pending = null;
    tester.planError = "";
    renderTesterResults();
  }

  function loadTesterPlan() {
    const tester = state.tester;
    if (!tester.model || tester.plan) return Promise.resolve(tester.plan);
    if (tester.pending) return tester.pending;
    const rev = tester.revision;
    const query = new URLSearchParams({ model: tester.model, provider: tester.provider });
    if (tester.native) query.set("native", "true");
    if (tester.candidateID) query.set("candidate_id", tester.candidateID);
    tester.pending = apiJSON("/api/gateway/test/plan?" + query)
      .then(({ ok, data }) => {
        if (tester.revision !== rev) return null;
        if (ok) tester.plan = data;
        else tester.planError = data.error || t("no_model_test");
        return tester.plan;
      })
      .catch((err) => {
        if (tester.revision === rev) tester.planError = err.message;
        return null;
      })
      .finally(() => {
        if (tester.revision === rev) {
          tester.pending = null;
          renderTesterResults();
        }
      });
    return tester.pending;
  }

  async function jumpToTester(modelId, providerId, runImmediately, native = false, candidateID = 0) {
    const tester = state.tester;
    tester.autoSeeded = false;
    tester.native = native;
    tester.model = modelId || "";
    tester.provider = providerId || "";
    tester.candidateID = candidateID;
    $("#testerModelInput").value = tester.model;
    $("#testerProviderSelect").value = tester.provider;
    resetTesterPlan();
    setView("tester");
    if (runImmediately) await runModelTests();
  }

  function formatUsageBrief(usage) {
    if (!usage || typeof usage !== "object") return "";
    const inTok = usage.prompt_tokens ?? usage.input_tokens ?? usage.promptTokenCount;
    const outTok = usage.completion_tokens ?? usage.output_tokens ?? usage.candidatesTokenCount;
    const totTok = usage.total_tokens ?? usage.totalTokenCount;
    const cached = usage.prompt_tokens_details?.cached_tokens ?? usage.input_tokens_details?.cached_tokens ?? usage.cache_read_input_tokens;
    const reason = usage.completion_tokens_details?.reasoning_tokens ?? usage.output_tokens_details?.reasoning_tokens;
    const parts = [];
    if (inTok !== undefined) parts.push("in " + inTok);
    if (outTok !== undefined) parts.push("out " + outTok);
    if (cached) parts.push("cached " + cached);
    if (reason) parts.push("reason " + reason);
    if (totTok !== undefined && (inTok === undefined || outTok === undefined || totTok !== Number(inTok) + Number(outTok))) {
      parts.push("total " + totTok);
    }
    return parts.join(" / ");
  }

  function buildTesterCurl(def, st) {
    const origin = window.location.origin;
    if (st?.probeRequest?.candidate_id) {
      const payload = JSON.stringify(st.probeRequest).replace(/'/g, "'\\''");
      return "curl -s " + JSON.stringify(origin + "/api/gateway/test") + " -H 'Content-Type: application/json' -d '" + payload + "'";
    }
    const key = state.connect.apiKey || "YOUR_NEXUS_API_KEY";
    const path = (st && st.path) || def.path.replace(/^POST\s+/, "").replace("{model}", state.tester.model || "gpt-4o-mini");
    const hdrs = ['-H "Content-Type: application/json"'];
    if (def.id === "anthropic") {
      hdrs.push('-H "x-api-key: ' + key + '"', '-H "anthropic-version: 2023-06-01"');
    } else if (def.id === "gemini") {
      hdrs.push('-H "x-goog-api-key: ' + key + '"');
    } else {
      hdrs.push('-H "Authorization: Bearer ' + key + '"');
    }
    const reqProv = (st && st.provider) || state.tester.provider;
    if (reqProv) {
      hdrs.push('-H "X-Nexus-Provider: ' + reqProv + '"');
    }
    const payload = (st && st.request_payload) || JSON.stringify({ model: state.tester.model || "gpt-4o-mini" });
    return "curl -s " + JSON.stringify(origin + path) + " \\\n  " + hdrs.join(" \\\n  ") + " \\\n  -d '" + payload.replace(/'/g, "'\\''") + "'";
  }

  function renderTesterSummaryBar(visibleCards) {
    const bar = $("#testerSummaryBar");
    if (!bar) return;
    const entries = visibleCards.map((c) => state.tester.results[c.id]).filter((e) => e && e.code !== "not_applicable" && e.code !== "test_target_changed");
    if (entries.length === 0) {
      bar.hidden = true;
      return;
    }
    bar.hidden = false;
    const busyCount = entries.filter((e) => e.busy).length;
    const okCount = entries.filter((e) => !e.busy && e.ok).length;
    const errCount = entries.filter((e) => !e.busy && !e.ok).length;
    const maxMs = entries.reduce((acc, e) => Math.max(acc, Number(e.duration_ms || 0)), 0);

    let badgeCls = "tag";
    let label = "";
    if (busyCount > 0) {
      badgeCls = "tag warn";
      label = (state.lang === "zh" ? "正在并发测试 (" : "Probing (") + busyCount + " remaining)…";
    } else {
      badgeCls = errCount === 0 ? "tag ok" : (okCount > 0 ? "tag warn" : "tag err");
      label = okCount + "/" + entries.length + (state.lang === "zh" ? " 项测试通过" : " passed") + " · max " + maxMs + " ms";
    }
    const targetTxt = (state.tester.provider || t("auto_provider")) + " · " + (state.tester.model || "-");
    bar.replaceChildren(
      el("div", { style: "display:flex;align-items:center;gap:8px;flex-wrap:wrap" },
        el("span", { class: badgeCls, text: label }),
        el("span", { class: "mono", style: "font-size:12px", text: targetTxt })
      ),
      el("span", { class: "tag", text: (state.tester.plan?.test_profiles.includes("openai-chat") ? state.tester.mode : "sync").toUpperCase() })
    );
  }

  function renderTesterResults() {
    const grid = $("#testerResultsGrid");
    if (!grid) return;

    const tester = state.tester;
    const profiles = tester.plan?.test_profiles || [];
    const chat = profiles.includes("openai-chat");
    $("#testerModeSeg").hidden = !chat;
    $("#testerPromptField").hidden = !chat;
    $("#testChatProtocols").hidden = !chat;
    $("#testChatProtocols").disabled = Object.values(tester.results).some((r) => r.busy);
    document.querySelectorAll("[data-single-proto]").forEach((btn) => {
      const id = btn.dataset.singleProto;
      btn.hidden = !profiles.includes(id);
      btn.disabled = !!tester.results[id]?.busy;
      if (id === "embeddings" || id === "rerank") btn.textContent = t("test_" + id);
    });
    const status = $("#testerPlanStatus");
    if (tester.plan) {
      status.textContent = [tester.plan.provider, tester.plan.upstream_model, kindLabel(tester.plan.kind),
        profiles.length ? "" : t("no_model_test")].filter(Boolean).join(" · ");
    } else {
      status.textContent = tester.planError || t(tester.model ? "resolving_model" : "select_test_model");
    }
    const visibleCards = PROTOCOL_CARDS.filter((c) => profiles.includes(c.id));
    renderTesterSummaryBar(visibleCards);
    const frag = document.createDocumentFragment();

    visibleCards.forEach((def) => {
      const st = state.tester.results[def.id];
      let statusNode = el("span", { class: "tag", text: "Idle" });
      if (st) {
        if (st.busy) {
          statusNode = el("span", { class: "tag warn", text: t("btn_testing") });
        } else if (st.code === "not_applicable" || st.code === "test_target_changed") {
          statusNode = el("span", { class: "tag", text: st.code === "not_applicable" ? t("no_model_test") : st.error });
        } else if (st.ok) {
          statusNode = el("span", { class: "tag ok mono", text: "HTTP " + st.status_code + " OK" });
        } else {
          statusNode = el("span", { class: "tag err mono", text: "HTTP " + (st.status_code || 0) + " ERR" });
        }
      }

      let routeNode = el("span", { class: "muted-count", text: "-" });
      if (st && st.route) {
        const isPass = st.route === "passthrough";
        routeNode = el("span", { style: "display:inline-flex;align-items:center;gap:4px;flex-wrap:wrap" },
          el("span", { class: "tag " + (isPass ? "ok" : "purple"), text: st.route }),
          st.route_source ? el("span", { class: "muted-count", text: "(" + st.route_source + ")" }) : null
        );
      }

      const backendTxt = st && st.provider ? (st.provider + " → " + (st.upstream_model || st.model)) : "-";
      const latencyTxt = st && !st.busy ? (String(st.duration_ms || 0) + " ms") : "-";
      const usageBrief = st && !st.busy ? formatUsageBrief(st.usage) : "";
      const finishTxt = st && !st.busy
        ? ((st.finish_reason || "-") + (usageBrief ? " · " + usageBrief : ""))
        : "-";

      let outputNode;
      if (!st) {
        outputNode = el("div", { class: "proto-output", style: "color:var(--muted)", text: t("idle_proto_hint") });
      } else if (st.busy) {
        outputNode = el("div", { class: "proto-output", text: t("btn_testing") });
      } else if (st.ok) {
        outputNode = el("div", { class: "proto-output", text: st.text || st.summary || "OK" });
      } else {
        outputNode = el("div", { class: "proto-output err", text: st.error || st.summary || st.snippet || "Request failed" });
      }

      const wireDetails = st && !st.busy && (st.request_payload || st.snippet || st.usage)
        ? el("details", { class: "wire-details" },
            el("summary", { text: t("wire_inspect") }),
            st.request_payload ? el("pre", { class: "code-block", text: "REQUEST (" + (st.path || def.path) + "):\n" + prettyJSON(st.request_payload) }) : null,
            st.usage ? el("pre", { class: "code-block", text: "USAGE:\n" + prettyJSON(st.usage) }) : null,
            st.snippet ? el("pre", { class: "code-block", text: "RESPONSE:\n" + prettyJSON(st.snippet) }) : null
          )
        : null;

      const footBar = st && !st.busy
        ? el("div", { class: "proto-foot" },
            wireDetails,
            el("button", {
              type: "button",
              class: "btn sm subtle",
              text: "📋 curl",
              onClick: () => copyText(buildTesterCurl(def, st))
            })
          )
        : null;

      frag.appendChild(el("div", { class: "card proto-card" },
        el("div", { class: "proto-head" },
          el("div", { style: "min-width:0" },
            el("div", { class: "proto-name", text: def.name }),
            el("div", { class: "proto-path", text: (st && st.path) ? ("POST " + st.path) : def.path })
          ),
          statusNode
        ),
        el("div", { class: "proto-meta" },
          el("div", null, el("div", { class: "proto-meta-label", text: "Backend → Model" }), el("div", { class: "mono", text: backendTxt })),
          el("div", null, el("div", { class: "proto-meta-label", text: "Translation / Route" }), routeNode),
          el("div", null, el("div", { class: "proto-meta-label", text: "Latency" }), el("div", { class: "mono", text: latencyTxt })),
          el("div", null, el("div", { class: "proto-meta-label", text: "Finish / Usage" }), el("div", { class: "mono", text: finishTxt }))
        ),
        outputNode,
        footBar
      ));
    });
    grid.replaceChildren(frag);
  }

  async function runProtocolProbe(protoId) {
    const tester = state.tester;
    const rev = tester.revision;
    const plan = await loadTesterPlan();
    if (rev !== tester.revision || !plan?.test_profiles.includes(protoId) || tester.results[protoId]?.busy) return;
    const chat = protoId !== "embeddings" && protoId !== "rerank";
    const prompt = $("#testerPromptInput").value.trim() || DEFAULT_PROMPT_TEXT;
    tester.results[protoId] = { busy: true };
    renderTesterResults();
    try {
      const probeRequest = {
        protocol: protoId, model: tester.model, provider: tester.provider, native: tester.native,
        candidate_id: tester.candidateID || undefined,
        expected_provider: plan.provider, expected_model: plan.upstream_model,
        prompt: chat ? prompt : undefined,
        stream: chat && tester.mode === "stream", tools: chat && tester.mode === "tools"
      };
      const { data } = await apiJSON("/api/gateway/test", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(probeRequest)
      });
      if (rev !== tester.revision) return;
      tester.results[protoId] = { ...data, probeRequest };
      if (data.code === "test_target_changed" || data.code === "not_applicable") {
        showToast(data.error);
        resetTesterPlan();
        loadTesterPlan();
      }
    } catch (err) {
      if (rev === tester.revision) tester.results[protoId] = { ok: false, error: err.message };
    } finally {
      if (rev === tester.revision) renderTesterResults();
    }
    refreshStatsOnly();
  }

  async function runModelTests() {
    const tester = state.tester;
    const rev = tester.revision;
    const plan = await loadTesterPlan();
    if (rev !== tester.revision || !plan || Object.values(tester.results).some((r) => r.busy)) return;
    const profiles = plan.test_profiles;
    const ids = profiles.includes("openai-chat")
      ? profiles.filter((id) => id !== "embeddings" && id !== "rerank") : profiles;
    await Promise.all(ids.map(runProtocolProbe));
  }

  // The Logs view: request log switch and the saved gateway calls, newest first, a page at a time.
  const LOGS_PAGE_SIZE = 50;
  async function loadLogsData(more) {
    const page = more ? state.connect.logsPage + 1 : 1;
    const revision = ++state.connect.logsRevision;
    const params = new URLSearchParams({ page, size: LOGS_PAGE_SIZE, q: state.connect.logsQuery });
    const [statusRes, logsRes] = await Promise.all([
      apiJSON("/api/request-logs/status"),
      apiJSON("/api/request-logs/history?" + params)
    ]);
    if (revision !== state.connect.logsRevision) return;
    if (statusRes.ok) {
      state.connect.loggingEnabled = !!statusRes.data.enabled;
      state.connect.logRetentionDays = Number(statusRes.data.retention_days || 0);
    }
    if (logsRes.ok) {
      const rows = logsRes.data.logs || [];
      state.connect.logs = more ? state.connect.logs.concat(rows) : rows;
      state.connect.logsPage = page;
      state.connect.logsTotal = Number(logsRes.data.total || 0);
    }
    renderActivityLogs();
  }

  function activitySubText() {
    const days = state.connect.logRetentionDays;
    return t("activity_sub") + (days > 0 ? t("logs_retention", { n: days }) : "");
  }

  function renderUpstreamTimings(attempts) {
    if (!attempts?.length) return null;
    return el("div", { class: "call-timings" },
      el("strong", { text: t("logs_upstream") }),
      ...attempts.map((attempt) => {
        const metrics = [
          [t("logs_connection_ms"), attempt.connection_ms],
          ["TCP", attempt.tcp_ms],
          ["TLS", attempt.tls_ms],
          [t("logs_first_byte"), attempt.first_byte_ms],
          [t(attempt.body_fully_read ? "logs_body_ms" : "logs_body_partial_ms"), attempt.response_body_ms],
          [t("logs_upstream_total"), attempt.total_ms]
        ];
        return el("div", { class: "call-timing" },
          el("span", { class: "tag accent mono", text: attempt.provider + (attempt.status ? " · HTTP " + attempt.status : "") }),
          typeof attempt.reused === "boolean" ? el("span", { class: "tag", text: t(attempt.reused ? "logs_connection_reused" : "logs_connection_new") }) : null,
          ...metrics.filter(([, ms]) => Number.isFinite(ms)).map(([label, ms]) =>
            el("span", { class: "muted-count", text: label + " " + ms + " ms" })
          ),
          attempt.cancel_stage ? el("span", { class: "tag err", text: t("logs_cancel_stage", { stage: t("logs_stage_" + attempt.cancel_stage) }) }) : null
        );
      })
    );
  }

  function renderActivityLogs() {
    const toggleBtn = $("#toggleLoggingBtn");
    const box = $("#activityLogsList");
    if (!box) return;
    $("#activitySub").textContent = activitySubText();
    if (toggleBtn) {
      toggleBtn.textContent = state.connect.loggingEnabled ? t("disable_logging") : t("enable_logging");
      toggleBtn.className = "btn " + (state.connect.loggingEnabled ? "danger" : "primary");
    }

    const children = [];
    if (!state.connect.loggingEnabled) {
      children.push(el("div", { class: "notice-banner warn", style: "margin-bottom:10px", text: t("logging_off_hint") }));
    }

    const logs = Array.isArray(state.connect.logs) ? state.connect.logs : [];
    if (logs.length === 0) {
      children.push(el("div", { class: "empty-state", text: t("no_logs") }));
      box.replaceChildren(...children);
      return;
    }

    logs.forEach((row) => {
      const ok = row.status >= 200 && row.status < 300;
      const expanded = !!state.connect.expandedLogs[row.id];
      const when = row.timestamp ? new Date(row.timestamp) : null;
      const ts = !when ? "-" : (when.toDateString() === new Date().toDateString() ? when.toLocaleTimeString() : when.toLocaleString());
      const modelTxt = row.mapped_model && row.mapped_model !== row.model
        ? row.model + " → " + row.mapped_model
        : (row.model || "-");
      const cancelStage = row.upstream_timings?.at(-1)?.cancel_stage;

      children.push(el("div", { class: "call-row" },
        el("div", {
          class: "call-summary",
          onClick: () => {
            state.connect.expandedLogs[row.id] = !expanded;
            renderActivityLogs();
          }
        },
          el("div", { class: "call-left" },
            el("span", { class: "muted-count", text: ts }),
            el("span", { class: "tag mono " + (ok ? "ok" : "err"), text: String(row.status) }),
            el("span", { class: "mono", text: row.method + " " + row.url }),
            row.provider ? el("span", { class: "tag accent", text: row.provider }) : null,
            el("span", { class: "mono", text: modelTxt }),
            el("span", { class: "tag mono", text: row.caller_name || t("logs_source_unknown") }),
            row.peer_ip ? el("span", { class: "muted-count mono", text: row.peer_ip, title: t("logs_peer_ip") }) : null,
            cancelStage ? el("span", { class: "tag err", text: t("logs_cancel_stage", { stage: t("logs_stage_" + cancelStage) }) }) : null
          ),
          el("div", { class: "call-right" },
            el("span", { class: "muted-count", text: (row.input_tokens || 0) + " / " + (row.output_tokens || 0) + " tok" }),
            el("span", { class: "muted-count", text: String(row.duration || 0) + " ms" })
          )
        ),
        expanded ? el("div", { class: "call-body" },
          row.user_agent ? el("div", { class: "sub call-user-agent", text: "User-Agent: " + row.user_agent }) : null,
          row.route_us != null ? el("div", { class: "sub", text: t("logs_routing", { us: row.route_us, ms: row.catalog_wait_ms ?? "—" }) }) : null,
          renderUpstreamTimings(row.upstream_timings),
          el("pre", { class: "code-block", text: "REQUEST:\n" + prettyJSON(row.request_body || "(not captured)") }),
          el("pre", { class: "code-block", text: row.error ? ("ERROR:\n" + row.error) : ("RESPONSE:\n" + prettyJSON(row.response_body || "(not captured)")) })
        ) : null
      ));
    });
    if (logs.length < state.connect.logsTotal) {
      children.push(el("div", { style: "display:flex;justify-content:center;margin-top:10px" },
        el("button", {
          type: "button",
          class: "btn subtle",
          text: t("logs_more", { n: logs.length, total: state.connect.logsTotal }),
          onClick: () => loadLogsData(true)
        })
      ));
    }
    box.replaceChildren(...children);
  }

  // View 4: client keys and connect. The rail lists keys; the pane shows the selected key's usage,
  // permissions, spend limits and setup snippets filled in with that key.
  const KEY_STALE_DAYS = 30;

  async function loadConnectData() {
    await Promise.all([loadClientKeys(), loadKeyCaps()]);
  }

  async function loadClientKeys() {
    const r = await apiJSON("/api/gateway/keys");
    if (r.ok) {
      state.keys.list = r.data.keys || [];
      state.keys.loaded = true;
    }
    renderConnectView();
  }

  async function loadKeyCaps() {
    const r = await apiJSON("/api/gateway/caps");
    if (r.ok) state.keys.caps = r.data.caps || [];
    if (state.keys.loaded) renderConnectView();
  }

  function relTime(iso) {
    const ms = iso ? Date.parse(iso) : NaN;
    if (!Number.isFinite(ms)) return "";
    const sec = Math.max(0, (Date.now() - ms) / 1000);
    if (sec < 60) return t("ago_now");
    if (sec < 3600) return t("ago_min", { n: Math.floor(sec / 60) });
    if (sec < 86400) return t("ago_hour", { n: Math.floor(sec / 3600) });
    return t("ago_day", { n: Math.floor(sec / 86400) });
  }

  function keyLastUsed(row) {
    const a = row.last_used_at ? Date.parse(row.last_used_at) : 0;
    const b = row.stats && row.stats.last_used_at ? Date.parse(row.stats.last_used_at) : 0;
    const ms = Math.max(a || 0, b || 0);
    return ms > 0 ? new Date(ms).toISOString() : "";
  }

  // Days since the key was last used, or since it was created when it never was.
  function keyIdleDays(row) {
    const ref = keyLastUsed(row) || row.created_at;
    const ms = ref ? Date.parse(ref) : NaN;
    return Number.isFinite(ms) ? (Date.now() - ms) / 86400000 : 0;
  }

  function keyIsStale(row) {
    return !row.legacy && keyIdleDays(row) >= KEY_STALE_DAYS;
  }

  function keyUsage(row) {
    return row.usage || { calls_7d: 0, errors_7d: 0, tokens_7d: 0 };
  }

  function patternMatches(pat, model) {
    return pat.endsWith("*") ? model.startsWith(pat.slice(0, -1)) : pat === model;
  }

  function modelsMatching(patterns) {
    const ids = routableModelIds();
    return patterns.length ? ids.filter((id) => patterns.some((p) => patternMatches(p, id))) : ids;
  }

  function keyProviderChoices(selected) {
    const ids = state.providers.map((p) => p.id);
    (selected || []).forEach((id) => {
      if (!ids.includes(id)) ids.push(id);
    });
    return ids;
  }

  function parseModelList(str) {
    return String(str || "").split(/[\s,]+/).map((s) => s.trim()).filter(Boolean);
  }

  function toggleInList(list, id) {
    const idx = list.indexOf(id);
    if (idx >= 0) list.splice(idx, 1);
    else list.push(id);
  }

  function sameSet(a, b) {
    if (a.length !== b.length) return false;
    const sb = new Set(b);
    return a.every((x) => sb.has(x));
  }

  function maskSecret(secret) {
    return secret.length > 12 ? secret.slice(0, 8) + "…" + secret.slice(-4) : secret;
  }

  function harnessList() {
    return (window.NexusConnectGuide && window.NexusConnectGuide.HARNESSES) || [];
  }

  function selectedKey() {
    if (state.keys.creating) return null;
    return state.keys.list.find((k) => k.name === state.keys.selected) || null;
  }

  function syncConnectHash() {
    if (state.view === "connect" && window.location.hash !== viewHash()) history.replaceState(null, "", viewHash());
  }

  function selectKey(name) {
    state.keys.selected = name;
    state.keys.creating = false;
    state.keys.draft = null;
    state.keys.guideModel = "";
    state.keys.reveal = false;
    syncConnectHash();
    renderConnectView();
  }

  function startNewKey() {
    state.keys.creating = true;
    state.keys.create = null;
    syncConnectHash();
    renderConnectView();
  }

  async function clientKeyCall(method, path, body) {
    const r = await apiJSON(path, {
      method,
      headers: body ? { "Content-Type": "application/json" } : undefined,
      body: body ? JSON.stringify(body) : undefined
    });
    if (!r.ok) showToast((r.data && r.data.error) || ("HTTP " + r.status));
    return r;
  }

  function withPendingModels(d) {
    return d.models.concat(parseModelList(d.modelInput).filter((m) => !d.models.includes(m)));
  }

  async function createClientKey() {
    const c = state.keys.create;
    const name = c ? c.name.trim() : "";
    if (!name) {
      showToast(t("key_name_required"));
      return;
    }
    if (state.keys.busy) return;
    state.keys.busy = true;
    try {
      const r = await clientKeyCall("POST", "/api/gateway/keys", {
        name,
        allowed_providers: c.providers,
        allowed_models: withPendingModels(c),
        full_chat_catalog: c.fullChatCatalog
      });
      if (!r.ok) return;
      state.keys.secrets[name] = r.data.api_key;
      state.keys.issued = name;
      if (c.tool) state.keys.harness[name] = c.tool;
      state.keys.create = null;
      showToast(t("key_created_toast", { name }));
      state.keys.selected = name;
      state.keys.creating = false;
      state.keys.draft = null;
      state.keys.guideModel = "";
      state.keys.reveal = false;
      syncConnectHash();
      await loadClientKeys();
    } finally {
      state.keys.busy = false;
    }
  }

  async function patchClientKey(row, patch) {
    const r = await clientKeyCall("PATCH", "/api/gateway/keys/" + row.id, patch);
    if (!r.ok) return false;
    showToast(t("key_updated_toast", { name: row.name }));
    await loadClientKeys();
    return true;
  }

  async function saveKeyPermissions(row, d) {
    const ok = await patchClientKey(row, {
      allowed_providers: d.providers,
      allowed_models: withPendingModels(d),
      full_chat_catalog: d.fullChatCatalog
    });
    if (ok) {
      state.keys.draft = null;
      renderConnectView();
    }
  }

  async function rotateClientKey(row) {
    if (!window.confirm(t("confirm_rotate_key", { name: row.name }))) return;
    const path = row.legacy ? "/api/config/apikey/regenerate" : "/api/gateway/keys/" + row.id + "/rotate";
    const r = await clientKeyCall("POST", path);
    if (!r.ok) return;
    if (row.legacy) {
      state.connect.apiKey = r.data.api_key || "";
      state.connect.masked = !!r.data.masked;
    }
    if (r.data.api_key && !r.data.masked) {
      state.keys.secrets[row.name] = r.data.api_key;
      state.keys.issued = row.name;
    } else {
      delete state.keys.secrets[row.name];
      state.keys.issued = "";
    }
    state.keys.reveal = false;
    showToast(t("key_rotated_toast", { name: row.name }));
    await loadClientKeys();
  }

  function forgetKey(name) {
    delete state.keys.secrets[name];
    delete state.keys.harness[name];
    if (state.keys.issued === name) state.keys.issued = "";
    if (state.keys.selected === name) {
      state.keys.selected = "";
      state.keys.draft = null;
    }
  }

  async function deleteClientKey(row) {
    const prompt = row.legacy ? t("confirm_delete_legacy") : t("confirm_delete_key", { name: row.name });
    if (!window.confirm(prompt)) return;
    const path = row.legacy ? "/api/config/apikey" : "/api/gateway/keys/" + row.id;
    const r = await clientKeyCall("DELETE", path);
    if (!r.ok) return;
    if (row.legacy) {
      state.connect.apiKey = "";
      state.connect.masked = false;
    }
    forgetKey(row.name);
    showToast(t("key_deleted_toast", { name: row.name }));
    syncConnectHash();
    await loadConnectData();
  }

  async function cleanupStaleKeys(rows) {
    if (!window.confirm(t("confirm_cleanup_keys", { n: rows.length, days: KEY_STALE_DAYS, names: rows.map((r) => r.name).join(", ") }))) return;
    let deleted = 0;
    for (const row of rows) {
      const r = await clientKeyCall("DELETE", "/api/gateway/keys/" + row.id);
      if (r.ok) {
        forgetKey(row.name);
        deleted++;
      }
    }
    showToast(t("keys_cleaned_toast", { n: deleted }));
    syncConnectHash();
    await loadConnectData();
  }

  function keyCap(name, period) {
    return state.keys.caps.find((c) => c.subject === "caller:" + name && c.period === period) || null;
  }

  async function saveKeyCaps(row) {
    const subject = "caller:" + row.name;
    const changes = [];
    for (const period of ["day", "month"]) {
      const input = $("#keyCap-" + period);
      const raw = input ? input.value.trim() : "";
      const usd = raw === "" ? 0 : Number(raw);
      if (!Number.isFinite(usd) || usd < 0) {
        showToast(t("cap_invalid"));
        return;
      }
      const cap = keyCap(row.name, period);
      const tokens = cap ? Number(cap.tokens || 0) : 0;
      if (usd > 0 || tokens > 0) {
        if (!cap || Number(cap.usd || 0) !== usd) {
          changes.push(() => clientKeyCall("PUT", "/api/gateway/caps", { subject, period, usd, tokens }));
        }
      } else if (cap) {
        changes.push(() => clientKeyCall("DELETE", "/api/gateway/caps?subject=" + encodeURIComponent(subject) + "&period=" + period));
      }
    }
    if (!changes.length) {
      showToast(t("cap_unchanged"));
      return;
    }
    for (const run of changes) {
      const r = await run();
      if (!r.ok) return;
    }
    showToast(t("cap_saved", { name: row.name }));
    await loadKeyCaps();
  }

  function renderProviderPills(selected, onToggle) {
    return keyProviderChoices(selected).map((id) =>
      renderTogglePill(id, selected.includes(id), () => onToggle(id)));
  }

  function kvBox(label, value, title) {
    return el("div", { class: "kv-box", title: title || null },
      el("div", { class: "kv-label", text: label }),
      el("div", { class: "kv-val", text: value }));
  }

  function keyRailItem(row) {
    const on = !state.keys.creating && row.name === state.keys.selected;
    const last = keyLastUsed(row);
    const stale = keyIsStale(row);
    let sub;
    if (row.legacy) sub = t("key_legacy_rail");
    else if (row.disabled) sub = t("key_disabled");
    else if (!last) sub = t("key_never_used");
    else sub = t("key_used_ago", { ago: relTime(last) });
    const dot = row.legacy ? "warn" : row.disabled ? "err" : (stale || !last) ? "warn" : "ok";
    return el("button", {
      type: "button",
      class: "rail-item" + (on ? " on" : ""),
      title: row.name,
      onClick: () => selectKey(row.name)
    },
      el("div", { class: "rail-item-main" },
        el("div", { class: "rail-item-title" },
          el("i", { class: "dot " + dot }),
          el("span", { class: "rail-item-name mono", text: row.name })
        ),
        el("div", { class: "rail-item-sub" + (stale && !row.disabled ? " warn" : ""), text: sub })
      ),
      el("div", { class: "rail-item-right" },
        el("span", { class: "muted-count", text: t("key_calls_7d_short", { n: formatCompactNum(keyUsage(row).calls_7d) }) }),
        row.legacy ? el("span", { class: "tag purple", text: t("key_admin_tag") }) : null
      )
    );
  }

  function sortedNamedKeys() {
    const lastMs = (row) => {
      const iso = keyLastUsed(row);
      return iso ? Date.parse(iso) : 0;
    };
    return state.keys.list.filter((k) => !k.legacy).sort((a, b) =>
      (a.disabled - b.disabled) || (lastMs(b) - lastMs(a)) || a.name.localeCompare(b.name));
  }

  function renderKeysRail() {
    const list = $("#keysRailList");
    const foot = $("#keysRailFoot");
    if (!list) return;
    const named = sortedNamedKeys();
    const legacy = state.keys.list.find((k) => k.legacy);
    $("#keysRailCount").textContent = String(named.length);
    const nodes = [];
    if (state.keys.creating) {
      nodes.push(el("button", { type: "button", class: "rail-item on" },
        el("div", { class: "rail-item-main" },
          el("div", { class: "rail-item-title" }, el("span", { class: "rail-item-name", text: t("new_access_rail") })))));
    }
    if (named.length) nodes.push(...named.map(keyRailItem));
    else if (state.keys.loaded) nodes.push(el("div", { class: "rail-note", text: t("no_client_keys") }));
    if (legacy) {
      nodes.push(el("div", { class: "rail-group", text: t("key_admin_group") }), keyRailItem(legacy));
    }
    list.replaceChildren(...nodes);

    const stale = named.filter(keyIsStale);
    foot.hidden = stale.length === 0;
    if (stale.length) {
      foot.replaceChildren(el("div", { class: "rail-stale" },
        el("span", { text: "⚠ " + t("keys_stale_banner", { n: stale.length, days: KEY_STALE_DAYS }) }),
        el("button", { type: "button", class: "btn sm", text: t("keys_stale_cleanup"), onClick: () => cleanupStaleKeys(stale) })
      ));
    }
  }

  // Shared by the new-access form and a key's permission card; d holds the edited values.
  function renderPermissionFields(d, rerender, onDirty) {
    const ids = routableModelIds();
    const matched = modelsMatching(d.models);
    const addTyped = () => {
      parseModelList(d.modelInput).forEach((m) => {
        if (!d.models.includes(m)) d.models.push(m);
      });
      d.modelInput = "";
      rerender();
      const input = $("#keyModelAdd");
      if (input) input.focus();
    };
    let matchLine;
    if (!d.models.length) matchLine = el("p", { class: "sub", text: t("key_models_all", { total: ids.length }) });
    else if (!matched.length) matchLine = el("p", { class: "sub warn-text", text: t("key_models_none") });
    else {
      const preview = matched.slice(0, 8).join(", ") + (matched.length > 8 ? " …" : "");
      matchLine = el("p", { class: "sub", title: matched.join("\n") },
        t("key_models_match", { n: matched.length, total: ids.length }) + colon(), el("span", { class: "mono", text: preview }));
    }
    return [
      el("div", { class: "field" },
        el("label", { for: "keyModelAdd", text: t("key_models_label") }),
        el("div", { class: "chip-input" },
          d.models.map((m) => el("span", { class: "tag mono chip" },
            el("span", { text: m }),
            el("button", {
              type: "button",
              class: "chip-x",
              "aria-label": t("btn_remove") + " " + m,
              text: "×",
              onClick: () => {
                d.models = d.models.filter((x) => x !== m);
                rerender();
              }
            }))),
          el("input", {
            type: "text",
            id: "keyModelAdd",
            list: "allModelOptions",
            value: d.modelInput,
            placeholder: t(d.models.length ? "key_models_add_more" : "key_models_placeholder"),
            autocomplete: "off",
            spellcheck: "false",
            onInput: (ev) => {
              d.modelInput = ev.target.value;
              if (onDirty) onDirty();
            },
            onKeydown: (ev) => {
              if ((ev.key === "Enter" || ev.key === ",") && ev.target.value.trim()) {
                ev.preventDefault();
                addTyped();
              } else if (ev.key === "Backspace" && !ev.target.value && d.models.length) {
                d.models.pop();
                rerender();
                const input = $("#keyModelAdd");
                if (input) input.focus();
              }
            }
          })
        ),
        matchLine
      ),
      el("div", { class: "field" },
        el("label", { text: t("key_providers") }),
        el("div", { class: "pill-row" }, renderProviderPills(d.providers, (id) => {
          toggleInList(d.providers, id);
          rerender();
        }))
      ),
      el("div", { class: "key-chat-catalog" },
        el("label", {}, el("input", {
          type: "checkbox",
          checked: d.fullChatCatalog,
          onChange: (ev) => {
            d.fullChatCatalog = ev.target.checked;
            rerender();
          }
        }), " " + t("key_full_chat_catalog")),
        el("p", { class: "sub", text: t("key_full_chat_hint") })
      )
    ];
  }

  function suggestKeyName(toolId) {
    const base = { "chat-apps": "chat-app", sdk: "my-app" }[toolId] || toolId || "";
    if (!base) return "";
    let name = base;
    for (let i = 2; state.keys.list.some((k) => k.name === name); i++) name = base + "-" + i;
    return name;
  }

  function renderNewKeyCard() {
    if (!state.keys.create) {
      state.keys.create = { tool: "", name: "", nameTouched: false, providers: [], models: [], modelInput: "", fullChatCatalog: false };
    }
    const c = state.keys.create;
    const pickTool = (id) => {
      c.tool = c.tool === id ? "" : id;
      if (!c.nameTouched) c.name = suggestKeyName(c.tool);
      if (c.tool === "pkm-app" && !c.models.length) c.models = ["pkm-*"];
      renderConnectView();
    };
    const hasNamed = state.keys.list.some((k) => !k.legacy);
    return el("div", { class: "card detail-card new-access" },
      el("h2", { text: t("new_access_title") }),
      el("p", { class: "sub", text: t("new_access_sub") }),
      el("div", { class: "field" },
        el("label", { text: t("new_access_tool") }),
        el("div", { class: "pill-row" }, harnessList().map((h) => renderTogglePill(h.name, c.tool === h.id, () => pickTool(h.id))))
      ),
      el("div", { class: "field" },
        el("label", { for: "newKeyName", text: t("key_name") }),
        el("input", {
          type: "text",
          id: "newKeyName",
          value: c.name,
          maxlength: "64",
          placeholder: "pkm-app",
          autocomplete: "off",
          spellcheck: "false",
          onInput: (ev) => {
            c.name = ev.target.value;
            c.nameTouched = true;
          },
          onKeydown: (ev) => {
            if (ev.key === "Enter") createClientKey();
          }
        }),
        el("p", { class: "sub", text: t("key_name_hint") })
      ),
      el("h3", { class: "perm-title", text: t("key_perm_title") }),
      renderPermissionFields(c, renderConnectView),
      el("div", { class: "form-actions" },
        el("button", { type: "button", class: "btn primary", text: t("btn_create_key"), onClick: createClientKey }),
        hasNamed ? el("button", {
          type: "button",
          class: "btn subtle",
          text: t("btn_cancel"),
          onClick: () => {
            state.keys.creating = false;
            state.keys.create = null;
            syncConnectHash();
            renderConnectView();
          }
        }) : null
      )
    );
  }

  function renderIssuedBanner(name, secret, message = t("key_issued", { name })) {
    return el("div", { class: "notice-banner warn key-issued" },
      el("div", { text: message }),
      el("code", { class: "mono", text: secret }),
      el("div", { class: "form-actions" },
        el("button", { type: "button", class: "btn sm primary", text: t("btn_copy"), onClick: () => copyText(secret) }),
        el("button", {
          type: "button",
          class: "btn sm subtle",
          text: t("btn_dismiss"),
          onClick: () => {
            state.keys.issued = "";
            renderConnectView();
          }
        })
      ));
  }

  function renderKeyUsageGrid(row) {
    const last = keyLastUsed(row);
    const u = keyUsage(row);
    const calls = u.errors_7d
      ? t("key_calls_err", { n: formatCompactNum(u.calls_7d), e: formatCompactNum(u.errors_7d) })
      : formatCompactNum(u.calls_7d);
    return el("div", { class: "kv-grid key-usage-grid" },
      kvBox(t("key_last_used"), last ? relTime(last) : t("key_never_used"), last ? new Date(last).toLocaleString() : ""),
      kvBox(t("key_calls_7d"), calls),
      kvBox(t("key_tokens_7d"), formatCompactNum(u.tokens_7d)),
      row.created_at ? kvBox(t("key_created"), new Date(row.created_at).toLocaleDateString()) : null
    );
  }

  function keyDraft(row) {
    if (!state.keys.draft || state.keys.draft.name !== row.name) {
      state.keys.draft = {
        name: row.name,
        providers: (row.allowed_providers || []).slice(),
        models: (row.allowed_models || []).slice(),
        fullChatCatalog: !!row.full_chat_catalog,
        modelInput: ""
      };
    }
    return state.keys.draft;
  }

  function draftDirty(row, d) {
    return !sameSet(d.providers, row.allowed_providers || []) || !sameSet(withPendingModels(d), row.allowed_models || []) ||
      d.fullChatCatalog !== !!row.full_chat_catalog;
  }

  function renderKeyPermissions(row) {
    const d = keyDraft(row);
    const dirty = draftDirty(row, d);
    const onDirty = () => {
      const save = $("#keyPermSave");
      if (save) save.disabled = !draftDirty(row, d);
    };
    return el("div", { class: "card detail-card" },
      el("h2", { text: t("key_perm_title") }),
      el("p", { class: "sub", text: t("key_perm_sub") }),
      el("div", { class: "key-perm" }, renderPermissionFields(d, renderConnectView, onDirty)),
      el("div", { class: "form-actions" },
        el("button", { type: "button", id: "keyPermSave", class: "btn sm primary", disabled: !dirty, text: t("btn_save"), onClick: () => saveKeyPermissions(row, d) }),
        dirty ? el("button", {
          type: "button",
          class: "btn sm subtle",
          text: t("btn_reset"),
          onClick: () => {
            state.keys.draft = null;
            renderConnectView();
          }
        }) : null
      )
    );
  }

  function renderKeyLimits(row) {
    return el("div", { class: "card detail-card" },
      el("h2", { text: t("key_limits_title") }),
      el("p", { class: "sub", text: t("key_limits_sub") }),
      el("div", { class: "cap-rows" }, ["day", "month"].map((period) => {
        const cap = keyCap(row.name, period);
        return el("div", { class: "cap-row" },
          el("label", { for: "keyCap-" + period, text: t("cap_" + period) }),
          el("span", { class: "cap-input" }, "$", el("input", {
            type: "number",
            id: "keyCap-" + period,
            min: "0",
            step: "0.5",
            value: cap && cap.usd ? String(cap.usd) : "",
            placeholder: t("cap_none")
          })),
          cap ? el("span", {
            class: "muted-count",
            text: t("cap_spent", { spent: formatUSD(cap.spent_usd), reset: new Date(cap.resets_at).toLocaleString() })
          }) : null
        );
      })),
      el("div", { class: "form-actions" },
        el("button", { type: "button", class: "btn sm", text: t("btn_save_limits"), onClick: () => saveKeyCaps(row) }))
    );
  }

  function connectFlavorSpec(key, model) {
    const origin = window.location.origin;
    switch (state.connect.flavor) {
      case "openai-responses":
        return {
          baseUrl: origin + "/v1",
          envVars: 'export OPENAI_BASE_URL="' + origin + '/v1"\nexport OPENAI_API_KEY="' + key + '"',
          curl: 'curl -s "' + origin + '/v1/responses" \\\n  -H "Authorization: Bearer ' + key + '" \\\n  -H "Content-Type: application/json" \\\n  -d \'{"model":"' + model + '","input":"Say OK."}\'',
          python: 'from openai import OpenAI\n\nclient = OpenAI(base_url="' + origin + '/v1", api_key="' + key + '")\nresp = client.responses.create(model="' + model + '", input="Say OK.")\nprint(resp.output_text)'
        };
      case "anthropic":
        return {
          baseUrl: origin + "/anthropic",
          envVars: 'export ANTHROPIC_BASE_URL="' + origin + '/anthropic"\nexport ANTHROPIC_API_KEY="' + key + '"',
          curl: 'curl -s "' + origin + '/anthropic/v1/messages" \\\n  -H "x-api-key: ' + key + '" \\\n  -H "anthropic-version: 2023-06-01" \\\n  -H "Content-Type: application/json" \\\n  -d \'{"model":"' + model + '","max_tokens":128,"messages":[{"role":"user","content":"Say OK."}]}\'',
          python: 'import anthropic\n\nclient = anthropic.Anthropic(base_url="' + origin + '/anthropic", api_key="' + key + '")\nmsg = client.messages.create(\n    model="' + model + '",\n    max_tokens=128,\n    messages=[{"role": "user", "content": "Say OK."}],\n)\nprint(msg.content[0].text)'
        };
      case "gemini":
        return {
          baseUrl: origin + "/v1beta",
          envVars: 'export GOOGLE_GEMINI_BASE_URL="' + origin + '"\nexport GEMINI_API_KEY="' + key + '"',
          curl: 'curl -s "' + origin + '/v1beta/models/' + model + ':generateContent" \\\n  -H "x-goog-api-key: ' + key + '" \\\n  -H "Content-Type: application/json" \\\n  -d \'{"contents":[{"role":"user","parts":[{"text":"Say OK."}]}]}\'',
          python: 'from google import genai\nfrom google.genai import types\n\nclient = genai.Client(\n    api_key="' + key + '",\n    http_options=types.HttpOptions(base_url="' + origin + '"),\n)\nresp = client.models.generate_content(model="' + model + '", contents="Say OK.")\nprint(resp.text)'
        };
      default:
        return {
          baseUrl: origin + "/v1",
          envVars: 'export OPENAI_BASE_URL="' + origin + '/v1"\nexport OPENAI_API_KEY="' + key + '"',
          curl: 'curl -s "' + origin + '/v1/chat/completions" \\\n  -H "Authorization: Bearer ' + key + '" \\\n  -H "Content-Type: application/json" \\\n  -d \'{"model":"' + model + '","messages":[{"role":"user","content":"Say OK."}]}\'',
          python: 'from openai import OpenAI\n\nclient = OpenAI(base_url="' + origin + '/v1", api_key="' + key + '")\nresp = client.chat.completions.create(\n    model="' + model + '",\n    messages=[{"role": "user", "content": "Say OK."}],\n)\nprint(resp.choices[0].message.content)'
        };
    }
  }

  // The key that goes into copied snippets (the plaintext when this page issued it, else a
  // placeholder) and the form shown on screen (masked unless revealed).
  function snippetKeys(row) {
    const secret = state.keys.secrets[row.name] || "";
    const key = secret || t("key_placeholder", { name: row.name });
    return { secret, key, shown: secret && !state.keys.reveal ? maskSecret(secret) : key };
  }

  // The example model: what was typed, else the first routed alias this key may call.
  function guideModel(row) {
    return state.keys.guideModel || defaultGuideModel(row);
  }

  function defaultGuideModel(row) {
    const routed = (state.models || []).filter((m) => m.active_provider && m.client_model);
    const ordered = routed.filter((m) => m.explicit).concat(routed.filter((m) => !m.explicit)).map((m) => m.client_model);
    const pats = (row && row.allowed_models) || [];
    const allowed = pats.length ? ordered.filter((id) => pats.some((p) => patternMatches(p, id))) : ordered;
    return ["pkm-chat"].find((id) => allowed.includes(id)) || allowed[0] ||
      pats.find((p) => !p.endsWith("*")) || "pkm-chat";
  }

  function keyHarness(row) {
    const list = harnessList();
    const saved = state.keys.harness[row.name];
    if (saved) return saved;
    const byName = list.find((h) => row.name === h.id || row.name.startsWith(h.id + "-"));
    return byName ? byName.id : (list[0] ? list[0].id : "");
  }

  const SNIPPET_LANGS = [["shell", "Shell env"], ["curl", "curl"], ["python", "Python SDK"]];
  const SNIPPET_FLAVORS = [["openai-chat", "OpenAI Chat"], ["openai-responses", "Responses"], ["anthropic", "Anthropic"], ["gemini", "Gemini"]];

  function genericSnippet(row, key) {
    const spec = connectFlavorSpec(key, guideModel(row));
    return spec[state.connect.lang === "shell" ? "envVars" : state.connect.lang] || spec.envVars;
  }

  function renderGenericSnippets(row) {
    const seg = (items, current, onPick) => el("div", { class: "seg" }, items.map(([id, label]) => el("button", {
      type: "button",
      class: "seg-btn" + (id === current ? " on" : ""),
      text: label,
      onClick: () => onPick(id)
    })));
    return el("div", { class: "generic-snippets" },
      el("div", { class: "snip-tabs-row" },
        seg(SNIPPET_FLAVORS, state.connect.flavor, (id) => {
          state.connect.flavor = id;
          renderConnectView();
        }),
        seg(SNIPPET_LANGS, state.connect.lang, (id) => {
          state.connect.lang = id;
          renderConnectView();
        }),
        el("button", { type: "button", class: "btn sm", text: t("btn_copy"), onClick: () => copyText(genericSnippet(row, snippetKeys(row).key)) })
      ),
      el("pre", { class: "code-block", id: "genericSnippetCode", text: genericSnippet(row, snippetKeys(row).shown) })
    );
  }

  function renderHarnessGuide(row) {
    if (!window.NexusConnectGuide || !row) return;
    const k = snippetKeys(row);
    window.NexusConnectGuide.render({
      origin: window.location.origin,
      key: k.key,
      displayKey: k.shown,
      model: guideModel(row),
      lang: state.lang,
      el,
      copy: copyText,
      selected: keyHarness(row),
      onSelect: (id) => {
        state.keys.harness[row.name] = id;
        renderHarnessGuide(row);
      }
    });
    const code = $("#genericSnippetCode");
    if (code) code.textContent = genericSnippet(row, k.shown);
  }

  function renderKeyAccess(row) {
    const k = snippetKeys(row);
    const detailsOpen = (id) => !!state.keys.open[id];
    const details = (id, summary, body) => el("details", {
      class: "access-more",
      open: detailsOpen(id) ? "" : null,
      onToggle: (ev) => { state.keys.open[id] = ev.target.open; }
    }, el("summary", { text: summary }), body);
    return el("div", { class: "card detail-card" },
      el("div", { class: "panel-head" },
        el("div", {},
          el("h2", { text: t("access_title") }),
          el("p", { class: "sub", text: t("access_sub") })),
        el("div", { class: "field guide-model-field" },
          el("label", { for: "guideModelInput", text: t("guide_model") }),
          el("input", {
            type: "text",
            id: "guideModelInput",
            list: "allModelOptions",
            autocomplete: "off",
            spellcheck: "false",
            value: state.keys.guideModel,
            placeholder: defaultGuideModel(row),
            onInput: (ev) => {
              state.keys.guideModel = ev.target.value.trim();
              renderHarnessGuide(row);
            }
          }))
      ),
      el("div", { class: "notice-banner access-key-note" + (k.secret ? "" : " warn") },
        el("span", { text: k.secret ? t("access_key_filled") : t("access_key_placeholder", { name: row.name }) }),
        k.secret
          ? el("button", {
            type: "button",
            class: "btn sm subtle",
            text: state.keys.reveal ? t("btn_hide_key") : t("btn_show_key"),
            onClick: () => {
              state.keys.reveal = !state.keys.reveal;
              renderConnectView();
            }
          })
          : el("button", { type: "button", class: "btn sm subtle", text: t("btn_rotate_key"), onClick: () => rotateClientKey(row) })
      ),
      el("div", { class: "guide-layout" },
        el("div", { class: "guide-list", id: "guideHarnessList", role: "tablist" }),
        el("div", { class: "guide-detail", id: "guideHarnessDetail" })
      ),
      details("generic", t("access_generic"), renderGenericSnippets(row)),
      details("sop", t("access_sop"), el("div", { id: "guideSop" }))
    );
  }

  function renderKeyDetail(row) {
    const secret = state.keys.issued === row.name ? state.keys.secrets[row.name] : "";
    return [
      el("div", { class: "card detail-card" },
        el("div", { class: "panel-head" },
          el("div", { class: "route-head-row" },
            el("h2", { class: "mono key-title", text: row.name }),
            el("span", { class: "tag " + (row.disabled ? "err" : "ok"), text: row.disabled ? t("key_disabled") : t("key_active") }),
            el("span", { class: "mono muted-count", text: row.masked_key })
          ),
          el("div", { class: "top-actions" },
            el("button", { type: "button", class: "btn sm", text: t("btn_rotate_key"), onClick: () => rotateClientKey(row) }),
            el("button", {
              type: "button",
              class: "btn sm",
              text: row.disabled ? t("btn_enable") : t("btn_disable"),
              onClick: () => patchClientKey(row, { disabled: !row.disabled })
            }),
            el("button", { type: "button", class: "btn sm danger", text: t("btn_delete"), onClick: () => deleteClientKey(row) })
          )
        ),
        secret ? renderIssuedBanner(row.name, secret) : null,
        row.disabled ? el("div", { class: "notice-banner err", text: t("key_disabled_banner") }) : null,
        renderKeyUsageGrid(row)
      ),
      renderKeyPermissions(row),
      renderKeyLimits(row),
      renderKeyAccess(row)
    ];
  }

  function renderLegacyKeyDetail(row) {
    const calls = keyUsage(row).calls_7d;
    const secret = state.keys.issued === row.name && state.keys.secrets[row.name];
    return [el("div", { class: "card detail-card" },
      el("div", { class: "route-head-row" },
        el("h2", { class: "key-title", text: t("key_admin_title") }),
        el("span", { class: "tag purple", text: t("key_legacy") }),
        el("span", { class: "mono muted-count", text: row.masked_key })
      ),
      el("div", { class: "notice-banner warn", text: t("key_admin_warn") }),
      secret ? renderIssuedBanner(row.name, secret, t("key_legacy_issued")) : null,
      calls > 0 ? el("div", { class: "notice-banner warn", text: t("key_admin_in_use", { n: formatCompactNum(calls) }) }) : null,
      renderKeyUsageGrid(row),
      el("div", { class: "form-actions" },
        el("button", { type: "button", class: "btn sm primary", text: t("btn_new_access"), onClick: startNewKey }),
        el("button", { type: "button", class: "btn sm", text: t("btn_rotate_key"), onClick: () => rotateClientKey(row) }),
        el("button", { type: "button", class: "btn sm danger", text: t("btn_delete"), onClick: () => deleteClientKey(row) }))
    )];
  }

  function renderConnectView() {
    const pane = $("#keyDetailPane");
    if (!pane) return;
    if (state.keys.loaded && !state.keys.creating && !selectedKey()) {
      // Open the most recently used key, or the new-access form when there is none yet.
      const first = sortedNamedKeys()[0];
      if (first) state.keys.selected = first.name;
      else state.keys.creating = true;
      syncConnectHash();
    }
    renderKeysRail();
    if (!state.keys.loaded) {
      pane.replaceChildren();
      return;
    }
    const row = selectedKey();
    if (!row) {
      pane.replaceChildren(renderNewKeyCard());
      return;
    }
    if (row.legacy) {
      pane.replaceChildren(...renderLegacyKeyDetail(row));
      return;
    }
    pane.replaceChildren(...renderKeyDetail(row));
    renderHarnessGuide(row);
  }

  function wireStaticEvents() {
    $("#mainNav").addEventListener("click", (ev) => {
      const btn = ev.target.closest("[data-view]");
      if (btn) setView(btn.dataset.view);
    });
    window.addEventListener("hashchange", () => {
      const h = window.location.hash.replace("#", "").trim();
      if (h && "#" + h !== viewHash()) setView(h, false);
    });
    $("#usageRange").addEventListener("change", loadUsage);
    $("#usageGroup").addEventListener("change", loadUsage);
    $("#usageRefreshBtn").addEventListener("click", loadUsage);

    $("#syncAllBtn").addEventListener("click", () => {
      if (state.view === "catalog") { modelCatalog.load(); chatCatalog.load(); }
      syncAll();
    });
    $("#clearAllCooldownsBtn").addEventListener("click", () => clearCooldown(""));
    $("#langToggleBtn").addEventListener("click", toggleLang);
    $("#themeToggleBtn").addEventListener("click", cycleTheme);

    // Routing bindings
    $("#routingSearchInput").addEventListener("input", (ev) => {
      state.routing.query = ev.target.value || "";
      renderRoutingView();
    });
    $("#routingSearchInput").addEventListener("keydown", (ev) => {
      if (ev.key === "Escape" && ev.target.value) {
        ev.target.value = "";
        state.routing.query = "";
        renderRoutingView();
      }
    });
    $("#newAliasBtn").addEventListener("click", () => {
      state.routing.creating = true;
      if (state.view === "routing") history.replaceState(null, "", "#routing");
      renderRoutingView();
    });

    // Tester bindings
    $("#testerModelInput").addEventListener("input", (ev) => {
      state.tester.autoSeeded = false;
      state.tester.native = false;
      state.tester.candidateID = 0;
      state.tester.model = ev.target.value.trim();
      resetTesterPlan();
      state.tester.timer = setTimeout(loadTesterPlan, 220);
    });
    $("#testerProviderSelect").addEventListener("change", (ev) => {
      state.tester.native = false;
      state.tester.candidateID = 0;
      state.tester.provider = ev.target.value.trim();
      if (state.tester.autoSeeded && state.tester.provider) seedDefaultTesterModel(state.tester.provider);
      resetTesterPlan();
      loadTesterPlan();
    });
    $("#testerModeSeg").addEventListener("click", (ev) => {
      const btn = ev.target.closest("[data-tmode]");
      if (!btn) return;
      const mode = btn.dataset.tmode;
      if (state.tester.mode === mode) return;
      state.tester.mode = mode;
      state.tester.revision++;
      state.tester.results = {};
      renderTesterResults();
      document.querySelectorAll("#testerModeSeg [data-tmode]").forEach((b) => {
        b.classList.toggle("on", b.dataset.tmode === mode);
      });
      const promptEl = $("#testerPromptInput");
      if (promptEl) {
        if (mode === "tools" && promptEl.value.trim() === DEFAULT_PROMPT_TEXT) {
          promptEl.value = DEFAULT_TOOL_PROMPT;
        } else if (mode !== "tools" && promptEl.value.trim() === DEFAULT_TOOL_PROMPT) {
          promptEl.value = DEFAULT_PROMPT_TEXT;
        }
      }
    });
    $("#testChatProtocols").addEventListener("click", runModelTests);
    document.querySelectorAll("[data-single-proto]").forEach((btn) => {
      btn.addEventListener("click", () => runProtocolProbe(btn.dataset.singleProto));
    });

    $("#catalogTabs").addEventListener("click", (ev) => {
      const btn = ev.target.closest("[data-ctab]");
      if (!btn || btn.dataset.ctab === state.catalogTab) return;
      state.catalogTab = btn.dataset.ctab;
      if (state.view === "catalog") history.replaceState(null, "", viewHash());
      renderCatalogTabs();
    });

    // Connect bindings
    $("#newKeyBtn").addEventListener("click", startNewKey);
    $("#toggleLoggingBtn").addEventListener("click", async () => {
      const next = !state.connect.loggingEnabled;
      const r = await apiJSON("/api/request-logs/toggle", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ enabled: next })
      });
      if (r.ok) {
        state.connect.loggingEnabled = !!r.data.enabled;
        loadLogsData();
      }
    });
    $("#refreshLogsBtn").addEventListener("click", () => loadLogsData());
    $("#logsSearchForm").addEventListener("submit", (ev) => {
      ev.preventDefault();
      state.connect.logsQuery = $("#logsSearchInput").value.trim();
      loadLogsData();
    });
  }

  async function init() {
    applyTheme();
    applyStaticTranslations();
    wireStaticEvents();
    const initialView = window.location.hash.replace("#", "").trim() || "providers";
    setView(initialView, false);
    await syncAll();
  }

  window.addEventListener("DOMContentLoaded", init);
})();
