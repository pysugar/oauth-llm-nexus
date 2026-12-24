// Client integration guide: the general SOP and one entry per common harness, rendered in the Connect view.
// docs/client-integration.md is generated from the same data by scripts/render_client_guide.mjs.
(function () {
  "use strict";

  // o: this instance's origin, k: the client key, m: the example model.
  const SOP = [
    {
      zh: "为每个客户端签发一把命名密钥（名称即客户端名，按需限定可用模型与后端）。「请求与用量」可按密钥名筛选。",
      en: "Issue one named key per client, limited to the models and backends it needs. Usage is counted by key name, and request logs can be searched by key name."
    },
    {
      zh: "按客户端使用的协议选入口：OpenAI Chat / Responses 用 `{o}/v1`，Anthropic Messages 用 `{o}/anthropic`，Gemini 用 `{o}`（客户端自己拼 `/v1beta/...`）。跨协议使用工具、推理或联网搜索前，请验证所选模型和客户端。",
      en: "Pick the entry for the client's protocol: OpenAI Chat / Responses at `{o}/v1`, Anthropic Messages at `{o}/anthropic`, or Gemini at `{o}` (the client adds `/v1beta/...`). Verify the selected model and client before using tools, reasoning, or web search across protocols."
    },
    {
      zh: "模型名从 `GET {o}/v1/models` 取，或用「路由」里的公开别名（如 `pkm-chat`），不要在客户端里写死上游模型名；换后端只改路由。",
      en: "Take model ids from `GET {o}/v1/models`, or use a public alias from Routing (such as `pkm-chat`), never a hard-coded upstream name; switching backends is then a routing change."
    },
    {
      zh: "把 Nexus 作为一个新增提供方加进客户端，保留原有提供方；回退只需切回，不必改回配置。",
      en: "Add Nexus as one more provider in the client and keep its existing ones, so going back is a switch, not an edit."
    },
    {
      zh: "先用下方 curl 验证密钥与模型，再在客户端里发一句话，到「请求与用量」确认出现该请求、实际后端与上游模型。",
      en: "Check the key and model with curl first, then send one message from the client and confirm the request, the backend and the upstream model in Requests & Usage."
    },
    {
      zh: "pn51 走局域网明文 HTTP，密钥会以明文传输：只在可信局域网或 Tailscale 内使用；云端产品（如 Cursor）需要公网 HTTPS 才能访问，不要为此直接暴露端口。",
      en: "pn51 is plain HTTP on the LAN, so keys travel in clear: use it on a trusted LAN or Tailscale only. Cloud-run products (such as Cursor) need a public HTTPS endpoint; don't expose the port for them."
    }
  ];

  const curlChat = (o, k, m) =>
    'curl -s "' + o + '/v1/chat/completions" \\\n  -H "Authorization: Bearer ' + k + '" \\\n  -H "Content-Type: application/json" \\\n  -d \'{"model":"' + m + '","messages":[{"role":"user","content":"回复 OK"}]}\'';

  const shellQuote = (value) => "'" + value.replaceAll("'", "'\\''") + "'";

  function openAIProviders(origin, model, apiKey) {
    const provider = (api) => ({ baseUrl: origin + "/v1", api, apiKey, models: [{ id: model, name: model }] });
    return { nexus: provider("openai-completions"), "nexus-responses": provider("openai-responses") };
  }

  const HARNESSES = [
    {
      id: "claude-code",
      name: "Claude Code",
      protocol: "Anthropic Messages · /anthropic",
      where: { zh: "~/.claude/settings.json（或项目内 .claude/settings.json）的 env", en: "env in ~/.claude/settings.json (or a project's .claude/settings.json)" },
      steps: [
        { zh: "签发名为 claude-code 的密钥。", en: "Issue a key named claude-code." },
        { zh: "把下面的 env 合并进 settings.json；所有模型变量都指向 Nexus 的模型，子代理与后台的小模型调用才不会落到别处。", en: "Merge the env below into settings.json; point every model variable at a Nexus model so subagents and the small background model go there too." },
        { zh: "重启 Claude Code，运行验证命令，在「请求与用量」看到 POST /anthropic/v1/messages。", en: "Restart Claude Code, run the check, and see POST /anthropic/v1/messages in Requests & Usage." }
      ],
      snippets: [
        { label: "settings.json", code: (o, k, m) => JSON.stringify({ env: {
          ANTHROPIC_BASE_URL: o + "/anthropic", ANTHROPIC_AUTH_TOKEN: k, ANTHROPIC_MODEL: m,
          ANTHROPIC_DEFAULT_OPUS_MODEL: m, ANTHROPIC_DEFAULT_SONNET_MODEL: m, ANTHROPIC_DEFAULT_HAIKU_MODEL: m,
          CLAUDE_CODE_SUBAGENT_MODEL: m } }, null, 2) }
      ],
      verify: () => 'claude -p "回复 OK"',
      notes: [
        { zh: "上下文用量走 /v1/messages/count_tokens：后端是 Anthropic 或 Gemini 时由上游计数，其他后端返回估算值（响应头 X-Nexus-Token-Count: estimated）。", en: "Context usage comes from /v1/messages/count_tokens: Anthropic and Gemini count for themselves, other backends get an estimate (response header X-Nexus-Token-Count: estimated)." },
        { zh: "后端是 Anthropic 时自动加 cache_control；其他后端由 Nexus 翻译 tool use 与 thinking。", en: "Anthropic backends get cache_control added; for others Nexus translates tool use and thinking." }
      ]
    },
    {
      id: "codex",
      name: "Codex CLI",
      protocol: "OpenAI Responses · /v1",
      where: { zh: "~/.codex/config.toml，密钥放环境变量", en: "~/.codex/config.toml, key in an environment variable" },
      steps: [
        { zh: "签发名为 codex 的密钥，并在 shell 配置里 export NEXUS_API_KEY。", en: "Issue a key named codex and export NEXUS_API_KEY in your shell profile." },
        { zh: "在 config.toml 加 [model_providers.nexus] 表并设 model_provider = \"nexus\"；表与这一行要一起写、一起删，否则 Codex 无法加载配置。", en: "Add the [model_providers.nexus] table and model_provider = \"nexus\" together, and remove them together; one without the other stops Codex loading its config." },
        { zh: "运行验证命令，在「请求与用量」看到 POST /v1/responses。", en: "Run the check and see POST /v1/responses in Requests & Usage." }
      ],
      snippets: [
        { label: "~/.zshrc", code: (o, k) => 'export NEXUS_API_KEY="' + k + '"' },
        { label: "~/.codex/config.toml", code: (o, k, m) =>
          'model = "' + m + '"\nmodel_provider = "nexus"\n\n[model_providers.nexus]\nname = "Nexus"\nbase_url = "' + o + '/v1"\nenv_key = "NEXUS_API_KEY"\nwire_api = "responses"' }
      ],
      verify: () => 'codex exec "回复 OK"',
      notes: [
        { zh: "OpenAI、Ollama、OpenRouter、DeepSeek、AMD 后端原样透传 Responses；其他后端由 Nexus 翻译，previous_response_id 在本地展开历史。", en: "Responses pass through natively for OpenAI, Ollama, OpenRouter, DeepSeek and AMD; other backends are translated and previous_response_id history is expanded locally." },
        { zh: "Codex 每次请求都带联网搜索工具；所用模型的后端都不支持搜索时，Nexus 去掉这个工具再转发，并在请求详情里标明。", en: "Codex offers a web search tool on every request; when no backend of the model can search, Nexus leaves that tool out and says so in the request details." },
        { zh: "/v1/responses/compact（服务端压缩）只有 OpenAI 后端支持；其他后端返回 400 compact_not_supported，由客户端自己总结或开新会话。", en: "/v1/responses/compact (server-side compaction) works with the OpenAI backend only; others answer 400 compact_not_supported, so let the client summarize or start a new session." }
      ]
    },
    {
      id: "gemini-cli",
      name: "Gemini CLI",
      protocol: "Gemini API · /v1beta",
      where: { zh: "~/.gemini/.env 与 ~/.gemini/settings.json", en: "~/.gemini/.env and ~/.gemini/settings.json" },
      steps: [
        { zh: "签发名为 gemini-cli 的密钥。", en: "Issue a key named gemini-cli." },
        { zh: "写入 .env，把认证方式设为 Gemini API Key，模型设为 Nexus 的模型。", en: "Write the .env, set the auth type to Gemini API key and the model to a Nexus model." },
        { zh: "运行验证命令，在「请求与用量」看到 :streamGenerateContent。", en: "Run the check and see :streamGenerateContent in Requests & Usage." }
      ],
      snippets: [
        { label: "~/.gemini/.env", code: (o, k) => 'GOOGLE_GEMINI_BASE_URL=' + o + '\nGEMINI_API_KEY=' + k },
        { label: "~/.gemini/settings.json", code: (o, k, m) => JSON.stringify({ security: { auth: { selectedType: "gemini-api-key" } }, model: { name: m } }, null, 2) }
      ],
      verify: () => 'gemini -p "回复 OK"',
      notes: [
        { zh: "Gemini CLI 的部分内部调用会用它自带的 Gemini 模型名；若这些名字在 Nexus 不可用，在「路由」里把它们绑定到实际模型。", en: "Some of Gemini CLI's internal calls use its own Gemini model names; if Nexus can't serve them, bind those names in Routing." }
      ]
    },
    {
      id: "opencode",
      name: "OpenCode",
      protocol: "OpenAI Chat · /v1",
      where: { zh: "~/.config/opencode/opencode.json（或项目根目录 opencode.json）", en: "~/.config/opencode/opencode.json (or opencode.json in a project)" },
      steps: [
        { zh: "签发名为 opencode 的密钥，export NEXUS_API_KEY。", en: "Issue a key named opencode and export NEXUS_API_KEY." },
        { zh: "在 provider 下加 nexus（@ai-sdk/openai-compatible），models 里列出要用的模型。", en: "Add a nexus provider (@ai-sdk/openai-compatible) and list the models to use." },
        { zh: "用 /models 选 nexus 下的模型，或运行验证命令。", en: "Pick a nexus model with /models, or run the check." }
      ],
      snippets: [
        { label: "opencode.json", code: (o, k, m) => JSON.stringify({
          $schema: "https://opencode.ai/config.json",
          provider: { nexus: { npm: "@ai-sdk/openai-compatible", name: "Nexus",
            options: { baseURL: o + "/v1", apiKey: "{env:NEXUS_API_KEY}" },
            models: { [m]: { name: m } } } },
          model: "nexus/" + m }, null, 2) }
      ],
      verify: (o, k, m) => 'opencode run -m nexus/' + m + ' "回复 OK"',
      notes: []
    },
    {
      id: "hermes-agent",
      name: "Hermes Agent",
      protocol: "OpenAI Chat / Responses · /v1",
      where: { zh: "当前 Hermes profile 的 config.yaml 和 .env（默认 ~/.hermes/）", en: "config.yaml and .env in the current Hermes profile (~/.hermes/ by default)" },
      steps: [
        { zh: "为 Hermes 签发命名密钥。每个独立运行的 profile 可用自己的密钥。", en: "Issue a named key for Hermes. Independently run profiles can each use their own key." },
        { zh: "将所需条目合并到 providers，设置 .env，再运行 hermes model 选择 Nexus Chat 或 Nexus Responses。", en: "Merge the needed entries into providers, set .env, then run hermes model to select Nexus Chat or Nexus Responses." },
        { zh: "发一条测试消息，在「请求与用量」里核对密钥名、请求路径和实际后端。", en: "Send a test message and confirm the key name, request path, and backend in Requests & Usage." }
      ],
      snippets: [
        { label: ".env", code: (o, k) => "NEXUS_API_KEY=" + k },
        { label: "config.yaml", code: (o, k, m) => "providers:\n" + [
          ["nexus", "Nexus Chat", "chat_completions"],
          ["nexus-responses", "Nexus Responses", "codex_responses"]
        ].map(([id, name, transport]) => "  " + id + ":\n    name: " + name + "\n    api: " + JSON.stringify(o + "/v1") +
            "\n    key_env: NEXUS_API_KEY\n    transport: " + transport + "\n    default_model: " + JSON.stringify(m) +
            "\n    models:\n      - " + JSON.stringify(m)).join("\n") }
      ],
      verify: () => 'hermes chat -q "回复 OK" --oneshot',
      notes: [
        { zh: "如果 bot、定时任务或辅助任务单独指定了模型，请在实际运行的 profile 里分别验证。", en: "Verify bot, scheduled, and auxiliary tasks in their own profile if they select models separately." }
      ]
    },
    {
      id: "openclaw",
      name: "OpenClaw",
      protocol: "OpenAI Chat / Responses · /v1",
      where: { zh: "当前 OpenClaw profile 的 openclaw.json 和 .env（默认 ~/.openclaw/）", en: "openclaw.json and .env in the current OpenClaw profile (~/.openclaw/ by default)" },
      steps: [
        { zh: "为 OpenClaw 签发命名密钥，将其写入 OpenClaw Gateway 可读取的 .env。", en: "Issue a named key for OpenClaw and put it in the .env read by the OpenClaw Gateway." },
        { zh: "将所需条目合并到 models.providers。Chat 用 nexus，Responses 用 nexus-responses。", en: "Merge the needed entries into models.providers. Use nexus for Chat and nexus-responses for Responses." },
        { zh: "用 models set 选择默认模型，再发一条测试消息，在「请求与用量」里核对密钥名、请求路径和实际后端。", en: "Use models set to choose the default model, then send a test message and confirm the key name, request path, and backend in Requests & Usage." }
      ],
      snippets: [
        { label: ".env", code: (o, k) => "NEXUS_API_KEY=" + k },
        { label: "openclaw.json", code: (o, k, m) => JSON.stringify({ models: { providers: openAIProviders(o, m, "${NEXUS_API_KEY}") } }, null, 2) }
      ],
      verify: (o, k, m) => 'openclaw models set ' + shellQuote("nexus/" + m) + '\nopenclaw agent --agent main --message "回复 OK"',
      notes: [
        { zh: "验证 Responses 时，把命令中的 nexus/ 换成 nexus-responses/。已有会话可能固定了旧模型，可在新会话验证，或执行 /model default。", en: "For Responses, replace nexus/ with nexus-responses/ in the command. Use a new session or /model default if an existing session is pinned to its old model." },
        { zh: "多后端别名的 contextWindow、maxTokens 和图片能力按候选实际支持情况填写。", en: "Set contextWindow, maxTokens, and image input from the capabilities of the alias's actual candidates." }
      ]
    },
    {
      id: "pi-coding-agent",
      name: "Pi Coding Agent",
      protocol: "OpenAI Chat / Responses · /v1",
      where: { zh: "~/.pi/agent/models.json（或 PI_CODING_AGENT_DIR 对应目录）", en: "~/.pi/agent/models.json (or the PI_CODING_AGENT_DIR directory)" },
      steps: [
        { zh: "为 Pi 签发命名密钥，在启动 Pi 的 shell 导出 NEXUS_API_KEY。", en: "Issue a named key for Pi and export NEXUS_API_KEY in the shell running Pi." },
        { zh: "将所需条目合并到 providers。在 /model 中选择 Chat 的 nexus 或 Responses 的 nexus-responses。", en: "Merge the needed entries into providers. Use /model to select nexus for Chat or nexus-responses for Responses." },
        { zh: "发一条测试消息，在「请求与用量」里核对密钥名、请求路径和实际后端。", en: "Send a test message and confirm the key name, request path, and backend in Requests & Usage." }
      ],
      snippets: [
        { label: "shell", code: (o, k) => "export NEXUS_API_KEY=" + shellQuote(k) },
        { label: "models.json", code: (o, k, m) => JSON.stringify({
          $schema: "https://pi.dev/schemas/models.schema.json", providers: openAIProviders(o, m, "$NEXUS_API_KEY")
        }, null, 2) }
      ],
      verify: (o, k, m) => "pi --model " + shellQuote("nexus/" + m) + ' --print "回复 OK"',
      notes: [
        { zh: "验证 Responses 时，把命令中的 nexus/ 换成 nexus-responses/。按实际路由填写模型的推理能力和上下文上限。", en: "For Responses, replace nexus/ with nexus-responses/ in the command. Set reasoning and context limits based on the actual route." }
      ]
    },
    {
      id: "cline",
      name: "Cline / Roo Code",
      protocol: "OpenAI Chat · /v1",
      where: { zh: "VS Code 扩展设置面板", en: "the VS Code extension's settings panel" },
      steps: [
        { zh: "签发名为 cline（或 roo-code）的密钥。", en: "Issue a key named cline (or roo-code)." },
        { zh: "API Provider 选 OpenAI Compatible，填 Base URL、API Key 与 Model ID。", en: "Choose OpenAI Compatible as API Provider and fill in Base URL, API Key and Model ID." },
        { zh: "在扩展里发一句话，确认「请求与用量」出现请求。", en: "Send a message from the extension and confirm the request in Requests & Usage." }
      ],
      snippets: [
        { label: "Settings", code: (o, k, m) => "API Provider: OpenAI Compatible\nBase URL:     " + o + "/v1\nAPI Key:      " + k + "\nModel ID:     " + m }
      ],
      verify: curlChat,
      notes: [
        { zh: "模型的上下文窗口与是否支持图片请按实际后端填写，扩展据此截断上下文。", en: "Set the model's context window and image support to the backend's real values; the extension trims context by them." }
      ]
    },
    {
      id: "continue",
      name: "Continue",
      protocol: "OpenAI Chat · /v1",
      where: { zh: "~/.continue/config.yaml", en: "~/.continue/config.yaml" },
      steps: [
        { zh: "签发名为 continue 的密钥。", en: "Issue a key named continue." },
        { zh: "在 models 里加 provider: openai 的条目，apiBase 指向 Nexus；嵌入与重排可分别用 Nexus 的向量、重排模型。", en: "Add a provider: openai model with apiBase at Nexus; embeddings and rerank can use Nexus's embedding and rerank models." }
      ],
      snippets: [
        { label: "config.yaml", code: (o, k, m) =>
          "name: nexus\nversion: 1.0.0\nschema: v1\nmodels:\n  - name: Nexus " + m + "\n    provider: openai\n    model: " + m + "\n    apiBase: " + o + "/v1\n    apiKey: " + k + "\n    roles: [chat, edit, apply]\n  - name: Nexus embed\n    provider: openai\n    model: pkm-embed\n    apiBase: " + o + "/v1\n    apiKey: " + k + "\n    roles: [embed]" }
      ],
      verify: curlChat,
      notes: []
    },
    {
      id: "aider",
      name: "Aider",
      protocol: "OpenAI Chat · /v1",
      where: { zh: "环境变量或 ~/.aider.conf.yml", en: "environment variables or ~/.aider.conf.yml" },
      steps: [
        { zh: "签发名为 aider 的密钥。", en: "Issue a key named aider." },
        { zh: "设置 OPENAI_API_BASE 与 OPENAI_API_KEY，模型名加 openai/ 前缀。", en: "Set OPENAI_API_BASE and OPENAI_API_KEY and prefix the model with openai/." }
      ],
      snippets: [
        { label: "shell", code: (o, k, m) => 'export OPENAI_API_BASE="' + o + '/v1"\nexport OPENAI_API_KEY="' + k + '"\naider --model openai/' + m }
      ],
      verify: curlChat,
      notes: [
        { zh: "Aider 不认识的模型名会提示缺少元数据，可忽略或在 .aider.model.metadata.json 里补上下文窗口。", en: "Aider warns about unknown model metadata; ignore it or add the context window in .aider.model.metadata.json." }
      ]
    },
    {
      id: "chat-apps",
      name: "Cherry Studio / Chatbox / Open WebUI",
      protocol: "OpenAI Chat · /v1",
      where: { zh: "各应用的模型服务设置", en: "each app's model provider settings" },
      steps: [
        { zh: "每个应用签发一把密钥（cherry-studio、chatbox、open-webui）。", en: "Issue one key per app (cherry-studio, chatbox, open-webui)." },
        { zh: "新增 OpenAI 类型的提供方，填地址与密钥，点「获取模型」从 /v1/models 拉取列表。", en: "Add an OpenAI-type provider with the address and key, and fetch the model list from /v1/models." }
      ],
      snippets: [
        { label: "Cherry Studio", code: (o, k) => "类型 / Type:   OpenAI\nAPI 地址 / Host: " + o + "\nAPI 密钥 / Key:  " + k },
        { label: "Chatbox", code: (o, k) => "模型提供方 / Provider: OpenAI API Compatible\nAPI Host: " + o + "\nAPI Path: /v1/chat/completions\nAPI Key:  " + k },
        { label: "Open WebUI", code: (o, k) => "Admin Settings → Connections → OpenAI API\nURL: " + o + "/v1\nKey: " + k }
      ],
      verify: curlChat,
      notes: [
        { zh: "Cherry Studio 会自动在地址后加 /v1，填根地址即可；Open WebUI 要填到 /v1。", en: "Cherry Studio appends /v1 itself, so give it the root; Open WebUI needs the /v1 URL." }
      ]
    },
    {
      id: "cursor",
      name: "Cursor",
      protocol: "OpenAI Chat · /v1",
      where: { zh: "Settings → Models → OpenAI API Key / Override OpenAI Base URL", en: "Settings → Models → OpenAI API Key / Override OpenAI Base URL" },
      steps: [
        { zh: "Cursor 的请求从它的云端发出，局域网地址（如 192.168.1.60）它访问不到。", en: "Cursor sends requests from its cloud, which can't reach a LAN address such as 192.168.1.60." },
        { zh: "只有在 Nexus 通过可信的公网 HTTPS 入口（带访问控制）提供时才这样配置；否则保留 Cursor 自带模型。", en: "Configure this only when Nexus is behind a trusted public HTTPS entry with access control; otherwise keep Cursor's own models." }
      ],
      snippets: [
        { label: "Settings", code: (o, k, m) => "OpenAI API Key:           " + k + "\nOverride OpenAI Base URL: https://<公网 HTTPS 地址>/v1\nModel:                    " + m }
      ],
      verify: curlChat,
      notes: []
    },
    {
      id: "sdk",
      name: "SDK · OpenAI / Anthropic / Google GenAI / LangChain",
      protocol: "/v1 · /anthropic · /v1beta",
      where: { zh: "应用代码", en: "your code" },
      steps: [
        { zh: "按 SDK 的协议选入口，客户端名写进密钥名，便于在用量里区分。", en: "Use the SDK's protocol entry and name the key after the app, so usage tells callers apart." }
      ],
      snippets: [
        { label: "OpenAI Python", code: (o, k, m) => 'from openai import OpenAI\n\nclient = OpenAI(base_url="' + o + '/v1", api_key="' + k + '")\nprint(client.chat.completions.create(model="' + m + '", messages=[{"role": "user", "content": "回复 OK"}]).choices[0].message.content)' },
        { label: "Anthropic Python", code: (o, k, m) => 'import anthropic\n\nclient = anthropic.Anthropic(base_url="' + o + '/anthropic", api_key="' + k + '")\nprint(client.messages.create(model="' + m + '", max_tokens=256, messages=[{"role": "user", "content": "回复 OK"}]).content[0].text)' },
        { label: "Google GenAI", code: (o, k, m) => 'from google import genai\nfrom google.genai import types\n\nclient = genai.Client(api_key="' + k + '", http_options=types.HttpOptions(base_url="' + o + '"))\nprint(client.models.generate_content(model="' + m + '", contents="回复 OK").text)' },
        { label: "LangChain", code: (o, k, m) => 'from langchain_openai import ChatOpenAI\n\nllm = ChatOpenAI(base_url="' + o + '/v1", api_key="' + k + '", model="' + m + '")\nprint(llm.invoke("回复 OK").content)' }
      ],
      verify: curlChat,
      notes: [
        { zh: "嵌入走 /v1/embeddings，重排走 /v1/rerank（Cohere / Jina 风格客户端也可用不带 /v1 的 /rerank）。", en: "Embeddings use /v1/embeddings; rerank uses /v1/rerank (Cohere / Jina style clients may call /rerank without /v1)." }
      ]
    },
    {
      id: "pkm-app",
      name: "pkm-app",
      protocol: "OpenAI Chat · /v1",
      where: { zh: "桌面端「设置 → 连接 Gateway」，或命令行环境变量", en: "desktop Settings → Connect Gateway, or environment variables for the CLI" },
      steps: [
        { zh: "签发名为 pkm-app 的密钥，只放行 pkm-* 别名。", en: "Issue a key named pkm-app limited to the pkm-* aliases." },
        { zh: "桌面端填地址与密钥（存入钥匙串）；命令行用下面的环境变量。", en: "On the desktop, enter the address and key (kept in Keychain); for the CLI use the variables below." }
      ],
      snippets: [
        { label: "shell", code: (o, k) => 'export GATEWAY_URL="' + o + '"\nexport PKM_GATEWAY_KEY="' + k + '"\npkm serve --workspace "$LOCALKB_ROOT/dedao" --vault "$PKM_VAULT"' }
      ],
      verify: curlChat,
      notes: [
        { zh: "pkm-app 的隐私档位「私有 API」走 /v1/policies/openai-api/chat/completions（store:false）。", en: "pkm-app's 私有 API tier uses /v1/policies/openai-api/chat/completions (store:false)." }
      ]
    }
  ];

  let selected = HARNESSES[0].id;

  function fill(text, o) { return text.split("{o}").join(o); }

  // `code` spans in guide text render as <code>; everything else stays plain text.
  function rich(el, text) {
    return text.split("`").map((part, i) => (i % 2 ? el("code", { text: part }) : document.createTextNode(part)));
  }

  // ctx.key goes into copied snippets; ctx.displayKey (a masked form, default ctx.key) is what the
  // page shows. ctx.selected / ctx.onSelect let the caller own which harness is open.
  function render(ctx) {
    const sop = document.getElementById("guideSop");
    const list = document.getElementById("guideHarnessList");
    const detail = document.getElementById("guideHarnessDetail");
    if (!list || !detail) return;
    const el = ctx.el, lang = ctx.lang === "en" ? "en" : "zh";
    const o = ctx.origin, k = ctx.key, dk = ctx.displayKey || ctx.key, m = ctx.model;
    if (ctx.selected && HARNESSES.some((x) => x.id === ctx.selected)) selected = ctx.selected;

    if (sop) {
      sop.replaceChildren(el("ol", { class: "guide-sop" },
        ...SOP.map((step) => el("li", null, ...rich(el, fill(step[lang], o))))));
    }

    let pick = list.querySelector("select");
    if (!pick) {
      pick = el("select", {
        id: "guideHarnessPick",
        onChange: (ev) => {
          selected = ev.target.value;
          if (ctx.onSelect) ctx.onSelect(selected);
          else render(ctx);
        }
      }, ...HARNESSES.map((x) => el("option", { value: x.id, text: x.name })));
      list.replaceChildren(el("label", { for: "guideHarnessPick", text: lang === "en" ? "Client tool" : "客户端工具" }), pick);
    }
    pick.value = selected;

    const h = HARNESSES.find((x) => x.id === selected) || HARNESSES[0];
    const block = (label, make) => el("div", { class: "guide-snippet" },
      el("div", { class: "guide-snippet-head" },
        el("span", { class: "mono", text: label }),
        el("button", { type: "button", class: "btn sm", text: lang === "en" ? "Copy" : "复制", onClick: () => ctx.copy(make(o, k, m)) })),
      el("pre", { class: "code-block", text: make(o, dk, m) }));
    detail.replaceChildren(
      el("p", { class: "sub", text: (lang === "en" ? "Protocol: " : "协议：") + h.protocol }),
      el("p", { class: "sub", text: (lang === "en" ? "Config: " : "配置位置：") + h.where[lang] }),
      el("ol", { class: "guide-steps-list" }, ...h.steps.map((s) => el("li", { text: s[lang] }))),
      ...h.snippets.map((s) => block(s.label, s.code)),
      block(lang === "en" ? "Check" : "验证", h.verify),
      h.notes.length ? el("ul", { class: "guide-notes" }, ...h.notes.map((n) => el("li", { text: n[lang] }))) : null
    );
  }

  window.NexusConnectGuide = { render, SOP, HARNESSES };
})();
