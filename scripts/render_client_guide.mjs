// Run with --check to verify that the console and the guide agree.
import { readFileSync, writeFileSync } from "node:fs";
import vm from "node:vm";

const sandbox = { window: {} };
vm.runInNewContext(readFileSync(new URL("../internal/ui/assets/connect-guide.js", import.meta.url), "utf8"), sandbox);
const { HARNESSES, groups, protocols, cliChecks, accessNotes, makeGuide, PLACEHOLDER,
  reviewDate, priority, statuses, reviews, catalogGroups, catalogSections, filterClients } = sandbox.window.NexusConnectGuide;
const target = new URL("../docs/client-integration.md", import.meta.url);
const origin = "http://127.0.0.1:8086";
const model = "team-chat";
const code = s => "`" + s + "`";
const fence = ({ code, format }) => "```" + (format || "") + "\n" + code + "\n```";
const out = [];
const line = (...items) => out.push(...items, "");
const clients = group => HARNESSES.filter(h => h.group === group);
const combinations = list => list.reduce((total, entry) => total + entry.protocols.length, 0);
const checked = Object.entries(cliChecks);
const clientName = id => HARNESSES.find(h => h.id === id).name;
const clientLink = id => "[" + clientName(id) + "](#" + id + ")";
const recommendations = {
  active: "有近期开发或发布记录，按使用场景跟进。重点客户端包含在此数内。",
  quiet: "公开主分支超过半年未见新提交。保留已有配置，关注后续维护。",
  migrating: "官方正在调整产品或支持范围。先看受影响的版本和账号，再决定是否迁移。",
  legacy: "仅用于旧版本。升级时切换到相应的新模板。",
  stopped: "上游明确停止主动维护。存量配置可查，新接入优先评估替代方案。",
  retired: "官方已经终止支持。仅保留历史配置供迁移核对。",
  generic: "按实际使用的 SDK 版本或 HTTP 接口验证。"
};

line("# Nexus 客户端接入指南");
line("打开 `/ui#connect`，默认进入「密钥与配置」，可查看授权模型和预演路由。也可以直接到「客户端目录」`/ui#connect?clients`，按工具名、别名、协议或维护状态筛选模板。点「返回目录」或按 Esc 可回到原位置。");
line("目录有 **" + HARNESSES.length + " 个模板、" + combinations(HARNESSES) + " 种协议组合**，含不同版本、桌面应用和 SDK。绿色勾标记[已用真实 CLI 验证的版本](#已验证的版本)。其余按文档和适配源码整理。");
line("找不到客户端时，先确认它能否修改请求地址。支持自定义地址可参照 [Custom API](#custom)。通过其他 Agent 接入的应用请确认实际发起请求的进程。");
line("1. 在「模型与后端」配置上游 API Key。在「路由」按需要设置稳定的公开别名。",
  "2. 在「接入」为每个客户端签发独立密钥，限定允许的模型和后端。保存一次性明文，避免把密钥放进项目、链接或截图。",
  "3. 在下表找到客户端，**只选一个协议**。替换示例值，合并到现有配置。重启或新开会话。",
  "4. 发送一条短消息，在「接入验证」核对这次请求的时间、模型、协议、后端和状态。路由预演只读本地状态。验证命令和「试用」都会产生实际请求，可能计费。");
line("| 示例值 | 应填内容 |", "| --- | --- |",
  "| " + code(origin) + " | 客户端能访问的网关根地址。发布版默认 8086，源码运行默认 8080。远程使用受保护的 HTTPS 入口，保留模板里的路径后缀。 |",
  "| " + code(PLACEHOLDER) + " | 当前命名密钥的明文。控制台默认复制占位符，刚签发时可选择带密钥复制。 |",
  "| " + code(model) + " | 本文使用的示例别名。换成这把密钥获准调用的对话模型 ID。`nexus/` 等本地提供方前缀只在指定位置保留。 |");
