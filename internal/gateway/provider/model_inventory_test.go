package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"testing"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
)

func TestInventoryKindsAndSources(t *testing.T) {
	p := &Provider{ID: "local", Endpoints: Endpoints{OpenAIChat: "https://example.invalid/v1"}, ModelCapabilities: map[string][]string{"private": {"rerank", "embedding"}, "nemotron-3-super:cloud": {"unknown"}}}
	body := []byte(`{"data":[
		{"id":"private","architecture":{"output_modalities":["text"]}},
		{"id":"nemotron-3-super:cloud","capabilities":["chat"]},
		{"id":"vision-assistant","architecture":{"input_modalities":["image","text"],"output_modalities":["text"]}},
		{"id":"gpt-4-imager","architecture":{"output_modalities":["image"]}},
		{"id":"text-embedding-3-small","created":1234567890},
		{"id":"opaque","created":1234567890,"shutdown_date":"garbage"},
		{"id":"glm-5.3-flash","endpoints":["/v1/rerank"]},
		{"id":"model-audio","architecture":{"output_modalities":["audio"]}},
		{"id":"embedding-vendor/name-with-embed","capabilities":["chat"],"architecture":{"output_modalities":["text"]}}
	]}`)
	items, err := parseInventory(p, ir.ProtoOpenAIChat, body)
	if err != nil {
		t.Fatal(err)
	}
	want := []ModelKind{Embedding, Unknown, Chat, Image, Embedding, Unknown, Rerank, Audio, Chat}
	for i, m := range items {
		if m.Kind != want[i] {
			t.Fatalf("%s: got %s, want %s", m.ID, m.Kind, want[i])
		}
		if m.ReleasedOn != nil || m.RetiresOn != nil {
			t.Fatalf("unexpected date for %s: %+v", m.ID, m)
		}
		if slices.Contains(m.TestProfiles, "gemini") != (m.Kind == Chat) {
			t.Fatalf("wrong profiles for %s: %v", m.ID, m.TestProfiles)
		}
	}
	if !slices.Equal(items[0].TestProfiles, []string{"embeddings", "rerank"}) || items[0].TypeSource != "config" || items[1].TypeSource != "config" || items[6].TypeSource != "catalog" {
		t.Fatal("configured and catalog capabilities must take precedence over ID inference")
	}
	g, err := parseInventory(p, ir.ProtoGemini, []byte(`{"models":[{"name":"models/private-vector","supportedGenerationMethods":["embedContent","batchEmbedContents"]},{"name":"models/gemini-2.5-flash-image","supportedGenerationMethods":["generateContent"]}]}`))
	if nameKind("custom", "gemini-arbitrary-private-task") != Unknown || nameKind("custom", "gpt-3.5-turbo-instruct") != Other {
		t.Fatal("unconfirmed model promoted to chat")
	}
	if err != nil || g[0].Kind != Embedding || g[1].Kind != Image {
		t.Fatalf("Gemini kinds %+v: %v", g, err)
	}
}

