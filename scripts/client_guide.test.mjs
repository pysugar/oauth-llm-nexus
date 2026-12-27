// Run with node --test scripts/client_guide.test.mjs. No network, credentials or npm install required.
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { execFileSync } from "node:child_process";
import { fileURLToPath } from "node:url";
import { test } from "node:test";
import vm from "node:vm";

const sandbox = { window: {} };
vm.runInNewContext(readFileSync(new URL("../internal/ui/assets/connect-guide.js", import.meta.url), "utf8"), sandbox);
const { HARNESSES, groups, protocols, cliChecks, accessNotes, filterClients, inferClient, makeGuide, validModel, PLACEHOLDER,
  reviewDate, priority, statuses, reviews, catalogGroups, catalogSections } = sandbox.window.NexusConnectGuide;
const origin = "http://127.0.0.1:8086", model = "team-chat";
const chat = "openai-chat", responses = "openai-responses", messages = "anthropic", gemini = "gemini";
const guide = (id, protocol, opts = {}) => makeGuide({ origin, model, id, protocol, ...opts });
const config = (id, protocol) => guide(id, protocol).examples.config;
const json = (id, protocol) => JSON.parse(config(id, protocol).find(b => b.format === "json").code);
const provider = (id, protocol) => Object.values(json(id, protocol).providers)[0];

