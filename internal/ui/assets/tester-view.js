(() => {
"use strict";
// The Try page compares models or client protocols. Only the separate checkup saves capability verdicts.
// Every run calls the real backend, so nothing here starts without a click.
window.createTesterView = function ({el, apiJSON, state, showToast, setView, copyText, formatUSD, parts, facts}) {
  const $ = id => document.getElementById(id);
  const tr = (zh, en) => state.lang === "zh" ? zh : en;
  const {tokens, seconds, conversionText, put, button, tag} = parts;
  const PROTOCOLS = ["openai-chat", "openai-responses", "anthropic", "gemini"];
  const EFFORTS = ["none", "minimal", "low", "medium", "high", "xhigh", "max"];
  const MAX_IMAGE = 10 << 20;
  // Full checkups stop early on these errors to avoid repeating failing probes.
  const HOPELESS = [401, 402, 403, 404, 410, 429];
  const message = {prompt:"", system:"", effort:"", tool:"", image:"", imageName:"", stream:true};
  let slots = [slot()], replay = null, checkup = null, showCheckup = false;

  // A slot is a model to try. Each run holds the answer for one client protocol.
  function slot(model = "", provider = "", protocol = "") {
    return {model, provider, protocol, plan:null, planError:"", asked:0, running:null, runs:[]};
  }
  const nameOf = id => state.providers.find(p => p.id === id)?.display_name || id;
  // A pinned backend is called with its own model name when it lists the name given.
  const native = s => !!s.provider && !!state.providers.find(p => p.id === s.provider)?.model_entries?.some(m => m.id === s.model);
  const isChat = s => !s.plan || PROTOCOLS.includes(s.plan.test_profiles[0]);
  const busy = () => slots.some(s => s.running) || !!checkup?.now;
  function compareProtocols() {
    if (replay || slots.length !== 1) return [];
    const profiles = slots[0].plan?.test_profiles || [];
    // Only the OpenAI formats can declare a custom (free-form) tool as such.
    return PROTOCOLS.filter(p => profiles.includes(p) && (message.tool !== "custom" || p.startsWith("openai-")));
  }

  // ---- the model to call

  async function plan(s) {
    if (!slots.includes(s) || s.running) return;
    const asked = ++s.asked;
    s.plan = null;
    s.planError = "";
    drawActions();
    drawCheckup();
    if (s.model) {
      const query = new URLSearchParams({model:s.model, provider:s.provider});
      if (native(s)) query.set("native", "true");
      try {
        const res = await apiJSON("/api/gateway/test/plan?" + query);
        if (asked !== s.asked || !slots.includes(s)) return;
        if (res.ok && Array.isArray(res.data?.test_profiles)) s.plan = res.data;
        else s.planError = res.data?.error || "HTTP " + res.status;
      } catch (e) {
        if (asked !== s.asked || !slots.includes(s)) return;
        s.planError = tr("无法读取模型去向，请刷新。", "Could not resolve this model. Refresh to retry.");
      }
      if (s.plan && s.protocol && !s.plan.test_profiles.includes(s.protocol)) s.protocol = "";
    }
    drawSlots();
    drawCheckup();
  }

  function planText(s) {
    if (!s.model) return tr("选一个模型", "Choose a model");
    if (s.planError) return "✕ " + s.planError;
    if (!s.plan) return tr("正在查去向…", "Finding its backend…");
    if (!s.plan.test_profiles.length) return tr("这类模型不能在这里试：", "This kind of model cannot be tried here: ") + facts.kind(s.plan.kind);
    return "→ " + nameOf(s.plan.provider) + " · " + s.plan.upstream_model + (isChat(s) ? "" : " · " + facts.kind(s.plan.kind) + tr("（用固定样例）", " (uses a fixed sample)"));
  }

  // ---- running

  function call(payload, signal) {
    return apiJSON("/api/gateway/test", {method:"POST", headers:{"Content-Type":"application/json"}, signal, body:JSON.stringify(payload)});
  }

  function body(s) {
    if (replay) return {replay:replay.id};
    if (!isChat(s)) return {};
    const {prompt, system, effort, tool, image, stream} = message;
    return {prompt, system, effort, tool, image, stream};
  }

  async function run(compare = false) {
    const protocols = compare ? compareProtocols() : null;
    if (busy() || slots.some(s => !s.plan?.test_profiles.length) || (compare && protocols.length < 2)) return;
    await Promise.all(slots.map(async s => {
      const stop = s.running = new AbortController();
      const target = {model:s.model, provider:s.provider, native:native(s),
        expected_provider:s.plan.provider, expected_model:s.plan.upstream_model};
      const sample = body(s);
      const runs = s.runs = (protocols || [s.protocol || s.plan.test_profiles[0]]).map(protocol => ({
        model:s.model, protocol, plan:s.plan, tool:sample.tool, stream:sample.stream, state:"waiting"
      }));
      // Snapshot one input and target. Send comparisons serially so a foreground client
      // can share the backend and Stop can prevent the remaining requests.
      try {
        for (const item of runs) {
          if (stop.signal.aborted) break;
          item.state = "running";
          drawActions(); drawResults(); drawCheckup();
          try {
            const res = await call({...target, ...sample, protocol:item.protocol}, stop.signal);
            item.result = {...res.data, ok:res.ok && !!res.data.ok, error:res.data.error || (res.ok ? "" : "HTTP " + res.status)};
            item.state = "done";
            // A protocol-specific 403/404 does not rule out the other endpoints.
            if (res.data.code === "test_target_changed" || [401, 402, 429].includes(res.data.status_code || res.status)) break;
          } catch (e) {
            if (stop.signal.aborted || e.name === "AbortError") { item.state = "stopped"; break; }
            item.state = "done";
            item.result = {ok:false, error:e.message};
            break;
          }
        }
      } finally {
        runs.forEach(r => { if (r.state === "waiting") r.state = "skipped"; });
        s.running = null;
        drawActions(); drawResults(); drawCheckup();
        if (slots.includes(s) && runs.some(r => r.result?.code === "test_target_changed")) plan(s);
      }
    }));
  }
  function stopAll() {
    slots.forEach(s => s.running?.abort());
    if (checkup?.now) checkup.stop.abort();
  }

  function pickImage(file) {
    if (!file) return;
    if (file.size > MAX_IMAGE) { showToast(tr("图片不能超过 10 MB", "The image must be 10 MB or less")); return; }
    const reader = new FileReader();
    reader.onload = () => { message.image = reader.result; message.imageName = file.name; drawMessage(); };
    reader.readAsDataURL(file);
  }

  // ---- drawing the form

  function field(label, node, cls = "") { return el("label", {class:"field " + cls}, el("span", {text:label}), node); }
  function select(value, options, onChange) {
    const node = el("select", {onChange:e => onChange(e.target.value)}, options.map(([v, text, disabled]) => el("option", {value:v, text, disabled})));
    node.value = value;
    return node;
  }

  function drawSlots() {
    const box = $("testerSlots");
    const typing = box.contains(document.activeElement) && document.activeElement.dataset.slot;
    const card = (s, i) => {
      let timer;
      const input = el("input", {type:"text", class:"mono", list:"allModelOptions", value:s.model, "data-slot":String(i), autocomplete:"off", spellcheck:"false", placeholder:tr("模型名或别名", "Model or alias"), onInput:e => {
        s.model = e.target.value.trim();
        s.plan = null; s.planError = ""; s.asked++; s.runs = [];
        drawActions(); drawResults(); drawCheckup();
        const note = e.target.closest(".try-slot").querySelector(".try-plan");
        note.textContent = planText(s);
        clearTimeout(timer);
        timer = setTimeout(() => plan(s), 300);
      }});
      const profiles = s.plan?.test_profiles || PROTOCOLS;
      return el("div", {class:"try-slot"},
        field(slots.length > 1 ? tr("模型 ", "Model ") + "AB"[i] : tr("模型", "Model"), input, "grow"),
        field(tr("后端", "Backend"), select(s.provider, [["", tr("按路由选", "As routed")], ...state.providers.map(p => [p.id, nameOf(p.id) + (p.available ? "" : tr("（不可用）", " (not ready)"))])], v => { s.provider = v; s.runs = []; plan(s); drawResults(); })),
        replay || !profiles.length ? null : field(tr("客户端协议", "Client protocol"), select(s.protocol || profiles[0] || "", profiles.map(id => [id, facts.proto(id)]), v => { s.protocol = v; })),
        slots.length > 1 ? button("✕", () => { s.running?.abort(); slots.splice(i, 1); drawForm(); drawResults(); drawCheckup(); }, "subtle") : null,
        el("p", {class:"try-plan" + (s.planError ? " warn-text" : " sub"), text:planText(s)}));
    };
    put(box, slots.map(card));
    if (typing) { const input = box.querySelector('[data-slot="' + typing + '"]'); if (input) { input.focus(); input.setSelectionRange(input.value.length, input.value.length); } }
    drawActions();
  }

  function drawActions() {
    const ready = slots.every(s => s.plan?.test_profiles.length);
    const count = compareProtocols().length;
    const checking = !!checkup?.now;
    $("testerInputs").disabled = busy();
    if (slots.some(s => s.running)) {
      put($("testerActions"), button(tr("停止", "Stop"), stopAll, "warn"),
        el("span", {class:"sub", text:tr("停止后不再发送剩余请求。", "Stopping skips remaining requests.")}));
      return;
    }
    if (checking) {
      put($("testerActions"), button(tr("停止体检", "Stop checkup"), stopAll, "warn"));
      return;
    }
    put($("testerActions"),
      el("button", {type:"button", class:"btn primary", disabled:!ready, text:replay ? tr("重放", "Send again") : slots.length > 1 ? tr("发给两个模型", "Send to both") : tr("发送", "Send"), onClick:() => run()}),
      count > 1 ? el("button", {type:"button", class:"btn try-protocols", id:"testChatProtocols", onClick:() => run(true),
        title:tr("同一模型和消息，按协议依次发送", "Send this message to the same model through each protocol in turn"),
        text:count === 4 ? tr("测四种协议（4 次请求）", "Test all 4 protocols (4 requests)") :
          tr("对比协议（" + count + " 次请求）", "Compare protocols (" + count + " requests)")}) : null,
      slots.length < 2 ? button(tr("＋ 对比另一个模型", "+ Compare another model"), () => {
        slots[0].runs = [];
        slots.push(slot(slots[0].model)); plan(slots[1]); drawForm(); drawResults();
      }, "subtle") : null,
      count && message.tool === "custom" ? el("span", {class:"sub", text:tr("自定义工具仅对比 Chat 和 Responses。", "Custom tools compare Chat and Responses only.")}) : null,
      el("span", {class:"sub", text:tr("会真的调用后端，按用量计费。", "This calls the real backend and is billed as usual.")}));
  }

  function drawMessage() {
    if (replay) {
      put($("testerMessage"), el("div", {class:"rn-notice"}, el("span", {text:tr("重放请求 " + replay.id + "：原内容、原协议（" + facts.proto(replay.protocol) + "）不变，只换模型。", "Sending request " + replay.id + " again: same content and protocol (" + facts.proto(replay.protocol) + "), only the model changes.")}), " ",
        button(tr("改为自己写消息", "Write a message instead"), () => { replay = null; slots.forEach(s => { s.protocol = ""; }); drawForm(); }, "subtle")));
      return;
    }
    const file = el("input", {type:"file", accept:"image/*", hidden:true, onChange:e => pickImage(e.target.files[0])});
    const prompt = el("textarea", {rows:"3", placeholder:tr("写一条消息。留空则发：Reply briefly with OK.", "Write a message. Empty sends: Reply briefly with OK."), onInput:e => { message.prompt = e.target.value; },
      onKeydown:e => { if (e.key === "Enter" && (e.metaKey || e.ctrlKey) && !e.isComposing) { e.preventDefault(); run(); } }});
    prompt.value = message.prompt;
    const system = el("textarea", {rows:"2", onInput:e => { message.system = e.target.value; }});
    system.value = message.system;
    put($("testerMessage"), field(tr("消息", "Message"), prompt, "grow"),
      el("details", {class:"try-more", open:message.system ? "" : null}, el("summary", {text:tr("系统提示词", "System prompt")}), system),
      el("div", {class:"bs-line"},
        field(tr("推理强度", "Reasoning effort"), select(message.effort, [["", tr("不指定", "Not set")], ...EFFORTS.map(v => [v, v])], v => { message.effort = v; })),
        field(tr("带一个工具", "Offer a tool"), select(message.tool, [["", tr("不带", "None")], ["function", tr("函数 get_weather", "Function get_weather")], ["custom", tr("自定义工具 write_note", "Custom tool write_note")]], v => { message.tool = v; drawActions(); })),
        field(tr("图片", "Image"), message.image ? el("span", {class:"try-image"}, el("img", {src:message.image, alt:message.imageName}), button(tr("移除", "Remove"), e => { e.preventDefault(); message.image = ""; drawMessage(); }, "subtle"))
          : el("span", null, file, button(tr("选图片…", "Choose…"), () => file.click()))),
        el("label", {class:"rq-check"}, el("input", {type:"checkbox", checked:message.stream, onChange:e => { message.stream = e.target.checked; }}), tr("流式", "Stream"))));
  }

  function drawForm() { drawSlots(); drawMessage(); }

  // ---- results

  function curl(res) {
    if (!res.path || !res.request_payload) return "";
    try { JSON.parse(res.request_payload); } catch (_) { return ""; } // cut short, so it would not run
    const auth = {anthropic:'-H "x-api-key: $NEXUS_API_KEY" -H "anthropic-version: 2023-06-01"', gemini:'-H "x-goog-api-key: $NEXUS_API_KEY"'}[res.protocol] || '-H "Authorization: Bearer $NEXUS_API_KEY"';
    return "curl -s " + JSON.stringify(window.location.origin + res.path) + " \\\n  " + auth + ' -H "Content-Type: application/json"' +
      (res.requested_provider ? ' -H "X-Nexus-Provider: ' + res.requested_provider + '"' : "") + " \\\n  -d '" + res.request_payload.replace(/'/g, "'\\''") + "'";
  }

  function resultCard(s, i, comparing) {
    const title = el("h2", null, comparing ? facts.proto(s.protocol) : [slots.length > 1 ? "AB"[i] + " · " : "", el("span", {class:"mono", text:s.model})]);
    const res = s.result;
    if (!res) {
      const label = {waiting:tr("待发送", "Queued"), running:tr("正在等回复…", "Waiting for the reply…"),
        stopped:tr("已停止", "Stopped"), skipped:tr("未发送", "Not sent")}[s.state];
      return el("section", {class:"card panel try-result"}, title, el("p", {class:"sub", text:label}));
    }
    const route = res.route === "passthrough" ? tr("原生", "Native") : res.route?.startsWith("translated:")
      ? tr("转为 ", "To ") + facts.proto(res.route.slice("translated:".length)) : null;
    const req = res.request, changes = (res.conversion || []).filter(c => c.action !== "added"), command = curl(res);
    const stat = (label, value) => el("div", null, el("dt", {text:label}), el("dd", {text:value}));
    return el("section", {class:"card panel try-result"},
      el("div", {class:"ov-head"}, title, res.ok ? tag("ok", "✓ " + res.status_code) : tag("err", "✕ " + (res.status_code || tr("未完成", "Incomplete")))),
      res.provider ? el("p", {class:"sub", text:[nameOf(res.provider), res.upstream_model, comparing ? null : facts.proto(res.protocol), route].filter(Boolean).join(" · ")}) : null,
      req ? el("dl", {class:"try-stats"}, stat(tr("首字", "First token"), req.ttft_ms ? seconds(req.ttft_ms) : "—"), stat(tr("总耗时", "Total"), seconds(res.duration_ms)),
        stat(tr("输入", "Input"), tokens(req.input_tokens)), stat(tr("输出", "Output"), tokens(req.output_tokens) + (req.reasoning ? tr("（推理 ", " (reasoning ") + tokens(req.reasoning) + tr("）", ")") : "")),
        stat(tr("花费", "Cost"), req.cost_usd == null ? tr("没有价格", "no price") : formatUSD(req.cost_usd))) : null,
      res.error ? el("div", {class:"rq-said"}, el("p", {text:facts.said(res.error)})) : null,
      res.text ? el("div", {class:"try-text", text:res.text}) : null,
      s.tool && res.ok && !res.tool_calls?.length ? el("p", {class:"warn-text", text:tr("模型未调用提供的工具。", "The model did not request the offered tool.")}) : null,
      (res.tool_calls || []).map(c => el("div", {class:"try-call"}, tag("accent", tr("调用工具 ", "Called ") + c.name), el("code", {text:c.args}))),
      changes.length ? el("ul", {class:"rq-changes"}, changes.map(c => el("li", null, tag(c.action === "dropped" ? "err" : "warn", c.action === "dropped" ? tr("✕ 丢掉", "✕ Dropped") : tr("! 改写", "! Rewrote")), el("code", {text:c.field + (c.value ? " = " + c.value : "")}), el("span", {text:conversionText(c.reason)}))))
        : res.ok && isChat(s) ? el("p", {class:"sub", text:tr("协议转换没有丢掉或改写内容。", "Translation dropped and rewrote nothing.")}) : null,
      !res.ok || !isChat(s) ? raw(res.snippet) : null,
      el("div", {class:"form-actions"}, req?.request_id ? button(tr("看请求详情", "Request details"), () => setView("requests?" + new URLSearchParams({id:req.request_id, tests:"1"}))) : null,
        command ? button(tr("复制 curl", "Copy curl"), () => copyText(command)) : null));
  }
  const raw = text => text ? el("details", null, el("summary", {text:tr("原始回复", "Raw reply")}), el("pre", {class:"code-block", text})) : null;

  function drawResults() {
    const box = $("testerResults"), runs = slots[0].runs;
    const comparing = runs.length > 1;
    const cards = slots.flatMap((s, i) => s.runs.map(item => resultCard(item, i, comparing)));
    let summary;
    if (comparing) {
      const completed = runs.filter(r => r.state === "done").length;
      const passed = runs.filter(r => r.result?.ok).length;
      const called = runs.filter(r => r.result?.ok && r.result.tool_calls?.length).length;
      const mode = runs[0].stream ? tr("流式", "Streaming") : tr("非流式", "Non-streaming");
      summary = el("div", {class:"try-summary", role:"status"},
        el("strong", {text:runs[0].model}), tag("accent", mode),
        el("span", {text:tr("已完成 " + completed + "/" + runs.length + " · " + passed + " 成功", completed + "/" + runs.length + " completed · " + passed + " passed")}),
        runs[0].tool ? el("span", {class:called < passed ? "warn-text" : "sub", text:tr(called + " 项返回工具调用", called + " with tool calls")}) : null);
    }
    put(box, summary, cards.length ? el("div", {class:"try-results" + (cards.length > 1 ? " two" : "")}, cards) : null);
  }

  // ---- checkup

  // jobs lists the requests of a checkup of s: every capability through every protocol that can ask for it.
  const jobs = s => facts.capabilities().flatMap(c => c.protocols.filter(p => s.plan.test_profiles.includes(p)).map(protocol => ({check:c.id, protocol})));

  async function runCheckup(s, list) {
    if (busy() || !s.plan || !list.length) return;
    const mine = checkup = {provider:s.plan.provider, model:s.plan.upstream_model, total:list.length, done:0, now:list[0], stop:new AbortController(), note:""};
    drawActions(); drawCheckup();
    for (const job of list) {
      if (mine.stop.signal.aborted) break;
      mine.now = job;
      drawCheckup();
      let res;
      try {
        res = await call({model:mine.model, provider:mine.provider, native:true, ...job}, mine.stop.signal);
      } catch (e) {
        mine.note = e.name === "AbortError" ? tr("已停止，做完的结果已保存。", "Stopped; finished results are kept.") : e.message;
        break;
      }
      const out = res.data;
      if (!out.status_code) { mine.note = out.error || "HTTP " + res.status; break; }
      if (!res.ok) { mine.note = facts.said(out.error); break; }
      mine.done++;
      facts.note({provider:mine.provider, model:mine.model, protocol:job.protocol, capability:job.check, ok:out.ok, status:out.status_code, error:out.error || "",
        converted:(out.conversion || []).some(c => c.action !== "added"), duration_ms:out.duration_ms, request_id:out.request?.request_id, checked_at:Date.now()});
      if (HOPELESS.includes(out.status_code) && mine.done < list.length) {
        mine.note = tr("后端返回 " + out.status_code + "，已暂停体检，余下 " + (list.length - mine.done) + " 项未发送。", "Stopped after HTTP " + out.status_code + ". Skipped " + (list.length - mine.done) + " remaining checks.");
        break;
      }
    }
    mine.now = null;
    if (checkup === mine) { drawActions(); drawCheckup(); }
  }

  function drawCheckup() {
    const box = $("testerCheckup"), open = box.querySelector("details")?.open;
    const ready = slots.filter(s => s.plan && isChat(s));
    if (!ready.length || !facts.capabilities().length) { box.hidden = true; box.replaceChildren(); return; }
    box.hidden = false;
    const running = checkup?.now;
    const one = s => {
      const {provider, upstream_model:model} = s.plan, results = facts.checks(provider, model), all = jobs(s), mine = checkup?.provider === provider && checkup.model === model;
      const find = (capability, protocol) => results.find(c => c.capability === capability && c.protocol === protocol);
      const failed = all.filter(j => find(j.check, j.protocol)?.ok === false), last = Math.max(0, ...results.map(c => c.checked_at));
      const cell = (c, protocol) => {
        const job = {check:c.id, protocol}, r = find(c.id, protocol);
        if (!all.some(j => j.check === c.id && j.protocol === protocol)) return el("td", {class:"sub", text:tr("不适用", "n/a")});
        if (mine && running?.check === c.id && running.protocol === protocol) return el("td", {class:"sub", text:tr("进行中…", "Running…")});
        const again = button(r ? tr("重做", "Again") : tr("做这项", "Check"), () => runCheckup(s, [job]), "subtle");
        again.disabled = busy();
        if (!r) return el("td", null, again);
        return el("td", null, r.request_id ? el("button", {type:"button", class:"tag " + (r.ok ? "ok" : "err"), title:tr("看这次请求", "Open this request"), text:(r.ok ? "✓ " : "✕ ") + seconds(r.duration_ms), onClick:() => setView("requests?" + new URLSearchParams({id:r.request_id, tests:"1"}))})
          : tag(r.ok ? "ok" : "err", (r.ok ? "✓ " : "✕ ") + seconds(r.duration_ms)), r.converted ? el("span", {class:"sub", text:tr(" 有改写", " rewritten")}) : null, again, r.ok ? null : el("small", {class:"warn-text", text:facts.said(r.error)}));
      };
      const start = (text, list, cls) => { const b = button(text, () => runCheckup(s, list), cls); b.disabled = busy(); return b; };
      return el("div", {class:"try-checkup"},
        el("div", {class:"ov-head"}, el("h3", null, nameOf(provider) + " · ", el("span", {class:"mono", text:model}), " ", facts.checkTag([[provider, model]])),
          el("div", {class:"bs-line"}, last ? el("span", {class:"sub", text:tr("上次 ", "Last ") + new Date(last).toLocaleString(state.lang === "zh" ? "zh-CN" : "en-GB", {hour12:false})}) : null,
            mine && running ? [el("span", {class:"sub", role:"status", text:(checkup.done + 1) + " / " + checkup.total}), button(tr("停止", "Stop"), () => checkup.stop.abort(), "warn")]
              : [failed.length && failed.length < all.length ? start(tr("重做没通过的（" + failed.length + " 次请求）", "Redo the failed ones (" + failed.length + " requests)"), failed) : null,
                start(tr("全套体检（" + all.length + " 次请求）", "Full checkup (" + all.length + " requests)"), all, "primary")])),
        mine && checkup.note ? el("p", {class:"warn-text", role:"status", text:checkup.note}) : null,
        el("div", {class:"rq-scroll"}, el("table", {class:"rq-table try-matrix"}, el("thead", null, el("tr", null, el("th"), PROTOCOLS.map(p => el("th", {text:facts.proto(p)})))),
          el("tbody", null, facts.capabilities().map(c => el("tr", null, el("th", {scope:"row", text:facts.capabilityText(c.id)}), PROTOCOLS.map(p => cell(c, p))))))));
    };
    const seen = new Set(), models = ready.filter(s => { const k = s.plan.provider + "/" + s.plan.upstream_model; return !seen.has(k) && seen.add(k); });
    put(box, el("details", {open:open || running ? "" : null}, el("summary", null, el("h2", {text:tr("协议体检", "Protocol checkup")}), " ",
        el("span", {class:"sub", text:tr("用固定样例检查文字、工具、图片和结构化输出。结果保存到模型页和路由页，按用量计费。", "Fixed samples test text, tools, images and structured output. Results appear on Models and Routing. Usage is billed.")})),
      models.map(one)));
    if (showCheckup) { showCheckup = false; box.firstChild.open = true; box.scrollIntoView({block:"start"}); }
  }

  // ---- entry points

  // open shows the page for a model, {model, provider, checkup, replay, protocol}, without sending anything.
  function open(to) {
    stopAll();
    replay = to.replay ? {id:to.replay, protocol:to.protocol} : null;
    slots = [slot(to.model, to.provider, to.protocol)];
    showCheckup = !!to.checkup;
    setView("tester");
  }

  function enter() {
    render();
    facts.load().then(() => { suggest(); drawCheckup(); });
    slots.forEach(s => { if (!s.plan && !s.running) plan(s); });
  }
  // suggest fills in the chat model used most in the last week when none was chosen yet.
  function suggest() {
    if (state.view !== "tester" || slots[0].model || document.activeElement?.dataset?.slot) return;
    const requests = (p, m) => facts.week(p.id, m.id)?.requests || 0;
    const [best] = state.providers.filter(p => p.available).flatMap(p => (p.model_entries || []).filter(m => m.test_profiles?.includes("openai-chat")).map(m => [m.id, requests(p, m)])).sort((a, b) => b[1] - a[1]);
    if (best) { slots[0].model = best[0]; plan(slots[0]); }
  }

  function render() {
    if (state.view !== "tester") return;
    $("testerTitle").textContent = tr("试用模型", "Try a model");
    drawForm(); drawResults(); drawCheckup();
  }
  // The backends or routes changed: what a name leads to may have too.
  function refresh() { suggest(); if (state.view === "tester") slots.forEach(s => { if (!s.running) plan(s); }); else slots.forEach(s => { s.plan = null; }); }

  return {open, enter, render, refresh, stopAll};
};
})();
