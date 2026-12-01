"use strict";

window.createModelCatalog = function ({el, apiJSON, chinese, kindLabel, modelDate, openTester, onTagsChanged}) {
  const node = (id) => document.getElementById("catalog-" + id);
  const tr = (zh, en) => chinese() ? zh : en;
  const unique = (items) => [...new Set(items.filter(Boolean))];
  const key = (row) => JSON.stringify([row.provider_id, row.id]);
  const pageSize = 40;
  const selected = new Set();
  const tagFilters = new Set();
  const useFilters = new Set();
  const defaults = {provider: "", kind: "", task: "", feature: "", pkm: "", selection: "", input: "", output: "", tag: "", backend: "ready", status: ""};
  const filters = {...defaults};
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
  const name = (id) => chinese() && Object.hasOwn(label, id) ? label[id] : id.replace(/[-_]/g, " ");
  const facets = [
    ["task", "模型用途（可多选）", "Uses (match all)"], ["feature", "技术能力", "Capabilities"],
    ["input", "输入模态", "Input"], ["output", "输出模态", "Output"],
    ["pkm", "PKM 工作流任务", "PKM workflow"], ["selection", "PKM 选型策略", "PKM selection policy"],
    ["provider", "后端", "Provider"], ["kind", "模型类型", "Type"], ["tag", "自定义标签", "Custom tags"],
    ["backend", "后端状态", "Backend state"], ["status", "生命周期", "Lifecycle"]
  ];
  const tagPrefix = "tag:";
  const noTags = "untagged";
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
      case "tag": return (r.tags || []).map((tag) => tagPrefix + tag);
    }
  };
  const display = (facet, value) => {
    if (facet === "provider") return value;
    if (facet === "kind") return kindLabel(value);
    if (facet === "tag") return value === noTags ? tr("尚未打标签", "Untagged") : value.slice(tagPrefix.length);
    return name(value);
  };
  function matches(r, words) {
    for (const [facet] of facets) {
      if (facet !== "tag" && filters[facet] && !vals(r, facet).includes(filters[facet])) return false;
    }
    if (filters.pkm && filters.selection && !(r.pkm_assignments || []).some((a) =>
      a.selection === filters.selection && (a.tasks || []).includes(filters.pkm))) return false;
    const uses = vals(r, "task");
    for (const use of useFilters) if (!uses.includes(use)) return false;
    const tags = r.tags || [];
    for (const value of tagFilters) {
      if (value === noTags ? tags.length : !tags.includes(value.slice(tagPrefix.length))) return false;
    }
    if (!words.length) return true;
    const terms = unique([r.task, ...uses, ...vals(r, "feature"), ...vals(r, "pkm"), ...vals(r, "selection"),
      ...vals(r, "input"), ...vals(r, "output")]);
    const haystack = [r.id, r.provider_id, r.provider_name, ...(r.aliases || []), ...tags,
      r.kind, kindLabel(r.kind), ...terms, ...terms.map(name)].join(" ").toLowerCase();
    return words.every((word) => haystack.includes(word));
  }
  function options() {
    for (const [facet, zh, en] of facets) {
      const values = unique(rows.flatMap((r) => vals(r, facet)));
      if (facet === "backend") values.push(...["ready", "cooldown", "disabled", "unavailable"].filter((v) => !values.includes(v)));
      if (filters[facet] && !values.includes(filters[facet])) values.push(filters[facet]);
      values.sort((a, b) => display(facet, a).localeCompare(display(facet, b), chinese() ? "zh-CN" : "en"));
      if (facet === "tag") values.unshift(noTags);
      const select = node("filter-" + facet);
      select.previousElementSibling.textContent = tr(zh, en);
      const placeholder = facet === "task" || facet === "tag" ? tr("添加筛选…", "Add filter…") : tr("全部", "All");
      select.replaceChildren(el("option", {value: "", text: placeholder}),
        ...values.map((v) => el("option", {value: v, text: display(facet, v)})));
      select.value = filters[facet];
    }
    node("tag-options").replaceChildren(...unique(rows.flatMap((r) => r.tags || [])).sort().map((v) => el("option", {value: v})));
  }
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
  function addTagFilter(value) {
    if (!value) return;
    if (value === noTags) tagFilters.clear();
    else tagFilters.delete(noTags);
    tagFilters.add(value);
    filterChanged();
  }
  function editor() {
    node("editor").hidden = !selected.size;
    node("selected").textContent = tr("已选 " + selected.size + " 项", selected.size + " selected");
    for (const id of ["add", "remove", "chat-hide", "chat-show", "cancel", "tag-input"]) node(id).disabled = saving;
    const all = node("select-page");
    if (all) {
      all.checked = visible.length > 0 && visible.every((r) => selected.has(key(r)));
      all.indeterminate = visible.some((r) => selected.has(key(r))) && !all.checked;
    }
  }
  function selectionBox(r) {
    const id = key(r);
    const box = el("input", {type: "checkbox", "aria-label": tr("选择 ", "Select ") + r.provider_id + " / " + r.id, disabled: saving});
    box.checked = selected.has(id);
    box.addEventListener("change", () => {
      if (box.checked) selected.add(id);
      else selected.delete(id);
      editor();
    });
    return box;
  }
  function detailLine(title, values) {
    return values.length ? el("span", null, el("b", {text: title + "　"}), values.join(" · ")) : null;
  }
  function rowView(r) {
    const aliases = r.aliases || [], tags = r.tags || [], uses = r.uses || [];
    const assignments = (r.pkm_assignments || []).map((a) =>
      [a.alias, a.selection && name(a.selection), ...(a.tasks || []).map(name)].filter(Boolean).join(" · "));
    const details = el("details", {"data-key": key(r)}, el("summary", {class: "mono", text: r.id}),
      el("div", {class: "catalog-detail"},
        detailLine(tr("公共别名", "Aliases"), aliases),
        detailLine(tr("用途依据", "Basis for uses"), uses.map((u) => name(u.id) + " (" + name(u.basis) + ")")),
        detailLine(tr("技术能力", "Capabilities"), vals(r, "feature").map(name)),
        ...assignments.map((a) => detailLine(tr("PKM 工作流", "PKM workflow"), [a])),
        r.task ? detailLine(tr("平台原始任务", "Provider task"), [r.task]) : null,
        r.profile_url ? el("a", {href: r.profile_url, target: "_blank", rel: "noopener noreferrer", text: tr("官方模型说明", "Official model card")}) : null,
        detailLine(tr("输入", "Input"), (r.input_modalities || []).map(name)),
        detailLine(tr("输出", "Output"), (r.output_modalities || []).map(name)),
        detailLine(tr("目录来源", "Entry source"), [{catalog: tr("后端目录", "Provider catalog"),
          config: tr("后端预置", "Provider configuration"), route: tr("仅路由声明", "Route binding only")}[r.origin]]),
        r.meta_source ? detailLine(tr("补充元数据", "Metadata"), [r.meta_source]) : null,
        modelDate("released_on", r.released_on), modelDate("listed_on", r.listed_on), modelDate("retires_on", r.retires_on),
        (r.test_profiles || []).length && r.backend_state === "ready" && r.status !== "retired"
          ? el("button", {type: "button", class: "btn sm", text: tr("打开测试台", "Open test bench"), onClick: () => openTester(r.id, r.provider_id)}) : null));
    const providerLabel = r.provider_name || r.provider_id;
    return el("tr", null, el("td", null, selectionBox(r)), el("td", null, details,
      el("small", {class: "catalog-secondary", text: [kindLabel(r.kind), ...aliases.slice(0, 2)].join(" · ")})),
      el("td", null, el("span", {text: providerLabel}),
        el("small", {class: "catalog-secondary", text: name(r.backend_state)})),
      el("td", null, el("div", {class: "catalog-chips"}, uses.length ? uses.map((u) =>
        el("span", {class: "tag", title: name(u.basis), text: name(u.id)}))
        : el("span", {class: "muted-count", text: tr("待分类", "Unclassified")}))),
      el("td", null, el("div", {class: "catalog-chips"}, tags.map((tag) => el("button", {type: "button", class: "tag accent", text: tag,
        onClick: () => addTagFilter(tagPrefix + tag)})), el("button", {type: "button", class: "btn sm subtle", text: tr("编辑", "Edit"), disabled: saving,
        "aria-label": tr("编辑标签 ", "Edit tags for ") + r.id, onClick: () => {
          resetSelection(); selected.add(key(r)); renderRows(); node("tag-input").focus();
        }}))),
      el("td", null, el("span", {class: "tag" + (r.status === "scheduled" ? " warn" : ""), text: name(r.status)})));
  }
  function renderRows() {
    const words = node("search").value.trim().toLowerCase().split(/\s+/).filter(Boolean);
    const filtered = rows.filter((r) => matches(r, words));
    const pages = Math.max(1, Math.ceil(filtered.length / pageSize));
    page = Math.min(page, pages - 1);
    visible = filtered.slice(page * pageSize, (page + 1) * pageSize);
    node("count").textContent = loaded ? tr(filtered.length + " / " + rows.length + " 个后端模型", filtered.length + " / " + rows.length + " backend models") : "";
    const opened = new Set([...node("rows").querySelectorAll("details[open]")].map((d) => d.dataset.key));
    node("rows").replaceChildren(...visible.map(rowView));
    node("rows").querySelectorAll("details").forEach((d) => { d.open = opened.has(d.dataset.key); });
    const selectAll = el("input", {type: "checkbox", id: "catalog-select-page", disabled: saving || !visible.length,
      "aria-label": tr("选择本页模型", "Select this page"), onChange: (e) => {
        for (const r of visible) { if (e.target.checked) selected.add(key(r)); else selected.delete(key(r)); }
        renderRows();
      }});
    node("head").replaceChildren(el("tr", null, el("th", {scope: "col"}, selectAll),
      ...[tr("模型 / 别名", "Model / aliases"), tr("后端", "Provider"), tr("用途", "Uses"), tr("自定义标签", "Custom tags"),
        tr("生命周期", "Lifecycle")].map((v) => el("th", {scope: "col", text: v}))));
    const chips = [];
    for (const [facet, values] of [["task", useFilters], ["tag", tagFilters]]) {
      for (const value of values) {
        const text = display(facet, value);
        chips.push(el("button", {type: "button", class: "btn sm", text: text + " ×",
          "aria-label": tr("取消筛选 ", "Remove filter ") + text, onClick: () => { values.delete(value); filterChanged(); }}));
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
    editor();
  }
  function render() {
    node("title").textContent = tr("模型目录", "Model catalog");
    node("search").placeholder = tr("搜索模型 ID、公共别名、用途或标签", "Search model ID, alias, use or tag");
    node("search").setAttribute("aria-label", node("search").placeholder);
    node("reset").textContent = tr("重置筛选", "Reset filters");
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
    options();
    renderRows();
  }
  async function load() {
    const seq = ++request;
    try {
      const res = await apiJSON("/api/gateway/model-catalog");
      if (!res.ok || !Array.isArray(res.data.models)) throw Error(res.data.error || "HTTP " + res.status);
      if (seq !== request) return;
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
      status.textContent = tr("已保存 " + models.length + " 个模型的标签更改。", "Saved tags for " + models.length + " models.");
    } catch (err) {
      status.textContent = tr("保存失败：", "Could not save: ") + err.message;
    } finally { saving = false; status.hidden = false; renderRows(); }
  }
  for (const [facet] of facets) {
    const id = "catalog-filter-" + facet;
    const select = el("select", {id, onChange: (e) => {
      if (facet === "tag") { addTagFilter(e.target.value); e.target.value = ""; }
      else if (facet === "task") { if (e.target.value) useFilters.add(e.target.value); e.target.value = ""; filterChanged(); }
      else { filters[facet] = e.target.value; filterChanged(); }
    }});
    node("filters").append(el("div", {class: "field"}, el("label", {for: id}), select));
  }
  node("search").addEventListener("input", filterChanged);
  node("reset").addEventListener("click", () => { Object.assign(filters, defaults); node("search").value = ""; tagFilters.clear(); useFilters.clear(); resetSelection(); page = 0; render(); });
  node("cancel").addEventListener("click", () => { resetSelection(); renderRows(); });
  node("add").addEventListener("click", () => edit("add"));
  node("remove").addEventListener("click", () => edit("remove"));
  node("chat-hide").addEventListener("click", () => edit("add", ["chat-hidden"]));
  node("chat-show").addEventListener("click", () => edit("remove", ["chat-hidden"]));
  node("prev").addEventListener("click", () => { page--; resetSelection(); renderRows(); });
  node("next").addEventListener("click", () => { page++; resetSelection(); renderRows(); });
  return {load, render};
};