test("every preset has one consistent config per offered protocol", () => {
  assert.equal(new Set(HARNESSES.map(h => h.id)).size, HARNESSES.length);
  for (const h of HARNESSES) {
    assert.ok(groups[h.group] && h.protocols.length, h.id);
    assert.equal(inferClient(h.id + "-laptop"), h.id);
    for (const protocol of h.protocols) {
      const g = guide(h.id, protocol, { origin: origin + "/" });
      assert.equal(g.spec, protocols[protocol]);
      assert.ok(g.setup && guide(h.id, protocol, { lang: "en" }).setup, h.id);
      assert.equal(g.protocol, protocol);
      assert.ok(g.clientBase.startsWith(origin) && !g.clientBase.includes("/v1/v1"));
      for (const blocks of Object.values(g.examples)) {
        assert.ok(blocks.length > 0);
        for (const { code, format } of blocks) {
          assert.doesNotMatch(code, /undefined|\/api\/config|\/api\/gateway|sk-nx-[A-Za-z0-9]|https?:\/\/[^/\s]+\/\/|pkm-chat/);
          if (format === "json") JSON.parse(code);
        }
      }
      const curl = g.examples.curl[0].code;
      assert.ok(curl.includes(origin + g.path) && curl.includes(PLACEHOLDER) && curl.includes(model));
      assert.match(curl, /Content-Type: application\/json/);
      assert.ok(g.examples.python[1].code.includes('os.environ["NEXUS_API_KEY"]'));
      const chosenKey = "one-time-fixture";
      const custom = guide(h.id, protocol, { key: chosenKey });
      assert.ok(custom.examples.curl[0].code.includes(chosenKey));
      assert.ok(!custom.clientBase.includes(chosenKey));
      assert.ok(!guide(h.id, protocol).examples.curl[0].code.includes(chosenKey));
      if (custom.source) assert.match(custom.source, /^https:\/\//);
    }
  }
});

test("client name matching prefers specific versions and keeps existing Gemini keys working", () => {
  for (const [name, want] of Object.entries({
    "codex-app-2": "codex-app", "opencode-v1-personal": "opencode-v1", "qwen-code-v0": "qwen-code-v0",
    "claude-desktop": "claude-desktop", "pi-work": "pi-coding-agent", "hermes": "hermes-agent",
    "antigravity-cli": "agy", "gemini-cli": "gemini-cli", "my-app": "sdk", "other": "sdk"
  })) assert.equal(inferClient(name), want);
  assert.equal(guide("gemini-cli").h.group, "legacy");
  assert.equal(guide("agy").h.group, "coding");
  assert.equal(guide("agy").spec.streamPath, "/v1beta/models/{model}:streamGenerateContent");
  assert.match(guide("cc-switch", gemini).note, /Antigravity CLI/);
  assert.throws(() => guide("codex", chat));
  assert.throws(() => guide("claude-code", responses));
  assert.throws(() => guide("missing"));
});

test("Step Code and Droid distinguish the three interfaces behind two base URLs", () => {
  for (const [proto, kind, suffix] of [[chat, "generic-chat-completion-api", "/v1"], [responses, "openai", "/v1"], [messages, "anthropic", "/anthropic"]]) {
    const [droid] = json("droid", proto).customModels;
    assert.equal(droid.provider, kind);
    assert.equal(droid.apiKey, "$" + "{NEXUS_API_KEY}");
    const step = provider("stepcode", proto);
    assert.equal(step.api, protocols[proto].api);
    assert.equal(step.models[0].id, droid.model);
    assert.equal(step.baseUrl, origin + suffix);
    assert.equal(droid.baseUrl, step.baseUrl);
    assert.match(guide("stepcode", proto).verify, /^step --provider 'nexus[^']*' --model 'team-chat'/);
  }
  assert.throws(() => guide("stepcode", gemini));
});

test("client URLs account for each adapter's own suffix", () => {
  assert.equal(json("claude-code").env.ANTHROPIC_BASE_URL, origin + "/anthropic");
  assert.equal(json("claude-code").env.CLAUDE_CODE_SUBAGENT_MODEL, model);
  assert.equal(provider("opencode", messages).settings.baseURL, origin + "/anthropic/v1");
  assert.equal(provider("opencode", responses).package, "@opencode/ai/providers/openai-compatible/responses");
  assert.ok(json("opencode-v1").provider.nexus.npm);
  assert.equal(json("qwen-code").providers.nexus.model, model);
  assert.equal(json("qwen-code-v0").modelProviders.openai[0].id, model);
  assert.equal(guide("vscode", messages).clientBase, origin + "/anthropic/v1/messages");
  assert.equal(guide("vscode", responses).clientBase, origin + "/v1/responses");
  assert.equal(guide("chatbox").clientBase, origin);
  assert.equal(guide("cherry-studio").clientBase, origin + "/v1");
  assert.equal(guide("gemini-cli").clientBase, origin);
  assert.equal(guide("agy", chat).clientBase, origin);
  assert.match(config("agy", chat)[0].code, /AGY_LLM_GATEWAY_WIRE_PROTOCOL='openai'/);
  assert.match(config("agy", gemini)[0].code, /AGY_LLM_GATEWAY_WIRE_PROTOCOL='genai'/);
  for (const [protocol, suffix] of [[chat, "/v1"], [responses, "/v1"], [messages, "/anthropic"], [gemini, "/v1beta"]]) {
    for (const p of [provider("pi-coding-agent", protocol), Object.values(json("openclaw", protocol).models.providers)[0]]) {
      assert.equal(p.baseUrl, origin + suffix);
      assert.equal(p.api, protocols[protocol].api);
      assert.equal(p.models[0].id, model);
    }
  }
});

test("avoid mixing client-specific credentials and provider prefixes", () => {
  const [env, profile] = config("codex");
  assert.equal(profile.label, "~/.codex/nexus.config.toml");
  assert.match(env.code, /^export NEXUS_API_KEY=/);
  assert.match(profile.code, /env_key = "NEXUS_API_KEY"\nwire_api = "responses"/);
  assert.doesNotMatch(profile.code, /YOUR_NEXUS_KEY|requires_openai_auth/);
  assert.equal(config("codex-app")[0].label, "~/.codex/config.toml");
  assert.equal(provider("pi-coding-agent", messages).apiKey, "$NEXUS_API_KEY");
  assert.equal(json("openclaw", messages).models.providers["nexus-anthropic"].apiKey, "$" + "{NEXUS_API_KEY}");
  assert.equal(json("copilot-cli", responses).providers[0].wireApi, "responses");
  assert.equal(json("copilot-cli", messages).providers[0].type, "anthropic");
  assert.equal(json("zed", responses).language_models.openai_compatible.nexus.available_models[0].capabilities.chat_completions, false);
  assert.doesNotMatch(config("zed")[0].code + config("vscode")[0].code, /YOUR_NEXUS_KEY/);
  assert.match(guide("kimi-code", chat, { context: 32000 }).examples.config[0].code, /max_context_size = 32000/);
});

test("assistant checks target the same provider and model without replacing defaults", () => {
  for (const id of ["hermes-agent", "openclaw"]) {
    assert.equal(guide(id).protocol, responses);
    assert.ok(!cliChecks[id]?.live);
    for (const protocol of guide(id).h.protocols) {
      const g = guide(id, protocol, { model: "org/team-chat" });
      const [env, profile] = g.examples.config;
      assert.equal(env.code, "NEXUS_API_KEY=" + PLACEHOLDER);
      assert.doesNotMatch(profile.code + g.verify, /YOUR_NEXUS_KEY|--deliver|fallback_providers/);
      if (id === "hermes-agent") {
        const provider = profile.code.match(/^providers:\n  ([\w-]+):\n/)[1];
        const transport = { [responses]: "codex_responses", [chat]: "chat_completions", [messages]: "anthropic_messages" }[protocol];
        assert.ok(profile.code.includes('api: "' + g.clientBase + '"'));
        assert.match(profile.code, /key_env: NEXUS_API_KEY/);
        assert.ok(profile.code.includes("transport: " + transport));
        assert.match(profile.code, /default_model: "org\/team-chat"\n    models:\n      - "org\/team-chat"/);
        assert.doesNotMatch(profile.code, /base_url:|api_mode:/);
        assert.equal(g.verify, "hermes chat --provider 'custom:" + provider + "' --model 'org/team-chat' -q \"Reply OK\" --oneshot");
      } else {
        const root = JSON.parse(profile.code);
        assert.deepEqual(Object.keys(root), ["models"]);
        assert.deepEqual(Object.keys(root.models), ["providers"]);
        const [[provider, entry]] = Object.entries(root.models.providers);
        assert.equal(entry.models[0].id, "org/team-chat");
        assert.equal(entry.api, protocols[protocol].api);
        assert.equal(g.verify, "openclaw agent --session-id \"$(uuidgen)\" --model '" + provider + "/org/team-chat' --message 'Reply OK'");
      }
    }
  }
});

test("quote public model IDs safely, reject config substitutions and encode path segments", () => {
  for (const id of ["", "a\nb", "{env:KEY}", "../name", "a/\x00", "a b", "$HOME"]) assert.equal(validModel(id), false);
  const odd = "org/a'b:free";
  const sh = guide("pi-coding-agent", gemini, { model: odd });
  assert.equal(sh.path, "/v1beta/models/org%2Fa'b%3Afree:generateContent");
  assert.ok(sh.verify.includes("'\\''"));
  assert.equal(JSON.parse(sh.examples.config[1].code).providers["nexus-gemini"].models[0].id, odd);
  assert.ok(sh.examples.curl[0].code.includes("org%2Fa'\\''b%3Afree"));
  assert.doesNotMatch(sh.examples.curl[0].code, /\?key=/);
});

test("both previews distinguish advisory catalog evidence from the actual route", () => {
  const env = { window: {} }, state = { lang: "zh" };
  vm.runInNewContext(readFileSync(new URL("../internal/ui/assets/model-facts.js", import.meta.url), "utf8"), env);
  const facts = env.window.createModelFacts({ state });
  assert.equal(facts.catalogNotice({ upstream_protocol: chat }), "");
  assert.equal(facts.catalogNotice({ upstream_protocol: chat, advertised_protocols: [chat, responses] }), "");
  const mismatch = { upstream_protocol: chat, advertised_protocols: [responses] };
  assert.match(facts.catalogNotice(mismatch), /OpenAI Responses.*实测/);
  assert.match(facts.protocolReason("tools_require_responses"), /推理.*Responses/);
  state.lang = "en";
  assert.match(facts.catalogNotice(mismatch), /OpenAI Responses/);
  assert.match(facts.protocolReason("chat_fallback"), /succeeded on Chat/);
});

test("the directory covers all twenty CC Switch app types and keeps client variants distinct", () => {
  // farion1231/cc-switch@26cc203eb, AppType in src-tauri/src/app_config.rs.
  const apps = {
    Claude: "claude-code", ClaudeDesktop: "claude-desktop", Codex: "codex", Gemini: "gemini-cli",
    GrokBuild: "grok-build", OpenCode: "opencode", OpenClaw: "openclaw", Hermes: "hermes-agent",
    Pi: "pi-coding-agent", Mcode: "minimax-code", Kimi: "kimi-code", Dsh: "deepseek-harness",
    Agy: "agy", Omp: "oh-my-pi", Copilot: "copilot-cli", WorkBuddy: "workbuddy", Codebuddy: "codebuddy",
    ZCode: "zcode", Qoder: "qoder", StepCode: "stepcode"
  };
  assert.equal(new Set(Object.values(apps)).size, 20);
  for (const [app, id] of Object.entries(apps)) {
    const h = guide(id).h;
    assert.ok(h.source && h.setup.every(Boolean), app);
  }
  for (const name of ["copilot-app", "copilot-cli", "copilot-jetbrains", "cline", "cline-cli", "cline-cli-v2", "cursor", "cursor-cli", "roo-code"]) {
    assert.equal(inferClient(name + "-dev"), name);
  }
  assert.equal(guide("roo-code").h.group, "legacy");
  assert.ok(guide("qoder").h.conditional);
  assert.equal(config("qoder", messages)[0].format, "");
  assert.match(guide("qoder").setup, /\/model.*Custom/);
  assert.match(guide("cursor-cli").setup, /Grok Build/);
});

test("directory search handles alias punctuation, language, filters and selected protocols", () => {
  const matches = (term, protocol) => Array.from(filterClients(term, protocol), h => h.id);
  assert.equal(matches("").length, HARNESSES.length);
  assert.deepEqual(matches("D S H"), ["deepseek-harness"]);
  assert.deepEqual(matches("oh.my-pi"), ["oh-my-pi"]);
  assert.deepEqual(matches("mcode", responses), ["minimax-code"]);
  assert.deepEqual(matches("cbc", messages), []);
  assert.deepEqual(matches("C_B_C", chat), ["codebuddy"]);
  assert.deepEqual(matches("copilot", responses), ["copilot-cli"]);
  assert.deepEqual(matches("通义千问"), ["qwen-code"]);
  assert.deepEqual(matches("unknown-client"), []);
  for (const p of Object.keys(protocols)) {
    assert.deepEqual(matches("", p), Array.from(HARNESSES.filter(h => h.protocols.includes(p)), h => h.id));
  }
  for (const [id, check] of Object.entries(cliChecks)) {
    assert.match(check.version, /^\d+\.\d+\.\d+$/);
    assert.ok(check.protocols.length && check.protocols.every(p => guide(id).h.protocols.includes(p)));
  }
  assert.ok(!cliChecks["cline-cli"] && cliChecks["cline-cli-v2"]);
  assert.ok(accessNotes.some(note => note.name.includes("Devin")));
});

test("each client has a dated bilingual assessment independent of CLI test coverage", () => {
  const ids = Array.from(HARNESSES, h => h.id);
  assert.match(reviewDate, /^\d{4}-\d\d-\d\d$/);
  assert.deepEqual(Object.keys(reviews).sort(), [...ids].sort());
  for (const [id, { status, note, source, alternative }] of Object.entries(reviews)) {
    assert.ok(statuses[status]?.every(Boolean) && note.length === 2 && note.every(Boolean), id);
    if (id !== "pkm-app" && status !== "generic") assert.equal(new URL(source).protocol, "https:", id);
    if (alternative) assert.ok(alternative !== id && reviews[alternative]?.status === "active", id);
  }
  assert.equal(reviews["gemini-cli"].status, "migrating");
  assert.ok(cliChecks["gemini-cli"] && !cliChecks["gemini-cli"].live);
  assert.equal(reviews.continue.status, "stopped");
  assert.equal(reviews["roo-code"].status, "retired");
  assert.equal(reviews.aider.status, "quiet");
  assert.equal(reviews["opencode-v1"].alternative, "opencode");
  assert.equal(reviews["jetbrains-ai"].alternative, "jetbrains-air");
  assert.equal(reviews.traework.alternative, "trae");
  assert.ok(reviews["copilot-app"].status === "active" && guide("copilot-app").h.conditional);
});

test("priority, lifecycle, protocol and alias filters keep the directory complete and unique", () => {
  const ordered = list => Array.from(catalogSections(list)).flatMap(([group, clients]) => {
    assert.ok(catalogGroups[group].every(Boolean) && clients.length);
    return Array.from(clients, h => h.id);
  });
  const results = (term, protocol, status) => ordered(filterClients(term, protocol, status));
  assert.deepEqual(Array.from(priority), ["pkm-app", "pi-coding-agent", "opencode", "openclaw", "hermes-agent", "claude-code", "codex"]);
  assert.deepEqual(ordered(HARNESSES).slice(0, priority.length), Array.from(priority));
  assert.deepEqual(results("", "", "priority"), Array.from(priority));
  assert.deepEqual(results("hermes", responses, "priority"), ["hermes-agent"]);
  assert.deepEqual(results("hermes", gemini, "priority"), []);
  assert.deepEqual(results("gemini", gemini, "migrating"), ["gemini-cli"]);
  assert.deepEqual(results("opencode", chat, "legacy"), ["opencode-v1"]);
  assert.deepEqual(results("", responses, "retired"), []);
  const changed = results("", "", "changes");
  assert.deepEqual(changed.slice(0, 2), ["roo-code", "continue"]);
  assert.deepEqual(results("aider", chat, "changes"), ["aider"]);
  assert.deepEqual(results("trae", messages, "changes"), ["traework"]);
  assert.deepEqual(changed, Array.from(catalogSections(HARNESSES).find(([group]) => group === "legacy")[1], h => h.id));
  assert.deepEqual(results("", "", "unknown"), []);
  const all = Array.from(HARNESSES, h => h.id).sort();
  assert.deepEqual(ordered(HARNESSES).sort(), all);
  assert.deepEqual(Object.keys(statuses).flatMap(status => results("", "", status)).sort(), all);
});

test("live streaming and tool evidence stays scoped to the tested client protocol and model", () => {
  for (const [id, check] of Object.entries(cliChecks)) {
    for (const [p, models] of Object.entries(check.live || {})) {
      assert.ok(check.protocols.includes(p) && guide(id).h.protocols.includes(p));
      assert.ok(models.length && models.every(validModel));
      assert.equal(new Set(models).size, models.length);
    }
  }
  for (const id of ["opencode", "pi-coding-agent"]) {
    assert.equal(makeGuide({id, origin, model}).protocol, responses);
    assert.ok(cliChecks[id].live[responses].includes("gpt-6.2-sol"));
  }
  assert.ok(cliChecks["pi-coding-agent"].live[gemini].includes("gemini-4-hydrogen"));
  assert.ok(!cliChecks["gemini-cli"].live);
});

test("full endpoints, base URLs and protocol flags match each adapter", () => {
  for (const id of ["workbuddy", "codebuddy"]) {
    const [entry] = json(id).models;
    assert.equal(guide(id).clientBase, origin + "/v1/chat/completions");
    assert.equal(entry.url, guide(id).clientBase);
    assert.equal(entry.apiKey, PLACEHOLDER);
    assert.equal(entry.id, model);
    assert.ok(!json(id).availableModels);
    assert.throws(() => guide(id, responses));
  }
  for (const id of ["trae", "traework"]) {
    assert.ok(config(id, messages)[0].code.includes(origin + "/anthropic/v1/messages"));
    assert.ok(config(id, chat)[0].code.includes(origin + "/v1/chat/completions"));
  }
  for (const [proto, backend, apiType, crush] of [
    [chat, "chat_completions", "openai-chat-completions", "completions"],
    [responses, "responses", "openai-responses", "responses"],
    [messages, "messages", "anthropic-messages", "messages"]
  ]) {
    const [rule] = json("zcode", proto).config.providerConfigRules.providerRules;
    assert.equal(rule.config.api.type, apiType);
    assert.equal(rule.config.api.baseUrl, origin + (proto === messages ? "/anthropic" : "/v1"));
    assert.equal(rule.config.personalModelIds[0], model);
    assert.equal(rule.config.access.apiKey, PLACEHOLDER);
    for (const id of ["opencode", "cursor-cli", "grok-build", "kilo-code", "crush", "kiro-crew", "openchamber", "jetbrains-air"]) {
      assert.equal(guide(id, proto).clientBase, origin + (proto === messages ? "/anthropic/v1" : "/v1"));
    }
    assert.equal(provider("crush", proto).type, crush);
    const grok = config("grok-build", proto)[1];
    assert.ok(grok.code.includes('api_backend = "' + backend + '"') && grok.code.includes('env_key = "NEXUS_API_KEY"'));
    assert.ok(!grok.code.includes(PLACEHOLDER));
    assert.ok(config("minimax-code", proto)[0].code.includes("api: " + protocols[proto].api));
    assert.ok(config("oh-my-pi", proto)[1].code.includes("api: " + protocols[proto].api));
    assert.ok(config("deepseek-harness", proto)[1].code.includes("api: " + protocols[proto].api));
  }
  assert.match(config("dify", responses)[0].code, /Responses API \(\/responses\)/);
  assert.match(config("dify", chat)[0].code, /Chat Completions API/);
  assert.match(config("cline-cli-v2")[1].code, /--provider openai --apikey "\$NEXUS_API_KEY" --baseurl/);
});

test("Magpie accepts four provider bases and CC Switch gives agy the root URL", () => {
  for (const [wire, field, suffix] of [
    [chat, "url", "/v1"], [responses, "responses", "/v1"], [messages, "anthropic", "/anthropic"], [gemini, "gemini", "/v1beta"]
  ]) {
    const [key, add] = config("magpie", wire);
    assert.ok(key.code.includes(PLACEHOLDER));
    assert.ok(add.code.includes("magpie provider add Nexus " + field + "='" + origin + suffix + "'"));
    assert.ok(add.code.includes('key="$NEXUS_API_KEY"') && !add.code.includes(PLACEHOLDER));
  }
  for (const [wire, flag] of [[chat, "openai"], [gemini, "genai"]]) {
    assert.equal(guide("cc-switch", wire).clientBase, origin);
    const [block] = config("cc-switch", wire);
    assert.match(block.label, /Antigravity CLI/);
    assert.ok(block.code.includes("Wire protocol " + flag));
  }
  assert.match(config("cc-switch", messages)[0].code, /ANTHROPIC_BASE_URL.*\/anthropic/);
  assert.match(config("cc-switch", responses)[0].code, /wire_api\s+responses/);
});

test("each file layout preserves the client’s own secret and model conventions", () => {
  const [, omp] = config("oh-my-pi", messages);
  assert.equal(omp.label, "~/.omp/agent/models.yml");
  assert.match(omp.code, /baseUrl: .*\/anthropic"\n    auth: apiKey\n    apiKey: NEXUS_API_KEY/);
  const [, dsh] = config("deepseek-harness");
  assert.equal(dsh.label, "~/.dsh/profiles/web/cordis.patch.yml");
  assert.match(dsh.code, /^- id: llm-pi-ai\n/);
  assert.match(dsh.code, /apiKeyEnv: NEXUS_API_KEY/);
  assert.match(dsh.code, /baseURL:/);
  assert.match(config("minimax-code")[0].code, /^custom_provider:/);
  assert.equal(config("zcode")[0].label, "~/.zcode/v2/provider_config.json");
  assert.equal(config("workbuddy")[0].label, "~/.workbuddy/models.json");
  assert.equal(config("codebuddy")[0].label, "~/.codebuddy/models.json");
  assert.match(config("raycast")[0].code, /api_keys:\n      nexus:\n/);
  assert.ok(!config("raycast")[0].code.includes(PLACEHOLDER));
  assert.equal(json("nanobot").agents.defaults.model, "nexus/" + model);
  assert.equal(json("goose").api_key_env, "NEXUS_API_KEY");
  for (const id of ["kiro-crew", "jetbrains-air", "openchamber"]) {
    assert.equal(guide(id).h.group, "delegated");
    for (const p of [chat, responses, messages]) {
      const entries = config(id, p);
      assert.deepEqual(entries.slice(0, 2), config("opencode", p));
      assert.ok(entries.slice(2).every(b => !b.code.includes(PLACEHOLDER)));
    }
  }
  assert.equal(JSON.parse(config("kiro-crew")[2].code).agent.acp_backend, "opencode");
  assert.equal(JSON.parse(config("jetbrains-air")[2].code).agent_servers["Nexus (OpenCode)"].args[0], "acp");
  assert.match(config("t3-code")[0].code, /ANTHROPIC_AUTH_TOKEN/);
});

test("the checked-in Markdown was rendered from the console's presets", () => {
  execFileSync(process.execPath, [fileURLToPath(new URL("./render_client_guide.mjs", import.meta.url)), "--check"]);
  const markdown = readFileSync(new URL("../docs/client-integration.md", import.meta.url), "utf8");
  assert.ok(markdown.includes(reviewDate));
  const anchors = [...markdown.matchAll(/<a id="([^"]+)"><\/a>/g)].map(m => m[1]);
  assert.equal(anchors.length, HARNESSES.length);
  for (const h of HARNESSES) {
    assert.ok(anchors.includes(h.id) && markdown.includes("](#" + h.id + ")"), h.id);
    assert.ok(markdown.includes(reviews[h.id].note[0]), h.id);
  }
  const sections = [...markdown.matchAll(/<details><summary>[^\n]*<\/summary>\n\n[\s\S]*?\n\n<\/details>/g)];
  assert.equal(sections.length, Object.keys(protocols).length + HARNESSES.reduce((n, h) => n + h.protocols.length, 0));
});