line("## 跟进级别与维护状态");
line("**重点跟进**　" + priority.map(clientLink).join("、") + "。优先保障 PKM 的策略对话、检索与重排。Pi 关注 Gemini 和 OpenAI，OpenCode 关注 OpenAI。常驻助手另见 [OpenClaw 备用路由](openclaw-integration-sop.md) 和 [Hermes 备用路由](hermes-integration-sop.md)。");
line("**核对日期 " + reviewDate + "**　按模板计数，同一产品的 CLI、桌面端和旧版可能分列。上游公告优先于仓库活跃度。公开提交只说明项目有变动，不能证明特定版本可接入 Nexus。接入限制、实测结果和维护状态分别标注。目录中的「维护变动与旧版」可集中查看下表中低活跃、迁移、旧版、停止维护及退役的 " + filterClients("", "", "changes").length + " 个模板。");
line("| 维护状态 | 数量 | 跟进建议 | 涉及模板 |", "| --- | ---: | --- | --- |",
  ...Object.entries(statuses).map(([id, [name]]) => {
    const list = filterClients("", "", id);
    const links = id === "active" ? "[查阅完整目录](#按客户端查找)" : list.map(h => clientLink(h.id)).join("、");
    return "| " + name + " | " + list.length + " | " + recommendations[id] + " | " + links + " |";
  }));
line("## 按客户端查找");
line("2026 年 6 月 18 日起，Google 将个人免费、Google AI Pro 和 Ultra 的终端体验迁到 [Antigravity CLI](https://antigravity.google/docs/cli/gcli-migration)。新接入选 [agy](#agy)，已有 `gemini` 的 API Key 配置见[旧版与兼容](#gemini-cli)。[Google 的说明](https://developers.googleblog.com/an-important-update-transitioning-gemini-cli-to-antigravity-cli/)和[当前支持范围](https://github.com/google-gemini/gemini-cli#gemini-cli)列出了仍受支持的企业和付费 API Key 场景。Gemini CLI 不再针对 Gemini 4+ 调优。Nexus 继续提供 Gemini API 入口。");
line("同一产品的 CLI、编辑器和桌面版可能读取不同配置。选择与安装版本一致的条目。带有「有条件」的模板请先检查账号、版本或网络要求。");
line("| 分组 | 客户端 | 状态 | 可选入口 |", "| --- | --- | --- | --- |",
  ...catalogSections(HARNESSES).flatMap(([group, entries]) => entries.map(h => {
    const name = catalogGroups[group][0];
    const { status, source } = reviews[h.id];
    const label = statuses[status][0];
    const condition = h.conditional || h.remote || (h.secure && !cliChecks[h.id]) ? " · 有条件" : "";
    return "| " + name + " | " + clientLink(h.id) + condition + " | " + (source ? "[" + label + "](" + source + ")" : label) +
      " | " + h.protocols.map(p => protocols[p].short).join(" / ") + " |";
  })));
line("### 有接入限制的工具");
for (const n of accessNotes) line("**" + n.name + "**　" + n.text[0] + " [参考 ↗](" + n.source + ")");
line("### 已验证的版本");
line("2026-12-27 通过 Nexus 和真实上游验证了下列组合。每次在临时目录中生成随机内容，由客户端执行读文件工具。核对下一轮请求含有工具结果，流式回复正常结束，客户端最终答案包含所读内容。");
line("| 客户端 | 版本 | 客户端协议 | 实测上游模型 |", "| --- | --- | --- | --- |",
  ...checked.flatMap(([id, test]) => Object.entries(test.live || {}).map(([p, models]) =>
    "| " + clientName(id) + " | " + test.version + " | " + protocols[p].short + " | " + models.map(code).join("、") + " |")));
line("以上结果适用于表中版本和模型。需要复测某个模型时，在「试用」中选择一个对话模型和函数工具，填写调用指令，点击「测四种协议」。快测逐个发送同一输入，最多四次请求，检查模型返回的工具名和参数。实际工具执行与结果回传还需由客户端验证。");
line("### 模拟上游验证");
line("2026-12-27 使用临时 Nexus 和模拟上游，以下实际客户端均成功发出请求并收到回复。其余选项按配置文档或适配源码整理。模型能否使用工具、图片和多轮上下文，还需结合实际后端验证。");
line("| 客户端 | 版本 | 已验证的入口 |", "| --- | --- | --- |",
  ...checked.map(([id, test]) => "| " + clientName(id) + " | " + test.version + " | " + test.protocols.map(p => protocols[p].short).join("、") + " |"));
line("这 " + combinations(Object.values(cliChecks)) + " 种组合均用普通别名和带斜杠的别名通过验证。四种协议的 Python SDK 另做了两轮工具调用测试，模拟上游校验了参数与结果关联。");
line("OpenCode 2.6.7 的 ACP 服务也实测了 Chat、Responses 和 Messages。使用它的 Air、Kiro Crew 和 OpenChamber 仍需在各自应用中确认环境变量和模型选择。");
line("## 入口与验证");
line("| 客户端协议 | 常见 Base URL | POST 路径 | 认证头 |", "| --- | --- | --- | --- |",
  ...Object.values(protocols).map(p => "| " + p.name + " | " + code(origin + p.base) + " | " + code(p.path) + " | " + code(p.auth) + " |"));
