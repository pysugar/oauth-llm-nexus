package server

import (
	"slices"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
)

// catalogUse records why this backend/model pair is a candidate for a task.
type catalogUse struct {
	ID    string `json:"id"`
	Basis string `json:"basis"`
}

var operationUses = map[provider.ModelKind]string{
	provider.Chat: "conversation", provider.Embedding: "vectorize", provider.Rerank: "rank-passages",
	provider.Image: "make-image", provider.Audio: "process-audio", provider.Video: "make-video",
	provider.Moderation: "content-moderation",
}

func (m *catalogModel) classifyUses(p *provider.Provider) {
	chat := slices.Contains(m.Operations, provider.Chat)
	if chat && (m.ID == "gpt-6.2-astra" || m.ID == "gpt-6.2-sol") && p.CatalogHost() == "api.openai.com" {
		m.ProfileURL = "https://developers.openai.com/api/docs/models/" + m.ID
		if len(m.InputModalities) == 0 {
			m.InputModalities = []string{"text", "image"}
		}
		if len(m.OutputModalities) == 0 {
			m.OutputModalities = []string{"text"}
		}
		m.Features = append(m.Features, "reasoning", "tool-use", "structured-outputs")
	}
	for _, param := range m.SupportedParameters {
		switch param {
		case "reasoning", "include_reasoning", "reasoning_effort":
			m.Features = append(m.Features, "reasoning")
		case "tools", "tool_choice":
			m.Features = append(m.Features, "tool-use")
		case "structured_outputs":
			m.Features = append(m.Features, "structured-outputs")
		}
	}
	slices.Sort(m.Features)
	m.Features = slices.Compact(m.Features)

	m.Uses = []catalogUse{}
	add := func(id, basis string) {
		m.Uses = append(m.Uses, catalogUse{ID: id, Basis: basis})
	}
	for _, op := range m.Operations {
		if use := operationUses[op]; use != "" {
			add(use, m.TypeSource)
		}
	}
	text := chat && (len(m.OutputModalities) == 0 || slices.Contains(m.OutputModalities, "text"))
	reasoning := text && slices.Contains(m.Features, "reasoning")
	vision := text && slices.Contains(m.InputModalities, "image")
	if reasoning {
		add("complex_analysis", "reasoning-capability")
	}
	if vision && reasoning {
		add("caption_figure", "visual-reasoning")
	}
	if vision {
		add("understand-images", "image-input")
	}
	if text && slices.Contains(m.InputModalities, "pdf") {
		add("document-qa", "input-output")
	}
	if text && slices.Contains(m.InputModalities, "audio") {
		add("understand-audio", "input-output")
	}
	if text && slices.Contains(m.InputModalities, "video") {
		add("understand-video", "input-output")
	}
	if text && m.ProfileURL != "" {
		add("complex_code_review", "model-card")
	}
	// Some catalogs publish a classifier pipeline tag for a dedicated reranker.
	// Specific retrieval and moderation operations take precedence over that tag.
	switch m.Kind {
	case provider.Rerank, provider.Embedding, provider.Moderation:
		return
	}
	switch m.Task {
	case "multimodal-embeddings", "text-embeddings", "feature-extraction":
		if !slices.Contains(m.Operations, provider.Embedding) {
			add("vectorize", "provider-task")
		}
	case "translation", "summarization", "text-classification", "image-classification", "image-to-text",
		"text-to-speech", "automatic-speech-recognition", "voice-activity-detection", "image-to-image",
		"object-detection", "image-segmentation", "audio-classification", "fill-mask", "token-classification":
		add(m.Task, "provider-task")
	}
}
