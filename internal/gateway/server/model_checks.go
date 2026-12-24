package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"gorm.io/gorm/clause"
)

// modelCheck is one capability a checkup tries through every client protocol that can ask for it.
type modelCheck struct {
	ID        string        `json:"id"`
	Protocols []ir.Protocol `json:"protocols"`
	request   func() *ir.Request
	judge     func(parts []ir.Part) error
}

const (
	textCheckPrompt = "Reply briefly with OK."
	checkMaxTokens  = 2048 // the answers are a few words; the rest is room to think
)

var (
	chatProtocols = []ir.Protocol{ir.ProtoOpenAIChat, ir.ProtoOpenAIResp, ir.ProtoAnthropic, ir.ProtoGemini}

	weatherTool = ir.Tool{Name: "get_weather", Description: "Get weather for a city",
		Schema: json.RawMessage(`{"type":"object","properties":{"city":{"type":"string","description":"City name"}},"required":["city"]}`)}
	noteTool = ir.NewCustomTool("", "write_note", "Saves a note. The input is the plain text of the note.", nil)
)

// modelChecks are ordered from what every chat model does to what few do.
var modelChecks = []modelCheck{
	{"text", chatProtocols, func() *ir.Request { return checkRequest(textCheckPrompt) }, func(parts []ir.Part) error {
		if strings.TrimSpace(ir.TextOf(parts)) == "" {
			return errors.New("response contains no assistant text")
		}
		return nil
	}},
	{"tools", chatProtocols, func() *ir.Request {
		req := checkRequest("Check the weather in Tokyo using the get_weather tool.")
		req.Tools = []ir.Tool{weatherTool}
		return req
	}, func(parts []ir.Part) error {
		for _, p := range parts {
			var args struct{ City string }
			if p.Kind == ir.KindToolCall && p.Name == weatherTool.Name && json.Unmarshal([]byte(p.Args), &args) == nil {
				if city, _, _ := strings.Cut(args.City, ","); strings.EqualFold(strings.TrimSpace(city), "Tokyo") {
					return nil
				}
			}
		}
		return errors.New("expected a get_weather tool call with Tokyo as the city")
	}},
	{"image", chatProtocols, func() *ir.Request {
		req := checkRequest("Which color fills this picture? Answer with one English word.")
		req.Messages[0].Parts = append(req.Messages[0].Parts, ir.Part{Kind: ir.KindImage, Mime: "image/png", Data: redPNG()})
		return req
	}, func(parts []ir.Part) error {
		if !strings.Contains(strings.ToLower(ir.TextOf(parts)), "red") {
			return errors.New("expected the color of the picture, red")
		}
		return nil
	}},
	{"schema", chatProtocols, func() *ir.Request {
		// The prompt does not mention the key, so a reply that has it did follow the schema.
		req := checkRequest("What is the capital of Japan?")
		strict := true
		req.Format = &ir.Format{Type: "json_schema", Name: "answer", Strict: &strict,
			Schema: json.RawMessage(`{"type":"object","properties":{"capital_city":{"type":"string"}},"required":["capital_city"],"additionalProperties":false}`)}
		return req
	}, func(parts []ir.Part) error {
		var answer struct {
			City string `json:"capital_city"`
		}
		if json.Unmarshal([]byte(strings.TrimSpace(ir.TextOf(parts))), &answer) != nil || answer.City == "" {
			return errors.New("the reply is not the JSON object the schema asks for")
		}
		return nil
	}},
	{"custom_tool", []ir.Protocol{ir.ProtoOpenAIChat, ir.ProtoOpenAIResp}, func() *ir.Request {
		req := checkRequest("Save the text HELLO NEXUS with the write_note tool.")
		req.Tools = []ir.Tool{noteTool}
		return req
	}, func(parts []ir.Part) error {
		for _, p := range parts {
			if p.Kind == ir.KindToolCall && p.Name == noteTool.Name && p.Client.Type == ir.ToolCustom && strings.Contains(strings.ToUpper(p.Args), "HELLO NEXUS") {
				return nil
			}
		}
		return errors.New("expected a write_note custom tool call with the text")
	}},
}

func findCheck(id string) *modelCheck {
	for i := range modelChecks {
		if modelChecks[i].ID == id {
			return &modelChecks[i]
		}
	}
	return nil
}

func checkRequest(prompt string) *ir.Request {
	return &ir.Request{MaxTokens: checkMaxTokens, Messages: []ir.Message{{Role: ir.RoleUser, Parts: []ir.Part{{Kind: ir.KindText, Text: prompt}}}}}
}

func redPNG() []byte {
	img := image.NewRGBA(image.Rect(0, 0, 96, 96))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{R: 220, A: 255}), image.Point{}, draw.Src)
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}

// saveCheck replaces the last result of the same check.
func (s *Server) saveCheck(capability string, plan *modelTestPlan, res *gatewayTestResponse) {
	if s.DB == nil {
		return
	}
	row := models.ModelCheck{Provider: plan.Provider, Model: plan.UpstreamModel, Protocol: res.Protocol, Capability: capability, OK: res.OK,
		Status: res.StatusCode, Error: res.Error, Converted: changesIn(res.Conversion), DurationMS: res.DurationMS, CheckedAt: time.Now().UnixMilli()}
	if plan.call != nil {
		row.RequestID = plan.call.ID
	}
	if err := s.DB.Clauses(clause.OnConflict{UpdateAll: true}).Create(&row).Error; err != nil {
		log.Printf("[Checkup] could not save %s of %s/%s: %v", capability, plan.Provider, plan.UpstreamModel, err)
	}
}

// HandleModelChecks serves GET /api/gateway/model-checks: what a checkup covers and the latest results.
func (s *Server) HandleModelChecks(w http.ResponseWriter, r *http.Request) {
	rows := []models.ModelCheck{}
	if s.DB != nil {
		if err := s.DB.WithContext(r.Context()).Order("provider, model, protocol, capability").Find(&rows).Error; err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not read the checkup results"})
			return
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"capabilities": modelChecks, "checks": rows})
}
