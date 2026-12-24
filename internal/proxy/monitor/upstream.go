package monitor

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net/http"
	"net/http/httptrace"
	"strings"
	"sync"
	"time"

	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
)

type upstreamLogKey struct{}

type upstreamLog struct {
	downstream context.Context
	mu         sync.Mutex
	attempts   []*upstreamAttempt
}

// TraceRequest collects upstream timings for request logs and aggregate metrics.
func TraceRequest(r *http.Request) *http.Request {
	ctx := r.Context()
	return r.WithContext(context.WithValue(ctx, upstreamLogKey{}, &upstreamLog{downstream: ctx}))
}

// DoUpstream captures transport and body timings when the request has a trace collector. target
// names what is called.
func DoUpstream(client *http.Client, req *http.Request, target models.UpstreamTiming) (*http.Response, error) {
	log, _ := req.Context().Value(upstreamLogKey{}).(*upstreamLog)
	if log == nil {
		return client.Do(req)
	}
	attempt := &upstreamAttempt{
		downstream: log.downstream,
		started:    time.Now(),
		stage:      "before_upstream",
		target:     target,
		timing:     target,
	}
	log.mu.Lock()
	log.attempts = append(log.attempts, attempt)
	log.mu.Unlock()
	req = req.WithContext(httptrace.WithClientTrace(req.Context(), attempt.trace()))
	resp, err := client.Do(req)
	if err != nil {
		attempt.finish(false)
		return resp, err
	}
	attempt.update(func(now time.Time) {
		attempt.timing.Status = resp.StatusCode
		attempt.headers = now
		attempt.stage = "response_body"
	})
	resp.Body = &timedUpstreamBody{ReadCloser: resp.Body, attempt: attempt}
	return resp, nil
}

// NoteAttemptError adds what went wrong to the request's latest upstream attempt.
func NoteAttemptError(r *http.Request, code, message string) {
	log, _ := r.Context().Value(upstreamLogKey{}).(*upstreamLog)
	if log == nil {
		return
	}
	log.mu.Lock()
	defer log.mu.Unlock()
	if len(log.attempts) == 0 {
		return
	}
	a := log.attempts[len(log.attempts)-1]
	a.mu.Lock()
	defer a.mu.Unlock()
	a.timing.Code, a.timing.Error = code, clip(message)
}

// NoteSkipped records a candidate that was passed over without an upstream call.
func NoteSkipped(r *http.Request, target models.UpstreamTiming) {
	log, _ := r.Context().Value(upstreamLogKey{}).(*upstreamLog)
	if log == nil {
		return
	}
	target.Skipped, target.Error = true, clip(target.Error)
	log.mu.Lock()
	defer log.mu.Unlock()
	log.attempts = append(log.attempts, &upstreamAttempt{downstream: log.downstream, finished: true, timing: target})
}

// clip bounds an error message kept in the log.
func clip(s string) string {
	const limit = 2000
	if len(s) <= limit {
		return s
	}
	return strings.ToValidUTF8(s[:limit], "") + "..."
}

type upstreamAttempt struct {
	mu         sync.Mutex
	downstream context.Context
	started    time.Time
	finished   bool
	stage      string
	connection time.Time
	connects   map[string]time.Time
	tlsStart   time.Time
	tlsElapsed time.Duration
	wrote      time.Time
	firstByte  time.Time
	headers    time.Time
	target     models.UpstreamTiming // timing before anything was observed
	timing     models.UpstreamTiming
}

// Transport hooks can run concurrently and may finish after a canceled HTTP exchange.
func (a *upstreamAttempt) update(f func(now time.Time)) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.finished {
		f(time.Now())
	}
}

