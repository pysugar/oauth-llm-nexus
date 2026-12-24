package codec

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
)

func TestOpenAIFamilyEffortMerge(t *testing.T) {
	const original = `{"model":"m","reasoning":{"mode":"pro","summary":"auto"},"input":"test","temperature":0.2,"top_p":1,"top_logprobs":1,"include":["message.output_text.logprobs","reasoning.encrypted_content"],"store":false}`
	got, _, err := ApplyOpenAIFamilyEffort(ir.ProtoOpenAIResp, []byte(original), "high")
	var obj map[string]json.RawMessage
	if err != nil || json.Unmarshal(got, &obj) != nil {
		t.Fatalf("bad Responses JSON: %s %v", got, err)
	}
	var reasoning map[string]string
	var include []string
	if json.Unmarshal(obj["reasoning"], &reasoning) != nil || reasoning["mode"] != "pro" || reasoning["summary"] != "auto" || reasoning["effort"] != "high" ||
		json.Unmarshal(obj["include"], &include) != nil || !slices.Equal(include, []string{"reasoning.encrypted_content"}) || string(obj["store"]) != "false" {
		t.Fatalf("lost Responses fields: %s", got)
	}
	for _, key := range []string{"temperature", "top_p", "top_logprobs"} {
		if _, ok := obj[key]; ok {
			t.Errorf("kept incompatible %s", key)
		}
	}
	for _, tc := range []struct {
		proto              ir.Protocol
		in, fallback, want string
	}{
		{ir.ProtoOpenAIChat, `{"model":"m", "stream":true}`, "xhigh", `{"model":"m", "stream":true,"reasoning_effort":"xhigh"}`},
		{ir.ProtoOpenAIChat, `{"reasoning_effort":"none","temperature":0.3}`, "high", `{"reasoning_effort":"none","temperature":0.3}`},
		{ir.ProtoOpenAIResp, `{"reasoning":{"effort":"low","summary":"auto"}}`, "high", `{"reasoning":{"effort":"low","summary":"auto"}}`},
		{ir.ProtoOpenAIResp, `{"input":"hi", "reasoning":null}`, "medium", `{"input":"hi", "reasoning":{"effort":"medium"}}`},
		{ir.ProtoOpenAIChat, `{"temperature":0.3}`, "", `{"temperature":0.3}`},
		{ir.ProtoOpenAIChat, `{"logprobs":true}`, "high", `{"reasoning_effort":"high"}`},
	} {
		got, filled, err := ApplyOpenAIFamilyEffort(tc.proto, []byte(tc.in), tc.fallback)
		added := tc.fallback != "" && !strings.Contains(tc.in, `"effort"`) && !strings.Contains(tc.in, "reasoning_effort")
		if err != nil || string(got) != tc.want || filled != added {
			t.Errorf("%s: %s filled=%v %v", tc.in, got, filled, err)
		}
	}
}
