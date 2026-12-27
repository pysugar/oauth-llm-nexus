# OAuth-LLM-Nexus

[![Release](https://img.shields.io/github/v/release/pysugar/oauth-llm-nexus)](https://github.com/pysugar/oauth-llm-nexus/releases)
[![Go](https://img.shields.io/badge/Go-1.24+-00ADD8?logo=go)](https://go.dev)
[![License](https://img.shields.io/badge/license-Sustainable%20Use-green.svg)](LICENSE)

**OAuth-LLM-Nexus** manages registered LLM API providers and exposes OpenAI Chat Completions, OpenAI Responses, Anthropic Messages and Gemini through one gateway. Configure upstream API keys or a local backend, then give each client a Nexus key.

## ✨ Features

-   **Multi-Protocol Support**:
    -   **OpenAI Compatible**: `/v1/chat/completions`, `/v1/responses` (Works with Cursor, Open WebUI, etc.)
    -   **Anthropic Compatible**: `/anthropic/v1/messages`, `/v1/messages` (Works with Claude Code, Aider, etc.)
    -   **Gemini API Unified / Transparent Proxy**: `/v1beta/models/*` (Works natively or translated across any backend)
    -   **Vertex AI Transparent Proxy**: `/v1/publishers/google/models/*` (server-side Vertex key injection)
-   **Multi-Backend API Aggregation & Runtime Switching**: Aggregate **OpenAI**, **OpenRouter**, **NVIDIA NIM**, **AMD Radeon Token Factory**, **Ollama**, **DeepSeek API**, and **Google Gemini API** behind any of the 4 client protocols (`config/providers.yaml`), with sticky multi-key rotation, adaptive cooldown, ordered failover or pinned policy, and instant Dashboard / API backend switching (`docs/design_proposals/api-aggregation-gateway.md`).
-   **Unified Retrieval APIs**: `/v1/embeddings` (OpenAI-compatible backends passed through, Gemini translated, `input_type` retrieval hint) and `/v1/rerank` (Cohere / Jina / Voyage body), with the same routing and failover as chat. Voyage AI preset included.
-   **Usage, Cost & Spend Caps**: A persisted usage ledger priced from [models.dev](https://models.dev) (or your own prices), a `/ui` *Overview* that lists what needs attention, a *Requests & Usage* view that also shows every step a request took, and daily/monthly USD or token caps per client key and per upstream key.
-   **Reliable Streaming**: Replies are held until the first content (protocol-correct keepalives meanwhile), so empty, truncated or slow-starting replies fail over; truncation after commit is reported in-stream instead of as a fake finish. Per-provider `first_token_timeout`.
-   **Smarter Routing**: `failover`, `pinned`, `rotate`, `usage` (least used) and `fastest` strategies; conversations stick to the backend holding their prompt cache; image requests prefer vision models; Anthropic prompt-cache marks on translated Claude requests.
-   **Privacy Masking** (opt-in): secrets and personal data in prompts are swapped for placeholders before a request leaves the gateway and restored in the reply, streamed tool-call arguments included; fails closed. Plus declarative request transforms (`extra_body`, per-model system prompts).
-   **Per-App Client Keys**: Named keys with provider/model allowlists (e.g. keep a notes app on local or trusted backends).
-   **Smart Model Mapping**: Configurable routing from client model names to backend models via Dashboard.
-   **Console** — Manage providers, routes, usage and client keys at `/ui`.
-   **Request Monitor**: Real-time request monitoring with detailed logs, latency tracking, and error analysis.
-   **Secure**: API Key authentication for client access.
-   **Homebrew Support**: Easy installation via `brew tap` with service management.

[Client integration guide](docs/client-integration.md) · [Claude Code](docs/client-integration.md#claude-code) · [Codex](docs/client-integration.md#codex) · [Antigravity CLI](docs/client-integration.md#agy) · [OpenCode](docs/client-integration.md#opencode) · [OpenClaw](docs/client-integration.md#openclaw) · [中文](README_CN.md)

## 🖼️ Preview

### Monitor Overview
**Real-time Request History with Privacy Masking**
![Monitor Overview](docs/monitor_fluent.webp)

> **🔒 Privacy**: All sensitive information (emails and API keys) are **masked by default**. Hover to reveal full content when needed.

## 🚀 Installation

### Option 1: Homebrew (macOS/Linux)

```bash
# Add tap
brew tap pysugar/tap

# Install
brew install oauth-llm-nexus

# Start as service
brew services start oauth-llm-nexus
```

### Option 2: Download Binary

Download the latest release for your platform from [Releases](https://github.com/pysugar/oauth-llm-nexus/releases).

```bash
# macOS Apple Silicon
curl -LO https://github.com/pysugar/oauth-llm-nexus/releases/latest/download/nexus-darwin-arm64
chmod +x nexus-darwin-arm64
./nexus-darwin-arm64
```

### Option 3: Docker

```bash
# Pull from GitHub Container Registry
docker pull ghcr.io/pysugar/oauth-llm-nexus:latest

# Run with Docker (create directory first for proper permissions)
mkdir -p ~/.oauth-llm-nexus
docker run -d \
  --name oauth-llm-nexus \
  -p 8086:8080 \
  -v ~/.oauth-llm-nexus:/home/nexus \
  ghcr.io/pysugar/oauth-llm-nexus:latest

# Or use Docker Compose
curl -O https://raw.githubusercontent.com/pysugar/oauth-llm-nexus/main/docker-compose.yml
docker-compose up -d
```

### Option 4: Build from Source

```bash
git clone https://github.com/pysugar/oauth-llm-nexus.git
cd oauth-llm-nexus

# Build with Make (automatically injects version)
make build

# Or manual build
# go build -ldflags "-X github.com/pysugar/oauth-llm-nexus/internal/version.Version=dev" -o nexus ./cmd/nexus

./nexus
```

## ⚙️ Quick Start

Just run the binary - no configuration needed for most users:

```bash
./nexus
```

The server will start on `127.0.0.1:8080` by default (or `:8086` in release mode). Visit `http://localhost:8080` (or `http://localhost:8086`) to access the dashboard.

Open **Providers → OpenAI → Model defaults** to set Luna, Terra, Sol, and Astra individually. Their initial values are `xhigh`, `medium`, `high`, and `xhigh`. Settings apply to the resolved OpenAI model family for both aliases and native IDs, take effect immediately, and survive restarts. Explicit request effort takes precedence. Select **Upstream default** to delegate the choice to OpenAI. The admin API exposes `GET /api/gateway/reasoning-defaults` and accepts, for example, `{"effort":"high"}` at `PUT /api/gateway/reasoning-defaults/terra`.

### Environment Variables

| Variable | Default | Description |
|:---------|:--------|:------------|
| `PORT` | `8080` (dev) / `8086` (release) | Server port |
| `HOST` | `127.0.0.1` | Bind address. Set to `0.0.0.0` for LAN access |
| `NEXUS_MODE` | - | Set to `release` for production (changes default port to 8086) |
| `NEXUS_ADMIN_PASSWORD` | - | Optional password to protect Dashboard and API endpoints |
| `NEXUS_VERBOSE` | - | Set to `1` or `true` to enable detailed request/response logging |
| `NEXUS_VERTEX_API_KEY` | — | Credential for an explicitly configured `vertex` provider. To use the publisher alias, set `preset: gemini` and `endpoints.gemini: https://aiplatform.googleapis.com/v1/publishers/google`. |
| `NEXUS_GEMINI_API_KEYS` | - | Comma-separated multi-key list for Gemini API proxy with 429-triggered auto-switching |
| `NEXUS_GEMINI_API_KEY` | - | Single key for Gemini API transparent proxy (`/v1beta/models/*`) |
| `GEMINI_API_KEY` | — | Additional official Gemini API key. The registry deduplicates keys across all supported environment variables. |
| `NEXUS_GEMINI_BASE_URL` | `https://generativelanguage.googleapis.com/v1beta` | Gemini API upstream base URL override |
| `NEXUS_GEMINI_TIMEOUT` | `3m` | Upstream timeout for Gemini API transparent proxy |
| `NEXUS_ADMIN_HOSTS` | - | Extra hostnames (comma-separated, `*.suffix` allowed) under which `/ui` and `/api` may be reached; loopback names and IP addresses are always allowed (DNS-rebinding guard) |
| `NEXUS_CORS_ORIGINS` | - | Opt-in CORS for `/v1`, `/v1beta`, `/anthropic` (e.g. `http://localhost:*,tauri://localhost`) |
| `NEXUS_MASKING` | off | `on` masks secrets/personal data before requests leave the gateway (also `PUT /api/gateway/masking`) |
| `NEXUS_USAGE_RETENTION_DAYS` | `90` | Days of usage ledger to keep (`0` keeps everything) |
| `NEXUS_REQUEST_LOGGING` | on | Default for the request log (steps and payloads in `request_logs`); `off` starts with it off. The console switch is saved and wins after a restart |
| `NEXUS_REQUEST_LOG_RETENTION_DAYS` | `7` | Days of request log to keep; older records are deleted at startup and every 6 hours (`0` keeps everything) |
| `NEXUS_CATALOG_SYNC_WAIT` | `3s` | How long inference can wait for provider model discovery. Set to `0` for snapshot-only routing. |
| `NEXUS_MODELS_DEV` / `NEXUS_MODELS_DEV_URL` | on / `https://models.dev/api.json` | Model pricing & context catalogue (`off` disables network access) |
| `NEXUS_<ID>_FIRST_TOKEN_TIMEOUT` | - | Fail over when a provider sends no first token in time (e.g. `20s`) |
| `NEXUS_<ID>_CACHE_TTL` | - | `1h` for one-hour Anthropic prompt-cache marks on translated Claude requests |
| `NEXUS_ANTHROPIC_ADAPTIVE_MODELS` | - | Extra model prefixes that only accept adaptive thinking |

Model discovery runs in the background. If an inference request cannot resolve its model while an eligible provider is still loading its first snapshot, the gateway returns HTTP 503 `model_catalog_unavailable` with `Retry-After: 2`. Model list endpoints can wait up to five seconds on first load. Partial lists include `Cache-Control: no-store` and `X-Nexus-Catalog-Incomplete` with the pending provider IDs. If all eligible catalogs are still loading and there are no models to return, the list endpoint returns the same 503.

**Example: LAN Access with Password Protection**
```bash
export HOST=0.0.0.0
export PORT=8086
export NEXUS_ADMIN_PASSWORD=mysecret
./nexus
# Now accessible from other devices with password protection
```

**Example: Enable Verbose Logging for Debugging**
```bash
NEXUS_VERBOSE=1 ./nexus
# Logs will include full request bodies and API responses
```

### 🔐 Dashboard Security

When `NEXUS_ADMIN_PASSWORD` is set, the Dashboard and `/api/*` endpoints are protected by HTTP Basic Authentication:

- **Username**: Any value (e.g., `admin`, your email, or leave empty)
- **Password**: The value of `NEXUS_ADMIN_PASSWORD`

If not set, the Dashboard is accessible without authentication (default for local development).

### Headless and Docker configuration

Pass provider credentials to the service environment. Set `NEXUS_PROVIDERS_FILE` to use an explicit provider list. An empty `providers: []` list starts a console with no upstreams. Set `NEXUS_OPENAI_COMPAT_PROVIDERS_FILE` explicitly to add a second API provider file alongside a custom primary list.

## 📖 Usage

Open `/ui` and add an upstream API key under **Models & backends**. Use **Routing** to create a stable chat alias if needed.

**Models & backends** (`/ui#models`) has one row per model, most used in the last 7 days first. Dated snapshots and models that cannot chat are hidden until you ask for them. Pick a backend on the left for its keys and settings. The row menu runs a checkup, opens its requests, adds an alias, hides the model from the chat catalog and edits its tags. Tags are stored per backend and model in SQLite and do not affect routing, except `chat-hidden`.

### One model from several backends

When two or more backends list the same chat or embedding model, Nexus treats it as one model with one name and one routing document. `glm-5.3-flash`, `z-ai/glm-5.3-flash` and `glm-5.3-flash:cloud` all follow the same choice, and `GET /v1/models` lists the model once. Expand its row to compare price, context, recent failures, latency and checkup results, and set each backend to **In use**, **Backup** or **Off**.

- Until you choose, the order is automatic. A change applies to the next request; only a tool call already in progress stays on its backend.
- An embedding model goes to a single backend and never fails over, because vectors from different backends may not match. Rebuild your index after changing it.
- To force one backend for a request, send `X-Nexus-Provider` or write the model as `<backend>/<model>`.

In **Try** (`/ui#tester`), pick one chat model and click **Test all 4 protocols** to send the same message through Chat, Responses, Messages and Gemini in sequence. Streaming, images and function tools are supported. Custom tools compare Chat and Responses only. You can stop between requests. Results show routing, first-token timing, replies and tool requests. The comparison does not execute tools or overwrite saved checkup results.

**Protocol checkup** uses fixed samples for text, tools, images, JSON Schema and custom tools and saves the results. You can also send a single request, compare two models or replay a logged request. All these actions call real backends and incur usage charges.

### Configure Clients

1. Open **Keys & setup** at `/ui#connect`. Select an enabled key or issue a dedicated key with access to the intended models and backends. Keep upstream credentials on the gateway. To browse templates by tool, alias or protocol, open the **Client directory** at `/ui#connect?clients`.
2. In **Keys & setup**, check the client version and protocol and select a chat model. The preview shows the incoming and outgoing protocols and candidate backends under that key's grants without sending an inference request.
3. Merge the selected [client template](docs/client-integration.md). Copies use `YOUR_NEXUS_KEY` by default. You can opt in to copying a newly issued key. Send a short message and check its model, protocol and status in **Check the connection**.

| Client | Gateway URL |
| --- | --- |
| [Claude Code](docs/client-integration.md#claude-code) | Root URL + `/anthropic` |
| [Codex CLI](docs/client-integration.md#codex) / [Codex App](docs/client-integration.md#codex-app) | Root URL + `/v1` using Responses |
| [Antigravity CLI](docs/client-integration.md#agy) | Root URL for both Gemini and Chat gateway modes. See [Gemini CLI](docs/client-integration.md#gemini-cli) for existing installations |
| [OpenCode](docs/client-integration.md#opencode), [Pi](docs/client-integration.md#pi-coding-agent), [Hermes](docs/client-integration.md#hermes-agent), [OpenClaw](docs/client-integration.md#openclaw) | Follow the selected protocol template to avoid duplicate version paths |
| [DeepSeek Harness](docs/client-integration.md#deepseek-harness), [Oh My Pi](docs/client-integration.md#oh-my-pi), [MiniMax Code](docs/client-integration.md#minimax-code) | Merge the client’s YAML for the selected protocol and check the active profile and key source |
| [CodeBuddy](docs/client-integration.md#codebuddy), [WorkBuddy](docs/client-integration.md#workbuddy), [TRAE](docs/client-integration.md#trae) | Use the full request URL. Enable Full URL in TRAE |
| [Other clients with custom endpoints](docs/client-integration.md#custom) | Choose the protocol, then use the base URL or full endpoint required by the client |

## Model routing

Open `/ui#routing` to inspect aliases, adjusted names, multiple backends and problems. Search the full catalog with at least two characters for up to 50 names. Reorder, pin, exclude and edit reasoning effort in a draft, then save once. Preview the saved plan with an optional client key. Each target shows its 7-day requests, failures and checkup result.

The preview shows the first attempt. When a backend explicitly requests Chat with `endpoint_not_supported`, eligible Messages or stateless Responses requests can retry once through Chat on that backend before output starts. Nexus remembers successful switches by backend, model and refused protocol for up to 24 hours. Refreshing the backend or clearing cooldowns resets the hints. Protocols advertised in model catalogs are advisory.

A route binds a client-facing alias to an upstream model. Create it in `/ui`, or seed a fresh database with `config/model_routes.yaml`. Use a model ID available to your provider account.

```yaml
routes:
  - client: team-chat
    provider: gemini
    target: your-gemini-model-id
```

Unbound model IDs are discovered from available providers. `pinned` uses the first configured binding. The admin view flags saved bindings to unregistered providers for repair. The public model lists expose aliases that resolve to an available provider permitted for the caller.

## 🍺 Homebrew Service

If installed via Homebrew:

```bash
# Start service (runs on boot)
brew services start oauth-llm-nexus

# Stop service
brew services stop oauth-llm-nexus

# View logs
tail -f /opt/homebrew/var/log/oauth-llm-nexus.log
```

**Customize environment variables**: Edit `$(brew --prefix)/etc/oauth-llm-nexus.env`:

```bash
# Create/edit the environment file
echo 'export NEXUS_VERBOSE="true"' >> $(brew --prefix)/etc/oauth-llm-nexus.env
echo 'export NEXUS_ADMIN_PASSWORD="yourpassword"' >> $(brew --prefix)/etc/oauth-llm-nexus.env

# Restart service to apply
brew services restart oauth-llm-nexus
```

## 🌐 Offline / Restricted Environment

If you're running in an air-gapped or firewall-restricted environment:

1. **Model Routes**: Download [`config/model_routes.yaml`](https://github.com/pysugar/oauth-llm-nexus/blob/main/config/model_routes.yaml) and place it in one of:
   - `./config/model_routes.yaml`
   - `~/.config/nexus/model_routes.yaml`
   - `/etc/nexus/model_routes.yaml`

2. **Console assets** are embedded in the binary.

## 📝 API Endpoints

| Endpoint | Protocol | Description |
|:---------|:---------|:------------|
| `GET /ui` | - | Gateway console (Overview, Requests & Usage, Models & backends, Routing, Try, Connect) |
| `GET /api/gateway/model-catalog` | Admin | All registered backend inventories with eligible aliases and admin tags. `snapshot_of` names the undated release of a snapshot, `shared` the common name of a model several backends list; the top-level `shared` map gives each such name its strategy and targets in order. |
| `PATCH /api/gateway/model-catalog/tags` | Admin | Apply `add` and `remove` tag lists to `models: [{provider_id, id}]` atomically |
| `GET /api/gateway/chat-catalog` | Admin | Chat catalog rules, and for each published text-chat model whether it is listed and which rule drops each route |
| `PUT /api/gateway/chat-catalog/rules` | Admin | Set `disabled_providers` and `hide: [{pattern, provider?}]` (`*` wildcard; default hides `*:free`). A field left out is kept. The `chat-hidden` catalog tag hides one backend model. Only the text-chat policy uses these rules. |
| `DELETE /api/gateway/chat-catalog/rules` | Admin | Restore the default chat catalog rules |
| `GET /` | — | Redirect to the gateway console at `/ui` |
| `POST /v1/chat/completions` | OpenAI | Chat completions |
| `POST /v1/policies/openai-api/chat/completions` | OpenAI | Resolve the public model with normal key and budget checks. Dispatch only to OpenAI's official Chat Completions URL, enforce `store:false` and reject redirects. |
| `POST /v1/responses` | OpenAI | Responses API (with cross-backend `previous_response_id` bridge) |
| `POST /v1/responses/compact` | OpenAI | Compact a conversation. Sent as is to the model's first backend, which must be OpenAI; any other answers 400 `compact_not_supported`. |
| `GET /v1/models` | OpenAI | List models |
| `GET /v1/policies/text-chat/models` | Nexus | List published text-chat models visible to the key, with the primary Provider, routing strategy, vendor, context, price, modalities and release date when known. `state` is `ready`, `no_credit` (last call got 402) or `retired` (404/410) for up to 24 hours. `first_party_api` marks models the openai-api policy accepts from this key. Supports the Full Chat Catalog grant and `?id=` lookup. `hidden` counts models removed by chat catalog rules. |
| `POST /v1/policies/text-chat/chat/completions` | OpenAI | Run chat completions on an eligible published model ID using its configured route, with chat catalog rules applied. |
| `POST /anthropic/v1/messages` | Anthropic | Messages API (also available at `POST /v1/messages`) |
| `POST /anthropic/v1/messages/count_tokens` | Anthropic | Count a message's input tokens (also at `POST /v1/messages/count_tokens`). Anthropic and Gemini count for themselves; other backends get an estimate. `X-Nexus-Token-Count` says `upstream` or `estimated`. |
| `GET /anthropic/v1/models` | Anthropic | List available Claude models |
| `POST /v1/publishers/google/models/{model}:generateContent` | Vertex AI | Transparent proxy to Vertex `generateContent` |
| `POST /v1/publishers/google/models/{model}:streamGenerateContent` | Vertex AI | Transparent proxy to Vertex `streamGenerateContent` |
| `POST /v1/publishers/google/models/{model}:countTokens` | Vertex AI | Transparent proxy to Vertex `countTokens` |
| `GET /v1beta/models` | Gemini API | List Gemini API models |
| `GET /v1beta/models/{model}` | Gemini API | Get Gemini API model metadata |
| `POST /v1beta/models/{model}:generateContent` | Gemini API | Generate content |
| `POST /v1beta/models/{model}:streamGenerateContent` | Gemini API | Generate content (streaming) |
| `POST /v1beta/models/{model}:countTokens` | Gemini API | Count tokens |
| `POST /v1beta/models/{model}:embedContent` | Gemini API | Single embedding |
| `POST /v1beta/models/{model}:batchEmbedContents` | Gemini API | Batch embeddings |
| `POST /v1beta/openai/chat/completions` | Gemini API | OpenAI Chat compat route under `/v1beta` |
| `GET /api/gateway/providers` | Internal | List gateway backends, per-key statuses, cooldowns, live stats, and models |
| `PATCH /api/gateway/providers/{id}` | Internal | Update runtime flags (`enabled`, `free_only`, `include_non_chat`, `prefer`, `key_strategy`), add/remove keys |
| `POST /api/gateway/providers/{id}/refresh` | Internal | Refresh cached upstream model catalog for a backend |
| `GET /api/gateway/routing/names` | Internal | List aliases, configured auto names, multi-target names or problems. `view=all` returns every name; `q` matches a name or its provider. |
| `GET/PUT/DELETE /api/gateway/routing/names/{name}` | Internal | Read, replace or delete a routing document. Use the GET ETag (also returned on 404) as If-Match for writes. |
| `GET /api/gateway/keys/{id}/models` | Admin | Suggested chat model IDs for a named key, with alias markers, catalog completeness and disabled state. |
| `POST /api/gateway/routing/preview` | Admin | Preview candidates and trace under an optional `key_id` and protocol. Chat targets include `upstream_protocol`, `route` and optional `protocol_reason` and `advertised_protocols`. No probes are spent. |
| `GET /api/gateway/routing/catalog` | Internal | Inspect catalog freshness, refresh failures and retry times. |
| `POST /api/gateway/routing/cleanup` | Internal | Remove members and exclusions for deleted backends. Returns total and per-name row counts. |
| `GET /api/gateway/routing/inputs` | Internal | Export routing inputs (provider order, catalog model IDs and kinds, bindings, policies) without keys, URLs or headers, for routing equivalence tests |
| `GET /api/gateway/stats` / `POST /api/gateway/stats/reset` | Internal | Read or reset in-memory per-provider / per-model usage & latency counters, which restart with the process. Use the ledger below for history. |
| `GET /api/gateway/models/matrix` | Internal | List supporting backends grouped by canonical model ID |
| `POST /api/gateway/cooldown/clear` | Internal | Clear backend and per-key cooldown timers |
| `GET /api/gateway/usage` | Internal | Usage ledger summary. `group_by=target` groups by backend and its own model name; `upstream` filters by that name, here and in `/api/gateway/requests`. |
| `GET /api/gateway/test/plan?model=…&provider=…` | Internal | Resolve a backend, native model, model kind and available tests |
| `POST /api/gateway/test` | Internal | Send one real request through the gateway: `model`, `provider`, `protocol`, `prompt`, `system`, `image` (data URL), `effort`, `tool` (`function` or `custom`), `stream`. `replay` sends the logged body of a request ID again. `check` runs one checkup item and keeps its result. |
| `GET /api/gateway/model-checks` | Internal | Checkup items with the protocols they apply to, and the latest result of each |
| `GET /monitor` | Internal | Request monitor dashboard |

### Backend catalog and model tests

Provider listings and catalog refreshes return `model_entries` and a `models` ID list in the same order. The display groups chat, embedding, rerank, image, audio, video, moderation and other models. Within each group the order is active, scheduled for retirement, unknown and retired. Each group sorts by backend listing date or vendor release date, newest first with missing dates last, then by natural ID order and exact ID. Routing uses its configured priorities.

A checkup covers four protocols for chat models. Embedding models are tested with two indexed vectors, rerankers with the ordering and scores of two documents. Aliases resolve to a single backend and native model for each test. Send `{"model":"my-search","protocol":"auto"}` to select a probe. Inapplicable protocols and modes return HTTP 422 with `not_applicable`. Set `model_capabilities: {internal-v2: [embedding]}` in the corresponding provider entry to declare a private model's operations.

`released_on`, `listed_on` and `retires_on` carry a date and its source. A date can have month precision or an earliest-date qualification. Missing dates are omitted. OpenRouter endpoint deprecation has its own label. Published schedules match the API host and exact model ID. [Google model calendar](https://aistudio.google.com/docs/deprecations) · [Anthropic model fields](https://platform.claude.com/docs/en/api/models/list) · [OpenRouter model fields](https://openrouter.ai/docs/guides/overview/models)

### Request & Response Headers

| Header | Direction | Description |
|:-------|:----------|:------------|
| `Authorization` | Request (Required) | API key in format `Bearer sk-xxx` |
| `X-Nexus-Provider` | Request (Optional) | Force request to a specific backend (`openai`, `openrouter`, `nvidia`, `amd`, `ollama`, `deepseek`, `gemini`, etc.) |
| `X-Request-ID` | Request (Optional) | Custom request ID for tracing |
| `X-Nexus-Provider` | Response | Resolved upstream backend ID |
| `X-Nexus-Upstream-Model` | Response | Resolved target model sent upstream |
| `X-Nexus-Route` | Response | Execution path (`passthrough` or `translated:<proto>`) |
| `X-Nexus-Route-Source` | Response | Route decision source (`header`, `prefix`, `db`, `catalog`) |
| `X-Nexus-Conversion` | Response | On translated requests, how many parts did not reach the upstream as written, and the first of them: `2; seed=dropped, tools.custom=rewritten` |

A provider-hosted tool that the chosen backend's protocol has no form for (`file_search`, `code_execution`, ...) is never dropped silently: the request moves on to the next candidate, and returns HTTP 400 `tool_not_convertible` when none can take it.

## 🔀 Multi-Backend API Aggregation

`oauth-llm-nexus` supports routing any of the 4 frontend protocols (`/v1/chat/completions`, `/v1/responses`, `/anthropic/v1/messages` or `/v1/messages`, `/v1beta/models/*`) through the upstream presets configured in [`config/providers.yaml`](config/providers.yaml) and env vars (`NEXUS_<ID>_API_KEYS`, `<ID>_API_KEYS`, `NEXUS_<ID>_API_KEY`, `<ID>_API_KEY`) with `round-robin` or `sticky` multi-key relay and canonical model-to-backends discovery (`/ui`):

| Provider ID | Default Endpoint | Env Key Variable | Native Protocols |
|:------------|:-----------------|:-----------------|:-----------------|
| `openai` | `https://api.openai.com/v1` | `NEXUS_OPENAI_API_KEY` | `openai-chat`, `openai-responses` |
| `openrouter` | `https://openrouter.ai/api/v1` | `NEXUS_OPENROUTER_API_KEY` | `openai-chat`, `anthropic` |
| `nvidia` | `https://integrate.api.nvidia.com/v1` | `NEXUS_NVIDIA_API_KEY` | `openai-chat` |
| `amd` | `https://developer.amd.com.cn/radeon/api/v1` | `NEXUS_AMD_API_KEY` / `AMD_API_KEY` | `openai-chat`, `anthropic` |
| `ollama` | `http://localhost:11434/v1` | *(no key required)* | `openai-chat`, `anthropic` |
| `deepseek` | `https://api.deepseek.com/v1` | `NEXUS_DEEPSEEK_API_KEY` / `DEEPSEEK_API_KEY` | `openai-chat`, `anthropic` |
| `gemini` | `https://generativelanguage.googleapis.com/v1beta` | `NEXUS_GEMINI_API_KEYS` / `GEMINI_API_KEYS` / `GEMINI_API_KEY` | `gemini` |
| `cloudflare` | Cloudflare Workers AI account API | `CF_ACCOUNT_ID` and `CF_API_TOKEN` | `openai-chat`, embeddings, native BGE rerank |

Workers AI discovery requests the Cloudflare-hosted source and checks each entry’s source, `@cf/` ID and `require_workers_paid` flag. Inference requires an eligible catalog entry for the requested operation. `POST /v1/rerank` accepts `pkm-rerank-cloudflare` after publication. Cloudflare allocates 10,000 Neurons per account per day, resetting at 00:00 UTC. Workers Free stops at the limit. Workers Paid charges for overages. [Workers AI pricing](https://developers.cloudflare.com/workers-ai/platform/pricing/)

See [`docs/design_proposals/api-aggregation-gateway.md`](docs/design_proposals/api-aggregation-gateway.md) for IR codec architecture, runtime switching examples, and protocol translation details.

## 🤝 Contributing

Pull requests are welcome. For major changes, please open an issue first to discuss what you would like to change.

## 📄 License

[Sustainable Use License](LICENSE) - For educational and research purposes only. See LICENSE for details.
