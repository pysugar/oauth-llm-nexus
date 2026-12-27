(() => {
"use strict";
// What several pages tell about a backend's model: its last seven days in the ledger and its latest
// checkup, with the words for both.
window.createModelFacts = function ({el, apiJSON, state}) {
  const tr = (zh, en) => state.lang === "zh" ? zh : en;
  const FRESH = 60e3;
  const PROTO = {"openai-chat":"OpenAI Chat", "openai-responses":"OpenAI Responses", anthropic:"Anthropic Messages", gemini:"Gemini", embeddings:"Embeddings", rerank:"Rerank"};
  const CAPABILITY = {text:["文字", "Text"], tools:["工具调用", "Tool call"], image:["图片", "Image"], schema:["JSON Schema", "JSON Schema"], custom_tool:["自定义工具", "Custom tool"]};
  const KIND = {chat:"对话", embedding:"向量", rerank:"重排", image:"图像", audio:"语音", video:"视频", moderation:"审核", other:"其他", unknown:"类型待确认"};
  const SAID = {
    "response contains no assistant text":"回复里没有文字",
    "expected a get_weather tool call with Tokyo as the city":"没有按要求调用 get_weather 工具",
    "expected the color of the picture, red":"没有认出图片的颜色（红色）",
    "the reply is not the JSON object the schema asks for":"回复不是 JSON Schema 要求的对象",
    "expected a write_note custom tool call with the text":"没有按要求调用 write_note 自定义工具",
    "stream ended without a completion event":"流式回复没有正常结束",
    "the body of this request was not kept":"这个请求的内容没有保存，不能重放",
    "only part of this request's body was kept, so it cannot be sent again":"这个请求太大，只保存了一部分，不能重放",
    "this request was written for another protocol":"这个请求是按另一种协议写的，不能重放",
    "the test target changed; select the model again":"目标已经变了，请重新选择模型",
    "the selected test or mode does not apply to this model":"这个模型不能这样试"
  };
  const key = (provider, model) => provider + "/" + model;
  let usage = new Map(), checks = new Map(), capabilities = [], loadedAt = 0, loading = null;

  function weekStart() { // the days the Requests page means by "last 7 days"
    const from = new Date();
    from.setHours(0, 0, 0, 0);
    from.setDate(from.getDate() - 6);
    return from.getTime();
  }

  // load reads both again unless that was just done. It resolves to whether there is anything new.
  function load(force) {
    if (!force && Date.now() - loadedAt < FRESH) return Promise.resolve(false);
    loading ||= Promise.all([
      apiJSON("/api/gateway/usage?" + new URLSearchParams({group_by:"target", from:weekStart()})), apiJSON("/api/gateway/model-checks")
    ]).then(([used, checked]) => {
      if (used.ok) usage = new Map(used.data.summary.rows.map(r => [r.key, r]));
      if (checked.ok) {
        capabilities = checked.data.capabilities;
        checks = new Map();
        checked.data.checks.forEach(note);
      }
      if (used.ok && checked.ok) loadedAt = Date.now();
      return true;
    }).finally(() => { loading = null; });
    return loading;
  }

  // note keeps one check result, in place of an older one.
  function note(check) {
    const k = key(check.provider, check.model), rest = (checks.get(k) || []).filter(c => c.protocol !== check.protocol || c.capability !== check.capability);
    checks.set(k, [...rest, check]);
  }

  const capabilityText = id => CAPABILITY[id] ? tr(...CAPABILITY[id]) : id;
  const said = text => state.lang === "zh" && SAID[text] || text;
  const protocolReason = reason => ({
    tools_require_responses: tr("带推理的工具调用改走 Responses", "Tools with reasoning require Responses"),
    chat_fallback: tr("该模型此前拒绝此入口，已通过 Chat 调用", "Previously refused this endpoint and succeeded on Chat"),
    expand_history: tr("网关补全历史消息", "Gateway expands previous messages"),
    web_search: tr("联网搜索适配", "Web search adapter"),
    web_search_not_supported: tr("不支持联网搜索", "Web search unsupported"),
    no_supported_protocol: tr("没有可用的上游协议", "No supported upstream protocol")
  })[reason] || reason;

  function catalogNotice({ upstream_protocol, advertised_protocols }) {
    if (!upstream_protocol || !advertised_protocols?.length || advertised_protocols.includes(upstream_protocol)) return "";
    const names = advertised_protocols.map(id => PROTO[id] || id).join(" / ");
    return tr("上游目录列出 " + names + "，未列出预演入口，请实测。", "The catalog lists " + names + " and omits the planned endpoint. Test this path.");
  }

  // checkTag sums up the checkups of some backend models, [[provider, model], ...]; null when there are none.
  function checkTag(targets) {
    const all = targets.flatMap(([provider, model]) => (checks.get(key(provider, model)) || []).map(c => [provider, c]));
    if (!all.length) return null;
    const bad = all.filter(([, c]) => !c.ok), good = all.length - bad.length;
    const why = bad.map(([provider, c]) => (targets.length > 1 ? provider + " · " : "") + capabilityText(c.capability) + " · " + (PROTO[c.protocol] || c.protocol) + tr("：", ": ") + said(c.error));
    return el("span", {class:"tag " + (!bad.length ? "ok" : good ? "warn" : "err"), text:(!bad.length ? "✓ " : good ? "! " : "✕ ") + good + "/" + all.length,
      title:[tr("协议体检：" + good + " 项通过，" + bad.length + " 项没通过", "Checkup: " + good + " passed, " + bad.length + " failed"), ...why].join("\n")});
  }

  return {
    load, note, said, checkTag, capabilityText, protocolReason, catalogNotice,
    proto:id => PROTO[id] || id,
    kind:id => state.lang === "zh" ? KIND[id] || KIND.unknown : id || "unknown",
    week:(provider, model) => usage.get(key(provider, model)),
    checks:(provider, model) => checks.get(key(provider, model)) || [],
    capabilities:() => capabilities
  };
};
})();
