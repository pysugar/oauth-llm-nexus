// Run the actual Try view with in-memory controls and a stub gateway. No live requests.
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { setImmediate as tick } from "node:timers/promises";
import { test } from "node:test";
import vm from "node:vm";

const source = readFileSync(new URL("../internal/ui/assets/tester-view.js", import.meta.url), "utf8");
const chat = ["openai-chat", "openai-responses", "anthropic", "gemini"];
const reply = (status, data = {}) => ({
  ok: true, status: 200, data: { ok: status === 200, status_code: status, ...data }
});

async function fixture({ profiles = chat, open = {}, respond = () => reply(200) } = {}) {
  const nodes = new Map(), sent = [], plans = [];
  const el = (tag, attrs, ...children) => ({ tag, ...attrs, children: children.flat(Infinity).filter(Boolean) });
  function box(id) {
    if (!nodes.has(id)) nodes.set(id, {
      contains: () => false, querySelector: () => null,
      replaceChildren(...items) { this.children = items.flat(Infinity).filter(Boolean); }
    });
    return nodes.get(id);
  }
  const walk = node => [node, ...(node.children || []).flatMap(walk)];
  const actions = () => walk(box("testerActions"));
  const compare = () => actions().find(n => n.id === "testChatProtocols");
  const results = () => walk(box("testerResults")).map(n => n.text).filter(Boolean);
  const message = tag => walk(box("testerMessage")).filter(n => n.tag === tag);
  const window = {};
  vm.runInNewContext(source, { window, document: { getElementById: box }, URLSearchParams, AbortController });
  const view = window.createTesterView({
    el, state: { lang: "en", providers: [], view: "tester" }, setView() {},
    parts: {
      put: (root, ...items) => root.replaceChildren(...items),
      button: (text, onClick) => el("button", { text, onClick }),
      tag: (_, text) => el("span", { text })
    },
    facts: { proto: String, said: String, kind: String, capabilities: () => [], load: async () => {} },
    async apiJSON(path, opts) {
      if (path.startsWith("/api/gateway/test/plan?")) {
        plans.push(path);
        return { ok: true, data: { test_profiles: profiles, provider: "primary", upstream_model: "target" } };
      }
      assert.equal(path, "/api/gateway/test");
      assert.equal(opts.method, "POST");
      sent.push(JSON.parse(opts.body));
      return respond(sent.length, opts.signal);
    }
  });
  view.open({ model: "alias", ...open });
  view.enter();
  await tick();
  assert.equal(sent.length, 0);
  return { view, sent, plans, compare, results, message, actions, inputs: box("testerInputs") };
}

test("one click sends four serial probes for the same sample and target, without saving checkups", async () => {
  let active = 0, peak = 0;
  const ui = await fixture({ respond: async n => {
    peak = Math.max(peak, ++active);
    await tick();
    active--;
    return n === 3 ? reply(200) : reply(200, { tool_calls: [{ name: "get_weather", args: "{}" }] });
  } });
  ui.message("textarea")[0].onInput({ target: { value: "Weather?" } });
  ui.message("select")[1].onChange({ target: { value: "function" } });
  const launch = ui.compare().onClick;
  const done = launch();
  assert.equal(ui.inputs.disabled, true);
  await launch(); // A second click while busy must not start another batch.
  await done;
  assert.equal(peak, 1);
  assert.deepEqual(ui.sent, chat.map(protocol => ({
    model: "alias", provider: "", native: false, expected_provider: "primary", expected_model: "target",
    prompt: "Weather?", system: "", tool: "function", effort: "", image: "", stream: true, protocol
  })));
  assert.ok(ui.results().includes("3 with tool calls"));
  assert.ok(ui.results().includes("The model did not request the offered tool."));
  assert.equal(ui.inputs.disabled, false);
});

test("protocol-specific errors allow later protocols, shared failures stop further spending", async () => {
  for (const status of [403, 404, 401, 402, 429, 409, 0]) {
    const ui = await fixture({ respond: n => {
      if (n !== 2) return reply(200);
      if (!status) throw new Error("offline");
      if (status === 409) return { ok: false, status, data: { code: "test_target_changed" } };
      return reply(status);
    } });
    await ui.compare().onClick();
    const count = [403, 404].includes(status) ? 4 : 2;
    assert.equal(ui.sent.length, count, String(status));
    assert.equal(ui.results().filter(t => t === "Not sent").length, 4 - count);
    assert.equal(ui.plans.length, status === 409 ? 2 : 1);
    assert.equal(ui.inputs.disabled, false);
  }
});

test("leaving Try aborts the active request and skips the rest", async () => {
  const ui = await fixture({ respond: (_, signal) => new Promise((resolve, reject) => {
    signal.addEventListener("abort", () => reject(signal.reason), { once: true });
  }) });
  const done = ui.compare().onClick();
  ui.view.stopAll();
  await done;
  assert.equal(ui.sent.length, 1);
  assert.ok(ui.results().includes("Stopped"));
  assert.equal(ui.results().filter(t => t === "Not sent").length, 3);
  assert.equal(ui.inputs.disabled, false);
});

test("free-form tools use OpenAI only, and A/B, replay and auxiliary models stay independent", async () => {
  const ui = await fixture();
  ui.message("select")[1].onChange({ target: { value: "custom" } });
  await ui.compare().onClick();
  assert.deepEqual(ui.sent.map(r => r.protocol), chat.slice(0, 2));
  ui.actions().find(n => n.text === "+ Compare another model").onClick();
  await tick();
  assert.equal(ui.compare(), undefined);
  for (const opts of [{ open: { replay: "request-id", protocol: chat[0] } }, { profiles: ["embeddings"] }, { profiles: ["rerank"] }]) {
    assert.equal((await fixture(opts)).compare(), undefined);
  }
});
