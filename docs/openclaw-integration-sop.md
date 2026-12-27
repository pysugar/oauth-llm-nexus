# OpenClaw with Nexus

Open the [OpenClaw templates](client-integration.md#openclaw) or choose **OpenClaw** in `/ui#connect?client=openclaw`. Pick a single protocol and use a named client key. The upstream API key stays on Nexus.

1. Set up the upstream provider in **Models & backends**. Choose a public chat name or create a route in **Routing**.
2. Issue a named key restricted to the intended models and backends. Save it in the active OpenClaw profile's `.env`. Make sure the Gateway service sees that file.
3. Merge the selected entry into `models.providers` in `openclaw.json`. Keep existing providers and settings. The ID inside `models` is the public Nexus name. Only the OpenClaw selector takes the local provider prefix.
4. Reload the Gateway and run the verification command from the template. Check the latest call for this key before changing a default model. A real upstream call may be billed.

| OpenClaw API | Base URL suffix | Nexus endpoint |
| --- | --- | --- |
| `openai-completions` | `/v1` | `/v1/chat/completions` |
| `openai-responses` | `/v1` | `/v1/responses` |
| `anthropic-messages` | `/anthropic` | `/anthropic/v1/messages` |
| `google-generative-ai` | `/v1beta` | `/v1beta/models/{model}:generateContent` or `:streamGenerateContent` |

## Existing Google configurations

Prefer a separate `nexus-gemini` provider for text generation. Leave the built-in `google` credentials and base URL intact. Other features can require Google services outside the generation API, including Files and Interactions. See [OpenClaw custom providers](https://docs.openclaw.ai/gateway/config-tools/custom-providers) and [Google provider settings](https://docs.openclaw.ai/providers/google).

If the request does not appear in Nexus, check the selected profile, service environment, model allowlist, per-agent provider overrides and network reachability from the OpenClaw host. A container's `127.0.0.1` addresses the container itself. For a dedicated Vertex publisher endpoint, see [Vertex compatibility](openclaw-vertex-compat.md).
