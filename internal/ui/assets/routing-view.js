(() => {
"use strict";
window.createRoutingView = function ({el, apiJSON, state, t, showToast, setView, syncAll, openTester, facts, parts, formatCompactNum}) {
  const root = "/api/gateway/routing/", route = state.routing;
  const pane = document.querySelector("#routeDetailPane");
  const search = document.querySelector("#routingSearchInput");
  const tr = (zh, en) => state.lang === "zh" ? zh : en;
  const path = name => root + "names/" + encodeURIComponent(name);
  const pair = x => JSON.stringify([x.provider, x.upstream ?? x.model]);
  const label = x => x.provider + " → " + (x.upstream ?? x.model);
  const button = (text, onClick, cls = "") => el("button", {type:"button", class:"btn sm " + cls, text, onClick});
  const line = (...items) => el("div", {class:"rn-line"}, items);
  const small = text => el("span", {class:"sub", text});
  const alert = text => el("div", {class:"rn-notice warn", role:"alert", text});
  const field = (title, control) => el("label", {class:"rn-field"}, small(title), control);
  function select(values, value, change) {
    const node = el("select", {onChange:e => change?.(e.target.value)},
      values.map(v => el("option", Array.isArray(v) ? {value:v[0],text:v[1]} : {value:v,text:v})));
    if (value != null) node.value = value;
    return node;
  }
  function toggle(title, checked, change) {
    return el("label", {class:"rn-toggle"}, el("input", {type:"checkbox", checked, onChange:e => change(e.target.checked)}), title);
  }
  function safe(fn) {
    return async (...args) => {
      try { await fn(...args); } catch (e) { showToast(e.message); }
    };
  }
  async function read(url, opts) {
    const res = await apiJSON(url, opts);
    if (!res.ok) throw Error(res.data.error || "HTTP " + res.status);
    return res.data;
  }
  let groups = [], names = [], detail, draft, etag, notice, preview, generation = 0, saving = false;
  const opened = new Set();
  const dirty = () => detail && JSON.stringify(detail.config) !== JSON.stringify(draft);
  const canLeave = () => !saving && (!dirty() || confirm(tr("放弃未保存的修改？","Discard unsaved changes?")));
  function open(name) {
    if (!canLeave()) return;
    route.creating = false;
    notice = "";
    route.selected = name;
    setView("routing");
  }
  function item(x) {
    const others = x.providers.length - 1;
    return el("button", {type:"button",class:"rn-item"+(x.name === route.selected && !route.creating ? " current":""),onClick:() => open(x.name)},
      el("i", {class:x.problem ? "warn":""}), el("span",{class:"rail-item-name",title:x.name,text:x.name}),
      el("span",{class:"sub",title:x.providers.join(", "),text:(x.preferred?.provider || "—")+(others > 0 ? " +"+others:"")}));
  }
  function rail() {
    const q = search.value.trim().toLowerCase();
    const section = (title, rows) => el("div", null, el("div", {class:"rail-group",text:title+" · "+rows.length}), rows.map(item));
    // Folded sections stay as the reader left them when the list is drawn again.
    const fold = (id, cls, summary, children) => el("details",{class:cls,open:opened.has(id),
      onToggle:e => opened[e.currentTarget.open ? "add":"delete"](id)},summary,children);
    const found = q ? names.filter(x => [x.name,...x.providers].some(value => value.toLowerCase().includes(q))) : names;
    document.querySelector("#routesRailCount").textContent = found.length;
    // A name served by several backends is listed under each of them.
    const backends = [...new Set(names.flatMap(x => x.providers))].sort();
    document.querySelector("#routesRailList").replaceChildren(...(q ? [section(tr("搜索结果","Results"),found)] : [
      fold("",null,el("summary",{class:"rail-group",text:tr("全部模型 · 按后端","All models by backend")+" · "+names.length}),backends.map(id => {
        const rows = names.filter(x => x.providers.includes(id));
        return fold(id,"rn-backend",el("summary",null,el("b",{text:id}),small(String(rows.length))),rows.map(item));
      })),
      ...groups.map(([title, rows]) => section(title,rows))]));
  }
  search.oninput = rail;
  function catalog(rows) {
    const foot = document.querySelector("#routesRailFoot");
    const ready = rows.filter(x => x.enabled && ["fresh","stale"].includes(x.state));
    const oldest = Math.floor(Math.max(0,...ready.map(x => x.snapshot_age_seconds || 0))/60);
    const when = x => x ? new Date(x).toLocaleString() : "—";
    const row = x => el("div", {class:"rn-catalog"}, line(el("b",{text:x.id}),x.state,small(x.models+" · "+Math.floor(x.snapshot_age_seconds/60)+" min")),
      x.last_error && alert(x.last_error), small(tr("刷新 ","Refresh ")+when(x.last_refresh_at)),
      small(tr("重试 ","Retry ")+when(x.next_retry_at)+" · "+tr("失败 ","Failures ")+x.failures+(x.refreshing?" ↻":"")));
    foot.hidden = false;
    foot.replaceChildren(el("details",null,el("summary",{text:tr(ready.length+" 家就绪 · 最旧 "+oldest+" 分钟",ready.length+" ready · oldest "+oldest+" min")}),rows.map(row)),
      ...rows.filter(x => x.failures || ["cold","unavailable"].includes(x.state)).map(row));
  }
  const render = safe(async () => {
    if (state.view !== "routing") return;
    const id = ++generation;
    if (detail && route.selected && route.selected !== detail.entry.name) {
      detail = draft = null;
      pane.replaceChildren(small(tr("加载中…","Loading…")));
    }
    document.querySelector("#newAliasBtn").textContent = tr("+ 新建名字","+ New name");
    search.placeholder = tr("搜索模型名或后端…","Search names or backends…");
    const titles = [tr("我的别名","My aliases"),tr("已调整","Adjusted"),tr("多后端","Multiple backends"),tr("有问题","Problems")];
    const data = await Promise.all(["aliases","auto","multi","problems","all"].map(view => read(root+"names?view="+view)).concat(read(root+"catalog")));
    if (id !== generation) return;
    facts.load().then(fresh => { if (fresh && detail && state.view === "routing" && !route.creating) draw(); });
    groups = titles.map((title,i) => [title,data[i].names]);
    names = data[4].names;
    catalog(data[5].providers);
    if (route.creating) return rail();
    route.selected ||= groups.find(([,rows]) => rows.length)?.[1][0].name || "";
    rail();
    if (!route.selected) return pane.replaceChildren(small(tr("搜索模型或新建名字","Search or create a name")));
    if (detail?.entry.name === route.selected && dirty()) return draw();
    const res = await apiJSON(path(route.selected));
    if (id !== generation || dirty()) return;
    if (!res.ok) return pane.replaceChildren(alert(notice || res.data.error || "HTTP "+res.status));
    load(res);
  });
  function load(res) {
    detail = res.data;
    route.selected = detail.entry.name; // the name asked for may be another spelling of it
    etag = res.etag;
    draft = structuredClone(detail.config);
    preview = null;
    draw();
  }
  function member(x) {
    return {provider:x.provider,model:x.upstream ?? x.model,reasoning_effort:x.effort || x.reasoning_effort || ""};
  }
  function insert(cfg, x, at, mode) {
    if (!cfg.members.length && mode === "auto") cfg.discovery = "auto";
    cfg.excludes = cfg.excludes.filter(p => p !== x.provider);
    const current = cfg.members.find(y => pair(x) === pair(y));
    cfg.members = cfg.members.filter(y => y !== current);
    cfg.members.splice(at,0,current || member(x));
  }
  const save = safe(async (name, config, rev) => {
    if (saving) return;
    saving = true;
    try {
      const res = await apiJSON(path(name), {method:config ? "PUT":"DELETE",headers:{"If-Match":rev,"Content-Type":"application/json"},body:config ? JSON.stringify(config):undefined});
      if (!res.ok && res.status !== 412) throw Error(res.data.error || "HTTP "+res.status);
      detail = draft = null;
      notice = res.status === 412 ? tr("配置已被其他地方修改，已重新加载。","Configuration changed elsewhere. Reloaded.") : "";
      showToast(notice || tr("已保存","Saved"));
      route.creating = false;
      route.selected = config || notice ? name : "";
      if (res.ok && config) load(res);
      else pane.replaceChildren(small(notice || tr("加载中…","Loading…")));
      search.value = "";
      setView("routing");
      await syncAll();
    } finally { saving = false; }
  });
  function memberInputs(provider, model, submit, title) {
    const input = el("input",{placeholder:tr("上游模型","Upstream model"),value:model,list:"rn-models",required:true});
    const list = el("datalist",{id:"rn-models"});
    const backend = select(state.providers.map(p => p.id),provider || null,refresh);
    function refresh() {
      const p = state.providers.find(x => x.id === backend.value);
      list.replaceChildren(...(p?.models || p?.model_entries?.map(x => x.id) || []).map(value => el("option",{value})));
    }
    refresh();
    return line(field(tr("后端","Backend"),backend), field(tr("模型","Model"),input), list,
      button(title,safe(() => {
        if (!input.value.trim() || !backend.value) throw Error(tr("请选择后端并填写模型","Enter a backend and model"));
        return submit(member({provider:backend.value,model:input.value.trim()}));
      }),"primary"));
  }
  function create(provider = "", model = "", named = "") {
    if (!canLeave()) return;
    route.creating = true;
    detail = draft = null;
    setView("routing");
    const name = el("input",{placeholder:tr("自定义名字","Custom name"),value:named});
    let discovery = "manual";
    pane.replaceChildren(el("section",{class:"card panel rn-panel"},el("h2",{text:tr("新建名字","New name")}),
      field(tr("名字","Name"), name),memberInputs(provider,model,async m => {
        const n = name.value.trim();
        if (!n) return name.focus();
        const res = await apiJSON(path(n));
        if (res.ok) throw Error(tr("名字已存在，请在详情中编辑","Name exists. Edit it in the detail panel."));
        if (res.status !== 404 || !res.etag) throw Error(res.data.error);
        await save(n,{discovery,strategy:"failover",members:[m],excludes:[]},res.etag);
      },tr("创建","Create")), toggle(autoText(),false,on => discovery = on ? "auto":"manual"),
      small(customText()),button(tr("取消","Cancel"),() => open(route.selected))));
    name.focus();
  }
  document.querySelector("#newAliasBtn").onclick = () => create();
  const addToRoute = safe(async (name, provider, model, first = false) => {
    if (!name) return create(provider,model);
    if (!canLeave()) return;
    const res = await apiJSON(path(name));
    if (!res.ok) throw Error(res.data.error);
    const cfg = res.data.config, x = {provider,model};
    if (!first && cfg.members.some(m => pair(m) === pair(x))) return open(name);
    insert(cfg,x,first ? 0 : cfg.members.length,res.data.entry.mode);
    await save(name,cfg,res.etag);
  });
  // propose opens name with the target from exchanged for another model of its backend, as an unsaved draft.
  const propose = safe(async (name, from, model) => {
    if (!canLeave()) return;
    const res = await apiJSON(path(name));
    if (res.status === 404) return create(from.provider,model,name);
    if (!res.ok) throw Error(res.data.error);
    route.creating = false;
    route.selected = name;
    notice = "";
    load(res);
    const targets = (detail.entry.targets || []).map(x => pair(x) === pair(from) ? {provider:from.provider,model} : x);
    draft.members = targets.filter((x,i) => targets.findIndex(y => pair(y) === pair(x)) === i).map(member);
    draft.discovery = "manual";
    draw();
    setView("routing");
  });
  const autoText = () => tr("自动加入目录中新出现的同名后端","Automatically include new same-name backends");
  const customText = () => tr("自定义名字默认只使用手动添加的成员。","Custom names use manual members by default.");

  function previewPanel() {
    const alertIfCatalogDiffers = candidate => {
      const notice = facts.catalogNotice(candidate);
      return notice ? alert(notice) : null;
    };
    const key = select([["",tr("不受限","Unrestricted")]],"");
    const protocol = select(["openai-chat","openai-responses","anthropic","gemini"].map(id => [id, facts.proto(id)]));
    const kind = select(["chat","embedding","rerank"]);
    const backend = select([["",tr("默认","Default")],...state.providers.map(p => p.id)]);
    const flags = {};
    const output = el("div",{class:"rn-trace","aria-live":"polite"});
    const stages = ["模型权限","名字查询","后端","操作类型","聊天目录","后端权限","联网搜索","健康分组","路由策略","能力","联网分层","亲和"];
    let sequence = 0;
    const run = safe(async () => {
      const current = ++sequence;
      const body = {name:detail.entry.name,key_id:Number(key.value)||null,protocol:protocol.value,kind:kind.value,provider:backend.value,...flags};
      const result = await read(root+"preview",{method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify(body)});
      if (current !== sequence) return;
      output.replaceChildren(...result.plan.candidates.map((x,i) => line(el("b",{text:"#"+(i+1)+" "+label(x)}),
        x.upstream_protocol && small(facts.proto(body.protocol)+" → "+facts.proto(x.upstream_protocol)+
          (x.route === "passthrough" ? tr(" · 直传"," · direct") : tr(" · 转换"," · translated"))),
        x.protocol_reason && small(facts.protocolReason(x.protocol_reason)), alertIfCatalogDiffers(x))),
        ...(result.error ? [alert(errorText(result.error))] : []),
        ...result.trace.map(d => line(small(d.stage+" · "+tr(stages[d.stage],d.stage_name.replaceAll("_"," "))),
          d.target.provider ? label(d.target) : "",el("span",{class:"tag",text:d.outcome}),d.reason,small(d.detail || ""))));
    });
    safe(async () => {
      const data = await read("/api/gateway/keys");
      for (const k of data.keys || []) if (k.id) key.append(el("option",{text:k.name,value:k.id}));
    })();
    return el("section",{class:"card panel rn-panel"},line(el("h3",{text:tr("路由预演","Preview")}),small(tr("使用已保存配置 · 不消耗探测、不改变轮询","Saved configuration · no probe or rotation changes"))),
      line(field(tr("密钥","Key"),key),field(tr("协议","Protocol"),protocol),field(tr("类型","Kind"),kind),field(tr("指定后端","Override"),backend)),
      line(["text_chat","stream","tools","images","web_search"].map(k => toggle(k,false,on => {
        flags[k] = on;
        if (k === "text_chat") {
          if (on) { kind.value = "chat"; protocol.value = "openai-chat"; }
          kind.disabled = protocol.disabled = on;
        }
      })),button(tr("运行预演","Run preview"),run,"primary")),output);
  }
  const errorText = e => e ? e.code+" · "+e.message : tr("无候选","No candidates");
  function orderTable() {
    const candidates = detail.plan.candidates;
    const mode = draft.discovery || detail.entry.mode;
    const rows = dirty() ? [...draft.members] : [...candidates];
    const has = x => rows.some(y => pair(y) === pair(x));
    for (const x of [...draft.members,...(detail.entry.targets || [])]) {
      if (!has(x) && (x.model || (mode === "auto" && x.source === "catalog" && !draft.excludes.includes(x.provider)))) rows.push(x);
    }
    const move = (from,to) => {
      if (from === to) return;
      const next = rows.slice();
      next.splice(to,0,...next.splice(from,1));
      // A catalog target can only follow other explicit members.
      const last = Math.max(to,...draft.members.map(m => next.findIndex(x => pair(x) === pair(m))));
      for (const [i,x] of next.slice(0,last+1).entries()) insert(draft,x,i,mode);
      draw();
    };
    function row(x,i) {
      const m = draft.members.find(y => pair(y) === pair(x));
      const model = x.model || x.upstream;
      const decisions = detail.trace.filter(d => pair(d.target) === pair(x));
      const health = decisions.filter(d => d.stage >= 2 && d.stage <= 7);
      const trace = health.find(d => d.outcome === "skipped") || health.at(-1);
      const adjustments = decisions.filter(d => d.stage >= 9 && d.stage <= 11 &&
        ["demoted", "promoted"].includes(d.outcome));
      const week = facts.week(x.provider,model);
      const opts = detail.effort_options[x.provider]?.[model];
      const cell = (...items) => el("td",null,items);
      const pin = () => { insert(draft,x,0,mode); draw(); };
      const remove = () => {
        if (m) {
          draft.members.splice(draft.members.indexOf(m),1);
          if (!draft.members.length && mode === "manual") draft.discovery = "manual";
        } else draft.excludes.push(x.provider);
        draw();
      };
      const grip = el("button",{type:"button",class:"rn-grip",title:tr("拖动排序，或按上下键","Drag or use arrow keys"),
        onKeydown:e => {
          if (["ArrowUp","ArrowDown"].includes(e.key)) {
            e.preventDefault();
            move(i,Math.min(rows.length-1,Math.max(0,i+(e.key === "ArrowUp"?-1:1))));
          }
        },text:"⠿ "+(!dirty() && i>=candidates.length ? "–":i+1)});
      const node = el("tr",{draggable:true,onDragstart:e => {
        e.dataTransfer.setData("application/x-nexus-row",String(i));
        e.dataTransfer.effectAllowed = "move";
      },onDragover:e => {e.preventDefault();e.currentTarget.classList.add("over");},
      onDragleave:e => e.currentTarget.classList.remove("over"),onDrop:e => {
        e.preventDefault();
        node.classList.remove("over");
        const from = e.dataTransfer.getData("application/x-nexus-row");
        if (from && rows[from]) move(Number(from),i);
      }},cell(grip),cell(el("b",{text:x.provider})),cell(el("span",{class:"mono",text:model})),
      cell(m ? tr("固定","Member"):tr("自动","Catalog")),
      cell(line(el("span",{class:"tag"+(trace?.reason === "healthy"?" ok":""),text:trace?.reason || "—",title:trace?.detail}),
        adjustments.map(d => el("span",{class:"tag",title:d.detail,
          text:(d.outcome === "demoted" ? tr("降级：","Demoted: ") : tr("提升：","Promoted: "))+d.reason})))),
      cell(week ? el("button",{type:"button",class:"link-num",title:tr("看这些请求","Open these requests"),
        onClick:() => setView("requests?"+new URLSearchParams({range:"7d",provider:x.provider,upstream:model})),
        text:formatCompactNum(week.requests)+" · "+Math.floor(100*(week.requests-week.errors)/week.requests)+"% · "+parts.seconds(week.avg_latency_ms)}) : "—"),
      cell(facts.checkTag([[x.provider,model]]) || "—"),
      cell(m && opts ? select([["",tr("默认","Default")],...opts.filter(Boolean)],m.reasoning_effort,value => {m.reasoning_effort=value;draw();}) : m?.reasoning_effort || "—"),
      cell(line(button(tr("固定在前","Pin first"),pin),m ? button(tr("移除成员","Remove"),remove) :
        !draft.members.some(y => y.provider === x.provider) && button(tr("排除","Exclude"),remove))));
      return node;
    }
    return el("div",{class:"rn-scroll"},el("table",{class:"rn-table"},
      el("thead",null,el("tr",null,["#",tr("后端","Backend"),tr("上游模型","Upstream"),tr("来源","Source"),tr("状态","Status"),
        tr("7 天请求 · 成功率 · 平均耗时","7 days: requests · OK · average time"),tr("体检","Checkup"),tr("推理强度","Effort"),tr("操作","Actions")].map(text => el("th",{text})))),
      el("tbody",null,rows.map(row))));
  }
  function draw() {
    const {entry,problem,plan,error} = detail, name = entry.name, first = plan.candidates[0];
    const mode = draft.discovery || entry.mode;
    const problems = {
      empty_manual:tr("手动名字没有成员","Manual name has no members"),
      excluded:tr("后端均已排除","All backends excluded"),
      unavailable:tr("所有目标均不可用","No available targets"),
      stale_bindings:tr("存在指向已删除后端的绑定","Bindings to removed backends")
    };
    const cleanup = safe(async () => {
      if (!canLeave() || !confirm(tr("清理所有名字的失效绑定？","Clean stale bindings across all names?"))) return;
      const result = await read(root+"cleanup",{method:"POST"});
      showToast(tr("已清理 ","Removed ")+result.deleted);
      detail = draft = null;
      await syncAll();
    });
    const strategies = ["failover","pinned","rotate","usage","fastest"].map(k => [k,t("strategy_"+k)]);
    const menu = el("details",{class:"rn-menu"},el("summary",{class:"btn sm",text:"⋯"}),
      button(tr("删除配置（回到纯发现）","Delete configuration (reset to discovery)"),() => {
        if (confirm(tr("确认删除配置？ ","Delete configuration? ")+name)) save(name,null,etag);
      }));
    const suggestions = (detail.similar || []).filter(x => !draft.members.some(m => pair(m) === pair(x)));
    const header = line(el("h2",{class:"mono",text:name}),el("span",{class:"tag",text:mode === "auto"?tr("自动","Auto"):tr("手动","Manual")}),
      select(strategies,draft.strategy,value => {draft.strategy=value;draw();}),el("span",{style:"flex:1"}),
      button(tr("试用","Try"),() => openTester({model:name})),
      button(tr("预演","Preview"),() => {preview=preview?null:previewPanel();draw();},"primary"),entry.origin !== "discovered" && menu);
    const banner = first ? el("div",{class:"rn-notice",text:tr("正常 · 请求先到 #1 ","First target · #1 ")+label(first)}) : alert(errorText(error));
    const panel = el("section",{class:"card panel rn-panel"},header,notice && alert(notice),banner,
      problem && line(alert(problems[problem] || problem),problem === "stale_bindings" && button(tr("清理失效绑定","Clean stale bindings"),cleanup)),
      line(el("h3",{text:dirty()?tr("草稿顺序","Draft order"):tr("实际顺序","Serving order")}),
        small(dirty()?tr("横幅及状态仍为已保存的计划","Banner and status reflect the saved plan"):tr("拖动排序 · 拖动自动行会固定成员","Drag to reorder · dragged catalog rows become members"))),
      orderTable(),draft.excludes.length > 0 ? line(small(tr("已排除","Excluded")),draft.excludes.map((id,i) =>
        button(id+" · "+tr("恢复","Restore"),() => {draft.excludes.splice(i,1);draw();}))) : null,
      toggle(autoText(),mode === "auto",on => {draft.discovery=on?"auto":"manual";draw();}),
      !entry.spellings?.length && !entry.targets?.some(x => x.source === "catalog") && small(customText()),
      el("details",null,el("summary",{text:tr("添加成员","Add member")}),memberInputs("","",x => {
        insert(draft,x,draft.members.length,mode);draw();
      },tr("加入","Add"))),
      suggestions.length ? el("div",{class:"rn-trace"},small(tr("同类模型 · 仅建议","Similar models · suggestions only")),
        suggestions.map(x => line(label(x),button(tr("加入","Add"),() => {insert(draft,x,draft.members.length,mode); draw();})))):null);
    pane.replaceChildren(panel);
    if (dirty()) pane.append(el("div",{class:"card rn-save"},tr("有未保存的修改","Unsaved changes"),
      button(tr("放弃","Discard"),() => {draft=structuredClone(detail.config);draw();}),
      button(tr("保存","Save"),() => save(name,draft,etag),"primary")));
    if (preview) pane.append(preview);
  }
  return {render,addToRoute,open,propose};
};
})();
