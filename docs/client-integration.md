# 客户端接入指南：把常见 Harness 接到 Nexus

> 本文由 `scripts/render_client_guide.mjs` 从 `/ui` 的「客户端接入」数据（`internal/ui/assets/connect-guide.js`）生成，修改请改数据后重新运行脚本。
> 示例中 `http://<nexus-host>:8086` 换成实例地址（pn51 为 `http://192.168.1.60:8086`），`sk-nx-你的客户端密钥` 换成在「客户端接入 → 客户端密钥」签发的密钥，`pkm-chat` 换成 `GET /v1/models` 中的模型或路由别名。
> 控制台里的同一份指南会自动填入当前实例地址、密钥与所选模型。

## 通用 SOP

1. 为每个客户端签发一把命名密钥（名称即客户端名，按需限定可用模型与后端）。「请求与用量」可按密钥名筛选。
2. 按客户端使用的协议选入口：OpenAI Chat / Responses 用 `http://<nexus-host>:8086/v1`，Anthropic Messages 用 `http://<nexus-host>:8086/anthropic`，Gemini 用 `http://<nexus-host>:8086`（客户端自己拼 `/v1beta/...`）。跨协议使用工具、推理或联网搜索前，请验证所选模型和客户端。
3. 模型名从 `GET http://<nexus-host>:8086/v1/models` 取，或用「路由」里的公开别名（如 `pkm-chat`），不要在客户端里写死上游模型名；换后端只改路由。
4. 把 Nexus 作为一个新增提供方加进客户端，保留原有提供方；回退只需切回，不必改回配置。
5. 先用下方 curl 验证密钥与模型，再在客户端里发一句话，到「请求与用量」确认出现该请求、实际后端与上游模型。
6. pn51 走局域网明文 HTTP，密钥会以明文传输：只在可信局域网或 Tailscale 内使用；云端产品（如 Cursor）需要公网 HTTPS 才能访问，不要为此直接暴露端口。

## 入口速查

| 协议 | Base URL | 认证头 |
| --- | --- | --- |
| OpenAI Chat Completions / Responses / Embeddings / Rerank | `http://<nexus-host>:8086/v1` | `Authorization: Bearer <key>` |
| Anthropic Messages | `http://<nexus-host>:8086/anthropic`（也可直接 `http://<nexus-host>:8086/v1/messages`） | `x-api-key: <key>` 或 Bearer |
| Gemini（generateContent / streamGenerateContent / countTokens / embedContent） | `http://<nexus-host>:8086`（客户端拼 `/v1beta/models/...`） | `x-goog-api-key: <key>` 或 `?key=` |
| 私有问答策略入口（官方 OpenAI、store:false） | `http://<nexus-host>:8086/v1/policies/openai-api/chat/completions` | Bearer |

另有 `POST /v1/messages/count_tokens`（Anthropic、Gemini 由上游计数，其他后端为估算值）和 `POST /v1/responses/compact`（仅 OpenAI 后端）。不提供 `/v1/images/*`、`/v1/audio/*`。

## Claude Code

协议：Anthropic Messages · /anthropic

配置位置：~/.claude/settings.json（或项目内 .claude/settings.json）的 env

1. 签发名为 claude-code 的密钥。
2. 把下面的 env 合并进 settings.json；所有模型变量都指向 Nexus 的模型，子代理与后台的小模型调用才不会落到别处。
3. 重启 Claude Code，运行验证命令，在「请求与用量」看到 POST /anthropic/v1/messages。

**settings.json**

```json
{
  "env": {
    "ANTHROPIC_BASE_URL": "http://<nexus-host>:8086/anthropic",
    "ANTHROPIC_AUTH_TOKEN": "sk-nx-你的客户端密钥",
    "ANTHROPIC_MODEL": "pkm-chat",
    "ANTHROPIC_DEFAULT_OPUS_MODEL": "pkm-chat",
    "ANTHROPIC_DEFAULT_SONNET_MODEL": "pkm-chat",
    "ANTHROPIC_DEFAULT_HAIKU_MODEL": "pkm-chat",
    "CLAUDE_CODE_SUBAGENT_MODEL": "pkm-chat"
  }
}
```

