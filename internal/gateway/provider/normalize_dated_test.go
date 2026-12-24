package provider

import (
	"slices"
	"testing"
)

func TestUndatedNames(t *testing.T) {
	for id, want := range map[string][]string{
		"gpt-4o-2024-08-06":            {"gpt-4o"},
		"claude-haiku-4-5-20251001":    {"claude-haiku-4-5"},
		"openai/gpt-4-0613":            {"openai/gpt-4"},
		"gemini-2.5-pro-preview-05-06": {"gemini-2.5-pro-preview", "gemini-2.5-pro"},
		"gemini-flash-preview-09-2025": {"gemini-flash-preview", "gemini-flash"},
		"gemini-2.0-flash-001":         {"gemini-2.0-flash"},
		"claude-opus-4-1@20250805":     {"claude-opus-4-1"},
		"gpt-4o":                       nil,
		"claude-opus-5-6":              nil,
		"qwen3-235b-a22b":              nil,
		"o3":                           nil,
	} {
		if got := UndatedNames(id); !slices.Equal(got, want) {
			t.Errorf("%s: got %q, want %q", id, got, want)
		}
	}
}
