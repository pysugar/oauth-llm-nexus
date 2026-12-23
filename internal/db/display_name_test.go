package db

import "testing"

func TestInferDisplayName(t *testing.T) {
	for id, want := range map[string]string{
		"gpt-6.3-astra":                       "GPT-6.3 Astra",
		"gpt-5.5-2026-04-23":                  "GPT-5.5 2026-04-23",
		"gpt-4o-mini":                         "GPT-4o Mini",
		"gpt-3.5-turbo-16k":                   "GPT-3.5 Turbo 16K",
		"o4-mini-high":                        "o4 Mini High",
		"pkm-chat":                            "PKM Chat",
		"gemini-4-argon":                      "Gemini 4 Argon",
		"deepseek-v4-pro":                     "DeepSeek V4 Pro",
		"DeepSeek-V4-Flash":                   "DeepSeek V4 Flash",
		"glm-5.3:cloud":                       "GLM 5.3 (cloud)",
		"@cf/openai/gpt-oss-120b":             "GPT-OSS 120B",
		"@cf/google/gemma-4-26b-a4b-it":       "Gemma 4 26B A4B It",
		"moonshotai/kimi-k3.1-pro":            "Kimi K3.1 Pro",
		"@cf/meta/llama-3.3-70b-instruct-fp8": "Llama 3.3 70B Instruct FP8",
		"~z-ai/glm-latest:free":               "GLM Latest (free)",
		"claude-3-haiku":                      "Claude 3 Haiku",
		"/":                                   "/",
		"":                                    "",
	} {
		if got := InferDisplayName(id); got != want {
			t.Errorf("InferDisplayName(%q) = %q, want %q", id, got, want)
		}
	}
}
