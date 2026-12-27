package server

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/pysugar/oauth-llm-nexus/internal/auth/clientkey"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/routing"
)

type previewRequest struct {
	Name        string             `json:"name"`
	KeyID       *uint              `json:"key_id"`
	Protocol    string             `json:"protocol"`
	Kind        provider.ModelKind `json:"kind"`
	TextChat    bool               `json:"text_chat"`
	Provider    string             `json:"provider"`
	Stream      bool               `json:"stream"`
	Tools       bool               `json:"tools"`
	Images      bool               `json:"images"`
	WebSearch   bool               `json:"web_search"`
	InputTokens int                `json:"input_tokens"`
}

func (s *Server) HandleRoutingPreview(w http.ResponseWriter, r *http.Request) {
	in := previewRequest{Protocol: "openai", Kind: provider.Chat}
	if !decodeRouting(w, r, &in) {
		return
	}
	proto, ok := map[string]ir.Protocol{
		"openai": ir.ProtoOpenAIChat, "responses": ir.ProtoOpenAIResp,
		"openai-chat": ir.ProtoOpenAIChat, "openai-responses": ir.ProtoOpenAIResp,
		"anthropic": ir.ProtoAnthropic, "gemini": ir.ProtoGemini,
	}[in.Protocol]
	if !ok || strings.TrimSpace(in.Name) == "" || in.InputTokens < 0 || !slices.Contains([]provider.ModelKind{provider.Chat, provider.Embedding, provider.Rerank}, in.Kind) || (in.TextChat && in.Kind != provider.Chat) {
		routingError(w, 422, "invalid preview parameters")
		return
	}
	var caller *clientkey.Caller
	if in.KeyID != nil {
		row, err := clientkey.Get(s.DB.WithContext(r.Context()), strconv.FormatUint(uint64(*in.KeyID), 10))
		if errors.Is(err, clientkey.ErrNotFound) {
			routingError(w, 404, "unknown client key")
			return
		}
		if err != nil {
			routingError(w, 500, "could not read key policy")
			return
		}
		if row.Disabled {
			writeJSON(w, 200, map[string]any{
				"plan": map[string]any{"candidates": []any{}}, "trace": []any{},
				"error": map[string]any{"status": 403, "code": "key_disabled", "message": "client key is disabled"},
			})
			return
		}
		caller = clientkey.ToCaller(*row)
	}
	req := routing.Request{Name: in.Name, ProviderOverride: in.Provider, Kind: in.Kind, Protocol: proto}
	if in.TextChat {
		view, err := s.chatCatalogView(r.Context())
		if err != nil {
			routingError(w, 503, "chat catalog unavailable")
			return
		}
		caller = textChatCaller(caller)
		req.Mode, req.Protocol = routing.Published, ir.ProtoOpenAIChat
		req.TextChat = s.textFilter(in.Name, time.Now().UTC().Format(time.DateOnly), view)
	}
	req.AllowsModel, req.AllowsProvider = caller.AllowsModel, caller.AllowsProvider
	input := &ir.Request{Model: in.Name, Source: req.Protocol, Stream: in.Stream, InputTokenHint: in.InputTokens}
	if in.Tools {
		input.Tools = []ir.Tool{{Name: "preview"}}
	}
	if in.Images {
		input.Messages = []ir.Message{{Role: ir.RoleUser, Parts: []ir.Part{{Kind: ir.KindImage}}}}
	}
	if in.WebSearch {
		input.WebSearch = &ir.WebSearchConfig{Engine: "auto"}
	}
	req.Input = input
	writeJSON(w, 200, s.dryPlan(r, req))
}

func (s *Server) HandleRoutingCatalog(w http.ResponseWriter, _ *http.Request) {
	stats := s.Registry.Catalog().Stats()
	slices.SortFunc(stats, func(a, b provider.CatalogStats) int { return strings.Compare(a.Provider, b.Provider) })
	rows := make([]map[string]any, 0, len(stats))
	timestamp := func(t time.Time) any {
		if t.IsZero() {
			return nil
		}
		return t.UTC()
	}
	for _, st := range stats {
		rows = append(rows, map[string]any{
			"id": st.Provider, "registered": true, "enabled": st.Enabled, "discoverable": st.Discoverable,
			"state": st.State, "snapshot_age_seconds": st.SnapshotAgeSeconds, "models": st.Models,
			"last_refresh_at": timestamp(st.LastRefresh), "last_error": st.LastError, "next_retry_at": timestamp(st.NextRetry),
			"failures": st.Failures, "refreshing": st.Refreshing,
		})
	}
	writeJSON(w, 200, map[string]any{"providers": rows})
}
