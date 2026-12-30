package server

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/matt-riley/mjrwtf/internal/adapters/geolocation"
	"github.com/matt-riley/mjrwtf/internal/adapters/http/templates"
	"github.com/matt-riley/mjrwtf/internal/adapters/notification"
	"github.com/matt-riley/mjrwtf/internal/adapters/repository"
	"github.com/matt-riley/mjrwtf/internal/application"
	"github.com/matt-riley/mjrwtf/internal/domain/click"
	geo "github.com/matt-riley/mjrwtf/internal/domain/geolocation"
	"github.com/matt-riley/mjrwtf/internal/domain/url"
	"github.com/matt-riley/mjrwtf/internal/domain/urlstatus"
	"github.com/matt-riley/mjrwtf/internal/infrastructure/config"
	"github.com/matt-riley/mjrwtf/internal/infrastructure/database"
	"github.com/matt-riley/mjrwtf/internal/infrastructure/http/handlers"
	"github.com/matt-riley/mjrwtf/internal/infrastructure/http/middleware"
	"github.com/matt-riley/mjrwtf/internal/infrastructure/metrics"
	"github.com/matt-riley/mjrwtf/internal/infrastructure/session"
	"github.com/matt-riley/mjrwtf/internal/infrastructure/tailscale"
	"github.com/rs/zerolog"
)

const (
	// Server timeout configurations
	readTimeout  = 15 * time.Second
	writeTimeout = 15 * time.Second
	idleTimeout  = 60 * time.Second

	// ShutdownTimeout is the maximum time allowed for graceful server shutdown.
	ShutdownTimeout = 30 * time.Second

	defaultRedirectRateLimitPerMinute = 120
	defaultAPIRateLimitPerMinute      = 60
)

// Server represents the HTTP server
type Server struct {
	listen           func(string, string) (net.Listener, error)
	httpServer       *http.Server
	router           *chi.Mux
	config           *config.Config
	db               *sql.DB
	analyticsDB      *sql.DB
	cleanupDone      chan struct{}
	logger           zerolog.Logger
	metrics          *metrics.Metrics
	geoIP            geo.LookupService
	sessionStore     *session.Store
	rateLimiters     []*middleware.RateLimiterMiddleware
	redirectUseCase  *application.RedirectURLUseCase
	urlStatusChecker *application.URLStatusChecker
	tailscaleServer  *tailscale.Server
	tailnetListen    func(string, string) (net.Listener, error)
	tailscaleClient  middleware.WhoIsClient

	bgCtx    context.Context
	bgCancel context.CancelFunc
}

// ServerOption is a functional option for configuring the server.
type ServerOption func(*Server)

// WithTailscaleClient sets the Tailscale WhoIs client for authentication.
func WithTailscaleClient(client middleware.WhoIsClient) ServerOption {
	return func(s *Server) {
		s.tailscaleClient = client
	}
}

// WithTailscaleServer sets the Tailscale server for authentication and routing decisions.
func WithTailscaleServer(tsServer *tailscale.Server) ServerOption {
	return func(s *Server) {
		s.tailscaleServer = tsServer
		if tsServer != nil {
			s.tailnetListen = tsServer.Listen
		}
	}
}

