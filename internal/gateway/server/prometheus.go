package server

import (
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"github.com/pysugar/oauth-llm-nexus/internal/proxy/monitor"
)

type prometheusMetrics struct {
	shadow        *prometheus.CounterVec
	registry      *prometheus.Registry
	requests      *prometheus.CounterVec
	latency       *prometheus.HistogramVec
	attempts      *prometheus.CounterVec
	upstreamPhase *prometheus.HistogramVec
	cancellations *prometheus.CounterVec
	routeDuration *prometheus.HistogramVec
	dispatchDelay *prometheus.HistogramVec
}

func newPrometheusMetrics() *prometheusMetrics {
	buckets := []float64{.001, .005, .01, .025, .05, .1, .25, .5, .75, 1, 1.5, 2, 3, 5, 8, 10, 12, 15, 30, 60, 120, 180, 300}
	requestLabels := []string{"provider", "protocol", "status"}
	m := &prometheusMetrics{
		registry: prometheus.NewRegistry(),
		shadow:   prometheus.NewCounterVec(prometheus.CounterOpts{Name: "nexus_route_shadow_total", Help: "Dry-run route comparisons by request kind and result."}, []string{"kind", "result"}),
		requests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "nexus_gateway_requests_total",
			Help: "Completed inference requests recorded by the gateway.",
		}, requestLabels),
		latency: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "nexus_gateway_request_duration_seconds",
			Help:    "End-to-end time spent inside the gateway for completed inference requests.",
			Buckets: buckets,
		}, requestLabels),
		attempts: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "nexus_upstream_attempts_total",
			Help: "Upstream HTTP attempts by observed connection reuse.",
		}, []string{"provider", "connection"}),
		upstreamPhase: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "nexus_upstream_phase_duration_seconds",
			Help:    "Time spent in completed upstream phases, by connection reuse.",
			Buckets: buckets,
		}, []string{"provider", "phase", "connection"}),
		cancellations: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "nexus_upstream_cancellations_total",
			Help: "Upstream attempts canceled by a downstream request, by stage.",
		}, []string{"provider", "stage"}),
	}
	m.registry.MustRegister(m.shadow, m.requests, m.latency, m.attempts, m.upstreamPhase, m.cancellations)
	return m
}

// PrometheusHandler exports aggregate metrics without request bodies or client identifiers.
func (s *Server) PrometheusHandler() http.Handler {
	return promhttp.HandlerFor(s.exporter.registry, promhttp.HandlerOpts{})
}

func (s *Server) recordPrometheus(r *http.Request, provider string, status int, latency time.Duration) {
	ci := callFrom(r)
	if s.exporter == nil || ci == nil {
		return
	}
	protocol := string(ci.Proto)
	if ci.Kind != "chat" {
		protocol = ci.Kind
	}
	if provider == "" {
		provider = "unrouted"
	}
	code := strconv.Itoa(status)
	if ci.routeDuration != nil {
		s.exporter.routeDuration.WithLabelValues(ci.routePath, ci.routeResult).Observe(ci.routeDuration.Seconds())
	}
	s.exporter.requests.WithLabelValues(provider, protocol, code).Inc()
	s.exporter.latency.WithLabelValues(provider, protocol, code).Observe(latency.Seconds())
	for _, attempt := range monitor.UpstreamTimings(r, status) {
		s.exporter.observeUpstream(attempt)
	}
}

func (m *prometheusMetrics) observeUpstream(attempt models.UpstreamTiming) {
	connection := "unknown"
	if attempt.Reused != nil {
		connection = "new"
		if *attempt.Reused {
			connection = "reused"
		}
	}
	m.attempts.WithLabelValues(attempt.Provider, connection).Inc()
	if attempt.CancelStage != "" {
		m.cancellations.WithLabelValues(attempt.Provider, attempt.CancelStage).Inc()
	}
	for _, phase := range []struct {
		name string
		ms   *int64
	}{
		{"connection", attempt.ConnectionMS},
		{"tcp", attempt.TCPMS},
		{"tls", attempt.TLSMS},
		{"first_byte", attempt.FirstByteMS},
	} {
		if phase.ms != nil {
			m.upstreamPhase.WithLabelValues(attempt.Provider, phase.name, connection).Observe(float64(*phase.ms) / 1000)
		}
	}
	if attempt.BodyFullyRead != nil && *attempt.BodyFullyRead && attempt.ResponseBodyMS != nil {
		m.upstreamPhase.WithLabelValues(attempt.Provider, "response_body", connection).Observe(float64(*attempt.ResponseBodyMS) / 1000)
	}
}
