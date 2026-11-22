package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"

	"github.com/pysugar/oauth-llm-nexus/internal/gateway/codec"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/codecs"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/sse"
)

func checkTestResponse(proto ir.Protocol, raw []byte, req gatewayTestRequest, res *gatewayTestResponse) {
	if !res.OK {
		res.Error = truncateText(codec.ParseUpstreamError(res.StatusCode, raw).Message, 240)
		return
	}
	if !req.Stream {
		if ge := probeJSONError(res.StatusCode, raw); ge != nil {
			res.OK = false
			res.Code = "invalid_test_result"
			res.Error = ge.Message
			return
		}
	}
	var err error
	switch proto {
	case testEmbeddings:
		res.Text, err = checkEmbeddingSample(raw)
	case testRerank:
		res.Text, err = checkRerankSample(raw)
	default:
		var parts []ir.Part
		if req.Stream {
			parts, err = streamTestParts(proto, raw, res)
		} else {
			parts, err = jsonTestParts(proto, raw, res)
		}
		if err == nil {
			res.Text, err = checkChatSample(parts, req)
		}
	}
	if err != nil {
		res.OK = false
		res.Code = "invalid_test_result"
		res.Error = err.Error()
	}
}

func checkEmbeddingSample(raw []byte) (string, error) {
	var obj struct {
		Data []struct {
			Index     *int
			Embedding []*float64
		}
	}
	if json.Unmarshal(raw, &obj) != nil || len(obj.Data) != 2 {
		return "", errors.New("expected two embedding vectors")
	}
	seen := [2]bool{}
	dim := len(obj.Data[0].Embedding)
	for _, row := range obj.Data {
		if row.Index == nil || *row.Index < 0 || *row.Index >= len(seen) || seen[*row.Index] || dim == 0 || len(row.Embedding) != dim {
			return "", errors.New("embedding vectors need distinct input indices and equal, nonzero dimensions")
		}
		seen[*row.Index] = true
		for _, value := range row.Embedding {
			if value == nil || math.IsNaN(*value) || math.IsInf(*value, 0) {
				return "", errors.New("embedding vector contains an invalid value")
			}
		}
	}
	return fmt.Sprintf("2 vectors · %d dimensions", dim), nil
}

func checkRerankSample(raw []byte) (string, error) {
	type result struct {
		Index *int
		Score *float64 `json:"relevance_score"`
	}
	var obj struct {
		Results []result
		Data    []result
	}
	if err := json.Unmarshal(raw, &obj); err != nil {
		return "", errors.New("invalid rerank response")
	}
	rows := obj.Results
	if rows == nil {
		rows = obj.Data
	} // Voyage returns data; Cohere and Jina return results.
	if len(rows) != 2 {
		return "", errors.New("expected two ranked documents")
	}
	for i, row := range rows {
		if row.Index == nil || *row.Index != 1-i || row.Score == nil || math.IsNaN(*row.Score) || math.IsInf(*row.Score, 0) {
			return "", errors.New("expected the relevant document first, with valid indices and scores")
		}
	}
	if *rows[0].Score <= *rows[1].Score {
		return "", errors.New("relevant document must receive a higher score")
	}
	return fmt.Sprintf("Document 1 ranked first · relevance %.4g", *rows[0].Score), nil
}

func checkChatSample(parts []ir.Part, req gatewayTestRequest) (string, error) {
	if !req.Tools {
		if text := strings.TrimSpace(ir.TextOf(parts)); text != "" {
			return truncateText(text, 320), nil
		}
		return "", errors.New("response contains no assistant text")
	}
	prompt := strings.TrimSpace(req.Prompt)
	checkTokyo := prompt == "" || prompt == defaultToolPrompt
	for _, p := range parts {
		if p.Kind != ir.KindToolCall || p.Name != "get_weather" {
			continue
		}
		var args struct{ City string }
		if json.Unmarshal([]byte(p.Args), &args) != nil || strings.TrimSpace(args.City) == "" {
			continue
		}
		if checkTokyo {
			city, _, _ := strings.Cut(args.City, ",")
			if !strings.EqualFold(strings.TrimSpace(city), "Tokyo") {
				continue
			}
		}
		return "get_weather(" + truncateText(p.Args, 240) + ")", nil
	}
	if checkTokyo {
		return "", errors.New("expected a get_weather tool call with Tokyo as the city")
	}
	return "", errors.New("expected a get_weather tool call with a city argument")
}

