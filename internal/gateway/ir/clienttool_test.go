package ir

import (
	"strings"
	"testing"
)

func TestCustomInputSurvivesAnyStreamSplit(t *testing.T) {
	input := "*** Begin Patch\n+<a href=\"x\">\\n\t\u4e2d\U0001F600</a>\n"
	escaped := `{ "input" : "*** Begin Patch\n+<a href=\"x\">\\n\t\u4e2d\ud83d\ude00</a>\n"}`
	for _, args := range []string{CustomArgs(input), escaped} {
		if got := CustomInput(args); got != input {
			t.Fatalf("CustomInput(%q) = %q", args, got)
		}
		runes := []rune(args)
		for size := 1; size <= len(runes); size++ {
			var r CustomInputReader
			var b strings.Builder
			for at := 0; at < len(runes); at += size {
				b.WriteString(r.Write(string(runes[at:min(at+size, len(runes))])))
			}
			if b.String() != input {
				t.Fatalf("pieces of %d: got %q", size, b.String())
			}
		}
	}
}

func TestCustomInputOfUnexpectedArguments(t *testing.T) {
	for args, want := range map[string]string{
		`{"input":"a"}`:              "a",
		`{"patch":"a"}`:              "a",
		`"a"`:                        "a",
		`plain text`:                 "plain text",
		`{"input":{"k":1}}`:          `{"k":1}`,
		`{"input":"cut sho`:          "cut sho",
		"{\"input\":\"two\nlines\"}": "two\nlines",
		`{}`:                         "",
		`{"a":"1","b":"2"}`:          `{"a":"1","b":"2"}`,
	} {
		if got := CustomInput(args); got != want {
			t.Errorf("CustomInput(%s) = %q, want %q", args, got, want)
		}
	}
}

func TestFlatToolName(t *testing.T) {
	if got := FlatToolName("mcp__docs", "read"); got != "mcp__docs__read" {
		t.Fatal(got)
	}
	if FlatToolName("functions", "read") != "read" || FlatToolName("", "read") != "read" {
		t.Fatal("Codex's own functions keep their plain name")
	}
	long, other := FlatToolName(strings.Repeat("n", 60), "tool_a"), FlatToolName(strings.Repeat("n", 60), "tool_b")
	if len(long) != 64 || long == other {
		t.Fatalf("long names must be cut and stay apart: %q %q", long, other)
	}
	if a, b := FlatToolName("a.b", "c"), FlatToolName("a_b", "c"); a == b || strings.Contains(a, ".") {
		t.Fatalf("replaced characters must not merge two tools: %q %q", a, b)
	}
}
