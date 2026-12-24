// Render docs/client-integration.md from the Connect view's guide data (internal/ui/assets/connect-guide.js),
// so the console and the document never drift apart. Run: node scripts/render_client_guide.mjs
import { readFileSync, writeFileSync } from "node:fs";
import vm from "node:vm";

const src = readFileSync(new URL("../internal/ui/assets/connect-guide.js", import.meta.url), "utf8");
const sandbox = { window: {} };
vm.runInNewContext(src, sandbox);
const { SOP, HARNESSES } = sandbox.window.NexusConnectGuide;

const o = "http://<nexus-host>:8086", k = "sk-nx-你的客户端密钥", m = "pkm-chat";
const fence = (code, lang = "") => "```" + lang + "\n" + code + "\n```";
const langOf = (label) => label.endsWith(".json") ? "json" : label.endsWith(".toml") ? "toml"
  : label.endsWith(".yaml") ? "yaml" : /python|langchain|genai/i.test(label) ? "python"
  : /shell|zshrc|\.env/i.test(label) ? "bash" : "";

const out = [
  "# 客户端接入指南：把常见 Harness 接到 Nexus",
  "",
  "> 本文由 `scripts/render_client_guide.mjs` 从 `/ui` 的「客户端接入」数据（`internal/ui/assets/connect-guide.js`）生成，修改请改数据后重新运行脚本。",
  "> 示例中 `" + o + "` 换成实例地址（pn51 为 `http://192.168.1.60:8086`），`" + k + "` 换成在「客户端接入 → 客户端密钥」签发的密钥，`" + m + "` 换成 `GET /v1/models` 中的模型或路由别名。",
  "> 控制台里的同一份指南会自动填入当前实例地址、密钥与所选模型。",
  "",
  "## 通用 SOP",
  "",
  ...SOP.map((s, i) => (i + 1) + ". " + s.zh.split("{o}").join(o)),
  "",
  "## 入口速查",
  "",
  "| 协议 | Base URL | 认证头 |",
  "| --- | --- | --- |",
  "| OpenAI Chat Completions / Responses / Embeddings / Rerank | `" + o + "/v1` | `Authorization: Bearer <key>` |",
  "| Anthropic Messages | `" + o + "/anthropic`（也可直接 `" + o + "/v1/messages`） | `x-api-key: <key>` 或 Bearer |",
  "| Gemini（generateContent / streamGenerateContent / countTokens / embedContent） | `" + o + "`（客户端拼 `/v1beta/models/...`） | `x-goog-api-key: <key>` 或 `?key=` |",
  "| 私有问答策略入口（官方 OpenAI、store:false） | `" + o + "/v1/policies/openai-api/chat/completions` | Bearer |",
  "",
  "另有 `POST /v1/messages/count_tokens`（Anthropic、Gemini 由上游计数，其他后端为估算值）和 `POST /v1/responses/compact`（仅 OpenAI 后端）。不提供 `/v1/images/*`、`/v1/audio/*`。",
  "",
];
for (const h of HARNESSES) {
  out.push("## " + h.name, "", "协议：" + h.protocol, "", "配置位置：" + h.where.zh, "");
  h.steps.forEach((s, i) => out.push((i + 1) + ". " + s.zh));
  out.push("");
  for (const s of h.snippets) out.push("**" + s.label + "**", "", fence(s.code(o, k, m), langOf(s.label)), "");
  out.push("**验证**", "", fence(h.verify(o, k, m), "bash"), "");
  if (h.notes.length) { out.push("注意："); h.notes.forEach((n) => out.push("- " + n.zh)); out.push(""); }
}
writeFileSync(new URL("../docs/client-integration.md", import.meta.url), out.join("\n"));
console.log("wrote docs/client-integration.md");
