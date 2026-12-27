# Nexus 客户端接入指南

打开 `/ui#connect`，默认进入「密钥与配置」，可查看授权模型和预演路由。也可以直接到「客户端目录」`/ui#connect?clients`，按工具名、别名、协议或维护状态筛选模板。点「返回目录」或按 Esc 可回到原位置。

目录有 **69 个模板、133 种协议组合**，含不同版本、桌面应用和 SDK。绿色勾标记[已用真实 CLI 验证的版本](#已验证的版本)。其余按文档和适配源码整理。

找不到客户端时，先确认它能否修改请求地址。支持自定义地址可参照 [Custom API](#custom)。通过其他 Agent 接入的应用请确认实际发起请求的进程。

1. 在「模型与后端」配置上游 API Key。在「路由」按需要设置稳定的公开别名。
2. 在「接入」为每个客户端签发独立密钥，限定允许的模型和后端。保存一次性明文，避免把密钥放进项目、链接或截图。
3. 在下表找到客户端，**只选一个协议**。替换示例值，合并到现有配置。重启或新开会话。
4. 发送一条短消息，在「接入验证」核对这次请求的时间、模型、协议、后端和状态。路由预演只读本地状态。验证命令和「试用」都会产生实际请求，可能计费。

| 示例值 | 应填内容 |
| --- | --- |
| `http://127.0.0.1:8086` | 客户端能访问的网关根地址。发布版默认 8086，源码运行默认 8080。远程使用受保护的 HTTPS 入口，保留模板里的路径后缀。 |
| `YOUR_NEXUS_KEY` | 当前命名密钥的明文。控制台默认复制占位符，刚签发时可选择带密钥复制。 |
| `team-chat` | 本文使用的示例别名。换成这把密钥获准调用的对话模型 ID。`nexus/` 等本地提供方前缀只在指定位置保留。 |

## 跟进级别与维护状态

**重点跟进**　[pkm-app](#pkm-app)、[Pi Coding Agent](#pi-coding-agent)、[OpenCode 2.x](#opencode)、[OpenClaw](#openclaw)、[Hermes Agent](#hermes-agent)、[Claude Code](#claude-code)、[Codex CLI](#codex)。优先保障 PKM 的策略对话、检索与重排。Pi 关注 Gemini 和 OpenAI，OpenCode 关注 OpenAI。常驻助手另见 [OpenClaw 备用路由](openclaw-integration-sop.md) 和 [Hermes 备用路由](hermes-integration-sop.md)。

**核对日期 2026-12-28**　按模板计数，同一产品的 CLI、桌面端和旧版可能分列。上游公告优先于仓库活跃度。公开提交只说明项目有变动，不能证明特定版本可接入 Nexus。接入限制、实测结果和维护状态分别标注。目录中的「维护变动与旧版」可集中查看下表中低活跃、迁移、旧版、停止维护及退役的 11 个模板。

| 维护状态 | 数量 | 跟进建议 | 涉及模板 |
| --- | ---: | --- | --- |
| 维护中 | 56 | 有近期开发或发布记录，按使用场景跟进。重点客户端包含在此数内。 | [查阅完整目录](#按客户端查找) |
| 低活跃 | 1 | 公开主分支超过半年未见新提交。保留已有配置，关注后续维护。 | [Aider](#aider) |
| 迁移中 | 5 | 官方正在调整产品或支持范围。先看受影响的版本和账号，再决定是否迁移。 | [Gemini CLI · gemini](#gemini-cli)、[TraeWork](#traework)、[JetBrains AI Assistant](#jetbrains-ai)、[Cursor · BYOK](#cursor)、[Cursor CLI · Grok](#cursor-cli) |
| 旧版兼容 | 3 | 仅用于旧版本。升级时切换到相应的新模板。 | [Cline CLI 2.x](#cline-cli-v2)、[OpenCode 1.x](#opencode-v1)、[Qwen Code 0.x](#qwen-code-v0) |
| 停止维护 | 1 | 上游明确停止主动维护。存量配置可查，新接入优先评估替代方案。 | [Continue](#continue) |
| 已退役 | 1 | 官方已经终止支持。仅保留历史配置供迁移核对。 | [Roo Code](#roo-code) |
| 通用模板 | 2 | 按实际使用的 SDK 版本或 HTTP 接口验证。 | [Custom API](#custom)、[Python SDK](#sdk) |

## 按客户端查找

2026 年 6 月 18 日起，Google 将个人免费、Google AI Pro 和 Ultra 的终端体验迁到 [Antigravity CLI](https://antigravity.google/docs/cli/gcli-migration)。新接入选 [agy](#agy)，已有 `gemini` 的 API Key 配置见[旧版与兼容](#gemini-cli)。[Google 的说明](https://developers.googleblog.com/an-important-update-transitioning-gemini-cli-to-antigravity-cli/)和[当前支持范围](https://github.com/google-gemini/gemini-cli#gemini-cli)列出了仍受支持的企业和付费 API Key 场景。Gemini CLI 不再针对 Gemini 4+ 调优。Nexus 继续提供 Gemini API 入口。

同一产品的 CLI、编辑器和桌面版可能读取不同配置。选择与安装版本一致的条目。带有「有条件」的模板请先检查账号、版本或网络要求。

| 分组 | 客户端 | 状态 | 可选入口 |
| --- | --- | --- | --- |
| 重点跟进 | [pkm-app](#pkm-app) | 维护中 | Chat |
| 重点跟进 | [Pi Coding Agent](#pi-coding-agent) | [维护中](https://github.com/earendil-works/pi/commit/295ba95efc37a1096fe9aea1f6ee518447968008) | Responses / Gemini / Chat / Messages |
| 重点跟进 | [OpenCode 2.x](#opencode) | [维护中](https://github.com/anomalyco/opencode/commit/24069cd333249f55fa7efa7165931ef2b442c5b6) | Responses / Chat / Messages |
| 重点跟进 | [OpenClaw](#openclaw) | [维护中](https://github.com/openclaw/openclaw/commit/8de820904cc0bcfd57ad7af03af65c7f37c3859b) | Responses / Chat / Messages / Gemini |
| 重点跟进 | [Hermes Agent](#hermes-agent) | [维护中](https://github.com/NousResearch/hermes-agent/commit/c625f0c1db684a89b6ef81fb411c4da608c90fa3) | Responses / Chat / Messages |
| 重点跟进 | [Claude Code](#claude-code) | [维护中](https://github.com/anthropics/claude-code/commit/ff48a07d3757af172f872b73df0d97143f0330d9) | Messages |
| 重点跟进 | [Codex CLI](#codex) | [维护中](https://github.com/openai/codex/commit/fbcfc5c19f3a8a77f6c282f4ef7a792c1849fc16) | Responses |
| 编程 Agent | [Antigravity CLI · agy](#agy) | [维护中](https://antigravity.google/docs/changelog/?tab=cli) | Gemini / Chat |
| 编程 Agent | [GitHub Copilot CLI](#copilot-cli) | [维护中](https://github.com/github/copilot-cli/commit/49a60cb4d6059c23a7b1d78e3a436dda4abc21b3) | Chat / Responses / Messages |
| 编程 Agent | [Qwen Code 1.x](#qwen-code) | [维护中](https://github.com/QwenLM/qwen-code/commit/48d044642e42b85a56e26fd31171e2a5aec5bfc0) | Chat |
| 编程 Agent | [Kimi Code CLI](#kimi-code) | [维护中](https://github.com/MoonshotAI/kimi-code/blob/main/docs/en/guides/migration.md) | Chat / Responses / Messages |
| 编程 Agent | [Step Code CLI](#stepcode) | [维护中](https://github.com/stepfun-ai/Step-Code/commit/ed1d6c0a8b6323ec6b0053acafe8b02e1b7e7239) | Chat / Responses / Messages |
| 编程 Agent | [Grok Build CLI](#grok-build) | [维护中](https://grok.com/product/build/changelog) | Chat / Responses / Messages |
| 编程 Agent | [MiniMax Code](#minimax-code) | [维护中](https://github.com/MiniMax-AI/minimax-code/commit/83d6ef829e74471eef2ab0adfac9fad361c71967) | Messages / Chat / Responses |
| 编程 Agent | [DeepSeek Harness](#deepseek-harness) | [维护中](https://github.com/deepseek-ai/deepseek-harness/commit/a27af8b2726eccfcbdbffc1c79b5100248bb81bc) | Chat / Responses / Messages |
| 编程 Agent | [Oh My Pi](#oh-my-pi) | [维护中](https://github.com/can1357/oh-my-pi/commit/c9e263f5a4e7705407a150f90c4920d83bfee572) | Chat / Responses / Messages |
| 编程 Agent | [Cline CLI 3.x](#cline-cli) | [维护中](https://github.com/cline/cline/blob/main/apps/cli/CHANGELOG.md) | Chat |
| 编程 Agent | [Factory Droid](#droid) | [维护中](https://docs.factory.com/changelog/release-notes) | Chat / Responses / Messages |
| 编程 Agent | [CodeBuddy CLI / IDE](#codebuddy) | [维护中](https://www.codebuddy.cn/docs/cli/release-notes/README) | Chat |
| 编程 Agent | [Qoder CLI / CN](#qoder) · 有条件 | [维护中](https://changelog.qoder.com/cli) | Chat / Responses / Messages |
| 编程 Agent | [Crush](#crush) | [维护中](https://github.com/charmbracelet/crush/commit/cac8b605bd0e145e713c32df7a4602197997d460) | Chat / Responses / Messages |
| 编程 Agent | [Mistral Vibe](#mistral-vibe) | [维护中](https://github.com/mistralai/mistral-vibe/commit/41cad90b80efbb33d2f6f6d23acca4cdef74d737) | Chat / Responses / Messages |
| 编程 Agent | [MiMo Code](#mimocode) | [维护中](https://github.com/XiaomiMiMo/MiMo-Code/commit/ab58b8649af506895906ec22740ef079f9f0d5bd) | Chat |
| 编程 Agent | [OpenHands](#openhands) | [维护中](https://github.com/OpenHands/OpenHands/commit/14d2b52a126625ca2c11dda0b296820d2cf5b231) | Chat |
| 编程 Agent | [DevEco Code](#deveco-code) | [维护中](https://www.npmjs.com/package/@deveco/deveco-code/v/0.3.1) | Chat |
| 桌面 Agent | [Antigravity App](#antigravity) · 有条件 | [维护中](https://antigravity.google/docs/changelog/) | Gemini / Chat |
| 桌面 Agent | [WorkBuddy / AI](#workbuddy) | [维护中](https://www.workbuddy.cn/docs/workbuddy/Changelog) | Chat |
| 桌面 Agent | [ZCode](#zcode) | [维护中](https://github.com/zai-org/ZCode/commit/82a618d43999f50b22115cfba5d602ec2c6b9e8b) | Chat / Responses / Messages |
| 桌面 Agent | [Codex App](#codex-app) | [维护中](https://learn.chatgpt.com/docs/changelog) | Responses |
| 桌面 Agent | [Claude Desktop · 3P](#claude-desktop) · 有条件 | [维护中](https://claude.com/changelog/desktop-3p-mcp-file-transfers) | Messages |
| 桌面 Agent | [GitHub Copilot App](#copilot-app) · 有条件 | [维护中](https://github.blog/changelog/2026-12-16-mcp-apps-in-ghcp-app-public-preview/) | Chat |
| 桌面 Agent | [Goose](#goose) | [维护中](https://github.com/aaif-goose/goose/commit/250d77def390b48065d22aa8841e1404361b69d8) | Chat |
| 桌面 Agent | [AionUi](#aionui) | [维护中](https://github.com/iOfficeAI/AionUi/commit/799b828eb24a9454607a4659a7ffd543b169077d) | Chat |
| 桌面 Agent | [Grok App · RongleCat](#grok-app) | [维护中](https://github.com/RongleCat/grok-app/commit/84f0ae2d3f23aa083d39d185ff1bc84e003c19cc) | Chat |
| 个人助手 | [nanobot](#nanobot) | [维护中](https://github.com/HKUDS/nanobot/commit/f772a61f34b8d2768b93b3ddb7a231f62a37174c) | Chat |
| 个人助手 | [QwenPaw / CoPaw](#qwenpaw) | [维护中](https://github.com/agentscope-ai/QwenPaw/commit/1810938888e16c0362632ad46ef8753db2788974) | Chat |
| 个人助手 | [AstrBot](#astrbot) | [维护中](https://github.com/AstrBotDevs/AstrBot/commit/5dff71a1ce8bd0d5e2d123a980422f32dcff4ebb) | Chat |
| 个人助手 | [Raycast AI](#raycast) | [维护中](https://www.raycast.com/changelog) | Chat |
| 编辑器 | [Copilot · JetBrains](#copilot-jetbrains) · 有条件 | [维护中](https://github.blog/changelog/2026-12-24-automations-cron-trigger-and-more-in-copilot-for-jetbrains/) | Chat |
| 编辑器 | [Zed](#zed) | [维护中](https://github.com/zed-industries/zed/commit/653d9b9fb1201edc55902db5996e190e260f720c) | Chat / Responses |
| 编辑器 | [VS Code Chat](#vscode) | [维护中](https://github.com/microsoft/vscode/commit/cf7f2fc413db5784bb4b103ada8fa7b27cc3fbfb) | Chat / Responses / Messages |
| 编辑器 | [Cline · VS Code](#cline) | [维护中](https://github.com/cline/cline/commit/9989d14323e87ca176c90916100e9437751b9129) | Chat |
| 编辑器 | [TRAE IDE](#trae) · 有条件 | [维护中](https://docs.trae.cn/ide_changelog) | Chat / Messages |
| 编辑器 | [Kilo Code](#kilo-code) | [维护中](https://github.com/Kilo-Org/kilocode/commit/1575c80acf89f052225a94141997b8ad03d991c0) | Chat / Responses / Messages |
| 编辑器 | [Zoo Code](#zoo-code) | [维护中](https://github.com/Zoo-Code-Org/Zoo-Code/commit/c963c474c34789ef8b4b7ac895ced1413d4d5a20) | Chat |
| 通过其他 Agent 接入 | [OpenChamber](#openchamber) | [维护中](https://github.com/openchamber/openchamber/commit/39b3bfa64cb8a92a48186c26ebb1e2e6e6b72bd7) | Chat / Responses / Messages |
| 通过其他 Agent 接入 | [JetBrains Air](#jetbrains-air) | [维护中](https://www.jetbrains.com/help/air/air-in-ides-overview.html) | Chat / Responses / Messages |
| 通过其他 Agent 接入 | [Kiro Crew](#kiro-crew) | [维护中](https://github.com/kirodotdev/KiroCrew/commit/8886210df0a4fc504f8dbe16b21aa216ad98293b) | Chat / Responses / Messages |
| 通过其他 Agent 接入 | [T3 Code](#t3-code) | [维护中](https://github.com/pingdotgg/t3code/commit/c2d370b4573907da8ab8be464a534bc248e15cf9) | Messages |
| 应用与 SDK | [Dify](#dify) | [维护中](https://github.com/langgenius/dify/commit/a31860de73d52846e7837e732551d15a048bd5c7) | Chat / Responses |
| 应用与 SDK | [Magpie](#magpie) | [维护中](https://github.com/yetone/magpie/commit/e004e9cb47af3602f4cc5a61962a393b86552b27) | Chat / Responses / Messages / Gemini |
| 应用与 SDK | [CC Switch](#cc-switch) | [维护中](https://github.com/farion1231/cc-switch/commit/4a826e11550e9b7a3341d9f7e116bad205d5f534) | Messages / Responses / Gemini / Chat |
| 应用与 SDK | [Cherry Studio](#cherry-studio) | [维护中](https://github.com/CherryHQ/cherry-studio/commit/5861017d764bf473976c261b678cf58ef8764dbd) | Chat |
| 应用与 SDK | [Chatbox](#chatbox) | [维护中](https://github.com/chatboxai/chatbox/commit/1786dacffc7b6fee002c8616e4f293bebecfb5f2) | Chat |
| 应用与 SDK | [Open WebUI](#open-webui) | [维护中](https://github.com/open-webui/open-webui/commit/8f8ff29b4c6e869049ccc915b2d73ab5ff3f03d4) | Chat |
| 应用与 SDK | [Custom API](#custom) | 通用模板 | Chat / Responses / Messages / Gemini |
| 应用与 SDK | [Python SDK](#sdk) | 通用模板 | Chat / Responses / Messages / Gemini |
| 应用与 SDK | [LangChain](#langchain) | [维护中](https://github.com/langchain-ai/langchain/commit/adbc3bf6c97ff3c49840b1c7a2f23cf588962f38) | Chat |
| 维护变动与旧版 | [Roo Code](#roo-code) | [已退役](https://github.com/RooCodeInc/Roo-Code-Docs/blob/main/docs/sunset.md) | Chat |
| 维护变动与旧版 | [Continue](#continue) | [停止维护](https://github.com/continuedev/continue#what-is-continue) | Chat |
| 维护变动与旧版 | [Gemini CLI · gemini](#gemini-cli) | [迁移中](https://github.com/google-gemini/gemini-cli#gemini-cli) | Gemini |
| 维护变动与旧版 | [TraeWork](#traework) · 有条件 | [迁移中](https://docs.trae.cn/ide_traework-to-traecode-data-migration) | Chat / Messages |
| 维护变动与旧版 | [JetBrains AI Assistant](#jetbrains-ai) | [迁移中](https://www.jetbrains.com/help/air/air-in-ides-overview.html) | Chat |
| 维护变动与旧版 | [Cursor · BYOK](#cursor) · 有条件 | [迁移中](https://grok.com/news/cursor-is-now-grok-build) | Chat |
| 维护变动与旧版 | [Cursor CLI · Grok](#cursor-cli) · 有条件 | [迁移中](https://grok.com/news/cursor-is-now-grok-build) | Chat / Responses / Messages |
| 维护变动与旧版 | [Aider](#aider) | [低活跃](https://github.com/Aider-AI/aider/commits/main/) | Chat |
| 维护变动与旧版 | [Cline CLI 2.x](#cline-cli-v2) | [旧版兼容](https://github.com/cline/cline/blob/main/apps/cli/CHANGELOG.md) | Chat |
| 维护变动与旧版 | [OpenCode 1.x](#opencode-v1) | [旧版兼容](https://opencode.ai/docs/providers/) | Chat |
| 维护变动与旧版 | [Qwen Code 0.x](#qwen-code-v0) | [旧版兼容](https://qwenlm.github.io/qwen-code-docs/en/users/configuration/model-providers/) | Chat |

### 有接入限制的工具

**Windsurf / Devin Desktop**　Windsurf 已更名为 Devin Desktop。如果当前版本只提供厂商模型列表，未开放自定义请求地址，就无法直接接入 Nexus。 [参考 ↗](https://devin.ai/download)

**Kiro IDE / Kiro CLI**　Kiro 自身的登录密钥与模型网关密钥用途不同。使用 Kiro Crew 时，可在它调用的 OpenCode 中配置 Nexus。 [参考 ↗](https://kiro.dev/docs/getting-started/authentication/)

### 已验证的版本

2026-12-27 通过 Nexus 和真实上游验证了下列组合。每次在临时目录中生成随机内容，由客户端执行读文件工具。核对下一轮请求含有工具结果，流式回复正常结束，客户端最终答案包含所读内容。

| 客户端 | 版本 | 客户端协议 | 实测上游模型 |
| --- | --- | --- | --- |
| Claude Code | 2.1.353 | Messages | `deepseek-flash`、`gemini-4-hydrogen` |
| Codex CLI | 0.180.0 | Responses | `deepseek-flash`、`gemini-4-hydrogen` |
| OpenCode 2.x | 2.6.7 | Responses | `gpt-6.2-sol`、`gemini-4-hydrogen` |
| OpenCode 2.x | 2.6.7 | Chat | `deepseek-flash`、`gemini-4-hydrogen` |
| OpenCode 2.x | 2.6.7 | Messages | `deepseek-flash` |
| Pi Coding Agent | 1.11.0 | Responses | `gpt-6.2-sol`、`gemini-4-hydrogen` |
| Pi Coding Agent | 1.11.0 | Gemini | `gemini-4-hydrogen` |
| Pi Coding Agent | 1.11.0 | Chat | `deepseek-flash` |
| Pi Coding Agent | 1.11.0 | Messages | `deepseek-flash` |

以上结果适用于表中版本和模型。需要复测某个模型时，在「试用」中选择一个对话模型和函数工具，填写调用指令，点击「测四种协议」。快测逐个发送同一输入，最多四次请求，检查模型返回的工具名和参数。实际工具执行与结果回传还需由客户端验证。

### 模拟上游验证

2026-12-27 使用临时 Nexus 和模拟上游，以下实际客户端均成功发出请求并收到回复。其余选项按配置文档或适配源码整理。模型能否使用工具、图片和多轮上下文，还需结合实际后端验证。

| 客户端 | 版本 | 已验证的入口 |
| --- | --- | --- |
| Claude Code | 2.1.353 | Messages |
| Codex CLI | 0.180.0 | Responses |
| Antigravity CLI · agy | 1.6.1 | Gemini、Chat |
| OpenCode 2.x | 2.6.7 | Chat、Responses、Messages |
| Pi Coding Agent | 1.11.0 | Chat、Responses、Messages、Gemini |
| Cline CLI 2.x | 2.11.0 | Chat |
| Gemini CLI · gemini | 0.49.0 | Gemini |

这 13 种组合均用普通别名和带斜杠的别名通过验证。四种协议的 Python SDK 另做了两轮工具调用测试，模拟上游校验了参数与结果关联。

OpenCode 2.6.7 的 ACP 服务也实测了 Chat、Responses 和 Messages。使用它的 Air、Kiro Crew 和 OpenChamber 仍需在各自应用中确认环境变量和模型选择。

## 入口与验证

| 客户端协议 | 常见 Base URL | POST 路径 | 认证头 |
| --- | --- | --- | --- |
| OpenAI Chat Completions | `http://127.0.0.1:8086/v1` | `/v1/chat/completions` | `Authorization: Bearer` |
| OpenAI Responses | `http://127.0.0.1:8086/v1` | `/v1/responses` | `Authorization: Bearer` |
| Anthropic Messages | `http://127.0.0.1:8086/anthropic` | `/anthropic/v1/messages` | `x-api-key` |
| Gemini API | `http://127.0.0.1:8086` | `/v1beta/models/{model}:generateContent` | `x-goog-api-key` |

以客户端模板为准。OpenCode 2.x 的 Messages 适配器只追加 `/messages`。Pi 的 Gemini 适配器需要自带 `/v1beta`。Antigravity 的网关地址只填根地址。VS Code 自定义端点填写完整请求 URL。

Messages 也接受 Bearer 和 `/v1/messages`。Gemini 流式操作是 `:streamGenerateContent`。`count_tokens` 可能使用估算值。`/v1/responses/compact` 只支持 OpenAI 后端。向量和重排使用各自的模型与权限。

先用客户端的命名密钥查看可见模型。列表也可能包含向量等非对话模型。

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
curl -sS 'http://127.0.0.1:8086/v1/models' -H "Authorization: Bearer $NEXUS_API_KEY"
```

<details><summary>curl · OpenAI Chat Completions</summary>

```bash
curl -sS -i 'http://127.0.0.1:8086/v1/chat/completions' \
  -H 'Content-Type: application/json' \
  -H 'Authorization: Bearer YOUR_NEXUS_KEY' \
  --data '{"model":"team-chat","messages":[{"role":"user","content":"Reply OK"}]}'
```

</details>

<details><summary>curl · OpenAI Responses</summary>

```bash
curl -sS -i 'http://127.0.0.1:8086/v1/responses' \
  -H 'Content-Type: application/json' \
  -H 'Authorization: Bearer YOUR_NEXUS_KEY' \
  --data '{"model":"team-chat","input":"Reply OK"}'
```

</details>

<details><summary>curl · Anthropic Messages</summary>

```bash
curl -sS -i 'http://127.0.0.1:8086/anthropic/v1/messages' \
  -H 'Content-Type: application/json' \
  -H 'x-api-key: YOUR_NEXUS_KEY' \
  -H 'anthropic-version: 2023-06-01' \
  --data '{"model":"team-chat","max_tokens":512,"messages":[{"role":"user","content":"Reply OK"}]}'
```

</details>

<details><summary>curl · Gemini API</summary>

```bash
curl -sS -i 'http://127.0.0.1:8086/v1beta/models/team-chat:generateContent' \
  -H 'Content-Type: application/json' \
  -H 'x-goog-api-key: YOUR_NEXUS_KEY' \
  --data '{"contents":[{"role":"user","parts":[{"text":"Reply OK"}]}]}'
```

</details>

### 请求和预演不一致时

- **401 或没有记录**　检查客户端是否读到了密钥、实例地址和预期配置文件。浏览器、容器、后台服务和本地终端各自有独立的运行环境。
- **403 或无候选**　核对密钥是否停用、模型与后端权限、路由绑定和协议。完整聊天目录权限只影响专用文本对话入口。普通 Agent 接口按原权限执行。
- **404**　检查路径是否重复了 `/v1` 或 `/v1beta`，以及客户端是否自动加了提供方名称。确认模型在当前网关上存在。
- **429**　检查密钥上限、上游余额和冷却状态。其他上游错误请查看请求详情中的每次尝试。
- **上游目录未列出预演入口**　部分服务只公布少数协议。先检查后端地址和配置，再按需在「试用」实测。目录声明不自动覆盖路由。
- **文本正常但工具失败**　预演只推算第一个候选及其备选。历史工具测试只适用于对应后端、模型和入口。按需在「试用」验证流式工具调用、图像、推理和结构化输出。

## 编程 Agent

<a id="claude-code"></a>

### Claude Code

**维护中**　官方在 2026-12-24 更新了版本记录。 [状态依据 ↗](https://github.com/anthropics/claude-code/commit/ff48a07d3757af172f872b73df0d97143f0330d9)

把 env 合并到用户设置。主模型、子代理和各档模型先共用一个允许的别名，需要时再分别指定。 [配置参考 ↗](https://code.claude.com/docs/en/llm-gateway-connect)

<details><summary>Messages · Base URL http://127.0.0.1:8086/anthropic</summary>

**~/.claude/settings.json**

```json
{
  "env": {
    "ANTHROPIC_BASE_URL": "http://127.0.0.1:8086/anthropic",
    "ANTHROPIC_AUTH_TOKEN": "YOUR_NEXUS_KEY",
    "ANTHROPIC_MODEL": "team-chat",
    "ANTHROPIC_DEFAULT_OPUS_MODEL": "team-chat",
    "ANTHROPIC_DEFAULT_SONNET_MODEL": "team-chat",
    "ANTHROPIC_DEFAULT_HAIKU_MODEL": "team-chat",
    "CLAUDE_CODE_SUBAGENT_MODEL": "team-chat"
  }
}
```

**验证**

```bash
claude -p "Reply OK"
```

</details>

Claude Code 用 Bearer。检查终端里冲突的 ANTHROPIC_API_KEY 和旧网关地址。count_tokens 可能返回估算值。

<a id="codex"></a>

### Codex CLI

**维护中**　openai/codex 在 2026-12-27 有公开提交。 [状态依据 ↗](https://github.com/openai/codex/commit/fbcfc5c19f3a8a77f6c282f4ef7a792c1849fc16)

Codex CLI 0.134+ 可用独立的 nexus 配置。只在启动 Codex 的终端设置密钥，用 --profile nexus 启用，原有默认配置保持不变。 [配置参考 ↗](https://learn.chatgpt.com/docs/config-file/config-advanced)

<details><summary>Responses · Base URL http://127.0.0.1:8086/v1</summary>

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**~/.codex/nexus.config.toml**

```toml
model = "team-chat"
model_provider = "nexus"

[model_providers.nexus]
name = "Nexus"
base_url = "http://127.0.0.1:8086/v1"
env_key = "NEXUS_API_KEY"
wire_api = "responses"
```

**验证**

```bash
codex exec --profile nexus "Reply OK"
```

</details>

在可信项目目录里运行。需要全局默认时，将同一配置合并到 ~/.codex/config.toml，顶层键应放在第一个表之前。服务端 /responses/compact 仅支持 OpenAI 后端。

<a id="agy"></a>

### Antigravity CLI · agy

**维护中**　官方更新日志覆盖 Antigravity CLI，个人用户优先看 agy。 [状态依据 ↗](https://antigravity.google/docs/changelog/?tab=cli)

新接入优先使用 agy 的网关模式。在专用终端设置变量，地址只填根地址。以下命令使用独立进程，避免沿用已有服务的配置。 [配置参考 ↗](https://docs.cloud.google.com/gemini/enterprise/docs/ai-developer-tools/connect-enterprise-gateway)

<details><summary>Gemini · Base URL http://127.0.0.1:8086</summary>

**Shell**

```bash
export AGY_LLM_GATEWAY_URL='http://127.0.0.1:8086'
export AGY_LLM_GATEWAY_API_KEY='YOUR_NEXUS_KEY'
export AGY_LLM_GATEWAY_WIRE_PROTOCOL='genai'
export AGY_LLM_GATEWAY_MODELS='team-chat'
```

**验证**

```bash
agy --no-server --model 'team-chat' --print "Reply OK"
```

</details>

<details><summary>Chat · Base URL http://127.0.0.1:8086</summary>

**Shell**

```bash
export AGY_LLM_GATEWAY_URL='http://127.0.0.1:8086'
export AGY_LLM_GATEWAY_API_KEY='YOUR_NEXUS_KEY'
export AGY_LLM_GATEWAY_WIRE_PROTOCOL='openai'
export AGY_LLM_GATEWAY_MODELS='team-chat'
```

**验证**

```bash
agy --no-server --model 'team-chat' --print "Reply OK"
```

</details>

远程地址要用 HTTPS。管理策略优先。关闭专用终端即可结束这组环境变量的作用，日常 settings.json 无需改动。

<a id="opencode"></a>

### OpenCode 2.x

**维护中**　anomalyco/opencode 在 2026-12-27 有公开提交。 [状态依据 ↗](https://github.com/anomalyco/opencode/commit/24069cd333249f55fa7efa7165931ef2b442c5b6)

OpenAI 模型优先选 Responses。把条目合并进 providers，在 /models 选择 Nexus 模型。已有 OpenCode 1.x 请选旧版模板。 [配置参考 ↗](https://opencode.ai/docs/providers/)

<details><summary>Responses · Base URL http://127.0.0.1:8086/v1</summary>

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**~/.config/opencode/opencode.json**

```json
{
  "$schema": "https://opencode.ai/config.json",
  "providers": {
    "nexus-responses": {
      "name": "Nexus",
      "env": [
        "NEXUS_API_KEY"
      ],
      "package": "@opencode/ai/providers/openai-compatible/responses",
      "settings": {
        "baseURL": "http://127.0.0.1:8086/v1"
      },
      "models": {
        "team-chat": {
          "name": "team-chat"
        }
      }
    }
  }
}
```

**验证**

```bash
opencode run --standalone --model 'nexus-responses/team-chat' 'Reply OK'
```

</details>

<details><summary>Chat · Base URL http://127.0.0.1:8086/v1</summary>

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**~/.config/opencode/opencode.json**

```json
{
  "$schema": "https://opencode.ai/config.json",
  "providers": {
    "nexus": {
      "name": "Nexus",
      "env": [
        "NEXUS_API_KEY"
      ],
      "package": "@opencode/ai/providers/openai-compatible",
      "settings": {
        "baseURL": "http://127.0.0.1:8086/v1"
      },
      "models": {
        "team-chat": {
          "name": "team-chat"
        }
      }
    }
  }
}
```

**验证**

```bash
opencode run --standalone --model 'nexus/team-chat' 'Reply OK'
```

</details>

<details><summary>Messages · Base URL http://127.0.0.1:8086/anthropic/v1</summary>

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**~/.config/opencode/opencode.json**

```json
{
  "$schema": "https://opencode.ai/config.json",
  "providers": {
    "nexus-anthropic": {
      "name": "Nexus",
      "env": [
        "NEXUS_API_KEY"
      ],
      "package": "@opencode/ai/providers/anthropic-compatible",
      "settings": {
        "baseURL": "http://127.0.0.1:8086/anthropic/v1"
      },
      "models": {
        "team-chat": {
          "name": "team-chat"
        }
      }
    }
  }
}
```

**验证**

```bash
opencode run --standalone --model 'nexus-anthropic/team-chat' 'Reply OK'
```

Messages 适配器只追加 /messages，配置里保留 /anthropic/v1。

</details>

<a id="copilot-cli"></a>

### GitHub Copilot CLI

**维护中**　github/copilot-cli 在 2026-12-18 有公开提交。 [状态依据 ↗](https://github.com/github/copilot-cli/commit/49a60cb4d6059c23a7b1d78e3a436dda4abc21b3)

分别合并 providers 和 models 两个数组。下方命令在 macOS 或 Linux 环境里读取密钥，模型需显式声明。 [配置参考 ↗](https://docs.github.com/en/copilot/reference/copilot-cli-reference/cli-config-dir-reference)

<details><summary>Chat · Base URL http://127.0.0.1:8086/v1</summary>

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**~/.copilot/providers.json**

```json
{
  "providers": [
    {
      "name": "nexus",
      "baseUrl": "http://127.0.0.1:8086/v1",
      "apiKeyCommand": "printenv NEXUS_API_KEY",
      "type": "openai",
      "wireApi": "completions"
    }
  ],
  "models": [
    {
      "id": "team-chat",
      "provider": "nexus",
      "name": "team-chat"
    }
  ]
}
```

**验证**

```bash
copilot --model 'nexus/team-chat' -p "Reply OK"
```

</details>

<details><summary>Responses · Base URL http://127.0.0.1:8086/v1</summary>

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**~/.copilot/providers.json**

```json
{
  "providers": [
    {
      "name": "nexus-responses",
      "baseUrl": "http://127.0.0.1:8086/v1",
      "apiKeyCommand": "printenv NEXUS_API_KEY",
      "type": "openai",
      "wireApi": "responses"
    }
  ],
  "models": [
    {
      "id": "team-chat",
      "provider": "nexus-responses",
      "name": "team-chat"
    }
  ]
}
```

**验证**

```bash
copilot --model 'nexus-responses/team-chat' -p "Reply OK"
```

</details>

<details><summary>Messages · Base URL http://127.0.0.1:8086/anthropic</summary>

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**~/.copilot/providers.json**

```json
{
  "providers": [
    {
      "name": "nexus-anthropic",
      "baseUrl": "http://127.0.0.1:8086/anthropic",
      "apiKeyCommand": "printenv NEXUS_API_KEY",
      "type": "anthropic"
    }
  ],
  "models": [
    {
      "id": "team-chat",
      "provider": "nexus-anthropic",
      "name": "team-chat"
    }
  ]
}
```

**验证**

```bash
copilot --model 'nexus-anthropic/team-chat' -p "Reply OK"
```

</details>

<a id="pi-coding-agent"></a>

### Pi Coding Agent

**维护中**　earendil-works/pi 在 2026-12-26 有公开提交。 [状态依据 ↗](https://github.com/earendil-works/pi/commit/295ba95efc37a1096fe9aea1f6ee518447968008)

同时使用 OpenAI 和 Gemini 时，分别生成 Responses 和 Gemini 模板，将两个条目合并到同一个 providers 对象。重启 Pi 后用 /model 切换。指定 PI_CODING_AGENT_DIR 时使用该目录的 models.json。 [配置参考 ↗](https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/models-configuration.md)

<details><summary>Responses · Base URL http://127.0.0.1:8086/v1</summary>

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**~/.pi/agent/models.json**

```json
{
  "$schema": "https://pi.dev/schemas/models.schema.json",
  "providers": {
    "nexus-responses": {
      "baseUrl": "http://127.0.0.1:8086/v1",
      "api": "openai-responses",
      "apiKey": "$NEXUS_API_KEY",
      "models": [
        {
          "id": "team-chat",
          "name": "team-chat"
        }
      ]
    }
  }
}
```

**验证**

```bash
pi --model 'nexus-responses/team-chat' --print "Reply OK"
```

</details>

<details><summary>Gemini · Base URL http://127.0.0.1:8086/v1beta</summary>

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**~/.pi/agent/models.json**

```json
{
  "$schema": "https://pi.dev/schemas/models.schema.json",
  "providers": {
    "nexus-gemini": {
      "baseUrl": "http://127.0.0.1:8086/v1beta",
      "api": "google-generative-ai",
      "apiKey": "$NEXUS_API_KEY",
      "models": [
        {
          "id": "team-chat",
          "name": "team-chat"
        }
      ]
    }
  }
}
```

**验证**

```bash
pi --model 'nexus-gemini/team-chat' --print "Reply OK"
```

</details>

<details><summary>Chat · Base URL http://127.0.0.1:8086/v1</summary>

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**~/.pi/agent/models.json**

```json
{
  "$schema": "https://pi.dev/schemas/models.schema.json",
  "providers": {
    "nexus": {
      "baseUrl": "http://127.0.0.1:8086/v1",
      "api": "openai-completions",
      "apiKey": "$NEXUS_API_KEY",
      "models": [
        {
          "id": "team-chat",
          "name": "team-chat"
        }
      ]
    }
  }
}
```

**验证**

```bash
pi --model 'nexus/team-chat' --print "Reply OK"
```

</details>

<details><summary>Messages · Base URL http://127.0.0.1:8086/anthropic</summary>

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**~/.pi/agent/models.json**

```json
{
  "$schema": "https://pi.dev/schemas/models.schema.json",
  "providers": {
    "nexus-anthropic": {
      "baseUrl": "http://127.0.0.1:8086/anthropic",
      "api": "anthropic-messages",
      "apiKey": "$NEXUS_API_KEY",
      "models": [
        {
          "id": "team-chat",
          "name": "team-chat"
        }
      ]
    }
  }
}
```

**验证**

```bash
pi --model 'nexus-anthropic/team-chat' --print "Reply OK"
```

</details>

$NEXUS_API_KEY 是 Pi 读取环境变量的写法。若模型不在轮换列表，检查 settings.json 的 enabledModels。

<a id="qwen-code"></a>

### Qwen Code 1.x

**维护中**　QwenLM/qwen-code 在 2026-12-27 有公开提交。 [状态依据 ↗](https://github.com/QwenLM/qwen-code/commit/48d044642e42b85a56e26fd31171e2a5aec5bfc0)

适用于使用 providers 的 1.x 版本。把密钥写在用户设置中，模型列表里用裸 ID，启动模型加 nexus/ 前缀。使用 modelProviders 的版本请选 0.x。 [配置参考 ↗](https://github.com/yetone/magpie/blob/78e6cd318f2bd1eca4d45713e154dbd623a5a678/internal/agent/qwen.go)

<details><summary>Chat · Base URL http://127.0.0.1:8086/v1</summary>

**~/.qwen/settings.json**

```json
{
  "providers": {
    "nexus": {
      "baseUrl": "http://127.0.0.1:8086/v1",
      "apiKey": "YOUR_NEXUS_KEY",
      "model": "team-chat",
      "models": [
        {
          "model": "team-chat",
          "displayName": "team-chat"
        }
      ]
    }
  },
  "model": {
    "name": "nexus/team-chat"
  },
  "security": {
    "auth": {
      "selectedType": "openai"
    }
  }
}
```

**验证**

```bash
qwen -p "Reply OK"
```

</details>

<a id="kimi-code"></a>

### Kimi Code CLI

**维护中**　当前 Node.js 版 Kimi Code 仍在更新。已归档的是旧 Python 版 kimi-cli。 [状态依据 ↗](https://github.com/MoonshotAI/kimi-code/blob/main/docs/en/guides/migration.md)

向现有配置追加提供方和模型表，用 /model 选择新别名。旧版可能读取 ~/.kimi/config.toml。 [配置参考 ↗](https://moonshotai.github.io/kimi-code/en/configuration/providers)

示例窗口 8192 用于演示。请根据实际可用的上下文和输出限制调整。

<details><summary>Chat · Base URL http://127.0.0.1:8086/v1</summary>

**~/.kimi-code/config.toml**

```toml
[providers.nexus]
type = "openai"
base_url = "http://127.0.0.1:8086/v1"
api_key = "YOUR_NEXUS_KEY"

[models."nexus/team-chat"]
provider = "nexus"
model = "team-chat"
max_context_size = 8192
```

</details>

<details><summary>Responses · Base URL http://127.0.0.1:8086/v1</summary>

**~/.kimi-code/config.toml**

```toml
[providers.nexus-responses]
type = "openai_responses"
base_url = "http://127.0.0.1:8086/v1"
api_key = "YOUR_NEXUS_KEY"

[models."nexus-responses/team-chat"]
provider = "nexus-responses"
model = "team-chat"
max_context_size = 8192
```

</details>

<details><summary>Messages · Base URL http://127.0.0.1:8086/anthropic</summary>

**~/.kimi-code/config.toml**

```toml
[providers.nexus-anthropic]
type = "anthropic"
base_url = "http://127.0.0.1:8086/anthropic"
api_key = "YOUR_NEXUS_KEY"

[models."nexus-anthropic/team-chat"]
provider = "nexus-anthropic"
model = "team-chat"
max_context_size = 8192
```

</details>

在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。

<a id="stepcode"></a>

### Step Code CLI

**维护中**　stepfun-ai/Step-Code 在 2026-12-22 有公开提交。 [状态依据 ↗](https://github.com/stepfun-ai/Step-Code/commit/ed1d6c0a8b6323ec6b0053acafe8b02e1b7e7239)

在 Step Code 配置根目录下合并 providers。先用命令指定提供方和模型，保留原有默认值。 [配置参考 ↗](https://github.com/farion1231/cc-switch/blob/26cc203eb4d62653b9d20ced1c90cf8864008b1b/docs/step-code-integration-zh.md)

<details><summary>Chat · Base URL http://127.0.0.1:8086/v1</summary>

**~/.stepcode/models.json**

```json
{
  "providers": {
    "nexus": {
      "baseUrl": "http://127.0.0.1:8086/v1",
      "api": "openai-completions",
      "apiKey": "YOUR_NEXUS_KEY",
      "models": [
        {
          "id": "team-chat",
          "name": "team-chat"
        }
      ]
    }
  }
}
```

**验证**

```bash
step --provider 'nexus' --model 'team-chat' --print "Reply OK"
```

</details>

<details><summary>Responses · Base URL http://127.0.0.1:8086/v1</summary>

**~/.stepcode/models.json**

```json
{
  "providers": {
    "nexus-responses": {
      "baseUrl": "http://127.0.0.1:8086/v1",
      "api": "openai-responses",
      "apiKey": "YOUR_NEXUS_KEY",
      "models": [
        {
          "id": "team-chat",
          "name": "team-chat"
        }
      ]
    }
  }
}
```

**验证**

```bash
step --provider 'nexus-responses' --model 'team-chat' --print "Reply OK"
```

</details>

<details><summary>Messages · Base URL http://127.0.0.1:8086/anthropic</summary>

**~/.stepcode/models.json**

```json
{
  "providers": {
    "nexus-anthropic": {
      "baseUrl": "http://127.0.0.1:8086/anthropic",
      "api": "anthropic-messages",
      "apiKey": "YOUR_NEXUS_KEY",
      "models": [
        {
          "id": "team-chat",
          "name": "team-chat"
        }
      ]
    }
  }
}
```

**验证**

```bash
step --provider 'nexus-anthropic' --model 'team-chat' --print "Reply OK"
```

</details>

step 是内置提供方的保留名。选用与内置模型不重名的别名。若列表缺项，检查 config.toml 的 enabledModels。

<a id="grok-build"></a>

### Grok Build CLI

**维护中**　2026 年 12 月仍有发布。Cursor CLI 用户先确认是否已使用 Grok Build 引擎。 [状态依据 ↗](https://grok.com/product/build/changelog)

在启动 grok 的终端设置密钥，向 GROK_HOME 中的配置追加模型表。新会话用 /model 选中对应项，保留已有的默认模型。 [配置参考 ↗](https://docs.grok.com/build/settings/reference)

示例窗口 8192 用于演示。请根据实际可用的上下文和输出限制调整。

<details><summary>Chat · Base URL http://127.0.0.1:8086/v1</summary>

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**~/.grok/config.toml**

```toml
[model."nexus/team-chat"]
model = "team-chat"
name = "Nexus · team-chat"
base_url = "http://127.0.0.1:8086/v1"
env_key = "NEXUS_API_KEY"
api_backend = "chat_completions"
context_window = 8192
```

</details>

<details><summary>Responses · Base URL http://127.0.0.1:8086/v1</summary>

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**~/.grok/config.toml**

```toml
[model."nexus-responses/team-chat"]
model = "team-chat"
name = "Nexus · team-chat"
base_url = "http://127.0.0.1:8086/v1"
env_key = "NEXUS_API_KEY"
api_backend = "responses"
context_window = 8192
```

</details>

<details><summary>Messages · Base URL http://127.0.0.1:8086/anthropic/v1</summary>

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**~/.grok/config.toml**

```toml
[model."nexus-anthropic/team-chat"]
model = "team-chat"
name = "Nexus · team-chat"
base_url = "http://127.0.0.1:8086/anthropic/v1"
env_key = "NEXUS_API_KEY"
api_backend = "messages"
context_window = 8192
```

Grok 只追加 /messages，保留 /anthropic/v1。

</details>

在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。

<a id="minimax-code"></a>

### MiniMax Code

**维护中**　MiniMax-AI/minimax-code 在 2026-12-18 有公开提交。 [状态依据 ↗](https://github.com/MiniMax-AI/minimax-code/commit/83d6ef829e74471eef2ab0adfac9fad361c71967)

CLI 和桌面端共用数据目录。将条目合并进 custom_provider，重启 mcode 或应用，在 /model 选择对应模型。设置了 MINIMAX_DATA_DIR 时以该目录为准。 [配置参考 ↗](https://github.com/yetone/magpie/blob/78e6cd318f2bd1eca4d45713e154dbd623a5a678/internal/agent/minimax.go)

<details><summary>Messages · Base URL http://127.0.0.1:8086/anthropic</summary>

**~/.minimax/config.yaml**

```yaml
custom_provider:
  nexus-anthropic:
    name: Nexus
    kind: custom
    enabled: true
    api: anthropic-messages
    options:
      baseURL: "http://127.0.0.1:8086/anthropic"
      apiKey: "YOUR_NEXUS_KEY"
      authMode: api-key
    models:
      "team-chat":
        name: "team-chat"
```

</details>

<details><summary>Chat · Base URL http://127.0.0.1:8086/v1</summary>

**~/.minimax/config.yaml**

```yaml
custom_provider:
  nexus:
    name: Nexus
    kind: custom
    enabled: true
    api: openai-completions
    options:
      baseURL: "http://127.0.0.1:8086/v1"
      apiKey: "YOUR_NEXUS_KEY"
      authMode: api-key
    models:
      "team-chat":
        name: "team-chat"
```

</details>

<details><summary>Responses · Base URL http://127.0.0.1:8086/v1</summary>

**~/.minimax/config.yaml**

```yaml
custom_provider:
  nexus-responses:
    name: Nexus
    kind: custom
    enabled: true
    api: openai-responses
    options:
      baseURL: "http://127.0.0.1:8086/v1"
      apiKey: "YOUR_NEXUS_KEY"
      authMode: api-key
    models:
      "team-chat":
        name: "team-chat"
```

</details>

模型选择器使用 custom_provider:提供方/模型。子代理要求整个引用只有一个斜杠，请在 Nexus 中配置不含斜杠的公开别名。

在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。

<a id="deepseek-harness"></a>

### DeepSeek Harness

**维护中**　deepseek-ai/deepseek-harness 在 2026-12-26 有公开提交。 [状态依据 ↗](https://github.com/deepseek-ai/deepseek-harness/commit/a27af8b2726eccfcbdbffc1c79b5100248bb81bc)

在 dsh 的 Settings → Models 中添加 Custom model API，或按下例配置 dsh web。先设置环境变量，再将提供方并入当前 profile 的 llm-pi-ai 配置。 [配置参考 ↗](https://github.com/deepseek-ai/deepseek-harness/blob/master/docs/user/guide/providers.md)

<details><summary>Chat · Base URL http://127.0.0.1:8086/v1</summary>

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**~/.dsh/profiles/web/cordis.patch.yml**

```yaml
- id: llm-pi-ai
  config:
    providers:
      nexus:
        apiKeyEnv: NEXUS_API_KEY
        api: openai-completions
        baseURL: "http://127.0.0.1:8086/v1"
        models:
          - id: "team-chat"
```

</details>

<details><summary>Responses · Base URL http://127.0.0.1:8086/v1</summary>

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**~/.dsh/profiles/web/cordis.patch.yml**

```yaml
- id: llm-pi-ai
  config:
    providers:
      nexus-responses:
        apiKeyEnv: NEXUS_API_KEY
        api: openai-responses
        baseURL: "http://127.0.0.1:8086/v1"
        models:
          - id: "team-chat"
```

</details>

<details><summary>Messages · Base URL http://127.0.0.1:8086/anthropic</summary>

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**~/.dsh/profiles/web/cordis.patch.yml**

```yaml
- id: llm-pi-ai
  config:
    providers:
      nexus-anthropic:
        apiKeyEnv: NEXUS_API_KEY
        api: anthropic-messages
        baseURL: "http://127.0.0.1:8086/anthropic"
        models:
          - id: "team-chat"
```

</details>

按 DSH_HOME 和实际启动的 profile 调整路径。已有同名条目时保留其余 config 字段，整项替换会丢掉其他提供方。

在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。

<a id="oh-my-pi"></a>

### Oh My Pi

**维护中**　can1357/oh-my-pi 在 2026-12-27 有公开提交。 [状态依据 ↗](https://github.com/can1357/oh-my-pi/commit/c9e263f5a4e7705407a150f90c4920d83bfee572)

启动 omp 前导出密钥，在 models.yml 合并 providers 并用 /model 选择。使用独立 profile 时，改用 ~/.omp/profiles/PROFILE_NAME/agent/models.yml。 [配置参考 ↗](https://github.com/can1357/oh-my-pi/blob/main/docs/providers.md)

<details><summary>Chat · Base URL http://127.0.0.1:8086/v1</summary>

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**~/.omp/agent/models.yml**

```yaml
providers:
  nexus:
    baseUrl: "http://127.0.0.1:8086/v1"
    auth: apiKey
    apiKey: NEXUS_API_KEY
    api: openai-completions
    models:
      - id: "team-chat"
        name: "team-chat"
```

</details>

<details><summary>Responses · Base URL http://127.0.0.1:8086/v1</summary>

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**~/.omp/agent/models.yml**

```yaml
providers:
  nexus-responses:
    baseUrl: "http://127.0.0.1:8086/v1"
    auth: apiKey
    apiKey: NEXUS_API_KEY
    api: openai-responses
    models:
      - id: "team-chat"
        name: "team-chat"
```

</details>

<details><summary>Messages · Base URL http://127.0.0.1:8086/anthropic</summary>

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**~/.omp/agent/models.yml**

```yaml
providers:
  nexus-anthropic:
    baseUrl: "http://127.0.0.1:8086/anthropic"
    auth: apiKey
    apiKey: NEXUS_API_KEY
    api: anthropic-messages
    models:
      - id: "team-chat"
        name: "team-chat"
```

</details>

这里的 apiKey 填环境变量名。若启动进程没有读到变量，客户端可能把变量名当作密钥原文发送。

在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。

<a id="cline-cli"></a>

### Cline CLI 3.x

**维护中**　CLI 有独立变更记录。按本地 cline 版本选择模板，扩展的版本号另计。 [状态依据 ↗](https://github.com/cline/cline/blob/main/apps/cli/CHANGELOG.md)

Cline CLI 3.x 选择内置的 openai-compatible 提供方，填写地址、密钥和模型。若列表只显示内置模型，将下方模型定义合并到 CLINE_DIR 的 models.json。 [配置参考 ↗](https://github.com/yetone/magpie/blob/78e6cd318f2bd1eca4d45713e154dbd623a5a678/internal/agent/cline.go)

<details><summary>Chat · Base URL http://127.0.0.1:8086/v1</summary>

**openai-compatible**

```
Base URL   http://127.0.0.1:8086/v1
API Key    YOUR_NEXUS_KEY
Model ID   team-chat
```

**~/.cline/data/settings/models.json**

```json
{
  "providers": {
    "openai-compatible": {
      "provider": {
        "name": "Nexus",
        "baseUrl": "http://127.0.0.1:8086/v1",
        "defaultModelId": "team-chat"
      },
      "models": {
        "team-chat": {
          "id": "team-chat",
          "name": "team-chat",
          "capabilities": [
            "streaming",
            "tools"
          ]
        }
      }
    }
  }
}
```

</details>

只在模型实际支持时声明工具和流式能力。已有 openai-compatible 提供方时先保存原值，避免覆盖原服务。

在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。

<a id="droid"></a>

### Factory Droid

**维护中**　官方记录了 2026-12-25 的 CLI 与桌面版本。 [状态依据 ↗](https://docs.factory.com/changelog/release-notes)

在启动 Droid 的终端导出密钥。将条目追加到 customModels，在 /model 的 Custom Models 下选择对应项。 [配置参考 ↗](https://docs.factory.com/model-independence/byok)

<details><summary>Chat · Base URL http://127.0.0.1:8086/v1</summary>

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**~/.factory/settings.json**

```json
{
  "customModels": [
    {
      "model": "team-chat",
      "displayName": "Nexus · Chat · team-chat",
      "baseUrl": "http://127.0.0.1:8086/v1",
      "apiKey": "${NEXUS_API_KEY}",
      "provider": "generic-chat-completion-api"
    }
  ]
}
```

</details>

<details><summary>Responses · Base URL http://127.0.0.1:8086/v1</summary>

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**~/.factory/settings.json**

```json
{
  "customModels": [
    {
      "model": "team-chat",
      "displayName": "Nexus · Responses · team-chat",
      "baseUrl": "http://127.0.0.1:8086/v1",
      "apiKey": "${NEXUS_API_KEY}",
      "provider": "openai"
    }
  ]
}
```

</details>

<details><summary>Messages · Base URL http://127.0.0.1:8086/anthropic</summary>

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**~/.factory/settings.json**

```json
{
  "customModels": [
    {
      "model": "team-chat",
      "displayName": "Nexus · Messages · team-chat",
      "baseUrl": "http://127.0.0.1:8086/anthropic",
      "apiKey": "${NEXUS_API_KEY}",
      "provider": "anthropic"
    }
  ]
}
```

</details>

openai 走 Responses，generic-chat-completion-api 走 Chat。更改配置后再次核对当前模型和密钥的请求记录。

在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。

<a id="codebuddy"></a>

### CodeBuddy CLI / IDE

**维护中**　中国站 CLI 发布记录更新至 2026-12-25。IDE 与国际站须按版本核对。 [状态依据 ↗](https://www.codebuddy.cn/docs/cli/release-notes/README)

把模型追加到 models 列表。CLI 用 /model 选择，读取同一配置的 CodeBuddy IDE 可从模型菜单选择。自定义配置目录以 WORKBUDDY_CONFIG_DIR、CODEBUDDY_CONFIG_DIR 为先。 [配置参考 ↗](https://www.codebuddy.ai/docs/cli/models)

<details><summary>Chat · URL http://127.0.0.1:8086/v1/chat/completions</summary>

**~/.codebuddy/models.json**

```json
{
  "models": [
    {
      "id": "team-chat",
      "name": "Nexus · team-chat",
      "vendor": "nexus",
      "url": "http://127.0.0.1:8086/v1/chat/completions",
      "apiKey": "YOUR_NEXUS_KEY",
      "supportsToolCall": true
    }
  ]
}
```

</details>

url 填完整请求地址。已有非空 availableModels 时，把模型 ID 也加入该列表。仅在后端支持工具时启用 supportsToolCall。

在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。

<a id="qoder"></a>

### Qoder CLI / CN

**维护中**　官方 CLI 更新记录包含 2026-12-25 的版本。 [状态依据 ↗](https://changelog.qoder.com/cli)

仅限已登录且开放 BYOK 的个人版。用 /model → Custom → Add custom model。先确认向导允许自定义地址和所选协议。若只列出固定厂商，就无法用这个入口直连 Nexus。 [配置参考 ↗](https://docs.qoder.com/cli/custom-models)

<details><summary>Chat · Base URL http://127.0.0.1:8086/v1</summary>

**Custom · BYOK**

```
Protocol   openai
Base URL   http://127.0.0.1:8086/v1
API Key    YOUR_NEXUS_KEY
Model ID   team-chat
```

</details>

<details><summary>Responses · Base URL http://127.0.0.1:8086/v1</summary>

**Custom · BYOK**

```
Protocol   openai-responses
Base URL   http://127.0.0.1:8086/v1
API Key    YOUR_NEXUS_KEY
Model ID   team-chat
```

</details>

<details><summary>Messages · Base URL http://127.0.0.1:8086/anthropic</summary>

**Custom · BYOK**

```
Protocol   anthropic
Base URL   http://127.0.0.1:8086/anthropic
API Key    YOUR_NEXUS_KEY
Model ID   team-chat
```

</details>

Qoder 和国内版的可用项以实际向导为准。让向导保存配置，避免手动修改 settings.json。

在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。

<a id="aider"></a>

### Aider

**低活跃**　主分支最近可见提交为 2026-05-22，已超过半年。没有查到正式退役公告。 [状态依据 ↗](https://github.com/Aider-AI/aider/commits/main/)

在启动 Aider 的终端设置这两个变量。openai/ 是 Aider 识别提供方的前缀。 [配置参考 ↗](https://aider.chat/docs/llms/openai-compat.html)

<details><summary>Chat · Base URL http://127.0.0.1:8086/v1</summary>

**Shell**

```bash
export OPENAI_API_BASE='http://127.0.0.1:8086/v1'
export OPENAI_API_KEY='YOUR_NEXUS_KEY'
```

**验证**

```bash
aider --model 'openai/team-chat' --message "Reply OK"
```

</details>

<a id="crush"></a>

### Crush

**维护中**　charmbracelet/crush 在 2026-12-26 有公开提交。 [状态依据 ↗](https://github.com/charmbracelet/crush/commit/cac8b605bd0e145e713c32df7a4602197997d460)

在启动 Crush 的终端导出密钥。合并 providers，重启并选择 Nexus 模型。已有项目级 crush.json 时检查是否覆盖用户设置。 [配置参考 ↗](https://github.com/charmbracelet/crush/blob/main/docs/providers/02-custom.md)

示例窗口 8192 用于演示。请根据实际可用的上下文和输出限制调整。

<details><summary>Chat · Base URL http://127.0.0.1:8086/v1</summary>

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**~/.config/crush/crush.json**

```json
{
  "providers": {
    "nexus": {
      "type": "completions",
      "base_url": "http://127.0.0.1:8086/v1",
      "api_key": "$NEXUS_API_KEY",
      "models": [
        {
          "id": "team-chat",
          "name": "team-chat",
          "context_window": 8192
        }
      ]
    }
  }
}
```

</details>

<details><summary>Responses · Base URL http://127.0.0.1:8086/v1</summary>

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**~/.config/crush/crush.json**

```json
{
  "providers": {
    "nexus-responses": {
      "type": "responses",
      "base_url": "http://127.0.0.1:8086/v1",
      "api_key": "$NEXUS_API_KEY",
      "models": [
        {
          "id": "team-chat",
          "name": "team-chat",
          "context_window": 8192
        }
      ]
    }
  }
}
```

</details>

<details><summary>Messages · Base URL http://127.0.0.1:8086/anthropic/v1</summary>

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**~/.config/crush/crush.json**

```json
{
  "providers": {
    "nexus-anthropic": {
      "type": "messages",
      "base_url": "http://127.0.0.1:8086/anthropic/v1",
      "api_key": "$NEXUS_API_KEY",
      "extra_headers": {
        "anthropic-version": "2023-06-01"
      },
      "models": [
        {
          "id": "team-chat",
          "name": "team-chat",
          "context_window": 8192
        }
      ]
    }
  }
}
```

Messages 使用带 /v1 的地址，并保留 anthropic-version 请求头。

</details>

在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。

<a id="mistral-vibe"></a>

### Mistral Vibe

**维护中**　mistralai/mistral-vibe 在 2026-12-23 有公开提交。 [状态依据 ↗](https://github.com/mistralai/mistral-vibe/commit/41cad90b80efbb33d2f6f6d23acca4cdef74d737)

在 VIBE_HOME 下分别追加提供方和模型表。在启动终端设置密钥，用 /model 选本地别名。桌面端也需要读取该环境变量。 [配置参考 ↗](https://docs.mistral.ai/vibe/code/cli/configuration-reference)

<details><summary>Chat · Base URL http://127.0.0.1:8086/v1</summary>

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**~/.vibe/config.toml**

```toml
[[providers]]
name = "nexus"
api_base = "http://127.0.0.1:8086/v1"
api_style = "openai"
backend = "generic"
api_key_env_var = "NEXUS_API_KEY"

[[models]]
name = "team-chat"
provider = "nexus"
alias = "nexus/team-chat"
```

</details>

<details><summary>Responses · Base URL http://127.0.0.1:8086/v1</summary>

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**~/.vibe/config.toml**

```toml
[[providers]]
name = "nexus-responses"
api_base = "http://127.0.0.1:8086/v1"
api_style = "openai-responses"
backend = "generic"
api_key_env_var = "NEXUS_API_KEY"

[[models]]
name = "team-chat"
provider = "nexus-responses"
alias = "nexus-responses/team-chat"
```

</details>

<details><summary>Messages · Base URL http://127.0.0.1:8086/anthropic</summary>

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**~/.vibe/config.toml**

```toml
[[providers]]
name = "nexus-anthropic"
api_base = "http://127.0.0.1:8086/anthropic"
api_style = "anthropic"
backend = "generic"
api_key_env_var = "NEXUS_API_KEY"

[[models]]
name = "team-chat"
provider = "nexus-anthropic"
alias = "nexus-anthropic/team-chat"
```

</details>

如需设为默认，把顶层 active_model 设为 alias 的值。项目和 Agent 配置可能覆盖它。

在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。

<a id="mimocode"></a>

### MiMo Code

**维护中**　XiaomiMiMo/MiMo-Code 在 2026-12-27 有公开提交。 [状态依据 ↗](https://github.com/XiaomiMiMo/MiMo-Code/commit/ab58b8649af506895906ec22740ef079f9f0d5bd)

在启动 MiMo Code 的终端导出密钥。将 provider 条目合并到 mimocode.json 或现有的 .jsonc 文件。用 /models 选 nexus/模型。 [配置参考 ↗](https://mimo.xiaomi.com/mimocode/models-provider)

<details><summary>Chat · Base URL http://127.0.0.1:8086/v1</summary>

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**~/.config/mimocode/mimocode.json**

```json
{
  "provider": {
    "nexus": {
      "npm": "@ai-sdk/openai-compatible",
      "name": "Nexus",
      "options": {
        "baseURL": "http://127.0.0.1:8086/v1",
        "apiKey": "{env:NEXUS_API_KEY}"
      },
      "models": {
        "team-chat": {
          "name": "team-chat"
        }
      }
    }
  }
}
```

</details>

使用 MIMOCODE_HOME 时配置位于其 config 子目录。小米内置服务的 api-key 请求头不适用于此模板。

在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。

<a id="openhands"></a>

### OpenHands

**维护中**　OpenHands/OpenHands 在 2026-12-25 有公开提交。 [状态依据 ↗](https://github.com/OpenHands/OpenHands/commit/14d2b52a126625ca2c11dda0b296820d2cf5b231)

在支持自定义 LLM 的 OpenHands 中进入 Settings → LLM → Advanced。按 LiteLLM 的命名方式在 Custom Model 前加 openai/。检查运行 Agent 的机器能访问网关。 [配置参考 ↗](https://docs.openhands.dev/openhands/usage/llms/llms)

<details><summary>Chat · Base URL http://127.0.0.1:8086/v1</summary>

**LLM · Advanced**

```
Custom Model  openai/team-chat
Base URL      http://127.0.0.1:8086/v1
API Key       YOUR_NEXUS_KEY
```

</details>

在容器内运行时，localhost 指向当前容器。选择后端已验证支持工具调用的模型。

在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。

<a id="cursor-cli"></a>

### Cursor CLI · Grok

**迁移中**　Cursor 已并入 Grok Build。已有 agent 命令仍可运行，新装 CLI 优先用 Grok Build 模板。 [状态依据 ↗](https://grok.com/news/cursor-is-now-grok-build) · 另见 [Grok Build CLI](#grok-build)

仅适用于已使用 Grok Build 2.x 引擎的 cursor-agent。按 Grok Build 的方式在 GROK_HOME 配置模型，导出密钥，重启并用 /model 选择。 [配置参考 ↗](https://github.com/yetone/magpie/blob/78e6cd318f2bd1eca4d45713e154dbd623a5a678/internal/agent/cursorgrok.go)

示例窗口 8192 用于演示。请根据实际可用的上下文和输出限制调整。

<details><summary>Chat · Base URL http://127.0.0.1:8086/v1</summary>

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**~/.grok/config.toml**

```toml
[model."nexus/team-chat"]
model = "team-chat"
name = "Nexus · team-chat"
base_url = "http://127.0.0.1:8086/v1"
env_key = "NEXUS_API_KEY"
api_backend = "chat_completions"
context_window = 8192
```

</details>

<details><summary>Responses · Base URL http://127.0.0.1:8086/v1</summary>

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**~/.grok/config.toml**

```toml
[model."nexus-responses/team-chat"]
model = "team-chat"
name = "Nexus · team-chat"
base_url = "http://127.0.0.1:8086/v1"
env_key = "NEXUS_API_KEY"
api_backend = "responses"
context_window = 8192
```

</details>

<details><summary>Messages · Base URL http://127.0.0.1:8086/anthropic/v1</summary>

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**~/.grok/config.toml**

```toml
[model."nexus-anthropic/team-chat"]
model = "team-chat"
name = "Nexus · team-chat"
base_url = "http://127.0.0.1:8086/anthropic/v1"
env_key = "NEXUS_API_KEY"
api_backend = "messages"
context_window = 8192
```

</details>

旧版 Cursor CLI 没有这个入口。不要把 Nexus 密钥写进 CURSOR_API_KEY。编辑器里的 BYOK 另有模板。

在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。

<a id="deveco-code"></a>

### DevEco Code

**维护中**　官方 CLI 包于 2026-12-21 发布 0.3.1。按安装渠道核对版本和自定义配置。 [状态依据 ↗](https://www.npmjs.com/package/@deveco/deveco-code/v/0.3.1)

在 DevEco Code 的用户配置中合并 provider，导出密钥并重启，在模型菜单选 nexus/模型。已有 deveco.jsonc 可直接合并。 [配置参考 ↗](https://github.com/yetone/magpie/blob/78e6cd318f2bd1eca4d45713e154dbd623a5a678/internal/agent/agents.go#L1808)

<details><summary>Chat · Base URL http://127.0.0.1:8086/v1</summary>

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**~/.config/deveco/deveco.json**

```json
{
  "provider": {
    "nexus": {
      "npm": "@ai-sdk/openai-compatible",
      "name": "Nexus",
      "options": {
        "baseURL": "http://127.0.0.1:8086/v1",
        "apiKey": "{env:NEXUS_API_KEY}"
      },
      "models": {
        "team-chat": {
          "name": "team-chat"
        }
      }
    }
  }
}
```

</details>

如有 DEVECO_CONFIG_DIR，该目录中的配置优先。

在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。

## 桌面 Agent

<a id="antigravity"></a>

### Antigravity App

**维护中**　官方更新日志单列桌面应用，网关权限依版本和组织策略而定。 [状态依据 ↗](https://antigravity.google/docs/changelog/)

在支持企业网关的版本中合并以下设置。远程地址须用 HTTPS，HTTP 仅限本机。管理策略和 AGY_LLM_GATEWAY_* 环境变量优先。 [配置参考 ↗](https://docs.cloud.google.com/gemini/enterprise/docs/ai-developer-tools/connect-enterprise-gateway)

<details><summary>Gemini · Base URL http://127.0.0.1:8086</summary>

**~/.gemini/config/config.json**

```json
{
  "gateway": {
    "enabled": true,
    "url": "http://127.0.0.1:8086",
    "apiKey": "YOUR_NEXUS_KEY",
    "wireProtocol": "genai"
  },
  "models": {
    "defaultModelId": "team-chat",
    "list": [
      {
        "modelId": "team-chat"
      }
    ]
  }
}
```

</details>

<details><summary>Chat · Base URL http://127.0.0.1:8086</summary>

**~/.gemini/config/config.json**

```json
{
  "gateway": {
    "enabled": true,
    "url": "http://127.0.0.1:8086",
    "apiKey": "YOUR_NEXUS_KEY",
    "wireProtocol": "openai"
  },
  "models": {
    "defaultModelId": "team-chat",
    "list": [
      {
        "modelId": "team-chat"
      }
    ]
  }
}
```

</details>

这份文件也可能影响 agy。仅配置命令行时请选择 Antigravity CLI 模板。旧版可能读取 ~/.antigravity/settings.json。

在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。

<a id="workbuddy"></a>

### WorkBuddy / AI

**维护中**　2026-12-25 有灰度发布，功能开放时间可能因版本而异。 [状态依据 ↗](https://www.workbuddy.cn/docs/workbuddy/Changelog)

在桌面端数据目录下添加模型。国内版使用下方路径，国际版 WorkBuddy AI 使用 ~/.workbuddy-ai/models.json。已有裸数组时只追加一项。重启应用并在模型菜单中选择。 [配置参考 ↗](https://github.com/yetone/magpie/blob/78e6cd318f2bd1eca4d45713e154dbd623a5a678/internal/agent/workbuddy.go)

<details><summary>Chat · URL http://127.0.0.1:8086/v1/chat/completions</summary>

**~/.workbuddy/models.json**

```json
{
  "models": [
    {
      "id": "team-chat",
      "name": "Nexus · team-chat",
      "vendor": "nexus",
      "url": "http://127.0.0.1:8086/v1/chat/completions",
      "apiKey": "YOUR_NEXUS_KEY",
      "supportsToolCall": true
    }
  ]
}
```

</details>

url 填完整请求地址。已有非空 availableModels 时，把模型 ID 也加入该列表。仅在后端支持工具时启用 supportsToolCall。

在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。

<a id="zcode"></a>

### ZCode

**维护中**　zai-org/ZCode 在 2026-12-07 有公开提交。 [状态依据 ↗](https://github.com/zai-org/ZCode/commit/82a618d43999f50b22115cfba5d602ec2c6b9e8b)

适用于 ZCode 3.14 及以上。在当前数据目录将条目合并进 providerRules，保留其他提供方和模型规则。重新打开模型菜单，选择 Nexus。 [配置参考 ↗](https://github.com/yetone/magpie/blob/78e6cd318f2bd1eca4d45713e154dbd623a5a678/internal/agent/zcode.go)

<details><summary>Chat · Base URL http://127.0.0.1:8086/v1</summary>

**~/.zcode/v2/provider_config.json**

```json
{
  "schemaVersion": 1,
  "config": {
    "providerConfigRules": {
      "providerRules": [
        {
          "providerId": "nexus",
          "providerName": "Nexus",
          "enabled": true,
          "config": {
            "group": "standard-personal",
            "access": {
              "type": "api-key",
              "apiKey": "YOUR_NEXUS_KEY"
            },
            "api": {
              "type": "openai-chat-completions",
              "baseUrl": "http://127.0.0.1:8086/v1"
            },
            "personalModelIds": [
              "team-chat"
            ],
            "modelOrder": [
              "team-chat"
            ]
          }
        }
      ]
    }
  }
}
```

</details>

<details><summary>Responses · Base URL http://127.0.0.1:8086/v1</summary>

**~/.zcode/v2/provider_config.json**

```json
{
  "schemaVersion": 1,
  "config": {
    "providerConfigRules": {
      "providerRules": [
        {
          "providerId": "nexus-responses",
          "providerName": "Nexus",
          "enabled": true,
          "config": {
            "group": "standard-personal",
            "access": {
              "type": "api-key",
              "apiKey": "YOUR_NEXUS_KEY"
            },
            "api": {
              "type": "openai-responses",
              "baseUrl": "http://127.0.0.1:8086/v1"
            },
            "personalModelIds": [
              "team-chat"
            ],
            "modelOrder": [
              "team-chat"
            ]
          }
        }
      ]
    }
  }
}
```

</details>

<details><summary>Messages · Base URL http://127.0.0.1:8086/anthropic</summary>

**~/.zcode/v2/provider_config.json**

```json
{
  "schemaVersion": 1,
  "config": {
    "providerConfigRules": {
      "providerRules": [
        {
          "providerId": "nexus-anthropic",
          "providerName": "Nexus",
          "enabled": true,
          "config": {
            "group": "standard-personal",
            "access": {
              "type": "api-key",
              "apiKey": "YOUR_NEXUS_KEY"
            },
            "api": {
              "type": "anthropic-messages",
              "baseUrl": "http://127.0.0.1:8086/anthropic"
            },
            "personalModelIds": [
              "team-chat"
            ],
            "modelOrder": [
              "team-chat"
            ]
          }
        }
      ]
    }
  }
}
```

</details>

新版只在迁移时读取旧 config.json 中的 provider。更改配置前先关闭应用，避免并发写入。

在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。

<a id="codex-app"></a>

### Codex App

**维护中**　桌面应用有独立更新记录，注意与 CLI 共享的配置。 [状态依据 ↗](https://learn.chatgpt.com/docs/changelog)

将顶层键放在第一个 TOML 表之前，合并提供方。确保应用进程可以读取 NEXUS_API_KEY，再完全退出并重启。此设置也会改变同一 CODEX_HOME 下 CLI 的默认提供方。 [配置参考 ↗](https://learn.chatgpt.com/docs/config-file/config-reference)

<details><summary>Responses · Base URL http://127.0.0.1:8086/v1</summary>

**~/.codex/config.toml**

```toml
model = "team-chat"
model_provider = "nexus"

[model_providers.nexus]
name = "Nexus"
base_url = "http://127.0.0.1:8086/v1"
env_key = "NEXUS_API_KEY"
wire_api = "responses"
```

</details>

从桌面启动的应用可能读不到终端里的 export。需要隔离 CLI 时请选择 Codex CLI 的独立配置。

在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。

<a id="claude-desktop"></a>

### Claude Desktop · 3P

**维护中**　3P 版在 2026-12-16 有功能更新。接入前确认部署模式和管理权限。 [状态依据 ↗](https://claude.com/changelog/desktop-3p-mcp-file-transfers)

在支持第三方部署的桌面版配置窗口中选择 LLM Gateway 和 Static API key。只选实际服务 Claude 的模型，保存并重启。 [配置参考 ↗](https://claude.com/docs/third-party/claude-desktop/gateway)

<details><summary>Messages · Base URL http://127.0.0.1:8086/anthropic</summary>

**LLM Gateway**

```
Gateway base URL     http://127.0.0.1:8086/anthropic
Gateway API key      YOUR_NEXUS_KEY
Gateway auth scheme  Bearer
Model ID             team-chat
```

</details>

自动发现仅显示可识别的 Claude ID。使用别名时，在支持的版本中设置 inferenceModels 和对应真实 Claude 型号的 behavesAs。远程网关使用 HTTPS。

在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。

<a id="copilot-app"></a>

### GitHub Copilot App

**维护中**　桌面应用在 2026-12-16 有功能更新。自带提供方仍处于公开预览，需核对组织策略。 [状态依据 ↗](https://github.blog/changelog/2026-12-16-mcp-apps-in-ghcp-app-public-preview/)

登录桌面应用，打开 Settings → Model providers → Add provider，选择 OpenAI 兼容入口。保存后在新会话的模型菜单里选择。 [配置参考 ↗](https://docs.github.com/en/copilot/how-tos/github-copilot-app/add-llm-models)

<details><summary>Chat · Base URL http://127.0.0.1:8086/v1</summary>

**Model providers**

```
Name       Nexus
Base URL   http://127.0.0.1:8086/v1
API Key    YOUR_NEXUS_KEY
Model ID   team-chat
```

</details>

密钥由应用存入系统凭据库。这里的配置独立于 Copilot CLI 的 providers.json。

在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。

<a id="goose"></a>

### Goose

**维护中**　aaif-goose/goose 在 2026-12-24 有公开提交。 [状态依据 ↗](https://github.com/aaif-goose/goose/commit/250d77def390b48065d22aa8841e1404361b69d8)

在 Goose 当前 config.yaml 旁的 custom_providers 目录新增 nexus.json。确保 CLI 或桌面进程读取密钥，重启后选择 Nexus 和该模型。 [配置参考 ↗](https://github.com/yetone/magpie/blob/78e6cd318f2bd1eca4d45713e154dbd623a5a678/internal/agent/goose.go)

<details><summary>Chat · Base URL http://127.0.0.1:8086/v1</summary>

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**~/.config/goose/custom_providers/nexus.json**

```json
{
  "name": "nexus",
  "engine": "openai",
  "display_name": "Nexus",
  "description": "Nexus API gateway",
  "api_key_env": "NEXUS_API_KEY",
  "base_url": "http://127.0.0.1:8086/v1",
  "requires_auth": true,
  "skip_canonical_filtering": true,
  "dynamic_models": false,
  "models": [
    {
      "name": "team-chat"
    }
  ]
}
```

</details>

此处显式列出模型。桌面进程若读不到终端变量，请在应用的提供方设置中录入密钥。

在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。

<a id="aionui"></a>

### AionUi

**维护中**　2026-11-04 仍有聊天输入修复。核对安装包是否包含该提交。 [状态依据 ↗](https://github.com/iOfficeAI/AionUi/commit/799b828eb24a9454607a4659a7ffd543b169077d)

在 Settings → Model 新增自定义 OpenAI 兼容服务，填入下方值并将新模型用于内置对话。 [配置参考 ↗](https://github.com/yetone/magpie/blob/78e6cd318f2bd1eca4d45713e154dbd623a5a678/internal/agent/aionui.go)

<details><summary>Chat · Base URL http://127.0.0.1:8086/v1</summary>

**Custom · OpenAI**

```
Name       Nexus
Base URL   http://127.0.0.1:8086/v1
API Key    YOUR_NEXUS_KEY
Model ID   team-chat
```

</details>

AionUi 调用的外部 Claude Code、Codex 等工具仍需分别配置。

在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。

<a id="traework"></a>

### TraeWork

**迁移中**　TraeWork 与 TraeCode 已合并为 TRAE。旧模板仅供本地桌面版使用，升级后核对自定义模型。 [状态依据 ↗](https://docs.trae.cn/ide_traework-to-traecode-data-migration) · 另见 [TRAE IDE](#trae)

仅用于本地环境。在设置 → 模型 → 添加模型中选择自定义模型，打开「完整 URL」，选择协议并填写下方值。保存后在本地会话里指定该模型。 [配置参考 ↗](https://docs.trae.cn/work_models)

<details><summary>Chat · URL http://127.0.0.1:8086/v1/chat/completions</summary>

**Custom Model**

```
API format  OpenAI Chat Completions
Full URL    http://127.0.0.1:8086/v1/chat/completions
Model ID    team-chat
API Key     YOUR_NEXUS_KEY
```

</details>

<details><summary>Messages · URL http://127.0.0.1:8086/anthropic/v1/messages</summary>

**Custom Model**

```
API format  Anthropic Messages
Full URL    http://127.0.0.1:8086/anthropic/v1/messages
Model ID    team-chat
API Key     YOUR_NEXUS_KEY
```

</details>

在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。

<a id="grok-app"></a>

### Grok App · RongleCat

**维护中**　RongleCat/grok-app 在 2026-12-24 有公开提交。 [状态依据 ↗](https://github.com/RongleCat/grok-app/commit/84f0ae2d3f23aa083d39d185ff1bc84e003c19cc)

适用于 RongleCat/grok-app。进入 Settings → Account → Custom providers，添加提供方和模型。选 Use 后，在新会话中选该模型。 [配置参考 ↗](https://github.com/yetone/magpie/blob/78e6cd318f2bd1eca4d45713e154dbd623a5a678/internal/agent/grokapp.go)

<details><summary>Chat · Base URL http://127.0.0.1:8086/v1</summary>

**Custom providers**

```
API        chat_completions
Base URL   http://127.0.0.1:8086/v1
API Key    YOUR_NEXUS_KEY
Model ID   team-chat
```

</details>

该应用自己管理提供方。Grok Build CLI 配置中的自定义模型不会自动出现在它的菜单里。

在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。

## 个人助手

<a id="hermes-agent"></a>

### Hermes Agent

**维护中**　NousResearch/hermes-agent 在 2026-12-27 有公开提交。 [状态依据 ↗](https://github.com/NousResearch/hermes-agent/commit/c625f0c1db684a89b6ef81fb411c4da608c90fa3)

合并到实际 HERMES_HOME 下的 providers。api 是基址，transport 选协议。已有 base_url / api_mode 时沿用原字段，每项只写一组。下方命令仅为本次验证指定提供方和模型。 [配置参考 ↗](https://github.com/NousResearch/hermes-agent/blob/main/website/docs/integrations/providers.md)

<details><summary>Responses · Base URL http://127.0.0.1:8086/v1</summary>

**~/.hermes/.env**

```dotenv
NEXUS_API_KEY=YOUR_NEXUS_KEY
```

**~/.hermes/config.yaml**

```yaml
providers:
  nexus-responses:
    api: "http://127.0.0.1:8086/v1"
    key_env: NEXUS_API_KEY
    transport: codex_responses
    default_model: "team-chat"
    models:
      - "team-chat"
```

**验证**

```bash
hermes chat --provider 'custom:nexus-responses' --model 'team-chat' -q "Reply OK" --oneshot
```

</details>

<details><summary>Chat · Base URL http://127.0.0.1:8086/v1</summary>

**~/.hermes/.env**

```dotenv
NEXUS_API_KEY=YOUR_NEXUS_KEY
```

**~/.hermes/config.yaml**

```yaml
providers:
  nexus:
    api: "http://127.0.0.1:8086/v1"
    key_env: NEXUS_API_KEY
    transport: chat_completions
    default_model: "team-chat"
    models:
      - "team-chat"
```

**验证**

```bash
hermes chat --provider 'custom:nexus' --model 'team-chat' -q "Reply OK" --oneshot
```

</details>

<details><summary>Messages · Base URL http://127.0.0.1:8086/anthropic</summary>

**~/.hermes/.env**

```dotenv
NEXUS_API_KEY=YOUR_NEXUS_KEY
```

**~/.hermes/config.yaml**

```yaml
providers:
  nexus-anthropic:
    api: "http://127.0.0.1:8086/anthropic"
    key_env: NEXUS_API_KEY
    transport: anthropic_messages
    default_model: "team-chat"
    models:
      - "team-chat"
```

**验证**

```bash
hermes chat --provider 'custom:nexus-anthropic' --model 'team-chat' -q "Reply OK" --oneshot
```

</details>

保留现有提供方名和密钥变量。只做备用时，将 custom:提供方名和裸模型 ID 填入 fallback_providers，保留主模型。辅助任务的 fallback_chain、委派和定时探测分别核对。

<a id="openclaw"></a>

### OpenClaw

**维护中**　openclaw/openclaw 在 2026-12-27 有公开提交。 [状态依据 ↗](https://github.com/openclaw/openclaw/commit/8de820904cc0bcfd57ad7af03af65c7f37c3859b)

合并到当前配置的 models.providers，保留现有 models.mode、提供方名和密钥引用。确保 Gateway 进程能读取 .env。用新会话验证，不修改默认模型。 [配置参考 ↗](https://docs.openclaw.ai/gateway/config-tools/custom-providers)

<details><summary>Responses · Base URL http://127.0.0.1:8086/v1</summary>

**~/.openclaw/.env**

```dotenv
NEXUS_API_KEY=YOUR_NEXUS_KEY
```

**~/.openclaw/openclaw.json**

```json
{
  "models": {
    "providers": {
      "nexus-responses": {
        "baseUrl": "http://127.0.0.1:8086/v1",
        "api": "openai-responses",
        "apiKey": "${NEXUS_API_KEY}",
        "models": [
          {
            "id": "team-chat",
            "name": "team-chat"
          }
        ]
      }
    }
  }
}
```

**验证**

```bash
openclaw agent --session-id "$(uuidgen)" --model 'nexus-responses/team-chat' --message 'Reply OK'
```

</details>

<details><summary>Chat · Base URL http://127.0.0.1:8086/v1</summary>

**~/.openclaw/.env**

```dotenv
NEXUS_API_KEY=YOUR_NEXUS_KEY
```

**~/.openclaw/openclaw.json**

```json
{
  "models": {
    "providers": {
      "nexus": {
        "baseUrl": "http://127.0.0.1:8086/v1",
        "api": "openai-completions",
        "apiKey": "${NEXUS_API_KEY}",
        "models": [
          {
            "id": "team-chat",
            "name": "team-chat"
          }
        ]
      }
    }
  }
}
```

**验证**

```bash
openclaw agent --session-id "$(uuidgen)" --model 'nexus/team-chat' --message 'Reply OK'
```

</details>

<details><summary>Messages · Base URL http://127.0.0.1:8086/anthropic</summary>

**~/.openclaw/.env**

```dotenv
NEXUS_API_KEY=YOUR_NEXUS_KEY
```

**~/.openclaw/openclaw.json**

```json
{
  "models": {
    "providers": {
      "nexus-anthropic": {
        "baseUrl": "http://127.0.0.1:8086/anthropic",
        "api": "anthropic-messages",
        "apiKey": "${NEXUS_API_KEY}",
        "models": [
          {
            "id": "team-chat",
            "name": "team-chat"
          }
        ]
      }
    }
  }
}
```

**验证**

```bash
openclaw agent --session-id "$(uuidgen)" --model 'nexus-anthropic/team-chat' --message 'Reply OK'
```

</details>

<details><summary>Gemini · Base URL http://127.0.0.1:8086/v1beta</summary>

**~/.openclaw/.env**

```dotenv
NEXUS_API_KEY=YOUR_NEXUS_KEY
```

**~/.openclaw/openclaw.json**

```json
{
  "models": {
    "providers": {
      "nexus-gemini": {
        "baseUrl": "http://127.0.0.1:8086/v1beta",
        "api": "google-generative-ai",
        "apiKey": "${NEXUS_API_KEY}",
        "models": [
          {
            "id": "team-chat",
            "name": "team-chat"
          }
        ]
      }
    }
  }
}
```

**验证**

```bash
openclaw agent --session-id "$(uuidgen)" --model 'nexus-gemini/team-chat' --message 'Reply OK'
```

</details>

只做备用时，将「提供方名/模型 ID」加入目标 Agent 的 model.fallbacks。单独设置的 Agent 可覆盖全局默认。对照密钥可见目录检查静态清单和白名单。验证命令需要 uuidgen，未安装时请填一个新的会话 ID。

<a id="nanobot"></a>

### nanobot

**维护中**　HKUDS/nanobot 在 2026-12-27 有公开提交。 [状态依据 ↗](https://github.com/HKUDS/nanobot/commit/f772a61f34b8d2768b93b3ddb7a231f62a37174c)

将自定义提供方合并到用户配置。下方 agents.defaults 会更改默认对话模型，先保留原值，重启服务后在新会话中验证。 [配置参考 ↗](https://github.com/yetone/magpie/blob/78e6cd318f2bd1eca4d45713e154dbd623a5a678/internal/agent/nanobot.go)

<details><summary>Chat · Base URL http://127.0.0.1:8086/v1</summary>

**~/.nanobot/config.json**

```json
{
  "providers": {
    "nexus": {
      "apiBase": "http://127.0.0.1:8086/v1",
      "apiKey": "YOUR_NEXUS_KEY"
    }
  },
  "agents": {
    "defaults": {
      "provider": "nexus",
      "model": "nexus/team-chat"
    }
  }
}
```

</details>

已有 modelPreset 时，预设会覆盖 provider 和 model。请在对应预设里选择 Nexus。

在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。

<a id="qwenpaw"></a>

### QwenPaw / CoPaw

**维护中**　agentscope-ai/QwenPaw 在 2026-12-25 有公开提交。 [状态依据 ↗](https://github.com/agentscope-ai/QwenPaw/commit/1810938888e16c0362632ad46ef8753db2788974)

在控制台添加自定义模型提供方和模型，重启服务。在目标助手的模型设置里选择 Nexus，检查其 active_model。 [配置参考 ↗](https://github.com/yetone/magpie/blob/78e6cd318f2bd1eca4d45713e154dbd623a5a678/internal/agent/qwenpaw.go)

<details><summary>Chat · Base URL http://127.0.0.1:8086/v1</summary>

**Add provider**

```
Provider ID   nexus
Chat model    OpenAIChatModel
Base URL   http://127.0.0.1:8086/v1
API Key    YOUR_NEXUS_KEY
Model ID   team-chat
```

</details>

适用于内置 QwenPaw 后端。使用 ACP 的助手需配置实际运行的客户端。子代理和备用模型另行设置。

在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。

<a id="astrbot"></a>

### AstrBot

**维护中**　AstrBotDevs/AstrBot 在 2026-12-27 有公开提交。 [状态依据 ↗](https://github.com/AstrBotDevs/AstrBot/commit/5dff71a1ce8bd0d5e2d123a980422f32dcff4ebb)

在 AstrBot 4.10+ 管理面板添加 OpenAI 对话提供方来源，保存后在该来源下添加模型。为目标会话或机器人选中这个模型。 [配置参考 ↗](https://github.com/yetone/magpie/blob/78e6cd318f2bd1eca4d45713e154dbd623a5a678/internal/agent/astrbot.go)

<details><summary>Chat · Base URL http://127.0.0.1:8086/v1</summary>

**OpenAI · Chat Completions**

```
Source ID  nexus
Base URL   http://127.0.0.1:8086/v1
API Key    YOUR_NEXUS_KEY
Model ID   team-chat
```

</details>

基址须能从 AstrBot 服务进程访问。在 Docker 中运行时，请从容器的网络环境检查。

在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。

<a id="raycast"></a>

### Raycast AI

**维护中**　官方发布记录仍有 2026 年 12 月的客户端更新。 [状态依据 ↗](https://www.raycast.com/changelog)

在支持 Custom Providers 的 Raycast 版本中合并 providers。保留 api_keys 下的空值，在 Settings → AI → Models & Providers → Add API Key 中安全填写密钥。 [配置参考 ↗](https://manual.raycast.com/ai/custom-providers)

<details><summary>Chat · Base URL http://127.0.0.1:8086/v1</summary>

**~/.config/raycast/ai/providers.yaml**

```yaml
providers:
  - id: nexus
    name: Nexus
    base_url: "http://127.0.0.1:8086/v1"
    api_keys:
      nexus:
    models:
      - id: "team-chat"
        name: "team-chat"
        provider: nexus
```

</details>

在 Quick AI 或 AI Chat 选择模型。按实际能力单独配置工具或视觉支持。

在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。

## 编辑器

<a id="copilot-jetbrains"></a>

### Copilot · JetBrains

**维护中**　插件在 2026-12-24 有更新。先确认所用版本和组织策略允许自定义地址。 [状态依据 ↗](https://github.blog/changelog/2026-12-24-automations-cron-trigger-and-more-in-copilot-for-jetbrains/)

在 JetBrains 的 GitHub Copilot Chat 模型菜单选 Manage Models → Add Custom Endpoint Provider。按 Chat Completions 添加模型，填入完整的 Deployment URL。 [配置参考 ↗](https://github.com/yetone/magpie/blob/78e6cd318f2bd1eca4d45713e154dbd623a5a678/internal/agent/copilotjetbrains.go)

<details><summary>Chat · URL http://127.0.0.1:8086/v1/chat/completions</summary>

**Custom Endpoint Provider**

```
Group           Nexus
API type        Chat Completions
Deployment URL  http://127.0.0.1:8086/v1/chat/completions
API Key         YOUR_NEXUS_KEY
Model ID        team-chat
```

</details>

Agent 模式需要工具调用。先确认实际模型支持，再在向导中设置工具能力和输入输出上限。

在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。

<a id="zed"></a>

### Zed

**维护中**　zed-industries/zed 在 2026-12-25 有公开提交。 [状态依据 ↗](https://github.com/zed-industries/zed/commit/653d9b9fb1201edc55902db5996e190e260f720c)

在 Agent Settings 中为 nexus 输入密钥，或让 Zed 进程读取 NEXUS_API_KEY。只把模型设置合并进 settings.json。 [配置参考 ↗](https://zed.dev/docs/ai/use-api-access)

示例窗口 8192 用于演示。请根据实际可用的上下文和输出限制调整。

<details><summary>Chat · Base URL http://127.0.0.1:8086/v1</summary>

**~/.config/zed/settings.json**

```json
{
  "language_models": {
    "openai_compatible": {
      "nexus": {
        "api_url": "http://127.0.0.1:8086/v1",
        "available_models": [
          {
            "name": "team-chat",
            "max_tokens": 8192,
            "capabilities": {
              "chat_completions": true,
              "tools": true
            }
          }
        ]
      }
    }
  }
}
```

</details>

<details><summary>Responses · Base URL http://127.0.0.1:8086/v1</summary>

**~/.config/zed/settings.json**

```json
{
  "language_models": {
    "openai_compatible": {
      "nexus": {
        "api_url": "http://127.0.0.1:8086/v1",
        "available_models": [
          {
            "name": "team-chat",
            "max_tokens": 8192,
            "capabilities": {
              "chat_completions": false,
              "tools": true
            }
          }
        ]
      }
    }
  }
}
```

</details>

工具能力需用「试用」核对。chat_completions 设为 false 才会走 Responses。

在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。

<a id="vscode"></a>

### VS Code Chat

**维护中**　microsoft/vscode 在 2026-12-27 有公开提交。 [状态依据 ↗](https://github.com/microsoft/vscode/commit/cf7f2fc413db5784bb4b103ada8fa7b27cc3fbfb)

运行 Chat: Manage Language Models → Add Models → Custom Endpoint。在向导中输入密钥，保留生成的密钥引用。按下方值填写模型和完整 URL。 [配置参考 ↗](https://code.visualstudio.com/docs/agent-customization/model-providers)

<details><summary>Chat · URL http://127.0.0.1:8086/v1/chat/completions</summary>

**Custom Endpoint**

```
Group      Nexus
API type   chat-completions
URL        http://127.0.0.1:8086/v1/chat/completions
Model ID   team-chat
```

</details>

<details><summary>Responses · URL http://127.0.0.1:8086/v1/responses</summary>

**Custom Endpoint**

```
Group      Nexus
API type   responses
URL        http://127.0.0.1:8086/v1/responses
Model ID   team-chat
```

</details>

<details><summary>Messages · URL http://127.0.0.1:8086/anthropic/v1/messages</summary>

**Custom Endpoint**

```
Group      Nexus
API type   messages
URL        http://127.0.0.1:8086/anthropic/v1/messages
Model ID   team-chat
```

</details>

按模型实际能力填写输入、输出上限和 toolCalling。单独安装的 Claude Code 或 Codex 扩展各自读取配置。

在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。

<a id="cline"></a>

### Cline · VS Code

**维护中**　cline/cline 在 2026-12-16 有公开提交。 [状态依据 ↗](https://github.com/cline/cline/commit/9989d14323e87ca176c90916100e9437751b9129)

在提供方设置中选择 OpenAI Compatible，分别填入下方三个字段。按实际后端设置工具、图片和上下文能力。 [配置参考 ↗](https://docs.cline.bot/provider-config/openai-compatible)

<details><summary>Chat · Base URL http://127.0.0.1:8086/v1</summary>

**OpenAI Compatible**

```
Base URL   http://127.0.0.1:8086/v1
API Key    YOUR_NEXUS_KEY
Model ID   team-chat
```

</details>

在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。

<a id="trae"></a>

### TRAE IDE

**维护中**　中国站更新日志列出 2026-11-17 发布的 3.4.21。先确认自定义模型入口。 [状态依据 ↗](https://docs.trae.cn/ide_changelog)

在提供「自定义模型」的 TRAE 版本中，进入设置 → 模型 → 添加模型 → 自定义模型。打开「完整 URL」开关，按下方格式填写并验证。 [配置参考 ↗](https://docs.trae.cn/ide_custom-models)

<details><summary>Chat · URL http://127.0.0.1:8086/v1/chat/completions</summary>

**Custom Model**

```
API format  OpenAI Chat Completions
Full URL    http://127.0.0.1:8086/v1/chat/completions
Model ID    team-chat
API Key     YOUR_NEXUS_KEY
```

</details>

<details><summary>Messages · URL http://127.0.0.1:8086/anthropic/v1/messages</summary>

**Custom Model**

```
API format  Anthropic Messages
Full URL    http://127.0.0.1:8086/anthropic/v1/messages
Model ID    team-chat
API Key     YOUR_NEXUS_KEY
```

</details>

按国内版 IDE 的配置整理。若界面只允许预设服务商，请先检查版本和团队策略。

在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。

<a id="kilo-code"></a>

### Kilo Code

**维护中**　Kilo-Org/kilocode 在 2026-12-26 有公开提交。 [状态依据 ↗](https://github.com/Kilo-Org/kilocode/commit/1575c80acf89f052225a94141997b8ad03d991c0)

在 VS Code 扩展里打开 Settings → Providers → Custom provider。按下方 Provider API 选择协议，拉取模型或手动填入模型 ID，提交后从模型菜单选择。 [配置参考 ↗](https://kilo.ai/docs/ai-providers/openai-compatible)

<details><summary>Chat · Base URL http://127.0.0.1:8086/v1</summary>

**Custom provider**

```
Provider ID   nexus
Display name  Nexus
Provider API  OpenAI Compatible
Base URL   http://127.0.0.1:8086/v1
API Key    YOUR_NEXUS_KEY
Model ID   team-chat
```

</details>

<details><summary>Responses · Base URL http://127.0.0.1:8086/v1</summary>

**Custom provider**

```
Provider ID   nexus-responses
Display name  Nexus
Provider API  OpenAI Responses
Base URL   http://127.0.0.1:8086/v1
API Key    YOUR_NEXUS_KEY
Model ID   team-chat
```

</details>

<details><summary>Messages · Base URL http://127.0.0.1:8086/anthropic/v1</summary>

**Custom provider**

```
Provider ID   nexus-anthropic
Display name  Nexus
Provider API  Anthropic Messages
Base URL   http://127.0.0.1:8086/anthropic/v1
API Key    YOUR_NEXUS_KEY
Model ID   team-chat
```

适用于只追加 /messages 的适配器。若当前版本自动补 /v1/messages，去掉基址末尾的 /v1。

</details>

在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。

<a id="jetbrains-ai"></a>

### JetBrains AI Assistant

**迁移中**　官方将在 2027-01-08 后停止更新与支持。旧版仍可安装，新增接入优先看 JetBrains Air。 [状态依据 ↗](https://www.jetbrains.com/help/air/air-in-ides-overview.html) · 另见 [JetBrains Air](#jetbrains-air)

进入 Settings → Tools → AI Assistant → Providers & API keys，在第三方提供方中选 OpenAI-compatible，执行 Test Connection，再在模型设置中选择。 [配置参考 ↗](https://www.jetbrains.com/help/ai-assistant/settings-reference-providers-and-api-keys.html)

<details><summary>Chat · Base URL http://127.0.0.1:8086/v1</summary>

**OpenAI-compatible**

```
Base URL   http://127.0.0.1:8086/v1
API Key    YOUR_NEXUS_KEY
Model ID   team-chat
```

</details>

按后端实际能力设置 Tool calling。独立的 Copilot 和外部 Agent 各自读取设置。

在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。

<a id="continue"></a>

### Continue

**停止维护**　官方仓库声明停止主动维护且只读。保留已有配置，社区分支需单独评估。 [状态依据 ↗](https://github.com/continuedev/continue#what-is-continue)

已有配置只需合并 models 数组中的条目。向量检索使用单独的向量模型与权限。 [配置参考 ↗](https://docs.continue.dev/customize/model-providers/top-level/openai)

<details><summary>Chat · Base URL http://127.0.0.1:8086/v1</summary>

**~/.continue/config.yaml**

```yaml
name: Nexus
version: 1.0.0
schema: v1
models:
  - name: Nexus
    provider: openai
    model: "team-chat"
    apiBase: "http://127.0.0.1:8086/v1"
    apiKey: "YOUR_NEXUS_KEY"
    roles: [chat, edit, apply]
```

</details>

在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。

<a id="cursor"></a>

### Cursor · BYOK

**迁移中**　2026-11-30 起品牌并入 Grok Build。仅为仍有自定义地址的旧版编辑器保留此模板。 [状态依据 ↗](https://grok.com/news/cursor-is-now-grok-build)

仅适用于支持自定义 OpenAI 地址的版本。Cursor 云端须能访问受保护的公网 HTTPS 入口，不能直接访问本机或局域网地址。 [配置参考 ↗](https://cursor.com/docs/settings/api-keys)

<details><summary>Chat · Base URL https://nexus.example.com/v1</summary>

**Settings → Models**

```
OpenAI API Key           YOUR_NEXUS_KEY
Override OpenAI Base URL https://nexus.example.com/v1
Model                    team-chat
```

</details>

确认该功能使用自带密钥。不要为此直接暴露管理端口。

在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。

<a id="zoo-code"></a>

### Zoo Code

**维护中**　Zoo-Code-Org/Zoo-Code 在 2026-12-24 有公开提交。 [状态依据 ↗](https://github.com/Zoo-Code-Org/Zoo-Code/commit/c963c474c34789ef8b4b7ac895ced1413d4d5a20)

在 Zoo Code 扩展的提供方设置中新建配置，选择 OpenAI Compatible，填写下面的值并选中该配置。 [配置参考 ↗](https://github.com/yetone/magpie/blob/78e6cd318f2bd1eca4d45713e154dbd623a5a678/internal/agent/zoocode.go)

<details><summary>Chat · Base URL http://127.0.0.1:8086/v1</summary>

**OpenAI Compatible**

```
Base URL   http://127.0.0.1:8086/v1
API Key    YOUR_NEXUS_KEY
Model ID   team-chat
```

</details>

启用自动导入时，重载窗口可能重新设置当前配置。避免将明文密钥同步到共享的导入文件。

在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。

## 通过其他 Agent 接入

<a id="openchamber"></a>

### OpenChamber

**维护中**　openchamber/openchamber 在 2026-12-26 有公开提交。 [状态依据 ↗](https://github.com/openchamber/openchamber/commit/39b3bfa64cb8a92a48186c26ebb1e2e6e6b72bd7)

使用 OpenCode 2.x 的 OpenChamber 读取 OpenCode 配置。在运行 OpenCode 的机器上合并 providers，确保该进程读到环境变量。重启后给项目选择模型。 [配置参考 ↗](https://github.com/yetone/magpie/blob/78e6cd318f2bd1eca4d45713e154dbd623a5a678/internal/agent/openchamber.go)

<details><summary>Chat · Base URL http://127.0.0.1:8086/v1</summary>

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**~/.config/opencode/opencode.json**

```json
{
  "$schema": "https://opencode.ai/config.json",
  "providers": {
    "nexus": {
      "name": "Nexus",
      "env": [
        "NEXUS_API_KEY"
      ],
      "package": "@opencode/ai/providers/openai-compatible",
      "settings": {
        "baseURL": "http://127.0.0.1:8086/v1"
      },
      "models": {
        "team-chat": {
          "name": "team-chat"
        }
      }
    }
  }
}
```

**OpenChamber · defaultModel**

```
nexus/team-chat
```

</details>

<details><summary>Responses · Base URL http://127.0.0.1:8086/v1</summary>

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**~/.config/opencode/opencode.json**

```json
{
  "$schema": "https://opencode.ai/config.json",
  "providers": {
    "nexus-responses": {
      "name": "Nexus",
      "env": [
        "NEXUS_API_KEY"
      ],
      "package": "@opencode/ai/providers/openai-compatible/responses",
      "settings": {
        "baseURL": "http://127.0.0.1:8086/v1"
      },
      "models": {
        "team-chat": {
          "name": "team-chat"
        }
      }
    }
  }
}
```

**OpenChamber · defaultModel**

```
nexus-responses/team-chat
```

</details>

<details><summary>Messages · Base URL http://127.0.0.1:8086/anthropic/v1</summary>

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**~/.config/opencode/opencode.json**

```json
{
  "$schema": "https://opencode.ai/config.json",
  "providers": {
    "nexus-anthropic": {
      "name": "Nexus",
      "env": [
        "NEXUS_API_KEY"
      ],
      "package": "@opencode/ai/providers/anthropic-compatible",
      "settings": {
        "baseURL": "http://127.0.0.1:8086/anthropic/v1"
      },
      "models": {
        "team-chat": {
          "name": "team-chat"
        }
      }
    }
  }
}
```

**OpenChamber · defaultModel**

```
nexus-anthropic/team-chat
```

</details>

项目默认模型优先于用户设置。若标题或提交信息仍走旧服务，检查 smallModelOverride。

在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。

<a id="jetbrains-air"></a>

### JetBrains Air

**维护中**　Air 已随 2026.3 版 IDE 提供。本模板走 OpenCode ACP，内置提供方单独配置。 [状态依据 ↗](https://www.jetbrains.com/help/air/air-in-ides-overview.html)

通过 OpenCode 2.x 的 ACP 接入。在用户配置中合并 OpenCode 的 providers，确保 Air 启动的 opencode 能读到密钥。将下面的自定义 Agent 合并进 acp.json。 [配置参考 ↗](https://github.com/yetone/magpie/blob/78e6cd318f2bd1eca4d45713e154dbd623a5a678/internal/agent/air.go)

<details><summary>Chat · Base URL http://127.0.0.1:8086/v1</summary>

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**~/.config/opencode/opencode.json**

```json
{
  "$schema": "https://opencode.ai/config.json",
  "providers": {
    "nexus": {
      "name": "Nexus",
      "env": [
        "NEXUS_API_KEY"
      ],
      "package": "@opencode/ai/providers/openai-compatible",
      "settings": {
        "baseURL": "http://127.0.0.1:8086/v1"
      },
      "models": {
        "team-chat": {
          "name": "team-chat"
        }
      }
    }
  }
}
```

**Air · acp.json**

```json
{
  "agent_servers": {
    "Nexus (OpenCode)": {
      "command": "opencode",
      "args": [
        "acp"
      ]
    }
  }
}
```

**Air · Nexus (OpenCode)**

```
nexus/team-chat
```

</details>

<details><summary>Responses · Base URL http://127.0.0.1:8086/v1</summary>

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**~/.config/opencode/opencode.json**

```json
{
  "$schema": "https://opencode.ai/config.json",
  "providers": {
    "nexus-responses": {
      "name": "Nexus",
      "env": [
        "NEXUS_API_KEY"
      ],
      "package": "@opencode/ai/providers/openai-compatible/responses",
      "settings": {
        "baseURL": "http://127.0.0.1:8086/v1"
      },
      "models": {
        "team-chat": {
          "name": "team-chat"
        }
      }
    }
  }
}
```

**Air · acp.json**

```json
{
  "agent_servers": {
    "Nexus (OpenCode)": {
      "command": "opencode",
      "args": [
        "acp"
      ]
    }
  }
}
```

**Air · Nexus (OpenCode)**

```
nexus-responses/team-chat
```

</details>

<details><summary>Messages · Base URL http://127.0.0.1:8086/anthropic/v1</summary>

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**~/.config/opencode/opencode.json**

```json
{
  "$schema": "https://opencode.ai/config.json",
  "providers": {
    "nexus-anthropic": {
      "name": "Nexus",
      "env": [
        "NEXUS_API_KEY"
      ],
      "package": "@opencode/ai/providers/anthropic-compatible",
      "settings": {
        "baseURL": "http://127.0.0.1:8086/anthropic/v1"
      },
      "models": {
        "team-chat": {
          "name": "team-chat"
        }
      }
    }
  }
}
```

**Air · acp.json**

```json
{
  "agent_servers": {
    "Nexus (OpenCode)": {
      "command": "opencode",
      "args": [
        "acp"
      ]
    }
  }
}
```

**Air · Nexus (OpenCode)**

```
nexus-anthropic/team-chat
```

</details>

Air 独立版在其配置目录下读取 acp.json，JetBrains IDE 中的 Air 使用 ~/.jetbrains/acp.json。找不到 opencode 时填可执行文件的绝对路径。选新增的 Agent 和模型。

在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。

<a id="kiro-crew"></a>

### Kiro Crew

**维护中**　kirodotdev/KiroCrew 在 2026-12-27 有公开提交。 [状态依据 ↗](https://github.com/kirodotdev/KiroCrew/commit/8886210df0a4fc504f8dbe16b21aa216ad98293b)

先为本机 OpenCode 2.x 配置 Nexus，确保 Crew 的进程能读到密钥。到 Settings → Agent Harness 选 OpenCode，或合并下方配置。在新会话选对应模型。 [配置参考 ↗](https://github.com/kirodotdev/KiroCrew/blob/main/docs/guides/local-and-hosted-models.md)

<details><summary>Chat · Base URL http://127.0.0.1:8086/v1</summary>

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**~/.config/opencode/opencode.json**

```json
{
  "$schema": "https://opencode.ai/config.json",
  "providers": {
    "nexus": {
      "name": "Nexus",
      "env": [
        "NEXUS_API_KEY"
      ],
      "package": "@opencode/ai/providers/openai-compatible",
      "settings": {
        "baseURL": "http://127.0.0.1:8086/v1"
      },
      "models": {
        "team-chat": {
          "name": "team-chat"
        }
      }
    }
  }
}
```

**~/.kiro/crew/config.json**

```json
{
  "agent": {
    "acp_backend": "opencode"
  }
}
```

**Kiro Crew · OpenCode**

```
nexus/team-chat
```

</details>

<details><summary>Responses · Base URL http://127.0.0.1:8086/v1</summary>

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**~/.config/opencode/opencode.json**

```json
{
  "$schema": "https://opencode.ai/config.json",
  "providers": {
    "nexus-responses": {
      "name": "Nexus",
      "env": [
        "NEXUS_API_KEY"
      ],
      "package": "@opencode/ai/providers/openai-compatible/responses",
      "settings": {
        "baseURL": "http://127.0.0.1:8086/v1"
      },
      "models": {
        "team-chat": {
          "name": "team-chat"
        }
      }
    }
  }
}
```

**~/.kiro/crew/config.json**

```json
{
  "agent": {
    "acp_backend": "opencode"
  }
}
```

**Kiro Crew · OpenCode**

```
nexus-responses/team-chat
```

</details>

<details><summary>Messages · Base URL http://127.0.0.1:8086/anthropic/v1</summary>

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**~/.config/opencode/opencode.json**

```json
{
  "$schema": "https://opencode.ai/config.json",
  "providers": {
    "nexus-anthropic": {
      "name": "Nexus",
      "env": [
        "NEXUS_API_KEY"
      ],
      "package": "@opencode/ai/providers/anthropic-compatible",
      "settings": {
        "baseURL": "http://127.0.0.1:8086/anthropic/v1"
      },
      "models": {
        "team-chat": {
          "name": "team-chat"
        }
      }
    }
  }
}
```

**~/.kiro/crew/config.json**

```json
{
  "agent": {
    "acp_backend": "opencode"
  }
}
```

**Kiro Crew · OpenCode**

```
nexus-anthropic/team-chat
```

</details>

仅适用于 Kiro Crew。Kiro IDE 和 kiro-cli 的内置模型菜单不同。已有会话保留原后端，成员助手另查 member_acp_backend。

在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。

<a id="t3-code"></a>

### T3 Code

**维护中**　pingdotgg/t3code 在 2026-12-27 有公开提交。 [状态依据 ↗](https://github.com/pingdotgg/t3code/commit/c2d370b4573907da8ab8be464a534bc248e15cf9)

在 T3 Code 的提供方设置新增 Claude Agent 实例，给该实例添加以下环境变量和自定义模型。新建会话并选中此实例下的模型。 [配置参考 ↗](https://github.com/yetone/magpie/blob/78e6cd318f2bd1eca4d45713e154dbd623a5a678/internal/agent/t3code.go)

<details><summary>Messages · Base URL http://127.0.0.1:8086/anthropic</summary>

**Claude Agent · Environment**

```
ANTHROPIC_BASE_URL    http://127.0.0.1:8086/anthropic
ANTHROPIC_AUTH_TOKEN  YOUR_NEXUS_KEY
```

**Custom models · slug**

```
team-chat
```

</details>

检查本机 Claude Code 设置和实例启动参数是否另设了地址。Codex 实例另走 Responses。

在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。

## 应用与 SDK

<a id="dify"></a>

### Dify

**维护中**　langgenius/dify 在 2026-12-27 有公开提交。 [状态依据 ↗](https://github.com/langgenius/dify/commit/a31860de73d52846e7837e732551d15a048bd5c7)

在模型供应商安装 OpenAI-API-compatible 插件，添加 LLM，选择 Chat 模式并逐个配置模型。保存后在工作流或 Agent 中选用。 [配置参考 ↗](https://github.com/langgenius/dify-official-plugins/blob/main/models/openai_api_compatible/provider/openai_api_compatible.yaml)

<details><summary>Chat · Base URL http://127.0.0.1:8086/v1</summary>

**OpenAI-API-compatible**

```
Model Type     LLM
Mode           Chat
API Type       Chat Completions API (/chat/completions)
Model Name     team-chat
API Base URL   http://127.0.0.1:8086/v1
API Key        YOUR_NEXUS_KEY
```

</details>

<details><summary>Responses · Base URL http://127.0.0.1:8086/v1</summary>

**OpenAI-API-compatible**

```
Model Type     LLM
Mode           Chat
API Type       Responses API (/responses)
Model Name     team-chat
API Base URL   http://127.0.0.1:8086/v1
API Key        YOUR_NEXUS_KEY
```

</details>

地址须能从插件所在的容器或服务器访问。保存时可能发起计费验证请求。

在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。

<a id="magpie"></a>

### Magpie

**维护中**　yetone/magpie 在 2026-12-27 有公开提交。 [状态依据 ↗](https://github.com/yetone/magpie/commit/e004e9cb47af3602f4cc5a61962a393b86552b27)

已用 Magpie 管理客户端时，可将 Nexus 作为自定义 API 提供方。下方命令会在本机保存提供方，再在 Magpie 中把目标 Agent 指向该模型。 [配置参考 ↗](https://github.com/yetone/magpie/blob/78e6cd318f2bd1eca4d45713e154dbd623a5a678/internal/cli/providers_cli.go#L1588-L1604)

<details><summary>Chat · Base URL http://127.0.0.1:8086/v1</summary>

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**Shell**

```bash
magpie provider add Nexus url='http://127.0.0.1:8086/v1' key="$NEXUS_API_KEY" models='team-chat'
```

</details>

<details><summary>Responses · Base URL http://127.0.0.1:8086/v1</summary>

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**Shell**

```bash
magpie provider add Nexus responses='http://127.0.0.1:8086/v1' key="$NEXUS_API_KEY" models='team-chat'
```

</details>

<details><summary>Messages · Base URL http://127.0.0.1:8086/anthropic</summary>

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**Shell**

```bash
magpie provider add Nexus anthropic='http://127.0.0.1:8086/anthropic' key="$NEXUS_API_KEY" models='team-chat'
```

</details>

<details><summary>Gemini · Base URL http://127.0.0.1:8086/v1beta</summary>

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**Shell**

```bash
magpie provider add Nexus gemini='http://127.0.0.1:8086/v1beta' key="$NEXUS_API_KEY" models='team-chat'
```

Magpie 的 gemini 参数需要包含 /v1beta。

</details>

只需直连时直接使用对应客户端模板。避免让 Nexus 再转回同一个 Magpie 网关。命令运行时密钥可能对本机进程可见。

在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。

<a id="cc-switch"></a>

### CC Switch

**维护中**　farion1231/cc-switch 在 2026-12-27 有公开提交。 [状态依据 ↗](https://github.com/farion1231/cc-switch/commit/4a826e11550e9b7a3341d9f7e116bad205d5f534)

选对应应用，新增自定义供应商，逐项填写。让应用直接请求 Nexus。已用 CC Switch 管理时，避免同时手改同一份配置。 [配置参考 ↗](https://github.com/farion1231/cc-switch/tree/26cc203eb4d62653b9d20ced1c90cf8864008b1b/src/config)

<details><summary>Messages · Base URL http://127.0.0.1:8086/anthropic</summary>

**Claude Code · Messages**

```
ANTHROPIC_BASE_URL    http://127.0.0.1:8086/anthropic
ANTHROPIC_AUTH_TOKEN  YOUR_NEXUS_KEY
ANTHROPIC_MODEL       team-chat
```

</details>

<details><summary>Responses · Base URL http://127.0.0.1:8086/v1</summary>

**Codex · Responses**

```
base_url        http://127.0.0.1:8086/v1
OPENAI_API_KEY  YOUR_NEXUS_KEY
model           team-chat
wire_api        responses
```

</details>

<details><summary>Gemini · Base URL http://127.0.0.1:8086</summary>

**Antigravity CLI · agy**

```
Gateway URL   http://127.0.0.1:8086
API Key       YOUR_NEXUS_KEY
Wire protocol genai
Model ID      team-chat
```

在 CC Switch 里选择 Antigravity CLI 的 genai。旧版 gemini 的环境变量见 Gemini CLI 模板。

</details>

<details><summary>Chat · Base URL http://127.0.0.1:8086</summary>

**Antigravity CLI · agy**

```
Gateway URL   http://127.0.0.1:8086
API Key       YOUR_NEXUS_KEY
Wire protocol openai
Model ID      team-chat
```

在 CC Switch 里选择 Antigravity CLI 的 OpenAI Chat，地址只填根地址。

</details>

上方是表单值。切换到该供应商后重启客户端，检查最终请求路径。

在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。

<a id="cherry-studio"></a>

### Cherry Studio

**维护中**　CherryHQ/cherry-studio 在 2026-12-27 有公开提交。 [状态依据 ↗](https://github.com/CherryHQ/cherry-studio/commit/5861017d764bf473976c261b678cf58ef8764dbd)

在设置的模型服务里新增 OpenAI 兼容服务，保留版本号。获取模型列表，或手动添加下面的模型。检查请求预览只出现一次 /v1。 [配置参考 ↗](https://github.com/yetone/magpie/blob/78e6cd318f2bd1eca4d45713e154dbd623a5a678/internal/agent/cherrystudio.go)

<details><summary>Chat · Base URL http://127.0.0.1:8086/v1</summary>

**OpenAI · Chat Completions**

```
Base URL   http://127.0.0.1:8086/v1
API Key    YOUR_NEXUS_KEY
Model ID   team-chat
```

</details>

在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。

<a id="chatbox"></a>

### Chatbox

**维护中**　chatboxai/chatbox 在 2026-12-26 有公开提交。 [状态依据 ↗](https://github.com/chatboxai/chatbox/commit/1786dacffc7b6fee002c8616e4f293bebecfb5f2)

选择 OpenAI API Compatible。主机和路径分别填写，再添加模型。 [配置参考 ↗](https://chatboxai.app/en/help-center)

<details><summary>Chat · Base URL http://127.0.0.1:8086</summary>

**OpenAI API Compatible**

```
API Host   http://127.0.0.1:8086
API Path   /v1/chat/completions
API Key    YOUR_NEXUS_KEY
Model ID   team-chat
```

</details>

在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。

<a id="open-webui"></a>

### Open WebUI

**维护中**　open-webui/open-webui 在 2026-12-19 有公开提交。 [状态依据 ↗](https://github.com/open-webui/open-webui/commit/8f8ff29b4c6e869049ccc915b2d73ab5ff3f03d4)

在管理员面板的连接中添加 OpenAI 兼容连接。从运行 Open WebUI 的服务器检查地址可达性。容器内的 localhost 指向容器自身。 [配置参考 ↗](https://docs.openwebui.com/getting-started/quick-start/connect-a-provider/starting-with-openai-compatible/)

<details><summary>Chat · Base URL http://127.0.0.1:8086/v1</summary>

**Admin → Settings → Connections**

```
Base URL   http://127.0.0.1:8086/v1
API Key    YOUR_NEXUS_KEY
Model ID   team-chat
```

</details>

在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。

<a id="custom"></a>

### Custom API

**通用模板**　通用 HTTP 配置，无独立客户端生命周期。

其他支持自定义地址的工具可按其实际协议填入下方值。Base URL 和完整请求 URL 二选一。若工具只有厂商密钥栏，先确认能否配置地址。

<details><summary>Chat · Base URL http://127.0.0.1:8086/v1</summary>

**OpenAI Chat Completions**

```
Base URL   http://127.0.0.1:8086/v1
API Key    YOUR_NEXUS_KEY
Model ID   team-chat
POST URL   http://127.0.0.1:8086/v1/chat/completions
Auth       Authorization: Bearer
```

</details>

<details><summary>Responses · Base URL http://127.0.0.1:8086/v1</summary>

**OpenAI Responses**

```
Base URL   http://127.0.0.1:8086/v1
API Key    YOUR_NEXUS_KEY
Model ID   team-chat
POST URL   http://127.0.0.1:8086/v1/responses
Auth       Authorization: Bearer
```

</details>

<details><summary>Messages · Base URL http://127.0.0.1:8086/anthropic</summary>

**Anthropic Messages**

```
Base URL   http://127.0.0.1:8086/anthropic
API Key    YOUR_NEXUS_KEY
Model ID   team-chat
POST URL   http://127.0.0.1:8086/anthropic/v1/messages
Auth       x-api-key
Version    anthropic-version: 2023-06-01
```

</details>

<details><summary>Gemini · Base URL http://127.0.0.1:8086</summary>

**Gemini API**

```
Base URL   http://127.0.0.1:8086
API Key    YOUR_NEXUS_KEY
Model ID   team-chat
POST URL   http://127.0.0.1:8086/v1beta/models/team-chat:generateContent
Auth       x-goog-api-key
```

流式客户端将 :generateContent 改为 :streamGenerateContent。

</details>

在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。

<a id="sdk"></a>

### Python SDK

**通用模板**　按协议选择对应的 Python 包，版本分别核对。

使用所选协议的 Python 客户端。先在同一个终端导出密钥，再运行代码。

<details><summary>Chat · Base URL http://127.0.0.1:8086/v1</summary>

使用 [openai](https://github.com/openai/openai-python)。

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**Python · Chat**

```python
import os
from openai import OpenAI

client = OpenAI(base_url="http://127.0.0.1:8086/v1", api_key=os.environ["NEXUS_API_KEY"])
print(client.chat.completions.create(model="team-chat", messages=[{"role":"user","content":"Reply OK"}]).choices[0].message.content)
```

</details>

<details><summary>Responses · Base URL http://127.0.0.1:8086/v1</summary>

使用 [openai](https://github.com/openai/openai-python)。

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**Python · Responses**

```python
import os
from openai import OpenAI

client = OpenAI(base_url="http://127.0.0.1:8086/v1", api_key=os.environ["NEXUS_API_KEY"])
print(client.responses.create(model="team-chat", input="Reply OK").output_text)
```

</details>

<details><summary>Messages · Base URL http://127.0.0.1:8086/anthropic</summary>

使用 [anthropic](https://github.com/anthropics/anthropic-sdk-python)。

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**Python · Messages**

```python
import os
import anthropic

client = anthropic.Anthropic(base_url="http://127.0.0.1:8086/anthropic", api_key=os.environ["NEXUS_API_KEY"])
print(client.messages.create(model="team-chat", max_tokens=512, messages=[{"role":"user","content":"Reply OK"}]).content[0].text)
```

</details>

<details><summary>Gemini · Base URL http://127.0.0.1:8086</summary>

使用 [google-genai](https://github.com/googleapis/python-genai)。

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**Python · Gemini**

```python
import os
from google import genai
from google.genai import types

client = genai.Client(api_key=os.environ["NEXUS_API_KEY"], http_options=types.HttpOptions(base_url="http://127.0.0.1:8086", api_version="v1beta"))
print(client.models.generate_content(model="team-chat", contents="Reply OK").text)
```

</details>

<a id="langchain"></a>

### LangChain

**维护中**　LangChain 主仓库在 2026 年 12 月仍有更新，集成包需单独核对版本。 [状态依据 ↗](https://github.com/langchain-ai/langchain/commit/adbc3bf6c97ff3c49840b1c7a2f23cf588962f38)

安装 langchain-openai。在运行 Python 的终端导出密钥。 [配置参考 ↗](https://docs.langchain.com/oss/python/integrations/chat/openai)

<details><summary>Chat · Base URL http://127.0.0.1:8086/v1</summary>

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**Python · langchain-openai**

```python
import os
from langchain_openai import ChatOpenAI

llm = ChatOpenAI(base_url="http://127.0.0.1:8086/v1", api_key=os.environ["NEXUS_API_KEY"], model="team-chat", use_responses_api=False)
print(llm.invoke("Reply OK").content)
```

</details>

<a id="pkm-app"></a>

### pkm-app

**维护中**　项目内的高频客户端。优先回归策略对话、检索和本地重排。

在「设置 → 连接 Gateway」填写根地址和命名密钥。按工作区需要授权 pkm-* 别名，确认所选模型和工作区配置一致。命令行可用以下环境变量。

<details><summary>Chat · Base URL http://127.0.0.1:8086</summary>

**Shell**

```bash
export GATEWAY_URL='http://127.0.0.1:8086'
export PKM_GATEWAY_KEY='YOUR_NEXUS_KEY'
pkm serve --workspace "$LOCALKB_ROOT/dedao" --vault "$PKM_VAULT"
```

</details>

私有 API 走 /v1/policies/openai-api/chat/completions。标准云端对话用 /v1/policies/text-chat/models 查目录，再发往 /v1/policies/text-chat/chat/completions。此处只预演普通对话，策略权限需在 PKM 内验证。需要本地重排时，单独核对 pkm-rerank 的授权和固定后端。

在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。

## 旧版与兼容

<a id="gemini-cli"></a>

### Gemini CLI · gemini

**迁移中**　个人免费及 Google AI Pro / Ultra 已迁至 agy。企业和部分原有付费 API / Vertex 场景仍可用，仓库仍有更新。 [状态依据 ↗](https://github.com/google-gemini/gemini-cli#gemini-cli) · 另见 [Antigravity CLI · agy](#agy)

已有 gemini 用户可沿用 API Key 模式。Google 已将个人用户迁往 Antigravity CLI，新接入请选 agy。这里的地址只填根地址。 [配置参考 ↗](https://github.com/google-gemini/gemini-cli#gemini-cli)

<details><summary>Gemini · Base URL http://127.0.0.1:8086</summary>

**~/.gemini/.env**

```dotenv
GOOGLE_GEMINI_BASE_URL=http://127.0.0.1:8086
GEMINI_API_KEY=YOUR_NEXUS_KEY
```

**~/.gemini/settings.json**

```json
{
  "security": {
    "auth": {
      "selectedType": "gemini-api-key"
    }
  },
  "model": {
    "name": "team-chat"
  }
}
```

**验证**

```bash
gemini -m 'team-chat' -p "Reply OK"
```

</details>

流式请求使用 :streamGenerateContent。若辅助任务单独请求内置模型，请在请求记录里查出名称，再检查别名和密钥权限。

<a id="roo-code"></a>

### Roo Code

**已退役**　官方于 2026-05-15 结束扩展、Cloud 和 Router 支持。仅供查阅存量配置。 [状态依据 ↗](https://github.com/RooCodeInc/Roo-Code-Docs/blob/main/docs/sunset.md) · 另见 [Cline · VS Code](#cline)

仅供仍可运行的旧版扩展。在提供方设置选择 OpenAI Compatible，填入下方字段，在本地会话验证。 [配置参考 ↗](https://github.com/RooCodeInc/Roo-Code-Docs/blob/main/docs/sunset.md)

<details><summary>Chat · Base URL http://127.0.0.1:8086/v1</summary>

**OpenAI Compatible**

```
Base URL   http://127.0.0.1:8086/v1
API Key    YOUR_NEXUS_KEY
Model ID   team-chat
```

</details>

官方于 2026 年 5 月 15 日结束支持，Cloud 和 Router 已停运。新接入可选 Cline。

在客户端选择该模型并发送「回复 OK」，核对这把密钥的最近请求。

<a id="cline-cli-v2"></a>

### Cline CLI 2.x

**旧版兼容**　只适用于旧版 2.x 参数。当前 CLI 另有模板。 [状态依据 ↗](https://github.com/cline/cline/blob/main/apps/cli/CHANGELOG.md) · 另见 [Cline CLI 3.x](#cline-cli)

适用于 cline auth --help 中包含 --baseurl 的 2.x 版本。先在专用终端导出密钥，下方 auth 命令会更改当前 Cline 的提供方和模型设置。 [配置参考 ↗](https://github.com/cline/cline/tree/v2.11.0-cli)

<details><summary>Chat · Base URL http://127.0.0.1:8086/v1</summary>

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**Shell**

```bash
cline auth --provider openai --apikey "$NEXUS_API_KEY" --baseurl 'http://127.0.0.1:8086/v1' --modelid 'team-chat'
```

**验证**

```bash
cline --plan "Reply OK"
```

</details>

openai 是此版本的兼容入口。命令运行时密钥可能对本机进程可见。

<a id="opencode-v1"></a>

### OpenCode 1.x

**旧版兼容**　仅兼容 provider / npm 配置。2.x 使用 providers 和 package。 [状态依据 ↗](https://opencode.ai/docs/providers/) · 另见 [OpenCode 2.x](#opencode)

仅用于使用 provider 和 npm 的旧版。将条目合并到已有配置，升级后请切换到 2.x 模板。 [配置参考 ↗](https://opencode.ai/docs/migrate-v1/)

<details><summary>Chat · Base URL http://127.0.0.1:8086/v1</summary>

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**~/.config/opencode/opencode.json**

```json
{
  "$schema": "https://opencode.ai/config.json",
  "provider": {
    "nexus": {
      "npm": "@ai-sdk/openai-compatible",
      "name": "Nexus",
      "options": {
        "baseURL": "http://127.0.0.1:8086/v1",
        "apiKey": "{env:NEXUS_API_KEY}"
      },
      "models": {
        "team-chat": {
          "name": "team-chat"
        }
      }
    }
  }
}
```

**验证**

```bash
opencode run -m 'nexus/team-chat' 'Reply OK'
```

</details>

<a id="qwen-code-v0"></a>

### Qwen Code 0.x

**旧版兼容**　仅供仍读 modelProviders 的版本。1.x 使用 providers。 [状态依据 ↗](https://qwenlm.github.io/qwen-code-docs/en/users/configuration/model-providers/) · 另见 [Qwen Code 1.x](#qwen-code)

适用于使用 modelProviders 的版本。将模型条目追加到 openai 数组。使用 providers 的版本请选 1.x。 [配置参考 ↗](https://qwenlm.github.io/qwen-code-docs/en/users/configuration/model-providers/)

<details><summary>Chat · Base URL http://127.0.0.1:8086/v1</summary>

**Shell**

```bash
export NEXUS_API_KEY='YOUR_NEXUS_KEY'
```

**~/.qwen/settings.json**

```json
{
  "modelProviders": {
    "openai": [
      {
        "id": "team-chat",
        "name": "team-chat",
        "baseUrl": "http://127.0.0.1:8086/v1",
        "envKey": "NEXUS_API_KEY"
      }
    ]
  },
  "model": {
    "name": "team-chat",
    "baseUrl": "http://127.0.0.1:8086/v1"
  },
  "security": {
    "auth": {
      "selectedType": "openai"
    }
  }
}
```

**验证**

```bash
qwen -p "Reply OK"
```

</details>
