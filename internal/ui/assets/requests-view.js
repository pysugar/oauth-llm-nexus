(() => {
"use strict";
// The Requests view: one set of filters over a chart, a breakdown, the list and a request's detail.
// The filters and the open request live in the address, so a view of it can be linked and reloaded.
window.createRequestsView = function ({el, apiJSON, state, t, showToast, setView, viewHash, copyText, prettyJSON, formatUSD, formatCompactNum, openTester}) {
  const $ = id => document.getElementById(id);
  const tr = (zh, en) => state.lang === "zh" ? zh : en;
  const HOUR = 3600e3, PAGE = 50;
  const KEYS = ["range", "from", "to", "status", "model", "upstream", "provider", "caller", "q", "converted", "tests", "group", "id"];
  const DIMENSIONS = {model:["模型","Model"], provider:["后端","Backend"], caller:["密钥","Client key"], key:["上游密钥","Upstream key"], status:["状态码","Status"], time:["时间","Time"]};
  const PROTO = {"openai-chat":"OpenAI Chat","openai-responses":"OpenAI Responses",anthropic:"Anthropic Messages",gemini:"Gemini"};

  let params = new URLSearchParams();
  let data = null;      // {rows, more, facets, series, unit, groups}
  let shown = null;     // the filters data was loaded with
  let detail = null, detailID = "", logging = null, returnFocus = null;
  let revision = 0, detailRevision = 0;

  const get = key => params.get(key) || "";
  const num = v => Number(v || 0);
  const tokens = v => num(v) >= 1e6 ? (v / 1e6).toFixed(1) + "M" : num(v) >= 1000 ? (v / 1000).toFixed(1) + "k" : String(num(v));
  const seconds = ms => num(ms) >= 100e3 ? Math.round(ms / 1000) + " s" : num(ms) >= 1000 ? (ms / 1000).toFixed(1) + " s" : Math.round(num(ms)) + " ms";
  const two = n => String(n).padStart(2, "0");
  const dayText = d => (d.getMonth() + 1) + "/" + d.getDate();
  const clock = (d, sec) => two(d.getHours()) + ":" + two(d.getMinutes()) + (sec ? ":" + two(d.getSeconds()) : "");
  const when = ms => { const d = new Date(ms); return (d.toDateString() === new Date().toDateString() ? "" : dayText(d) + " ") + clock(d, true); };
  const put = (box, ...children) => box.replaceChildren(...children.flat(Infinity).filter(Boolean));
  const button = (text, onClick, cls = "") => el("button", {type:"button", class:"btn sm " + cls, text, onClick});
  const tag = (cls, text, title) => el("span", {class:"tag " + cls, text, title});

  const STATUS = {
    400:["请求无效","Bad request"], 401:["密钥无效","Unauthorized"], 402:["需要付费","Payment required"], 403:["被拒绝","Forbidden"], 404:["不存在","Not found"],
    408:["超时","Timeout"], 410:["已下线","Gone"], 413:["内容过大","Too large"], 422:["不能处理","Unprocessable"], 429:["限流","Rate limited"], 499:["客户端取消","Client left"],
    500:["上游内部错误","Server error"], 502:["上游错误","Bad upstream reply"], 503:["不可用","Unavailable"], 504:["上游超时","Upstream timeout"], 529:["上游过载","Overloaded"]
  };
  const statusText = s => s + (STATUS[s] ? " " + tr(...STATUS[s]) : "");
  const failed = r => r.status >= 400 || !!r.error;
  function statusTag(r) {
    if (r.status >= 400) return tag("err", "✕ " + r.status, statusText(r.status));
    if (r.error) return tag("err", "✕ " + tr("中断", "Broke off"), tr("开始回复之后出错", "Failed after the reply had begun"));
    return tag("ok", "✓ " + r.status);
  }

  // ---- address and time range

  function range() {
    if (get("from")) return {from:num(get("from")), to:num(get("to"))};
    const start = new Date(), days = {"7d":7, "30d":30}[get("range")];
    if (days) {
      start.setHours(0, 0, 0, 0);
      start.setDate(start.getDate() - days + 1);
    } else {
      start.setMinutes(0, 0, 0);
      start.setTime(start.getTime() - 23 * HOUR);
    }
    return {from:start.getTime(), to:0};
  }

  const filters = () => { const p = new URLSearchParams(params); p.delete("id"); return p.toString(); };

  function change(next, keepDetail) {
    for (const [key, value] of Object.entries(next)) value ? params.set(key, value) : params.delete(key);
    if (!keepDetail) params.delete("id");
    if (window.location.hash !== viewHash()) window.location.hash = viewHash();
    render();
  }

  function open(query) {
    const from = new URLSearchParams(query);
    params = new URLSearchParams();
    for (const key of KEYS) if (from.get(key)) params.set(key, from.get(key));
  }

  // render brings the page in line with the address; only what changed is loaded again.
  function render() {
    if (get("id") !== detailID) loadDetail();
    if (data && shown === filters()) { draw(); return; }
    load();
  }

  // ---- loading

  async function load() {
    const mine = ++revision, wanted = filters(), span = range();
    const query = new URLSearchParams({from:span.from});
    if (span.to) query.set("to", span.to);
    for (const key of ["status", "model", "upstream", "provider", "caller", "q", "converted", "tests"]) if (get(key)) query.set(key, get(key));
    const length = (span.to || Date.now()) - span.from, unit = length > 49 * HOUR ? "day" : "hour";
    const usage = group => "/api/gateway/usage?" + new URLSearchParams([...query, ["group_by", group],
      ["tz", Intl.DateTimeFormat().resolvedOptions().timeZone || ""]]);
    const group = get("group");
    $("requestsView").setAttribute("aria-busy", "true");
    const [list, series, groups, status] = await Promise.all([
      apiJSON("/api/gateway/requests?" + query + "&limit=" + PAGE), apiJSON(usage(unit)),
      group && group !== "time" ? apiJSON(usage(group)) : null, apiJSON("/api/request-logs/status")]);
    if (mine !== revision) return;
    $("requestsView").removeAttribute("aria-busy");
    const bad = [list, series, groups].find(res => res && !res.ok);
    if (bad) { showToast(bad.data.error || "HTTP " + bad.status); return; }
    if (status.ok) logging = status.data;
    data = {rows:list.data.requests, more:list.data.more, facets:list.data.facets, series:series.data.summary, unit, single:length <= HOUR,
      groups:groups && groups.data.summary.rows, query};
    shown = wanted;
    draw();
  }

  async function loadMore() {
    const mine = revision, last = data.rows.at(-1);
    const res = await apiJSON("/api/gateway/requests?" + data.query + "&limit=" + PAGE + "&before=" + last.id);
    if (mine !== revision) return;
    if (!res.ok) { showToast(res.data.error || "HTTP " + res.status); return; }
    data.rows = data.rows.concat(res.data.requests);
    data.more = res.data.more;
    drawList();
  }

  async function loadDetail() {
    const mine = ++detailRevision;
    detailID = get("id");
    if (!detailID) { detail = null; drawDetail(); return; }
    const res = await apiJSON("/api/gateway/requests/" + encodeURIComponent(detailID));
    if (mine !== detailRevision) return;
    detail = res.ok ? res.data : {error:res.status === 404 ? tr("找不到这个请求，可能已超过保留期。", "No such request; it may be older than what is kept.") : res.data.error || "HTTP " + res.status};
    drawDetail(true);
  }

  // ---- filters

  function drawFilters() {
    const facets = data.facets, custom = get("from");
    // Take along what is typed in the search box but not sent yet.
    const apply = next => change({q:search.value.trim(), ...next});
    const select = (key, all, options, label = v => v) => {
      const value = get(key);
      const known = options.some(o => String(o.value) === value);
      return el("select", {class:value ? "set" : "", "aria-label":all, onChange:e => apply({[key]:e.target.value})},
        el("option", {value:"", text:all}), value && !known ? el("option", {value, text:label(value), selected:true}) : null,
        options.map(o => el("option", {value:o.value, selected:String(o.value) === value, text:label(o.value) + (o.requests == null ? "" : " · " + o.requests)})));
    };
    const check = (key, text, title) => el("label", {class:"rq-check", title},
      el("input", {type:"checkbox", checked:!!get(key), onChange:e => apply({[key]:e.target.checked ? "1" : ""})}), text);
    const span = range(), start = new Date(span.from);
    const customText = custom ? dayText(start) + (span.to - span.from <= HOUR ? " " + clock(start) + "–" + clock(new Date(span.to + 1)) : "") : "";
    const search = el("input", {type:"search", maxlength:"256", value:get("q"), placeholder:tr("搜索报文、错误或请求 ID，按回车", "Search payloads, errors or a request ID, then Enter"), "aria-label":tr("搜索", "Search"),
      onKeydown:e => { if (e.key === "Enter") change({q:e.target.value.trim()}); },
      onSearch:e => { if (!e.target.value && get("q")) change({q:""}); }});
    const statuses = [{value:"ok"}, {value:"err"}, ...facets.statuses];
    const box = $("requestsFilters"), controls = () => [...box.querySelectorAll("select, input")];
    const focused = controls().indexOf(document.activeElement);
    put(box,
      el("select", {"aria-label":tr("时间范围", "Time range"), onChange:e => apply({range:e.target.value === "24h" ? "" : e.target.value, from:"", to:""})},
        custom ? el("option", {value:"", selected:true, text:customText}) : null,
        [["24h", tr("最近 24 小时", "Last 24 hours")], ["7d", tr("最近 7 天", "Last 7 days")], ["30d", tr("最近 30 天", "Last 30 days")]].map(([v, text]) =>
          el("option", {value:v, text, selected:!custom && v === (get("range") || "24h")}))),
      select("status", tr("全部状态", "Any status"), statuses, v => v === "ok" ? tr("成功", "Succeeded") : v === "err" ? tr("全部失败", "All failures") : statusText(v)),
      select("model", tr("全部模型", "All models"), facets.models),
      select("provider", tr("全部后端", "All backends"), facets.providers),
      select("caller", tr("全部密钥", "All client keys"), facets.callers),
      get("upstream") ? button(tr("上游模型 ", "Upstream model ") + get("upstream") + " ✕", () => apply({upstream:""})) : null,
      search,
      check("converted", tr("仅转换有改动", "Changed in translation"), tr("协议转换时有内容被丢掉或改写", "Translation dropped or rewrote something")),
      check("tests", tr("包含探活", "Health checks") + (facets.tests ? " · " + facets.tests : ""), tr("试用、X-Nexus-Test 头和标记为探活的密钥发出的请求", "From the test console, X-Nexus-Test or a key marked for health checks")),
      ["status", "model", "upstream", "provider", "caller", "q", "converted", "tests", "from"].some(get)
        ? button(tr("清除筛选", "Clear"), () => { open(get("range") ? "range=" + get("range") : ""); change({}); }, "subtle") : null);
    if (focused >= 0) controls()[focused].focus();
  }

  // ---- totals and chart

  // totals draws the headline numbers; links has what opens when one is picked.
  function totals(box, total, links) {
    const stat = (label, value, sub, onClick) => el(onClick ? "button" : "div", {class:"rq-stat", type:onClick ? "button" : null, onClick},
      el("span", {text:label}), el("strong", {text:value}), sub ? el("em", {text:sub}) : null);
    const rate = total.requests ? (total.errors / total.requests * 100).toFixed(total.errors / total.requests < .1 ? 1 : 0) + "%" : "";
    box.replaceChildren(
      stat(tr("请求", "Requests"), formatCompactNum(total.requests), "", links.requests),
      stat(tr("失败", "Failed"), formatCompactNum(total.errors), total.errors ? rate : "", total.errors ? links.failed : null),
      stat(tr("花费", "Cost"), formatUSD(total.cost_usd), total.unpriced_requests ? tr(total.unpriced_requests + " 次没有价格", total.unpriced_requests + " unpriced") : "", links.cost),
      stat(tr("Token 入 / 出", "Tokens in / out"), tokens(total.input_tokens) + " / " + tokens(total.output_tokens),
        total.cache_read_tokens && total.input_tokens ? tr("缓存 ", "cached ") + Math.round(total.cache_read_tokens / total.input_tokens * 100) + "%" : "", links.tokens),
      stat(tr("首字 p50 / p95", "First token p50 / p95"), total.ttft_p50_ms ? seconds(total.ttft_p50_ms) + " / " + seconds(total.ttft_p95_ms) : "—", "", links.ttft));
  }

  const bucketText = (row, unit) => {
    const d = new Date(row.start);
    return unit === "day" ? dayText(d) : (d.toDateString() === new Date().toDateString() ? "" : dayText(d) + " ") + clock(d) + "–" + clock(new Date(row.start + HOUR));
  };

  // chart draws the requests of each hour or day; pick gets the first and last millisecond of a chosen one.
  function chart(box, rows, unit, pick) {
    const peak = Math.max(...rows.map(r => r.requests));
    const step = [1, 2, 5].map(n => n * 10 ** Math.floor(Math.log10(Math.max(1, peak)))).find(n => peak <= n) || 10 ** Math.ceil(Math.log10(peak));
    const top = Math.max(2, step), tip = el("div", {class:"rq-tip", hidden:true, role:"status"});
    const every = Math.ceil(rows.length / 8);
    const columns = rows.map((r, i) => {
      const ok = r.requests - r.errors, name = bucketText(r, unit);
      const text = tr(ok + " 成功 · " + r.errors + " 失败 · ", ok + " succeeded · " + r.errors + " failed · ") + formatUSD(r.cost_usd);
      const column = el("button", {type:"button", class:"rq-col", disabled:!r.requests, "aria-label":name + "：" + text,
        onClick:() => pick(r.start, (rows[i + 1]?.start || nextStart(r.start, unit)) - 1)},
        el("span", {class:"rq-bars"},
          r.errors ? el("i", {class:"err", style:"height:" + r.errors / top * 100 + "%"}) : null,
          ok ? el("i", {class:"ok", style:"height:" + ok / top * 100 + "%"}) : null),
        el("span", {class:"rq-tick", text:i % every ? "" : unit === "day" ? dayText(new Date(r.start)) : clock(new Date(r.start))}));
      const show = () => {
        tip.replaceChildren(el("span", {class:"sub", text:name}), el("b", {text}));
        tip.hidden = false;
        const left = column.offsetLeft + column.offsetWidth / 2 - tip.offsetWidth / 2;
        tip.style.left = Math.max(0, Math.min(left, column.parentNode.offsetWidth - tip.offsetWidth)) + "px";
      };
      const hide = () => { tip.hidden = true; };
      // A disabled button gets no pointer events, so its empty hour simply has no tip.
      for (const e of ["pointerenter", "focus"]) column.addEventListener(e, show);
      for (const e of ["pointerleave", "blur"]) column.addEventListener(e, hide);
      return column;
    });
    put(box,
      el("div", {class:"rq-legend"}, el("span", null, el("i", {class:"ok"}), tr("成功", "Succeeded")), el("span", null, el("i", {class:"err"}), tr("失败", "Failed")),
        el("span", {class:"sub", text:unit === "day" ? tr("每天的请求数，点一天看当天", "Requests per day; pick a day to open it") : tr("每小时的请求数，点一小时看当时", "Requests per hour; pick an hour to open it")})),
      el("div", {class:"rq-plot"}, el("span", {class:"rq-max", text:String(top)}), el("div", {class:"rq-cols"}, columns, tip)));
  }

  function nextStart(ms, unit) {
    const d = new Date(ms);
    unit === "day" ? d.setDate(d.getDate() + 1) : d.setTime(ms + HOUR);
    return d.getTime();
  }

  // ---- breakdown

  function drawGroups() {
    const group = get("group"), total = data.series.total.requests;
    const box = $("requestsGroups");
    if (!total) { box.replaceChildren(); return; }
    const bar = el("div", {class:"rq-dims"}, el("span", {class:"sub", text:tr("按维度汇总", "Break down by")}),
      Object.entries(DIMENSIONS).map(([key, names]) => el("button", {type:"button", class:"toggle-pill" + (group === key ? " on" : ""), "aria-pressed":String(group === key),
        text:tr(...names), onClick:() => change({group:group === key ? "" : key}, true)})));
    const focused = [...box.querySelectorAll(".rq-dims button")].indexOf(document.activeElement);
    const place = (...children) => { put(box, bar, ...children); if (focused >= 0) bar.querySelectorAll("button")[focused].focus(); };
    if (!group || !DIMENSIONS[group]) { place(); return; }
    const rows = group === "time" ? data.series.rows.filter(r => r.requests).reverse() : data.groups;
    const pick = r => ({
      time:() => ({from:String(r.start), to:String(nextStart(r.start, data.unit) - 1)}),
      key:() => ({provider:r.key.split("#")[0]})
    }[group] || (() => ({[group]:r.key})))();
    const name = r => group === "time" ? bucketText(r, data.unit) : group === "status" ? statusText(r.key) : group === "key" ? r.key.replace("#", " · ") : r.key || "—";
    const heads = [tr(...DIMENSIONS[group]), tr("请求", "Requests"), tr("失败", "Failed"), tr("输入", "Input"), tr("输出", "Output"), tr("缓存读 / 写", "Cache read / write"),
      tr("首字 p50", "First token p50"), tr("平均耗时", "Average time"), tr("花费", "Cost")];
    place(el("div", {class:"rq-scroll"}, el("table", {class:"rq-table"},
      el("thead", null, el("tr", null, heads.map((h, i) => el("th", {class:i ? "r" : "", text:h})))),
      el("tbody", null, rows.map(r => {
        const usable = group === "key" ? !!r.key.split("#")[0] : r.key !== "";
        return el("tr", usable ? rowProps(() => change(pick(r))) : null,
          el("td", {class:["status", "time"].includes(group) ? "" : "mono", text:name(r)}), el("td", {class:"r", text:formatCompactNum(r.requests)}),
          el("td", {class:"r" + (r.errors ? " bad" : ""), text:r.errors ? formatCompactNum(r.errors) : "—"}),
          el("td", {class:"r", text:tokens(r.input_tokens)}), el("td", {class:"r", text:tokens(r.output_tokens)}),
          el("td", {class:"r", text:r.cache_read_tokens || r.cache_write_tokens ? tokens(r.cache_read_tokens) + " / " + tokens(r.cache_write_tokens) : "—"}),
          el("td", {class:"r", text:r.ttft_p50_ms ? seconds(r.ttft_p50_ms) : "—"}), el("td", {class:"r", text:seconds(r.avg_latency_ms)}),
          el("td", {class:"r", text:formatUSD(r.cost_usd) + (r.unpriced_requests ? tr("（" + r.unpriced_requests + " 次没有价格）", " (" + r.unpriced_requests + " unpriced)") : "")}));
      })))));
  }

  const rowProps = act => ({class:"go", tabindex:"0", onClick:act, onKeydown:e => { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); act(e); } }});

  // ---- list

  const rowID = r => r.request_id || String(r.id);

  function drawList() {
    const box = $("requestsList");
    if (!data.rows.length) {
      put(box, el("div", {class:"empty-state", text:["status", "model", "upstream", "provider", "caller", "q", "converted", "from"].some(get)
        ? tr("没有符合条件的请求。可以放宽时间范围，或清除筛选。", "No request matches. Try a longer time range or clear the filters.")
        : tr("这段时间没有请求。", "No requests in this time range.")}));
      return;
    }
    const heads = [tr("时间", "Time"), tr("状态", "Status"), tr("模型", "Model"), tr("实际去向", "Went to"), tr("密钥", "Client key"), tr("首字 / 总耗时", "First token / total"), tr("Token 入 / 出", "Tokens in / out"), tr("花费", "Cost")];
    const row = r => {
      const id = rowID(r), props = rowProps(e => { returnFocus = id; change({id}, true); });
      if (id === get("id")) props.class += " current";
      props["data-request"] = id;
      const target = r.provider ? r.provider + (r.upstream_model && r.upstream_model !== r.client_model ? " → " + r.upstream_model : "") : tr("没有发到后端", "Reached no backend");
      return el("tr", props,
        el("td", {class:"num", text:when(r.ts)}), el("td", null, statusTag(r)), el("td", {class:"mono rq-model", text:r.client_model || "—", title:r.client_model}),
        el("td", {class:"rq-target"},
          el("div", null, el("span", {class:r.provider ? "mono" : "sub", text:target}),
            r.provider && r.request_id && !r.attempts ? el("span", {class:"sub", text:tr("没有发出", "not sent")}) : null,
            r.attempts > 1 ? tag("warn", tr(r.attempts + " 次尝试", r.attempts + " attempts")) : null,
            r.converted ? tag("warn", tr("转换改动 " + r.converted + " 处", r.converted + " changed")) : null,
            r.test ? tag("", tr("测试", "Test")) : null),
          r.error ? el("div", {class:"rq-error", text:r.error, title:r.error}) : null),
        el("td", {class:"rq-caller", text:r.caller || (r.test ? tr("试用", "Try page") : "—"), title:r.caller || ""}),
        el("td", {class:"r", text:(r.ttft_ms ? seconds(r.ttft_ms) + " / " : "") + seconds(r.latency_ms)}),
        el("td", {class:"r", text:r.input_tokens || r.output_tokens ? tokens(r.input_tokens) + " / " + tokens(r.output_tokens) : "—"}),
        el("td", {class:"r", text:r.cost_usd == null ? "—" : formatUSD(r.cost_usd)}));
    };
    const focused = document.activeElement?.dataset.request;
    put(box, el("div", {class:"rq-scroll"}, el("table", {class:"rq-table rq-list"},
        el("thead", null, el("tr", null, heads.map((h, i) => el("th", {class:i > 4 ? "r" : "", text:h})))), el("tbody", null, data.rows.map(row)))),
      data.more ? el("div", {class:"rq-more"}, button(tr("加载更早的 " + PAGE + " 条", "Load " + PAGE + " older"), loadMore)) : null);
    focusRow(focused);
  }

  function drawLogging() {
    const box = $("requestsLogging");
    if (!logging) { box.replaceChildren(); return; }
    const days = num(logging.retention_days), kept = days ? tr("报文保留 " + days + " 天", "payloads are kept for " + days + " days") : tr("报文一直保留", "payloads are kept");
    put(box, el("label", {class:"rq-check"},
      el("input", {type:"checkbox", checked:logging.enabled, onChange:async e => {
        const res = await apiJSON("/api/request-logs/toggle", {method:"POST", headers:{"Content-Type":"application/json"}, body:JSON.stringify({enabled:e.target.checked})});
        if (res.ok) logging.enabled = !!res.data.enabled;
        else showToast(res.data.error || "HTTP " + res.status);
        drawLogging();
      }}), tr("保存经过和报文", "Save steps and payloads")),
      el("span", {class:"sub", text:logging.enabled ? kept + tr("；关闭后仍会记录 Token 和花费。", "; tokens and cost are recorded either way.")
        : tr("已关闭：新请求只记录 Token、花费和错误，详情里没有经过和报文。", "Off: new requests keep only tokens, cost and the error, not their steps or payloads.")}));
  }

  // ---- detail

  const REASONS = {
    caller_denied:["这把密钥不允许用它","not allowed for this client key"], excluded:["已排除","excluded"], not_registered:["后端不存在","no such backend"], disabled:["后端已停用","backend is off"],
    no_credentials:["没有配置上游密钥","no upstream key"], protocol_unsupported:["没有可用的协议","no usable protocol"], kind_unsupported:["不支持这类请求","does not serve this kind of request"],
    cooling:["正在冷却，排到后面","cooling down, tried last"], keys_cooling:["密钥都在冷却，排到后面","its keys are cooling down, tried last"], model_missing:["最近说过没有这个模型，排到后面","recently said it has no such model, tried last"], capability:["不是对话模型","not a chat model"],
    web_search_unsupported:["不支持联网搜索","no web search"], healthy:["可用","available"]
  };
  const reasonText = r => REASONS[r] ? tr(...REASONS[r]) : r;
  const CONVERSIONS = {
    "Claude does not take it together with thinking or temperature":"Claude 不接受它和思考或 temperature 同时出现",
    "Nexus cannot read this block":"Nexus 读不了这种内容",
    "Nexus does not translate this field":"Nexus 没有转换这个字段",
    "the tools it found are listed with the others":"搜到的工具已并入工具列表",
    "a file uploaded to the client's provider, or a video link, cannot be read here":"上传在客户端厂商那里的文件或视频链接，这里读不到",
    "kept in its place as a user turn marked as a system reminder":"保留在原位置，改成标明为系统提醒的用户消息",
    "the tool turn in progress has lost its signed thinking, so Claude can only go on without":"进行中的工具调用丢了带签名的思考内容，Claude 只能关闭思考继续",
    "asked for in the system prompt; the upstream does not enforce it":"改成写进系统提示词，上游不会强制执行",
    "sent as a function without the schema built into Claude":"改成普通函数发送，没有 Claude 内置的参数定义",
    "no backend of this model can search the web":"这个模型的后端都不支持联网搜索，请求去掉了这个工具",
    "the upstream protocol has no such field":"上游协议没有这个字段",
    "this item has no form in other protocols":"其他协议里没有对应的写法",
    "this model or backend does not take it":"这个模型或后端不接受",
    "only the allowed tools are sent":"只发送允许使用的工具",
    "sent as a function with one input string; a grammar is only described, not enforced":"改成只有一个字符串参数的函数；语法规则只写在说明里，不强制执行",
    "sent as a function":"改成普通函数发送",
    "each tool is sent as namespace__tool, without the namespace description":"每个工具改名为「命名空间__工具」，命名空间的说明没有发送",
    "every deferred tool is listed instead":"改成直接列出全部延迟加载的工具",
    "the client named no reasoning effort, so the default set for this model applies":"客户端没有指定推理强度，按这个模型的默认设置补上",
    "raised above the client's small limit, which thinking alone would use up":"客户端给的回复上限较小，光思考就会用完，所以调高",
    "the first reply spent its whole limit on reasoning, so the request was sent again with more room":"第一次回复把上限全花在推理上，所以调高上限重发了一次"
  };
  const conversionText = reason => state.lang !== "zh" ? reason : CONVERSIONS[reason] || reason.replace(/^Claude takes PDF and plain-text files, not /, "Claude 只收 PDF 和纯文本文件，不收 ");

  const REASONING_ONLY = "the model only reasoned: the reply has no text and no tool call";
  const attemptError = text => (text || "").includes(REASONING_ONLY) ? tr("只有推理，没有正文也没有工具调用", "Reasoning only: no text and no tool call") : text;

  // whyNext says what the gateway changed between two attempts.
  function whyNext(a, b) {
    if (a.provider !== b.provider || a.model !== b.model) return tr("换下一个候选", "moved on to the next candidate");
    if (a.proto !== b.proto) return tr("改用 " + (PROTO[b.proto] || b.proto) + " 重试", "tried again over " + (PROTO[b.proto] || b.proto));
    if (a.key !== b.key) return tr("换一把密钥重试", "tried again with another key");
    return tr("调整请求后重试", "adjusted the request and tried again");
  }

  function timing(a) {
    const ms = (label, v) => Number.isFinite(v) ? label + " " + seconds(v) : null;
    const connection = typeof a.reused === "boolean" ? (a.reused ? tr("复用连接", "reused connection")
      : [tr("新建连接", "new connection"), ms("", a.connection_ms), [ms("TCP", a.tcp_ms), ms("TLS", a.tls_ms)].filter(Boolean).join(" · ")].filter(Boolean).join(" ")) : null;
    return [connection, ms(tr("等首字节", "first byte after"), a.first_byte_ms), ms(tr("读回复", "reply read in"), a.response_body_ms), ms(tr("共", "total"), a.total_ms)].filter(Boolean).join(" · ");
  }
  const STAGES = {before_upstream:["发起上游请求前","upstream setup"], connection:["获取连接时","connecting"], dns:["DNS 解析时","DNS lookup"], tcp_connect:["TCP 建连时","TCP connect"], tls_handshake:["TLS 握手时","TLS handshake"],
    request_write:["发送请求时","sending the request"], response_first_byte:["等首字节时","waiting for the first byte"], response_headers:["读响应头时","reading the headers"], response_body:["读回复时","reading the reply"], after_upstream:["读完上游回复后","after the upstream reply"]};

  function steps(req, log) {
    const step = (kind, title, ...lines) => el("li", {class:kind}, el("b", {text:title}), lines.flat().filter(Boolean).map(x => typeof x === "string" ? el("p", {text:x}) : x));
    const kinds = {compact:tr("压缩对话", "compaction"), embeddings:tr("向量", "embeddings"), rerank:tr("重排", "rerank"), proxy:tr("透明代理", "passthrough"), gemini_action:"Gemini"};
    const out = [step("ok", tr("收到 " + (kinds[req.kind] || PROTO[req.proto] || "") + " 请求", "Received " + (kinds[req.kind] || PROTO[req.proto] || "a") + " request"),
      [req.caller && tr("密钥 ", "Client key ") + req.caller, log.peer_ip && "IP " + log.peer_ip, log.method + " " + log.url].filter(Boolean).join(" · "), log.user_agent)];
    const route = log.routing;
    if (route) {
      const n = (route.candidates || []).length;
      const target = c => c.provider + (c.model ? " → " + c.model : "") + (c.reason ? tr("（", " (") + reasonText(c.reason) + tr("）", ")") : "");
      const strategy = route.strategy === "forced" ? tr("请求头指定了后端", "backend named by the request") : n > 1 && route.strategy ? tr("策略：", "Strategy: ") + t("strategy_" + route.strategy) : "";
      out.push(step(n ? "ok" : "err", tr("路由 " + req.client_model + "：" + n + " 个候选", "Routed " + req.client_model + ": " + n + (n === 1 ? " candidate" : " candidates")),
        [strategy, log.catalog_wait_ms > 0 && tr("等模型列表 ", "waited for the model list ") + seconds(log.catalog_wait_ms)].filter(Boolean).join(" · "),
        n > 1 ? (route.candidates || []).map((c, i) => (i + 1) + ". " + target(c)).join("　") : (route.candidates || []).map(target).join(""),
        route.skipped?.length ? tr("未选用：", "Left out: ") + route.skipped.map(target).join(tr("；", "; ")) : ""));
    }
    const attempts = log.upstream_timings || [], translated = (req.route || "").startsWith("translated:") && req.route.slice(11);
    const recorded = log.conversion || [], changes = recorded.filter(c => c.action !== "added"), added = recorded.filter(c => c.action === "added");
    const change = (kind, label, c) => el("li", null, tag(kind, label), el("code", {text:c.field + (c.value ? " = " + c.value : "")}), el("span", {text:conversionText(c.reason)}));
    const convert = () => step(changes.length ? "warn" : "ok",
      translated ? tr("转换 ", "Translated ") + (PROTO[req.proto] || req.proto) + " → " + (PROTO[translated] || translated) : changes.length ? tr("直接转发，去掉了用不了的部分", "Passed through without what cannot be used") : tr("直接转发，没有转换", "Passed through as sent"),
      !changes.length ? !translated ? null : tr("没有丢掉或改写内容", "Nothing was dropped or rewritten")
        : el("ul", {class:"rq-changes"}, changes.map(c => c.action === "dropped" ? change("err", tr("✕ 丢掉", "✕ Dropped"), c) : change("warn", tr("! 改写", "! Rewrote"), c))),
      added.length ? el("ul", {class:"rq-changes"}, added.map(c => change("", tr("+ 网关补充", "+ Added by Nexus"), c))) : null);
    // The body on record is the last target's, so its conversion is shown before the first try there.
    const same = (a, b) => a.provider === b.provider && a.model === b.model && a.proto === b.proto;
    let sent = attempts.findLastIndex(a => a.provider === req.provider && a.model === req.upstream_model);
    if (sent < 0) sent = attempts.length - 1;
    const held = !failed(req) && attempts.slice(sent + 1).some(a => a.provider !== req.provider || a.model !== req.upstream_model);
    while (sent > 0 && same(attempts[sent - 1], attempts[sent])) sent--;
    attempts.forEach((a, i) => {
      const last = i === attempts.length - 1, next = attempts[i + 1], name = a.provider + (a.model ? " · " + a.model : "");
      const how = [PROTO[a.proto] || a.proto, a.key && tr("密钥 ", "key ") + a.key].filter(Boolean).join(" · ");
      if (i === sent && !a.skipped && req.route) out.push(convert());
      if (a.skipped) {
        out.push(step("warn", tr("跳过 ", "Passed over ") + name, a.error));
        return;
      }
      const bad = a.status >= 400 || a.error || !a.status, stage = STAGES[a.cancel_stage];
      out.push(step(bad ? "err" : "ok", name + (a.status ? tr(" 返回 ", " answered ") + a.status : tr(" 没有回应", " did not answer")),
        a.error && !(last && failed(req)) ? attemptError(a.error) : "", stage ? tr("客户端在", "The client left while ") + tr(...stage) + tr("断开", "") : "",
        [how, timing(a)].filter(Boolean).join(" · "), next && !next.skipped ? "→ " + whyNext(a, next) : next ? "→ " + tr("换下一个候选", "moved on to the next candidate") : ""));
    });
    out.push(step(failed(req) ? "err" : "ok", req.status < 400 && req.error ? tr("回复中途断开", "The reply broke off") : tr("回复客户端 ", "Answered the client ") + req.status,
      held ? tr("其他候选没有给出更好的回复，用的是 " + req.provider + " 的这一份", "No other candidate did better, so this is the reply from " + req.provider) : "",
      [req.ttft_ms ? tr("首字 ", "First token ") + seconds(req.ttft_ms) : "", tr("总耗时 ", "Total ") + seconds(req.latency_ms)].filter(Boolean).join(" · ")));
    return el("ol", {class:"rq-steps"}, out);
  }

  function payload(title, raw, isOpen) {
    if (!raw) return null;
    const text = prettyJSON(raw);
    return el("details", {open:isOpen}, el("summary", null, title, el("span", {class:"sub", text:tokens(text.length) + tr(" 字符", " chars")})),
      button(tr("复制", "Copy"), () => copyText(text)), el("pre", {class:"code-block", text}));
  }

  function missing(req) {
    const days = num(logging?.retention_days);
    if (!req.request_id) return tr("这是升级前的请求，当时没有保存经过。", "This request is from before steps were recorded.");
    if (days && Date.now() - req.ts > days * 24 * HOUR) return tr("经过和报文只保留 " + days + " 天，这个请求的已删除。", "Steps and payloads are kept for " + days + " days; these are gone.");
    return tr("没有保存经过和报文：当时关闭了保存，或请求走的是不留记录的私有接口。", "No steps or payloads were saved: saving was off, or the request used the private endpoint that keeps none.");
  }

  const focusRow = id => id && document.querySelector('#requestsList tr[data-request="' + CSS.escape(id) + '"]')?.focus();

  function drawDetail(focus) {
    const box = $("requestsDetail");
    const wasOpen = !box.hidden;
    box.hidden = !detail;
    document.querySelectorAll("#requestsList tr.go").forEach(row => row.classList.toggle("current", row.dataset.request === detailID));
    if (!detail) {
      box.replaceChildren();
      if (wasOpen) focusRow(returnFocus);
      return;
    }
    const close = el("button", {type:"button", class:"btn sm", "aria-label":tr("关闭", "Close"), text:"✕", onClick:() => change({id:""})});
    if (detail.error) {
      put(box, el("div", {class:"rq-head"}, el("h2", {text:tr("请求详情", "Request")}), close), el("p", {class:"sub", text:detail.error}));
    } else {
      const req = detail.request, log = detail.log;
      const attempts = (log?.upstream_timings || []).filter(a => !a.skipped), said = attempts.at(-1)?.error;
      const error = req.error && (log?.error || said || req.error);
      const facts = [
        [tr("时间", "Time"), new Date(req.ts - req.latency_ms).toLocaleString(state.lang === "zh" ? "zh-CN" : "en-GB", {hour12:false})],
        [tr("输入", "Input"), num(req.input_tokens).toLocaleString("en-US") + " tok" + (req.cache_read ? tr("，其中缓存 ", ", cached ") + num(req.cache_read).toLocaleString("en-US") : "") + (req.cache_write ? tr("，写入缓存 ", ", cache write ") + num(req.cache_write).toLocaleString("en-US") : "")],
        [tr("输出", "Output"), num(req.output_tokens).toLocaleString("en-US") + " tok" + (req.reasoning ? tr("，其中推理 ", ", reasoning ") + num(req.reasoning).toLocaleString("en-US") : "")],
        [tr("花费", "Cost"), req.cost_usd == null ? tr("没有价格", "no price") : formatUSD(req.cost_usd)],
        req.session_id ? [tr("会话", "Session"), req.session_id] : null,
        req.request_id ? [tr("请求 ID", "Request ID"), req.request_id] : null].filter(Boolean);
      const same = log && !log.upstream_body && log.request_body && attempts.length;
      put(box,
        el("div", {class:"rq-head"}, el("h2", null, statusTag(req), el("span", {class:"mono", text:req.client_model || "—"})), close),
        error ? el("div", {class:"rq-said"}, el("b", {text:said ? tr("上游说", "The upstream said") : tr("网关说", "The gateway said")}), el("p", {text:error})) : null,
        el("h3", {text:tr("经过", "What happened")}),
        log ? steps(req, log) : el("p", {class:"sub", text:missing(req)}),
        el("dl", {class:"rq-facts"}, facts.map(([k, v]) => [el("dt", {text:k}), el("dd", {text:v})])),
        log ? payload(tr("客户端请求", "Client request"), log.request_body) : null,
        log ? payload(tr("发给上游的请求", "Request sent upstream"), log.upstream_body) : null,
        same ? el("p", {class:"sub", text:tr("发给上游的请求与客户端请求相同。", "The request was sent upstream unchanged.")}) : null,
        log ? payload(tr("回复", "Reply"), detail.reply || log.response_body) : null,
        el("div", {class:"form-actions"},
          req.kind === "chat" && req.client_model ? button(log?.request_body ? tr("换个模型重放", "Send again elsewhere") : tr("试用这个模型", "Try this model"), () => openTester({model:req.client_model, ...(log?.request_body ? {replay:req.request_id, protocol:req.proto} : {})})) : null,
          button(tr("复制链接", "Copy link"), () => copyText(window.location.href))));
    }
    if (focus) { box.scrollTop = 0; close.focus({preventScroll:true}); }
  }

  function draw() {
    drawFilters(); drawGroups();
    totals($("requestsTotals"), data.series.total, {failed:get("status") ? null : () => change({status:"err"})});
    if (data.single || !data.series.total.requests) $("requestsChart").replaceChildren();
    else chart($("requestsChart"), data.series.rows, data.unit, (from, to) => change({from:String(from), to:String(to)}));
    drawList(); drawLogging();
    if (detail) drawDetail();
  }

  document.addEventListener("keydown", e => {
    if (e.key === "Escape" && state.view === "requests" && get("id")) change({id:""});
  });

  return {
    open, render,
    parts:{totals, chart, tokens, seconds, statusTag, statusText, conversionText, rowProps, put, button, tag},
    query:() => params.toString(),
    reload:() => { shown = null; render(); },
    redraw:() => { if (data) draw(); },
    // link opens the requests of one client key, backend or model over the last week.
    link:(key, value) => button(tr("看请求", "Requests"), () => setView("requests?" + new URLSearchParams({range:"7d", [key]:value})))
  };
};
})();
