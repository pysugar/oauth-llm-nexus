package provider

import "strings"

var canonicalVendorPrefixes = []string{
	"deepseek/",
	"deepseek-ai/",
	"google/",
	"meta-llama/",
	"meta/",
	"qwen/",
	"mistralai/",
	"anthropic/",
	"openai/",
	"nvidia/",
	"microsoft/",
	"z-ai/",
	"thudm/",
	"01-ai/",
	"cohere/",
	"inclusionai/",
	"stepfun-ai/",
	"moonshotai/",
	"minimax/",
	"x-ai/",
	"perplexity/",
	"nousresearch/",
	"models/",
}

var canonicalTierSuffixes = []string{
	":free",
	":latest",
	":beta",
	":exacto",
	":nitro",
	":extended",
}

// CanonicalModelID normalizes vendor namespaces, routing suffixes (e.g. :free), casing,
// and well-known official aliases so equivalent models across providers group cleanly.
func CanonicalModelID(rawID string) string {
	s := strings.ToLower(strings.TrimSpace(rawID))
	if s == "" {
		return ""
	}

	// Strip iterative tier suffixes first (e.g., ":free").
	for {
		trimmed := s
		for _, sfx := range canonicalTierSuffixes {
			trimmed = strings.TrimSuffix(trimmed, sfx)
		}
		if trimmed == s {
			break
		}
		s = trimmed
	}

	// Strip known vendor or catalog namespaces iteratively.
	for {
		trimmed := s
		for _, pfx := range canonicalVendorPrefixes {
			if strings.HasPrefix(trimmed, pfx) && len(trimmed) > len(pfx) {
				trimmed = strings.TrimPrefix(trimmed, pfx)
			}
		}
		if trimmed == s {
			break
		}
		s = trimmed
	}

	switch s {
	case "deepseek-reasoner":
		return "deepseek-r1"
	}
	return s
}

// modelVendors maps the family name that starts a model ID to the company that trained it.
var modelVendors = []struct{ prefix, vendor string }{
	{"gpt", "OpenAI"}, {"chatgpt", "OpenAI"}, {"o1", "OpenAI"}, {"o3", "OpenAI"}, {"o4", "OpenAI"},
	{"gemini", "Google"}, {"gemma", "Google"}, {"antigravity", "Google"}, {"deep-research", "Google"},
	{"claude", "Anthropic"}, {"deepseek", "DeepSeek"}, {"qwen", "Qwen"}, {"glm", "Z.ai"}, {"kimi", "Moonshot"},
	{"minimax", "MiniMax"}, {"llama", "Meta"}, {"mistral", "Mistral"}, {"magistral", "Mistral"}, {"nemotron", "NVIDIA"},
	{"grok", "xAI"}, {"step", "StepFun"}, {"hy", "Tencent"}, {"mimo", "Xiaomi"}, {"minicpm", "OpenBMB"},
	{"granite", "IBM"},
}

// ModelVendor names the maker of a model from its ID, whichever backend serves it. Unknown families return "".
func ModelVendor(id string) string {
	name := strings.ToLower(id[strings.LastIndex(id, "/")+1:])
	for _, row := range modelVendors {
		if strings.HasPrefix(name, row.prefix) {
			return row.vendor
		}
	}
	return ""
}