// New creates a new HTTP server with configured middleware and dependencies
// Returns an error if the server cannot be initialized properly
func New(cfg *config.Config, db *sql.DB, logger zerolog.Logger, opts ...ServerOption) (*Server, error) {
	r := chi.NewRouter()

	// Initialize Prometheus metrics
	m := metrics.New()

	// Initialize Discord notifier for error notifications
	var discordNotifier *notification.DiscordNotifier
	if cfg.DiscordWebhookURL != "" {
		discordNotifier = notification.NewDiscordNotifier(
			cfg.DiscordWebhookURL,
			notification.WithLogger(logger),
		)
		logger.Info().Msg("Discord error notifications enabled")
	} else {
		logger.Info().Msg("Discord error notifications disabled (no webhook URL configured)")
	}

	// Middleware stack (order matters)
	r.Use(chimiddleware.GetHead)
	r.Use(middleware.RequestID)
	r.Use(middleware.SecurityHeaders(cfg.EnableHSTS))
	r.Use(middleware.InjectLogger(logger))
	r.Use(middleware.Logger)
	r.Use(middleware.PrometheusMetrics(m))
	// Recover inside instrumentation so it sees the final status and request ID.
	r.Use(middleware.RecoveryWithNotifier(logger, discordNotifier))

	// Initialize session store (24 hour session TTL)
	sessionStore := session.NewStore(24 * time.Hour)

	// Add session middleware globally (checks for session, but doesn't require it)
	r.Use(middleware.SessionMiddleware(sessionStore))

	bgCtx, bgCancel := context.WithCancel(context.Background())

	server := &Server{
		listen:       net.Listen,
		router:       r,
		config:       cfg,
		db:           db,
		logger:       logger,
		metrics:      m,
		sessionStore: sessionStore,
		bgCtx:        bgCtx,
		bgCancel:     bgCancel,
		httpServer: &http.Server{
			Addr:           fmt.Sprintf(":%d", cfg.ServerPort),
			Handler:        r,
			MaxHeaderBytes: 32 << 10,
			ReadTimeout:    readTimeout,
			WriteTimeout:   writeTimeout,
			IdleTimeout:    idleTimeout,
		},
	}

	// Apply functional options
	for _, opt := range opts {
		opt(server)
	}

	// If a Tailscale server is provided but no WhoIs client, create one.
	if server.tailscaleServer != nil && server.tailscaleClient == nil {
		server.tailscaleClient = tailscale.NewWhoIsClient(server.tailscaleServer, logger)
	}

	// Log which authentication mode is active
	if server.tailscaleServer != nil {
		logger.Info().Msg("server running in Tailscale authentication mode")
	} else {
		logger.Info().Msg("server running in standard authentication mode (Bearer/Session)")
	}

	// Ambient tailnet identity is only available to same-origin browser clients.
	if server.tailscaleServer == nil {
		// Parse CORS allowed origins (supports comma-separated list)
		origins := strings.Split(cfg.AllowedOrigins, ",")
		for i := range origins {
			origins[i] = strings.TrimSpace(origins[i])
		}

		r.Use(cors.Handler(cors.Options{
			// Note: Using "*" for allowed origins is a security risk in production.
			// Configure ALLOWED_ORIGINS environment variable to restrict access to known domains.
			AllowedOrigins:   origins,
			AllowedMethods:   []string{"GET", "HEAD", "POST", "PUT", "DELETE", "OPTIONS"},
			AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-Request-ID"},
			ExposedHeaders:   []string{"Link", "X-Request-ID"},
			AllowCredentials: false,
			MaxAge:           300,
		}))
	}

	// Setup routes
	if err := server.setupRoutes(); err != nil {
		if shutdownErr := server.Shutdown(context.Background()); shutdownErr != nil {
			logger.Error().Err(shutdownErr).Msg("cleanup after server setup failed")
		}
		return nil, err
	}
	return server, nil
}

// setupRoutes configures the HTTP routes
func (s *Server) setupRoutes() error {
	redirectRateLimiter, apiRateLimiter := s.setupRateLimiters()

	s.setupHealthRoutes()

	h, err := s.buildHandlers()
	if err != nil {
		return err
	}

	setupPublicPages(s.router, h.pageHandler)
	s.setupPageRoutes(h.pageHandler)

	// Public redirect endpoint (no authentication required)
	// Must come after specific routes to avoid capturing them
	s.setupRedirectRoutes(h.redirectHandler, redirectRateLimiter)

	s.setupAPIRoutes(h.urlHandler, h.analyticsHandler, apiRateLimiter)

	if s.tailscaleServer != nil {
		// Select routes by listener, never by client-supplied host or forwarding headers.
		public := chi.NewRouter()
		public.Use(s.router.Middlewares()...)
		setupPublicPages(public, h.pageHandler)
		public.Get("/health", s.healthCheckHandler)
		public.Get("/ready", s.readyCheckHandler)
		public.With(redirectRateLimiter.Middleware).Get("/{shortCode}", h.redirectHandler.Redirect)
		s.httpServer.BaseContext = func(ln net.Listener) context.Context {
			_, private := ln.(*tailnetListener)
			return context.WithValue(context.Background(), tailnetKey{}, private)
		}
		s.httpServer.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Context().Value(tailnetKey{}) == true {
				s.router.ServeHTTP(w, r)
				return
			}
			public.ServeHTTP(w, r)
		})
	}

	return nil
}