**验证**

```bash
claude -p "回复 OK"
```

注意：
- 上下文用量走 /v1/messages/count_tokens：后端是 Anthropic 或 Gemini 时由上游计数，其他后端返回估算值（响应头 X-Nexus-Token-Count: estimated）。
- 后端是 Anthropic 时自动加 cache_control；其他后端由 Nexus 翻译 tool use 与 thinking。

## Codex CLI

协议：OpenAI Responses · /v1

配置位置：~/.codex/config.toml，密钥放环境变量

1. 签发名为 codex 的密钥，并在 shell 配置里 export NEXUS_API_KEY。
2. 在 config.toml 加 [model_providers.nexus] 表并设 model_provider = "nexus"；表与这一行要一起写、一起删，否则 Codex 无法加载配置。
3. 运行验证命令，在「请求与用量」看到 POST /v1/responses。

**~/.zshrc**

```bash
export NEXUS_API_KEY="sk-nx-你的客户端密钥"
```

**~/.codex/config.toml**

```toml
model = "pkm-chat"
model_provider = "nexus"

[model_providers.nexus]
name = "Nexus"
base_url = "http://<nexus-host>:8086/v1"
env_key = "NEXUS_API_KEY"
wire_api = "responses"
```

**验证**

```bash
codex exec "回复 OK"
```

注意：
- OpenAI、Ollama、OpenRouter、DeepSeek、AMD 后端原样透传 Responses；其他后端由 Nexus 翻译，previous_response_id 在本地展开历史。
- Codex 每次请求都带联网搜索工具；所用模型的后端都不支持搜索时，Nexus 去掉这个工具再转发，并在请求详情里标明。
- /v1/responses/compact（服务端压缩）只有 OpenAI 后端支持；其他后端返回 400 compact_not_supported，由客户端自己总结或开新会话。

## Gemini CLI

协议：Gemini API · /v1beta

配置位置：~/.gemini/.env 与 ~/.gemini/settings.json

1. 签发名为 gemini-cli 的密钥。
2. 写入 .env，把认证方式设为 Gemini API Key，模型设为 Nexus 的模型。
3. 运行验证命令，在「请求与用量」看到 :streamGenerateContent。

**~/.gemini/.env**

```bash
GOOGLE_GEMINI_BASE_URL=http://<nexus-host>:8086
GEMINI_API_KEY=sk-nx-你的客户端密钥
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
    "name": "pkm-chat"
  }
}
```

**验证**

```bash
gemini -p "回复 OK"
```

注意：
- Gemini CLI 的部分内部调用会用它自带的 Gemini 模型名；若这些名字在 Nexus 不可用，在「路由」里把它们绑定到实际模型。

## OpenCode

协议：OpenAI Chat · /v1

配置位置：~/.config/opencode/opencode.json（或项目根目录 opencode.json）

1. 签发名为 opencode 的密钥，export NEXUS_API_KEY。
2. 在 provider 下加 nexus（@ai-sdk/openai-compatible），models 里列出要用的模型。
3. 用 /models 选 nexus 下的模型，或运行验证命令。

**opencode.json**

```json
{
  "$schema": "https://opencode.ai/config.json",
  "provider": {
    "nexus": {
      "npm": "@ai-sdk/openai-compatible",
      "name": "Nexus",
      "options": {
        "baseURL": "http://<nexus-host>:8086/v1",
        "apiKey": "{env:NEXUS_API_KEY}"
      },
      "models": {
        "pkm-chat": {
          "name": "pkm-chat"
        }
      }
    }
  },
  "model": "nexus/pkm-chat"
}
```

**验证**

```bash
opencode run -m nexus/pkm-chat "回复 OK"
```

## Hermes Agent

协议：OpenAI Chat / Responses · /v1

配置位置：当前 Hermes profile 的 config.yaml 和 .env（默认 ~/.hermes/）

1. 为 Hermes 签发命名密钥。每个独立运行的 profile 可用自己的密钥。
2. 将所需条目合并到 providers，设置 .env，再运行 hermes model 选择 Nexus Chat 或 Nexus Responses。
3. 发一条测试消息，在「请求与用量」里核对密钥名、请求路径和实际后端。

