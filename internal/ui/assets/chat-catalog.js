"use strict";

// Chat catalog rules: which published models the text-chat policy (PKM daily chat) offers.
window.createChatCatalog = function ({el, apiJSON, chinese, togglePill}) {
  const node = (id) => document.getElementById("chat-catalog-" + id);
  const tr = (zh, en) => chinese() ? zh : en;
  const listLimit = 300;
  let data = null, draft = null, dirty = false, saving = false, loadError = "", status = "", request = 0;

  function resetDraft() {
    draft = {
      disabled: new Set(data.rules.disabled_providers || []),
      hide: (data.rules.hide || []).map((rule) => ({pattern: rule.pattern, provider: rule.provider || ""}))
    };
    dirty = false;
  }
  function changed() { dirty = true; render(); }
  function ruleText(rule) {
    return rule.pattern + (rule.provider ? " @" + rule.provider : "");
  }
  function reasonText(route) {
    switch (route.reason) {
      case "capability": return tr("不支持文本对话", "no text chat");
      case "provider": return tr("后端已移出聊天目录", "backend excluded");
      case "model": return tr("已单独隐藏", "hidden individually");
      case "pattern": return tr("规则 ", "rule ") + ruleText(route.rule || {});
    }
    return tr("可用", "kept");
  }

  function providerPills() {
    return el("div", {class: "pill-row"}, data.providers.map((p) => {
      const pill = togglePill(p.id, !draft.disabled.has(p.id), () => {
        if (draft.disabled.has(p.id)) draft.disabled.delete(p.id);
        else draft.disabled.add(p.id);
        changed();
      });
      pill.disabled = saving;
      pill.setAttribute("aria-label", tr("聊天目录使用 ", "Use in chat catalog: ") + p.id);
      if (!p.available) pill.title = tr("后端当前未就绪", "Backend not ready");
      return pill;
    }));
  }
  function ruleRows() {
    const rows = draft.hide.map((rule, i) => {
      const select = el("select", {"aria-label": tr("规则适用的后端", "Backend for this rule"), disabled: saving,
        onChange: (e) => { rule.provider = e.target.value; changed(); }},
        el("option", {value: "", text: tr("全部后端", "All backends")}),
        data.providers.map((p) => el("option", {value: p.id, text: p.id})));
      select.value = rule.provider;
      return el("div", {class: "chat-rule"},
        el("input", {type: "text", class: "mono", value: rule.pattern, maxlength: "128", disabled: saving,
          placeholder: "*:free", "aria-label": tr("模型名模式", "Model pattern"),
          onChange: (e) => { rule.pattern = e.target.value.trim(); changed(); }}),
        select,
        el("button", {type: "button", class: "btn sm subtle", text: tr("删除", "Remove"), disabled: saving,
          "aria-label": tr("删除规则 ", "Remove rule ") + ruleText(rule),
          onClick: () => { draft.hide.splice(i, 1); changed(); }}));
    });
    return el("div", {class: "chat-rules"}, rows.length ? rows : el("p", {class: "sub", text: tr("没有隐藏规则。", "No hide rules.")}),
      el("button", {type: "button", class: "btn sm", text: tr("+ 添加规则", "+ Add rule"), disabled: saving,
        onClick: () => { draft.hide.push({pattern: "", provider: ""}); render(); }}));
  }
  function previewList(rows, open, title, line) {
    const words = (node("search") ? node("search").value : "").trim().toLowerCase().split(/\s+/).filter(Boolean);
    const shown = rows.filter((row) => words.every((w) => row.id.toLowerCase().includes(w)));
    const items = shown.slice(0, listLimit).map((row) => el("li", null, el("span", {class: "mono", text: row.id}),
      el("small", {class: "catalog-secondary", text: line(row)})));
    const more = shown.length > listLimit ? el("li", {class: "sub", text: tr("还有 " + (shown.length - listLimit) + " 个，请缩小搜索。",
      (shown.length - listLimit) + " more; narrow the search.")}) : null;
    return el("details", {class: "chat-preview", open: open ? "" : null},
      el("summary", {text: title + " (" + shown.length + ")"}),
      el("ul", null, items, more));
  }
  function preview() {
    const listed = data.models.filter((m) => m.listed);
    const hidden = data.models.filter((m) => !m.listed);
    const opened = new Set([...document.querySelectorAll("#chat-catalog-body details[open]")].map((d) => d.dataset.list));
    const searching = node("search") && node("search").value.trim();
    const lists = [
      previewList(hidden, searching || opened.has("hidden"), tr("已隐藏", "Hidden"), (m) =>
        m.routes.filter((r) => r.reason !== "capability").map((r) => r.provider + "：" + reasonText(r)).join(" · ")),
      previewList(listed, searching || opened.has("listed"), tr("已列出", "Listed"), (m) => {
        const others = m.routes.filter((r) => r.provider !== m.provider && !r.reason).map((r) => r.provider);
        const dropped = m.routes.filter((r) => r.reason && r.reason !== "capability").map((r) => r.provider + "：" + reasonText(r));
        return [tr("首选 ", "Primary ") + m.provider, m.strategy,
          others.length ? tr("备选 ", "also ") + others.join(", ") : "", ...dropped].filter(Boolean).join(" · ");
      })
    ];
    lists[0].dataset.list = "hidden";
    lists[1].dataset.list = "listed";
    return lists;
  }

  function render() {
    node("title").textContent = tr("聊天目录", "Chat catalog");
    node("intro").textContent = tr(
      "使用「文本对话」接口的客户端（如 PKM 日常对话）只能选到这里列出的模型，发送时也按同样的规则校验。规则不影响 /v1/models 和其他推理接口。",
      "Clients of the text-chat API (such as PKM daily chat) can only pick and send to the models listed here. Other APIs, /v1/models included, ignore these rules.");
    node("count").textContent = data ? tr("列出 " + data.listed + " · 隐藏 " + data.hidden, data.listed + " listed · " + data.hidden + " hidden") : "";
    const body = node("body");
    if (!data) {
      body.replaceChildren(el("p", {class: "sub", text: loadError || tr("正在读取聊天目录…", "Loading chat catalog…")}));
      return;
    }
    const search = node("search");
    const query = search ? search.value : "";
    const focused = document.activeElement === search;
    const nextSearch = el("input", {type: "search", id: "chat-catalog-search", value: query,
      placeholder: tr("检查某个模型为什么出现或被隐藏", "Check why a model is listed or hidden"),
      "aria-label": tr("搜索聊天目录", "Search the chat catalog"), onInput: () => renderPreviewOnly()});
    body.replaceChildren(
      el("h3", {text: tr("参与聊天目录的后端", "Backends in the chat catalog")}),
      providerPills(),
      el("h3", {text: tr("隐藏规则", "Hide rules")}),
      el("p", {class: "sub", text: tr(
        "* 匹配任意字符，不区分大小写；同时匹配公开模型名和后端模型名。默认隐藏 *:free：免费端点可能记录或用你的输入训练。",
        "* matches any characters, case-insensitive, against both the public and the backend model name. *:free is hidden by default: free endpoints may keep or train on prompts.")}),
      ruleRows(),
      el("p", {class: "sub", text: tr(
        "要只隐藏某个后端上的某个模型（例如同名模型不想走 ollama），填完整模型名，并选那个后端。要整个隐藏，在「模型」里该行的 ⋯ 菜单选「从聊天目录隐藏」。",
        "To hide one backend's copy of a model (for example a shared name you don't want served by ollama), write its full name and pick that backend. To hide a model altogether, use \"Hide from chat\" in its ⋯ menu under Models.")}),
      el("div", {class: "form-actions"},
        el("button", {type: "button", class: "btn primary", text: saving ? tr("正在保存…", "Saving…") : tr("保存规则", "Save rules"),
          disabled: saving || !dirty, onClick: save}),
        dirty ? el("button", {type: "button", class: "btn subtle", text: tr("放弃更改", "Discard"), disabled: saving,
          onClick: () => { resetDraft(); status = ""; render(); }}) : null,
        data.customized && !dirty ? el("button", {type: "button", class: "btn subtle", text: tr("恢复默认规则", "Restore defaults"),
          disabled: saving, onClick: reset}) : null,
        el("span", {class: "sub", role: "status", text: status})),
      el("div", {class: "catalog-search"}, nextSearch),
      el("div", {id: "chat-catalog-preview"}, preview()));
    if (focused) { nextSearch.focus(); nextSearch.setSelectionRange(query.length, query.length); }
  }
  function renderPreviewOnly() {
    const box = document.getElementById("chat-catalog-preview");
    if (box && data) box.replaceChildren(...preview());
  }

  async function load() {
    const seq = ++request;
    try {
      const res = await apiJSON("/api/gateway/chat-catalog");
      if (!res.ok || !Array.isArray(res.data.models)) throw Error(res.data.error || "HTTP " + res.status);
      if (seq !== request) return;
      data = res.data;
      loadError = "";
      if (!dirty) resetDraft();
    } catch (err) {
      if (seq !== request) return;
      loadError = tr("无法读取聊天目录：", "Could not load the chat catalog: ") + err.message;
      if (data) status = loadError;
    }
    render();
  }
  async function write(method, body) {
    saving = true;
    status = tr("正在保存…", "Saving…");
    render();
    try {
      const res = await apiJSON("/api/gateway/chat-catalog/rules", {method, headers: {"Content-Type": "application/json"},
        body: body ? JSON.stringify(body) : undefined});
      if (!res.ok) throw Error(res.data.error || "HTTP " + res.status);
      dirty = false;
      status = tr("已保存。", "Saved.");
      saving = false;
      await load();
    } catch (err) {
      status = tr("保存失败：", "Could not save: ") + err.message;
    } finally { saving = false; render(); }
  }
  function save() {
    const hide = draft.hide.filter((rule) => rule.pattern).map((rule) => rule.provider ? rule : {pattern: rule.pattern});
    return write("PUT", {disabled_providers: [...draft.disabled], hide});
  }
  function reset() { return write("DELETE"); }
  return {load, render};
};