func (a *upstreamAttempt) trace() *httptrace.ClientTrace {
	return &httptrace.ClientTrace{
		GetConn: func(string) {
			a.update(func(now time.Time) {
				// Redirects and transport retries can acquire another connection in the same Do call.
				a.timing = a.target
				a.connection, a.stage = now, "connection"
				a.connects, a.tlsStart, a.tlsElapsed = nil, time.Time{}, 0
				a.wrote, a.firstByte = time.Time{}, time.Time{}
			})
		},
		DNSStart: func(httptrace.DNSStartInfo) {
			a.update(func(time.Time) { a.stage = "dns" })
		},
		DNSDone: func(httptrace.DNSDoneInfo) {
			a.update(func(time.Time) {
				if a.stage == "dns" {
					a.stage = "connection"
				}
			})
		},
		ConnectStart: func(network, address string) {
			a.update(func(now time.Time) {
				if a.timing.Reused != nil {
					return
				}
				if a.connects == nil {
					a.connects = make(map[string]time.Time)
				}
				a.connects[network+" "+address] = now
				a.stage = "tcp_connect"
			})
		},
		ConnectDone: func(network, address string, err error) {
			a.update(func(now time.Time) {
				key := network + " " + address
				started, ok := a.connects[key]
				if !ok || a.timing.Reused != nil {
					return
				}
				delete(a.connects, key)
				if err == nil && a.timing.TCPMS == nil {
					a.timing.TCPMS = elapsedMS(started, now)
					a.stage = "connection"
				}
			})
		},
		TLSHandshakeStart: func() {
			a.update(func(now time.Time) {
				if a.timing.Reused == nil {
					a.tlsStart, a.stage = now, "tls_handshake"
				}
			})
		},
		TLSHandshakeDone: func(_ tls.ConnectionState, err error) {
			a.update(func(now time.Time) {
				if a.timing.Reused == nil && !a.tlsStart.IsZero() && err == nil {
					a.tlsElapsed += now.Sub(a.tlsStart)
					ms := a.tlsElapsed.Milliseconds()
					a.timing.TLSMS = &ms
					a.tlsStart, a.stage = time.Time{}, "connection"
				}
			})
		},
		GotConn: func(info httptrace.GotConnInfo) {
			a.update(func(now time.Time) {
				a.timing.Reused = &info.Reused
				a.timing.ConnectionMS = elapsedMS(a.connection, now)
				if info.Reused {
					a.timing.TCPMS, a.timing.TLSMS = nil, nil
				}
				a.stage = "request_write"
			})
		},
		WroteRequest: func(info httptrace.WroteRequestInfo) {
			a.update(func(now time.Time) {
				if info.Err == nil {
					a.wrote = now
					if a.firstByte.IsZero() {
						a.stage = "response_first_byte"
					}
				}
			})
		},
		GotFirstResponseByte: func() {
			a.update(func(now time.Time) {
				a.firstByte, a.stage = now, "response_headers"
			})
		},
	}
}

func (a *upstreamAttempt) finish(fullyRead bool) {
	a.update(func(now time.Time) {
		a.finished = true
		a.timing.TotalMS = now.Sub(a.started).Milliseconds()
		a.timing.FirstByteMS = elapsedMS(a.wrote, a.firstByte)
		if !a.headers.IsZero() {
			start := a.firstByte
			if start.IsZero() {
				start = a.headers
			}
			a.timing.ResponseBodyMS = elapsedMS(start, now)
			a.timing.BodyFullyRead = &fullyRead
		}
		if !fullyRead && errors.Is(a.downstream.Err(), context.Canceled) {
			a.timing.CancelStage = a.stage
		}
		if fullyRead {
			a.stage = "after_upstream"
		}
	})
}

func elapsedMS(start, end time.Time) *int64 {
	if start.IsZero() || end.Before(start) {
		return nil
	}
	ms := end.Sub(start).Milliseconds()
	return &ms
}

type timedUpstreamBody struct {
	io.ReadCloser
	attempt *upstreamAttempt
}

func (b *timedUpstreamBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if err != nil {
		b.attempt.finish(err == io.EOF)
	}
	return n, err
}

func (b *timedUpstreamBody) Close() error {
	b.attempt.finish(false)
	return b.ReadCloser.Close()
}

// UpstreamTimings returns a snapshot of the attempts made for this gateway request.
func UpstreamTimings(r *http.Request, status int) []models.UpstreamTiming {
	log, _ := r.Context().Value(upstreamLogKey{}).(*upstreamLog)
	if log == nil {
		return nil
	}
	log.mu.Lock()
	defer log.mu.Unlock()
	timings := make([]models.UpstreamTiming, 0, len(log.attempts))
	for i, attempt := range log.attempts {
		attempt.mu.Lock()
		timing := attempt.timing
		if status == 499 && r.Context().Err() != nil && i == len(log.attempts)-1 && timing.CancelStage == "" {
			timing.CancelStage = attempt.stage
		}
		attempt.mu.Unlock()
		timings = append(timings, timing)
	}
	return timings
}
