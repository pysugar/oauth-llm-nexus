package server

import (
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/routing"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/ir"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
	"github.com/pysugar/oauth-llm-nexus/internal/proxy/monitor"
)

func catalogWaitFromEnv() time.Duration {
	value := strings.TrimSpace(os.Getenv("NEXUS_CATALOG_SYNC_WAIT"))
	if value == "" {
		return provider.DefaultCatalogWait
	}
	if value == "0" {
		return 0
	}
	if wait, err := time.ParseDuration(value); err == nil && wait >= 0 {
		return wait
	}
	log.Print("[Catalog] Invalid NEXUS_CATALOG_SYNC_WAIT; using 3s")
	return provider.DefaultCatalogWait
}

func (ci *callInfo) noteCatalogWait(event provider.WaitEvent) {
	ci.catalogWait += event.Duration
	if ci.catalogWaitReason == "" {
		ci.catalogWaitReason = event.Reason
	} else if !strings.Contains(ci.catalogWaitReason, event.Reason) {
		ci.catalogWaitReason += "," + event.Reason
	}
}

func (s *Server) checkWorkersModel(r *http.Request, cand routing.Candidate, kind provider.ModelKind) *ir.GatewayError {
	wait := s.catalogWait
	var onWait func(provider.WaitEvent)
	if ci := callFrom(r); ci != nil {
		wait -= ci.catalogWait
		onWait = ci.noteCatalogWait
	}
	return s.Registry.Catalog().CheckWorkersModelScoped(r.Context(), cand.Provider, cand.UpstreamModel, kind, wait, onWait)
}

func noteRoute(r *http.Request, started time.Time, ge *ir.GatewayError) {
	ci := callFrom(r)
	if ci == nil {
		return
	}
	duration := time.Since(started)
	ci.routeDuration = &duration
	if ci.routePath == "" {
		ci.routePath = "explicit"
	}
	ci.routeResult = "ok"
	if ge != nil {
		switch ge.Code {
		case "model_not_found":
			ci.routeResult = "not_found"
		case "model_catalog_unavailable":
			ci.routeResult = "catalog_unavailable"
		case "all_backends_cooling_down":
			ci.routeResult = "cooling"
		default:
			ci.routeResult = "error"
		}
	}
}

func (s *Server) doInferenceUpstream(r *http.Request, client *http.Client, req *http.Request, providerID, model string, proto ir.Protocol, apiKey string) (*http.Response, error) {
	target := models.UpstreamTiming{Provider: providerID, Model: model, Proto: string(proto)}
	if len(apiKey) > 8 {
		target.Key = "…" + apiKey[len(apiKey)-4:]
	}
	if ci := callFrom(r); ci != nil {
		ci.UpstreamModel, ci.KeyFP = model, ""
		if apiKey != "" {
			ci.KeyFP = keyFingerprint(apiKey)[:12]
		}
		if !ci.dispatched {
			ci.dispatched = true
			if s.exporter != nil {
				s.exporter.dispatchDelay.WithLabelValues(string(ci.Proto)).Observe(time.Since(ci.startedAt).Seconds())
			}
		}
	}
	return monitor.DoUpstream(client, req, target)
}

func (s *Server) registerCatalogMetrics() {
	m := s.exporter
	cat := s.Registry.Catalog()
	buckets := []float64{.0001, .0005, .001, .005, .01, .02, .05, .1, .25, .5, 1, 2, 3, 5, 10, 20, 30}
	histogram := func(name, help string, labels ...string) *prometheus.HistogramVec {
		metric := prometheus.NewHistogramVec(prometheus.HistogramOpts{Name: name, Help: help, Buckets: buckets}, labels)
		m.registry.MustRegister(metric)
		return metric
	}
	counter := func(name, help string, labels ...string) *prometheus.CounterVec {
		metric := prometheus.NewCounterVec(prometheus.CounterOpts{Name: name, Help: help}, labels)
		m.registry.MustRegister(metric)
		return metric
	}
	m.routeDuration = histogram("nexus_route_resolve_duration_seconds", "Gateway model route resolution time.", "path", "result")
	m.dispatchDelay = histogram("nexus_gateway_dispatch_delay_seconds", "Time from request start to the first upstream inference attempt.", "protocol")
	waitDuration := histogram("nexus_catalog_wait_duration_seconds", "Time spent waiting for upstream model discovery.", "reason")
	waits := counter("nexus_catalog_waits_total", "Model discovery waits by outcome.", "reason", "outcome")
	refreshDuration := histogram("nexus_catalog_refresh_duration_seconds", "Upstream model catalog refresh time.", "provider", "result")
	refreshes := counter("nexus_catalog_refreshes_total", "Model catalog refreshes by trigger and outcome.", "provider", "trigger", "result")
	cat.SetObservers(func(e provider.RefreshEvent) {
		refreshes.WithLabelValues(e.Provider, e.Trigger, e.Result).Inc()
		refreshDuration.WithLabelValues(e.Provider, e.Result).Observe(e.Duration.Seconds())
	}, func(e provider.WaitEvent) {
		waits.WithLabelValues(e.Reason, e.Outcome).Inc()
		waitDuration.WithLabelValues(e.Reason).Observe(e.Duration.Seconds())
	})
	m.registry.MustRegister(catalogCollector{
		catalog:  cat,
		age:      prometheus.NewDesc("nexus_catalog_snapshot_age_seconds", "Age of the latest successfully discovered model snapshot.", []string{"provider"}, nil),
		models:   prometheus.NewDesc("nexus_catalog_models", "Number of models in the current catalog snapshot.", []string{"provider"}, nil),
		inflight: prometheus.NewDesc("nexus_catalog_refresh_inflight", "Number of queued or running model catalog refreshes.", nil, nil),
	})
}

type catalogCollector struct {
	catalog               *provider.Catalog
	age, models, inflight *prometheus.Desc
}

func (c catalogCollector) Describe(out chan<- *prometheus.Desc) {
	out <- c.age
	out <- c.models
	out <- c.inflight
}

func (c catalogCollector) Collect(out chan<- prometheus.Metric) {
	inflight := 0
	for _, stat := range c.catalog.Stats() {
		if stat.Refreshing {
			inflight++
		}
		if !stat.FetchedAt.IsZero() {
			out <- prometheus.MustNewConstMetric(c.age, prometheus.GaugeValue, max(0, time.Since(stat.FetchedAt).Seconds()), stat.Provider)
		}
		out <- prometheus.MustNewConstMetric(c.models, prometheus.GaugeValue, float64(stat.Models), stat.Provider)
	}
	out <- prometheus.MustNewConstMetric(c.inflight, prometheus.GaugeValue, float64(inflight))
}
