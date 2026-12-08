package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"maps"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/pysugar/oauth-llm-nexus/internal/auth/clientkey"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
)

const (
	invalidEncryptedContent   = "invalid_encrypted_content"
	rejectedReasoningCapacity = 1024
	rejectedReasoningTTL      = time.Hour
)

var rejectedReasoningReference = regexp.MustCompile(`(?i)\bthe encrypted content (?:for item )?([A-Za-z0-9_+=./-]+) could not be verified\b`)

type responsesInputItem struct {
	Type      string `json:"type"`
	Role      string `json:"role"`
	ID        string `json:"id"`
	Encrypted string `json:"encrypted_content"`
}

type responsesReasoningInput struct {
	body   map[string]json.RawMessage
	input  []json.RawMessage
	sealed map[int]responsesInputItem
}

// Only replay stateless requests with visible history. References and compaction may be the sole
// copy of earlier context and require recovery by the client or the upstream that stored them.
func parseResponsesReasoningInput(payload []byte) *responsesReasoningInput {
	if !bytes.Contains(payload, []byte(`"encrypted_content"`)) {
		return nil
	}
	p := &responsesReasoningInput{sealed: make(map[int]responsesInputItem)}
	if json.Unmarshal(payload, &p.body) != nil || string(p.body["store"]) != "false" ||
		len(p.body["previous_response_id"]) != 0 || len(p.body["conversation"]) != 0 ||
		json.Unmarshal(p.body["input"], &p.input) != nil {
		return nil
	}
	hasUserMessage, hasReasoning := false, false
	for i, raw := range p.input {
		var item responsesInputItem
		if json.Unmarshal(raw, &item) != nil {
			return nil
		}
		switch item.Type {
		case "compaction", "context_compaction", "compaction_trigger", "item_reference":
			return nil
		case "", "message":
			hasUserMessage = hasUserMessage || item.Role == "user"
		}
		if item.Encrypted != "" {
			p.sealed[i] = item
			hasReasoning = hasReasoning || item.Type == "reasoning"
		}
	}
	if !hasUserMessage || !hasReasoning {
		return nil
	}
	return p
}

// rejectedIndex identifies the single item the upstream refused, including when OpenAI reports
// just the prefix and suffix of the seal. An ambiguous error does not authorize dropping history.
func (p *responsesReasoningInput) rejectedIndex(ge *ir.GatewayError, omitted map[int]bool) (int, bool) {
	if ge == nil || (ge.HTTPStatus != http.StatusBadRequest && ge.HTTPStatus != http.StatusBadGateway) {
		return 0, false
	}
	reference := rejectedReasoningReference.FindStringSubmatch(ge.Message)
	if ge.Code != invalidEncryptedContent && (ge.HTTPStatus != http.StatusBadRequest || reference == nil) {
		return 0, false
	}
	hint := ""
	if reference != nil && reference[1] != "rs_" {
		hint = reference[1]
	}
	prefix, suffix, truncated := strings.Cut(hint, "...")
	var index int
	var found bool
	for i, item := range p.sealed {
		if omitted[i] {
			continue
		}
		matches := hint == "" || hint == item.ID || hint == item.Encrypted
		if truncated && len(prefix) >= 3 && len(suffix) >= 3 {
			matches = strings.HasPrefix(item.Encrypted, prefix) && strings.HasSuffix(item.Encrypted, suffix)
		}
		if matches {
			if found || item.Type != "reasoning" {
				return 0, false
			}
			index, found = i, true
		}
	}
	return index, found
}

func (p *responsesReasoningInput) without(omitted map[int]bool) []byte {
	input := make([]json.RawMessage, 0, len(p.input)-len(omitted))
	for i, item := range p.input {
		if !omitted[i] {
			input = append(input, item)
		}
	}
	body := maps.Clone(p.body)
	body["input"], _ = json.Marshal(input)
	out, _ := json.Marshal(body)
	return out
}

type rejectedReasoningScope struct {
	callerID                             uint
	session, endpoint, model, credential [sha256.Size]byte
}

type rejectedReasoningKey struct {
	rejectedReasoningScope
	seal [sha256.Size]byte
}

func reasoningScope(r *http.Request, endpoint, model, apiKey string) rejectedReasoningScope {
	caller, call := clientkey.FromContext(r.Context()), callFrom(r)
	if caller == nil || caller.ID == 0 || call == nil || call.Session == "" {
		return rejectedReasoningScope{}
	}
	return rejectedReasoningScope{
		callerID:   caller.ID,
		session:    sha256.Sum256([]byte(call.Session)),
		endpoint:   sha256.Sum256([]byte(endpoint)),
		model:      sha256.Sum256([]byte(model)),
		credential: sha256.Sum256([]byte(apiKey)),
	}
}

// Cache only digests of confirmed rejections. A seal from another caller, conversation, model,
// endpoint, or credential gets an independent decision.
type rejectedReasoningCache struct {
	mu      sync.Mutex
	expires map[rejectedReasoningKey]time.Time
}

func (c *rejectedReasoningCache) known(p *responsesReasoningInput, scope rejectedReasoningScope) map[int]bool {
	omitted := make(map[int]bool)
	if scope.callerID == 0 {
		return omitted
	}
	now := time.Now()
	c.mu.Lock()
	defer c.mu.Unlock()
	for i, item := range p.sealed {
		if item.Type == "reasoning" {
			key := rejectedReasoningKey{scope, sha256.Sum256([]byte(item.Encrypted))}
			if expires, ok := c.expires[key]; ok {
				if now.Before(expires) {
					omitted[i] = true
				} else {
					delete(c.expires, key)
				}
			}
		}
	}
	return omitted
}

func (c *rejectedReasoningCache) remember(scope rejectedReasoningScope, seal string) {
	if scope.callerID == 0 {
		return
	}
	key := rejectedReasoningKey{scope, sha256.Sum256([]byte(seal))}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.expires == nil {
		c.expires = make(map[rejectedReasoningKey]time.Time)
	}
	if len(c.expires) >= rejectedReasoningCapacity {
		for other := range c.expires {
			delete(c.expires, other)
			break
		}
	}
	c.expires[key] = time.Now().Add(rejectedReasoningTTL)
}