type routeHandlers struct {
	urlHandler       *handlers.URLHandler
	analyticsHandler *handlers.AnalyticsHandler
	redirectHandler  *handlers.RedirectHandler
	pageHandler      *handlers.PageHandler
}

func (s *Server) setupRateLimiters() (*middleware.RateLimiterMiddleware, *middleware.RateLimiterMiddleware) {
	// Defensive defaults: server.New can be called with a manually-constructed config
	// (e.g. in tests), which bypasses config.LoadConfig() validation.
	redirectRateLimit := s.config.RedirectRateLimitPerMinute
	if redirectRateLimit <= 0 {
		redirectRateLimit = defaultRedirectRateLimitPerMinute
	}

	apiRateLimit := s.config.APIRateLimitPerMinute
	if apiRateLimit <= 0 {
		apiRateLimit = defaultAPIRateLimitPerMinute
	}

	redirectRateLimiter := middleware.NewRateLimiterMiddleware(redirectRateLimit, time.Minute)
	apiRateLimiter := middleware.NewRateLimiterMiddleware(apiRateLimit, time.Minute)

	s.rateLimiters = []*middleware.RateLimiterMiddleware{redirectRateLimiter, apiRateLimiter}

	return redirectRateLimiter, apiRateLimiter
}

func (s *Server) setupHealthRoutes() {
	// Health check endpoint (liveness)
	// This is a lightweight check that does not validate external dependencies.
	s.router.Get("/health", s.healthCheckHandler)

	// Readiness endpoint
	// This validates required dependencies (e.g. database connectivity).
	s.router.Get("/ready", s.readyCheckHandler)
}

func (s *Server) setupMetricsRoutes(urls url.Repository) {
	// Read persisted state so concurrent deletes and other server instances cannot skew the gauge.
	refreshActiveURLs := func(ctx context.Context) {
		count, err := urls.Count(ctx, "")
		if err != nil {
			s.logger.Warn().Err(err).Msg("failed to count active URLs")
			return
		}
		s.metrics.SetActiveURLs(float64(count))
	}
	refreshActiveURLs(context.Background())
	metricsHandler := s.metrics.Handler()
	scrape := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		refreshActiveURLs(r.Context())
		metricsHandler.ServeHTTP(w, r)
	})
	// Prometheus metrics endpoint
	// Note: Authentication can be enabled via METRICS_AUTH_ENABLED environment variable.
	// In production, either enable authentication or restrict access via network policies/reverse proxy.
	// The endpoint exposes operational metrics (request rates, error rates, etc.)
	// which may be sensitive. Apply authentication if exposed to the public internet.
	if s.config.MetricsAuthEnabled {
		s.router.With(middleware.Auth(s.config.ActiveAuthTokens())).Handle("/metrics", scrape)
		return
	}

	s.router.Handle("/metrics", scrape)
}