**.env**

```bash
NEXUS_API_KEY=sk-nx-你的客户端密钥
```

**config.yaml**

```yaml
providers:
  nexus:
    name: Nexus Chat
    api: "http://<nexus-host>:8086/v1"
    key_env: NEXUS_API_KEY
    transport: chat_completions
    default_model: "pkm-chat"
    models:
      - "pkm-chat"
  nexus-responses:
    name: Nexus Responses
    api: "http://<nexus-host>:8086/v1"
    key_env: NEXUS_API_KEY
    transport: codex_responses
    default_model: "pkm-chat"
    models:
      - "pkm-chat"
```

**验证**

```bash
hermes chat -q "回复 OK" --oneshot
```

注意：
- 如果 bot、定时任务或辅助任务单独指定了模型，请在实际运行的 profile 里分别验证。

## OpenClaw

协议：OpenAI Chat / Responses · /v1

配置位置：当前 OpenClaw profile 的 openclaw.json 和 .env（默认 ~/.openclaw/）

1. 为 OpenClaw 签发命名密钥，将其写入 OpenClaw Gateway 可读取的 .env。
2. 将所需条目合并到 models.providers。Chat 用 nexus，Responses 用 nexus-responses。
3. 用 models set 选择默认模型，再发一条测试消息，在「请求与用量」里核对密钥名、请求路径和实际后端。

**.env**

```bash
NEXUS_API_KEY=sk-nx-你的客户端密钥
```

**openclaw.json**

```json
{
  "models": {
    "providers": {
      "nexus": {
        "baseUrl": "http://<nexus-host>:8086/v1",
        "api": "openai-completions",
        "apiKey": "${NEXUS_API_KEY}",
        "models": [
          {
            "id": "pkm-chat",
            "name": "pkm-chat"
          }
        ]
      },
      "nexus-responses": {
        "baseUrl": "http://<nexus-host>:8086/v1",
        "api": "openai-responses",
        "apiKey": "${NEXUS_API_KEY}",
        "models": [
          {
            "id": "pkm-chat",
            "name": "pkm-chat"
          }
        ]
      }
    }
  }
}
```

**验证**

```bash
openclaw models set 'nexus/pkm-chat'
openclaw agent --agent main --message "回复 OK"
```

注意：
- 验证 Responses 时，把命令中的 nexus/ 换成 nexus-responses/。已有会话可能固定了旧模型，可在新会话验证，或执行 /model default。
- 多后端别名的 contextWindow、maxTokens 和图片能力按候选实际支持情况填写。

## Pi Coding Agent

协议：OpenAI Chat / Responses · /v1

配置位置：~/.pi/agent/models.json（或 PI_CODING_AGENT_DIR 对应目录）

1. 为 Pi 签发命名密钥，在启动 Pi 的 shell 导出 NEXUS_API_KEY。
2. 将所需条目合并到 providers。在 /model 中选择 Chat 的 nexus 或 Responses 的 nexus-responses。
3. 发一条测试消息，在「请求与用量」里核对密钥名、请求路径和实际后端。

**shell**

```bash
export NEXUS_API_KEY='sk-nx-你的客户端密钥'
```

**models.json**

```json
{
  "$schema": "https://pi.dev/schemas/models.schema.json",
  "providers": {
    "nexus": {
      "baseUrl": "http://<nexus-host>:8086/v1",
      "api": "openai-completions",
      "apiKey": "$NEXUS_API_KEY",
      "models": [
        {
          "id": "pkm-chat",
          "name": "pkm-chat"
        }
      ]
    },
    "nexus-responses": {
      "baseUrl": "http://<nexus-host>:8086/v1",
      "api": "openai-responses",
      "apiKey": "$NEXUS_API_KEY",
      "models": [
        {
          "id": "pkm-chat",
          "name": "pkm-chat"
        }
      ]
    }
  }
}
```

**验证**

```bash
pi --model 'nexus/pkm-chat' --print "回复 OK"
```

注意：
- 验证 Responses 时，把命令中的 nexus/ 换成 nexus-responses/。按实际路由填写模型的推理能力和上下文上限。

