"use strict";

// Model catalog: facet filters on the left; one row per model (merged across backends by default)
// with context, price, capabilities and lifecycle; a row opens a per-backend comparison.
window.createModelCatalog = function ({el, apiJSON, chinese, kindLabel, modelDate, openTester, onTagsChanged, addToRoute}) {
  const node = (id) => document.getElementById("catalog-" + id);
  const tr = (zh, en) => chinese() ? zh : en;
  const unique = (items) => [...new Set(items.filter(Boolean))];
  const key = (row) => JSON.stringify([row.provider_id, row.id]);
  const pageSize = 50;
  const selected = new Set();
  const opened = new Set();
  const openFacets = new Set(["quick", "kind", "feature", "provider", "backend"]);
  const expandedFacets = new Set();
  const defaults = () => ({backend: new Set(["ready"])});
  let filters = defaults();
  let quick = "", merge = true, sort = {col: "", dir: 1};
  let rows = [], stale = [], page = 0, loaded = false, saving = false, request = 0, loadError = "";
  let visible = [];
  const label = {
    ready: "后端就绪", cooldown: "冷却中", disabled: "后端停用", unavailable: "后端未就绪",
    active: "在架", scheduled: "计划下线", retired: "已下线", unknown: "在架状态待确认",
    text: "文本", image: "图像", audio: "音频", video: "视频", file: "文件", embeddings: "向量",
    conversation: "通用问答", vectorize: "向量检索", "rank-passages": "相关性重排", "make-image": "图像生成",
    "process-audio": "音频处理", "make-video": "视频生成", "content-moderation": "内容审核",
    "understand-images": "识图问答", "tool-use": "工具调用", reasoning: "推理",
    "structured-outputs": "结构化输出", pdf: "PDF", default: "日常默认", batch: "批处理",
    difficult_task: "高难任务", manual_only: "仅手动指定", after_local_verification: "本地验证后启用",
    config: "后端配置", catalog: "后端目录", model_id: "模型名推断",
    "reasoning-capability": "根据推理能力", "visual-reasoning": "根据图像输入和推理能力",
    "image-input": "根据图像输入和文本回答", "input-output": "根据输入模态和文本回答",
    "document-qa": "文档问答", "understand-audio": "音频理解", "understand-video": "视频理解",
    "model-card": "官方模型卡", "provider-task": "平台声明",
    "image-classification": "图像分类", "image-to-image": "图像编辑", "object-detection": "目标检测",
    "image-segmentation": "图像分割", "audio-classification": "音频分类", "fill-mask": "掩码填充",
    "token-classification": "词元分类",
    "text-generation": "文本生成", "text-classification": "文本分类", "feature-extraction": "特征提取",
    "text-to-speech": "语音合成", "automatic-speech-recognition": "语音转写", "voice-activity-detection": "语音活动检测",
    "text-to-image": "文生图", "image-to-text": "图转文", "text-to-video": "文生视频", "text-embeddings": "文本向量",
    translation: "翻译", summarization: "摘要", classify: "分类", tag: "自动打标", title: "生成标题",
    answer_with_citations: "带出处问答", summarize: "摘要整理", draft_note: "起草笔记",
    compare_conflicting_sources: "比对冲突来源", complex_analysis: "复杂分析", complex_code_review: "复杂代码评审",
    read_scan: "阅读扫描件", extract_table: "提取表格", caption_figure: "图表说明",
    transform_notes: "转换笔记", write_import_script: "编写导入脚本", illustrate_note: "笔记配图",
    draft_figure: "图像草稿", edit_reference_image: "参考图编辑", finalize_illustration: "插图定稿",
    private_qa: "私有资料问答", private_summary: "私有资料摘要", local_only_qa: "本地问答",
    index_passage_openai: "OpenAI 段落索引", embed_query_openai: "OpenAI 查询向量",
    index_passage_local: "本地段落索引", embed_query_local: "本地查询向量",
    rerank_passages: "本地段落重排", rerank_cloud_passages: "云端段落重排"
  };
  const name = (id) => chinese() && Object.hasOwn(label, id) ? label[id] : String(id).replace(/[-_]/g, " ");
  // [facet, zh, en, match]: "any" keeps rows with one of the picked values, "all" rows with every one.
  const facets = [
    ["kind", "类型", "Type", "any"], ["feature", "能力", "Capabilities", "all"],
    ["input", "输入", "Input", "all"], ["output", "输出", "Output", "all"],
    ["task", "用途", "Uses", "all"], ["provider", "后端", "Provider", "any"],
    ["backend", "后端状态", "Backend state", "any"], ["status", "生命周期", "Lifecycle", "any"],
    ["tag", "自定义标签", "Custom tags", "all"],
    ["pkm", "PKM 工作流任务", "PKM workflow", "any"], ["selection", "PKM 选型策略", "PKM selection policy", "any"]
  ];
  const facetCap = 8;
  const noTags = "untagged";
  const quickViews = [
    ["chat", "可聊天", "Chat", (r) => r.kind === "chat"],
    ["free", "免费", "Free", (r) => !!r.price && r.price.input === 0 && r.price.output === 0],
    ["local", "本地", "Local", (r) => r.provider_id === "ollama" && !/[:-]cloud$/.test(r.id)],
    ["embedding", "向量", "Embeddings", (r) => r.kind === "embedding"],
    ["rerank", "重排", "Rerank", (r) => r.kind === "rerank"]
  ];
  const vals = (r, facet) => {
    switch (facet) {
      case "kind": return unique([r.kind, ...(r.operations || [])]);
      case "task": return (r.uses || []).map((u) => u.id);
      case "feature": return r.features || [];
      case "pkm": return r.pkm_tasks || [];
      case "selection": return unique((r.pkm_assignments || []).map((a) => a.selection));
      case "input": return r.input_modalities || [];
      case "output": return r.output_modalities || [];
      case "provider": return [r.provider_id];
      case "backend": return [r.backend_state];
      case "status": return [r.status];
      case "tag": return (r.tags || []).length ? r.tags : [noTags];
    }
    return [];
  };
  const display = (facet, value) => {
    if (facet === "provider") return value;
    if (facet === "kind") return kindLabel(value);
    if (facet === "tag") return value === noTags ? tr("尚未打标签", "Untagged") : value;
    return name(value);
  };

  function facetMatches(r, facet, picked) {
    if (!picked || !picked.size) return true;
    const mode = facets.find((f) => f[0] === facet)[3];
    const have = vals(r, facet);
    return mode === "all" ? [...picked].every((v) => have.includes(v)) : [...picked].some((v) => have.includes(v));
  }

  function searchWords() {
    return node("search").value.trim().toLowerCase().split(/\s+/).filter(Boolean);
  }

  function matchesSearch(r, words) {
    if (!words.length) return true;
    const terms = unique([r.task, ...vals(r, "task"), ...vals(r, "feature"), ...vals(r, "pkm"), ...vals(r, "selection"),
      ...vals(r, "input"), ...vals(r, "output")]);
    const haystack = [r.id, r.canonical, r.provider_id, r.provider_name, ...(r.aliases || []), ...(r.tags || []),
      r.kind, kindLabel(r.kind), ...terms, ...terms.map(name)].join(" ").toLowerCase();
    return words.every((word) => haystack.includes(word));
  }

  // matches applies every filter except the facet named in skip (used for that facet's counts).
  function matches(r, words, skip) {
    if (quick && !quickViews.find((q) => q[0] === quick)[3](r)) return false;
    for (const [facet] of facets) {
      if (facet !== skip && !facetMatches(r, facet, filters[facet])) return false;
    }
    const pkm = filters.pkm, sel = filters.selection;
    if (skip !== "pkm" && skip !== "selection" && pkm && pkm.size && sel && sel.size &&
      !(r.pkm_assignments || []).some((a) => sel.has(a.selection) && (a.tasks || []).some((task) => pkm.has(task)))) return false;
    return matchesSearch(r, words);
  }

  function pickedCount() {
    return Object.values(filters).reduce((n, set) => n + set.size, 0) + (quick ? 1 : 0);
  }

  function toggleFilter(facet, value) {
    const set = filters[facet] || (filters[facet] = new Set());
    if (set.has(value)) set.delete(value);
    else set.add(value);
    filterChanged();
  }

  function renderFacets(words) {
    const box = node("facets");
    const section = (id, title, body, count) => el("details", {
      class: "facet",
      open: openFacets.has(id) || count ? "" : null,
      onToggle: (ev) => { if (ev.target.open) openFacets.add(id); else openFacets.delete(id); }
    }, el("summary", null, el("span", {text: title}), count ? el("span", {class: "facet-picked", text: String(count)}) : null), body);
    const quickBody = el("div", {class: "pill-row facet-quick"}, quickViews.map(([id, zh, en]) => el("button", {
      type: "button",
      class: "toggle-pill" + (quick === id ? " on" : ""),
      "aria-pressed": quick === id ? "true" : "false",
      text: tr(zh, en),
      onClick: () => { quick = quick === id ? "" : id; filterChanged(); }
    })));
    const parts = [
      el("div", {class: "facets-head"},
        el("h2", {text: tr("筛选", "Filters")}),
        pickedCount() ? el("button", {type: "button", class: "btn sm subtle", text: tr("清除", "Clear"), onClick: resetFilters}) : null),
      section("quick", tr("快捷视图", "Quick views"), quickBody, quick ? 1 : 0)
    ];
    const pkmParts = [];
    for (const [facet, zh, en, mode] of facets) {
      const counts = new Map();
      for (const r of rows) {
        if (!matches(r, words, facet)) continue;
        for (const v of vals(r, facet)) if (v) counts.set(v, (counts.get(v) || 0) + 1);
      }
      const picked = filters[facet] || new Set();
      for (const v of picked) if (!counts.has(v)) counts.set(v, 0);
      let values = [...counts.keys()];
      if (!values.length) continue;
      values.sort((a, b) => (counts.get(b) - counts.get(a)) ||
        display(facet, a).localeCompare(display(facet, b), chinese() ? "zh-CN" : "en"));
      const more = values.length > facetCap && !expandedFacets.has(facet);
      const shown = more ? values.filter((v, i) => i < facetCap || picked.has(v)) : values;
      const body = el("div", {class: "facet-list"},
        mode === "all" && values.length > 1 ? el("p", {class: "facet-hint", text: tr("多选时需同时满足", "Picked values must all match")}) : null,
        shown.map((v) => {
          const id = "facet-" + facet + "-" + v.replace(/[^A-Za-z0-9_-]/g, "_");
          const box = el("input", {type: "checkbox", id});
          box.checked = picked.has(v);
          box.addEventListener("change", () => toggleFilter(facet, v));
          return el("label", {class: "facet-item" + (counts.get(v) ? "" : " empty"), for: id},
            box, el("span", {class: "facet-name", text: display(facet, v)}), el("span", {class: "facet-count", text: String(counts.get(v))}));
        }),
        values.length > facetCap ? el("button", {
          type: "button",
          class: "btn sm subtle facet-more",
          text: expandedFacets.has(facet) ? tr("收起", "Show fewer") : tr("更多（" + (values.length - facetCap) + "）", "More (" + (values.length - facetCap) + ")"),
          onClick: () => {
            if (expandedFacets.has(facet)) expandedFacets.delete(facet);
            else expandedFacets.add(facet);
            renderFacets(searchWords());
          }
        }) : null);
      const part = section(facet, tr(zh, en), body, picked.size);
      if (facet === "pkm" || facet === "selection") pkmParts.push(part);
      else parts.push(part);
    }
    if (pkmParts.length) {
      const picked = (filters.pkm ? filters.pkm.size : 0) + (filters.selection ? filters.selection.size : 0);
      parts.push(section("pkm-group", "PKM", el("div", {class: "facet-nested"}, pkmParts), picked));
    }
    box.replaceChildren(...parts);
  }

  // Groups: one per model across backends when merging, else one per backend model.
  function buildGroups(filtered) {
    const groups = new Map();
    for (const r of filtered) {
      const k = merge ? "m:" + (r.canonical || r.id) : "r:" + key(r);
      let g = groups.get(k);
      if (!g) groups.set(k, g = {key: k, rows: []});
      g.rows.push(r);
    }
    const out = [...groups.values()].map((g) => {
      const rs = g.rows;
      const ids = unique(rs.map((r) => r.id)).sort((a, b) => a.length - b.length || a.localeCompare(b));
      const priced = rs.filter((r) => r.price).sort((a, b) => a.price.input - b.price.input || a.price.output - b.price.output);
      return Object.assign(g, {
        name: ids[0],
        ids,
        kind: rs[0].kind,
        context: Math.max(0, ...rs.map((r) => r.context || 0)),
        price: priced.length ? priced[0].price : null,
        features: unique(rs.flatMap((r) => r.features || [])),
        inputs: unique(rs.flatMap((r) => r.input_modalities || [])),
        aliases: unique(rs.flatMap((r) => r.aliases || [])).sort(),
        tags: unique(rs.flatMap((r) => r.tags || [])).sort(),
        statuses: unique(rs.map((r) => r.status))
      });
    });
    if (sort.col) {
      const by = {
        name: (g) => g.name.toLowerCase(),
        backends: (g) => g.rows.length,
        context: (g) => g.context || -1,
        price: (g) => g.price ? g.price.input + g.price.output : Infinity
      }[sort.col];
      out.sort((a, b) => {
        const x = by(a), y = by(b);
        return (x < y ? -1 : x > y ? 1 : 0) * sort.dir || a.name.localeCompare(b.name);
      });
    }
    return out;
  }

  function fmtContext(n) {
    if (!n) return "—";
    if (n >= 1000000) return +(n / 1000000).toFixed(1) + "M";
    return Math.round(n / 1000) + "k";
  }

  function fmtUSD(v) {
    if (v === 0) return "0";
    if (v < 0.01) return String(+v.toPrecision(2));
    return v < 10 ? v.toFixed(2) : String(+v.toFixed(1));
  }

  function fmtPrice(p) {
    if (!p) return "—";
    if (p.input === 0 && p.output === 0) return tr("免费", "Free");
    return fmtUSD(p.input) + " / " + fmtUSD(p.output);
  }

  const stateDot = {ready: "ok", cooldown: "warn", disabled: "err", unavailable: "err"};

  function backendChip(r) {
    return el("span", {class: "tag backend-chip", title: r.provider_id + " · " + name(r.backend_state) + (r.id !== r.canonical ? " · " + r.id : "")},
      el("i", {class: "dot " + (stateDot[r.backend_state] || "")}), r.provider_id);
  }

  function capIcons(features, inputs, kind) {
    const caps = [];
    if (features.includes("tool-use")) caps.push(["🛠", tr("工具调用", "Tool use")]);
    if (inputs.includes("image")) caps.push(["👁", tr("图像输入", "Image input")]);
    if (features.includes("reasoning")) caps.push(["🧠", tr("推理", "Reasoning")]);
    if (inputs.includes("audio")) caps.push(["🎧", tr("音频输入", "Audio input")]);
    const out = caps.map(([icon, text]) => el("span", {class: "cap-icon", title: text, "aria-label": text, text: icon}));
    if (kind && kind !== "chat") out.unshift(el("span", {class: "tag", text: kindLabel(kind)}));
    return out;
  }

  function groupSelected(g) {
    return g.rows.every((r) => selected.has(key(r)));
  }

  function selectionBox(g) {
    const box = el("input", {type: "checkbox", "aria-label": tr("选择 ", "Select ") + g.name, disabled: saving});
    box.checked = groupSelected(g);
    box.indeterminate = !box.checked && g.rows.some((r) => selected.has(key(r)));
    box.addEventListener("change", () => {
      for (const r of g.rows) {
        if (box.checked) selected.add(key(r));
        else selected.delete(key(r));
      }
      editor();
    });
    return box;
  }

  function lifecycleTags(statuses) {
    return statuses.filter((s) => s && s !== "active").map((s) =>
      el("span", {class: "tag" + (s === "scheduled" || s === "retired" ? " warn" : ""), text: name(s)}));
  }

  function detailLine(title, values) {
    return values.length ? el("div", {class: "catalog-detail-line"}, el("b", {text: title}), el("span", {text: values.join(" · ")})) : null;
  }

  let configured = [];
  function routePicker(g) {
    const usable = g.rows.filter((r) => r.backend_state !== "disabled");
    if (!usable.length) return null;
    const backendSel = el("select", {"aria-label": tr("后端", "Backend")},
      usable.map((r) => el("option", {value: key(r), text: r.provider_id + (r.id !== g.name ? " · " + r.id : "")})));
    const names = configured;
    const aliasSel = el("select", {"aria-label": tr("别名", "Alias")},
      el("option", {value: "", text: tr("新建别名…", "New alias…")}),
      names.map((a) => el("option", {value: a, text: a})));
    return el("div", {class: "route-picker"},
      el("span", {class: "sub", text: tr("加入路由", "Add to routing")}),
      usable.length > 1 ? backendSel : null,
      el("span", {class: "sub", text: "→"}),
      aliasSel,
      el("button", {
        type: "button",
        class: "btn sm primary",
        text: tr("前往", "Go"),
        onClick: () => {
          const r = usable.find((x) => key(x) === backendSel.value) || usable[0];
          addToRoute(aliasSel.value, r.provider_id, r.id);
        }
      }), el("button", {
        type:"button", class:"btn sm", text:tr("设为首选","Prefer backend"),
        onClick:() => {
          const r = usable.find(x => key(x) === backendSel.value) || usable[0];
          addToRoute(r.id,r.provider_id,r.id,true);
        }
      }));
  }

  function detailView(g) {
    const head = [tr("后端", "Backend"), tr("上游模型名", "Upstream model"), tr("状态", "State"), tr("上下文", "Context"),
      tr("输入/输出 $/M", "In/out $/M"), tr("标签", "Tags"), ""];
    const backends = el("table", {class: "catalog-backends"},
      el("thead", null, el("tr", null, head.map((h, i) => el("th", {scope: "col", class: i === 3 || i === 4 ? "num" : null, text: h})))),
      el("tbody", null, g.rows.map((r) => el("tr", null,
        el("td", null, backendChip(r)),
        el("td", {class: "mono", text: r.id}),
        el("td", null, el("span", {text: name(r.backend_state)}), lifecycleTags([r.status])),
        el("td", {class: "num", text: fmtContext(r.context)}),
        el("td", {class: "num", text: fmtPrice(r.price)}),
        el("td", null, el("div", {class: "catalog-chips"}, (r.tags || []).map((tag) => el("span", {class: "tag accent", text: tag})))),
        el("td", null, (r.test_profiles || []).length && r.backend_state === "ready" && r.status !== "retired"
          ? el("button", {type: "button", class: "btn sm", text: tr("测试", "Test"), onClick: () => openTester(r.id, r.provider_id)}) : null)))));
    const first = g.rows[0];
    const uses = unique(g.rows.flatMap((r) => (r.uses || []).map((u) => name(u.id) + " (" + name(u.basis) + ")")));
    const assignments = unique(g.rows.flatMap((r) => (r.pkm_assignments || []).map((a) =>
      [a.alias, a.selection && name(a.selection), ...(a.tasks || []).map(name)].filter(Boolean).join(" · "))));
    const card = g.rows.find((r) => r.profile_url);
    const dated = g.rows.find((r) => r.released_on || r.listed_on || r.retires_on) || first;
    return el("div", {class: "catalog-detail"},
      el("div", {class: "catalog-detail-actions"}, routePicker(g)),
      el("div", {class: "catalog-scroll"}, backends),
      el("div", {class: "catalog-detail-grid"},
        detailLine(tr("使用它的别名", "Aliases using it"), g.aliases),
        detailLine(tr("用途依据", "Basis for uses"), uses),
        detailLine(tr("技术能力", "Capabilities"), g.features.map(name)),
        detailLine(tr("输入", "Input"), g.inputs.map(name)),
        detailLine(tr("输出", "Output"), unique(g.rows.flatMap((r) => r.output_modalities || [])).map(name)),
        ...assignments.map((a) => detailLine(tr("PKM 工作流", "PKM workflow"), [a])),
        detailLine(tr("平台原始任务", "Provider task"), unique(g.rows.map((r) => r.task))),
        detailLine(tr("最大输出", "Max output"), unique(g.rows.map((r) => r.max_output ? fmtContext(r.max_output) : ""))),
        detailLine(tr("目录来源", "Entry source"), unique(g.rows.map((r) => ({catalog: tr("后端目录", "Provider catalog"),
          config: tr("后端预置", "Provider configuration"), route: tr("仅路由声明", "Route binding only")})[r.origin]))),
        detailLine(tr("补充元数据", "Metadata"), unique(g.rows.map((r) => r.meta_source))),
        el("div", {class: "catalog-detail-line"}, modelDate("released_on", dated.released_on), modelDate("listed_on", dated.listed_on),
          modelDate("retires_on", dated.retires_on)),
        card ? el("a", {href: card.profile_url, target: "_blank", rel: "noopener noreferrer", text: tr("官方模型说明", "Official model card")}) : null));
  }

  function rowView(g) {
    const isOpen = opened.has(g.key);
    const toggle = () => {
      if (opened.has(g.key)) opened.delete(g.key);
      else opened.add(g.key);
      renderRows();
    };
    const sub = [...g.aliases.slice(0, 3), g.aliases.length > 3 ? "+" + (g.aliases.length - 3) : ""].filter(Boolean).join(" · ");
    const main = el("tr", {class: "catalog-row" + (isOpen ? " open" : "")},
      el("td", null, selectionBox(g)),
      el("td", null,
        el("button", {type: "button", class: "catalog-name mono", "aria-expanded": isOpen ? "true" : "false", onClick: toggle},
          el("span", {class: "caret", text: isOpen ? "▾" : "▸"}), g.name),
        sub ? el("small", {class: "catalog-secondary mono", text: sub}) : null,
        g.tags.length ? el("div", {class: "catalog-chips"}, g.tags.map((tag) => el("button", {type: "button", class: "tag accent", text: tag,
          title: tr("按此标签筛选", "Filter by this tag"), onClick: () => { (filters.tag || (filters.tag = new Set())).add(tag); filterChanged(); }}))) : null),
      el("td", null, el("div", {class: "catalog-chips"}, g.rows.map(backendChip))),
      el("td", {class: "num", text: fmtContext(g.context)}),
      el("td", {class: "num", text: fmtPrice(g.price), title: g.rows.length > 1 && g.price ? tr("各后端中最低价", "Lowest among backends") : null}),
      el("td", null, el("div", {class: "catalog-caps"}, capIcons(g.features, g.inputs, g.kind))),
      el("td", null, lifecycleTags(g.statuses)));
    if (!isOpen) return [main];
    return [main, el("tr", {class: "catalog-detail-row"}, el("td", {colspan: "7"}, detailView(g)))];
  }

  function headCell(col, text, numeric) {
    if (!col) return el("th", {scope: "col", text, class: numeric ? "num" : null});
    const on = sort.col === col;
    return el("th", {scope: "col", class: numeric ? "num" : null, "aria-sort": on ? (sort.dir > 0 ? "ascending" : "descending") : null},
      el("button", {
        type: "button",
        class: "sort-btn" + (on ? " on" : ""),
        onClick: () => {
          if (sort.col !== col) sort = {col, dir: col === "context" ? -1 : 1};
          else if (sort.dir === (col === "context" ? -1 : 1)) sort.dir = -sort.dir;
          else sort = {col: "", dir: 1};
          page = 0;
          renderRows();
        }
      }, text, el("span", {class: "sort-mark", text: on ? (sort.dir > 0 ? " ↑" : " ↓") : ""})));
  }

  function renderRows() {
    const words = searchWords();
    const filtered = rows.filter((r) => matches(r, words));
    const groups = buildGroups(filtered);
    const pages = Math.max(1, Math.ceil(groups.length / pageSize));
    page = Math.min(page, pages - 1);
    visible = groups.slice(page * pageSize, (page + 1) * pageSize);
    node("count").textContent = !loaded ? "" : merge
      ? tr(groups.length + " 个模型 · " + filtered.length + " / " + rows.length + " 个后端模型", groups.length + " models · " + filtered.length + " / " + rows.length + " backend models")
      : tr(filtered.length + " / " + rows.length + " 个后端模型", filtered.length + " / " + rows.length + " backend models");
    node("rows").replaceChildren(...visible.flatMap(rowView));
    const pageRows = visible.flatMap((g) => g.rows);
    const selectAll = el("input", {type: "checkbox", id: "catalog-select-page", disabled: saving || !visible.length,
      "aria-label": tr("选择本页模型", "Select this page"), onChange: (e) => {
        for (const r of pageRows) { if (e.target.checked) selected.add(key(r)); else selected.delete(key(r)); }
        renderRows();
      }});
    node("head").replaceChildren(el("tr", null, el("th", {scope: "col"}, selectAll),
      headCell("name", tr("模型 / 别名", "Model / aliases")),
      headCell("backends", tr("后端", "Backends")),
      headCell("context", tr("上下文", "Context"), true),
      headCell("price", tr("输入/输出 $/M", "In/out $/M"), true),
      headCell("", tr("能力", "Capabilities")),
      headCell("", tr("生命周期", "Lifecycle"))));
    const chips = [];
    if (quick) {
      const q = quickViews.find((v) => v[0] === quick);
      chips.push(el("button", {type: "button", class: "btn sm", text: tr(q[1], q[2]) + " ×", onClick: () => { quick = ""; filterChanged(); }}));
    }
    for (const [facet, zh, en] of facets) {
      for (const value of filters[facet] || []) {
        const text = tr(zh, en) + colon() + display(facet, value);
        chips.push(el("button", {type: "button", class: "btn sm", text: text + " ×",
          "aria-label": tr("取消筛选 ", "Remove filter ") + text, onClick: () => toggleFilter(facet, value)}));
      }
    }
    node("tag-filters").replaceChildren(...chips);
    node("empty").hidden = visible.length > 0;
    node("empty").textContent = !loaded && !loadError ? tr("正在读取模型目录…", "Loading model catalog…") :
      tr("没有符合条件的模型。", "No matching models.");
    node("pager").hidden = pages === 1;
    node("prev").disabled = page === 0 || saving;
    node("next").disabled = page + 1 >= pages || saving;
    node("page").textContent = (page + 1) + " / " + pages;
    const notice = loadError || (stale.length ? tr("以下后端上次同步失败，显示最近目录或预置：", "Last sync failed; showing cached or configured entries for ") + stale.join(", ") : "");
    node("notice").textContent = notice;
    node("notice").hidden = !notice;
    renderFacets(words);
    editor();
  }

  const colon = () => chinese() ? "：" : ": ";

  function resetSelection() {
    selected.clear();
    node("tag-input").value = "";
    node("edit-status").hidden = true;
  }

  function filterChanged() {
    page = 0;
    resetSelection();
    renderRows();
  }

  function resetFilters() {
    filters = defaults();
    quick = "";
    node("search").value = "";
    resetSelection();
    page = 0;
    renderRows();
  }

  function editor() {
    node("editor").hidden = !selected.size;
    node("selected").textContent = tr("已选 " + selected.size + " 个后端模型", selected.size + " backend models selected");
    for (const id of ["add", "remove", "chat-hide", "chat-show", "cancel", "tag-input"]) node(id).disabled = saving;
    const all = node("select-page");
    if (all) {
      const pageRows = visible.flatMap((g) => g.rows);
      all.checked = pageRows.length > 0 && pageRows.every((r) => selected.has(key(r)));
      all.indeterminate = pageRows.some((r) => selected.has(key(r))) && !all.checked;
    }
  }

  function render() {
    node("title").textContent = tr("全部模型", "All models");
    node("search").placeholder = tr("搜索模型、别名、用途或标签", "Search models, aliases, uses or tags");
    node("search").setAttribute("aria-label", node("search").placeholder);
    node("merge-label").textContent = tr("按模型合并", "Merge by model");
    node("reset").textContent = tr("重置", "Reset");
    node("tag-input").placeholder = tr("输入标签，多个用逗号分隔", "Enter tags separated by commas");
    node("tag-input").setAttribute("aria-label", tr("要更改的标签", "Tags to edit"));
    node("add").textContent = tr("添加标签", "Add tags");
    node("remove").textContent = tr("移除标签", "Remove tags");
    node("chat-hide").textContent = tr("从聊天目录隐藏", "Hide from chat");
    node("chat-show").textContent = tr("恢复到聊天目录", "Show in chat");
    node("chat-hide").title = tr("添加 chat-hidden 标签：文本对话接口不再使用这些后端模型", "Adds the chat-hidden tag: the text-chat API stops using these backend models");
    node("cancel").textContent = tr("取消选择", "Deselect");
    node("prev").textContent = tr("上一页", "Previous");
    node("next").textContent = tr("下一页", "Next");
    node("tag-options").replaceChildren(...unique(rows.flatMap((r) => r.tags || [])).sort().map((v) => el("option", {value: v})));
    renderRows();
  }

  async function load() {
    const seq = ++request;
    try {
      const [res, routes] = await Promise.all([apiJSON("/api/gateway/model-catalog"),apiJSON("/api/gateway/routing/names")]);
      if (!res.ok || !Array.isArray(res.data.models)) throw Error(res.data.error || "HTTP " + res.status);
      if (seq !== request) return;
      configured = (routes.data.names || []).map(x => x.name);
      rows = res.data.models;
      stale = res.data.stale_providers || [];
      const current = new Set(rows.map(key));
      for (const id of selected) if (!current.has(id)) selected.delete(id);
      loaded = true; loadError = "";
    } catch (err) {
      if (seq !== request) return;
      loadError = tr("无法读取模型目录：", "Could not load the catalog: ") + err.message;
    }
    render();
  }

  async function edit(mode, preset) {
    if (saving || !selected.size) return;
    const tags = preset || unique(node("tag-input").value.split(/[,，]/).map((v) => v.trim()));
    const status = node("edit-status");
    status.hidden = false;
    if (!tags.length) { status.textContent = tr("请先输入标签。", "Enter a tag first."); node("tag-input").focus(); return; }
    const models = [...selected].map((v) => { const [provider_id, id] = JSON.parse(v); return {provider_id, id}; });
    saving = true;
    status.textContent = tr("正在保存…", "Saving…");
    renderRows();
    try {
      const res = await apiJSON("/api/gateway/model-catalog/tags", {method: "PATCH", headers: {"Content-Type": "application/json"},
        body: JSON.stringify({models, [mode]: tags})});
      if (!res.ok) throw Error(res.data.error || "HTTP " + res.status);
      resetSelection();
      await load();
      if (onTagsChanged) onTagsChanged();
      status.textContent = tr("已保存 " + models.length + " 个后端模型的标签更改。", "Saved tags for " + models.length + " backend models.");
    } catch (err) {
      status.textContent = tr("保存失败：", "Could not save: ") + err.message;
    } finally { saving = false; status.hidden = false; renderRows(); }
  }

  node("merge").checked = merge;
  node("merge").addEventListener("change", (e) => { merge = e.target.checked; opened.clear(); page = 0; renderRows(); });
  node("search").addEventListener("input", filterChanged);
  node("reset").addEventListener("click", resetFilters);
  node("cancel").addEventListener("click", () => { resetSelection(); renderRows(); });
  node("add").addEventListener("click", () => edit("add"));
  node("remove").addEventListener("click", () => edit("remove"));
  node("chat-hide").addEventListener("click", () => edit("add", ["chat-hidden"]));
  node("chat-show").addEventListener("click", () => edit("remove", ["chat-hidden"]));
  node("prev").addEventListener("click", () => { page--; renderRows(); });
  node("next").addEventListener("click", () => { page++; renderRows(); });
  return {load, render};
};
