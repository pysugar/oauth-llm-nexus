(() => {
"use strict";
// The Overview: what needs attention, how the last seven days went and how each backend is doing.
// The server decides what counts as an issue; this file words it and offers what to do about it.
window.createOverviewView = function ({el, apiJSON, state, t, showToast, setView, syncAll, formatUSD, formatCompactNum, parts, routingView, clearCooldown, openProvider}) {
  const $ = id => document.getElementById(id);
  const tr = (zh, en) => state.lang === "zh" ? zh : en;
  const {tokens, seconds, statusText, rowProps, put, button, tag} = parts;
  const EVERY = 60e3, SHOWN = 4;
  let data = null, error = "", loadedAt = 0, revision = 0, timer = 0;
  const opened = new Set(); // issues whose whole model list is shown

  const requests = query => setView("requests?" + new URLSearchParams(query));
  const week = query => () => requests({range:"7d", ...query});
  const nameOf = id => data.backends.find(b => b.id === id)?.name || id;
  const plural = (n, one, many) => n + " " + (n === 1 ? one : many || one + "s");
  const left = s => s >= 90 ? tr(Math.round(s / 60) + " 分钟", Math.round(s / 60) + " min") : tr(s + " 秒", s + " s");

  // ---- issues

  // What a status means for the reader and what usually helps.
  function advice(is) {
    const back = is.models.every(m => m.working) ? tr("最近一次请求已经成功。", "The latest request went through.") : "";
    const text = {
      400:["后端不接受请求内容，具体原因看下面的报错。", "The backend does not accept the request; its message says why."],
      401:["上游密钥无效或已过期。", "The upstream key is invalid or has expired."],
      402:["当前套餐或余额不能用这些模型。可以升级或充值，或者不再让客户端看到它们。", "The plan or balance does not cover these models. Upgrade, top up, or stop offering them to clients."],
      403:["上游密钥没有权限。", "The upstream key has no access."],
      404:is.models.every(m => m.no_access) ? ["后端列出了这个模型，但现在调用不了：可能是后端停止提供，也可能是你的账号没有权限。", "The backend lists this model but does not serve it now: it may have been taken down, or your account may lack access."]
        : ["后端说没有这个模型，可能改名或下线了。", "The backend knows no such model; it may have been renamed or retired."],
      410:["厂商已经停掉这些模型，请求不会再成功。", "The vendor has shut these models down; they will not come back."],
      429:["后端限流。可以在路由里把它往后排，或者再加一把密钥。", "The backend limits the rate. Move it back in the routing, or add another key."],
      503:is.provider ? null : ["请求到达时，能接它的后端都在冷却或不可用。", "Every backend that could take the request was cooling down or unavailable."]
    }[is.status] || (is.status >= 500 ? ["后端自己出错，请求本身没有问题。", "The backend failed on its own; the requests were fine."]
      : is.status < 400 ? ["回复开始之后中断，客户端只收到一部分。", "The reply broke off after it began, so clients got part of it."] : null);
    return [text && tr(...text), back].filter(Boolean).join(tr("", " "));
  }

  async function hide(models) {
    const names = models.map(m => m.model).join("\n");
    if (!confirm(tr("从聊天目录隐藏这 " + models.length + " 个模型？以后可以在「模型与后端」里恢复。\n\n", "Hide " + plural(models.length, "model") + " from the chat catalog? The Models page can bring them back.\n\n") + names)) return;
    const res = await apiJSON("/api/gateway/model-catalog/tags", {method:"PATCH", headers:{"Content-Type":"application/json"},
      body:JSON.stringify({models:models.map(m => ({provider_id:m.provider, id:m.model})), add:["chat-hidden"]})});
    showToast(res.ok ? tr("已隐藏 " + models.length + " 个模型", plural(models.length, "model") + " hidden") : res.data.error || "HTTP " + res.status);
    load();
  }

  async function relist(id) {
    const res = await apiJSON("/api/gateway/providers/" + encodeURIComponent(id) + "/refresh", {method:"POST"});
    showToast(res.ok ? tr("已取到模型列表", "Model list loaded") : res.data.error || "HTTP " + res.status);
    await syncAll();
  }

  function failures(is) {
    const who = is.provider ? nameOf(is.provider) : "", what = is.status < 400 ? tr("回复中途断开", "replies broke off") : statusText(is.status);
    const n = is.requests, r = is.recovered || 0;
    const title = !n ? tr(who + " 有 " + r + " 次没答上，由其他后端接手：" + what, who + " failed " + plural(r, "time") + " and another backend stepped in: " + what)
      : (who ? tr(who + " 的 " + n + " 次请求失败：" + what, plural(n, "request") + " to " + who + " failed: " + what)
        : tr(n + " 次请求没有后端可用：" + what, plural(n, "request") + " found no backend: " + what)) + (r ? tr("；另有 " + r + " 次由其他后端接手", "; another backend stepped in for " + r + " more") : "");
    const key = is.provider + is.status, all = opened.has(key), rows = all ? is.models : is.models.slice(0, SHOWN);
    const model = m => el("li", null,
      el("span", {class:"mono", text:m.client_model === m.model || !m.model ? m.client_model : m.client_model + " → " + m.model}),
      el("span", {class:"ov-times", text:"×" + ((m.requests || 0) + (m.recovered || 0))}),
      el("span", {class:"ov-said", text:m.error, title:m.error}),
      el("span", {class:"ov-acts"},
        m.replace ? button(tr("改用 ", "Use ") + m.replace, () => routingView.propose(m.client_model, {provider:is.provider, model:m.model}, m.replace)) : null,
        is.status === 429 || is.status >= 500 && is.provider || !m.replace && m.model && m.client_model !== m.model ? button(tr("调整路由", "Routing"), () => routingView.open(m.client_model)) : null,
        m.request_id ? button(tr("最近一次", "Latest"), () => requests({id:m.request_id}), "subtle") : null));
    const hideable = [402, 404, 410].includes(is.status) ? is.models.filter((m, i) => m.listed && is.models.findIndex(x => x.model === m.model) === i) : [];
    return row(is, title, advice(is),
      [el("ul", {class:"ov-models"}, rows.map(model)),
        is.models.length > SHOWN ? button(all ? tr("收起", "Show fewer") : tr("还有 " + (is.models.length - SHOWN) + " 个模型", (is.models.length - SHOWN) + " more"), () => { all ? opened.delete(key) : opened.add(key); draw(); }, "subtle") : null],
      hideable.length ? button(tr("从聊天目录隐藏", "Hide from chat") + (hideable.length > 1 ? " · " + hideable.length : ""), () => hide(hideable.map(m => ({provider:is.provider, model:m.model})))) : null,
      n ? button(tr("看请求", "Requests"), () => requests({status:is.status < 400 ? "err" : is.status, ...(is.provider ? {provider:is.provider} : {})})) : null);
  }

  function route(is) {
    const at = is.target && nameOf(is.target.provider), name = is.name;
    const [title, why] = {
      unlisted_target:() => [tr("路由 " + name + " 的目标不在 " + at + " 的模型列表里", "Route " + name + " points to a model " + at + " does not list"), is.target.upstream],
      retired_target:() => [tr("路由 " + name + " 的目标已经下线", "Route " + name + " points to a retired model"), at + " · " + is.target.upstream],
      stale_bindings:() => [tr("路由 " + name + " 指向已经删除的后端", "Route " + name + " points to a removed backend"), ""],
      empty_manual:() => [tr("路由 " + name + " 没有任何成员", "Route " + name + " has no members"), ""],
      excluded:() => [tr("路由 " + name + " 的后端都被排除了", "Route " + name + " excludes every backend"), ""]
    }[is.problem]?.() || [tr("路由 " + name + " 没有可用的目标", "Route " + name + " has no usable target"), tr("它的后端已停用或没有密钥。", "Its backends are off or have no key.")];
    return row(is, title, why, null, button(tr("修改路由", "Edit route"), () => routingView.open(name)));
  }

  function cap(is) {
    const c = is.cap, [kind, subject] = [c.subject.slice(0, c.subject.indexOf(":")), c.subject.slice(c.subject.indexOf(":") + 1)];
    const inUSD = c.usd > 0 && c.spent_usd / c.usd >= (c.tokens > 0 ? c.spent_tokens / c.tokens : 0);
    const share = Math.floor((inUSD ? c.spent_usd / c.usd : c.spent_tokens / c.tokens) * 100);
    const used = inUSD ? formatUSD(c.spent_usd) + " / " + formatUSD(c.usd) : tokens(c.spent_tokens) + " / " + tokens(c.tokens) + " tok";
    const when = new Date(c.resets_at).toLocaleString(state.lang === "zh" ? "zh-CN" : "en-GB", {month:"numeric", day:"numeric", hour:"2-digit", minute:"2-digit", hour12:false});
    const who = kind === "caller" ? subject : tr("上游密钥 ", "Upstream key ") + subject.replace("#", " · ");
    return row(is, tr(who + (c.period === "day" ? " 今天" : " 本月") + "已用上限的 " + share + "%", who + " has used " + share + "% of its " + (c.period === "day" ? "daily" : "monthly") + " limit"),
      used + tr("，", ", ") + (share >= 100 ? tr("现在的请求会被拒绝，", "requests are refused now, ") : "") + when + tr(" 重新计算", " reset"), null,
      kind === "caller" ? button(tr("调整上限", "Change limit"), () => setView("connect/" + encodeURIComponent(subject)))
        : button(tr("看后端", "Backend"), () => openProvider(subject.split("#")[0])));
  }

  const ISSUES = {
    failures, route, cap,
    cooling:is => row(is, tr(nameOf(is.provider) + " 正在冷却，还有 " + left(is.seconds), nameOf(is.provider) + " is cooling down for " + left(is.seconds)),
      [is.detail, tr("这段时间请求先走其他候选。", "Requests go to other candidates first until then.")].filter(Boolean).join(tr("。", ". ")), null,
      button(tr("立即重试", "Retry now"), () => clearCooldown(is.provider)), button(tr("看后端", "Backend"), () => openProvider(is.provider))),
    keys:is => row(is, tr(nameOf(is.provider) + " 的密钥都不能用", "No key of " + nameOf(is.provider) + " works"), is.detail, null,
      button(tr("查看密钥", "Keys"), () => openProvider(is.provider)), button(tr("立即重试", "Retry now"), () => clearCooldown(is.provider))),
    catalog:is => row(is, tr("取不到 " + nameOf(is.provider) + " 的模型列表", "Cannot read the model list of " + nameOf(is.provider)), is.detail, null,
      button(tr("重新获取", "Try again"), () => relist(is.provider))),
    lost:is => row(is, tr(is.requests + " 次请求在协议转换时丢了内容", "Translation left out content of " + plural(is.requests, "request")), "",
      [el("ul", {class:"ov-models"}, is.losses.map(l => el("li", null, el("span", {class:"mono", text:l.field}), el("span", {class:"ov-times", text:"×" + l.requests}),
        el("span", {class:"ov-said", text:parts.conversionText(l.reason), title:l.reason}), el("span", {class:"ov-acts"}, button(tr("最近一次", "Latest"), () => requests({id:l.request_id}), "subtle")))))],
      button(tr("看请求", "Requests"), () => requests({converted:"1"})))
  };

  function row(is, title, why, body, ...acts) {
    const bad = is.level === "err";
    return el("article", {class:"ov-issue"}, tag(bad ? "err" : "warn", bad ? tr("✕ 有问题", "✕ Broken") : tr("! 留意", "! Watch")),
      el("div", {class:"ov-text"}, el("h3", {text:title}), why ? el("p", {text:why}) : null), el("div", {class:"ov-acts"}, acts), body ? el("div", {class:"ov-body"}, body) : null);
  }

  function drawIssues() {
    const issues = data.issues;
    const head = el("div", {class:"ov-head"}, el("h2", {text:tr("需要处理", "Needs attention")}),
      el("span", {class:"sub", text:tr("看最近 24 小时 · ", "Last 24 hours · ") + new Date(loadedAt).toLocaleTimeString("en-GB") + tr(" 更新", " updated")}));
    put($("overviewIssues"), head, error ? el("p", {class:"ov-stale", role:"alert", text:tr("刷新失败，下面是上次的结果：", "Could not refresh; this is the last result: ") + error}) : null,
      issues.length ? issues.map(is => ISSUES[is.kind](is))
        : el("div", {class:"ov-fine"}, tag("ok", tr("✓ 一切正常", "✓ All good")), el("span", {class:"sub", text:tr("没有反复失败的请求，后端、路由和花费上限都没有问题。", "No request keeps failing, and the backends, routes and spend limits are fine.")})));
  }

  // ---- the week

  function drawWeek() {
    const {total, rows} = data.days;
    put($("overviewWeek"), el("div", {class:"ov-head"}, el("h2", {text:tr("最近 7 天", "Last 7 days")}), el("span", {class:"sub", text:tr("不含探活请求", "Health checks left out")})),
      el("div", {class:"rq-stats"}), el("div"));
    const [, stats, plot] = $("overviewWeek").children;
    parts.totals(stats, total, {requests:week({}), failed:week({status:"err"}), cost:week({group:"model"}), tokens:week({group:"caller"}), ttft:week({group:"provider"})});
    if (total.requests) parts.chart(plot, rows, "day", (from, to) => requests({from, to}));
  }

  const STATES = {ok:["ok", "✓ 可用", "✓ Ready"], cooling:["warn", "! 冷却中", "! Cooling"], keys_cooling:["err", "✕ 密钥不可用", "✕ Keys refused"]};
  function drawBackends() {
    const order = state.providers.map(p => p.id), at = b => { const i = order.indexOf(b.id); return i < 0 ? order.length : i; };
    const list = data.backends.slice().sort((a, b) => at(a) - at(b));
    const heads = [tr("后端", "Backend"), tr("状态", "State"), tr("请求", "Requests"), tr("失败", "Failed"), tr("首字 p50", "First token p50")];
    const of = why => data.off.filter(b => b.state === why).map(b => b.name).join(tr("、", ", "));
    const unset = of("no_credentials"), off = of("off");
    put($("overviewBackends"), el("div", {class:"ov-head"}, el("h2", {text:tr("后端", "Backends")}), el("span", {class:"sub", text:tr("最近 7 天", "Last 7 days")})),
      el("div", {class:"rq-scroll"}, el("table", {class:"rq-table"}, el("thead", null, el("tr", null, heads.map((h, i) => el("th", {class:i > 1 ? "r" : "", text:h})))),
        el("tbody", null, list.map(b => {
          const [cls, ...text] = STATES[b.state] || ["", b.state, b.state];
          return el("tr", rowProps(week({provider:b.id})), el("td", {text:b.name}), el("td", null, tag(cls, tr(...text) + (b.seconds ? " " + left(b.seconds) : ""))),
            el("td", {class:"r", text:b.requests ? formatCompactNum(b.requests) : "—"}), el("td", {class:"r" + (b.errors ? " bad" : ""), text:b.errors ? formatCompactNum(b.errors) : "—"}),
            el("td", {class:"r", text:b.ttft_p50_ms ? seconds(b.ttft_p50_ms) : "—"}));
        })))),
      unset || off ? el("p", {class:"sub"}, [unset && tr("没有配置密钥：", "No key set: ") + unset, off && tr("已停用：", "Turned off: ") + off].filter(Boolean).join(tr("。", ". ")) + tr("。", ".")) : null);
  }

  function drawModels() {
    const rows = data.models.filter(m => m.cost_usd > 0);
    $("overviewModels").hidden = !rows.length;
    put($("overviewModels"), el("div", {class:"ov-head"}, el("h2", {text:tr("花费最多的模型", "Models that cost most")}), el("span", {class:"sub", text:tr("最近 7 天", "Last 7 days")})),
      el("table", {class:"rq-table"}, el("thead", null, el("tr", null, [tr("模型", "Model"), tr("请求", "Requests"), tr("花费", "Cost")].map((h, i) => el("th", {class:i ? "r" : "", text:h})))),
        el("tbody", null, rows.map(m => el("tr", rowProps(week({model:m.key})), el("td", {class:"mono ov-model", text:m.key, title:m.key}), el("td", {class:"r", text:formatCompactNum(m.requests)}), el("td", {class:"r", text:formatUSD(m.cost_usd)}))))));
  }

  // The tab carries the number of issues, so other pages show it too.
  function drawBadge() {
    const n = data ? data.issues.length : 0, tab = document.querySelector('#mainNav [data-view="overview"]');
    put(tab, document.createTextNode(t("nav_overview")), n ? el("span", {class:"ov-badge" + (data.issues[0].level === "err" ? " err" : ""), text:String(n), "aria-label":tr(n + " 项需要处理", plural(n, "issue"))}) : null);
  }

  function draw() {
    drawBadge();
    if (state.view !== "overview") return;
    if (!data) { put($("overviewIssues"), el("p", {class:"sub", text:error || tr("加载中…", "Loading…")})); return; }
    const view = $("view-overview"), controls = () => [...view.querySelectorAll("button, tr.go")];
    const focused = controls().indexOf(document.activeElement);
    drawIssues(); drawWeek(); drawBackends(); drawModels();
    if (focused >= 0) controls()[focused]?.focus({preventScroll:true});
  }

  async function load() {
    const mine = ++revision, from = new Date();
    from.setHours(0, 0, 0, 0);
    from.setDate(from.getDate() - 6); // the same days the Requests page means by "last 7 days"
    let res;
    try {
      res = await apiJSON("/api/gateway/overview?" + new URLSearchParams({from:from.getTime(), tz:Intl.DateTimeFormat().resolvedOptions().timeZone || ""}));
    } catch (e) { res = {ok:false, data:{error:e.message}}; }
    if (mine !== revision) return;
    error = res.ok ? "" : res.data.error || "HTTP " + res.status;
    if (res.ok) [data, loadedAt] = [res.data, Date.now()];
    draw();
    // A cooldown that ends before the next refresh should not stay on the page until then.
    clearTimeout(timer);
    const ends = res.ok ? Math.min(...data.issues.map(is => is.seconds || Infinity)) * 1000 + 1500 : Infinity;
    if (ends < EVERY) timer = setTimeout(() => { if (!document.hidden) load(); }, ends);
  }

  const stale = () => !document.hidden && Date.now() - loadedAt >= EVERY - 1000;
  setInterval(() => { if (stale()) load(); }, EVERY);
  document.addEventListener("visibilitychange", () => { if (stale()) load(); });

  return {load, draw, enter:() => { draw(); if (stale()) load(); }};
};
})();