## Cline / Roo Code

协议：OpenAI Chat · /v1

配置位置：VS Code 扩展设置面板

1. 签发名为 cline（或 roo-code）的密钥。
2. API Provider 选 OpenAI Compatible，填 Base URL、API Key 与 Model ID。
3. 在扩展里发一句话，确认「请求与用量」出现请求。

**Settings**

```
API Provider: OpenAI Compatible
Base URL:     http://<nexus-host>:8086/v1
API Key:      sk-nx-你的客户端密钥
Model ID:     pkm-chat
```

**验证**

```bash
curl -s "http://<nexus-host>:8086/v1/chat/completions" \
  -H "Authorization: Bearer sk-nx-你的客户端密钥" \
  -H "Content-Type: application/json" \
  -d '{"model":"pkm-chat","messages":[{"role":"user","content":"回复 OK"}]}'
```

注意：
- 模型的上下文窗口与是否支持图片请按实际后端填写，扩展据此截断上下文。

## Continue

协议：OpenAI Chat · /v1

配置位置：~/.continue/config.yaml

1. 签发名为 continue 的密钥。
2. 在 models 里加 provider: openai 的条目，apiBase 指向 Nexus；嵌入与重排可分别用 Nexus 的向量、重排模型。

**config.yaml**

```yaml
name: nexus
version: 1.0.0
schema: v1
models:
  - name: Nexus pkm-chat
    provider: openai
    model: pkm-chat
    apiBase: http://<nexus-host>:8086/v1
    apiKey: sk-nx-你的客户端密钥
    roles: [chat, edit, apply]
  - name: Nexus embed
    provider: openai
    model: pkm-embed
    apiBase: http://<nexus-host>:8086/v1
    apiKey: sk-nx-你的客户端密钥
    roles: [embed]
```

**验证**

```bash
curl -s "http://<nexus-host>:8086/v1/chat/completions" \
  -H "Authorization: Bearer sk-nx-你的客户端密钥" \
  -H "Content-Type: application/json" \
  -d '{"model":"pkm-chat","messages":[{"role":"user","content":"回复 OK"}]}'
```

## Aider

协议：OpenAI Chat · /v1

配置位置：环境变量或 ~/.aider.conf.yml

1. 签发名为 aider 的密钥。
2. 设置 OPENAI_API_BASE 与 OPENAI_API_KEY，模型名加 openai/ 前缀。

**shell**

```bash
export OPENAI_API_BASE="http://<nexus-host>:8086/v1"
export OPENAI_API_KEY="sk-nx-你的客户端密钥"
aider --model openai/pkm-chat
```

**验证**

```bash
curl -s "http://<nexus-host>:8086/v1/chat/completions" \
  -H "Authorization: Bearer sk-nx-你的客户端密钥" \
  -H "Content-Type: application/json" \
  -d '{"model":"pkm-chat","messages":[{"role":"user","content":"回复 OK"}]}'
```

注意：
- Aider 不认识的模型名会提示缺少元数据，可忽略或在 .aider.model.metadata.json 里补上下文窗口。

## Cherry Studio / Chatbox / Open WebUI

协议：OpenAI Chat · /v1

配置位置：各应用的模型服务设置

1. 每个应用签发一把密钥（cherry-studio、chatbox、open-webui）。
2. 新增 OpenAI 类型的提供方，填地址与密钥，点「获取模型」从 /v1/models 拉取列表。

**Cherry Studio**

```
类型 / Type:   OpenAI
API 地址 / Host: http://<nexus-host>:8086
API 密钥 / Key:  sk-nx-你的客户端密钥
```

**Chatbox**

```
模型提供方 / Provider: OpenAI API Compatible
API Host: http://<nexus-host>:8086
API Path: /v1/chat/completions
API Key:  sk-nx-你的客户端密钥
```

**Open WebUI**

```
Admin Settings → Connections → OpenAI API
URL: http://<nexus-host>:8086/v1
Key: sk-nx-你的客户端密钥
```

**验证**

```bash
curl -s "http://<nexus-host>:8086/v1/chat/completions" \
  -H "Authorization: Bearer sk-nx-你的客户端密钥" \
  -H "Content-Type: application/json" \
  -d '{"model":"pkm-chat","messages":[{"role":"user","content":"回复 OK"}]}'
```