func (s *Server) buildHandlers() (*routeHandlers, error) {
	// Initialize repositories (SQLite only)
	urls := repository.NewSQLiteURLRepository(s.db)
	var urlRepo url.Repository = urls
	var urlStatusRepo urlstatus.Repository = repository.NewSQLiteURLStatusRepository(s.db)

	// Defensive defaults: server.New can be called with a manually-constructed config
	// (e.g. in tests), which bypasses config.LoadConfig() validation/defaults.
	dbTimeout := s.config.DBTimeout
	if dbTimeout <= 0 {
		dbTimeout = 5 * time.Second
	}

	ctx, cancel := context.WithTimeout(s.bgCtx, dbTimeout)
	defer cancel()
	reader, err := database.OpenAnalyticsReader(ctx, s.db)
	if err != nil {
		return nil, fmt.Errorf("open analytics reader: %w", err)
	}
	s.analyticsDB = reader
	if reader == nil {
		reader = s.db
	}
	var clickRepo click.Repository = repository.NewSQLiteClickRepositoryWithReader(s.db, reader)

	// Wrap repositories with timeout middleware to ensure all database operations have bounded execution time
	urlRepo = repository.NewURLRepositoryWithTimeout(urlRepo, dbTimeout)
	clickRepo = repository.NewClickRepositoryWithTimeout(clickRepo, dbTimeout)
	urlStatusRepo = repository.NewURLStatusRepositoryWithTimeout(urlStatusRepo, dbTimeout)

	s.setupMetricsRoutes(urlRepo)

	// Initialize URL generator
	generator, err := url.NewGenerator(urlRepo, url.DefaultGeneratorConfig())
	if err != nil {
		return nil, fmt.Errorf("failed to create URL generator: %w", err)
	}

	if s.config.GeoIPEnabled {
		s.geoIP, err = geolocation.NewGeoIP2Service(s.config.GeoIPDatabase)
		if err != nil {
			return nil, fmt.Errorf("failed to open GeoIP database: %w", err)
		}
	}

	// Initialize use cases
	createUseCase := application.NewCreateURLUseCase(generator, s.config.BaseURL)
	listUseCase := application.NewListURLsUseCase(urlRepo, clickRepo)
	deleteUseCase := application.NewDeleteURLUseCase(urlRepo)
	getAnalyticsUseCase := application.NewGetAnalyticsUseCase(urlRepo, clickRepo)
	var redirectStatus urlstatus.Repository
	if s.config.URLStatusCheckerEnabled {
		redirectStatus = urlStatusRepo
	}
	s.redirectUseCase = application.NewRedirectURLUseCaseWithOptions(urlRepo, clickRepo, application.RedirectURLOptions{
		MaxWorkers: s.config.RedirectClickWorkers,
		QueueSize:  s.config.RedirectClickQueueSize,
		Logger:     &s.logger,
		Metrics:    s.metrics,
		StatusRepo: redirectStatus,
	})

	s.urlStatusChecker = application.NewURLStatusChecker(urlStatusRepo, application.URLStatusCheckerConfig{
		Enabled:                s.config.URLStatusCheckerEnabled,
		PollInterval:           s.config.URLStatusCheckerPollInterval,
		AliveRecheckInterval:   s.config.URLStatusCheckerAliveRecheckInterval,
		GoneRecheckInterval:    s.config.URLStatusCheckerGoneRecheckInterval,
		BatchSize:              s.config.URLStatusCheckerBatchSize,
		Concurrency:            s.config.URLStatusCheckerConcurrency,
		ArchiveLookupEnabled:   s.config.URLStatusCheckerArchiveLookupEnabled,
		ArchiveRecheckInterval: s.config.URLStatusCheckerArchiveRecheckInterval,
	}, s.logger)

	// Initialize handlers
	s.cleanupDone = make(chan struct{})
	go func() {
		defer close(s.cleanupDone)
		urls.RunDeletionCleanup(s.bgCtx, dbTimeout, s.logger)
	}()
	urlHandler := handlers.NewURLHandler(createUseCase, listUseCase, deleteUseCase)
	analyticsHandler := handlers.NewAnalyticsHandler(getAnalyticsUseCase)
	redirectHandler := handlers.NewRedirectHandler(s.redirectUseCase).WithGeolocation(s.geoIP)
	pageHandler := handlers.NewPageHandler(createUseCase, listUseCase, s.config.ActiveAuthTokens(), s.sessionStore, s.config.SecureCookies)

	return &routeHandlers{
		urlHandler:       urlHandler,
		analyticsHandler: analyticsHandler,
		redirectHandler:  redirectHandler,
		pageHandler:      pageHandler,
	}, nil
}

