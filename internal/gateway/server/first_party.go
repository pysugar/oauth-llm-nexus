package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
)

type firstPartyChatKey struct{}

// HandleFirstPartyOpenAIChat uses normal model routing and caller permissions, with a
// narrower egress contract. An older gateway has no handler for this path.
func (s *Server) HandleFirstPartyOpenAIChat(w http.ResponseWriter, r *http.Request) {
	ctx := context.WithValue(r.Context(), firstPartyChatKey{}, true)
	s.HandleOpenAIChat(w, r.WithContext(ctx))
}

func firstPartyChat(r *http.Request) bool {
	return r.Context().Value(firstPartyChatKey{}) == true
}

// Check the final URL after routing and transforms, before any user content is sent.
func firstPartyChatAttempt(client *http.Client, providerID, endpoint string, payload []byte) (*http.Client, []byte, *ir.GatewayError) {
	u, err := url.Parse(endpoint)
	if err != nil || providerID != "openai" || u.Scheme != "https" || !strings.EqualFold(u.Hostname(), "api.openai.com") ||
		(u.Port() != "" && u.Port() != "443") || u.User != nil || u.EscapedPath() != "/v1/chat/completions" ||
		u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return nil, nil, ir.NewError(http.StatusForbidden, "egress_not_allowed", "this request requires the official OpenAI Chat Completions API")
	}
	var body map[string]json.RawMessage
	if err := json.Unmarshal(payload, &body); err != nil || body == nil {
		return nil, nil, ir.NewError(http.StatusBadRequest, "invalid_request", "expected a chat request object")
	}
	body["store"] = json.RawMessage("false")
	payload, err = json.Marshal(body)
	if err != nil {
		return nil, nil, ir.NewError(http.StatusBadRequest, "invalid_request", "cannot encode chat request")
	}
	constrained := *client
	constrained.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &constrained, payload, nil
}