注意：
- Cherry Studio 会自动在地址后加 /v1，填根地址即可；Open WebUI 要填到 /v1。

## Cursor

协议：OpenAI Chat · /v1

配置位置：Settings → Models → OpenAI API Key / Override OpenAI Base URL

1. Cursor 的请求从它的云端发出，局域网地址（如 192.168.1.60）它访问不到。
2. 只有在 Nexus 通过可信的公网 HTTPS 入口（带访问控制）提供时才这样配置；否则保留 Cursor 自带模型。

**Settings**

```
OpenAI API Key:           sk-nx-你的客户端密钥
Override OpenAI Base URL: https://<公网 HTTPS 地址>/v1
Model:                    pkm-chat
```

**验证**

```bash
curl -s "http://<nexus-host>:8086/v1/chat/completions" \
  -H "Authorization: Bearer sk-nx-你的客户端密钥" \
  -H "Content-Type: application/json" \
  -d '{"model":"pkm-chat","messages":[{"role":"user","content":"回复 OK"}]}'
```

## SDK · OpenAI / Anthropic / Google GenAI / LangChain

协议：/v1 · /anthropic · /v1beta

配置位置：应用代码

1. 按 SDK 的协议选入口，客户端名写进密钥名，便于在用量里区分。

**OpenAI Python**

```python
from openai import OpenAI

client = OpenAI(base_url="http://<nexus-host>:8086/v1", api_key="sk-nx-你的客户端密钥")
print(client.chat.completions.create(model="pkm-chat", messages=[{"role": "user", "content": "回复 OK"}]).choices[0].message.content)
```

**Anthropic Python**

```python
import anthropic

client = anthropic.Anthropic(base_url="http://<nexus-host>:8086/anthropic", api_key="sk-nx-你的客户端密钥")
print(client.messages.create(model="pkm-chat", max_tokens=256, messages=[{"role": "user", "content": "回复 OK"}]).content[0].text)
```

**Google GenAI**

```python
from google import genai
from google.genai import types

client = genai.Client(api_key="sk-nx-你的客户端密钥", http_options=types.HttpOptions(base_url="http://<nexus-host>:8086"))
print(client.models.generate_content(model="pkm-chat", contents="回复 OK").text)
```

**LangChain**

```python
from langchain_openai import ChatOpenAI

llm = ChatOpenAI(base_url="http://<nexus-host>:8086/v1", api_key="sk-nx-你的客户端密钥", model="pkm-chat")
print(llm.invoke("回复 OK").content)
```

**验证**

```bash
curl -s "http://<nexus-host>:8086/v1/chat/completions" \
  -H "Authorization: Bearer sk-nx-你的客户端密钥" \
  -H "Content-Type: application/json" \
  -d '{"model":"pkm-chat","messages":[{"role":"user","content":"回复 OK"}]}'
```

注意：
- 嵌入走 /v1/embeddings，重排走 /v1/rerank（Cohere / Jina 风格客户端也可用不带 /v1 的 /rerank）。

## pkm-app

协议：OpenAI Chat · /v1

配置位置：桌面端「设置 → 连接 Gateway」，或命令行环境变量

1. 签发名为 pkm-app 的密钥，只放行 pkm-* 别名。
2. 桌面端填地址与密钥（存入钥匙串）；命令行用下面的环境变量。

**shell**

```bash
export GATEWAY_URL="http://<nexus-host>:8086"
export PKM_GATEWAY_KEY="sk-nx-你的客户端密钥"
pkm serve --workspace "$LOCALKB_ROOT/dedao" --vault "$PKM_VAULT"
```

**验证**

```bash
curl -s "http://<nexus-host>:8086/v1/chat/completions" \
  -H "Authorization: Bearer sk-nx-你的客户端密钥" \
  -H "Content-Type: application/json" \
  -d '{"model":"pkm-chat","messages":[{"role":"user","content":"回复 OK"}]}'
```

注意：
- pkm-app 的隐私档位「私有 API」走 /v1/policies/openai-api/chat/completions（store:false）。
