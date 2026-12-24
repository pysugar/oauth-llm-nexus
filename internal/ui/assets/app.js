// Standalone Magpie-inspired console for oauth-llm-nexus (/ui).
(function () {
  "use strict";

  const TEXT = {
    zh: {
      nav_overview: "总览",
      nav_models: "模型与后端",
      nav_routing: "路由",
      nav_requests: "请求与用量",
      nav_tester: "试用",
      nav_connect: "接入",
      guide_model: "示例模型",
      sync: "同步状态",
      menu: "语言、主题和同步",
      find: "搜索",
      palette_action: "操作",
      palette_lang: "Switch to English",
      palette_theme: "切换主题",
      ready_count: "{n}/{total} 个后端可用",
      released_on: "上线",
      listed_on: "本后端上架",
      retires_on: "预计下线",

      copied: "已复制到剪贴板",
      routes_rail_title: "公开模型名",
      strategy_failover: "故障转移",
      strategy_pinned: "固定",
      strategy_rotate: "轮询",
      strategy_usage: "最少使用",
      strategy_fastest: "最快",
      cleared_cd: "已恢复，冷却中的后端和密钥重新参与路由",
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
      key_probe: "只用来探活",
      key_probe_hint: "「请求与用量」默认不显示这把密钥的请求，之前的也一起隐藏；勾选「包含探活」可以看到。",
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
      key_admin_in_use: "过去 7 天有 {n} 次调用使用旧版密钥。点「看请求」查看这些调用的来源 IP 和 User-Agent。",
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
      key_quiet_group: "{days} 天没有调用 · {n}",
      rules_title: "权限与上限",
      rules_all_providers: "全部后端",
      rules_n_providers: "{n} 个后端",
      rules_all_models: "全部模型",
      rules_n_models: "{n} 条模型规则",
      rules_no_cap: "不限花费",
      verify_title: "接入验证",
      verify_sub: "在客户端里发一句话，这里会显示这把密钥最近一次请求的结果。",
      verify_seen: "最近一次请求：{ago}",
      verify_never: "还没有收到请求",
      verify_waiting: "正在等这把密钥的第一次请求…",
      verify_hint: "一直没有出现时，先检查客户端里的地址和密钥：密钥不对的请求会被直接拒绝，不会记在这里。",
      verify_status: "状态",
      verify_model: "请求的模型",
      verify_target: "实际去向",
      verify_time: "时间",
      verify_no_backend: "没有发到后端",
      verify_ok: "已接通。",
      verify_failed: "请求到了 Nexus，但没有成功，原因见请求详情。",
      verify_open: "看这次请求",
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
      nav_overview: "Overview",
      nav_models: "Models & backends",
      nav_routing: "Routing",
      nav_requests: "Requests & Usage",
      nav_tester: "Try",
      nav_connect: "Connect",
      guide_model: "Example model",
      sync: "Sync",
      menu: "Language, theme and sync",
      find: "Search",
      palette_action: "Action",
      palette_lang: "切换到中文",
      palette_theme: "Switch theme",
      ready_count: "{n}/{total} ready",
      released_on: "Released",
      listed_on: "Listed here",
      retires_on: "Retirement",

      copied: "Copied to clipboard",
      routes_rail_title: "Model names",
      strategy_failover: "Failover",
      strategy_pinned: "Pinned",
      strategy_rotate: "Rotate",
      strategy_usage: "Least used",
      strategy_fastest: "Fastest",
      cleared_cd: "Cooldowns ended; those backends and keys are back in routing",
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
      key_probe: "Only sends health checks",
      key_probe_hint: "Requests & Usage leaves this key's requests out, earlier ones too, unless you include health checks.",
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
      key_admin_in_use: "{n} calls used the legacy key in the last 7 days. Open Requests to see where they came from.",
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
      key_quiet_group: "No calls in {days} days · {n}",
      rules_title: "Permissions and limits",
      rules_all_providers: "All backends",
      rules_n_providers: "{n} backends",
      rules_all_models: "All models",
      rules_n_models: "{n} model rules",
      rules_no_cap: "No spend limit",
      verify_title: "Check the connection",
      verify_sub: "Send a message from the client; the latest request made with this key shows up here.",
      verify_seen: "Last request: {ago}",
      verify_never: "No request yet",
      verify_waiting: "Waiting for the first request with this key…",
      verify_hint: "If nothing shows up, check the address and key in the client: a request with a wrong key is refused outright and not recorded here.",
      verify_status: "Status",
      verify_model: "Model asked for",
      verify_target: "Went to",
      verify_time: "Time",
      verify_no_backend: "Reached no backend",
      verify_ok: "Connected.",
      verify_failed: "The request reached Nexus but failed; its details say why.",
      verify_open: "Open this request",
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

  const state = {
    view: "overview",
    lang: readPref("nexus.ui.lang", "zh"),
    theme: readPref("nexus.ui.theme", "auto"),
    providers: [],
    routingNames: [],
    matrix: [],
    selectedProviderId: "", // on the Models page; empty shows every backend
    modelsTab: "", // "rules" shows the chat catalog rules
    routing: { selected: "", creating: false },
    connect: {
      flavor: "openai-chat",
      lang: "shell",
      apiKey: "", // the legacy key
      masked: false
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
      lastCall: {}, // key name -> the newest call its check has seen
      busy: false
    }
  };

  const chatCatalog = window.createChatCatalog({
    el, apiJSON, chinese: () => state.lang === "zh", togglePill: renderTogglePill
  });
  const facts = window.createModelFacts({el, apiJSON, state});
  const openTester = (to) => testerView.open(to);
  const openProvider = (id) => setView("models/" + encodeURIComponent(id));
  const requestsView = window.createRequestsView({
    el, apiJSON, state, t, showToast, setView, viewHash, copyText, prettyJSON, formatUSD, formatCompactNum, openTester
  });
  const parts = requestsView.parts;
  const routingView = window.createRoutingView({el, apiJSON, state, t, showToast, setView, syncAll, openTester, facts, parts, formatCompactNum});
  const backendSettings = window.createBackendSettings({el, apiJSON, state, showToast, syncAll, copyText});
  const modelsView = window.createModelsView({
    el, apiJSON, state, showToast, setView, syncAll, copyText, formatUSD, formatCompactNum, parts, facts, backendSettings, clearCooldown, routingView, openTester, chatCatalog
  });
  const testerView = window.createTesterView({el, apiJSON, state, showToast, setView, copyText, formatUSD, parts, facts});
  const overviewView = window.createOverviewView({
    el, apiJSON, state, t, showToast, setView, syncAll, formatUSD, formatCompactNum, parts, routingView, clearCooldown, openProvider
  });
  const palette = window.createCommandPalette({
    el, apiJSON, state, setView, openTester, openProvider,
    actions: () => [
      [t("sync"), t("palette_action"), refreshPage],
      [t("palette_lang"), t("palette_action"), toggleLang],
      [t("palette_theme"), t("palette_action"), cycleTheme]
    ]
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

  function formatCompactNum(v) {
    const n = Number(v || 0);
    if (!Number.isFinite(n) || n <= 0) return "0";
    if (n >= 1000000) return (n / 1000000).toFixed(1) + "M";
    if (n >= 10000) return (n / 1000).toFixed(1) + "k";
    return n.toLocaleString("en-US");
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
    return { ok: res.ok, status: res.status, data, etag: res.headers.get("ETag") };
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
      overview: t("nav_overview"),
      requests: t("nav_requests"),
      models: t("nav_models"),
      routing: t("nav_routing"),
      tester: t("nav_tester"),
      connect: t("nav_connect")
    };
    document.querySelectorAll("#mainNav [data-view]").forEach((btn) => {
      btn.textContent = navMap[btn.dataset.view] || btn.dataset.view;
    });
    overviewView.draw();
    $("#findBtnLabel").textContent = t("find");
    $("#findBtn kbd").textContent = /Mac|iPhone|iPad/.test(navigator.platform) ? "⌘K" : "Ctrl K";
    $("#topMenu summary").setAttribute("aria-label", t("menu"));
    $("#topMenu summary").title = t("menu");
    $("#syncBtnLabel").textContent = t("sync");
    $("#langToggleBtn").textContent = state.lang === "zh" ? "中 / EN" : "EN / 中";

    $("#routesRailTitle").textContent = t("routes_rail_title");

    $("#keysRailTitle").textContent = t("keys_title");
    $("#newKeyBtn").textContent = t("btn_new_access");
  }

  function viewHash() {
    if (state.view === "requests") return "#requests" + (requestsView.query() ? "?" + requestsView.query() : "");
    let sel = "";
    if (state.view === "routing" && !state.routing.creating) sel = state.routing.selected;
    if (state.view === "connect" && !state.keys.creating) sel = state.keys.selected;
    if (state.view === "models") sel = state.modelsTab || state.selectedProviderId;
    return "#" + state.view + (sel ? "/" + encodeURIComponent(sel) : "");
  }

  function setView(viewName, syncHash = true) {
    const entered = syncHash || state.view !== "requests";
    const mark = viewName.indexOf("?");
    const query = mark > 0 ? viewName.slice(mark + 1) : "";
    if (mark > 0) viewName = viewName.slice(0, mark);
    // The nav tab comes back to the filters as they were; an address says exactly what to show.
    if (viewName === "requests" && (query || !syncHash)) requestsView.open(query);
    if (viewName === "models") state.modelsTab = state.selectedProviderId = "";
    const slash = viewName.indexOf("/");
    if (slash > 0) {
      let arg = "";
      try { arg = decodeURIComponent(viewName.slice(slash + 1)); } catch (_) { arg = ""; }
      viewName = viewName.slice(0, slash);
      if (viewName === "routing" && arg) {
        state.routing.selected = arg;
        state.routing.creating = false;
      }
      if (viewName === "models") {
        state.modelsTab = arg === "rules" ? arg : "";
        state.selectedProviderId = arg === "rules" ? "" : arg;
      }
      if (viewName === "connect" && arg && arg !== state.keys.selected) {
        state.keys.selected = arg;
        state.keys.creating = false;
        state.keys.draft = null;
        state.keys.guideModel = "";
      }
    }
    const allowed = ["overview", "requests", "models", "routing", "tester", "connect"];
    if (!allowed.includes(viewName)) viewName = "overview";
    state.view = viewName;
    if (syncHash && window.location.hash !== viewHash()) {
      window.location.hash = viewHash();
    }
    document.querySelectorAll("#mainNav [data-view]").forEach((btn) => {
      btn.classList.toggle("on", btn.dataset.view === viewName);
      btn.setAttribute("aria-current", btn.dataset.view === viewName ? "page" : "false");
    });
    document.querySelectorAll("[data-view-panel]").forEach((sec) => {
      sec.hidden = sec.dataset.viewPanel !== viewName;
    });
    if (viewName === "overview") overviewView.enter();
    if (viewName === "routing") routingView.render();
    if (viewName === "models") { modelsView.draw(); modelsView.load(); if (state.modelsTab) chatCatalog.load(); }
    if (viewName === "tester") testerView.enter();
    if (viewName === "connect") {
      loadConnectData();
    }
    if (viewName === "requests") entered ? requestsView.reload() : requestsView.render();
  }

  function formatUSD(v) {
    const n = Number(v || 0);
    if (n === 0) return "$0";
    if (n < 0.01) return "$" + n.toLocaleString("en-US", { maximumSignificantDigits: 2 });
    return "$" + n.toFixed(2);
  }

  // Data loading
  async function syncAll() {
    const syncBtn = $("#syncAllBtn");
    if (syncBtn) syncBtn.disabled = true;
    try {
      const [provRes, namesRes, matrixRes, keyRes] = await Promise.all([
        apiJSON("/api/gateway/providers"),
        apiJSON("/api/gateway/routing/names"),
        apiJSON("/api/gateway/models/matrix"),
        state.connect.apiKey ? Promise.resolve({ ok: false }) : apiJSON("/api/config/apikey")
      ]);
      if (keyRes && keyRes.ok) {
        state.connect.apiKey = keyRes.data.api_key || "";
        state.connect.masked = !!keyRes.data.masked;
      }
      if (provRes.ok) {
        state.providers = sortProvidersForDisplay(provRes.data.providers || []);
        if (provRes.data.providers?.length && !state.providers.some((p) => p.id === state.selectedProviderId)) state.selectedProviderId = "";
      }
      if (namesRes.ok) {
        state.routingNames = namesRes.data.names || [];
      }
      if (matrixRes && matrixRes.ok) {
        state.matrix = matrixRes.data.models || [];
      }
      populateModelDatalist();
      renderGlobalStatus();
      renderAll();
      overviewView.load();
      testerView.refresh();
      if (state.view === "models") await modelsView.load();
    } finally {
      if (syncBtn) syncBtn.disabled = false;
    }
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
    const cooling = state.providers.some((p) => (p.cooldown && p.cooldown.cooling_down) || hasCoolingKey(p));
    const dot = $("#globalStatusPill .dot");
    if (dot) {
      dot.className = "dot " + (ready > 0 ? (cooling ? "warn" : "ok") : "err");
    }
    $("#globalStatusText").textContent = t("ready_count", { n: ready, total });
  }

  // Model names a client can request right now: routed aliases and served catalog models.
  function routableModelIds() {
    const ids = new Set();
    state.routingNames.forEach(row => {
      if (row.targets && (!row.problem || row.problem === "stale_bindings")) ids.add(row.name);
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
    modelsView.draw();
    routingView.render();
    testerView.render();
    if (state.view === "connect") renderConnectView();
    if (state.view === "requests") requestsView.redraw();
    overviewView.draw();
  }

  function refreshPage() {
    facts.load(true).then(renderAll);
    if (state.view === "models" && state.modelsTab) chatCatalog.load();
    if (state.view === "requests") requestsView.reload();
    syncAll();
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

  // Client keys and connect. The rail lists keys; the pane shows the selected key's usage,
  // permissions, spend limits and setup snippets filled in with that key.
  const KEY_STALE_DAYS = 30;
  const KEY_QUIET_DAYS = 7; // the window of the usage numbers a key comes with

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

  // A key without a call this week is listed apart; one issued this week is still being set up.
  function keyIsQuiet(row) {
    return !keyUsage(row).calls_7d && !(Date.now() - Date.parse(row.created_at) < KEY_QUIET_DAYS * 86400000);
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
        full_chat_catalog: c.fullChatCatalog,
        probe: c.probe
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
      full_chat_catalog: d.fullChatCatalog,
      probe: d.probe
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
    const quiet = named.filter(keyIsQuiet);
    if (named.length) {
      nodes.push(...named.filter((k) => !quiet.includes(k)).map(keyRailItem));
      if (quiet.length) nodes.push(el("div", { class: "rail-group", text: t("key_quiet_group", { days: KEY_QUIET_DAYS, n: quiet.length }) }), ...quiet.map(keyRailItem));
    }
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
        t("key_models_match", { n: matched.length, total: ids.length }) + (state.lang === "zh" ? "：" : ": "), el("span", { class: "mono", text: preview }));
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
      ),
      el("div", { class: "key-chat-catalog" },
        el("label", {}, el("input", {
          type: "checkbox",
          checked: d.probe,
          onChange: (ev) => {
            d.probe = ev.target.checked;
            rerender();
          }
        }), " " + t("key_probe")),
        el("p", { class: "sub", text: t("key_probe_hint") })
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
      state.keys.create = { tool: "", name: "", nameTouched: false, providers: [], models: [], modelInput: "", fullChatCatalog: false, probe: false };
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
        probe: !!row.probe,
        modelInput: ""
      };
    }
    return state.keys.draft;
  }

  function draftDirty(row, d) {
    return !sameSet(d.providers, row.allowed_providers || []) || !sameSet(withPendingModels(d), row.allowed_models || []) ||
      d.fullChatCatalog !== !!row.full_chat_catalog || d.probe !== !!row.probe;
  }

  // foldCard is one block of a key's page; only setup starts open, and each stays as the user left it.
  function foldCard(id, title, summary, ...body) {
    const open = id in state.keys.open ? state.keys.open[id] : id === "setup";
    return el("details", {
      class: "card detail-card key-fold",
      id: "keyFold-" + id,
      open: open ? "" : null,
      onToggle: (ev) => {
        if (ev.target.id !== "keyFold-" + id) return;
        state.keys.open[id] = ev.target.open;
        if (id === "verify" && ev.target.open) watchFirstCall();
      }
    },
      el("summary", null, el("h2", { text: title }), el("span", { class: "sub", id: "keyFoldNote-" + id, text: summary })),
      el("div", { class: "key-fold-body" }, ...body));
  }

  function renderKeyRules(row) {
    const d = keyDraft(row);
    const dirty = draftDirty(row, d);
    const onDirty = () => {
      const save = $("#keyPermSave");
      if (save) save.disabled = !draftDirty(row, d);
    };
    const some = (list, all, n) => list && list.length ? (list.length < 3 ? list.join(", ") : t(n, { n: list.length })) : t(all);
    const caps = ["day", "month"].map((p) => [p, keyCap(row.name, p)]).filter(([, c]) => c && c.usd)
      .map(([p, c]) => t("cap_" + p) + " " + formatUSD(c.usd));
    const summary = [some(row.allowed_providers, "rules_all_providers", "rules_n_providers"), some(row.allowed_models, "rules_all_models", "rules_n_models"),
      caps.length ? caps.join(" / ") : t("rules_no_cap")].join(" · ");
    return foldCard("rules", t("rules_title"), summary,
      el("h3", { class: "perm-title", text: t("key_perm_title") }),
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
      ),
      el("h3", { class: "perm-title", text: t("key_limits_title") }),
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

  // The check waits for the key's calls while its block is open: the newest one says which model was
  // asked for, where it went and how it ended.
  const VERIFY_EVERY_MS = 3000;
  let verifyTimer = 0;

  function verifyNote(row) {
    const last = keyLastUsed(row);
    return last ? t("verify_seen", { ago: relTime(last) }) : t("verify_never");
  }

  function renderKeyVerify(row) {
    return foldCard("verify", t("verify_title"), verifyNote(row),
      el("p", { class: "sub", text: t("verify_sub") }),
      el("div", { id: "keyVerifyResult", "aria-live": "polite" }, verifyResult(row, state.keys.lastCall[row.name])));
  }

  function verifyResult(row, call) {
    if (!call) {
      return el("div", { class: "verify-wait" }, el("i", { class: "dot warn" }),
        el("div", null, el("b", { text: row.disabled ? t("key_disabled") : t("verify_waiting") }), el("p", { class: "sub", text: t("verify_hint") })));
    }
    const failed = call.status >= 400 || !!call.error;
    const target = call.provider ? call.provider + (call.upstream_model ? " → " + call.upstream_model : "") : t("verify_no_backend");
    return el("div", { class: "verify-call" },
      el("div", { class: "kv-grid" },
        el("div", { class: "kv-box" }, el("div", { class: "kv-label", text: t("verify_status") }), el("div", { class: "kv-val" }, requestsView.parts.statusTag(call))),
        kvBox(t("verify_model"), call.client_model || "—"),
        kvBox(t("verify_target"), target),
        kvBox(t("verify_time"), relTime(new Date(call.ts).toISOString()), new Date(call.ts).toLocaleString())),
      call.error ? el("p", { class: "verify-error", text: call.error }) : null,
      el("div", { class: "form-actions" },
        el("span", { class: "sub", text: failed ? t("verify_failed") : t("verify_ok") }),
        el("button", {
          type: "button",
          class: "btn sm",
          text: t("verify_open"),
          onClick: () => setView("requests?" + new URLSearchParams({ range: "7d", ...(row.probe ? { tests: "1" } : {}), caller: row.name, id: call.request_id || String(call.id) }))
        })));
  }

  async function watchFirstCall() {
    clearTimeout(verifyTimer);
    const row = selectedKey();
    const watching = () => state.view === "connect" && selectedKey()?.name === row?.name && $("#keyFold-verify")?.open;
    if (!row || row.legacy || !watching()) return;
    if (!document.hidden) {
      let r;
      try {
        r = await apiJSON("/api/gateway/requests?" + new URLSearchParams({ limit: "1", tests: "1", caller: row.name }));
      } catch (_) {
        r = { ok: false }; // the gateway is restarting; the next round asks again
      }
      if (!watching()) return;
      const call = r.ok && r.data.requests?.[0], shown = state.keys.lastCall[row.name];
      if (call) {
        state.keys.lastCall[row.name] = call;
        const box = $("#keyVerifyResult");
        if (box && (!shown || shown.id !== call.id || !box.querySelector(".verify-call"))) box.replaceChildren(verifyResult(row, call));
        $("#keyFoldNote-verify").textContent = t("verify_seen", { ago: relTime(new Date(call.ts).toISOString()) });
        if (!shown && !keyLastUsed(row)) loadClientKeys(); // the first call: the list and totals change too
      }
    }
    clearTimeout(verifyTimer);
    verifyTimer = setTimeout(watchFirstCall, VERIFY_EVERY_MS);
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
    const ordered = routableModelIds();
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
    return foldCard("setup", t("access_title"), t("access_sub"),
      el("div", { class: "guide-pick" },
        el("div", { class: "field", id: "guideHarnessList" }),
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
      el("div", { class: "guide-detail", id: "guideHarnessDetail" }),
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
            requestsView.link("caller", row.name),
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
      renderKeyAccess(row),
      renderKeyRules(row),
      renderKeyVerify(row)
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
        requestsView.link("caller", row.name),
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
    watchFirstCall();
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

    $("#syncAllBtn").addEventListener("click", refreshPage);
    $("#findBtn").addEventListener("click", palette.open);
    // The menu closes like a menu: on a click elsewhere, or Escape.
    const menu = $("#topMenu");
    document.addEventListener("click", (ev) => { if (!menu.contains(ev.target)) menu.open = false; });
    menu.addEventListener("keydown", (ev) => {
      if (ev.key === "Escape" && menu.open) { menu.open = false; menu.firstElementChild.focus(); }
    });
    $("#langToggleBtn").addEventListener("click", toggleLang);
    $("#themeToggleBtn").addEventListener("click", cycleTheme);

    // Connect bindings
    $("#newKeyBtn").addEventListener("click", startNewKey);
  }

  async function init() {
    applyTheme();
    applyStaticTranslations();
    wireStaticEvents();
    const initialView = window.location.hash.replace("#", "").trim() || "overview";
    setView(initialView, false);
    await syncAll();
  }

  window.addEventListener("DOMContentLoaded", init);
})();
