// Single source for the console, the Markdown guide and the configuration checks.
// Renderers receive a public model ID. Only the client can add a local provider prefix.
(() => {
  "use strict";

  const CHAT = "openai-chat", RESP = "openai-responses", MSG = "anthropic", GEM = "gemini";
  const protocols = {
    [CHAT]: { name: "OpenAI Chat Completions", short: "Chat", base: "/v1", path: "/v1/chat/completions", api: "openai-completions", auth: "Authorization: Bearer" },
    [RESP]: { name: "OpenAI Responses", short: "Responses", base: "/v1", path: "/v1/responses", api: "openai-responses", auth: "Authorization: Bearer" },
    [MSG]: { name: "Anthropic Messages", short: "Messages", base: "/anthropic", path: "/anthropic/v1/messages", api: "anthropic-messages", auth: "x-api-key" },
    [GEM]: { name: "Gemini API", short: "Gemini", base: "", path: "/v1beta/models/{model}:generateContent",
      streamPath: "/v1beta/models/{model}:streamGenerateContent", api: "google-generative-ai", auth: "x-goog-api-key" }
  };
  const groups = {
    coding: ["编程 Agent", "Coding agents"],
    desktop: ["桌面 Agent", "Desktop agents"],
    assistants: ["个人助手", "Assistants"],
    editors: ["编辑器", "Editors"],
    delegated: ["通过其他 Agent 接入", "Via another agent"],
    apps: ["应用与 SDK", "Apps & SDKs"],
    legacy: ["旧版与兼容", "Legacy & compatibility"]
  };
  const q = JSON.stringify;
  const sh = value => "'" + value.replaceAll("'", "'\\''") + "'";
  const block = (label, code, format = "") => ({ label, code, format });
  const json = (label, value) => block(label, q(value, null, 2), "json");
  const shell = code => block("Shell", code, "bash");
  const exportsFor = vars => Object.entries(vars).map(([key, value]) => "export " + key + "=" + sh(value)).join("\n");
  const env = key => shell(exportsFor({ NEXUS_API_KEY: key }));
  const envFile = (label, key) => block(label, "NEXUS_API_KEY=" + key, "dotenv");
  const ref = (id, model) => id + "/" + model;
  const file = "~/.config/opencode/opencode.json";
  const custom = [CHAT, RESP, MSG];
  const all = [...custom, GEM];
  const providerName = { [CHAT]: "nexus", [RESP]: "nexus-responses", [MSG]: "nexus-anthropic", [GEM]: "nexus-gemini" };
  const pyHead = 'import os\n';
  const prompt = "Reply OK";
  const keyVar = 'os.environ["NEXUS_API_KEY"]';

  function generic({ protocol, spec, base, origin, path, key, model }) {
    const headers = ["Content-Type: application/json"];
    const messages = [{ role: "user", content: prompt }];
    let body, python, vars;
    if (protocol === GEM) {
      headers.push("x-goog-api-key: " + key);
      body = { contents: [{ role: "user", parts: [{ text: prompt }] }] };
      vars = { GOOGLE_GEMINI_BASE_URL: origin, GEMINI_API_KEY: key };
      python = 'from google import genai\nfrom google.genai import types\n\nclient = genai.Client(api_key=' + keyVar +
        ', http_options=types.HttpOptions(base_url=' + q(base) + ', api_version="v1beta"))\nprint(client.models.generate_content(model=' + q(model) + ', contents=' + q(prompt) + ').text)';
    } else if (protocol === MSG) {
      headers.push("x-api-key: " + key, "anthropic-version: 2023-06-01");
      body = { model, max_tokens: 512, messages };
      vars = { ANTHROPIC_BASE_URL: base, ANTHROPIC_API_KEY: key };
      python = 'import anthropic\n\nclient = anthropic.Anthropic(base_url=' + q(base) + ', api_key=' + keyVar +
        ')\nprint(client.messages.create(model=' + q(model) + ', max_tokens=512, messages=' + q(messages) + ').content[0].text)';
    } else {
      headers.push("Authorization: Bearer " + key);
      body = protocol === RESP ? { model, input: prompt } : { model, messages };
      vars = { OPENAI_BASE_URL: base, OPENAI_API_KEY: key };
      python = 'from openai import OpenAI\n\nclient = OpenAI(base_url=' + q(base) + ', api_key=' + keyVar + ')\n' +
        (protocol === RESP ? 'print(client.responses.create(model=' + q(model) + ', input=' + q(prompt) + ').output_text)'
          : 'print(client.chat.completions.create(model=' + q(model) + ', messages=' + q(messages) + ').choices[0].message.content)');
    }
    const curl = ["curl -sS -i " + sh(origin + path), ...headers.map(h => "-H " + sh(h)), "--data " + sh(q(body))].join(" \\\n  ");
    return {
      curl: [block("curl · " + spec.short, curl, "bash")],
      python: [env(key), block("Python · " + spec.short, pyHead + python, "python")],
      shell: [shell(exportsFor(vars))]
    };
  }

  const cliCheck = (program, model) => program + " " + sh(model) + " " + sh(prompt);
  const codexConfig = (label, { base, model }) => block(label,
    'model = ' + q(model) + '\nmodel_provider = "nexus"\n\n[model_providers.nexus]\nname = "Nexus"\nbase_url = ' +
    q(base) + '\nenv_key = "NEXUS_API_KEY"\nwire_api = "responses"', "toml");
  const gui = ({ clientBase, model, key }) => "Base URL   " + clientBase + "\nAPI Key    " + key + "\nModel ID   " + model;
  const sources = {
    openCode: "https://opencode.ai/docs/providers/",
    qwen: "https://qwenlm.github.io/qwen-code-docs/en/users/configuration/model-providers/",
    openClaw: "https://docs.openclaw.ai/gateway/config-tools/custom-providers"
  };

  const magpie = name => "https://github.com/yetone/magpie/blob/78e6cd318f2bd1eca4d45713e154dbd623a5a678/internal/agent/" + name + ".go";
  const buddyModels = dir => ({ model, clientBase, key }) => [json("~/." + dir + "/models.json", {
    models: [{ id: model, name: "Nexus · " + model, vendor: "nexus", url: clientBase, apiKey: key, supportsToolCall: true }]
  })];
  const buddyNote = ["url 填完整请求地址。已有非空 availableModels 时，把模型 ID 也加入该列表。仅在后端支持工具时启用 supportsToolCall。", "Use the full request URL. Append the ID to a nonempty availableModels list. Enable supportsToolCall only for a tool-capable backend."];

  const fullUrlFields = ({ clientBase, spec, key, model }) => [block("Custom Model", "API format  " + spec.name + "\nFull URL    " + clientBase + "\nModel ID    " + model + "\nAPI Key     " + key)];
  const openCodeCompatible = label => ({ model, base, key }) => [env(key), json(label, { provider: {
    nexus: { npm: "@ai-sdk/openai-compatible", name: "Nexus", options: { baseURL: base, apiKey: "{env:NEXUS_API_KEY}" }, models: { [model]: { name: model } } }
  } })];

  const openCodeConfig = ({ clientBase, key, model, protocol, provider }) => {
    const pkg = { [CHAT]: "openai-compatible", [RESP]: "openai-compatible/responses", [MSG]: "anthropic-compatible" }[protocol];
    return [env(key), json(file, { $schema: "https://opencode.ai/config.json", providers: {
      [provider]: { name: "Nexus", env: ["NEXUS_API_KEY"], package: "@opencode/ai/providers/" + pkg,
        settings: { baseURL: clientBase }, models: { [model]: { name: model } } }
    } })];
  };
  const grokConfig = ({ clientBase, key, protocol, model, provider, context }) => [env(key),
    block("~/.grok/config.toml", "[model." + q(ref(provider, model)) + "]\nmodel = " + q(model) +
      "\nname = " + q("Nexus · " + model) + "\nbase_url = " + q(clientBase) + '\nenv_key = "NEXUS_API_KEY"\napi_backend = ' +
      q({ [CHAT]: "chat_completions", [RESP]: "responses", [MSG]: "messages" }[protocol]) + "\ncontext_window = " + context, "toml")];

  const HARNESSES = [
    {
      id: "claude-code", name: "Claude Code", group: "coding", protocols: [MSG], aliases: ["claude"],
      source: "https://code.claude.com/docs/en/llm-gateway-connect",
      setup: ["把 env 合并到用户设置。主模型、子代理和各档模型先共用一个允许的别名，需要时再分别指定。", "Merge env into your user settings. Start all tiers and subagents on one permitted alias, then adjust each as needed."],
      snippets: ({ base, key, model }) => [json("~/.claude/settings.json", { env: {
        ANTHROPIC_BASE_URL: base, ANTHROPIC_AUTH_TOKEN: key, ANTHROPIC_MODEL: model,
        ANTHROPIC_DEFAULT_OPUS_MODEL: model, ANTHROPIC_DEFAULT_SONNET_MODEL: model, ANTHROPIC_DEFAULT_HAIKU_MODEL: model,
        CLAUDE_CODE_SUBAGENT_MODEL: model
      } })],
      verify: () => 'claude -p "Reply OK"',
      note: ["Claude Code 用 Bearer。检查终端里冲突的 ANTHROPIC_API_KEY 和旧网关地址。count_tokens 可能返回估算值。", "Claude Code uses Bearer. Check your shell for a conflicting ANTHROPIC_API_KEY or gateway URL. Token counts may be estimates."]
    },
    {
      id: "codex", name: "Codex CLI", group: "coding", protocols: [RESP],
      source: "https://learn.chatgpt.com/docs/config-file/config-advanced",
      setup: ["Codex CLI 0.134+ 可用独立的 nexus 配置。只在启动 Codex 的终端设置密钥，用 --profile nexus 启用，原有默认配置保持不变。", "On Codex CLI 0.134+, use a separate nexus profile. Set the key in the launching shell and pass --profile nexus to keep your defaults intact."],
      snippets: ctx => [env(ctx.key), codexConfig("~/.codex/nexus.config.toml", ctx)],
      verify: () => 'codex exec --profile nexus "Reply OK"',
      note: ["在可信项目目录里运行。需要全局默认时，将同一配置合并到 ~/.codex/config.toml，顶层键应放在第一个表之前。服务端 /responses/compact 仅支持 OpenAI 后端。", "Run in a trusted project. For a global default merge the same settings into ~/.codex/config.toml with top-level keys before any table. Server-side /responses/compact requires the OpenAI backend."]
    },
    {
      id: "agy", name: "Antigravity CLI · agy", group: "coding", protocols: [GEM, CHAT], root: true, secure: true, aliases: ["antigravity-cli"],
      source: "https://docs.cloud.google.com/gemini/enterprise/docs/ai-developer-tools/connect-enterprise-gateway",
      setup: ["新接入优先使用 agy 的网关模式。在专用终端设置变量，地址只填根地址。以下命令使用独立进程，避免沿用已有服务的配置。", "For new setups use agy gateway mode. Set the variables in a dedicated shell with the root URL. The command runs independently of any shared server."],
      snippets: ({ origin, key, model, protocol }) => [shell(exportsFor({
        AGY_LLM_GATEWAY_URL: origin, AGY_LLM_GATEWAY_API_KEY: key,
        AGY_LLM_GATEWAY_WIRE_PROTOCOL: protocol === GEM ? "genai" : "openai", AGY_LLM_GATEWAY_MODELS: model
      }))],
      verify: ({ model }) => "agy --no-server --model " + sh(model) + ' --print "Reply OK"',
      note: ["远程地址要用 HTTPS。管理策略优先。关闭专用终端即可结束这组环境变量的作用，日常 settings.json 无需改动。", "Remote hosts require HTTPS. Admin policy takes precedence. Close this shell to discard the variables. No edits to your usual settings.json are needed."]
    },
    {
      id: "gemini-cli", name: "Gemini CLI · gemini", group: "legacy", protocols: [GEM], aliases: ["gemini"],
      source: "https://github.com/google-gemini/gemini-cli#gemini-cli",
      setup: ["已有 gemini 用户可沿用 API Key 模式。Google 已将个人用户迁往 Antigravity CLI，新接入请选 agy。这里的地址只填根地址。", "Existing gemini installations can keep using API key mode. Google moved personal users to Antigravity CLI. Choose agy for a new setup. Supply the root URL here."],
      snippets: ({ origin, model, key }) => [
        block("~/.gemini/.env", "GOOGLE_GEMINI_BASE_URL=" + origin + "\nGEMINI_API_KEY=" + key, "dotenv"),
        json("~/.gemini/settings.json", { security: { auth: { selectedType: "gemini-api-key" } }, model: { name: model } })
      ],
      verify: ({ model }) => "gemini -m " + sh(model) + ' -p "Reply OK"',
      note: ["流式请求使用 :streamGenerateContent。若辅助任务单独请求内置模型，请在请求记录里查出名称，再检查别名和密钥权限。", "Streams use :streamGenerateContent. For auxiliary calls to built-in models, check their names in Requests before adjusting aliases and grants."]
    },
    {
      id: "opencode", name: "OpenCode 2.x", group: "coding", protocols: [RESP, CHAT, MSG], messagesV1: true,
      source: sources.openCode,
      setup: ["OpenAI 模型优先选 Responses。把条目合并进 providers，在 /models 选择 Nexus 模型。已有 OpenCode 1.x 请选旧版模板。", "Start with Responses for OpenAI models. Merge the entry into providers and select the Nexus model in /models. Use the legacy template for 1.x."],
      snippets: openCodeConfig,
      verify: ({ provider, model }) => cliCheck("opencode run --standalone --model", ref(provider, model)),
      byProtocol: { [MSG]: ["Messages 适配器只追加 /messages，配置里保留 /anthropic/v1。", "The Messages adapter appends /messages only. Keep /anthropic/v1 in its base URL."] }
    },
    {
      id: "copilot-cli", name: "GitHub Copilot CLI", group: "coding", protocols: custom, aliases: ["copilot", "github-copilot-cli"],
      source: "https://docs.github.com/en/copilot/reference/copilot-cli-reference/cli-config-dir-reference",
      setup: ["分别合并 providers 和 models 两个数组。下方命令在 macOS 或 Linux 环境里读取密钥，模型需显式声明。", "Merge the providers and models arrays separately. The command reads the key on macOS or Linux. Declare the model explicitly."],
      snippets: ({ key, provider, protocol, base, model }) => [env(key), json("~/.copilot/providers.json", {
        providers: [{ name: provider, baseUrl: base, apiKeyCommand: "printenv NEXUS_API_KEY",
          ...(protocol === MSG ? { type: "anthropic" } : { type: "openai", wireApi: protocol === RESP ? "responses" : "completions" }) }],
        models: [{ id: model, provider, name: model }]
      })],
      verify: ({ provider, model }) => "copilot --model " + sh(ref(provider, model)) + ' -p "Reply OK"'
    },
    {
      id: "pi-coding-agent", name: "Pi Coding Agent", group: "coding", protocols: [RESP, GEM, CHAT, MSG], aliases: ["pi", "pi-agent"],
      source: "https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/models-configuration.md",
      setup: ["同时使用 OpenAI 和 Gemini 时，分别生成 Responses 和 Gemini 模板，将两个条目合并到同一个 providers 对象。重启 Pi 后用 /model 切换。指定 PI_CODING_AGENT_DIR 时使用该目录的 models.json。", "For OpenAI and Gemini, generate Responses and Gemini templates and merge both entries into one providers object. Restart Pi and switch with /model. If set, PI_CODING_AGENT_DIR contains models.json."],
      snippets: ({ clientBase, key, spec, model, provider }) => [env(key), json("~/.pi/agent/models.json", {
        $schema: "https://pi.dev/schemas/models.schema.json",
        providers: { [provider]: { baseUrl: clientBase, api: spec.api, apiKey: "$NEXUS_API_KEY", models: [{ id: model, name: model }] } }
      })],
      verify: ({ provider, model }) => "pi --model " + sh(ref(provider, model)) + ' --print "Reply OK"',
      note: ["$NEXUS_API_KEY 是 Pi 读取环境变量的写法。若模型不在轮换列表，检查 settings.json 的 enabledModels。", "Pi resolves $NEXUS_API_KEY from the environment. Check enabledModels in settings.json if the model is missing from the cycle."]
    },
    {
      id: "antigravity", name: "Antigravity App", group: "desktop", protocols: [GEM, CHAT], root: true, secure: true,
      source: "https://docs.cloud.google.com/gemini/enterprise/docs/ai-developer-tools/connect-enterprise-gateway",
      setup: ["在支持企业网关的版本中合并以下设置。远程地址须用 HTTPS，HTTP 仅限本机。管理策略和 AGY_LLM_GATEWAY_* 环境变量优先。", "Merge these settings in an Enterprise Gateway capable version. Remote hosts require HTTPS. HTTP works only on loopback. Admin policy and AGY_LLM_GATEWAY_* variables take precedence."],
      snippets: ({ origin, key, model, protocol }) => [json("~/.gemini/config/config.json", {
        gateway: { enabled: true, url: origin, apiKey: key, wireProtocol: protocol === GEM ? "genai" : "openai" },
        models: { defaultModelId: model, list: [{ modelId: model }] }
      })],
      note: ["这份文件也可能影响 agy。仅配置命令行时请选择 Antigravity CLI 模板。旧版可能读取 ~/.antigravity/settings.json。", "This file may also affect agy. Choose Antigravity CLI for a shell-only setup. Older versions may read ~/.antigravity/settings.json."]
    },
    {
      id: "qwen-code", name: "Qwen Code 1.x", group: "coding", protocols: [CHAT], aliases: ["qwen", "通义千问"],
      source: magpie("qwen"),
      setup: ["适用于使用 providers 的 1.x 版本。把密钥写在用户设置中，模型列表里用裸 ID，启动模型加 nexus/ 前缀。使用 modelProviders 的版本请选 0.x。", "For 1.x builds using providers. Keep the key in user settings. Use a bare model ID in the list and prefix the startup model with nexus/. For modelProviders use the 0.x preset."],
      snippets: ({ base, model, key }) => [json("~/.qwen/settings.json", {
        providers: { nexus: { baseUrl: base, apiKey: key, model, models: [{ model, displayName: model }] } },
        model: { name: ref("nexus", model) }, security: { auth: { selectedType: "openai" } }
      })],
      verify: () => 'qwen -p "Reply OK"'
    },
    {
      id: "kimi-code", name: "Kimi Code CLI", group: "coding", protocols: custom, aliases: ["kimi"],
      source: "https://moonshotai.github.io/kimi-code/en/configuration/providers",
      setup: ["向现有配置追加提供方和模型表，用 /model 选择新别名。旧版可能读取 ~/.kimi/config.toml。", "Append the provider and model tables and select the alias with /model. Older releases may read ~/.kimi/config.toml."],
      snippets: ({ provider, protocol, model, base, key, context }) => [
        block("~/.kimi-code/config.toml", "[providers." + provider + "]\ntype = " + q({ [CHAT]: "openai", [RESP]: "openai_responses", [MSG]: "anthropic" }[protocol]) +
          "\nbase_url = " + q(base) + "\napi_key = " + q(key) + "\n\n[models." + q(ref(provider, model)) + "]\nprovider = " + q(provider) +
          "\nmodel = " + q(model) + "\nmax_context_size = " + context, "toml")
      ],
      context: true
    },
    {
      id: "stepcode", name: "Step Code CLI", group: "coding", protocols: custom, aliases: ["step-code", "step"],
      source: "https://github.com/farion1231/cc-switch/blob/26cc203eb4d62653b9d20ced1c90cf8864008b1b/docs/step-code-integration-zh.md",
      setup: ["在 Step Code 配置根目录下合并 providers。先用命令指定提供方和模型，保留原有默认值。", "Merge providers under the Step Code config root. Test the provider and model on the command line before changing defaults."],
      snippets: ({ base, spec, provider, key, model }) => [json("~/.stepcode/models.json", { providers: {
        [provider]: { baseUrl: base, api: spec.api, apiKey: key, models: [{ id: model, name: model }] }
      } })],
      verify: ({ provider, model }) => "step --provider " + sh(provider) + " --model " + sh(model) + ' --print "Reply OK"',
      note: ["step 是内置提供方的保留名。选用与内置模型不重名的别名。若列表缺项，检查 config.toml 的 enabledModels。", "The provider name step is reserved. Use an alias distinct from built-in model IDs. Check enabledModels in config.toml if the entry is missing."]
    },
    {
      id: "grok-build", name: "Grok Build CLI", group: "coding", protocols: custom, messagesV1: true, aliases: ["grok", "grokbuild"],
      source: "https://docs.grok.com/build/settings/reference",
      setup: ["在启动 grok 的终端设置密钥，向 GROK_HOME 中的配置追加模型表。新会话用 /model 选中对应项，保留已有的默认模型。", "Export the key before launching grok. Append a model table in GROK_HOME. Use /model in a new session to select it without changing your default."],
      snippets: grokConfig,
      context: true,
      byProtocol: { [MSG]: ["Grok 只追加 /messages，保留 /anthropic/v1。", "Grok appends /messages only. Keep /anthropic/v1."] }
    },
    {
      id: "minimax-code", name: "MiniMax Code", group: "coding", protocols: [MSG, CHAT, RESP], aliases: ["mcode", "minimax"],
      source: magpie("minimax"),
      setup: ["CLI 和桌面端共用数据目录。将条目合并进 custom_provider，重启 mcode 或应用，在 /model 选择对应模型。设置了 MINIMAX_DATA_DIR 时以该目录为准。", "The CLI and desktop app share a data directory. Merge the custom_provider entry, restart mcode or the app and use /model. Honor MINIMAX_DATA_DIR when set."],
      snippets: ({ base, key, spec, provider, model }) => [block("~/.minimax/config.yaml",
        "custom_provider:\n  " + provider + ":\n    name: Nexus\n    kind: custom\n    enabled: true\n    api: " + spec.api +
        "\n    options:\n      baseURL: " + q(base) + "\n      apiKey: " + q(key) + "\n      authMode: api-key\n    models:\n      " +
        q(model) + ":\n        name: " + q(model), "yaml")],
      note: ["模型选择器使用 custom_provider:提供方/模型。子代理要求整个引用只有一个斜杠，请在 Nexus 中配置不含斜杠的公开别名。", "The picker uses custom_provider:provider/model. Subagents require exactly one slash in that reference. Use a slash-free public alias in Nexus."]
    },
    {
      id: "deepseek-harness", name: "DeepSeek Harness", group: "coding", protocols: custom, aliases: ["dsh", "deepseek"],
      source: "https://github.com/deepseek-ai/deepseek-harness/blob/master/docs/user/guide/providers.md",
      setup: ["在 dsh 的 Settings → Models 中添加 Custom model API，或按下例配置 dsh web。先设置环境变量，再将提供方并入当前 profile 的 llm-pi-ai 配置。", "In dsh open Settings → Models and add a Custom model API, or use this dsh web example. Export the key first and merge the provider into llm-pi-ai for the active profile."],
      snippets: ({ base, key, spec, provider, model }) => [env(key), block("~/.dsh/profiles/web/cordis.patch.yml",
        "- id: llm-pi-ai\n  config:\n    providers:\n      " + provider + ":\n        apiKeyEnv: NEXUS_API_KEY\n        api: " + spec.api +
        "\n        baseURL: " + q(base) + "\n        models:\n          - id: " + q(model), "yaml")],
      note: ["按 DSH_HOME 和实际启动的 profile 调整路径。已有同名条目时保留其余 config 字段，整项替换会丢掉其他提供方。", "Adjust the path to DSH_HOME and the running profile. Preserve the other config fields in an existing entry. Replacing it can drop other providers."]
    },
    {
      id: "oh-my-pi", name: "Oh My Pi", group: "coding", protocols: custom, aliases: ["omp", "ohmypi"],
      source: "https://github.com/can1357/oh-my-pi/blob/main/docs/providers.md",
      setup: ["启动 omp 前导出密钥，在 models.yml 合并 providers 并用 /model 选择。使用独立 profile 时，改用 ~/.omp/profiles/PROFILE_NAME/agent/models.yml。", "Export the key before starting omp. Merge providers into models.yml and choose the model with /model. For a named profile use ~/.omp/profiles/PROFILE_NAME/agent/models.yml."],
      snippets: ({ base, key, spec, model, provider }) => [env(key), block("~/.omp/agent/models.yml",
        "providers:\n  " + provider + ":\n    baseUrl: " + q(base) + "\n    auth: apiKey\n    apiKey: NEXUS_API_KEY\n    api: " + spec.api +
        "\n    models:\n      - id: " + q(model) + "\n        name: " + q(model), "yaml")],
      note: ["这里的 apiKey 填环境变量名。若启动进程没有读到变量，客户端可能把变量名当作密钥原文发送。", "Here apiKey names the environment variable. If the process cannot read it, it may send that name as the literal key."]
    },
    {
      id: "cline-cli", name: "Cline CLI 3.x", group: "coding", protocols: [CHAT],
      source: magpie("cline"),
      setup: ["Cline CLI 3.x 选择内置的 openai-compatible 提供方，填写地址、密钥和模型。若列表只显示内置模型，将下方模型定义合并到 CLINE_DIR 的 models.json。", "In Cline CLI 3.x choose the built-in openai-compatible provider and enter the URL, key and model. If the model is missing, merge its definition into models.json under CLINE_DIR."],
      snippets: ctx => [block("openai-compatible", gui(ctx)), json("~/.cline/data/settings/models.json", { providers: {
        "openai-compatible": { provider: { name: "Nexus", baseUrl: ctx.base, defaultModelId: ctx.model },
          models: { [ctx.model]: { id: ctx.model, name: ctx.model, capabilities: ["streaming", "tools"] } } }
      } })],
      note: ["只在模型实际支持时声明工具和流式能力。已有 openai-compatible 提供方时先保存原值，避免覆盖原服务。", "Declare tools and streaming only if supported. Preserve the old openai-compatible settings if that provider is in use."]
    },
    {
      id: "droid", name: "Factory Droid", group: "coding", protocols: custom, aliases: ["factory-droid"],
      source: "https://docs.factory.com/model-independence/byok",
      setup: ["在启动 Droid 的终端导出密钥。将条目追加到 customModels，在 /model 的 Custom Models 下选择对应项。", "Export the key in the shell that launches Droid. Append the entry to customModels and select it under Custom Models in /model."],
      snippets: ({ base, protocol, spec, key, model }) => [env(key), json("~/.factory/settings.json", { customModels: [{
        model, displayName: "Nexus · " + spec.short + " · " + model, baseUrl: base, apiKey: "${NEXUS_API_KEY}",
        provider: { [CHAT]: "generic-chat-completion-api", [RESP]: "openai", [MSG]: "anthropic" }[protocol]
      }] })],
      note: ["openai 走 Responses，generic-chat-completion-api 走 Chat。更改配置后再次核对当前模型和密钥的请求记录。", "openai uses Responses. generic-chat-completion-api uses Chat. After edits check the active model and requests for this key."]
    },
    {
      id: "codebuddy", name: "CodeBuddy CLI / IDE", group: "coding", protocols: [CHAT], endpoint: true, aliases: ["codebuddy-cli", "cbc", "codebuddy-code"],
      source: "https://www.codebuddy.ai/docs/cli/models",
      setup: ["把模型追加到 models 列表。CLI 用 /model 选择，读取同一配置的 CodeBuddy IDE 可从模型菜单选择。自定义配置目录以 WORKBUDDY_CONFIG_DIR、CODEBUDDY_CONFIG_DIR 为先。", "Append the entry to models. Use /model in the CLI or the model picker in IDE builds reading the same file. Honor WORKBUDDY_CONFIG_DIR, then CODEBUDDY_CONFIG_DIR."],
      snippets: buddyModels("codebuddy"), note: buddyNote
    },
    {
      id: "qoder", name: "Qoder CLI / CN", group: "coding", protocols: custom, conditional: true, aliases: ["qoder-cli", "qodercn", "qoder-cn"],
      source: "https://docs.qoder.com/cli/custom-models",
      setup: ["仅限已登录且开放 BYOK 的个人版。用 /model → Custom → Add custom model。先确认向导允许自定义地址和所选协议。若只列出固定厂商，就无法用这个入口直连 Nexus。", "Requires an individual account with BYOK. Open /model → Custom → Add custom model. Check for a custom URL and the selected protocol. A fixed provider list alone cannot connect directly to Nexus."],
      snippets: ctx => [block("Custom · BYOK", "Protocol   " + { [CHAT]: "openai", [RESP]: "openai-responses", [MSG]: "anthropic" }[ctx.protocol] + "\n" + gui(ctx))],
      note: ["Qoder 和国内版的可用项以实际向导为准。让向导保存配置，避免手动修改 settings.json。", "Options vary between Qoder and its CN build. Save through the wizard and leave settings.json to the client."]
    },
    {
      id: "workbuddy", name: "WorkBuddy / AI", group: "desktop", protocols: [CHAT], endpoint: true, aliases: ["workbuddy-ai"],
      source: magpie("workbuddy"),
      setup: ["在桌面端数据目录下添加模型。国内版使用下方路径，国际版 WorkBuddy AI 使用 ~/.workbuddy-ai/models.json。已有裸数组时只追加一项。重启应用并在模型菜单中选择。", "Add the model under the app data directory. For WorkBuddy AI use ~/.workbuddy-ai/models.json. For an existing bare array append just the entry. Restart and use the model picker."],
      snippets: buddyModels("workbuddy"), note: buddyNote
    },
    {
      id: "zcode", name: "ZCode", group: "desktop", protocols: custom, aliases: ["z-code"],
      source: magpie("zcode"),
      setup: ["适用于 ZCode 3.14 及以上。在当前数据目录将条目合并进 providerRules，保留其他提供方和模型规则。重新打开模型菜单，选择 Nexus。", "For ZCode 3.14 or later, merge the entry into providerRules in the active data directory. Preserve other providers and model rules. Reopen the model picker and select Nexus."],
      snippets: ({ provider, model, protocol, base, key }) => [json("~/.zcode/v2/provider_config.json", {
        schemaVersion: 1, config: { providerConfigRules: { providerRules: [{
          providerId: provider, providerName: "Nexus", enabled: true, config: {
            group: "standard-personal", access: { type: "api-key", apiKey: key },
            api: { type: { [CHAT]: "openai-chat-completions", [RESP]: "openai-responses", [MSG]: "anthropic-messages" }[protocol], baseUrl: base },
            personalModelIds: [model], modelOrder: [model]
          }
        }] } }
      })],
      note: ["新版只在迁移时读取旧 config.json 中的 provider。更改配置前先关闭应用，避免并发写入。", "New releases import provider from config.json only at migration. Close the app before editing to avoid concurrent writes."]
    },
    {
      id: "aider", name: "Aider", group: "coding", protocols: [CHAT],
      source: "https://aider.chat/docs/llms/openai-compat.html",
      setup: ["在启动 Aider 的终端设置这两个变量。openai/ 是 Aider 识别提供方的前缀。", "Set these variables in the shell that starts Aider. The openai/ prefix selects the provider in Aider."],
      snippets: ({ base, key }) => [shell(exportsFor({ OPENAI_API_BASE: base, OPENAI_API_KEY: key }))],
      verify: ({ model }) => "aider --model " + sh(ref("openai", model)) + ' --message "Reply OK"'
    },
    {
      id: "crush", name: "Crush", group: "coding", protocols: custom, messagesV1: true, aliases: ["charm-crush"],
      source: "https://github.com/charmbracelet/crush/blob/main/docs/providers/02-custom.md",
      setup: ["在启动 Crush 的终端导出密钥。合并 providers，重启并选择 Nexus 模型。已有项目级 crush.json 时检查是否覆盖用户设置。", "Set the key in the shell launching Crush. Merge providers, restart and pick the Nexus model. Check project-level crush.json for overrides."],
      snippets: ({ clientBase, key, protocol, model, provider, context }) => [env(key), json("~/.config/crush/crush.json", { providers: {
        [provider]: { type: { [CHAT]: "completions", [RESP]: "responses", [MSG]: "messages" }[protocol],
          base_url: clientBase, api_key: "$NEXUS_API_KEY", ...(protocol === MSG ? { extra_headers: { "anthropic-version": "2023-06-01" } } : {}),
          models: [{ id: model, name: model, context_window: context }] }
      } })],
      context: true,
      byProtocol: { [MSG]: ["Messages 使用带 /v1 的地址，并保留 anthropic-version 请求头。", "Use a base URL ending in /v1 for Messages and keep the anthropic-version header."] }
    },
    {
      id: "mistral-vibe", name: "Mistral Vibe", group: "coding", protocols: custom, aliases: ["vibe", "vibe-cli"],
      source: "https://docs.mistral.ai/vibe/code/cli/configuration-reference",
      setup: ["在 VIBE_HOME 下分别追加提供方和模型表。在启动终端设置密钥，用 /model 选本地别名。桌面端也需要读取该环境变量。", "Append the provider and model tables under VIBE_HOME. Export the key before starting Vibe and choose the local alias with /model. Desktop also needs the environment variable."],
      snippets: ({ base, key, model, provider, protocol }) => [env(key), block("~/.vibe/config.toml",
        "[[providers]]\nname = " + q(provider) + "\napi_base = " + q(base) + "\napi_style = " +
        q({ [CHAT]: "openai", [RESP]: "openai-responses", [MSG]: "anthropic" }[protocol]) +
        '\nbackend = "generic"\napi_key_env_var = "NEXUS_API_KEY"\n\n[[models]]\nname = ' + q(model) +
        "\nprovider = " + q(provider) + "\nalias = " + q(ref(provider, model)), "toml")],
      note: ["如需设为默认，把顶层 active_model 设为 alias 的值。项目和 Agent 配置可能覆盖它。", "To make this the default, set the top-level active_model to the alias. Check project and agent overrides."]
    },
    {
      id: "mimocode", name: "MiMo Code", group: "coding", protocols: [CHAT], aliases: ["mimo", "mimo-code", "xiaomi", "小米"],
      source: "https://mimo.xiaomi.com/mimocode/models-provider",
      setup: ["在启动 MiMo Code 的终端导出密钥。将 provider 条目合并到 mimocode.json 或现有的 .jsonc 文件。用 /models 选 nexus/模型。", "Export the key before launching MiMo Code. Merge the provider into mimocode.json or the existing .jsonc file and select nexus/model via /models."],
      snippets: openCodeCompatible("~/.config/mimocode/mimocode.json"),
      note: ["使用 MIMOCODE_HOME 时配置位于其 config 子目录。小米内置服务的 api-key 请求头不适用于此模板。", "With MIMOCODE_HOME use its config directory. Omit the built-in Xiaomi service’s api-key header for this template."]
    },
    {
      id: "openhands", name: "OpenHands", group: "coding", protocols: [CHAT], aliases: ["open-hands", "opendevin"],
      source: "https://docs.openhands.dev/openhands/usage/llms/llms",
      setup: ["在支持自定义 LLM 的 OpenHands 中进入 Settings → LLM → Advanced。按 LiteLLM 的命名方式在 Custom Model 前加 openai/。检查运行 Agent 的机器能访问网关。", "In an OpenHands build with custom LLM settings, open Settings → LLM → Advanced. Use the LiteLLM openai/ prefix for Custom Model and ensure the agent host can reach the gateway."],
      snippets: ({ key, base, model }) => [block("LLM · Advanced", "Custom Model  " + ref("openai", model) + "\nBase URL      " + base + "\nAPI Key       " + key)],
      note: ["在容器内运行时，localhost 指向当前容器。选择后端已验证支持工具调用的模型。", "Inside a container, localhost refers to that container. Pick a model with verified tool support."]
    },
    {
      id: "hermes-agent", name: "Hermes Agent", group: "assistants", protocols: [RESP, CHAT, MSG], aliases: ["hermes"],
      source: "https://github.com/NousResearch/hermes-agent/blob/main/website/docs/integrations/providers.md",
      setup: ["合并到实际 HERMES_HOME 下的 providers。api 是基址，transport 选协议。已有 base_url / api_mode 时沿用原字段，每项只写一组。下方命令仅为本次验证指定提供方和模型。", "Merge into providers under the active HERMES_HOME. Set api to the base URL and transport to the protocol. Keep existing base_url / api_mode aliases instead of defining both. The check selects a provider and model for this run."],
      snippets: ({ provider, model, protocol, base, key }) => [envFile("~/.hermes/.env", key),
        block("~/.hermes/config.yaml", "providers:\n  " + provider + ":\n    api: " + q(base) +
          "\n    key_env: NEXUS_API_KEY\n    transport: " + { [CHAT]: "chat_completions", [RESP]: "codex_responses", [MSG]: "anthropic_messages" }[protocol] +
          "\n    default_model: " + q(model) + "\n    models:\n      - " + q(model), "yaml")],
      verify: ({ provider, model }) => "hermes chat --provider " + sh("custom:" + provider) + " --model " + sh(model) + ' -q "Reply OK" --oneshot',
      note: ["保留现有提供方名和密钥变量。只做备用时，将 custom:提供方名和裸模型 ID 填入 fallback_providers，保留主模型。辅助任务的 fallback_chain、委派和定时探测分别核对。", "Reuse the existing provider name and key variable. For fallback only, use custom:<provider> and the bare model ID in fallback_providers and keep the primary. Check auxiliary fallback_chain, delegation and scheduled probes separately."]
    },
    {
      id: "openclaw", name: "OpenClaw", group: "assistants", protocols: [RESP, CHAT, MSG, GEM],
      source: sources.openClaw,
      setup: ["合并到当前配置的 models.providers，保留现有 models.mode、提供方名和密钥引用。确保 Gateway 进程能读取 .env。用新会话验证，不修改默认模型。", "Merge into models.providers in the active profile. Preserve models.mode, provider names and key references. Make sure the Gateway can read .env. Verify in a fresh session without changing defaults."],
      snippets: ({ spec, model, clientBase, provider, key }) => [envFile("~/.openclaw/.env", key), json("~/.openclaw/openclaw.json", { models: {
        providers: { [provider]: { baseUrl: clientBase, api: spec.api, apiKey: "${NEXUS_API_KEY}", models: [{ id: model, name: model }] } }
      } })],
      verify: ({ provider, model }) => 'openclaw agent --session-id "$(uuidgen)" --model ' + sh(ref(provider, model)) + " --message " + sh(prompt),
      note: ["只做备用时，将「提供方名/模型 ID」加入目标 Agent 的 model.fallbacks。单独设置的 Agent 可覆盖全局默认。对照密钥可见目录检查静态清单和白名单。验证命令需要 uuidgen，未安装时请填一个新的会话 ID。", "For fallback only, add provider/model to the agent’s model.fallbacks. Agent settings can override global defaults. Compare the static list and allowlist with the key’s catalog. Replace the uuidgen substitution with a fresh session ID if unavailable."]
    },
    {
      id: "codex-app", name: "Codex App", group: "desktop", protocols: [RESP],
      source: "https://learn.chatgpt.com/docs/config-file/config-reference",
      setup: ["将顶层键放在第一个 TOML 表之前，合并提供方。确保应用进程可以读取 NEXUS_API_KEY，再完全退出并重启。此设置也会改变同一 CODEX_HOME 下 CLI 的默认提供方。", "Merge the provider with top-level keys before the first TOML table. Make NEXUS_API_KEY available to the app process, then fully quit and reopen. This changes CLI defaults in the same CODEX_HOME."],
      snippets: ctx => [codexConfig("~/.codex/config.toml", ctx)],
      note: ["从桌面启动的应用可能读不到终端里的 export。需要隔离 CLI 时请选择 Codex CLI 的独立配置。", "GUI apps may not inherit a terminal export. To isolate CLI usage use the Codex CLI profile."]
    },
    {
      id: "claude-desktop", name: "Claude Desktop · 3P", group: "desktop", protocols: [MSG], secure: true,
      source: "https://claude.com/docs/third-party/claude-desktop/gateway",
      setup: ["在支持第三方部署的桌面版配置窗口中选择 LLM Gateway 和 Static API key。只选实际服务 Claude 的模型，保存并重启。", "In a Desktop version with third-party deployment, select LLM Gateway and Static API key. Choose a model serving Claude, save and restart."],
      snippets: ({ base, key, model }) => [block("LLM Gateway", "Gateway base URL     " + base + "\nGateway API key      " + key + "\nGateway auth scheme  Bearer\nModel ID             " + model)],
      note: ["自动发现仅显示可识别的 Claude ID。使用别名时，在支持的版本中设置 inferenceModels 和对应真实 Claude 型号的 behavesAs。远程网关使用 HTTPS。", "Discovery shows recognized Claude IDs only. For aliases use inferenceModels with behavesAs set to the actual Claude model on supported versions. Use HTTPS for remote gateways."]
    },
    {
      id: "copilot-app", name: "GitHub Copilot App", group: "desktop", protocols: [CHAT], conditional: true, aliases: ["github-copilot-app", "copilot-desktop"],
      source: "https://docs.github.com/en/copilot/how-tos/github-copilot-app/add-llm-models",
      setup: ["登录桌面应用，打开 Settings → Model providers → Add provider，选择 OpenAI 兼容入口。保存后在新会话的模型菜单里选择。", "Sign in to the desktop app. Open Settings → Model providers → Add provider and choose an OpenAI-compatible endpoint. Save and choose the model for a new session."],
      snippets: ctx => [block("Model providers", "Name       Nexus\n" + gui(ctx))],
      note: ["密钥由应用存入系统凭据库。这里的配置独立于 Copilot CLI 的 providers.json。", "The app stores keys in the system credential store. Its providers are independent of Copilot CLI’s providers.json."]
    },
    {
      id: "copilot-jetbrains", name: "Copilot · JetBrains", group: "editors", protocols: [CHAT], endpoint: true, conditional: true, aliases: ["github-copilot-jetbrains", "copilot-intellij"],
      source: magpie("copilotjetbrains"),
      setup: ["在 JetBrains 的 GitHub Copilot Chat 模型菜单选 Manage Models → Add Custom Endpoint Provider。按 Chat Completions 添加模型，填入完整的 Deployment URL。", "In the JetBrains GitHub Copilot Chat model picker select Manage Models → Add Custom Endpoint Provider. Add a Chat Completions model with the full Deployment URL."],
      snippets: ({ clientBase, key, model }) => [block("Custom Endpoint Provider", "Group           Nexus\nAPI type        Chat Completions\nDeployment URL  " + clientBase + "\nAPI Key         " + key + "\nModel ID        " + model)],
      note: ["Agent 模式需要工具调用。先确认实际模型支持，再在向导中设置工具能力和输入输出上限。", "Agent mode requires tool calling. Confirm model support before entering capabilities and token limits in the wizard."]
    },
    {
      id: "goose", name: "Goose", group: "desktop", protocols: [CHAT], aliases: ["block-goose", "goose-cli"],
      source: magpie("goose"),
      setup: ["在 Goose 当前 config.yaml 旁的 custom_providers 目录新增 nexus.json。确保 CLI 或桌面进程读取密钥，重启后选择 Nexus 和该模型。", "Add nexus.json to custom_providers beside the active Goose config.yaml. Ensure the CLI or desktop process reads the key, then restart and select Nexus and the model."],
      snippets: ({ base, model, key }) => [env(key), json("~/.config/goose/custom_providers/nexus.json", {
        name: "nexus", engine: "openai", display_name: "Nexus", description: "Nexus API gateway",
        api_key_env: "NEXUS_API_KEY", base_url: base, requires_auth: true, skip_canonical_filtering: true,
        dynamic_models: false, models: [{ name: model }]
      })],
      note: ["此处显式列出模型。桌面进程若读不到终端变量，请在应用的提供方设置中录入密钥。", "The model list is explicit. If the desktop process cannot see your shell variables, enter the key in provider settings."]
    },
    {
      id: "aionui", name: "AionUi", group: "desktop", protocols: [CHAT], aliases: ["aion-ui"],
      source: magpie("aionui"),
      setup: ["在 Settings → Model 新增自定义 OpenAI 兼容服务，填入下方值并将新模型用于内置对话。", "In Settings → Model add a custom OpenAI-compatible provider and use the model for built-in chat."],
      snippets: ctx => [block("Custom · OpenAI", "Name       Nexus\n" + gui(ctx))],
      note: ["AionUi 调用的外部 Claude Code、Codex 等工具仍需分别配置。", "External clients such as Claude Code and Codex launched by AionUi need their own configurations."]
    },
    {
      id: "nanobot", name: "nanobot", group: "assistants", protocols: [CHAT], aliases: ["hkuds", "nano-bot"],
      source: magpie("nanobot"),
      setup: ["将自定义提供方合并到用户配置。下方 agents.defaults 会更改默认对话模型，先保留原值，重启服务后在新会话中验证。", "Merge the custom provider into user configuration. The agents.defaults example changes the default chat model. Keep the old value, restart the service and verify in a new session."],
      snippets: ({ model, base, key }) => [json("~/.nanobot/config.json", {
        providers: { nexus: { apiBase: base, apiKey: key } }, agents: { defaults: { provider: "nexus", model: ref("nexus", model) } }
      })],
      note: ["已有 modelPreset 时，预设会覆盖 provider 和 model。请在对应预设里选择 Nexus。", "An existing modelPreset overrides provider and model. Choose Nexus in that preset as well."]
    },
    {
      id: "qwenpaw", name: "QwenPaw / CoPaw", group: "assistants", protocols: [CHAT], aliases: ["copaw", "qwen-paw"],
      source: magpie("qwenpaw"),
      setup: ["在控制台添加自定义模型提供方和模型，重启服务。在目标助手的模型设置里选择 Nexus，检查其 active_model。", "Add the custom provider and model in the console, then restart the service. Select Nexus on the target agent and check its active_model."],
      snippets: ctx => [block("Add provider", "Provider ID   nexus\nChat model    OpenAIChatModel\n" + gui(ctx))],
      note: ["适用于内置 QwenPaw 后端。使用 ACP 的助手需配置实际运行的客户端。子代理和备用模型另行设置。", "Applies to QwenPaw’s own backend. For ACP agents configure the actual client. Subagent and fallback models are separate."]
    },
    {
      id: "astrbot", name: "AstrBot", group: "assistants", protocols: [CHAT], aliases: ["astr-bot"],
      source: magpie("astrbot"),
      setup: ["在 AstrBot 4.10+ 管理面板添加 OpenAI 对话提供方来源，保存后在该来源下添加模型。为目标会话或机器人选中这个模型。", "In the AstrBot 4.10+ dashboard add an OpenAI chat provider source. Save, create the model under that source and select it for the bot or conversation."],
      snippets: ctx => [block("OpenAI · Chat Completions", "Source ID  nexus\n" + gui(ctx))],
      note: ["基址须能从 AstrBot 服务进程访问。在 Docker 中运行时，请从容器的网络环境检查。", "The AstrBot process must be able to reach this URL. For Docker check connectivity from the container."]
    },
    {
      id: "raycast", name: "Raycast AI", group: "assistants", protocols: [CHAT], aliases: ["raycast-ai"],
      source: "https://manual.raycast.com/ai/custom-providers",
      setup: ["在支持 Custom Providers 的 Raycast 版本中合并 providers。保留 api_keys 下的空值，在 Settings → AI → Models & Providers → Add API Key 中安全填写密钥。", "Merge providers in a version of Raycast with Custom Providers. Leave the api_keys value blank and enter the key in Settings → AI → Models & Providers → Add API Key."],
      snippets: ({ model, base }) => [block("~/.config/raycast/ai/providers.yaml",
        "providers:\n  - id: nexus\n    name: Nexus\n    base_url: " + q(base) +
        "\n    api_keys:\n      nexus:\n    models:\n      - id: " + q(model) + "\n        name: " + q(model) + "\n        provider: nexus", "yaml")],
      note: ["在 Quick AI 或 AI Chat 选择模型。按实际能力单独配置工具或视觉支持。", "Select the model in Quick AI or AI Chat. Enable tools or vision separately based on actual support."]
    },
    {
      id: "zed", name: "Zed", group: "editors", protocols: [CHAT, RESP],
      source: "https://zed.dev/docs/ai/use-api-access",
      setup: ["在 Agent Settings 中为 nexus 输入密钥，或让 Zed 进程读取 NEXUS_API_KEY。只把模型设置合并进 settings.json。", "Set the nexus key in Agent Settings or expose NEXUS_API_KEY to the Zed process. Merge only model settings into settings.json."],
      snippets: ({ base, model, protocol, context }) => [json("~/.config/zed/settings.json", {
        language_models: { openai_compatible: { nexus: { api_url: base, available_models: [
          { name: model, max_tokens: context, capabilities: { chat_completions: protocol === CHAT, tools: true } }
        ] } } }
      })],
      context: true,
      note: ["工具能力需用「试用」核对。chat_completions 设为 false 才会走 Responses。", "Check tool support in Try. Setting chat_completions to false selects Responses."]
    },
    {
      id: "vscode", name: "VS Code Chat", group: "editors", protocols: custom, endpoint: true,
      source: "https://code.visualstudio.com/docs/agent-customization/model-providers",
      setup: ["运行 Chat: Manage Language Models → Add Models → Custom Endpoint。在向导中输入密钥，保留生成的密钥引用。按下方值填写模型和完整 URL。", "Run Chat: Manage Language Models → Add Models → Custom Endpoint. Enter the key in the wizard and keep the generated credential reference. Use the model and full URL below."],
      snippets: ({ model, clientBase, protocol }) => [block("Custom Endpoint", "Group      Nexus\nAPI type   " +
        { [CHAT]: "chat-completions", [RESP]: "responses", [MSG]: "messages" }[protocol] + "\nURL        " + clientBase + "\nModel ID   " + model)],
      note: ["按模型实际能力填写输入、输出上限和 toolCalling。单独安装的 Claude Code 或 Codex 扩展各自读取配置。", "Set token limits and toolCalling to the model's real capabilities. Separate Claude Code and Codex extensions use their own configuration."]
    },
    {
      id: "cline", name: "Cline · VS Code", group: "editors", protocols: [CHAT],
      source: "https://docs.cline.bot/provider-config/openai-compatible",
      setup: ["在提供方设置中选择 OpenAI Compatible，分别填入下方三个字段。按实际后端设置工具、图片和上下文能力。", "Select OpenAI Compatible in provider settings and enter the three fields. Set tools, images and context based on the backend."],
      snippets: ctx => [block("OpenAI Compatible", gui(ctx))]
    },
    {
      id: "trae", name: "TRAE IDE", group: "editors", protocols: [CHAT, MSG], endpoint: true, conditional: true, aliases: ["trae-cn", "trae-ide", "字节"],
      source: "https://docs.trae.cn/ide_custom-models",
      setup: ["在提供「自定义模型」的 TRAE 版本中，进入设置 → 模型 → 添加模型 → 自定义模型。打开「完整 URL」开关，按下方格式填写并验证。", "In TRAE builds offering custom models, open Settings → Models → Add Model → Custom Model. Enable Full URL, enter these values and validate."],
      snippets: fullUrlFields,
      note: ["按国内版 IDE 的配置整理。若界面只允许预设服务商，请先检查版本和团队策略。", "Based on the CN IDE. If only preset providers are available, check version and team policy."]
    },
    {
      id: "traework", name: "TraeWork", group: "desktop", protocols: [CHAT, MSG], endpoint: true, conditional: true, aliases: ["trae-work"],
      source: "https://docs.trae.cn/work_models",
      setup: ["仅用于本地环境。在设置 → 模型 → 添加模型中选择自定义模型，打开「完整 URL」，选择协议并填写下方值。保存后在本地会话里指定该模型。", "For local sessions only. Open Settings → Models → Add Model, choose a custom model and enable Full URL. Select the API format, fill in the fields and pick the saved model for a local session."],
      snippets: fullUrlFields
    },
    {
      id: "kilo-code", name: "Kilo Code", group: "editors", protocols: custom, messagesV1: true, aliases: ["kilocode", "kilo"],
      source: "https://kilo.ai/docs/ai-providers/openai-compatible",
      setup: ["在 VS Code 扩展里打开 Settings → Providers → Custom provider。按下方 Provider API 选择协议，拉取模型或手动填入模型 ID，提交后从模型菜单选择。", "Open Settings → Providers → Custom provider in the VS Code extension. Choose the specified Provider API, fetch or enter the model ID, submit and select the model."],
      snippets: ctx => [block("Custom provider", "Provider ID   " + ctx.provider + "\nDisplay name  Nexus\nProvider API  " +
        { [CHAT]: "OpenAI Compatible", [RESP]: "OpenAI Responses", [MSG]: "Anthropic Messages" }[ctx.protocol] + "\n" + gui(ctx))],
      byProtocol: { [MSG]: ["适用于只追加 /messages 的适配器。若当前版本自动补 /v1/messages，去掉基址末尾的 /v1。", "For adapters that append /messages. If your build adds /v1/messages, remove the trailing /v1 from the base."] }
    },
    {
      id: "jetbrains-ai", name: "JetBrains AI Assistant", group: "editors", protocols: [CHAT], aliases: ["jetbrains", "intellij", "pycharm", "webstorm", "goland", "idea"],
      source: "https://www.jetbrains.com/help/ai-assistant/settings-reference-providers-and-api-keys.html",
      setup: ["进入 Settings → Tools → AI Assistant → Providers & API keys，在第三方提供方中选 OpenAI-compatible，执行 Test Connection，再在模型设置中选择。", "Open Settings → Tools → AI Assistant → Providers & API keys, choose OpenAI-compatible under third-party providers, test the connection and select the model."],
      snippets: ctx => [block("OpenAI-compatible", gui(ctx))],
      note: ["按后端实际能力设置 Tool calling。独立的 Copilot 和外部 Agent 各自读取设置。", "Set Tool calling according to backend support. Copilot and external agents have separate settings."]
    },
    {
      id: "continue", name: "Continue", group: "editors", protocols: [CHAT],
      source: "https://docs.continue.dev/customize/model-providers/top-level/openai",
      setup: ["已有配置只需合并 models 数组中的条目。向量检索使用单独的向量模型与权限。", "In an existing config, merge the models entry only. Use a separate embedding model and grant for retrieval."],
      snippets: ({ model, base, key }) => [block("~/.continue/config.yaml",
        "name: Nexus\nversion: 1.0.0\nschema: v1\nmodels:\n  - name: Nexus\n    provider: openai\n    model: " + q(model) +
        "\n    apiBase: " + q(base) + "\n    apiKey: " + q(key) + "\n    roles: [chat, edit, apply]", "yaml")]
    },
    {
      id: "cursor", name: "Cursor · BYOK", group: "editors", protocols: [CHAT], remote: true,
      source: "https://cursor.com/docs/settings/api-keys",
      setup: ["仅适用于支持自定义 OpenAI 地址的版本。Cursor 云端须能访问受保护的公网 HTTPS 入口，不能直接访问本机或局域网地址。", "For versions supporting an OpenAI URL override. Cursor's cloud needs a protected public HTTPS endpoint and cannot use a loopback or LAN address."],
      snippets: ({ key, clientBase, model }) => [block("Settings → Models", "OpenAI API Key           " + key + "\nOverride OpenAI Base URL " + clientBase + "\nModel                    " + model)],
      note: ["确认该功能使用自带密钥。不要为此直接暴露管理端口。", "Check that the feature uses your key. Keep the admin port private."]
    },
    {
      id: "cursor-cli", name: "Cursor CLI · Grok", group: "coding", protocols: custom, messagesV1: true, conditional: true, aliases: ["cursor-agent"],
      source: magpie("cursorgrok"),
      setup: ["仅适用于已使用 Grok Build 2.x 引擎的 cursor-agent。按 Grok Build 的方式在 GROK_HOME 配置模型，导出密钥，重启并用 /model 选择。", "Only for cursor-agent installations that already run the Grok Build 2.x host. Configure the model in GROK_HOME as for Grok Build, export the key, restart and select it with /model."],
      snippets: grokConfig, context: true,
      note: ["旧版 Cursor CLI 没有这个入口。不要把 Nexus 密钥写进 CURSOR_API_KEY。编辑器里的 BYOK 另有模板。", "Older Cursor CLI releases do not offer this route. Do not put a Nexus key in CURSOR_API_KEY. Editor BYOK has a separate template."]
    },
    {
      id: "deveco-code", name: "DevEco Code", group: "coding", protocols: [CHAT], aliases: ["deveco", "harmonyos", "鸿蒙"],
      source: magpie("agents") + "#L1808",
      setup: ["在 DevEco Code 的用户配置中合并 provider，导出密钥并重启，在模型菜单选 nexus/模型。已有 deveco.jsonc 可直接合并。", "Merge provider into DevEco Code user settings, export the key, restart and select nexus/model. Merge into an existing deveco.jsonc if present."],
      snippets: openCodeCompatible("~/.config/deveco/deveco.json"),
      note: ["如有 DEVECO_CONFIG_DIR，该目录中的配置优先。", "Settings in DEVECO_CONFIG_DIR take precedence if set."]
    },
    {
      id: "grok-app", name: "Grok App · RongleCat", group: "desktop", protocols: [CHAT],
      source: magpie("grokapp"),
      setup: ["适用于 RongleCat/grok-app。进入 Settings → Account → Custom providers，添加提供方和模型。选 Use 后，在新会话中选该模型。", "For RongleCat/grok-app. Open Settings → Account → Custom providers and add the provider and model. Choose Use and pick that model in a new chat."],
      snippets: ctx => [block("Custom providers", "API        chat_completions\n" + gui(ctx))],
      note: ["该应用自己管理提供方。Grok Build CLI 配置中的自定义模型不会自动出现在它的菜单里。", "This community app manages providers itself. Custom models from the Grok Build CLI configuration do not automatically appear in its picker."]
    },
    {
      id: "zoo-code", name: "Zoo Code", group: "editors", protocols: [CHAT], aliases: ["zoocode"],
      source: magpie("zoocode"),
      setup: ["在 Zoo Code 扩展的提供方设置中新建配置，选择 OpenAI Compatible，填写下面的值并选中该配置。", "Create a profile in Zoo Code provider settings, select OpenAI Compatible, enter the values below and activate it."],
      snippets: ctx => [block("OpenAI Compatible", gui(ctx))],
      note: ["启用自动导入时，重载窗口可能重新设置当前配置。避免将明文密钥同步到共享的导入文件。", "Auto-import may reset the active profile when the window reloads. Keep plaintext keys out of shared import files."]
    },
    {
      id: "openchamber", name: "OpenChamber", group: "delegated", protocols: custom, messagesV1: true, aliases: ["open-chamber"],
      source: magpie("openchamber"),
      setup: ["使用 OpenCode 2.x 的 OpenChamber 读取 OpenCode 配置。在运行 OpenCode 的机器上合并 providers，确保该进程读到环境变量。重启后给项目选择模型。", "OpenChamber with OpenCode 2.x reads the OpenCode config. Merge providers on the OpenCode host, ensure the process sees the variable and restart. Select the model for the project."],
      snippets: ctx => [...openCodeConfig(ctx), block("OpenChamber · defaultModel", ref(ctx.provider, ctx.model))],
      note: ["项目默认模型优先于用户设置。若标题或提交信息仍走旧服务，检查 smallModelOverride。", "Project defaults take priority. If titles or commit messages use another service, check smallModelOverride."]
    },
    {
      id: "jetbrains-air", name: "JetBrains Air", group: "delegated", protocols: custom, messagesV1: true, aliases: ["air", "acp-jetbrains"],
      source: magpie("air"),
      setup: ["通过 OpenCode 2.x 的 ACP 接入。在用户配置中合并 OpenCode 的 providers，确保 Air 启动的 opencode 能读到密钥。将下面的自定义 Agent 合并进 acp.json。", "Connect via OpenCode 2.x over ACP. Merge the OpenCode provider and ensure opencode launched by Air inherits the key. Merge the custom agent into acp.json."],
      snippets: ctx => [...openCodeConfig(ctx), json("Air · acp.json", { agent_servers: { "Nexus (OpenCode)": { command: "opencode", args: ["acp"] } } }),
        block("Air · Nexus (OpenCode)", ref(ctx.provider, ctx.model))],
      note: ["Air 独立版在其配置目录下读取 acp.json，JetBrains IDE 中的 Air 使用 ~/.jetbrains/acp.json。找不到 opencode 时填可执行文件的绝对路径。选新增的 Agent 和模型。", "Standalone Air reads acp.json from its config directory. In JetBrains IDEs use ~/.jetbrains/acp.json. Specify the absolute path if opencode is missing from PATH. Select the new agent and model."]
    },
    {
      id: "kiro-crew", name: "Kiro Crew", group: "delegated", protocols: custom, messagesV1: true, aliases: ["kirocrew"],
      source: "https://github.com/kirodotdev/KiroCrew/blob/main/docs/guides/local-and-hosted-models.md",
      setup: ["先为本机 OpenCode 2.x 配置 Nexus，确保 Crew 的进程能读到密钥。到 Settings → Agent Harness 选 OpenCode，或合并下方配置。在新会话选对应模型。", "Configure Nexus in OpenCode 2.x first and make the key visible to Crew. Select OpenCode in Settings → Agent Harness or merge the settings below. Choose the model in a new session."],
      snippets: ctx => [...openCodeConfig(ctx), json("~/.kiro/crew/config.json", { agent: { acp_backend: "opencode" } }),
        block("Kiro Crew · OpenCode", ref(ctx.provider, ctx.model))],
      note: ["仅适用于 Kiro Crew。Kiro IDE 和 kiro-cli 的内置模型菜单不同。已有会话保留原后端，成员助手另查 member_acp_backend。", "Specific to Kiro Crew. Kiro IDE and kiro-cli have different model menus. Existing sessions retain their backend. Check member_acp_backend for crew members."]
    },
    {
      id: "t3-code", name: "T3 Code", group: "delegated", protocols: [MSG], aliases: ["t3code", "t3"],
      source: magpie("t3code"),
      setup: ["在 T3 Code 的提供方设置新增 Claude Agent 实例，给该实例添加以下环境变量和自定义模型。新建会话并选中此实例下的模型。", "Add a Claude Agent provider instance in T3 Code. Set its environment variables and custom model as shown, then start a thread on that instance and model."],
      snippets: ({ base, model, key }) => [block("Claude Agent · Environment", "ANTHROPIC_BASE_URL    " + base + "\nANTHROPIC_AUTH_TOKEN  " + key),
        block("Custom models · slug", model)],
      note: ["检查本机 Claude Code 设置和实例启动参数是否另设了地址。Codex 实例另走 Responses。", "Check for URL overrides in Claude Code settings and instance launch flags. Codex instances use Responses separately."]
    },
    {
      id: "dify", name: "Dify", group: "apps", protocols: [CHAT, RESP],
      source: "https://github.com/langgenius/dify-official-plugins/blob/main/models/openai_api_compatible/provider/openai_api_compatible.yaml",
      setup: ["在模型供应商安装 OpenAI-API-compatible 插件，添加 LLM，选择 Chat 模式并逐个配置模型。保存后在工作流或 Agent 中选用。", "Install the OpenAI-API-compatible model provider. Add an LLM in Chat mode, configure each model separately and select it in your workflow or agent."],
      snippets: ({ base, model, key, protocol }) => [block("OpenAI-API-compatible", "Model Type     LLM\nMode           Chat\nAPI Type       " +
        (protocol === RESP ? "Responses API (/responses)" : "Chat Completions API (/chat/completions)") +
        "\nModel Name     " + model + "\nAPI Base URL   " + base + "\nAPI Key        " + key)],
      note: ["地址须能从插件所在的容器或服务器访问。保存时可能发起计费验证请求。", "The plugin container or server must be able to reach the URL. Saving may send a billable validation request."]
    },
    {
      id: "magpie", name: "Magpie", group: "apps", protocols: all,
      source: "https://github.com/yetone/magpie/blob/78e6cd318f2bd1eca4d45713e154dbd623a5a678/internal/cli/providers_cli.go#L1588-L1604",
      setup: ["已用 Magpie 管理客户端时，可将 Nexus 作为自定义 API 提供方。下方命令会在本机保存提供方，再在 Magpie 中把目标 Agent 指向该模型。", "If Magpie manages your clients, add Nexus as a custom API provider. The command saves the provider locally. Select its model for the intended agent in Magpie."],
      snippets: ({ clientBase, protocol, key, model }) => {
        const field = { [CHAT]: "url", [RESP]: "responses", [MSG]: "anthropic", [GEM]: "gemini" }[protocol];
        return [env(key), shell("magpie provider add Nexus " + field + "=" + sh(clientBase) + ' key="$NEXUS_API_KEY" models=' + sh(model))];
      },
      byProtocol: { [GEM]: ["Magpie 的 gemini 参数需要包含 /v1beta。", "Magpie’s gemini argument includes /v1beta."] },
      note: ["只需直连时直接使用对应客户端模板。避免让 Nexus 再转回同一个 Magpie 网关。命令运行时密钥可能对本机进程可见。", "For a direct connection use the individual client template. Keep Nexus from routing back to the same Magpie gateway. Command arguments may expose the key to local processes."]
    },
    {
      id: "cc-switch", name: "CC Switch", group: "apps", protocols: [MSG, RESP, GEM, CHAT], aliases: ["ccswitch"],
      source: "https://github.com/farion1231/cc-switch/tree/26cc203eb4d62653b9d20ced1c90cf8864008b1b/src/config",
      setup: ["选对应应用，新增自定义供应商，逐项填写。让应用直接请求 Nexus。已用 CC Switch 管理时，避免同时手改同一份配置。", "Select the app and add a custom provider using these fields. Point the app at Nexus. Avoid hand editing a file managed by CC Switch."],
      snippets: ({ protocol, clientBase: base, key, model }) => {
        if (protocol === MSG) return [block("Claude Code · Messages", "ANTHROPIC_BASE_URL    " + base + "\nANTHROPIC_AUTH_TOKEN  " + key + "\nANTHROPIC_MODEL       " + model)];
        if (protocol === GEM || protocol === CHAT) return [block("Antigravity CLI · agy", "Gateway URL   " + base + "\nAPI Key       " + key +
          "\nWire protocol " + (protocol === GEM ? "genai" : "openai") + "\nModel ID      " + model)];
        return [block("Codex · Responses", "base_url        " + base + "\nOPENAI_API_KEY  " + key + "\nmodel           " + model + "\nwire_api        responses")];
      },
      byProtocol: {
        [GEM]: ["在 CC Switch 里选择 Antigravity CLI 的 genai。旧版 gemini 的环境变量见 Gemini CLI 模板。", "Select genai for Antigravity CLI. See the Gemini CLI template for the older gemini environment variables."],
        [CHAT]: ["在 CC Switch 里选择 Antigravity CLI 的 OpenAI Chat，地址只填根地址。", "Choose OpenAI Chat for Antigravity CLI in CC Switch. Enter the root URL only."]
      },
      note: ["上方是表单值。切换到该供应商后重启客户端，检查最终请求路径。", "These are form values. Switch providers, restart the client and check its request path."]
    },
    {
      id: "cherry-studio", name: "Cherry Studio", group: "apps", protocols: [CHAT], aliases: ["cherrystudio", "chat-app"],
      source: magpie("cherrystudio"),
      setup: ["在设置的模型服务里新增 OpenAI 兼容服务，保留版本号。获取模型列表，或手动添加下面的模型。检查请求预览只出现一次 /v1。", "Add an OpenAI-compatible provider in Model Provider settings. Keep the version, fetch models or add this one manually. Check the preview contains /v1 once."],
      snippets: ctx => [block("OpenAI · Chat Completions", gui(ctx))]
    },
    {
      id: "chatbox", name: "Chatbox", group: "apps", protocols: [CHAT], root: true,
      source: "https://chatboxai.app/en/help-center",
      setup: ["选择 OpenAI API Compatible。主机和路径分别填写，再添加模型。", "Select OpenAI API Compatible. Enter host and path separately, then add the model."],
      snippets: ({ key, model, origin, path }) => [block("OpenAI API Compatible", "API Host   " + origin + "\nAPI Path   " + path + "\nAPI Key    " + key + "\nModel ID   " + model)]
    },
    {
      id: "open-webui", name: "Open WebUI", group: "apps", protocols: [CHAT], aliases: ["openwebui"],
      source: "https://docs.openwebui.com/getting-started/quick-start/connect-a-provider/starting-with-openai-compatible/",
      setup: ["在管理员面板的连接中添加 OpenAI 兼容连接。从运行 Open WebUI 的服务器检查地址可达性。容器内的 localhost 指向容器自身。", "Add an OpenAI-compatible connection in Admin Settings. Check reachability from the Open WebUI server. In a container localhost points to that container."],
      snippets: ctx => [block("Admin → Settings → Connections", gui(ctx))]
    },
    {
      id: "custom", name: "Custom API", group: "apps", protocols: all, aliases: ["compatible", "自定义", "通用", "兼容", "curl", "其他"],
      setup: ["其他支持自定义地址的工具可按其实际协议填入下方值。Base URL 和完整请求 URL 二选一。若工具只有厂商密钥栏，先确认能否配置地址。", "For any client supporting custom endpoints select its wire protocol. Use either Base URL or the full request URL. A vendor key field alone may not support a URL override."],
      snippets: ctx => [block(ctx.spec.name, gui(ctx) + "\nPOST URL   " + ctx.origin + ctx.path + "\nAuth       " + ctx.spec.auth +
        (ctx.protocol === MSG ? "\nVersion    anthropic-version: 2023-06-01" : ""))],
      byProtocol: { [GEM]: ["流式客户端将 :generateContent 改为 :streamGenerateContent。", "For streaming, replace :generateContent with :streamGenerateContent."] }
    },
    {
      id: "sdk", name: "Python SDK", group: "apps", protocols: all, aliases: ["my-app"],
      source: "https://github.com/openai/openai-python",
      setup: ["使用所选协议的 Python 客户端。先在同一个终端导出密钥，再运行代码。", "Use the Python client for the selected protocol. Export the key in the same terminal before running the code."],
      snippets: ctx => ctx.examples.python
    },
    {
      id: "langchain", name: "LangChain", group: "apps", protocols: [CHAT],
      source: "https://docs.langchain.com/oss/python/integrations/chat/openai",
      setup: ["安装 langchain-openai。在运行 Python 的终端导出密钥。", "Install langchain-openai. Export the key in the shell that runs Python."],
      snippets: ({ base, key, model }) => [env(key), block("Python · langchain-openai", pyHead +
        'from langchain_openai import ChatOpenAI\n\nllm = ChatOpenAI(base_url=' + q(base) + ', api_key=' + keyVar +
        ', model=' + q(model) + ', use_responses_api=False)\nprint(llm.invoke("Reply OK").content)', "python")]
    },
    {
      id: "pkm-app", name: "pkm-app", group: "apps", protocols: [CHAT], root: true,
      setup: ["在「设置 → 连接 Gateway」填写根地址和命名密钥。按工作区需要授权 pkm-* 别名，确认所选模型和工作区配置一致。命令行可用以下环境变量。", "In Settings → Connect Gateway enter the root URL and a named key. Allow the required pkm-* aliases and match your workspace model. For the CLI use these variables."],
      snippets: ({ origin, key }) => [shell(exportsFor({ GATEWAY_URL: origin, PKM_GATEWAY_KEY: key }) +
        '\npkm serve --workspace "$LOCALKB_ROOT/dedao" --vault "$PKM_VAULT"')],
      note: ["私有 API 走 /v1/policies/openai-api/chat/completions。标准云端对话用 /v1/policies/text-chat/models 查目录，再发往 /v1/policies/text-chat/chat/completions。此处只预演普通对话，策略权限需在 PKM 内验证。需要本地重排时，单独核对 pkm-rerank 的授权和固定后端。", "Private API uses /v1/policies/openai-api/chat/completions. Standard cloud chat lists /v1/policies/text-chat/models and calls /v1/policies/text-chat/chat/completions. This preview covers regular chat. Verify policy access in PKM. For local reranking, check the pkm-rerank grant and pinned backend separately."]
    },
    {
      id: "roo-code", name: "Roo Code", group: "legacy", protocols: [CHAT], aliases: ["roo", "roocode"],
      source: "https://github.com/RooCodeInc/Roo-Code-Docs/blob/main/docs/sunset.md",
      setup: ["仅供仍可运行的旧版扩展。在提供方设置选择 OpenAI Compatible，填入下方字段，在本地会话验证。", "For existing working extensions only. Choose OpenAI Compatible in provider settings and verify in a local session."],
      snippets: ctx => [block("OpenAI Compatible", gui(ctx))],
      note: ["官方于 2026 年 5 月 15 日结束支持，Cloud 和 Router 已停运。新接入可选 Cline。", "Support ended on May 15, 2026. Cloud and Router have shut down. Consider Cline for new setups."]
    },
    {
      id: "cline-cli-v2", name: "Cline CLI 2.x", group: "legacy", protocols: [CHAT], aliases: ["cline-v2"],
      source: "https://github.com/cline/cline/tree/v2.11.0-cli",
      setup: ["适用于 cline auth --help 中包含 --baseurl 的 2.x 版本。先在专用终端导出密钥，下方 auth 命令会更改当前 Cline 的提供方和模型设置。", "For 2.x builds where cline auth --help lists --baseurl. Export the key in a dedicated shell. The auth command changes the current Cline provider and model settings."],
      snippets: ({ base, model, key }) => [env(key), shell('cline auth --provider openai --apikey "$NEXUS_API_KEY" --baseurl ' + sh(base) + " --modelid " + sh(model))],
      verify: () => 'cline --plan "Reply OK"',
      note: ["openai 是此版本的兼容入口。命令运行时密钥可能对本机进程可见。", "openai selects the compatible endpoint in this release. Command arguments may expose the key to local processes."]
    },
    {
      id: "opencode-v1", name: "OpenCode 1.x", group: "legacy", protocols: [CHAT],
      source: "https://opencode.ai/docs/migrate-v1/",
      setup: ["仅用于使用 provider 和 npm 的旧版。将条目合并到已有配置，升级后请切换到 2.x 模板。", "For older releases using provider and npm. Merge into your existing config. Switch to the 2.x preset after upgrading."],
      snippets: ({ base, key, model }) => [env(key), json(file, { $schema: "https://opencode.ai/config.json", provider: {
        nexus: { npm: "@ai-sdk/openai-compatible", name: "Nexus", options: { baseURL: base, apiKey: "{env:NEXUS_API_KEY}" }, models: { [model]: { name: model } } }
      } })],
      verify: ({ model }) => cliCheck("opencode run -m", ref("nexus", model))
    },
    {
      id: "qwen-code-v0", name: "Qwen Code 0.x", group: "legacy", protocols: [CHAT],
      source: sources.qwen,
      setup: ["适用于使用 modelProviders 的版本。将模型条目追加到 openai 数组。使用 providers 的版本请选 1.x。", "For releases using modelProviders. Append the entry to the openai array. Choose 1.x for versions using providers."],
      snippets: ({ base, model, key }) => [env(key), json("~/.qwen/settings.json", {
        modelProviders: { openai: [{ id: model, name: model, baseUrl: base, envKey: "NEXUS_API_KEY" }] },
        model: { name: model, baseUrl: base }, security: { auth: { selectedType: "openai" } }
      })],
      verify: () => 'qwen -p "Reply OK"'
    }
  ];

  // A dated upstream review is independent of Nexus regression coverage.
  const reviewDate = "2026-12-28";
  const priority = ["pkm-app", "pi-coding-agent", "opencode", "openclaw", "hermes-agent", "claude-code", "codex"];
  const catalogGroups = {
    priority: ["重点跟进", "Priority clients"], ...groups,
    legacy: ["维护变动与旧版", "Changes & older versions"]
  };
  const statuses = {
    active: ["维护中", "Maintained"],
    quiet: ["低活跃", "Low activity"],
    migrating: ["迁移中", "Transition"],
    legacy: ["旧版兼容", "Older version"],
    stopped: ["停止维护", "Unmaintained"],
    retired: ["已退役", "Retired"],
    generic: ["通用模板", "Generic"]
  };
  const review = (status, zh, en, source, alternative) => ({ status, note: [zh, en], source, alternative });
  const commit = (repo, sha, date) => review("active", repo + " 在 " + date + " 有公开提交。",
    "Public commit in " + repo + " on " + date + ".", "https://github.com/" + repo + "/commit/" + sha);
  const reviews = {
    "claude-code": review("active", "官方在 2026-12-24 更新了版本记录。", "The official changelog was updated on 2026-12-24.", "https://github.com/anthropics/claude-code/commit/ff48a07d3757af172f872b73df0d97143f0330d9"),
    "codex": commit("openai/codex", "fbcfc5c19f3a8a77f6c282f4ef7a792c1849fc16", "2026-12-27"),
    "agy": review("active", "官方更新日志覆盖 Antigravity CLI，个人用户优先看 agy。", "Google publishes CLI updates. Start with agy for individual use.", "https://antigravity.google/docs/changelog/?tab=cli"),
    "gemini-cli": review("migrating", "个人免费及 Google AI Pro / Ultra 已迁至 agy。企业和部分原有付费 API / Vertex 场景仍可用，仓库仍有更新。", "Individual free and Google AI Pro / Ultra moved to agy. Enterprise and some legacy paid API / Vertex use remain supported. The repo is still active.", "https://github.com/google-gemini/gemini-cli#gemini-cli", "agy"),
    "opencode": commit("anomalyco/opencode", "24069cd333249f55fa7efa7165931ef2b442c5b6", "2026-12-27"),
    "copilot-cli": commit("github/copilot-cli", "49a60cb4d6059c23a7b1d78e3a436dda4abc21b3", "2026-12-18"),
    "pi-coding-agent": commit("earendil-works/pi", "295ba95efc37a1096fe9aea1f6ee518447968008", "2026-12-26"),
    "antigravity": review("active", "官方更新日志单列桌面应用，网关权限依版本和组织策略而定。", "The app has its own release notes. Check gateway access for your build and organization.", "https://antigravity.google/docs/changelog/"),
    "qwen-code": commit("QwenLM/qwen-code", "48d044642e42b85a56e26fd31171e2a5aec5bfc0", "2026-12-27"),
    "kimi-code": review("active", "当前 Node.js 版 Kimi Code 仍在更新。已归档的是旧 Python 版 kimi-cli。", "The Node.js Kimi Code remains active. The archived repository is the older Python kimi-cli.", "https://github.com/MoonshotAI/kimi-code/blob/main/docs/en/guides/migration.md"),
    "stepcode": commit("stepfun-ai/Step-Code", "ed1d6c0a8b6323ec6b0053acafe8b02e1b7e7239", "2026-12-22"),
    "grok-build": review("active", "2026 年 12 月仍有发布。Cursor CLI 用户先确认是否已使用 Grok Build 引擎。", "December 2026 releases are available. Check the engine when migrating from Cursor CLI.", "https://grok.com/product/build/changelog"),
    "minimax-code": commit("MiniMax-AI/minimax-code", "83d6ef829e74471eef2ab0adfac9fad361c71967", "2026-12-18"),
    "deepseek-harness": commit("deepseek-ai/deepseek-harness", "a27af8b2726eccfcbdbffc1c79b5100248bb81bc", "2026-12-26"),
    "oh-my-pi": commit("can1357/oh-my-pi", "c9e263f5a4e7705407a150f90c4920d83bfee572", "2026-12-27"),
    "cline-cli": review("active", "CLI 有独立变更记录。按本地 cline 版本选择模板，扩展的版本号另计。", "The CLI has its own changelog. Check the local CLI version separately from the extension.", "https://github.com/cline/cline/blob/main/apps/cli/CHANGELOG.md"),
    "droid": review("active", "官方记录了 2026-12-25 的 CLI 与桌面版本。", "The vendor lists CLI and desktop releases on 2026-12-25.", "https://docs.factory.com/changelog/release-notes"),
    "codebuddy": review("active", "中国站 CLI 发布记录更新至 2026-12-25。IDE 与国际站须按版本核对。", "The CN CLI release notes include 2026-12-25. Verify IDE and international variants separately.", "https://www.codebuddy.cn/docs/cli/release-notes/README"),
    "qoder": review("active", "官方 CLI 更新记录包含 2026-12-25 的版本。", "The official CLI release notes include the 2026-12-25 build.", "https://changelog.qoder.com/cli"),
    "workbuddy": review("active", "2026-12-25 有灰度发布，功能开放时间可能因版本而异。", "A staged release started on 2026-12-25. Availability can vary by build.", "https://www.workbuddy.cn/docs/workbuddy/Changelog"),
    "zcode": commit("zai-org/ZCode", "82a618d43999f50b22115cfba5d602ec2c6b9e8b", "2026-12-07"),
    "aider": review("quiet", "主分支最近可见提交为 2026-05-22，已超过半年。没有查到正式退役公告。", "Last observed main-branch commit on 2026-05-22, over six months ago. No retirement notice found.", "https://github.com/Aider-AI/aider/commits/main/"),
    "crush": commit("charmbracelet/crush", "cac8b605bd0e145e713c32df7a4602197997d460", "2026-12-26"),
    "mistral-vibe": commit("mistralai/mistral-vibe", "41cad90b80efbb33d2f6f6d23acca4cdef74d737", "2026-12-23"),
    "mimocode": commit("XiaomiMiMo/MiMo-Code", "ab58b8649af506895906ec22740ef079f9f0d5bd", "2026-12-27"),
    "openhands": commit("OpenHands/OpenHands", "14d2b52a126625ca2c11dda0b296820d2cf5b231", "2026-12-25"),
    "hermes-agent": commit("NousResearch/hermes-agent", "c625f0c1db684a89b6ef81fb411c4da608c90fa3", "2026-12-27"),
    "openclaw": commit("openclaw/openclaw", "8de820904cc0bcfd57ad7af03af65c7f37c3859b", "2026-12-27"),
    "codex-app": review("active", "桌面应用有独立更新记录，注意与 CLI 共享的配置。", "The desktop app has its own release notes. Check configuration shared with the CLI.", "https://learn.chatgpt.com/docs/changelog"),
    "claude-desktop": review("active", "3P 版在 2026-12-16 有功能更新。接入前确认部署模式和管理权限。", "The 3P edition received a feature update on 2026-12-16. Check deployment mode and admin permissions.", "https://claude.com/changelog/desktop-3p-mcp-file-transfers"),
    "copilot-app": review("active", "桌面应用在 2026-12-16 有功能更新。自带提供方仍处于公开预览，需核对组织策略。", "The app received a feature update on 2026-12-16. BYOK is in public preview and subject to organization policy.", "https://github.blog/changelog/2026-12-16-mcp-apps-in-ghcp-app-public-preview/"),
    "copilot-jetbrains": review("active", "插件在 2026-12-24 有更新。先确认所用版本和组织策略允许自定义地址。", "The plugin was updated on 2026-12-24. Confirm custom URL support in your build and organization.", "https://github.blog/changelog/2026-12-24-automations-cron-trigger-and-more-in-copilot-for-jetbrains/"),
    "goose": commit("aaif-goose/goose", "250d77def390b48065d22aa8841e1404361b69d8", "2026-12-24"),
    "aionui": review("active", "2026-11-04 仍有聊天输入修复。核对安装包是否包含该提交。", "Chat input fixes landed on 2026-11-04. Check whether your release includes them.", "https://github.com/iOfficeAI/AionUi/commit/799b828eb24a9454607a4659a7ffd543b169077d"),
    "nanobot": commit("HKUDS/nanobot", "f772a61f34b8d2768b93b3ddb7a231f62a37174c", "2026-12-27"),
    "qwenpaw": commit("agentscope-ai/QwenPaw", "1810938888e16c0362632ad46ef8753db2788974", "2026-12-25"),
    "astrbot": commit("AstrBotDevs/AstrBot", "5dff71a1ce8bd0d5e2d123a980422f32dcff4ebb", "2026-12-27"),
    "raycast": review("active", "官方发布记录仍有 2026 年 12 月的客户端更新。", "The official changelog includes December 2026 releases.", "https://www.raycast.com/changelog"),
    "zed": commit("zed-industries/zed", "653d9b9fb1201edc55902db5996e190e260f720c", "2026-12-25"),
    "vscode": commit("microsoft/vscode", "cf7f2fc413db5784bb4b103ada8fa7b27cc3fbfb", "2026-12-27"),
    "cline": commit("cline/cline", "9989d14323e87ca176c90916100e9437751b9129", "2026-12-16"),
    "trae": review("active", "中国站更新日志列出 2026-11-17 发布的 3.4.21。先确认自定义模型入口。", "The CN changelog lists 3.4.21 on 2026-11-17. Check access to custom models.", "https://docs.trae.cn/ide_changelog"),
    "traework": review("migrating", "TraeWork 与 TraeCode 已合并为 TRAE。旧模板仅供本地桌面版使用，升级后核对自定义模型。", "TraeWork and TraeCode merged into TRAE. This preset is for older local desktop builds. Recheck custom models after upgrading.", "https://docs.trae.cn/ide_traework-to-traecode-data-migration", "trae"),
    "kilo-code": commit("Kilo-Org/kilocode", "1575c80acf89f052225a94141997b8ad03d991c0", "2026-12-26"),
    "jetbrains-ai": review("migrating", "官方将在 2027-01-08 后停止更新与支持。旧版仍可安装，新增接入优先看 JetBrains Air。", "Updates and support end after 2027-01-08. Older builds remain available. For new setups see JetBrains Air.", "https://www.jetbrains.com/help/air/air-in-ides-overview.html", "jetbrains-air"),
    "continue": review("stopped", "官方仓库声明停止主动维护且只读。保留已有配置，社区分支需单独评估。", "The upstream README marks the repo read-only and no longer actively maintained. Community forks need their own review.", "https://github.com/continuedev/continue#what-is-continue"),
    "cursor": review("migrating", "2026-11-30 起品牌并入 Grok Build。仅为仍有自定义地址的旧版编辑器保留此模板。", "Rebranded as Grok Build on 2026-11-30. This editor preset is for builds that still offer custom URLs.", "https://grok.com/news/cursor-is-now-grok-build"),
    "cursor-cli": review("migrating", "Cursor 已并入 Grok Build。已有 agent 命令仍可运行，新装 CLI 优先用 Grok Build 模板。", "Cursor is now Grok Build. Existing agent commands remain supported. Use Grok Build for a new CLI setup.", "https://grok.com/news/cursor-is-now-grok-build", "grok-build"),
    "deveco-code": review("active", "官方 CLI 包于 2026-12-21 发布 0.3.1。按安装渠道核对版本和自定义配置。", "The official CLI package published 0.3.1 on 2026-12-21. Check your release channel and custom provider settings.", "https://www.npmjs.com/package/@deveco/deveco-code/v/0.3.1"),
    "grok-app": commit("RongleCat/grok-app", "84f0ae2d3f23aa083d39d185ff1bc84e003c19cc", "2026-12-24"),
    "zoo-code": commit("Zoo-Code-Org/Zoo-Code", "c963c474c34789ef8b4b7ac895ced1413d4d5a20", "2026-12-24"),
    "openchamber": commit("openchamber/openchamber", "39b3bfa64cb8a92a48186c26ebb1e2e6e6b72bd7", "2026-12-26"),
    "jetbrains-air": review("active", "Air 已随 2026.3 版 IDE 提供。本模板走 OpenCode ACP，内置提供方单独配置。", "Air ships with 2026.3 IDEs. This preset uses OpenCode over ACP. Built-in providers have separate settings.", "https://www.jetbrains.com/help/air/air-in-ides-overview.html"),
    "kiro-crew": commit("kirodotdev/KiroCrew", "8886210df0a4fc504f8dbe16b21aa216ad98293b", "2026-12-27"),
    "t3-code": commit("pingdotgg/t3code", "c2d370b4573907da8ab8be464a534bc248e15cf9", "2026-12-27"),
    "dify": commit("langgenius/dify", "a31860de73d52846e7837e732551d15a048bd5c7", "2026-12-27"),
    "magpie": commit("yetone/magpie", "e004e9cb47af3602f4cc5a61962a393b86552b27", "2026-12-27"),
    "cc-switch": commit("farion1231/cc-switch", "4a826e11550e9b7a3341d9f7e116bad205d5f534", "2026-12-27"),
    "cherry-studio": commit("CherryHQ/cherry-studio", "5861017d764bf473976c261b678cf58ef8764dbd", "2026-12-27"),
    "chatbox": commit("chatboxai/chatbox", "1786dacffc7b6fee002c8616e4f293bebecfb5f2", "2026-12-26"),
    "open-webui": commit("open-webui/open-webui", "8f8ff29b4c6e869049ccc915b2d73ab5ff3f03d4", "2026-12-19"),
    "custom": review("generic", "通用 HTTP 配置，无独立客户端生命周期。", "Generic HTTP configuration without a separate product lifecycle."),
    "sdk": review("generic", "按协议选择对应的 Python 包，版本分别核对。", "Check the Python package version for each protocol."),
    "langchain": review("active", "LangChain 主仓库在 2026 年 12 月仍有更新，集成包需单独核对版本。", "The main repository has December 2026 activity. Check the integration package version separately.", "https://github.com/langchain-ai/langchain/commit/adbc3bf6c97ff3c49840b1c7a2f23cf588962f38"),
    "pkm-app": review("active", "项目内的高频客户端。优先回归策略对话、检索和本地重排。", "Primary in-house client. Prioritize policy chat, retrieval and local reranking."),
    "roo-code": review("retired", "官方于 2026-05-15 结束扩展、Cloud 和 Router 支持。仅供查阅存量配置。", "Official support for the extension, Cloud and Router ended on 2026-05-15. Historical settings only.", "https://github.com/RooCodeInc/Roo-Code-Docs/blob/main/docs/sunset.md", "cline"),
    "cline-cli-v2": review("legacy", "只适用于旧版 2.x 参数。当前 CLI 另有模板。", "For older 2.x flags. Use the current CLI preset for new installs.", "https://github.com/cline/cline/blob/main/apps/cli/CHANGELOG.md", "cline-cli"),
    "opencode-v1": review("legacy", "仅兼容 provider / npm 配置。2.x 使用 providers 和 package。", "For provider / npm settings. Version 2.x uses providers and package.", "https://opencode.ai/docs/providers/", "opencode"),
    "qwen-code-v0": review("legacy", "仅供仍读 modelProviders 的版本。1.x 使用 providers。", "For builds reading modelProviders. Version 1.x uses providers.", sources.qwen, "qwen-code")
  };

  const PLACEHOLDER = "YOUR_NEXUS_KEY";
  const sdk = {
    [CHAT]: ["openai", "https://github.com/openai/openai-python"],
    [RESP]: ["openai", "https://github.com/openai/openai-python"],
    [MSG]: ["anthropic", "https://github.com/anthropics/anthropic-sdk-python"],
    [GEM]: ["google-genai", "https://github.com/googleapis/python-genai"]
  };

  // A key such as "opencode-v1-laptop" must match the most specific preset.
  function inferClient(name) {
    let best = "", length = 0;
    for (const h of HARNESSES) {
      for (const alias of [h.id, ...(h.aliases || [])]) {
        if (alias.length > length && (name === alias || name.startsWith(alias + "-"))) {
          best = h.id;
          length = alias.length;
        }
      }
    }
    return best || "sdk";
  }

  // Reject interpolation tokens in model names before they reach config loaders.
  const validModel = model => typeof model === "string" && !!model &&
    !/[\s\u0000-\u001f\u007f{}$]/u.test(model) && !model.split("/").some(p => p === "." || p === "..");

  function endpoint(h, protocol, origin, model) {
    const spec = protocols[protocol];
    const path = spec.path.replace("{model}", encodeURIComponent(model));
    const base = origin + spec.base;
    let clientBase = base;
    if (h.endpoint) clientBase = origin + path;
    else if (h.root || (h.id === "cc-switch" && protocol === CHAT)) clientBase = origin;
    else if (h.messagesV1 && protocol === MSG) clientBase += "/v1";
    else if (["pi-coding-agent", "openclaw", "magpie"].includes(h.id) && protocol === GEM) clientBase += "/v1beta";
    return { spec, base, clientBase, path };
  }

  function makeGuide({ id, protocol, origin, model, key = PLACEHOLDER, context, lang = "zh" }) {
    const h = HARNESSES.find(h => h.id === id);
    if (!h || (protocol && !h.protocols.includes(protocol))) throw new Error("Unsupported client or protocol");
    if (!validModel(model)) throw new Error("Invalid model ID");
    protocol ||= h.protocols[0];
    origin = origin.replace(/\/+$/, "");
    const { spec, path, base, clientBase } = endpoint(h, protocol, origin, model);
    const ctx = { protocol, spec, origin, base, clientBase, path, model, key, provider: providerName[protocol],
      context: Number.isSafeInteger(context) && context > 0 ? context : 8192 };
    const localize = pair => pair?.[lang === "zh" ? 0 : 1] || "";
    const examples = generic(ctx);
    const [pkg, sdkSource] = sdk[protocol];
    const config = h.snippets({ ...ctx, examples });
    const note = [localize(h.byProtocol?.[protocol]), localize(h.note)].filter(Boolean).join(" ");
    return { h, spec, protocol, path, clientBase, pkg, sdkSource, source: id === "sdk" ? sdkSource : h.source,
      setup: localize(h.setup), note, verify: h.verify?.(ctx), examples: { config, ...examples } };
  }

  // These product menus require a separate check before a gateway preset would be useful.
  const accessNotes = [
    { name: "Windsurf / Devin Desktop", source: "https://devin.ai/download", text: [
      "Windsurf 已更名为 Devin Desktop。如果当前版本只提供厂商模型列表，未开放自定义请求地址，就无法直接接入 Nexus。",
      "Windsurf is now Devin Desktop. A build that only lists vendor models and has no URL override cannot connect to Nexus directly."
    ] },
    { name: "Kiro IDE / Kiro CLI", source: "https://kiro.dev/docs/getting-started/authentication/", text: [
      "Kiro 自身的登录密钥与模型网关密钥用途不同。使用 Kiro Crew 时，可在它调用的 OpenCode 中配置 Nexus。",
      "A Kiro login key and a model gateway key serve different purposes. With Kiro Crew, configure Nexus in OpenCode."
    ] }
  ];

  // All listed protocols ran against a simulated upstream. Live entries also verified
  // the tool result in the next request, the streamed reply and the final CLI output.
  const flash = "deepseek-flash", hydrogen = "gemini-4-hydrogen", sol = "gpt-6.2-sol";
  const cliChecks = {
    "claude-code": { version: "2.1.353", protocols: [MSG], live: { [MSG]: [flash, hydrogen] } },
    codex: { version: "0.180.0", protocols: [RESP], live: { [RESP]: [flash, hydrogen] } },
    agy: { version: "1.6.1", protocols: [GEM, CHAT] },
    opencode: { version: "2.6.7", protocols: [CHAT, RESP, MSG], live: { [RESP]: [sol, hydrogen], [CHAT]: [flash, hydrogen], [MSG]: [flash] } },
    "pi-coding-agent": { version: "1.11.0", protocols: [CHAT, RESP, MSG, GEM], live: { [RESP]: [sol, hydrogen], [GEM]: [hydrogen], [CHAT]: [flash], [MSG]: [flash] } },
    "cline-cli-v2": { version: "2.11.0", protocols: [CHAT] },
    "gemini-cli": { version: "0.49.0", protocols: [GEM] }
  };
  const compact = value => value.toLowerCase().replace(/[\s._·/-]+/g, "");
  const lifecycle = ["retired", "stopped", "migrating", "quiet", "legacy"];
  function matchesStatus(h, status) {
    if (!status) return true;
    if (status === "priority") return priority.includes(h.id);
    if (status === "changes") return lifecycle.includes(reviews[h.id].status);
    return reviews[h.id].status === status;
  }
  function filterClients(search = "", protocol = "", status = "") {
    const query = compact(search);
    return HARNESSES.filter(h => (!protocol || h.protocols.includes(protocol)) && matchesStatus(h, status) &&
      (!query || [h.id, h.name, ...(h.aliases || []), ...groups[h.group]].some(term => compact(term).includes(query))));
  }

  // Keep every preset reachable once. A low-activity project is different from a retired one.
  function catalogSections(list) {
    const byId = new Map(list.map(h => [h.id, h]));
    const featured = priority.map(id => byId.get(id)).filter(Boolean);
    const sections = Object.fromEntries(Object.keys(groups).map(key => [key, []]));
    for (const h of list) {
      if (priority.includes(h.id)) continue;
      const group = matchesStatus(h, "changes") ? "legacy" : h.group;
      sections[group].push(h);
    }
    sections.legacy.sort((a, b) => lifecycle.indexOf(reviews[a.id].status) - lifecycle.indexOf(reviews[b.id].status));
    return Object.entries({ priority: featured, ...sections }).filter(([, entries]) => entries.length);
  }

  window.NexusConnectGuide = { HARNESSES, protocols, groups, cliChecks, accessNotes, filterClients, PLACEHOLDER, inferClient, validModel, endpoint, makeGuide,
    reviewDate, priority, statuses, reviews, matchesStatus, catalogGroups, catalogSections };
})();
