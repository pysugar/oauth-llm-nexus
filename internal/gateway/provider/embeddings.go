package provider

import (
	"context"
	"slices"
	"strings"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
)

// IsEmbeddingModel reports whether modelID looks like a text or multimodal embedding model
// (text-embedding-3-*, gemini-embedding-*, nomic-embed-text, nv-embedqa-*, bge-*, e5-*).
func IsEmbeddingModel(modelID string) bool {
	lower := strings.ToLower(strings.TrimSpace(modelID))
	if lower == "" {
		return false
	}
	if IsRerankModel(lower) {
		return false
	}
	if strings.Contains(lower, "embed") {
		return true
	}
	base := lower
	if idx := strings.LastIndexByte(base, '/'); idx >= 0 {
		base = base[idx+1:]
	}
	name, _, _ := strings.Cut(base, ":")
	return name == "nvclip" || strings.HasPrefix(base, "bge-") || strings.HasPrefix(base, "e5-") || strings.HasPrefix(base, "voyage-")
}

// SupportsEmbeddings reports whether p exposes an endpoint usable for text embeddings
// (OpenAI-compatible `/embeddings` or Gemini `:batchEmbedContents`).
func (p *Provider) SupportsEmbeddings() bool {
	return p.EmbeddingProtocol() != ""
}

// EmbeddingProtocol returns the upstream wire protocol used for embeddings, preferring
// OpenAI-compatible passthrough over Gemini-native translation.
func (p *Provider) EmbeddingProtocol() ir.Protocol {
	if p == nil {
		return ""
	}
	if p.EndpointFor(ir.ProtoOpenAIChat) != "" {
		return ir.ProtoOpenAIChat
	}
	if p.EndpointFor(ir.ProtoGemini) != "" {
		return ir.ProtoGemini
	}
	return ""
}

// EmbeddingModels returns cached embedding-capable models for p, refreshing the catalog when stale.
func (c *Catalog) EmbeddingModels(ctx context.Context, p *Provider) []ModelInfo {
	if c == nil || p == nil || !p.Available() {
		return nil
	}
	return c.auxModels(ctx, p, Embedding)
}

// RerankModels returns cached rerank models for p (discovered or static).
func (c *Catalog) RerankModels(ctx context.Context, p *Provider) []ModelInfo {
	if c == nil || p == nil || !p.Available() {
		return nil
	}
	return c.auxModels(ctx, p, Rerank)
}

func (c *Catalog) auxModels(_ context.Context, p *Provider, kind ModelKind) []ModelInfo {
	snap, _ := c.snapshot(p.ID)
	if snap == nil {
		return nil
	}
	return slices.Clone(snap.aux[kind])
}

// IsRerankModel reports rerank models (rerank-2.5, jina-reranker-v2, nv-rerankqa, ...).
func IsRerankModel(modelID string) bool {
	return strings.Contains(strings.ToLower(modelID), "rerank")
}

// MatchRerankModel resolves clientModel against p's rerank models (exact, then canonical).
func (c *Catalog) MatchRerankModel(_ context.Context, p *Provider, id string) (string, bool, bool) {
	return c.matchAux(p, id, Rerank)
}

func (c *Catalog) matchAux(p *Provider, id string, kind ModelKind) (string, bool, bool) {
	if p == nil || !p.Available() {
		return "", false, false
	}
	snap, _ := c.snapshot(p.ID)
	if snap == nil {
		return "", false, false
	}
	index := snap.auxIndex[kind]
	if exact, ok := index.exact[id]; ok {
		return exact, true, true
	}
	match, ok := index.match(id)
	return match, false, ok
}

// MatchEmbeddingModel resolves an embedding from the current snapshot.
func (c *Catalog) MatchEmbeddingModel(_ context.Context, p *Provider, id string) (string, bool, bool) {
	return c.matchAux(p, id, Embedding)
}

// SupportsRerank reports whether p has an OpenAI-style base URL for `/rerank`.
func (p *Provider) SupportsRerank() bool {
	return p != nil && p.EndpointFor(ir.ProtoOpenAIChat) != ""
}