func TestBareInventoryRecognizesNVIDIAAndOllamaNames(t *testing.T) {
	for _, tc := range []struct {
		provider, id string
		kind         ModelKind
	}{
		{"nvidia", "nvidia/nemotron-3-ultra-550b-a55b", Chat},
		{"nvidia", "z-ai/glm-5.3-flash", Chat},
		{"nvidia", "nvidia/nemotron-3-nano-omni-30b-a3b-reasoning", Chat},
		{"nvidia", "nvidia/nemotron-3.5-bolt-e4b", Chat},
		{"nvidia", "nvidia/nemotron-3.5-super-vl-120b-a12b", Chat},
		{"nvidia", "nvidia/cosmos-reason2-8b", Chat},
		{"nvidia", "nvidia/ising-calibration-1.5-31b", Chat},
		{"nvidia", "nvidia/riva-translate-4b-instruct-v2", Chat},
		{"nvidia", "mistralai/mistral-large-4-1t-a52b", Chat},
		{"nvidia", "meta/muse-glimmer-30b", Chat},
		{"nvidia", "poolside/laguna-xs-2.1", Chat},
		{"nvidia", "stepfun-ai/step-5-preview", Chat},
		{"nvidia", "nvidia/nemotron-3.5-content-safety", Moderation},
		{"nvidia", "nvidia/nemotron-3.5-embed-8b", Embedding},
		{"nvidia", "nvidia/nvclip", Embedding},
		{"nvidia", "nvidia/ai-synthetic-video-detector", Other},
		{"nvidia", "fastino/gliner2-pii", Other},
		{"nvidia", "bigcode/starcoder2-15b", Other},
		{"ollama", "glm-5.3-flash:cloud", Chat},
		{"ollama", "kimi-k2.7-code:cloud", Chat},
		{"ollama", "minimax-m3:cloud", Chat},
		{"ollama", "gpt-oss:20b-cloud", Chat},
		{"ollama", "nemotron-3-nano:30b-cloud", Chat},
		{"ollama", "glm-5-private-task:latest", Unknown},
	} {
		t.Run(tc.provider+"/"+tc.id, func(t *testing.T) {
			p := &Provider{ID: tc.provider, Endpoints: Endpoints{OpenAIChat: "https://example.invalid/v1"}}
			items, err := parseInventory(p, ir.ProtoOpenAIChat, []byte(`{"data":[{"id":"`+tc.id+`"}]}`))
			if err != nil || len(items) != 1 {
				t.Fatalf("inventory: %+v, %v", items, err)
			}
			m := items[0]
			if m.Kind != tc.kind {
				t.Fatalf("kind = %q, want %q", m.Kind, tc.kind)
			}
			if m.Kind != Unknown && m.TypeSource != "model_id" {
				t.Fatalf("type source = %q, want model_id", m.TypeSource)
			}
			if slices.Contains(m.TestProfiles, "openai-chat") != (tc.kind == Chat) {
				t.Fatalf("unexpected test profiles: %v", m.TestProfiles)
			}
		})
	}
}

func TestInventoryOrderAndOfficialDates(t *testing.T) {
	items := []map[string]any{
		{"id": "model-10"}, {"id": "Model-2"}, {"id": "model-2"}, {"id": "model-02"},
		{"id": "dated-old", "release_date": "2020-01-01"}, {"id": "dated-new", "listed_at": "2024-02-03"},
		{"id": "dated-soon", "shutdown_date": "2099-01-01"}, {"id": "retired", "lifecycle": "retired"},
		{"id": "rerank-2"}, {"id": "text-embedding-3-large"}, {"id": "opaque"},
	}
	caps := map[string][]string{}
	for _, m := range items[:8] {
		caps[m["id"].(string)] = []string{"chat"}
	}
	p := &Provider{ID: "backend", NoKey: true, Enabled: true, Endpoints: Endpoints{OpenAIChat: "https://private.invalid/v1"}, ModelCapabilities: caps, StaticModels: []string{"static", "model-2"}}
	caps["static"] = []string{"chat"}
	client := mockClient(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"data": items})
	})
	cat := NewRegistryWithProviders(client, p).Catalog()
	want := []string{"dated-new", "dated-old", "Model-2", "model-02", "model-2", "model-10", "dated-soon", "static", "retired", "text-embedding-3-large", "rerank-2", "opaque"}
	for i := 0; i < 3; i++ {
		if _, err := cat.Refresh(context.Background(), p); err != nil {
			t.Fatal(err)
		}
		got, _, _ := cat.ModelEntries(p)
		var ids []string
		for _, m := range got {
			ids = append(ids, m.ID)
		}
		if !slices.Equal(ids, want) {
			t.Fatalf("refresh %d: %v", i, ids)
		}
		if got[0].ListedOn.Source != "provider:backend/models" || got[1].ReleasedOn.Date != "2020-01-01" || got[6].RetiresOn.Date != "2099-01-01" {
			t.Fatal(got)
		}
		slices.Reverse(items)
	}
	for _, tc := range []struct {
		host, id, release, retire string
		earliest                  bool
	}{
		{"generativelanguage.googleapis.com", "gemini-embedding-001", "2025-07-14", "2028-05-14", true},
		{"api.voyageai.com", "rerank-2.5", "2025-08-11", "", false},
		{"api.openai.com", "gpt-4.1-mini-2025-04-14", "2025-04-14", "2027-01-14", false},
		{"api.openai.com", "gpt-6.1-terra", "2026-10-26", "", false},
		{"api.openai.com", "gpt-6.2-sol", "2026-11-17", "", false},
		{"api.openai.com", "gpt-image-2.6-sunburst", "2026-11-04", "", false},
		{"private.invalid", "gpt-4.1-mini-2025-04-14", "", "", false},
	} {
		p := &Provider{ID: "custom-registration", Endpoints: Endpoints{OpenAIChat: "https://" + tc.host + "/v1"}}
		m := cat.ModelDetails(p, tc.id)
		if tc.release == "" {
			if m.ReleasedOn != nil || m.RetiresOn != nil {
				t.Fatal(m)
			}
			continue
		}
		if m.ReleasedOn == nil || m.ReleasedOn.Date != tc.release || m.ReleasedOn.Source == "" {
			t.Fatal(m)
		}
		if tc.retire != "" && (m.RetiresOn == nil || m.RetiresOn.Date != tc.retire || m.RetiresOn.Earliest != tc.earliest) {
			t.Fatal(m)
		}
	}
}

