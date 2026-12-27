# Hermes Agent with Nexus

Use the [Hermes Agent templates](client-integration.md#hermes-agent) or open `/ui#connect?client=hermes-agent`. Check the active `HERMES_HOME` of the gateway service. A CLI in another profile can use a different configuration and key.

## Using Nexus as a fallback

Keep the primary model and existing fallbacks. Merge the example below into the active `config.yaml` and store the dedicated Nexus key in the profile's `.env` as `NEXUS_API_KEY`. Reuse an existing provider name and key variable where available. Only give the fallback access to data and models approved for that backend.

```yaml
providers:
  nexus:
    api: "https://nexus.example.com/v1"
    key_env: NEXUS_API_KEY
    transport: codex_responses
    default_model: "team-chat"
    discover_models: true

fallback_providers:
  - provider: "custom:nexus"
    model: "team-chat"
    api_mode: codex_responses
```

- Replace the URL and `team-chat` with the reachable gateway and a permitted chat model. The client appends `/responses`. A provider named `nexus-responses` in the generated template uses `custom:nexus-responses` in the fallback and verification command. Send the bare model ID to Nexus.
- In the provider block, `base_url` and `api_mode` are aliases for `api` and `transport`. Use one spelling per setting. The fallback may specify its own `api_mode`. Keep it consistent with the selected provider.
- Use discovery for a changing catalog or specify a small static `models` list as in the template. Limit the actual grants in Nexus. The global fallback list, `auxiliary.*.fallback_chain`, delegation and scheduled scripts can use different models.

## Checking which route ran

1. Check [visible models](client-integration.md#入口与验证) with the service's key and preview the exact model and protocol. Check both the incoming and outgoing protocols when Nexus translates a request.
2. Separate regular health checks from conversations. A scheduled script with `no_agent: true` can call Nexus directly. Repeated successful probes confirm that probe path only.
3. If a live test is appropriate, use an isolated workspace and run the following command. It selects the named provider for one run and can incur charges. Check the matching key, timestamp, model and protocol in Nexus.

```bash
hermes chat --provider 'custom:nexus' --model 'team-chat' -q "Reply OK" --oneshot
```

Confirm automatic fallback separately by correlating a primary failure with a successful retry for the same task. See [Hermes providers and fallback chains](https://hermesagent.com/docs/integrations/providers) and the [provider configuration source](https://github.com/NousResearch/hermes-agent/blob/main/website/docs/integrations/providers.md).
