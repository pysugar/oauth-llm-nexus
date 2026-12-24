(() => {
"use strict";
// The settings of one backend: keys, protocols, switches, reasoning effort and what is added to its requests.
window.createBackendSettings = function ({el, apiJSON, state, showToast, syncAll, copyText}) {
  const tr = (zh, en) => state.lang === "zh" ? zh : en;
  const PROTO_OF = {openai_chat:"openai-chat", openai_responses:"openai-responses", anthropic:"anthropic", gemini:"gemini"};
  const button = (text, onClick, cls = "") => el("button", {type:"button", class:"btn sm " + cls, text, onClick});
  const section = (title, ...body) => el("section", {class:"bs-part"}, el("h3", {text:title}), body);
  const hint = text => el("p", {class:"sub", text});
  const drafts = {}; // what is typed but not saved, by backend and field, kept while the page is drawn again
  let families = null;

  async function patch(p, change, done) {
    const res = await apiJSON("/api/gateway/providers/" + encodeURIComponent(p.id), {method:"PATCH", headers:{"Content-Type":"application/json"}, body:JSON.stringify(change)});
    showToast(res.ok ? done || tr("已保存", "Saved") : res.data.error || "HTTP " + res.status);
    if (res.ok) await syncAll();
    return res.ok;
  }

  function check(p, field, title, extra) {
    return el("label", {class:"rq-check"}, el("input", {type:"checkbox", checked:!!p[field], onChange:async e => {
      e.target.disabled = true;
      if (!await patch(p, {[field]:e.target.checked, ...extra})) { e.target.checked = !!p[field]; e.target.disabled = false; }
    }}), title);
  }

  function choice(p, field, value, options) {
    const node = el("select", {onChange:async () => {
      node.disabled = true;
      if (!await patch(p, {[field]:node.value})) { node.value = value; node.disabled = false; }
    }}, options.map(([v, text]) => el("option", {value:v, text})));
    node.value = value;
    return node;
  }

  function keys(p) {
    if (p.no_key) return section(tr("密钥", "Keys"), hint(tr("这个后端不需要密钥。", "This backend needs no key.")));
    const row = k => el("li", null, el("span", {class:"mono", text:k.masked}),
      el("span", {class:"tag " + (k.healthy ? "ok" : "warn"), title:k.last_error, text:k.healthy ? tr("✓ 可用", "✓ Ready")
        : tr("! 冷却中", "! Cooling") + (k.cooldown_seconds ? " " + Math.ceil(k.cooldown_seconds) + " s" : "")}),
      !k.healthy && k.last_status >= 400 ? el("span", {class:"sub", text:"HTTP " + k.last_status}) : null,
      button(tr("移除", "Remove"), () => {
        if (confirm(tr("移除密钥 " + k.masked + "？", "Remove key " + k.masked + "?"))) patch(p, {remove_api_key:k.masked, refresh:true}, tr("已移除密钥", "Key removed"));
      }, "subtle"));
    const input = el("input", {type:"password", autocomplete:"off", placeholder:tr("粘贴新的 API Key", "Paste another API key"), "aria-label":tr("新的 API Key", "New API key"), value:drafts[p.id] || "", onInput:() => { drafts[p.id] = input.value; }});
    return section(tr("密钥", "Keys"), el("ul", {class:"bs-keys"}, (p.key_statuses || []).map(row)),
      el("form", {class:"bs-line", onSubmit:async e => {
        e.preventDefault();
        const value = input.value.trim();
        if (!value) return;
        delete drafts[p.id];
        if (!await patch(p, {add_api_key:value, refresh:true}, tr("已添加密钥", "Key added"))) drafts[p.id] = value;
      }}, input, el("button", {type:"submit", class:"btn", text:tr("添加", "Add")})),
      p.key_count > 1 ? el("label", {class:"bs-line"}, tr("多把密钥怎么用", "How to use several keys"),
        choice(p, "key_strategy", p.key_strategy === "round-robin" ? "round-robin" : "sticky",
          [["sticky", tr("固定用一把，出错再换", "Stay on one until it fails")], ["round-robin", tr("轮流使用", "Take turns")]])) : null);
  }

  function protocols(p) {
    const ends = Object.entries(p.endpoints || {}).filter(([, url]) => url), offered = ends.map(([k]) => PROTO_OF[k]).filter(Boolean);
    return section(tr("协议", "Protocols"),
      el("dl", {class:"rq-facts"}, ends.map(([k, url]) => [el("dt", {text:PROTO_OF[k] || k}), el("dd", null,
        el("button", {type:"button", class:"bs-url mono", title:tr("点击复制", "Click to copy"), text:url, onClick:() => copyText(url)}))])),
      offered.length > 1 ? el("label", {class:"bs-line"}, tr("需要转换时优先用", "Preferred when translating"),
        choice(p, "prefer", offered.includes(p.prefer) ? p.prefer : offered[0], offered.map(id => [id, id]))) : null);
  }

  // The OpenAI families' default effort belongs to the OpenAI backend.
  function effort() {
    const box = el("div", {class:"bs-line"});
    const draw = () => box.replaceChildren(...families.map(f => {
      const node = el("select", {onChange:async () => {
        node.disabled = true;
        const res = await apiJSON("/api/gateway/reasoning-defaults/" + encodeURIComponent(f.family), {method:"PUT", headers:{"Content-Type":"application/json"}, body:JSON.stringify({effort:node.value})});
        if (res.ok) f.effort = res.data.effort;
        showToast(res.ok ? tr("已保存", "Saved") : res.data.error || "HTTP " + res.status);
        node.value = f.effort;
        node.disabled = false;
      }}, f.options.map(v => el("option", {value:v, text:v === "upstream" ? tr("上游默认", "Upstream default") : v})));
      node.value = f.effort;
      return el("label", null, f.family[0].toUpperCase() + f.family.slice(1), node);
    }));
    if (families) draw();
    else apiJSON("/api/gateway/reasoning-defaults").then(res => {
      if (!res.ok) { box.textContent = res.data.error || "HTTP " + res.status; return; }
      families = res.data.families || [];
      draw();
    });
    return section(tr("默认推理强度", "Default reasoning effort"), box, hint(tr("客户端没有指定强度时才用。", "Used when the client names no effort.")));
  }

  // A JSON object edited as text; an empty box clears it.
  function json(p, field, title, help, example) {
    const saved = Object.keys(p[field] || {}).length ? JSON.stringify(p[field], null, 2) : "", id = p.id + "/" + field;
    const status = el("span", {class:"warn-text", role:"status"});
    const save = button(tr("保存", "Save"), async () => {
      let value = {};
      try { if (area.value.trim()) value = JSON.parse(area.value); } catch (e) { status.textContent = tr("不是有效的 JSON：", "Not valid JSON: ") + e.message; return; }
      if (!value || typeof value !== "object" || Array.isArray(value)) { status.textContent = tr("要写成 {…} 这样的对象。", "Write an object: {…}."); return; }
      const draft = drafts[id];
      delete drafts[id];
      if (!await patch(p, {[field]:value})) drafts[id] = draft;
    });
    const area = el("textarea", {class:"mono", rows:"3", spellcheck:"false", placeholder:example, "aria-label":title, onInput:() => {
      if (area.value === saved) delete drafts[id]; else drafts[id] = area.value;
      save.hidden = area.value === saved;
      status.textContent = "";
    }});
    area.value = drafts[id] ?? saved;
    save.hidden = area.value === saved;
    return section(title, hint(help), area, el("div", {class:"bs-line"}, save, status));
  }

  return p => el("div", {class:"bs"}, keys(p), protocols(p),
    section(tr("开关", "Switches"), check(p, "enabled", tr("启用这个后端", "Use this backend")),
      p.id === "openrouter" || p.free_only ? check(p, "free_only", tr("只列免费模型", "List free models only"), {refresh:true}) : null,
      check(p, "include_non_chat", tr("客户端的模型列表包含非对话模型", "Show clients its non-chat models too"), {refresh:true})),
    p.preset === "openai" || p.id === "openai" ? effort() : null,
    json(p, "extra_body", tr("附加请求字段", "Extra request fields"), tr("加进发给这个后端的每个请求；请求里已有的字段不变。", "Added to every request to this backend; fields the request already has stay."), '{"provider": {"sort": "price"}}'),
    json(p, "system_prompts", tr("附加系统提示词", "Extra system prompts"), tr("按模型名匹配，* 代表任意字符。", "By model name; * stands for any characters."), '{"glm-*": "Answer in Chinese."}'));
};
})();
