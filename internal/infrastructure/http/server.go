package http

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"mission-control/internal/config"
	"mission-control/internal/infrastructure/logger"

	"github.com/gorilla/mux"
)

// Server represents an HTTP server with graceful shutdown capabilities
type Server struct {
	server   *http.Server
	router   *mux.Router
	config   *config.ServerConfig
	logger   *logger.Logger
	handlers map[string]http.HandlerFunc
}

// NewServer creates a new HTTP server instance
func NewServer(cfg *config.ServerConfig, log *logger.Logger) *Server {
	router := mux.NewRouter()

	server := &Server{
		router:   router,
		config:   cfg,
		logger:   log,
		handlers: make(map[string]http.HandlerFunc),
	}

	// Setup middleware
	server.setupMiddleware()

	// Create HTTP server
	server.server = &http.Server{
		Addr:         fmt.Sprintf("%s:%d", cfg.Host, cfg.Port),
		Handler:      router,
		ReadTimeout:  cfg.ReadTimeout,
		WriteTimeout: cfg.WriteTimeout,
	}

	return server
}

// setupMiddleware configures HTTP middleware
func (s *Server) setupMiddleware() {
	// Logging middleware
	s.router.Use(s.loggingMiddleware)

	// Recovery middleware (catch panics)
	s.router.Use(s.recoveryMiddleware)

	// CORS middleware
	s.router.Use(s.corsMiddleware)

	// Request ID middleware
	s.router.Use(s.requestIDMiddleware)
}

// RegisterHandler registers a new HTTP handler
func (s *Server) RegisterHandler(method, path string, handler http.HandlerFunc) {
	key := fmt.Sprintf("%s:%s", method, path)
	s.handlers[key] = handler

	s.router.HandleFunc(path, handler).Methods(method)

	s.logger.DebugWithFields("HTTP handler registered",
		logger.String("method", method),
		logger.String("path", path),
	)
}

// RegisterHealthCheck registers a health check endpoint
func (s *Server) RegisterHealthCheck(path string, checker HealthChecker) {
	handler := s.createHealthCheckHandler(checker)
	s.RegisterHandler("GET", path, handler)
}

// HealthChecker defines interface for health checks
type HealthChecker interface {
	Health(ctx context.Context) error
}

// createHealthCheckHandler creates a health check handler
func (s *Server) createHealthCheckHandler(checker HealthChecker) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		if err := checker.Health(ctx); err != nil {
			s.logger.ErrorWithFields("Health check failed", logger.Err(err))
			WriteErrorResponse(w, http.StatusServiceUnavailable, "Service unhealthy", err)
			return
		}

		WriteJSONResponse(w, http.StatusOK, map[string]string{
			"status": "healthy",
			"time":   time.Now().Format(time.RFC3339),
		})
	}
}

// Start starts the HTTP server
func (s *Server) Start() error {
	s.logger.InfoWithFields("Starting HTTP server",
		logger.String("address", s.server.Addr),
	)

	if err := s.server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return fmt.Errorf("failed to start HTTP server: %w", err)
	}

	return nil
}

// Stop gracefully stops the HTTP server
func (s *Server) Stop(ctx context.Context) error {
	s.logger.InfoWithFields("Stopping HTTP server")

	if err := s.server.Shutdown(ctx); err != nil {
		return fmt.Errorf("failed to shutdown HTTP server: %w", err)
	}

	s.logger.InfoWithFields("HTTP server stopped")
	return nil
}

// GetRouter returns the underlying router for advanced configuration
func (s *Server) GetRouter() *mux.Router {
	return s.router
}

// GetAddress returns the server address
func (s *Server) GetAddress() string {
	return s.server.Addr
}