func streamTestParts(proto ir.Protocol, raw []byte, res *gatewayTestResponse) ([]ir.Part, error) {
	dec := codecs.MustFor(proto).NewDecoder(codec.Quirks{})
	col := ir.NewCollector()
	rd := sse.NewReader(bytes.NewReader(raw))
	for {
		frame, err := rd.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		events, done, ge := dec.DecodeFrame(frame)
		if ge != nil {
			return nil, ge
		}
		for _, e := range events {
			col.Add(e)
		}
		if done {
			break
		}
	}
	if !dec.Complete() {
		return nil, errors.New("stream ended without a completion event")
	}
	for _, e := range dec.Flush() {
		col.Add(e)
	}
	if ge := col.Err(); ge != nil {
		return nil, ge
	}
	reply := col.Build()
	res.FinishReason, res.Usage = reply.FinishReason, reply.Usage
	return reply.Content, nil
}

func jsonTestParts(proto ir.Protocol, raw []byte, res *gatewayTestResponse) ([]ir.Part, error) {
	type function struct {
		Name, Arguments string
		Args            json.RawMessage
	}
	type block struct {
		Type, Text, Name string
		Thought          bool
		Input            json.RawMessage
		FunctionCall     *function
	}
	var obj struct {
		Choices []struct {
			Finish  string `json:"finish_reason"`
			Message struct {
				Content json.RawMessage
				Calls   []struct{ Function function } `json:"tool_calls"`
			}
		}
		Status     string
		OutputText string `json:"output_text"`
		Content    []block
		StopReason string `json:"stop_reason"`
		Candidates []struct {
			FinishReason string
			Content      struct{ Parts []block }
		}
		Usage, UsageMetadata any
	}
	if json.Unmarshal(raw, &obj) != nil {
		return nil, errors.New("invalid JSON response")
	}
	var parts []ir.Part
	addText := func(text string) { parts = append(parts, ir.Part{Kind: ir.KindText, Text: text}) }
	addCall := func(name, args string) { parts = append(parts, ir.Part{Kind: ir.KindToolCall, Name: name, Args: args}) }
	res.Usage = obj.Usage
	switch proto {
	case ir.ProtoOpenAIChat:
		if len(obj.Choices) > 0 {
			c := obj.Choices[0]
			res.FinishReason = c.Finish
			var text string
			if json.Unmarshal(c.Message.Content, &text) == nil {
				addText(text)
			} else {
				var blocks []block
				if json.Unmarshal(c.Message.Content, &blocks) == nil {
					for _, b := range blocks {
						if b.Type == "text" {
							addText(b.Text)
						}
					}
				}
			}
			for _, call := range c.Message.Calls {
				addCall(call.Function.Name, call.Function.Arguments)
			}
		}
	case ir.ProtoOpenAIResp:
		res.FinishReason = obj.Status
		if obj.Status != "" && obj.Status != "completed" {
			return nil, fmt.Errorf("response status: %s", obj.Status)
		}
		_, parts = extractResponsesJSONTurn(raw)
		if obj.OutputText != "" && ir.TextOf(parts) == "" {
			addText(obj.OutputText)
		}
	case ir.ProtoAnthropic:
		res.FinishReason = obj.StopReason
		for _, b := range obj.Content {
			switch b.Type {
			case "text":
				addText(b.Text)
			case "tool_use":
				addCall(b.Name, string(b.Input))
			}
		}
	case ir.ProtoGemini:
		res.Usage = obj.UsageMetadata
		if len(obj.Candidates) > 0 {
			c := obj.Candidates[0]
			res.FinishReason = c.FinishReason
			for _, b := range c.Content.Parts {
				if f := b.FunctionCall; f != nil {
					addCall(f.Name, string(f.Args))
				} else if !b.Thought {
					addText(b.Text)
				}
			}
		}
	}
	return parts, nil
}
