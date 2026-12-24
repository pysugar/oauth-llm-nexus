package server

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
)

const (
	mPNG    = `data:image/png;base64,iVBORw0KGgo=`
	mParams = `{"type":"object","properties":{"a":{"type":"integer"}}}`
	mSchema = `{"type":"object","properties":{"zfield":{"type":"string"}},"required":["zfield"],"additionalProperties":false}`
	mFunc   = `{"type":"function","function":{"name":"f1","description":"d","parameters":` + mParams + `}}`
	mFunc2  = `{"type":"function","function":{"name":"f2","parameters":` + mParams + `}}`
	mCall   = `{"role":"assistant","content":null,"tool_calls":[{"id":"c1","type":"function","function":{"name":"f1","arguments":"{}"}}]}`
	mClaude = `{"name":"f1","input_schema":` + mParams + `}`
	mUse    = `{"role":"assistant","content":[{"type":"tool_use","id":"toolu_1","name":"f1","input":{}}]}`
)

// conversionMatrix says what becomes of every part of a request on every backend. want is a pattern
// the upstream body must match when the part gets there. The results are for Chat, Responses, Claude
// and Gemini upstreams, in that order:
//
//	ok            it arrives in the protocol's own form
//	~field        it arrives in another form, recorded as field=rewritten
//	-field        the upstream cannot take it, recorded as field=dropped
//	400           the request is refused, naming what cannot be converted
//	by design     it is left out without a record, on purpose
var conversionMatrix = []struct {
	client     ir.Protocol
	name, body string
	want       string
	results    [4]string
}{
	{ir.ProtoOpenAIChat, "function tool", `{"tools":[` + mFunc + `]}`, `"f1".*"a"`, [4]string{"ok", "ok", "ok", "ok"}},
	{ir.ProtoOpenAIChat, "custom tool", `{"tools":[{"type":"custom","custom":{"name":"apply_patch","description":"d","format":{"type":"grammar","grammar":{"syntax":"lark","definition":"start: X"}}}}]}`,
		`apply_patch.*start: X|start: X.*apply_patch`, [4]string{"ok", "ok", "~tools.custom", "~tools.custom"}},
	{ir.ProtoOpenAIChat, "custom tool history", `{"messages":[{"role":"user","content":"U1"},{"role":"assistant","content":null,"tool_calls":[{"id":"c1","type":"custom","custom":{"name":"apply_patch","input":"PATCHIN"}}]},{"role":"tool","tool_call_id":"c1","content":"PATCHOUT"}]}`,
		`PATCHIN.*PATCHOUT`, [4]string{"ok", "ok", "ok", "ok"}},
	{ir.ProtoOpenAIChat, "hosted tool", `{"tools":[{"type":"file_search"}]}`, `file_search`, [4]string{"ok", "400", "400", "400"}},
	{ir.ProtoOpenAIChat, "system message midway", `{"messages":[{"role":"user","content":"U1"},{"role":"assistant","content":"A1"},{"role":"system","content":"LATESYS"},{"role":"user","content":"U2"}]}`,
		`U1.*LATESYS.*U2`, [4]string{"ok", "ok", "~messages.system", "~messages.system"}},
	{ir.ProtoOpenAIChat, "reasoning_content history", `{"tools":[` + mFunc + `],"messages":[{"role":"user","content":"U1"},{"role":"assistant","content":"","reasoning_content":"OLDTHINK","tool_calls":[{"id":"c1","type":"function","function":{"name":"f1","arguments":"{}"}}]},{"role":"tool","tool_call_id":"c1","content":"R1"}]}`,
		`OLDTHINK`, [4]string{"ok", "ok", "by design", "ok"}},
	{ir.ProtoOpenAIChat, "image in a tool result", `{"tools":[` + mFunc + `],"messages":[{"role":"user","content":"U1"},` + mCall + `,{"role":"tool","tool_call_id":"c1","content":[{"type":"text","text":"R1"},{"type":"image_url","image_url":{"url":"` + mPNG + `"}}]}]}`,
		`R1.*iVBORw0KGgo`, [4]string{"ok", "ok", "ok", "ok"}},
	{ir.ProtoOpenAIChat, "image", `{"messages":[{"role":"user","content":[{"type":"image_url","image_url":{"url":"` + mPNG + `"}}]}]}`, `iVBORw0KGgo`, [4]string{"ok", "ok", "ok", "ok"}},
	{ir.ProtoOpenAIChat, "PDF", `{"messages":[{"role":"user","content":[{"type":"file","file":{"filename":"a.pdf","file_data":"data:application/pdf;base64,JVBERi0xLjQK"}}]}]}`, `JVBERi0xLjQK`, [4]string{"ok", "ok", "ok", "ok"}},
	// Responses gets audio as a file: whether a model takes it is the backend's to say.
	{ir.ProtoOpenAIChat, "audio", `{"messages":[{"role":"user","content":[{"type":"text","text":"x"},{"type":"input_audio","input_audio":{"data":"QVVESU8=","format":"wav"}}]}]}`, `QVVESU8=`, [4]string{"ok", "ok", "-messages.file", "ok"}},
	{ir.ProtoOpenAIChat, "JSON Schema", `{"response_format":{"type":"json_schema","json_schema":{"name":"n","schema":` + mSchema + `,"strict":true}}}`, `zfield`, [4]string{"ok", "ok", "ok", "ok"}},
	{ir.ProtoOpenAIChat, "JSON Schema with free keys", `{"response_format":{"type":"json_schema","json_schema":{"name":"n","schema":{"type":"object","additionalProperties":{"type":"integer"}}}}}`, `additionalProperties|responseSchema`, [4]string{"ok", "ok", "~response_format", "ok"}},
	{ir.ProtoOpenAIChat, "JSON object", `{"response_format":{"type":"json_object"}}`, `json_object|JSON object|application/json`, [4]string{"ok", "ok", "~response_format", "ok"}},
	{ir.ProtoOpenAIChat, "reasoning effort", `{"reasoning_effort":"high"}`, `(?i)"high"`, [4]string{"ok", "ok", "ok", "ok"}},
	{ir.ProtoOpenAIChat, "verbosity", `{"verbosity":"low"}`, `"verbosity":"low"`, [4]string{"ok", "ok", "-verbosity", "-verbosity"}},
	{ir.ProtoOpenAIChat, "prompt_cache_key", `{"prompt_cache_key":"PCK1"}`, `PCK1`, [4]string{"ok", "ok", "-prompt_cache_key", "-prompt_cache_key"}},
	{ir.ProtoOpenAIChat, "service_tier", `{"service_tier":"flex"}`, `flex`, [4]string{"ok", "ok", "-service_tier", "-service_tier"}},
	{ir.ProtoOpenAIChat, "stop", `{"stop":["STOPX"]}`, `STOPX`, [4]string{"ok", "-stop", "ok", "ok"}},
	{ir.ProtoOpenAIChat, "seed", `{"seed":424242}`, `424242`, [4]string{"ok", "-seed", "-seed", "ok"}},
	{ir.ProtoOpenAIChat, "penalties", `{"presence_penalty":0.25}`, `0\.25`, [4]string{"ok", "-presence_penalty", "-presence_penalty", "ok"}},
	{ir.ProtoOpenAIChat, "logprobs", `{"logprobs":true,"top_logprobs":3}`, `logprobs`, [4]string{"ok", "-logprobs", "-logprobs", "-logprobs"}},
	{ir.ProtoOpenAIChat, "named tool choice", `{"tools":[` + mFunc + `],"tool_choice":{"type":"function","function":{"name":"f1"}}}`, `tool_choice":\{[^}]*f1|allowedFunctionNames":\["f1"\]`, [4]string{"ok", "ok", "ok", "ok"}},
	{ir.ProtoOpenAIChat, "allowed tools, required", `{"tools":[` + mFunc + `,` + mFunc2 + `],"tool_choice":{"type":"allowed_tools","allowed_tools":{"mode":"required","tools":[{"type":"function","function":{"name":"f1"}}]}}}`,
		`"allowed_tools"|"any"|allowedFunctionNames":\["f1"\]`, [4]string{"ok", "ok", "~tool_choice.allowed_tools", "ok"}},
	{ir.ProtoOpenAIChat, "allowed tools, auto", `{"tools":[` + mFunc + `,` + mFunc2 + `],"tool_choice":{"type":"allowed_tools","allowed_tools":{"mode":"auto","tools":[{"type":"function","function":{"name":"f1"}}]}}}`,
		`"allowed_tools"|^([^f]|f[^2])*$`, [4]string{"ok", "ok", "~tool_choice.allowed_tools", "~tool_choice.allowed_tools"}},

	{ir.ProtoOpenAIResp, "function tool", `{"tools":[{"type":"function","name":"f1","parameters":` + mParams + `}]}`, `"f1".*"a"`, [4]string{"ok", "ok", "ok", "ok"}},
	{ir.ProtoOpenAIResp, "custom tool", `{"tools":[{"type":"custom","name":"apply_patch","description":"d","format":{"type":"grammar","syntax":"lark","definition":"start: X"}}]}`,
		`apply_patch.*start: X|start: X.*apply_patch`, [4]string{"~tools.custom", "ok", "~tools.custom", "~tools.custom"}},
	{ir.ProtoOpenAIResp, "namespace", `{"tools":[{"type":"namespace","name":"ns","description":"d","tools":[{"type":"function","name":"inner1","parameters":` + mParams + `}]}]}`,
		`ns__inner1|"namespace"`, [4]string{"~tools.namespace", "ok", "~tools.namespace", "~tools.namespace"}},
	{ir.ProtoOpenAIResp, "tools in the input", `{"input":[{"type":"additional_tools","role":"developer","tools":[{"type":"namespace","name":"functions","tools":[{"type":"custom","name":"apply_patch","description":"d"}]}]},{"type":"message","role":"user","content":"U1"}]}`,
		`"apply_patch".*U1|U1.*"apply_patch"`, [4]string{"~tools.custom", "ok", "~tools.custom", "~tools.custom"}},
	{ir.ProtoOpenAIResp, "tool search", `{"tools":[{"type":"tool_search","execution":"client","description":"FINDTOOLS","parameters":` + mParams + `}],"input":[{"role":"user","content":"U1"},{"type":"tool_search_call","call_id":"ts1","execution":"client","arguments":{"query":"Q1"}},{"type":"tool_search_output","call_id":"ts1","execution":"client","tools":[{"type":"function","name":"found1","parameters":` + mParams + `}]}]}`,
		`FINDTOOLS.*Q1.*found1|Q1.*found1.*FINDTOOLS`, [4]string{"~input.tool_search_output", "ok", "~input.tool_search_output", "~input.tool_search_output"}},
	{ir.ProtoOpenAIResp, "local shell", `{"tools":[{"type":"local_shell"}]}`, `local_shell`, [4]string{"~tools.local_shell", "ok", "~tools.local_shell", "~tools.local_shell"}},
	{ir.ProtoOpenAIResp, "hosted tool", `{"tools":[{"type":"code_interpreter","container":{"type":"auto"}}]}`, `code_interpreter`, [4]string{"400", "ok", "400", "400"}},
	{ir.ProtoOpenAIResp, "custom tool history", `{"input":[{"role":"user","content":"U1"},{"type":"custom_tool_call","call_id":"cc1","name":"apply_patch","input":"PATCHIN"},{"type":"custom_tool_call_output","call_id":"cc1","output":"PATCHOUT"},{"role":"user","content":"U2"}]}`,
		`PATCHIN.*PATCHOUT.*U2`, [4]string{"ok", "ok", "ok", "ok"}},
	{ir.ProtoOpenAIResp, "local shell history", `{"input":[{"role":"user","content":"U1"},{"type":"local_shell_call","call_id":"ls1","action":{"type":"exec","command":["LSCMD"]},"status":"completed"},{"type":"local_shell_call_output","call_id":"ls1","output":"LSOUT"},{"role":"user","content":"U2"}]}`,
		`LSCMD.*LSOUT.*U2`, [4]string{"ok", "ok", "ok", "ok"}},
	{ir.ProtoOpenAIResp, "developer message midway", `{"input":[{"role":"user","content":"U1"},{"role":"assistant","content":"A1"},{"role":"developer","content":"LATESYS"},{"role":"user","content":"U2"}]}`,
		`U1.*LATESYS.*U2`, [4]string{"~messages.system", "ok", "~messages.system", "~messages.system"}},
	{ir.ProtoOpenAIResp, "audio", `{"input":[{"role":"user","content":[{"type":"input_text","text":"x"},{"type":"input_audio","input_audio":{"data":"QVVESU8=","format":"wav"}}]}]}`, `QVVESU8=`, [4]string{"ok", "ok", "-messages.file", "ok"}},
	{ir.ProtoOpenAIResp, "image in a tool result", `{"input":[{"role":"user","content":"U1"},{"type":"function_call","call_id":"c1","name":"f1","arguments":"{}"},{"type":"function_call_output","call_id":"c1","output":[{"type":"input_text","text":"R1"},{"type":"input_image","image_url":"` + mPNG + `"}]}]}`,
		`R1.*iVBORw0KGgo`, [4]string{"ok", "ok", "ok", "ok"}},
	{ir.ProtoOpenAIResp, "PDF", `{"input":[{"role":"user","content":[{"type":"input_file","filename":"a.pdf","file_data":"data:application/pdf;base64,JVBERi0xLjQK"}]}]}`, `JVBERi0xLjQK`, [4]string{"ok", "ok", "ok", "ok"}},
	{ir.ProtoOpenAIResp, "PDF by URL", `{"input":[{"role":"user","content":[{"type":"input_file","file_url":"https://x.test/a.pdf"}]}]}`, `https://x.test/a.pdf`, [4]string{"ok", "ok", "ok", "ok"}},
	{ir.ProtoOpenAIResp, "uploaded file", `{"input":[{"role":"user","content":[{"type":"input_text","text":"U1"},{"type":"input_file","file_id":"FILEID"}]}]}`, `FILEID`, [4]string{"-messages.file", "ok", "-messages.file", "-messages.file"}},
	{ir.ProtoOpenAIResp, "verbosity", `{"text":{"verbosity":"low"}}`, `"verbosity":"low"`, [4]string{"-verbosity", "ok", "-verbosity", "-verbosity"}},
	{ir.ProtoOpenAIResp, "JSON Schema", `{"text":{"format":{"type":"json_schema","name":"n","schema":` + mSchema + `,"strict":true}}}`, `zfield`, [4]string{"ok", "ok", "ok", "ok"}},
	{ir.ProtoOpenAIResp, "sealed reasoning", `{"store":false,"input":[{"role":"user","content":"U1"},{"type":"reasoning","id":"r1","summary":[],"encrypted_content":"SEALEDX"},{"role":"assistant","content":"A1"},{"role":"user","content":"U2"}]}`,
		`SEALEDX`, [4]string{"by design", "ok", "by design", "by design"}},
	{ir.ProtoOpenAIResp, "compaction item", `{"input":[{"type":"compaction","encrypted_content":"SEALEDX"},{"role":"user","content":"U2"}]}`, `SEALEDX`, [4]string{"-input.compaction", "ok", "-input.compaction", "-input.compaction"}},

	{ir.ProtoAnthropic, "function tool", `{"tools":[` + mClaude + `]}`, `"f1".*"a"|"a".*"f1"`, [4]string{"ok", "ok", "ok", "ok"}},
	{ir.ProtoAnthropic, "hosted tool", `{"tools":[{"type":"code_execution_20260120","name":"code_execution"}]}`, `code_execution`, [4]string{"400", "400", "ok", "400"}},
	{ir.ProtoAnthropic, "adaptive thinking with effort", `{"thinking":{"type":"adaptive"},"output_config":{"effort":"high"}}`, `(?i)"high"`, [4]string{"ok", "ok", "ok", "ok"}},
	{ir.ProtoAnthropic, "thinking budget", `{"thinking":{"type":"enabled","budget_tokens":6000}}`, `effort|thinkingLevel|budget`, [4]string{"ok", "ok", "ok", "ok"}},
	{ir.ProtoAnthropic, "image in a tool result", `{"tools":[` + mClaude + `],"messages":[{"role":"user","content":"U1"},` + mUse + `,{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_1","content":[{"type":"text","text":"R1"},{"type":"image","source":{"type":"base64","media_type":"image/png","data":"iVBORw0KGgo="}}]}]}]}`,
		`R1.*iVBORw0KGgo`, [4]string{"ok", "ok", "ok", "ok"}},
	{ir.ProtoAnthropic, "PDF document", `{"messages":[{"role":"user","content":[{"type":"document","source":{"type":"base64","media_type":"application/pdf","data":"JVBERi0xLjQK"}}]}]}`, `JVBERi0xLjQK`, [4]string{"ok", "ok", "ok", "ok"}},
	{ir.ProtoAnthropic, "text document", `{"messages":[{"role":"user","content":[{"type":"document","title":"DOCTITLE","source":{"type":"text","media_type":"text/plain","data":"DOCTEXT"}}]}]}`, `DOCTITLE.*DOCTEXT|DOCTEXT.*DOCTITLE`, [4]string{"ok", "ok", "ok", "ok"}},
	{ir.ProtoAnthropic, "document of blocks", `{"messages":[{"role":"user","content":[{"type":"document","source":{"type":"content","content":[{"type":"text","text":"DOCTEXT"}]}}]}]}`, `DOCTEXT`, [4]string{"ok", "ok", "ok", "ok"}},
	{ir.ProtoAnthropic, "search result", `{"messages":[{"role":"user","content":[{"type":"search_result","source":"https://x.test/s","title":"SRTITLE","content":[{"type":"text","text":"SRTEXT"}]},{"type":"text","text":"U1"}]}]}`,
		`SRTITLE.*x.test/s.*SRTEXT.*U1|SRTEXT.*x.test/s.*SRTITLE.*U1`, [4]string{"ok", "ok", "ok", "ok"}},
	{ir.ProtoAnthropic, "unknown block", `{"messages":[{"role":"user","content":[{"type":"container_upload","file_id":"FILEID"},{"type":"text","text":"U1"}]}]}`,
		`FILEID`, [4]string{"-messages.container_upload", "-messages.container_upload", "ok", "-messages.container_upload"}},
	{ir.ProtoAnthropic, "thinking history", `{"thinking":{"type":"adaptive"},"tools":[` + mClaude + `],"messages":[{"role":"user","content":"U1"},{"role":"assistant","content":[{"type":"thinking","thinking":"OLDTHINK","signature":"S"},{"type":"tool_use","id":"toolu_1","name":"f1","input":{}}]},{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_1","content":"R1"}]}]}`,
		`OLDTHINK`, [4]string{"by design", "ok", "by design", "ok"}}, // "S" is no Claude signature
	{ir.ProtoAnthropic, "JSON Schema", `{"output_config":{"format":{"type":"json_schema","schema":` + mSchema + `}}}`, `zfield`, [4]string{"ok", "ok", "ok", "ok"}},
	{ir.ProtoAnthropic, "text after a tool result", `{"tools":[` + mClaude + `],"messages":[{"role":"user","content":"U1"},` + mUse + `,{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_1","content":"R1"},{"type":"text","text":"AFTERTXT"}]}]}`,
		`R1.*AFTERTXT`, [4]string{"ok", "ok", "ok", "ok"}},
	{ir.ProtoAnthropic, "tool search", `{"tools":[{"type":"tool_search_tool_regex_20251119","name":"tool_search_tool_regex"},{"name":"f1","input_schema":` + mParams + `,"defer_loading":true}]}`,
		`tool_search_tool_regex`, [4]string{"-tools.tool_search", "-tools.tool_search", "ok", "-tools.tool_search"}},
	{ir.ProtoAnthropic, "one tool at a time", `{"tools":[` + mClaude + `],"tool_choice":{"type":"auto","disable_parallel_tool_use":true}}`, `parallel`, [4]string{"ok", "ok", "ok", "-parallel_tool_calls"}},
	{ir.ProtoAnthropic, "top_k", `{"top_k":37}`, `37`, [4]string{"-top_k", "-top_k", "ok", "ok"}},
	{ir.ProtoAnthropic, "context management", `{"context_management":{"edits":[{"type":"CTXEDIT"}]}}`, `CTXEDIT`, [4]string{"-context_management", "-context_management", "ok", "-context_management"}},

	{ir.ProtoGemini, "function tool", `{"tools":[{"functionDeclarations":[{"name":"f1","parametersJsonSchema":` + mParams + `}]}]}`, `"f1".*"a"|"a".*"f1"`, [4]string{"ok", "ok", "ok", "ok"}},
	{ir.ProtoGemini, "hosted tool", `{"tools":[{"code_execution":{}}]}`, `code_execution`, [4]string{"400", "400", "400", "ok"}},
	{ir.ProtoGemini, "audio", `{"contents":[{"role":"user","parts":[{"text":"x"},{"inlineData":{"mimeType":"audio/wav","data":"QVVESU8="}}]}]}`, `QVVESU8=`, [4]string{"ok", "ok", "-messages.file", "ok"}},
	{ir.ProtoGemini, "PDF", `{"contents":[{"role":"user","parts":[{"inlineData":{"mimeType":"application/pdf","data":"JVBERi0xLjQK"}}]}]}`, `JVBERi0xLjQK`, [4]string{"ok", "ok", "ok", "ok"}},
	{ir.ProtoGemini, "thinkingLevel", `{"generationConfig":{"thinkingConfig":{"thinkingLevel":"HIGH"}}}`, `(?i)"high"`, [4]string{"ok", "ok", "ok", "ok"}},
	{ir.ProtoGemini, "JSON Schema", `{"generationConfig":{"responseMimeType":"application/json","responseJsonSchema":` + mSchema + `}}`, `zfield`, [4]string{"ok", "ok", "ok", "ok"}},
	{ir.ProtoGemini, "function call without id", `{"contents":[{"role":"user","parts":[{"text":"U1"}]},{"role":"model","parts":[{"functionCall":{"name":"f1","args":{}}}]},{"role":"user","parts":[{"functionResponse":{"name":"f1","response":{"r":"R1"}}}]}]}`,
		`f1.*R1`, [4]string{"ok", "ok", "ok", "ok"}},
	{ir.ProtoGemini, "several allowed functions", `{"tools":[{"functionDeclarations":[{"name":"f1"},{"name":"f2"},{"name":"f3"}]}],"toolConfig":{"functionCallingConfig":{"mode":"ANY","allowedFunctionNames":["f1","f3"]}}}`,
		`"allowed_tools"|"any"|"required"|allowedFunctionNames`, [4]string{"~tool_choice.allowed_tools", "ok", "~tool_choice.allowed_tools", "ok"}},
	{ir.ProtoGemini, "safetySettings", `{"safety_settings":[{"category":"HARM_CATEGORY_HARASSMENT","threshold":"BLOCK_NONE"}]}`, `BLOCK_NONE`, [4]string{"-safetySettings", "-safetySettings", "-safetySettings", "ok"}},
	{ir.ProtoGemini, "speech output", `{"generationConfig":{"speechConfig":{"voiceConfig":"VOICEX"}}}`, `VOICEX`, [4]string{"-generationConfig.speechConfig", "-generationConfig.speechConfig", "-generationConfig.speechConfig", "ok"}},
}

