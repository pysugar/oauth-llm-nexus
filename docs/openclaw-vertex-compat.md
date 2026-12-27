# OpenClaw and the Vertex publisher endpoint

Use the [OpenClaw setup guide](openclaw-integration-sop.md) for ordinary chat. The Gemini frontend at `/v1beta/models/{model}:generateContent` or `:streamGenerateContent` follows Nexus model routing. To choose a specific registered backend, configure a public alias and restrict the named client key to the intended backend.

## Direct publisher requests

Nexus registers `POST /v1/publishers/google/models/{model}:{action}` only when the provider registry contains `vertex`. Configure its Gemini endpoint and upstream credentials on the server. The allowed actions are `generateContent`, `streamGenerateContent` and `countTokens`. This transparent path requires a client key with access to that provider and uses its configured endpoint.

Check [route registration](../cmd/nexus/main.go) and [publisher forwarding](../internal/proxy/handlers/compat_proxy.go) for details. Setting a key alone does not register a provider.
