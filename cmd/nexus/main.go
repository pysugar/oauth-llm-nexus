package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/pysugar/oauth-llm-nexus/internal/db"
	"github.com/pysugar/oauth-llm-nexus/internal/gateway/modelmeta"
	gwprovider "github.com/pysugar/oauth-llm-nexus/internal/gateway/provider"
	gwserver "github.com/pysugar/oauth-llm-nexus/internal/gateway/server"
	"github.com/pysugar/oauth-llm-nexus/internal/proxy/handlers"
	"github.com/pysugar/oauth-llm-nexus/internal/proxy/middleware"
	"github.com/pysugar/oauth-llm-nexus/internal/proxy/monitor"
	"github.com/pysugar/oauth-llm-nexus/internal/ui"
)

func main() {
	// Load registry membership before seeding the local route table.
	gatewayRegistry, err := gwprovider.NewRegistry()
	if err != nil {
		log.Fatalf("Failed to load gateway provider configuration: %v", err)
	}
	db.SetProviderRegistry(gatewayRegistry)
	dbPath := "nexus.db"
	database, err := db.InitDB(dbPath)
	if err != nil {
		log.Fatalf("Failed to initialize database: %v", err)
	}
	proxyMonitor := monitor.NewProxyMonitor(database)
	if applied, err := gwserver.ApplyPersistedProviderOverrides(database, gatewayRegistry); err != nil {
		log.Fatalf("Failed to load persisted gateway provider overrides: %v", err)
	} else if len(applied) > 0 {
		log.Printf("✅ Applied persisted runtime overrides for providers: %s", strings.Join(applied, ", "))
	}
	gatewayServer := gwserver.New(gatewayRegistry, database, proxyMonitor)
	if err := gatewayServer.WarmChatCatalog(context.Background()); err != nil {
		log.Printf("Chat catalog preload failed: %v", err)
	}
	log.Printf("✅ Gateway server initialized (%d providers, %d available)", len(gatewayRegistry.List()), len(gatewayRegistry.Available()))
	// Pricing, context windows and modalities from models.dev (NEXUS_MODELS_DEV=off to disable).
	gatewayServer.EnableModelMeta(context.Background(), modelmeta.OptionsFromEnv(modelmeta.CachePathNear(dbPath)))
	// Privacy masking (off unless NEXUS_MASKING=on or the persisted setting enables it); the
	// placeholder key lives next to the database.
	gatewayServer.EnableMasking(gwserver.MaskingKeyPath(dbPath))
	// Persisted usage ledger (NEXUS_USAGE_RETENTION_DAYS, default 90; 0 keeps everything).
	retentionDays := 90
	if v, err := strconv.Atoi(strings.TrimSpace(os.Getenv("NEXUS_USAGE_RETENTION_DAYS"))); err == nil && v >= 0 {
		retentionDays = v
	}
	gatewayServer.EnableUsageLedger(time.Duration(retentionDays) * 24 * time.Hour)
	// Call log with payloads (NEXUS_REQUEST_LOG_RETENTION_DAYS, default 7; 0 keeps everything).
	logRetentionDays := 7
	if v, err := strconv.Atoi(strings.TrimSpace(os.Getenv("NEXUS_REQUEST_LOG_RETENTION_DAYS"))); err == nil && v >= 0 {
		logRetentionDays = v
	}
	proxyMonitor.StartRetention(context.Background(), time.Duration(logRetentionDays)*24*time.Hour)

	r := newHTTPHandler(gatewayServer)

	// Start server
	host := os.Getenv("HOST")
	if host == "" {
		host = "127.0.0.1" // Default to localhost, set HOST=0.0.0.0 for LAN access
	}
	port := os.Getenv("PORT")
	if port == "" {
		if os.Getenv("NEXUS_MODE") == "release" {
			port = "8086" // Default for release versions (Homebrew, etc.)
		} else {
			port = "8080" // Default for development
		}
	}

	addr := host + ":" + port
	displayURL := "localhost:" + port
	if host == "0.0.0.0" {
		displayURL = "<your-ip>:" + port
	}

	log.Printf("🚀 OAuth-LLM-Nexus starting on http://%s", addr)
	log.Printf("📊 Gateway UI: http://%s/ui", displayURL)
	log.Printf("🔌 OpenAI API: http://%s/v1 (chat/completions, responses, embeddings)", displayURL)
	log.Printf("🔌 Anthropic API: http://%s/anthropic/v1 (and /v1/messages)", displayURL)
	log.Printf("🔌 Gemini API: http://%s/v1beta/models", displayURL)
	// Graceful shutdown on SIGINT/SIGTERM (docker stop): finish in-flight requests, then flush
	// the usage ledger so no records are lost.
	httpServer := &http.Server{Addr: addr, Handler: r, ReadHeaderTimeout: 30 * time.Second}
	sigCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	gatewayServer.Compiler.Start(sigCtx)
	gatewayRegistry.Catalog().StartBackground(sigCtx, gatewayRegistry.List)
	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		<-sigCtx.Done()
		log.Println("🛑 Shutting down...")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(shutdownCtx)
		gatewayServer.Ledger.Close(shutdownCtx)
	}()
	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("Server failed: %v", err)
	}
	<-shutdownDone
}