func TestConversionMatrix(t *testing.T) {
	up := newConvUpstream(t)
	for _, c := range conversionMatrix {
		body := make(map[string]any)
		for k, v := range convHello[c.client] {
			body[k] = v
		}
		if err := json.Unmarshal([]byte(c.body), &body); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		want := regexp.MustCompile(c.want)
		for i, target := range convProtocols {
			result := c.results[i]
			rec := up.call(c.client, target, true, body)
			record := rec.Header().Get("X-Nexus-Conversion")
			fail := func(what string) {
				t.Errorf("%s / %s to %s: want %q, %s\n  record: %s\n  reply:  %d %.300s\n  sent:   %.1500s",
					c.client, c.name, target, result, what, record, rec.Code, rec.Body, up.sent)
			}
			if result == "400" {
				if rec.Code != 400 || up.sent != nil || !strings.Contains(rec.Body.String(), "tool(s)") {
					fail("got no refusal")
				}
				continue
			}
			if rec.Code != 200 {
				fail("got an error")
				continue
			}
			if (record == "") != (c.client == target) {
				fail("only a translated request has a record")
			}
			arrives := want.Match(up.sent)
			switch {
			case result == "ok":
				if !arrives || strings.Contains(record, "=dropped") {
					fail("it is lost")
				}
			case result == "by design":
				if arrives || strings.Contains(record, "=") {
					fail("the design has changed")
				}
			case result[0] == '~':
				if !arrives || !strings.Contains(record, result[1:]+"=rewritten") {
					fail("it is lost or not recorded")
				}
			case result[0] == '-':
				if arrives || !strings.Contains(record, result[1:]+"=dropped") {
					fail("it is not recorded")
				}
			}
		}
	}
}
