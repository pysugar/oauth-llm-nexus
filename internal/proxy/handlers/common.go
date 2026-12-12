package handlers

import (
	"net/http"

	"encoding/json"
	"github.com/google/uuid"
	"strings"
)

// GetOrGenerateRequestID retrieves X-Request-ID from header or generates a new one.
// Format: "agent-{uuid}" if generated.
func GetOrGenerateRequestID(r *http.Request) string {
	if requestId := r.Header.Get("X-Request-ID"); requestId != "" {
		return requestId
	}
	return "agent-" + uuid.New().String()
}

func writeOpenAIError(w http.ResponseWriter, message string, status int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"error": map[string]interface{}{
			"message": message,
			"type":    "api_error",
			"code":    status,
		},
	})
}

// responseRecorder wraps http.ResponseWriter to capture status code and body
// Also implements http.Flusher for streaming support
type responseRecorder struct {
	http.ResponseWriter
	statusCode int
	body       strings.Builder
}

func (r *responseRecorder) WriteHeader(code int) {
	r.statusCode = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *responseRecorder) Write(b []byte) (int, error) {
	r.body.Write(b) // Capture for logging
	return r.ResponseWriter.Write(b)
}

// Flush implements http.Flusher interface for streaming support
func (r *responseRecorder) Flush() {
	if flusher, ok := r.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

func streamStatusError(statusCode int) string {
	if statusCode >= 200 && statusCode < 400 {
		return ""
	}
	return http.StatusText(statusCode)
}

const (
	// MaxStreamSnippetSize limits how many bytes of streaming response we capture for logging.
	// Large enough for useful diagnostics, small enough to avoid memory pressure.
	MaxStreamSnippetSize = 4096
)

// streamSnippetRecorder wraps http.ResponseWriter to capture the status code
// AND the first MaxStreamSnippetSize bytes of streaming output for logging.
// Once the snippet buffer is full, subsequent writes pass through with zero overhead.
type streamSnippetRecorder struct {
	http.ResponseWriter
	statusCode  int
	snippet     strings.Builder
	snippetDone bool // true once we've captured enough bytes
}

func (s *streamSnippetRecorder) WriteHeader(code int) {
	s.statusCode = code
	s.ResponseWriter.WriteHeader(code)
}

func (s *streamSnippetRecorder) Write(b []byte) (int, error) {
	if !s.snippetDone {
		remaining := MaxStreamSnippetSize - s.snippet.Len()
		if remaining > 0 {
			if len(b) <= remaining {
				s.snippet.Write(b)
			} else {
				s.snippet.Write(b[:remaining])
				s.snippetDone = true
			}
		} else {
			s.snippetDone = true
		}
	}
	return s.ResponseWriter.Write(b)
}

func (s *streamSnippetRecorder) Flush() {
	if flusher, ok := s.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

// Snippet returns the captured stream snippet for logging.
func (s *streamSnippetRecorder) Snippet() string {
	text := s.snippet.String()
	if s.snippetDone {
		return text + "...[truncated]"
	}
	return text
}