func setupPublicPages(router chi.Router, pageHandler *handlers.PageHandler) {
	router.Get("/", pageHandler.Home)
	router.Get("/assets/site.css", templates.Stylesheet)
	router.NotFound(pageHandler.NotFound)
}

func (s *Server) setupPageRoutes(pageHandler *handlers.PageHandler) {
	forms := middleware.NewRateLimiterMiddleware(10, time.Minute)
	s.rateLimiters = append(s.rateLimiters, forms)
	if s.tailscaleServer != nil {
		private := s.router.With(middleware.NoStore, middleware.TailnetBrowserProtection)
		whoIs := middleware.TailscaleAuth(s.tailscaleClient, s.logger)
		private.With(middleware.LimitFormPosts(forms), whoIs).HandleFunc("/create", pageHandler.CreatePage)
		private.With(whoIs).Get("/dashboard", pageHandler.Dashboard)
		return
	}
	pages := s.router.With(middleware.NoStore, http.NewCrossOriginProtection().Handler)
	formRoutes := pages.With(middleware.LimitFormPosts(forms))
	formRoutes.HandleFunc("/create", pageHandler.CreatePage)
	formRoutes.HandleFunc("/login", pageHandler.Login)
	pages.HandleFunc("/logout", pageHandler.Logout)
	pages.With(middleware.RequireSession(s.sessionStore, "/login")).Get("/dashboard", pageHandler.Dashboard)
}

func (s *Server) setupRedirectRoutes(redirectHandler *handlers.RedirectHandler, redirectRateLimiter *middleware.RateLimiterMiddleware) {
	s.router.With(redirectRateLimiter.Middleware).Get("/{shortCode}", redirectHandler.Redirect)
}

func (s *Server) setupAPIRoutes(urlHandler *handlers.URLHandler, analyticsHandler *handlers.AnalyticsHandler, apiRateLimiter *middleware.RateLimiterMiddleware) {
	// API routes with authentication
	s.router.Route("/api", func(r chi.Router) {
		r.Use(middleware.NoStore, apiRateLimiter.Middleware)
		r.NotFound(handlers.APINotFound)

		r.Route("/urls", func(r chi.Router) {
			r.MethodNotAllowed(handlers.APIMethodNotAllowed(r))
			// Apply auth middleware based on mode (presence of Tailscale server is the source of truth)
			if s.tailscaleServer != nil {
				// Tailscale mode: use WhoIs auth
				r.Use(middleware.TailnetBrowserProtection, middleware.RequireJSONPost, middleware.TailscaleAuth(s.tailscaleClient, s.logger))
			} else {
				// Standard mode: support both Bearer token auth (for API) and session auth (for dashboard)
				r.Use(middleware.SessionOrBearerAuth(s.config.ActiveAuthTokens()))
			}

			r.Post("/", urlHandler.Create)
			r.Get("/", urlHandler.List)
			r.Head("/", urlHandler.List)
			r.Delete("/{shortCode}", urlHandler.Delete)
			r.Get("/{shortCode}/analytics", analyticsHandler.GetAnalytics)
			r.Head("/{shortCode}/analytics", analyticsHandler.GetAnalytics)
		})
	})
}

// healthCheckHandler returns a simple health check response
func (s *Server) healthCheckHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}

