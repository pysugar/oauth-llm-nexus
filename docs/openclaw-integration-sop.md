# OpenClaw with Nexus

Open the [OpenClaw templates](client-integration.md#openclaw) or choose **OpenClaw** in `/ui#connect?client=openclaw`. Pick a single protocol and use a named client key. The upstream API key stays on Nexus.

1. Set up the upstream provider in **Models & backends**. Choose a public chat name or create a route in **Routing**.
2. Issue a named key restricted to the intended models and backends. Save it in the active OpenClaw profile's `.env`. Make sure the Gateway service sees that file.
3. Merge the selected entry into `models.providers` in `openclaw.json`. Keep the existing `models.mode`, provider IDs, key references and other models. The ID inside `models` is the public Nexus name. Only the OpenClaw selector takes the local provider prefix.
4. Reload the Gateway and run the verification command from the template. Check the latest call for this key before changing a default model. A real upstream call may be billed.

| OpenClaw API | Base URL suffix | Nexus endpoint |
| --- | --- | --- |
| `openai-completions` | `/v1` | `/v1/chat/completions` |
| `openai-responses` | `/v1` | `/v1/responses` |
| `anthropic-messages` | `/anthropic` | `/anthropic/v1/messages` |
| `google-generative-ai` | `/v1beta` | `/v1beta/models/{model}:generateContent` or `:streamGenerateContent` |

## Using Nexus as a fallback

For a Responses provider named `nexus` with public model `team-chat`, the local selector is `nexus/team-chat`. A new provider created from the Responses template is called `nexus-responses`. In that case use `nexus-responses/team-chat` throughout. The URL ends in `/v1` and the client appends `/responses`.

1. Leave the existing primary in place. Check `agents.defaults.model.fallbacks` and the selected agent's `agents.list[].model` override. Add the selector only to the intended fallback list. If `agents.defaults.models` restricts access, check that it permits the selector.
2. From the service environment, check the key's [visible models](client-integration.md#入口与验证). Compare the bare IDs against the static provider model list. An absent ID can indicate a permission or routing change. Check the relevant key and backend before removing anything.
3. Preview the model with this key and Responses in Nexus. Preview checks route selection without running the model. A previous session can have its own model selection.

For an optional live test on builds supporting `openclaw agent --model`, start a fresh session. Use an isolated test workspace with no private context. The command creates a session and can incur charges. Replace the session ID manually if `uuidgen` is unavailable.

```bash
openclaw agent --session-id "$(uuidgen)" --model 'nexus/team-chat' --message 'Reply OK'
```

Match the timestamp, key, model and protocol in Nexus. An explicit model selection tests one route. To confirm automatic failover, look for a primary failure followed by that fallback for the same turn. See [agent options](https://docs.openclaw.ai/cli/agent) and [model failover](https://docs.openclaw.ai/concepts/model-failover).

## Existing Google configurations

Prefer a separate `nexus-gemini` provider for text generation. Leave the built-in `google` credentials and base URL intact. Other features can require Google services outside the generation API, including Files and Interactions. See [OpenClaw custom providers](https://docs.openclaw.ai/gateway/config-tools/custom-providers) and [Google provider settings](https://docs.openclaw.ai/providers/google).

If the request does not appear in Nexus, check the selected profile, service environment, model allowlist, per-agent provider overrides and network reachability from the OpenClaw host. A container's `127.0.0.1` addresses the container itself. For a dedicated Vertex publisher endpoint, see [Vertex compatibility](openclaw-vertex-compat.md).