line("以客户端模板为准。OpenCode 2.x 的 Messages 适配器只追加 `/messages`。Pi 的 Gemini 适配器需要自带 `/v1beta`。Antigravity 的网关地址只填根地址。VS Code 自定义端点填写完整请求 URL。");
line("Messages 也接受 Bearer 和 `/v1/messages`。Gemini 流式操作是 `:streamGenerateContent`。`count_tokens` 可能使用估算值。`/v1/responses/compact` 只支持 OpenAI 后端。向量和重排使用各自的模型与权限。");
line("先用客户端的命名密钥查看可见模型。列表也可能包含向量等非对话模型。", "",
  fence({ format: "bash", code: "export NEXUS_API_KEY='" + PLACEHOLDER + "'\ncurl -sS '" + origin + "/v1/models' -H \"Authorization: Bearer $NEXUS_API_KEY\"" }));
for (const [protocol, spec] of Object.entries(protocols)) {
  const g = makeGuide({ id: "sdk", protocol, origin, model });
  line("<details><summary>curl · " + spec.name + "</summary>", "", fence(g.examples.curl[0]), "", "</details>");
}
line("### 请求和预演不一致时");
line("- **401 或没有记录**　检查客户端是否读到了密钥、实例地址和预期配置文件。浏览器、容器、后台服务和本地终端各自有独立的运行环境。",
  "- **403 或无候选**　核对密钥是否停用、模型与后端权限、路由绑定和协议。完整聊天目录权限只影响专用文本对话入口。普通 Agent 接口按原权限执行。",
  "- **404**　检查路径是否重复了 `/v1` 或 `/v1beta`，以及客户端是否自动加了提供方名称。确认模型在当前网关上存在。",
  "- **429**　检查密钥上限、上游余额和冷却状态。其他上游错误请查看请求详情中的每次尝试。",
  "- **上游目录未列出预演入口**　部分服务只公布少数协议。先检查后端地址和配置，再按需在「试用」实测。目录声明不自动覆盖路由。",
  "- **文本正常但工具失败**　预演只推算第一个候选及其备选。历史工具测试只适用于对应后端、模型和入口。按需在「试用」验证流式工具调用、图像、推理和结构化输出。");
for (const [group, [name]] of Object.entries(groups)) {
  line("## " + name);
  for (const h of clients(group)) {
    line('<a id="' + h.id + '"></a>', "", "### " + h.name);
    const { status, note, source, alternative } = reviews[h.id];
    line("**" + statuses[status][0] + "**　" + note[0] + (source ? " [状态依据 ↗](" + source + ")" : "") +
      (alternative ? " · 另见 " + clientLink(alternative) : ""));
    line(h.setup[0] + (h.source && h.id !== "sdk" ? " [配置参考 ↗](" + h.source + ")" : ""));
    if (h.context) line("示例窗口 8192 用于演示。请根据实际可用的上下文和输出限制调整。");
    for (const protocol of h.protocols) {
      const g = makeGuide({ id: h.id, protocol, origin: h.remote ? "https://nexus.example.com" : origin, model });
      const title = g.spec.short + " · " + (h.endpoint ? "URL" : "Base URL") + " " + g.clientBase;
      line("<details><summary>" + title + "</summary>");
      if (h.id === "sdk") line("使用 [" + g.pkg + "](" + g.sdkSource + ")。");
      for (const b of g.examples.config) line("**" + b.label + "**", "", fence(b));
      if (g.verify) line("**验证**", "", fence({ format: "bash", code: g.verify }));
      if (h.byProtocol?.[protocol]) line(h.byProtocol[protocol][0]);
      line("</details>");
    }
    if (h.note) line(h.note[0]);
    if (!h.verify && !["sdk", "langchain"].includes(h.id)) line("在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。");
  }
}
const markdown = out.join("\n");
if (process.argv.includes("--check")) {
  if (readFileSync(target, "utf8") !== markdown) {
    console.error("Guide is stale. Run node scripts/render_client_guide.mjs");
    process.exitCode = 1;
  }
} else {
  writeFileSync(target, markdown);
  console.log("Wrote docs/client-integration.md");
}