// readyCheckHandler returns readiness status and validates external dependencies.
func (s *Server) readyCheckHandler(w http.ResponseWriter, r *http.Request) {
	timeout := s.config.DBTimeout
	if timeout <= 0 {
		timeout = 5 * time.Second
	}

	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()

	w.Header().Set("Content-Type", "application/json")

	if s.db == nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"status":"unavailable"}`))
		return
	}

	if err := database.CheckSchema(ctx, s.db); err != nil {
		s.logger.Warn().Err(err).Msg("database not ready; check DATABASE_URL and run migrate up")
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"status":"unavailable"}`))
		return
	}

	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"status":"ready"}`))
}

type tailnetListener struct{ net.Listener }
type tailnetKey struct{}

// Start starts the HTTP server
func (s *Server) Start() error {
	listener, err := s.listen("tcp", s.httpServer.Addr)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}

	var private net.Listener
	if s.tailscaleServer != nil {
		private, err = s.tailnetListen("tcp", s.httpServer.Addr)
		if err != nil {
			_ = listener.Close()
			return fmt.Errorf("listen on tailnet: %w", err)
		}
	}
	if s.urlStatusChecker != nil {
		s.urlStatusChecker.Start(s.bgCtx)
	}

	s.logger.Info().Str("addr", s.httpServer.Addr).Msg("starting HTTP server")
	if private == nil {
		return s.httpServer.Serve(listener)
	}
	results := make(chan error, 2)
	go func() { results <- s.httpServer.Serve(&tailnetListener{private}) }()
	go func() { results <- s.httpServer.Serve(listener) }()
	first := <-results
	// Close the sibling listener if either accept loop unexpectedly exits.
	_ = listener.Close()
	_ = private.Close()
	if second := <-results; first == nil {
		return second
	}
	return first
}

// Shutdown gracefully shuts down the server
func (s *Server) Shutdown(ctx context.Context) error {
	s.logger.Info().Msg("shutting down HTTP server")

	if s.bgCancel != nil {
		s.bgCancel()
	}
	httpErr := s.httpServer.Shutdown(ctx)
	if s.analyticsDB != nil {
		if err := s.analyticsDB.Close(); err != nil {
			s.logger.Error().Err(err).Msg("failed to close analytics reader")
		}
	}
	if s.geoIP != nil {
		if err := s.geoIP.Close(); err != nil {
			s.logger.Error().Err(err).Msg("failed to close GeoIP database")
		}
	}
	var checkerDone chan struct{}
	if s.urlStatusChecker != nil {
		checkerDone = make(chan struct{})
		go func() {
			s.urlStatusChecker.Shutdown()
			close(checkerDone)
		}()
	}

	// Shutdown session store cleanup goroutine
	if s.sessionStore != nil {
		s.sessionStore.Shutdown()
	}

	// Shutdown redirect use case workers
	var clickErr error
	if s.redirectUseCase != nil {
		clickErr = s.redirectUseCase.ShutdownContext(ctx)
	}

	for _, limiter := range s.rateLimiters {
		limiter.Shutdown()
	}

	if httpErr != nil {
		return fmt.Errorf("failed to shutdown server: %w", httpErr)
	}

	if clickErr != nil {
		return fmt.Errorf("failed to drain clicks: %w", clickErr)
	}
	if s.cleanupDone != nil {
		select {
		case <-s.cleanupDone:
		case <-ctx.Done():
			return fmt.Errorf("failed to stop URL cleanup: %w", ctx.Err())
		}
	}
	if checkerDone != nil {
		select {
		case <-checkerDone:
		case <-ctx.Done():
			return fmt.Errorf("failed to stop URL status checker: %w", ctx.Err())
		}
	}
	s.logger.Info().Msg("HTTP server stopped")
	return nil
}

// Router returns the chi router for testing purposes
func (s *Server) Router() *chi.Mux {
	return s.router
}

// Metrics returns the Prometheus metrics for the server
func (s *Server) Metrics() *metrics.Metrics {
	return s.metrics
}

// TailscaleClient returns the Tailscale WhoIs client, if configured.
func (s *Server) TailscaleClient() middleware.WhoIsClient {
	return s.tailscaleClient
}

// TailscaleServer returns the configured Tailscale server, if set.
func (s *Server) TailscaleServer() *tailscale.Server {
	return s.tailscaleServer
}