func TestInventoryRuntimeDateSemantics(t *testing.T) {
	const body = `{"data":[{"id":"sample","created":1704067200,"created_at":"2024-01-02T08:30:00Z","expiration_date":"2030-03-04","retires_at":"bad"},{"id":"epoch","created_at":"1970-01-01T00:00:00Z"}]}`
	for _, host := range []string{"openrouter.ai", "api.anthropic.com", "api.openai.com", "mirror.invalid"} {
		p := &Provider{ID: "custom", Endpoints: Endpoints{OpenAIChat: "https://" + host + "/v1"}}
		ms, err := parseInventory(p, ir.ProtoOpenAIChat, []byte(body))
		if err != nil {
			t.Fatal(err)
		}
		m := ms[0]
		if (m.ListedOn != nil) != (host == "openrouter.ai") || (m.ReleasedOn != nil) != (host == "api.anthropic.com") || (m.RetiresOn != nil) != (host == "openrouter.ai") || ms[1].ReleasedOn != nil || m.Created != 1704067200 {
			t.Fatalf("%s: %+v", host, m)
		}
	}
}

func TestCatalogProtocolHintsAreAdvisory(t *testing.T) {
	p := &Provider{ID: "relay", Endpoints: Endpoints{OpenAIChat: "https://example.invalid/v1"}}
	items, err := parseInventory(p, ir.ProtoOpenAIChat, []byte(`{"data":[
		{"id":"private-alias","supported_endpoint_types":["openai","chat","openai-response","openai-response-compact"]},
		{"id":"gpt-4o","supported_endpoints":["/v1/messages","/messages/","/responses"]},
		{"id":"text-embedding-3-small","supported_endpoint_types":["OpenAI-Response"]},
		{"id":"gpt-4.1","supported_endpoint_types":"chat","supported_endpoints":{}},
		{"id":"opaque","supported_endpoint_types":[null,22,{},"gemini","unknown"]},
		{"id":"gpt-5","endpoints":["/v1/chat/completions"],"supported_endpoint_types":["openai-chat","anthropic"]}
	]}`))
	if err != nil {
		t.Fatal(err)
	}
	expected := []struct {
		kind      ModelKind
		protocols []ir.Protocol
	}{
		{Unknown, []ir.Protocol{ir.ProtoOpenAIChat, ir.ProtoOpenAIResp}},
		{Chat, []ir.Protocol{ir.ProtoAnthropic, ir.ProtoOpenAIResp}},
		{Embedding, []ir.Protocol{ir.ProtoOpenAIResp}},
		{Chat, nil},
		{Unknown, []ir.Protocol{ir.ProtoGemini}},
		{Chat, []ir.Protocol{ir.ProtoOpenAIChat, ir.ProtoAnthropic}},
	}
	if len(items) != len(expected) {
		t.Fatal(items)
	}
	for i, want := range expected {
		if items[i].Kind != want.kind || !slices.Equal(items[i].AdvertisedProtocols, want.protocols) {
			t.Fatalf("%s: got %s and %v, want %+v", items[i].ID, items[i].Kind, items[i].AdvertisedProtocols, want)
		}
	}
}
