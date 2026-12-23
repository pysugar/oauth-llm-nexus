package db

import (
	"regexp"
	"strings"
)

// displayWords holds spellings that capitalizing the first letter gets wrong.
var displayWords = map[string]string{
	"gpt": "GPT", "chatgpt": "ChatGPT", "oss": "OSS", "glm": "GLM", "pkm": "PKM",
	"deepseek": "DeepSeek", "minimax": "MiniMax", "minicpm": "MiniCPM", "openrouter": "OpenRouter",
}

var (
	displayDate  = regexp.MustCompile(`-\d{4}-\d{2}-\d{2}$`)
	displayUpper = regexp.MustCompile(`^(?:[ae]?\d+(?:\.\d+)?[bkm]|fp\d+)$`) // sizes and precisions: 70b, 16k, a4b, fp8
	displayLower = regexp.MustCompile(`^o\d`)                                // the OpenAI o-series
)

// InferDisplayName turns a model ID into a readable name: the vendor path goes, a release date
// stays whole, and a ":tag" follows in parentheses.
func InferDisplayName(modelID string) string {
	name := strings.TrimPrefix(modelID, "~")
	if i := strings.LastIndex(name, "/"); i >= 0 && i < len(name)-1 {
		name = name[i+1:]
	}
	name, tag, _ := strings.Cut(name, ":")
	date := displayDate.FindString(name)
	words := strings.FieldsFunc(strings.TrimSuffix(name, date), func(r rune) bool { return r == '-' || r == '_' || r == ' ' })
	for i, word := range words {
		switch known, ok := displayWords[word]; {
		case ok:
			words[i] = known
		case displayUpper.MatchString(word):
			words[i] = strings.ToUpper(word)
		case !displayLower.MatchString(word):
			words[i] = strings.ToUpper(word[:1]) + word[1:]
		}
	}
	if len(words) > 1 && words[0] == "GPT" {
		words = append([]string{"GPT-" + words[1]}, words[2:]...)
	}
	out := strings.Join(words, " ")
	if out == "" {
		return modelID
	}
	if date != "" {
		out += " " + date[1:]
	}
	if tag != "" {
		out += " (" + tag + ")"
	}
	return out
}
