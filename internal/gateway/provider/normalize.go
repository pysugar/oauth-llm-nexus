package provider

import (
	"regexp"
	"strings"
)

var canonicalVendorPrefixes = []string{
	"@cf/", // Cloudflare Workers AI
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
	"zai-org/",
	"thudm/",
	"01-ai/",
	"cohere/",
	"inclusionai/",
	"stepfun-ai/",
	"moonshotai/",
	"minimax/",
	"minimaxai/",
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
	":cloud", // Ollama's hosted models
}

// taggedCloud matches Ollama's hosted models with a size: gpt-oss:120b-cloud.
var taggedCloud = regexp.MustCompile(`:(\d+b)-cloud$`)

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

	s = taggedCloud.ReplaceAllString(s, "-$1")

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

// datedModel matches an ID that ends in a release date or number: gpt-4o-2024-08-06,
// claude-haiku-4-5-20251001, gpt-4-0613, gemini-2.5-pro-preview-05-06, gemini-2.0-flash-001.
var datedModel = regexp.MustCompile(`^(.+?)[-@](\d{4}-\d{2}-\d{2}|\d{8}|\d{6}|\d{2}-\d{4}|\d{2}-\d{2}|\d{4}|00\d)$`)

// UndatedNames returns the names a dated release may also go by without its date, or nil when id
// has no date.
func UndatedNames(id string) []string {
	m := datedModel.FindStringSubmatch(id)
	if m == nil {
		return nil
	}
	names := []string{m[1]}
	for _, stage := range []string{"-preview", "-exp"} {
		if base, ok := strings.CutSuffix(m[1], stage); ok {
			names = append(names, base)
		}
	}
	return names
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