// newHTTPHandler mounts the registered-provider API and the protected management console.
func newHTTPHandler(gatewayServer *gwserver.Server) http.Handler {
	database, gatewayRegistry, proxyMonitor := gatewayServer.DB, gatewayServer.Registry, gatewayServer.Monitor
	// Create router
	r := chi.NewRouter()
	r.Use(chimiddleware.Logger)
	r.Use(chimiddleware.Recoverer)
	// Opt-in CORS for self-hosted frontends (web/Tauri/Electron) calling inference APIs directly,
	// e.g. NEXUS_CORS_ORIGINS="http://localhost:*,tauri://localhost". Admin routes stay same-origin.
	corsOrigins := middleware.ParseCORSOrigins(os.Getenv("NEXUS_CORS_ORIGINS"))
	r.Use(middleware.CORS(corsOrigins, middleware.DefaultCORSPathPrefixes))
	if len(corsOrigins) > 0 {
		log.Printf("🌐 CORS enabled for inference APIs: %s", strings.Join(corsOrigins, ", "))
	}

	// ============================================
	// Public Routes (No Auth Required)
	// ============================================

	// Optional admin auth middleware
	adminPassword := os.Getenv("NEXUS_ADMIN_PASSWORD")
	// Browser protection for the admin surface (DNS rebinding + CSRF); see middleware.AdminGuard.
	adminGuard := middleware.AdminGuard(middleware.AdminGuardConfig{
		BindHost:   os.Getenv("HOST"),
		ExtraHosts: middleware.ParseAdminHosts(os.Getenv("NEXUS_ADMIN_HOSTS")),
	})
	optionalAdminAuth := func(next http.Handler) http.Handler {
		return adminGuard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if adminPassword == "" {
				next.ServeHTTP(w, r)
				return
			}
			_, pass, ok := r.BasicAuth()
			if !ok || !middleware.SecretEqual(pass, adminPassword) {
				w.Header().Set("WWW-Authenticate", `Basic realm="Nexus Admin"`)
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}
			next.ServeHTTP(w, r)
		}))
	}

	// Dashboard (protected if NEXUS_ADMIN_PASSWORD is set)
	r.With(optionalAdminAuth).Get("/", http.RedirectHandler("/ui", http.StatusFound).ServeHTTP)

	// Standalone Magpie-inspired Gateway UI console (protected if NEXUS_ADMIN_PASSWORD is set)
	uiHandler := ui.Handler()
	for _, pattern := range []string{"/ui", "/ui/*"} {
		r.With(optionalAdminAuth).Get(pattern, uiHandler.ServeHTTP)
		r.With(optionalAdminAuth).Head(pattern, uiHandler.ServeHTTP)
	}

	// Monitor page (protected if NEXUS_ADMIN_PASSWORD is set)
	r.With(optionalAdminAuth).Get("/monitor", handlers.MonitorPageHandler(proxyMonitor))
	r.With(optionalAdminAuth).Get("/monitor/history", handlers.MonitorHistoryPageHandler(proxyMonitor))

	// Scrape with the same access policy as the admin endpoints.
	r.With(optionalAdminAuth).Method(http.MethodGet, "/metrics", gatewayServer.PrometheusHandler())

	// Health check endpoint (public)
	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"ok"}`))
	})

	// API routes (protected if NEXUS_ADMIN_PASSWORD is set)
	r.Route("/api", func(r chi.Router) {
		r.Use(optionalAdminAuth)
		// API Key management
		r.Get("/config/apikey", handlers.GetAPIKeyHandler(database))
		r.Post("/config/apikey/regenerate", handlers.RegenerateAPIKeyHandler(database))
		r.Delete("/config/apikey", handlers.DeleteAPIKeyHandler(database))

		// Model Routes management
		r.Get("/model-routes", handlers.ModelRoutesHandler(database))
		r.Post("/model-routes", handlers.CreateModelRouteHandler(database))
		r.Put("/model-routes/{id}", handlers.UpdateModelRouteHandler(database))
		r.Delete("/model-routes/{id}", handlers.DeleteModelRouteHandler(database))
		r.Post("/model-routes/reset", handlers.ResetModelRoutesHandler(database))

		r.Get("/models", gatewayServer.HandleOpenAIModelsList)

		// Version info
		r.Get("/version", handlers.VersionHandler())
		r.Get("/providers", handlers.ProvidersHandler(gatewayRegistry))
		r.Get("/providers/allowed", handlers.AllowedProvidersHandler())

		// API Aggregation Gateway Admin API
		r.Post("/gateway/routing/preview", gatewayServer.HandleRoutingPreview)
		r.Get("/gateway/routing/catalog", gatewayServer.HandleRoutingCatalog)
		r.Get("/gateway/routing/inputs", gatewayServer.HandleRoutingInputs)
		r.Get("/gateway/routing/names", gatewayServer.HandleRoutingNames)
		r.Get("/gateway/routing/names/*", gatewayServer.HandleRoutingName)
		r.Put("/gateway/routing/names/*", gatewayServer.HandleRoutingName)
		r.Delete("/gateway/routing/names/*", gatewayServer.HandleRoutingName)
		r.Get("/gateway/providers", gatewayServer.HandleListProviders)
		r.Patch("/gateway/providers/{id}", gatewayServer.HandleUpdateProvider)
		r.Delete("/gateway/providers/{id}/overrides", gatewayServer.HandleClearProviderOverrides)
		r.Post("/gateway/providers/{id}/refresh", gatewayServer.HandleRefreshProvider)
		r.Get("/gateway/stats", gatewayServer.HandleGatewayStats)
		r.Post("/gateway/stats/reset", gatewayServer.HandleResetGatewayStats)
		r.Get("/gateway/models", gatewayServer.HandleListGatewayModels)
		r.Get("/gateway/models/matrix", gatewayServer.HandleModelsMatrix)
		r.Get("/gateway/model-catalog", gatewayServer.HandleModelCatalog)
		r.Patch("/gateway/model-catalog/tags", gatewayServer.HandleModelCatalogTags)
		r.Get("/gateway/chat-catalog", gatewayServer.HandleChatCatalog)
		r.Put("/gateway/chat-catalog/rules", gatewayServer.HandlePutChatCatalogRules)
		r.Delete("/gateway/chat-catalog/rules", gatewayServer.HandleResetChatCatalogRules)
		r.Get("/gateway/reasoning-defaults", gatewayServer.HandleGetFamilyEfforts)
		r.Put("/gateway/reasoning-defaults/{family}", gatewayServer.HandlePutFamilyEffort)
		r.Put("/gateway/candidates/{id}/reasoning", gatewayServer.HandleSetCandidateReasoning)
		r.Put("/gateway/candidates/order", gatewayServer.HandleReorderCandidates)
		r.Delete("/gateway/alias", gatewayServer.HandleDeleteAlias)
		r.Post("/gateway/routing/cleanup", gatewayServer.HandleCleanupRoutes)
		r.Get("/gateway/models/{client}", gatewayServer.HandleGetGatewayModel)
		r.Post("/gateway/models/{client}/select", gatewayServer.HandleSelectModelBackend)
		r.Post("/gateway/models/{client}/failover", gatewayServer.HandleSyncModelFailover)
		r.Put("/gateway/models/{client}/policy", gatewayServer.HandleSetModelPolicy)
		r.Post("/gateway/select", gatewayServer.HandleSelectModelBackend)
		r.Put("/gateway/policy", gatewayServer.HandleSetModelPolicy)
		r.Post("/gateway/cooldown/clear", gatewayServer.HandleClearCooldown)
		r.Get("/gateway/test/plan", gatewayServer.HandleGatewayTestPlan)
		r.Post("/gateway/test", gatewayServer.HandleGatewayTest)
		// Model prices (models.dev catalogue + user overrides)
		r.Get("/gateway/usage", gatewayServer.HandleUsage)
		r.Get("/gateway/caps", gatewayServer.HandleListCaps)
		r.Put("/gateway/caps", gatewayServer.HandlePutCap)
		r.Delete("/gateway/caps", gatewayServer.HandleDeleteCap)
		// Privacy masking settings, counters and a dry-run preview
		r.Get("/gateway/masking", gatewayServer.HandleGetMasking)
		r.Put("/gateway/masking", gatewayServer.HandlePutMasking)
		r.Post("/gateway/masking/preview", gatewayServer.HandleMaskingPreview)
		r.Get("/gateway/prices", gatewayServer.HandleListPrices)
		r.Put("/gateway/prices", gatewayServer.HandlePutPrice)
		r.Delete("/gateway/prices", gatewayServer.HandleDeletePrice)
		// Named per-caller client keys with provider/model allowlists (plaintext shown once on create)
		r.Get("/gateway/keys", gatewayServer.HandleListClientKeys)
		r.Post("/gateway/keys", gatewayServer.HandleCreateClientKey)
		r.Patch("/gateway/keys/{id}", gatewayServer.HandleUpdateClientKey)
		r.Post("/gateway/keys/{id}/rotate", gatewayServer.HandleRotateClientKey)
		r.Delete("/gateway/keys/{id}", gatewayServer.HandleDeleteClientKey)

		// Request Monitor
		r.Get("/request-logs", handlers.GetRequestLogsHandler(proxyMonitor))
		r.Get("/request-logs/history", handlers.GetRequestLogsHistoryHandler(proxyMonitor))
		r.Get("/request-stats", handlers.GetRequestStatsHandler(proxyMonitor))
		r.Post("/request-logs/clear", handlers.ClearRequestLogsHandler(proxyMonitor))
		r.Post("/request-logs/toggle", handlers.ToggleLoggingHandler(proxyMonitor))
		r.Get("/request-logs/status", handlers.GetLoggingStatusHandler(proxyMonitor))
	})

	// ============================================
	// Protected Routes (API Key Required)
	// ============================================

	// OpenAI-compatible API (plus root Anthropic /v1/messages alias)
	r.Route("/v1", func(r chi.Router) {
		r.Use(middleware.APIKeyAuth(database))
		r.Post("/chat/completions", gatewayServer.HandleOpenAIChat)
		r.Post("/policies/openai-api/chat/completions", gatewayServer.HandleFirstPartyOpenAIChat)
		r.Get("/policies/text-chat/models", gatewayServer.HandleTextChatModelsList)
		r.Post("/policies/text-chat/chat/completions", gatewayServer.HandleTextChat)
		r.Get("/models", gatewayServer.HandleOpenAIModelsList)
		r.Get("/models/chat", gatewayServer.HandleChatModelsList)
		r.Post("/responses", gatewayServer.HandleOpenAIResponses)
		r.Post("/messages", gatewayServer.HandleAnthropicMessages)
		r.Post("/embeddings", gatewayServer.HandleOpenAIEmbeddings)
		r.Post("/rerank", gatewayServer.HandleRerank)
		if gatewayRegistry.Has("vertex") {
			r.With(middleware.RequireProvider(middleware.StaticProvider("vertex"))).
				Post("/publishers/google/models/*", handlers.VertexPublisherProxyHandler(gatewayRegistry))
		}
	})

	// Cohere/Jina-style clients call /rerank without the /v1 prefix.
	r.With(middleware.APIKeyAuth(database)).Post("/rerank", gatewayServer.HandleRerank)

	// Generic transparent proxy for OpenAI-compatible providers: /{provider}/*
	// The sub-path is forwarded as-is to the provider's upstream (RootURL + subpath).
	// Fixed top-level routes (/v1, /anthropic, /v1beta) take priority over this
	// wildcard because chi matches more-specific (literal) segments first.
	//
	// Examples:
	//   POST /openrouter/v1/chat/completions  → https://openrouter.ai/api/v1/chat/completions
	//   POST /amd/v1/chat/completions         → https://developer.amd.com.cn/radeon/api/v1/chat/completions
	r.Route("/{provider}", func(r chi.Router) {
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if !gatewayRegistry.Has(chi.URLParam(r, "provider")) {
					http.NotFound(w, r)
					return
				}
				next.ServeHTTP(w, r)
			})
		})
		r.Use(middleware.APIKeyAuth(database))
		r.Use(middleware.RequireProvider(func(r *http.Request) string { return chi.URLParam(r, "provider") }))
		r.HandleFunc("/*", handlers.GenericCompatProxyHandlerWithMonitor(gatewayRegistry, proxyMonitor))
	})

	// Anthropic-compatible API
	r.Route("/anthropic", func(r chi.Router) {
		r.Use(middleware.APIKeyAuth(database))
		r.Route("/v1", func(r chi.Router) {
			r.Post("/messages", gatewayServer.HandleAnthropicMessages)
			r.Get("/models", gatewayServer.HandleAnthropicModelsList)
		})
	})

	// Unified Gemini API frontend (translates to any backend or delegates non-generation actions):
	// /v1beta/models
	// /v1beta/models/{model}
	// /v1beta/models/{model}:generateContent
	// /v1beta/models/{model}:streamGenerateContent
	// /v1beta/models/{model}:countTokens
	// /v1beta/models/{model}:embedContent
	// /v1beta/models/{model}:batchEmbedContents
	// /v1beta/openai/chat/completions
	// /v1beta/openai/embeddings
	r.Route("/v1beta", func(r chi.Router) {
		r.Use(middleware.APIKeyAuth(database))
		r.Get("/models", gatewayServer.HandleGeminiModels)
		r.Get("/models/*", gatewayServer.HandleGeminiModels)
		r.Post("/models/*", gatewayServer.HandleGeminiModels)
		r.Post("/openai/chat/completions", gatewayServer.HandleOpenAIChat)
		r.Post("/openai/embeddings", gatewayServer.HandleOpenAIEmbeddings)
	})

	return r
}
