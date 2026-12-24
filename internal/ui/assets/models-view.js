(() => {
"use strict";
// The Models page: the backends on the left with their settings, their models on the right. A model
// that several backends list is one row; opening it chooses which backend serves it.
window.createModelsView = function ({el, apiJSON, state, showToast, setView, syncAll, copyText, formatUSD, formatCompactNum, parts, facts, backendSettings, clearCooldown, routingView, openTester, chatCatalog}) {
  const $ = id => document.getElementById(id);
  const tr = (zh, en) => state.lang === "zh" ? zh : en;
  const {seconds, put, button, tag} = parts;
  const PAGE = 100, HIDDEN = "chat-hidden";
  let rows = [], shared = {}, stale = [], loaded = false, error = "", revision = 0, busy = false;
  let filter = "", everything = false, sort = {by:"", dir:-1}, shown = PAGE, query = "";
  const opened = new Set();
  const settings = new Map(); // backend -> whether the reader opened or closed its settings

  const key = r => r.provider_id + "/" + r.id;
  const usable = r => r.backend_state === "ready" || r.backend_state === "cooldown";
  const nameOf = id => state.providers.find(p => p.id === id)?.display_name || id;
  // What the list shows unless asked for everything. A model of unknown kind counts once it is used.
  const plain = r => !r.snapshot_of && (r.kind === "chat" || r.kind === "unknown" && !!facts.week(r.provider_id, r.id));

  const FILTERS = {
    shared:["多家都有", "On several backends", g => g.rows.length > 1],
    free:["免费", "Free", g => g.rows.some(r => r.price && !r.price.input && !r.price.output)],
    tools:["工具调用", "Tool calls", g => g.features.includes("tool-use")],
    image:["能看图片", "Reads images", g => g.inputs.includes("image")],
    reasoning:["推理", "Reasoning", g => g.features.includes("reasoning")]
  };
  const INPUT = {image:["图片", "Images"], audio:["音频", "Audio"], video:["视频", "Video"], pdf:["PDF", "PDF"]};
  const STATE = {ready:["ok", "✓ 可用", "✓ Ready"], cooldown:["warn", "! 冷却中", "! Cooling"], disabled:["", "已停用", "Off"], unavailable:["err", "✕ 没有密钥", "✕ No key"]};
  const context = n => !n ? "—" : n >= 1e6 ? +(n / 1e6).toFixed(1) + "M" : Math.round(n / 1000) + "k";
  const price = p => !p ? "—" : !p.input && !p.output ? tr("免费", "Free") : formatUSD(p.input) + " / " + formatUSD(p.output);
  const unique = items => [...new Set(items.filter(Boolean))];

  // ---- loading

  async function load(force) {
    const mine = ++revision;
    const [res, fresh] = await Promise.all([apiJSON("/api/gateway/model-catalog"), facts.load(force)]);
    if (mine !== revision) return fresh;
    error = res.ok ? "" : res.data.error || "HTTP " + res.status;
    if (res.ok) { rows = res.data.models; shared = res.data.shared || {}; stale = res.data.stale_providers || []; loaded = true; }
    draw();
  }

  // ---- one row per model

  function groups(list) {
    const out = new Map();
    for (const r of list) {
      const id = r.shared || key(r);
      if (!out.has(id)) out.set(id, {id, name:r.shared || r.id, rows:[], route:r.shared ? shared[r.shared] : null});
      out.get(id).rows.push(r);
    }
    for (const g of out.values()) {
      const place = r => { const i = g.route ? g.route.targets.findIndex(t => t.provider === r.provider_id) : 0; return i < 0 ? 99 : i; };
      g.rows.sort((a, b) => place(a) - place(b));
      g.features = unique(g.rows.flatMap(r => r.features || []));
      g.inputs = unique(g.rows.flatMap(r => r.input_modalities || []));
      g.aliases = unique(g.rows.flatMap(r => r.aliases || [])).sort();
      g.used = g.rows.map(r => facts.week(r.provider_id, r.id)).filter(Boolean);
      g.requests = g.used.reduce((n, u) => n + u.requests, 0);
      g.errors = g.used.reduce((n, u) => n + u.errors, 0);
      g.date = g.rows.map(r => r.released_on?.date || r.listed_on?.date || (r.created ? new Date(r.created * 1000).toISOString().slice(0, 10) : "")).sort().at(-1);
      g.now = active(g);
      g.price = (g.now || g.rows[0]).price;
      g.context = (g.now || g.rows[0]).context || 0;
    }
    return [...out.values()];
  }

  // active is the backend that gets the next request.
  const active = g => g.route ? g.route.targets.map(t => g.rows.find(r => r.provider_id === t.provider)).find(r => r && usable(r)) : usable(g.rows[0]) ? g.rows[0] : null;

  // role tells how a backend takes part in a shared model: in use, backup or off.
  function role(g, r) {
    if (g.now === r) return "use";
    if (!g.route.targets.some(t => t.provider === r.provider_id)) return "off";
    return r.kind === "embedding" ? "off" : "backup";
  }

  function matches(g) {
    const text = [g.name, ...g.aliases, ...g.rows.flatMap(r => [r.id, r.provider_id, r.provider_name, r.kind, facts.kind(r.kind), r.task, ...(r.tags || [])])].join(" ").toLowerCase();
    return query.toLowerCase().split(/\s+/).every(w => text.includes(w)) && (!filter || FILTERS[filter][2](g));
  }

  const SORTS = {name:g => g.name.toLowerCase(), requests:g => g.requests, context:g => g.context, price:g => g.price ? g.price.input + g.price.output : Infinity};
  function sorted(list) {
    const by = SORTS[sort.by];
    return list.sort((a, b) => {
      if (by) { const x = by(a), y = by(b); if (x !== y) return (x < y ? -1 : 1) * sort.dir; }
      return b.requests - a.requests || !!b.now - !!a.now || (b.date || "").localeCompare(a.date || "") || a.name.localeCompare(b.name);
    });
  }

  // ---- choosing the backend

  // choose saves the backends in the order given; the model's other backends are turned off.
  async function choose(g, order) {
    if (busy) return;
    busy = true;
    draw();
    const path = "/api/gateway/routing/names/" + encodeURIComponent(g.name);
    try {
      const doc = await apiJSON(path);
      if (!doc.ok) throw Error(doc.data.error || "HTTP " + doc.status);
      const cfg = doc.data.config, ours = new Set(g.rows.map(r => r.provider_id)), embedding = g.rows[0].kind === "embedding";
      const saved = r => cfg.members.find(m => m.provider === r.provider_id && m.model === r.id) || {provider:r.provider_id, model:r.id, reasoning_effort:""};
      const others = cfg.members.filter(m => !g.rows.some(r => r.provider_id === m.provider && r.id === m.model));
      const members = order ? [...order.map(saved), ...(embedding ? [] : others)] : [];
      const body = order && {strategy:"failover", discovery:embedding ? "manual" : "auto", members,
        excludes:embedding ? [] : [...cfg.excludes.filter(id => !ours.has(id)), ...[...ours].filter(id => !members.some(m => m.provider === id))]};
      const res = await apiJSON(path, {method:order ? "PUT" : "DELETE", headers:{"If-Match":doc.etag, "Content-Type":"application/json"}, body:order ? JSON.stringify(body) : undefined});
      if (!res.ok) throw Error(res.status === 412 ? tr("配置刚被别处改过，请再试一次。", "The configuration just changed elsewhere; try again.") : res.data.error || "HTTP " + res.status);
      showToast(order ? tr(g.name + " 现在走 " + nameOf(order[0].provider_id), g.name + " now goes to " + nameOf(order[0].provider_id)) : tr("已恢复自动", "Back to automatic"));
      await syncAll();
    } catch (e) {
      showToast(e.message);
    } finally {
      busy = false;
      draw();
    }
  }

  function setRole(g, r, to) {
    const on = g.rows.filter(x => x !== r && role(g, x) !== "off");
    if (r.kind === "embedding") return to === "use" ? choose(g, [r]) : null;
    choose(g, to === "use" ? [r, ...on] : to === "backup" ? [...on, r] : on);
  }

  function roleSelect(g, r) {
    const now = role(g, r), alone = !g.rows.some(x => x !== r && role(g, x) !== "off"), embedding = r.kind === "embedding";
    const option = (id, text, disabled) => disabled ? null : el("option", {value:id, text});
    const node = el("select", {class:"role-" + now, disabled:busy, "aria-label":tr(nameOf(r.provider_id) + " 的用法", "Use of " + nameOf(r.provider_id)), onChange:e => setRole(g, r, e.target.value)},
      option("use", tr("✓ 使用中", "✓ In use")), option("backup", tr("备用", "Backup"), embedding || now === "use" && alone),
      option("off", tr("停用", "Off"), now === "use" && (alone || embedding)));
    node.value = now;
    return node;
  }

  // ---- tags

  async function editTags(list, change, done) {
    const res = await apiJSON("/api/gateway/model-catalog/tags", {method:"PATCH", headers:{"Content-Type":"application/json"},
      body:JSON.stringify({models:list.map(r => ({provider_id:r.provider_id, id:r.id})), ...change})});
    showToast(res.ok ? done : res.data.error || "HTTP " + res.status);
    if (res.ok) { await load(); chatCatalog.load(); }
  }
  function askTags(g) {
    const have = unique(g.rows.flatMap(r => r.tags || [])).filter(t => t !== HIDDEN);
    const text = prompt(tr("标签，用逗号分开：", "Tags, separated by commas:"), have.join(", "));
    if (text == null) return;
    const want = unique(text.split(/[,，]/).map(v => v.trim().toLowerCase())), add = want.filter(v => !have.includes(v)), remove = have.filter(v => !want.includes(v));
    if (add.length || remove.length) editTags(g.rows, {add, remove}, tr("已保存标签", "Tags saved"));
  }

  // ---- drawing

  // place puts an open row menu beside its button, outside the table that would cut it off.
  function place(node) {
    if (!node.open) return;
    const box = node.lastElementChild, at = node.getBoundingClientRect(), up = at.bottom + box.offsetHeight + 12 > window.innerHeight;
    box.style.top = (up ? at.top - box.offsetHeight - 6 : at.bottom + 6) + "px";
    box.style.right = document.documentElement.clientWidth - at.right + "px";
  }

  function menu(g) {
    const r = g.now || g.rows[0], hidden = g.rows.every(x => x.tags?.includes(HIDDEN)), chat = r.kind === "chat";
    const item = (text, act) => button(text, e => { e.currentTarget.closest("details").open = false; act(); }, "subtle");
    return el("details", {class:"top-menu row-menu", onToggle:e => place(e.currentTarget)}, el("summary", {class:"btn sm", text:"⋯", "aria-label":tr(g.name + " 的更多操作", "More for " + g.name)}), el("div", null,
      chat && usable(r) ? item(tr("协议体检", "Checkup"), () => openTester({model:r.id, provider:r.provider_id, checkup:true})) : null,
      item(tr("看请求", "Requests"), () => requests(r)),
      item(g.route || g.aliases.length ? tr("路由设置", "Routing") : tr("取一个别名", "Give it an alias"), () => g.route ? routingView.open(g.name) : g.aliases.length ? routingView.open(g.aliases[0]) : routingView.addToRoute("", r.provider_id, r.id)),
      chat ? item(hidden ? tr("恢复到聊天目录", "Show in chat") : tr("从聊天目录隐藏", "Hide from chat"), () => editTags(g.rows, hidden ? {remove:[HIDDEN]} : {add:[HIDDEN]}, tr("已保存", "Saved"))) : null,
      item(tr("改标签", "Edit tags"), () => askTags(g)),
      item(tr("复制名称", "Copy name"), () => copyText(g.name))));
  }
  const requests = r => setView("requests?" + new URLSearchParams({range:"7d", provider:r.provider_id, upstream:r.id}));

  function abilities(g) {
    const r = g.rows[0], out = [];
    if (r.kind !== "chat") out.push(facts.kind(r.kind));
    if (g.features.includes("tool-use")) out.push(tr("工具", "Tools"));
    for (const id of g.inputs) if (INPUT[id]) out.push(tr(...INPUT[id]));
    if (g.features.includes("reasoning")) out.push(tr("推理", "Reasoning"));
    return out.map(text => tag("", text));
  }

  function lifecycle(list) {
    const r = list.find(x => x.status === "retired") || list.find(x => x.status === "scheduled");
    if (!r) return null;
    return r.status === "retired" ? tag("err", tr("✕ 已下线", "✕ Retired")) : tag("warn", tr("! 将下线 ", "! Retires ") + (r.retires_on?.date || ""));
  }

  function backends(g) {
    const one = g.now || g.rows[0];
    if (!g.route) return [el("span", {text:nameOf(one.provider_id)}), " ", !usable(one) ? tag(...stateTag(one)) : null];
    const rest = g.rows.filter(r => role(g, r) === "backup").length, off = g.rows.length - rest - (g.now ? 1 : 0);
    return [g.now ? el("span", {text:nameOf(g.now.provider_id)}) : tag("err", tr("✕ 没有可用后端", "✕ No usable backend")),
      el("span", {class:"sub", text:[g.route.configured ? "" : tr("自动", "automatic"), rest ? tr(rest + " 家备用", rest + (rest > 1 ? " backups" : " backup")) : "", off ? tr(off + " 家停用", off + " off") : ""].filter(Boolean).join(" · ")})];
  }
  const stateTag = r => { const [cls, zh, en] = STATE[r.backend_state] || STATE.unavailable; return [cls, tr(zh, en)]; };

  function usage(u, onClick) {
    if (!u?.requests) return "—";
    const bad = u.errors ? Math.round(u.errors / u.requests * 100) : 0;
    return el("button", {type:"button", class:"link-num", onClick, title:tr("看这些请求", "Open these requests")}, formatCompactNum(u.requests),
      u.errors ? el("span", {class:"bad", text:tr(" · 失败 ", " · failed ") + (bad || "<1") + "%"}) : null);
  }

  function rowOf(g) {
    const on = opened.has(g.id), r = g.now || g.rows[0];
    const toggle = () => { on ? opened.delete(g.id) : opened.add(g.id); draw(); };
    const row = el("tr", {class:"md-row" + (on ? " open" : "")},
      el("td", {class:"md-name"}, el("button", {type:"button", class:"catalog-name mono", "aria-expanded":String(on), "data-model":g.id, onClick:toggle}, el("span", {class:"caret", text:on ? "▾" : "▸"}), g.name),
        el("div", {class:"md-sub"}, g.aliases.length ? el("span", {class:"sub", text:tr("别名 ", "Alias ") + g.aliases.join(tr("、", ", "))}) : null,
          g.rows[0].snapshot_of ? el("span", {class:"sub", text:tr(g.rows[0].snapshot_of + " 的快照", "Snapshot of " + g.rows[0].snapshot_of)}) : null,
          lifecycle(g.now ? [g.now] : g.rows), g.rows.every(x => x.tags?.includes(HIDDEN)) ? tag("", tr("聊天目录不显示", "Hidden from chat")) : null,
          unique(g.rows.flatMap(x => x.tags || [])).filter(t => t !== HIDDEN).map(t => tag("accent", t)))),
      el("td", {class:"md-backend"}, backends(g)),
      el("td", {class:"r"}, usage({requests:g.requests, errors:g.errors}, () => g.used.length > 1 ? toggle() : requests(g.rows.find(x => facts.week(x.provider_id, x.id)) || r))),
      el("td", {class:"r", text:context(g.context)}), el("td", {class:"r", text:price(g.price)}),
      el("td", null, el("div", {class:"md-tags"}, abilities(g))),
      el("td", null, facts.checkTag(g.rows.map(x => [x.provider_id, x.id])) || el("span", {class:"sub", text:"—"})),
      el("td", {class:"md-acts"}, (r.test_profiles || []).length && usable(r) ? button(tr("试用", "Try"), () => openTester({model:r.id, provider:r.provider_id})) : null, menu(g)));
    return on ? [row, el("tr", {class:"md-detail"}, el("td", {colspan:"8"}, detail(g)))] : [row];
  }

  function detail(g) {
    const heads = [g.route ? tr("用法", "Use") : "", tr("后端", "Backend"), tr("上游模型名", "Upstream name"), tr("7 天请求", "7-day requests"), tr("首字 / 平均耗时", "First token / average"), tr("上下文", "Context"), tr("入 / 出 $/M", "In / out $/M"), tr("体检", "Checkup"), ""];
    const line = r => {
      const u = facts.week(r.provider_id, r.id);
      return el("tr", null, el("td", null, g.route ? roleSelect(g, r) : null),
        el("td", null, nameOf(r.provider_id), " ", r.backend_state === "ready" ? null : tag(...stateTag(r)), " ", lifecycle([r])), el("td", {class:"mono md-id", text:r.id}),
        el("td", {class:"r"}, usage(u, () => requests(r))), el("td", {class:"r", text:u ? (u.ttft_p50_ms ? seconds(u.ttft_p50_ms) + " / " : "") + seconds(u.avg_latency_ms) : "—"}),
        el("td", {class:"r", text:context(r.context)}), el("td", {class:"r", text:price(r.price)}),
        el("td", null, facts.checkTag([[r.provider_id, r.id]]) || el("span", {class:"sub", text:tr("没做过", "Not yet")})),
        el("td", null, (r.test_profiles || []).length && usable(r) ? button(tr("试用", "Try"), () => openTester({model:r.id, provider:r.provider_id})) : null));
    };
    const r = g.rows[0], STRATEGY = {rotate:["轮流使用", "taking turns"], usage:["用得少的优先", "least used first"], fastest:["快的优先", "fastest first"]}[g.route?.strategy];
    const dates = [["released_on", "发布", "Released"], ["listed_on", "上架", "Listed"], ["retires_on", "下线", "Retires"]].map(([k, zh, en]) => { const x = g.rows.find(y => y[k])?.[k]; return x && tr(zh, en) + " " + x.date; });
    const spellings = unique(g.rows.map(x => x.id)).filter(id => id !== g.name);
    const notes = g.route ? r.kind === "embedding"
      ? tr("向量模型只走一家：不同后端算出的向量可能对不上，换后端后要重建索引。", "An embedding model stays on one backend: vectors of two backends may not match, so switching needs a new index.")
      : STRATEGY ? tr("现在的策略是「" + STRATEGY[0] + "」，在这里选择后会改成固定顺序。", "The strategy is now " + STRATEGY[1] + "; choosing here changes it to a fixed order.")
      : tr("请求先走「使用中」的后端，它出错时才依次换到「备用」；「停用」的不会用到。", "Requests go to the backend in use, and to the backups in turn when it fails. One that is off is never used.") : "";
    return el("div", {class:"md-more"}, el("div", {class:"rq-scroll"}, el("table", {class:"rq-table"}, el("thead", null, el("tr", null, heads.map((h, i) => el("th", {class:i > 2 && i < 7 ? "r" : "", text:h})))), el("tbody", null, g.rows.map(line)))),
      g.route ? el("div", {class:"bs-line"}, el("span", {class:"sub", text:notes}), g.route.configured ? button(tr("恢复自动", "Back to automatic"), () => choose(g, null), "subtle") : null) : null,
      el("p", {class:"sub", text:[...dates, r.max_output ? tr("最多输出 ", "Max output ") + context(r.max_output) : "", spellings.length ? tr("也可以写作 ", "Also written ") + spellings.join(tr("、", ", ")) : ""].filter(Boolean).join(" · ")}),
      r.profile_url ? el("a", {href:r.profile_url, target:"_blank", rel:"noopener noreferrer", text:tr("官方模型说明", "Official model card")}) : null);
  }

  function table(list) {
    const head = (text, by, cls = "") => el("th", {class:cls, "aria-sort":sort.by === by && by ? (sort.dir > 0 ? "ascending" : "descending") : null}, by ? el("button", {type:"button", class:"sort-btn" + (sort.by === by ? " on" : ""), onClick:() => {
      sort = sort.by !== by ? {by, dir:by === "name" || by === "price" ? 1 : -1} : {by, dir:-sort.dir};
      draw();
    }}, text + (sort.by === by ? (sort.dir > 0 ? " ↑" : " ↓") : "")) : text);
    return el("div", {class:"rq-scroll"}, el("table", {class:"rq-table md-table"}, el("thead", null, el("tr", null, head(tr("模型", "Model"), "name"), head(tr("走哪家", "Goes to")),
      head(tr("7 天请求", "7-day requests"), "requests", "r"), head(tr("上下文", "Context"), "context", "r"), head(tr("入 / 出 $/M", "In / out $/M"), "price", "r"), head(tr("能力", "Abilities")), head(tr("体检", "Checkup")), head(""))),
      el("tbody", null, list.flatMap(rowOf))));
  }

  function backendState(p) {
    if (!p.enabled) return ["", tr("已停用", "Off")];
    if (!p.available) return ["err", tr("✕ 没有密钥", "✕ No key")];
    if (p.cooldown?.cooling_down) return ["warn", tr("! 冷却 ", "! Cooling ") + Math.ceil(p.cooldown.remaining_seconds) + " s"];
    const bad = (p.key_statuses || []).filter(k => !k.healthy).length;
    if (bad && !p.no_key) return ["warn", bad === p.key_statuses.length ? tr("! 密钥都在冷却", "! Keys cooling") : tr("! " + bad + " 把密钥冷却", "! " + bad + " key(s) cooling")];
    return ["ok", tr("✓ 可用", "✓ Ready")];
  }

  function rail() {
    const picked = state.selectedProviderId, on = state.providers.filter(p => p.enabled && p.available), off = state.providers.filter(p => !on.includes(p));
    const item = (id, name, right) => el("button", {type:"button", class:"rail-item" + (id === picked ? " on" : ""), "aria-current":id === picked ? "true" : null, onClick:() => setView("models" + (id ? "/" + encodeURIComponent(id) : ""))},
      el("span", {class:"rail-item-title", text:name}), right);
    const backend = p => { const st = backendState(p); return item(p.id, p.display_name || p.id, st[0] === "ok" ? el("span", {class:"muted-count", text:String(p.model_count || 0)}) : tag(...st)); };
    put($("modelsRail"), item("", tr("全部模型", "All models"), el("span", {class:"muted-count", text:String(rows.length)})),
      el("div", {class:"rail-group", text:tr("可用 · ", "Ready · ") + on.length}), on.map(backend),
      off.length ? [el("div", {class:"rail-group", text:tr("未配置密钥或已停用 · ", "No key or off · ") + off.length}), off.map(backend)] : null);
  }

  function backendCard(p) {
    const box = $("modelsBackend");
    box.hidden = !p;
    if (!p) { box.replaceChildren(); return; }
    const st = backendState(p), used = rows.filter(r => r.provider_id === p.id).map(r => facts.week(p.id, r.id)).filter(Boolean);
    const n = used.reduce((a, u) => a + u.requests, 0), bad = used.reduce((a, u) => a + u.errors, 0), sick = st[0] === "warn";
    put(box, el("div", {class:"ov-head"}, el("h2", null, p.display_name || p.id, " ", tag(...st)),
        el("div", {class:"bs-line"}, el("span", {class:"sub", text:n ? tr("7 天 " + n + " 次请求，失败 " + bad, n + " requests in 7 days, " + bad + " failed") : tr("7 天没有请求", "No request in 7 days")}),
          sick ? button(tr("立即重试", "Retry now"), () => clearCooldown(p.id)) : null, button(tr("看请求", "Requests"), () => setView("requests?" + new URLSearchParams({range:"7d", provider:p.id}))),
          button(tr("刷新模型", "Refresh models"), e => refresh(p, e.currentTarget)))),
      p.cooldown?.cooling_down ? el("p", {class:"warn-text", text:p.cooldown.reason}) : null,
      p.catalog_error ? el("p", {class:"warn-text", text:tr("取不到模型列表，显示的是上次的：", "Could not read its model list; this is the last one: ") + p.catalog_error}) : null,
      el("details", {open:settings.get(p.id) ?? !p.available, onToggle:e => { settings.set(p.id, e.currentTarget.open); }}, el("summary", {text:tr("后端设置", "Backend settings")}), backendSettings(p)));
  }

  async function refresh(p, node) {
    node.disabled = true;
    const res = await apiJSON("/api/gateway/providers/" + encodeURIComponent(p.id) + "/refresh", {method:"POST"});
    showToast(res.ok ? tr("已刷新，共 " + (res.data.model_count || 0) + " 个模型", "Refreshed: " + (res.data.model_count || 0) + " models") : res.data.error || "HTTP " + res.status);
    await syncAll();
  }

  function draw() {
    if (state.view !== "models") return;
    const rules = state.modelsTab === "rules";
    $("modelsRules").hidden = !rules;
    $("modelsSplit").hidden = rules;
    put($("modelsTabs"), [["", tr("模型", "Models")], ["rules", tr("聊天目录规则", "Chat catalog rules")]].map(([id, text]) =>
      el("button", {type:"button", class:"seg-btn" + ((id === "rules") === rules ? " on" : ""), role:"tab", "aria-selected":String((id === "rules") === rules), text, onClick:() => setView("models" + (id ? "/" + id : ""))})));
    if (rules) { chatCatalog.render(); return; }
    rail();
    const p = state.providers.find(x => x.id === state.selectedProviderId);
    backendCard(p);
    // A backend's page still shows its shared models with every backend they have.
    const mine = groups(rows).filter(g => !p || g.rows.some(r => r.provider_id === p.id)), found = mine.filter(matches);
    const normal = found.filter(g => g.rows.some(plain)), extra = found.length - normal.length, only = !mine.some(g => g.rows.some(plain));
    const list = sorted(everything || only ? found : normal);
    const search = $("modelsSearch");
    search.placeholder = tr("搜索模型、别名、后端或标签", "Search models, aliases, backends or tags");
    search.setAttribute("aria-label", search.placeholder);
    put($("modelsFilters"), el("select", {class:filter ? "set" : "", "aria-label":tr("筛选", "Filter"), onChange:e => { filter = e.target.value; shown = PAGE; draw(); }},
        el("option", {value:"", text:tr("不限", "Any")}), Object.entries(FILTERS).map(([id, [zh, en]]) => el("option", {value:id, text:tr(zh, en), selected:id === filter}))),
      only ? null : el("label", {class:"rq-check"}, el("input", {type:"checkbox", checked:everything, onChange:e => { everything = e.target.checked; shown = PAGE; draw(); }}),
        everything ? tr("包含快照和非对话模型", "Snapshots and non-chat models too") : tr("显示快照和非对话模型（已隐藏 " + extra + " 个）", "Show snapshots and non-chat models (" + extra + " hidden)")));
    const at = document.activeElement?.dataset?.model;
    put($("modelsList"), error ? el("p", {class:"ov-stale", role:"alert", text:tr("读取失败：", "Could not load: ") + error}) : null,
      stale.length && !p ? el("p", {class:"sub", text:tr("这些后端的模型列表没有取到，显示的是上次的：", "These model lists could not be read and are from last time: ") + stale.map(nameOf).join(tr("、", ", "))}) : null,
      list.length ? table(list.slice(0, shown)) : el("div", {class:"empty-state", text:!loaded ? tr("正在读取…", "Loading…") : tr("没有符合条件的模型。", "No model matches.")}),
      list.length > shown ? el("div", {class:"rq-more"}, button(tr("再显示 " + Math.min(PAGE, list.length - shown) + " 个（共 " + list.length + "）", "Show " + Math.min(PAGE, list.length - shown) + " more of " + list.length), () => { shown += PAGE; draw(); })) : null);
    if (at) document.querySelector('[data-model="' + CSS.escape(at) + '"]')?.focus();
  }

  $("modelsSearch").addEventListener("input", e => { query = e.target.value.trim(); shown = PAGE; draw(); });
  const closeMenus = keep => { for (const m of document.querySelectorAll(".row-menu[open]")) if (!m.contains(keep)) m.open = false; };
  document.addEventListener("click", e => closeMenus(e.target));
  document.addEventListener("scroll", () => closeMenus(null), true);
  document.addEventListener("keydown", e => { if (e.key === "Escape") closeMenus(null); });
  return {load, draw, models:() => rows};
};
})();
