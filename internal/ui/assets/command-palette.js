(() => {
"use strict";
// Cmd+K: one search box over the pages, model names, backends, client keys and a few actions.
window.createCommandPalette = function ({el, apiJSON, state, setView, openTester, openProvider, actions}) {
  const tr = (zh, en) => state.lang === "zh" ? zh : en;
  const MAX = 12;
  let hits = [], at = 0;
  const input = el("input", {type:"text", role:"combobox", autocomplete:"off", spellcheck:"false", "aria-expanded":"true", "aria-controls":"paletteList", onInput:() => { at = 0; draw(); }});
  const list = el("ul", {id:"paletteList", role:"listbox"});
  const dialog = el("dialog", {class:"palette", onClick:e => { if (e.target === dialog) dialog.close(); }}, el("div", null, input, list));
  document.body.append(dialog);

  function entries() {
    const out = [...document.querySelectorAll("#mainNav [data-view]")].map(b => [b.firstChild?.textContent || "", tr("页面", "Page"), () => setView(b.dataset.view)]);
    out.push([tr("密钥与配置", "Keys & setup"), tr("接入", "Connect"), () => setView("connect?keys"), "keys"]);
    out.push([tr("客户端目录", "Client directory"), tr("接入", "Connect"), () => setView("connect?clients"), "clients"]);
    const saved = new Set();
    for (const n of state.routingNames) {
      saved.add(n.name);
      out.push([n.name, tr("路由", "Route") + (n.preferred ? " → " + n.preferred.provider + " · " + n.preferred.upstream : ""), () => setView("routing/" + encodeURIComponent(n.name))]);
    }
    for (const m of state.matrix) {
      const id = m.primary_model || m.canonical_id;
      if (m.active_provider && !saved.has(id)) out.push([id, tr("模型 · ", "Model · ") + m.active_provider + tr(" · 试用", " · try it"), () => openTester({model:id})]);
    }
    for (const p of state.providers) out.push([p.display_name || p.id, tr("后端", "Backend"), () => openProvider(p.id), p.id]);
    for (const k of state.keys.list) if (k.name) out.push([k.name, tr("客户端密钥", "Client key"), () => setView("connect/" + encodeURIComponent(k.name))]);
    const { HARNESSES, priority, reviews, statuses, catalogGroups } = window.NexusConnectGuide;
    for (const h of HARNESSES) {
      const status = reviews[h.id].status;
      const label = priority.includes(h.id) ? tr(...catalogGroups.priority) : status === "active" ? "" : tr(...statuses[status]);
      out.push([h.name, [tr("客户端接入", "Client setup"), label].filter(Boolean).join(" · "),
        () => setView("connect?client=" + h.id), [h.id, ...(h.aliases || []), label.toLowerCase()].join(" ")]);
    }
    return out.concat(actions());
  }

  function search() {
    const q = input.value.trim(), low = q.toLowerCase();
    if (!low) return entries().slice(0, document.querySelectorAll("#mainNav [data-view]").length).concat(actions());
    const rank = ([label, , , also = ""]) => {
      const name = label.toLowerCase();
      return name === low ? 0 : name.startsWith(low) ? 1 : name.includes(low) || also.includes(low) ? 2 : 9;
    };
    const found = entries().map((e, i) => [rank(e), i, e]).filter(x => x[0] < 9).sort((a, b) => a[0] - b[0] || a[1] - b[1]).slice(0, MAX).map(x => x[2]);
    if (/^req_\w+$/.test(q)) return [[q, tr("打开这个请求", "Open this request"), () => setView("requests?" + new URLSearchParams({id:q}))]];
    return [...found, [q, tr("在最近 7 天的请求里搜索", "Search the requests of the last 7 days"), () => setView("requests?" + new URLSearchParams({range:"7d", q}))]];
  }

  function draw() {
    hits = search();
    list.replaceChildren(...hits.map(([label, what], i) => el("li", {role:"option", id:"palette-" + i, class:i === at ? "on" : "", "aria-selected":String(i === at),
      onClick:() => run(i), onPointermove:() => { if (at !== i) { at = i; mark(); } }}, el("span", {text:label}), el("span", {class:"sub", text:what}))));
    mark();
  }

  function mark() {
    [...list.children].forEach((li, i) => { li.classList.toggle("on", i === at); li.setAttribute("aria-selected", String(i === at)); });
    input.setAttribute("aria-activedescendant", "palette-" + at);
    list.children[at]?.scrollIntoView({block:"nearest"});
  }

  function run(i) {
    const hit = hits[i];
    dialog.close();
    hit?.[2]();
  }

  input.addEventListener("keydown", e => {
    if (e.isComposing) return; // Enter and the arrows belong to the input method
    const step = {ArrowDown:1, ArrowUp:-1}[e.key];
    if (step) { e.preventDefault(); at = (at + step + hits.length) % hits.length; mark(); }
    if (e.key === "Enter") { e.preventDefault(); run(at); }
  });
  document.addEventListener("keydown", e => {
    if ((e.metaKey || e.ctrlKey) && !e.shiftKey && !e.altKey && e.key.toLowerCase() === "k") { e.preventDefault(); dialog.open ? dialog.close() : open(); }
  });

  function open() {
    input.value = "";
    input.placeholder = tr("客户端、模型、路由、后端、密钥或请求 ID", "Client, model, route, backend, key or request ID");
    dialog.setAttribute("aria-label", tr("搜索", "Search"));
    input.setAttribute("aria-label", tr("搜索", "Search"));
    at = 0;
    draw();
    dialog.showModal();
    if (!state.keys.loaded) apiJSON("/api/gateway/keys").then(res => {
      if (res.ok) { state.keys.list = res.data.keys || []; if (dialog.open) draw(); }
    });
  }
  return {open};
};
})();
