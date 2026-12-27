(() => {
  "use strict";

  window.createConnectView = function ({ el, apiJSON, state, facts, copyText, t, keyCap, setView, syncConnectHash, onChange }) {
    const { HARNESSES, protocols, cliChecks, accessNotes, filterClients, makeGuide, inferClient, validModel, endpoint: addresses, PLACEHOLDER,
      reviewDate, statuses, reviews, matchesStatus, catalogGroups, catalogSections } = window.NexusConnectGuide;
    const tr = (zh, en) => state.lang === "zh" ? zh : en;
    const label = (id, text) => el("label", { for: id, text });
    const button = (text, onClick, cls = "subtle") => el("button", { type: "button", class: "btn sm " + cls, text, onClick });
    const hint = (text, warn = false) => el("p", { class: "guide-hint" + (warn ? " warn-text" : ""), text });
    const client = id => HARNESSES.find(h => h.id === id);
    const short = id => protocols[id]?.short || id;
    const groupTitle = group => tr(...catalogGroups[group]);
    const statusName = h => tr(...statuses[reviews[h.id].status]);

    function statusTag(h) {
      return el("span", { class: "client-status", "data-status": reviews[h.id].status, text: statusName(h) });
    }

    function reviewLine(h) {
      const { source, note, alternative } = reviews[h.id];
      const target = client(alternative);
      return el("div", { class: "client-review" }, statusTag(h),
        el("span", { text: tr(...note) }),
        source && el("a", { class: "guide-docs", href: source, target: "_blank", rel: "noopener noreferrer",
          text: tr("状态依据 ↗", "Evidence ↗") }),
        target && el("a", { class: "guide-docs", href: "#connect?client=" + target.id,
          text: tr("查看 ", "View ") + target.name + " →" }));
    }

    function addressIssue(h, origin, wire) {
      const { protocol, hostname } = new URL(origin);
      const loopback = hostname === "localhost" || hostname === "[::1]" || /^127(?:\.\d{1,3}){3}$/.test(hostname);
      if (h.remote && (protocol !== "https:" || loopback || /^(10\.|192\.168\.|172\.(1[6-9]|2\d|3[01])\.|\[f[cd])|\.local$/.test(hostname))) {
        return tr("此客户端需要公网 HTTPS 地址。请修改示例地址，保持管理端口私有。", "This client needs public HTTPS. Edit the example URL and keep the admin port private.");
      }
      const agy = h.id === "cc-switch" && ["gemini", "openai-chat"].includes(wire);
      if ((h.secure || agy) && protocol !== "https:" && !loopback) {
        return tr("此客户端只允许本机使用 HTTP。请填入客户端可访问的 HTTPS 根地址。", "This client permits HTTP only on loopback. Enter a reachable HTTPS root URL.");
      }
      return "";
    }

    function picker(id, value, select, optional = false) {
      return el("select", { id, onChange: e => select(e.target.value) },
        optional && el("option", { value: "", text: tr("选择客户端或稍后配置", "Choose a client or set up later") }),
        catalogSections(HARNESSES).map(([group, entries]) => el("optgroup", { label: groupTitle(group) },
          entries.map(h => el("option", { value: h.id, selected: h.id === value,
            text: group === "legacy" ? h.name + " · " + statusName(h) : h.name })))));
    }

    function segments(title, entries, active, choose) {
      return el("div", { class: "seg", role: "group", "aria-label": title }, entries.map(([id, text]) =>
        el("button", { type: "button", class: "seg-btn" + (active === id ? " on" : ""),
          "aria-pressed": String(active === id), "data-value": id, text, onClick: () => choose(id) })));
    }

    function snippet(block, copy) {
      return el("div", { class: "guide-snippet" },
        el("div", { class: "guide-snippet-head" }, el("b", { text: block.label }),
          button(t("btn_copy"), () => copyText(copy ? copy() : block.code))),
        el("pre", { class: "code-block", tabindex: 0 }, el("code", { text: block.code })));
    }

    function link(href) {
      return href && el("a", { class: "guide-docs", href, target: "_blank", rel: "noopener noreferrer",
        text: tr("配置参考 ↗", "Reference ↗") });
    }

    // The catalog and new-key form share the same read-only template. No key is ever interpolated here.
    function template(draft, sync) {
      const id = draft.tool, h = client(id);
      const box = el("div", { class: "guide-sample" });
      function show(protocol, clicked = false) {
        draft.protocol = protocol;
        if (clicked) sync?.();
        const issue = addressIssue(h, location.origin, protocol);
        const guide = makeGuide({ id, protocol, origin: issue ? "https://nexus.example.com" : location.origin, model: "YOUR_MODEL", lang: state.lang });
        const checked = cliChecks[id], live = checked?.live?.[protocol];
        const evidence = live ? tr("流式与工具回传通过", "Streaming and tool round trip verified") + " · " + checked.version + " · " + live.join(" / ")
          : id === "sdk" ? tr("已验证 SDK 工具调用 · 模拟上游", "SDK tool calls verified with a simulated upstream") : checked?.protocols.includes(protocol)
          ? tr("本机实测 · ", "Local CLI test · ") + checked.version + tr(" · 模拟上游", " · simulated upstream")
          : tr("未做端到端实测", "No end-to-end test");
        const bar = el("div", { class: "guide-bar" },
          segments(tr("协议", "Protocol"), h.protocols.map(p => [p, short(p)]), protocol, p => show(p, true)),
          el("span", { class: "guide-bar" }, el("span", { class: "guide-evidence", text: evidence }), link(guide.source)));
        box.replaceChildren(reviewLine(h), bar, hint(guide.setup), ...(issue ? [hint(issue, true)] : []),
          ...guide.examples.config.map(b => snippet(b)),
          ...(h.context ? [hint(tr("上下文窗口示例为 8192，请按所选模型的实际限制调整。", "The example uses 8192 tokens. Check the real model limit."))] : []),
          ...(guide.note ? [hint(guide.note)] : []),
          ...(guide.verify ? [snippet({ label: tr("在客户端验证", "Verify in client"), code: guide.verify })] : []),
          hint(tr("替换占位符后再发起验证。实际请求可能计费。", "Replace the placeholders before testing. Actual requests may incur charges.")));
        if (clicked) bar.querySelector(".on").focus({ preventScroll: true });
      }
      show(draft.protocol || h.protocols[0]);
      return box;
    }

    function sample(draft) {
      return el("details", { class: "guide-sample-wrap" },
        el("summary", { text: tr("预览配置模板 · 无需签发", "Preview template without issuing a key") }), template(draft));
    }

    let lastTile;
    function restoreTile(id) {
      // A migration link can lead outside the current filter. Return to the original tile.
      const previous = lastTile;
      lastTile = null;
      id = previous?.id || id;
      const tile = document.querySelector('#clientDirectory [data-client="' + id + '"]');
      if (!tile) {
        document.getElementById("clientSearch")?.focus();
        return;
      }
      if (previous) window.scrollTo(0, previous.y);
      const rect = tile.getBoundingClientRect();
      if (rect.top < document.querySelector(".top").offsetHeight || rect.bottom > window.innerHeight) tile.scrollIntoView({block:"center"});
      tile.focus({preventScroll:true});
    }

    function directory(tabs, root, named, startNewKey) {
      const { browse, catalog: c, loaded } = state.keys;
      const h = client(c.tool);
      const returnToGrid = () => setView("connect?clients");
      const modes = [["keys", tr("密钥与配置", "Keys & setup") + (loaded ? " · " + named.length : "")],
        ["clients", tr("客户端目录", "Client directory") + " · " + HARNESSES.length]];
      tabs.replaceChildren(segments(tr("接入方式", "Connect"), modes, browse ? "clients" : "keys", page => {
        if (page === "keys" && browse) setView("connect?keys");
        if (page === "clients" && (!browse || h)) returnToGrid();
      }));
      root.replaceChildren();
      if (!browse) return;
      const create = button(t("btn_new_access"), () => startNewKey(c.tool, c.protocol), "primary");
      create.disabled = !loaded;
      if (state.keys.loadError) tabs.append(hint(tr("密钥列表读取失败，仍可浏览模板。", "Key list unavailable. Templates remain available."), true));
      if (h) {
        const use = button(tr("用此密钥配置", "Use key"), () => {
          const name = select.value;
          if (!name) return;
          state.keys.guides[name] = { ...state.keys.guides[name], id: h.id, protocol: c.protocol, mode: "config" };
          state.keys.open.setup = true;
          setView("connect/" + encodeURIComponent(name));
        }, "primary");
        use.disabled = true;
        const active = named.filter(k => !k.disabled);
        const select = el("select", { id: "directoryKey", "aria-label": tr("已启用的密钥", "Enabled key"), onChange: () => { use.disabled = !select.value; } },
          el("option", { value: "", text: tr("选择已启用的密钥", "Choose an enabled key") }),
          active.map(k => el("option", { value: k.name, text: k.name })));
        if (active.length) create.classList.remove("primary");
        const back = button(tr("← 返回目录", "← All clients"), returnToGrid, "client-back");
        back.setAttribute("aria-keyshortcuts", "Escape");
        back.append(el("kbd", { text: "Esc" }));
        root.append(el("div", { class: "card panel client-preview" },
          el("div", { class: "client-preview-head" }, back, el("h2", { text: h.name })),
          el("div", { class: "client-actions" }, active.length ? [select, use] : null, create),
          hint(tr("模板中的 YOUR_MODEL 和 YOUR_NEXUS_KEY 是占位符。选择密钥可以查看已授权的模型并预演路由。", "YOUR_MODEL and YOUR_NEXUS_KEY are placeholders. Select a key to see allowed models and preview routing.")),
          template(c, syncConnectHash)));
      } else {
        tabs.append(create);
        root.append(clientGrid(c));
      }
    }

    function clientGrid(c) {
      const search = el("input", { id: "clientSearch", type: "search", autocomplete: "off", spellcheck: "false",
        value: c.search, "aria-label": tr("搜索客户端", "Search clients"),
        placeholder: tr("搜索工具或别名，如 omp、dsh", "Search by name or alias, e.g. omp"),
        onInput: e => { c.search = e.target.value; draw(); } });
      const count = el("span", { class: "client-count", "aria-live": "polite" });
      const results = el("div", { class: "client-results" });
      const statusLabels = {
        priority: groupTitle("priority"), changes: tr("维护变动与旧版", "Changes & legacy"),
        ...Object.fromEntries(Object.entries(statuses).map(([id, names]) => [id, tr(...names)]))
      };
      const option = value => el("option", { value, text: statusLabels[value] });
      const status = el("select", { id: "clientStatus", "aria-label": tr("筛选跟进级别或维护状态", "Filter by priority or maintenance status"),
        onChange: e => { c.status = e.target.value; draw(); } },
        el("option", { value: "", text: tr("全部状态", "All statuses") }),
        option("priority"), option("changes"),
        el("optgroup", { label: tr("维护状态", "Maintenance status") }, Object.keys(statuses).map(option)));
      status.value = c.status || "";
      const changes = el("button", { type: "button", class: "client-changes", onClick: () => {
        c.status = status.value = c.status === "changes" ? "" : "changes";
        draw();
      } });
      const wires = [["", tr("全部协议", "All protocols")], ...Object.keys(protocols).map(p => [p, short(p)])];
      const filter = segments(tr("筛选协议", "Filter by protocol"), wires, c.filter, protocol => {
        c.filter = protocol;
        filter.querySelectorAll("button").forEach(b => {
          const selected = b.dataset.value === protocol;
          b.classList.toggle("on", selected);
          b.setAttribute("aria-pressed", String(selected));
        });
        draw();
      });
      const tested = tr("CLI 已实测，模拟与真实上游见详情", "CLI tested · see details for simulated or live coverage");
      const conditional = tr("需核对账号、地址或版本限制", "Check account, address or version requirements");
      function tile(h, showReason) {
        const check = (!c.filter || cliChecks[h.id]?.protocols.includes(c.filter)) && cliChecks[h.id];
        const condition = h.remote || h.secure || h.conditional;
        const protocol = c.filter || h.protocols[0];
        const evidence = check?.live?.[protocol] ? tr("已验证流式输出和工具回传", "Streaming and tool round trip verified") : tr("模拟上游实测", "Tested with a simulated upstream");
        return el("a", { class: "client-tile", "data-client": h.id, href: "#connect?" + new URLSearchParams({ client: h.id, protocol }),
          onClick: e => { if (!e.metaKey && !e.ctrlKey && !e.shiftKey && !e.altKey) lastTile = {id:h.id, y:window.scrollY}; } },
          el("div", { class: "client-name" }, el("span", { text: h.name }),
            check ? el("span", { class: "client-check", role: "img", title: evidence + " · " + check.version, "aria-label": evidence, text: "✓" }) :
              condition && el("span", { class: "client-limit", title: conditional, text: tr("有条件", "Conditional") }),
            reviews[h.id].status !== "active" && statusTag(h)),
          showReason && el("span", { class: "client-reason", text: tr(...reviews[h.id].note) }),
          el("div", { class: "client-wires" }, h.protocols.map(p => el("span", {
            class: c.filter === p ? "matched" : "", title: protocols[p].name, text: short(p)
          }))));
      }
      const limits = el("details", { class: "client-limits" },
        el("summary", { text: tr("Windsurf、Devin 和 Kiro 的接入限制", "Windsurf, Devin and Kiro limitations") }),
        accessNotes.map(n => el("p", { class: "guide-hint" }, el("b", { text: n.name + "　" }), tr(...n.text), " ", link(n.source))));
      function draw() {
        const matches = filterClients(c.search, c.filter);
        const list = c.status ? matches.filter(h => matchesStatus(h, c.status)) : matches;
        const query = c.search.trim().toLowerCase();
        const relevant = !!query && accessNotes.some(n => n.name.toLowerCase().includes(query));
        limits.open = relevant;
        limits.hidden = !!c.status || !!c.filter || (!!query && !relevant);
        const totals = {};
        for (const item of status.options) {
          if (!item.value) continue;
          totals[item.value] = matches.filter(h => matchesStatus(h, item.value)).length;
          item.textContent = statusLabels[item.value] + " · " + totals[item.value];
        }
        const changeCount = totals.changes;
        changes.hidden = !changeCount && c.status !== "changes";
        changes.textContent = c.status === "changes" ? tr("← 返回全部状态", "← All statuses")
          : tr("维护变动与旧版", "Changes & older versions") + " · " + changeCount + " →";
        count.textContent = list.length + " / " + HARNESSES.length;
        results.replaceChildren();
        for (const [group, entries] of catalogSections(list)) {
          results.append(el("section", { class: "client-group", "data-group": group },
            el("h3", null, groupTitle(group), el("span", { text: entries.length })),
            el("div", { class: "client-grid" }, entries.map(h => tile(h, group === "legacy")))));
        }
        if (!list.length) results.append(el("div", { class: "client-empty" },
          hint(tr("没有匹配的模板。请调整搜索词、协议或维护状态。", "No matches. Try a different search, protocol or status.")),
          button(tr("清空筛选", "Clear filters"), () => {
            c.search = search.value = "";
            c.status = status.value = "";
            filter.querySelector("button").click();
            search.focus();
          }), !c.status && !relevant && el("a", { class: "guide-docs", href: "#connect?client=custom&protocol=" + (c.filter || client("custom").protocols[0]),
            text: tr("查看通用 API 配置 →", "View generic API setup →") })));
      }
      draw();
      return el("div", { class: "card panel client-catalog" },
        el("div", { class: "guide-bar client-filters" }, el("div", { class: "client-search" }, search, count), status, filter),
        el("div", { class: "guide-bar client-legend" },
          el("span", null, tr("维护状态更新于 ", "Status reviewed ") + reviewDate, changes),
          el("span", null, el("span", { class: "client-check", text: "✓" }), " ", tested)), results, limits);
    }

    function routeLine(c, protocol, tools) {
      if (!c.upstream_protocol || c.chat === "unsupported") {
        return el("div", { class: "guide-chain warn-text" }, el("code", { text: c.provider + " / " + c.upstream }),
          tr("此候选不支持该对话请求", "This candidate cannot serve this chat request"));
      }
      const check = tools && facts.checks(c.provider, c.upstream).find(x => x.protocol === protocol && x.capability === "tools");
      const direct = c.route === "passthrough";
      const health = {
        keys_cooling: tr("上游密钥冷却中", "Upstream keys cooling down"),
        cooling: tr("后端冷却中", "Backend cooling down"),
        probe: tr("后端冷却中，仅可试探", "Cooldown probe only"),
        model_missing: tr("上次调用找不到此模型", "Model previously unavailable")
      }[c.health];
      const reason = facts.protocolReason(c.protocol_reason);
      const notice = facts.catalogNotice(c);
      return el("div", { class: "guide-chain" },
        el("b", { text: short(protocol) + " → " + short(c.upstream_protocol) }),
        el("span", { class: "guide-chip", text: direct ? tr("直传", "Direct") : tr("转换", "Translated") }),
        el("code", { text: c.provider + " / " + c.upstream }),
        reason && el("span", { text: reason }),
        notice && el("span", { class: "warn-text", text: notice }),
        health && el("span", { class: "warn-text", text: health }),
        c.chat === "unknown" && el("span", { class: "warn-text", text: tr("对话能力未知", "Chat support unknown") }),
        c.state === "retired" && el("span", { class: "warn-text", text: tr("上次报告模型下线", "Last reported retired") }),
        c.state === "no_credit" && el("span", { class: "warn-text", text: tr("上次报告余额不足", "Last reported no credit") }),
        tools && el("span", { class: check && !check.ok ? "warn-text" : "", text: !check ? tr("工具未测", "Tools untested") :
          check.ok ? tr("上次工具测试通过", "Last tool check passed") : tr("上次工具测试失败", "Last tool check failed") }));
    }

    function routePanel(candidates, protocol, tools, stream) {
      const mode = tools ? tr("流式 + 工具", "Stream + tools") : stream ? tr("流式", "Stream") : tr("文本", "Text");
      return el("div", { class: "guide-route" },
        el("div", { class: "guide-route-title" }, el("strong", { text: tr("路由预演", "Route preview") }),
          el("span", { text: mode + tr(" · 不调用上游", " · no upstream request") })),
        routeLine(candidates[0], protocol, tools),
        candidates.length > 1 && el("details", null, el("summary", { text: tr("其他候选", "Other candidates") + " · " + (candidates.length - 1) }),
          candidates.slice(1).map(c => routeLine(c, protocol, tools))));
    }

    function examples(row, options, mode, changeMode, contextKnown) {
      const g = makeGuide(options), { h } = g;
      const config = mode === "config", python = mode === "python" || (config && h.id === "sdk");
      const tabs = [["config", h.id === "sdk" ? "Python SDK" : tr("客户端配置", "Client setup")], ["curl", "curl"]];
      if (h.id !== "sdk") tabs.push(["python", "Python"]);
      tabs.push(["shell", tr("SDK 变量", "SDK env")]);
      const blocks = g.examples[mode];
      const include = el("input", { type: "checkbox", id: "guideIncludeKey" });
      const withSecret = state.keys.issued === row.name && !!state.keys.secret && options.origin === location.origin;
      // Regenerate only on an explicit copy. A secret never goes in the displayed code, URL or preview payload.
      const copy = index => {
        if (!include.checked || !withSecret || state.keys.issued !== row.name) return blocks[index].code;
        return makeGuide({ ...options, key: state.keys.secret }).examples[mode][index].code;
      };
      const usesKey = blocks.some(b => b.code.includes(PLACEHOLDER));
      const contextNote = contextKnown
        ? tr("上下文使用候选模型中最小的已知窗口，请核对实际限制。", "Context uses the smallest known candidate window. Check the actual limit.")
        : tr("缺少完整的上下文数据。示例上限取 8192 或更小的已知值，使用前请核对。", "Missing context data. The example uses 8192 or a smaller known limit. Check before use.");
      return el("div", { class: "guide-examples" },
        el("div", { class: "guide-bar" },
          segments(tr("示例", "Examples"), tabs, mode, changeMode),
          python ? link(g.sdkSource) : config ? link(g.source) : null),
        config && hint(g.setup),
        python && hint(tr("Python 依赖 · ", "Python package · ") + g.pkg),
        config && h.context && hint(contextNote, !contextKnown),
        mode === "shell" && hint(tr("仅用于遵循这些变量的 SDK。客户端可能另读配置文件。", "For SDKs that honor these variables. Clients can have their own settings.")),
        usesKey && el("div", { class: "guide-key" }, el("span", { text: tr("将 YOUR_NEXUS_KEY 换成这把客户端密钥。", "Replace YOUR_NEXUS_KEY with this client key.") }),
          withSecret && el("label", null, include, tr("复制时带上刚签发的密钥", "Include the newly issued key when copying"))),
        blocks.map((b, i) => snippet(b, () => copy(i))),
        config && g.note && hint(g.note),
        config && g.verify && snippet({ label: tr("在客户端验证", "Verify in client"), code: g.verify }),
        el("div", { class: "guide-bar guide-verify" },
          hint(config && !g.verify && !python ? tr("在客户端选择该模型，发送「回复 OK」。", "Select this model and send “Reply OK”.")
            : tr("运行后核对请求的协议、模型和状态。", "After running, check the request protocol, model and status.")),
          button(tr("查看最近请求 ↓", "Check last request ↓"), () => {
            const panel = document.getElementById("keyFold-verify");
            panel.open = true;
            panel.scrollIntoView({ block: "nearest" });
          })));
    }

    function mount(root, row) {
      const prefs = state.keys.guides[row.name] ||= { id: inferClient(row.name) };
      const modelBox = el("div", { class: "field" });
      const status = el("div", { class: "guide-status", "aria-live": "polite" });
      const review = el("div");
      const wire = el("div", { class: "guide-bar guide-wire" });
      const output = el("div");
      const address = el("div");
      const endpoint = el("div", { class: "guide-endpoint" });
      const active = () => root.isConnected && state.view === "connect" && state.keys.selected === row.name;
      let models = [], timer, pending;
      const update = (changes, delay = 0) => {
        Object.assign(prefs, changes);
        draw(delay);
      };
      const pick = picker("guideHarnessPick", prefs.id, id => {
        const h = client(id);
        update({ id, protocol: h.protocols.includes(prefs.protocol) ? prefs.protocol : h.protocols[0], mode: "config" });
      });
      root.replaceChildren(el("div", { class: "guide-pick" },
        el("div", { class: "field" }, label(pick.id, tr("客户端", "Client")), pick), modelBox),
        review, wire, endpoint, address, status, output);
      if (row.disabled) {
        pick.disabled = true;
        status.replaceChildren(hint(tr("启用密钥后可查看授权模型和配置。", "Enable this key to see its models and setup."), true));
        return;
      }

      function modelChoices() {
        const id = "guideModelInput";
        if (prefs.manual || !models.length) {
          const input = el("input", { type: "text", id, value: prefs.model, autocomplete: "off", spellcheck: "false",
            placeholder: tr("输入公开模型 ID 或别名", "Enter a public model ID or alias"),
            onInput: e => update({ model: e.target.value.trim() }, 260) });
          modelBox.replaceChildren(label(id, tr("手动输入模型", "Enter a model ID")),
            el("div", { class: "guide-manual" }, input, models.length && button(tr("从列表选择", "From list"), () => {
              prefs.manual = false;
              prefs.model = models[0].id;
              modelChoices();
              draw();
            }) || null));
          return;
        }
        const select = el("select", { id, onChange: e => {
          prefs.model = e.target.value;
          if (!prefs.model) {
            prefs.manual = true;
            modelChoices();
            modelBox.querySelector("input").focus();
          }
          draw();
        } });
        for (const [name, entries] of [
          [tr("路由别名", "Aliases"), models.filter(m => m.alias && m.chat !== "unknown")],
          [tr("模型 ID", "Model IDs"), models.filter(m => !m.alias && m.chat !== "unknown")],
          [tr("对话能力待确认", "Unverified chat support"), models.filter(m => m.chat === "unknown")]
        ]) {
          if (entries.length) select.append(el("optgroup", { label: name },
            entries.map(m => el("option", { value: m.id, text: m.id, selected: m.id === prefs.model }))));
        }
        select.append(el("option", { value: "", text: tr("手动输入模型 ID…", "Enter model ID…") }));
        modelBox.replaceChildren(label(id, tr("已授权模型", "Permitted models") + " · " + models.length), select);
      }

      function editAddress() {
        const input = el("input", { type: "text", id: "guideOrigin", value: prefs.origin || location.origin, spellcheck: "false" });
        const help = hint(tr("填写客户端能访问的根地址。仅更改示例，预演仍使用本实例。", "Enter the root URL reachable by the client. Changes examples only. Preview still uses this instance."));
        const apply = () => {
          let url;
          try { url = new URL(input.value); } catch (_) { /* Invalid input is handled below. */ }
          if (!url || !["http:", "https:"].includes(url.protocol) || url.href !== url.origin + "/") {
            help.replaceWith(hint(tr("只填 http(s)://主机和端口，去掉路径、凭据和查询参数。", "Use only http(s)://host and optional port. Remove paths, credentials and query parameters."), true));
            return;
          }
          address.replaceChildren();
          update({ origin: url.origin });
        };
        address.replaceChildren(el("div", { class: "field" }, label(input.id, tr("网关根地址", "Gateway root URL")),
          el("div", { class: "guide-manual" }, input, button(tr("应用", "Apply"), apply, "primary"),
            button(t("btn_cancel"), () => address.replaceChildren())), help));
        input.select();
      }

      function draw(delay = 0) {
        clearTimeout(timer);
        pending?.abort();
        const h = client(prefs.id);
        review.replaceChildren(reviewLine(h));
        prefs.mode ||= "config";
        prefs.protocol ||= h.protocols[0];
        const { id, protocol, mode, model, origin = location.origin } = prefs;
        const spec = protocols[protocol];
        const config = mode === "config";
        const stream = config && !["sdk", "langchain"].includes(id);
        const tools = stream && h.group !== "apps";
        onChange(row);
        wire.replaceChildren(h.protocols.length === 1 ? el("span", { class: "guide-protocol", text: spec.name }) :
          segments(tr("客户端协议", "Client protocol"), h.protocols.map(p => [p, short(p)]), protocol, p => update({ protocol: p })),
          el("code", { text: "POST " + (stream && spec.streamPath || spec.path) }));
        output.replaceChildren();
        endpoint.replaceChildren();
        if (!validModel(model)) {
          status.replaceChildren(hint(model ? tr("请使用不含空白或变量的模型 ID。", "Use a model ID without whitespace or variables.") :
            tr("选择一个对话模型，或输入 ID 进行权限预演。", "Choose a chat model or enter an ID to preview its permissions."), true));
          return;
        }
        const opts = { id, model, protocol, lang: state.lang, origin };
        const { clientBase, base } = addresses(h, protocol, origin, model);
        const url = config ? clientBase : base;
        endpoint.replaceChildren(el("span", { text: config && h.endpoint ? "URL" : "Base URL" }),
          el("code", { text: url }), button(t("btn_copy"), () => copyText(url)), button(tr("修改地址", "Edit URL"), editAddress));
        const issue = addressIssue(h, origin, protocol);
        if (config && issue) {
          status.replaceChildren(hint(issue, true));
          return;
        }
        const controller = pending = new AbortController();
        const live = () => active() && !controller.signal.aborted;
        status.replaceChildren(hint(tr("正在预演路由…", "Previewing route…")));
        timer = setTimeout(async () => {
          if (!live()) return;
          try {
            const res = await apiJSON("/api/gateway/routing/preview", { method: "POST", headers: { "Content-Type": "application/json" },
              signal: controller.signal, body: JSON.stringify({ key_id: row.id, name: model, protocol, kind: "chat", stream, tools }) });
            if (!live()) return;
            if (!res.ok) throw new Error("preview failed");
            const { error, plan, trace } = res.data;
            const candidates = plan.candidates.map(c => ({
              ...c, health: trace.find(d => d.stage_name === "health" &&
                d.target.provider === c.provider && d.target.upstream === c.upstream)?.reason
            }));
            if (error || !candidates.length) {
              const reason = error?.status === 403 ? tr("检查密钥的模型与后端权限。", "Check model and backend grants.") :
                tr("检查路由名称和可用后端。", "Check the route name and available backends.");
              status.replaceChildren(hint([reason, error?.code, error?.message].filter(Boolean).join(" · "), true));
              return;
            }
            if (!candidates[0].upstream_protocol || candidates[0].chat === "unsupported") {
              status.replaceChildren(hint(tr("首选后端不支持该对话请求，请更换模型。", "The first backend cannot serve this chat request. Choose a different model."), true));
              return;
            }
            const known = candidates.every(x => x.context > 0);
            opts.context = Math.min(...candidates.map(x => x.context || 8192));
            status.replaceChildren(routePanel(candidates, protocol, tools, stream));
            if (!state.keys.caps) status.append(hint(t("caps_load_failed"), true));
            else if (["day", "month"].some(period => {
              const cap = keyCap(row.name, period);
              return cap && cap.usd > 0 && cap.spent_usd >= cap.usd;
            })) status.append(hint(tr("密钥已达花费上限，实际请求可能被拒绝。", "Spend cap reached. Requests may be rejected."), true));
            if (tools) facts.load().then(() => {
              if (live()) status.firstElementChild.replaceWith(routePanel(candidates, protocol, tools, stream));
            }).catch(() => {});
            output.replaceChildren(examples(row, opts, mode, mode => update({ mode }), known));
          } catch (_) {
            if (live()) status.replaceChildren(hint(tr("无法读取路由预演。请确认管理连接后重试。", "Could not load the preview. Check the admin connection and retry."), true),
              button(tr("重试", "Retry"), () => draw()));
          }
        }, delay);
      }

      async function load() {
        status.replaceChildren(hint(tr("正在读取授权模型…", "Loading permitted models…")));
        let result;
        try { result = await apiJSON("/api/gateway/keys/" + row.id + "/models"); } catch (_) { /* Manual input is still possible. */ }
        if (!active()) return;
        if (result?.data?.disabled) {
          status.replaceChildren(hint(t("key_disabled"), true));
          pick.disabled = true;
          return;
        }
        const available = result?.ok && Array.isArray(result.data?.models);
        models = (available ? result.data.models : []).filter(m => validModel(m.id)).sort((a, b) =>
          Number(a.chat === "unknown") - Number(b.chat === "unknown") || Number(!!b.alias) - Number(!!a.alias) || a.id.localeCompare(b.id));
        if (!prefs.manual && !models.some(m => m.id === prefs.model)) {
          const preferred = prefs.id === "pkm-app" && models.find(m => m.id === "pkm-chat");
          prefs.model = preferred?.id || models[0]?.id || "";
        }
        modelChoices();
        if (!available || result.data.incomplete || !models.length) {
          modelBox.append(hint(!available ? tr("模型列表读取失败，可手动预演。", "Model list unavailable. Enter an ID to preview.") :
            result.data.incomplete ? tr("上游目录还未完整加载。", "The upstream catalog is incomplete.") :
              tr("没有已知的授权对话模型，请检查权限和路由。", "No known chat models. Check grants and routes."), true));
          if (!available || result.data.incomplete) modelBox.append(button(t("btn_retry"), load));
        }
        draw();
      }
      const fold = root.closest("details");
      if (fold.open) load();
      else fold.addEventListener("toggle", () => { if (fold.open && active()) load(); }, { once: true });
    }

    return { picker, sample, directory, restoreTile, mount };
  };
})();
