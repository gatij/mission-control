package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"mission-control/internal/application/handlers"
	"mission-control/internal/application/services"
	"mission-control/internal/config"
	"mission-control/internal/infrastructure/logger"
	"mission-control/internal/infrastructure/queue"
	"mission-control/internal/infrastructure/storage"

	"github.com/gorilla/mux"
)

func main() {
	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to load configuration: %v\n", err)
		os.Exit(1)
	}

	// Initialize logger
	log, err := logger.New(&cfg.Log)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to initialize logger: %v\n", err)
		os.Exit(1)
	}
	defer log.Sync()

	log.InfoWithFields("Starting Mission Control Commander Service",
		logger.String("version", "1.0.0"),
		logger.Int("port", cfg.Server.Port),
	)

	// Initialize context
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Initialize storage
	store := storage.NewMemoryStorage(log)
	if err := store.Health(ctx); err != nil {
		log.ErrorWithFields("Storage health check failed", logger.Err(err))
		os.Exit(1)
	}

	// Initialize queue publisher
	publisher, err := queue.NewPublisher(cfg.Queue.URL, log)
	if err != nil {
		log.ErrorWithFields("Failed to initialize queue publisher", logger.Err(err))
		os.Exit(1)
	}
	defer publisher.Close()

	// Initialize queue consumer for status updates
	consumer, err := queue.NewConsumer(cfg.Queue.URL, log)
	if err != nil {
		log.ErrorWithFields("Failed to initialize queue consumer", logger.Err(err))
		os.Exit(1)
	}
	defer consumer.Close()

	// Initialize services
	missionService := services.NewMissionService(store, publisher, log)

	// Initialize authentication service
	authConfig := services.TokenConfig{
		TokenLifetime:     cfg.Auth.TokenLifetime,
		RotationInterval:  cfg.Auth.TokenLifetime / 2, // Rotate at half lifetime
		SecretKey:         cfg.Auth.JWTSecret,
		Issuer:            "mission-control-commander",
		MaxActiveSessions: 100,
	}
	authService := services.NewAuthService(store, log, authConfig)

	// Initialize status listener for mission updates
	statusListener := services.NewStatusListener(consumer, missionService, log)

	// Initialize handlers
	missionHandler := handlers.NewMissionHandler(missionService, log)
	authHandler := handlers.NewAuthHandler(authService, log)

	// Setup HTTP router
	router := mux.NewRouter()

	// Register health check endpoint
	router.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"status":"healthy","service":"commander","timestamp":"` + time.Now().Format(time.RFC3339) + `"}`))
	}).Methods("GET")

	// Register API routes
	apiRouter := router.PathPrefix("/api/v1").Subrouter()
	missionHandler.RegisterRoutes(apiRouter)
	authHandler.RegisterRoutes(apiRouter)

	// Initialize HTTP server
	srv := &http.Server{
		Addr:         cfg.GetServerAddress(),
		Handler:      router,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
	}

	// Start services
	var wg sync.WaitGroup

	// Start authentication service
	wg.Add(1)
	go func() {
		defer wg.Done()
		if err := authService.Start(ctx); err != nil {
			log.ErrorWithFields("Failed to start authentication service", logger.Err(err))
		}
	}()

	// Start status listener
	wg.Add(1)
	go func() {
		defer wg.Done()
		if err := statusListener.Start(ctx); err != nil {
			log.ErrorWithFields("Failed to start status listener", logger.Err(err))
		}
	}()

	// Start HTTP server
	wg.Add(1)
	go func() {
		defer wg.Done()
		log.InfoWithFields("Starting HTTP server",
			logger.String("address", cfg.GetServerAddress()),
		)

		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.ErrorWithFields("HTTP server error", logger.Err(err))
		}
	}()

	log.InfoWithFields("Mission Control Commander Service started successfully",
		logger.String("address", fmt.Sprintf("http://%s", cfg.GetServerAddress())),
	)

	// Wait for interrupt signal
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	<-sigChan

	log.InfoWithFields("Shutdown signal received, starting graceful shutdown...")

	// Create shutdown context with timeout
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout)
	defer shutdownCancel()

	// Stop services gracefully
	var shutdownWg sync.WaitGroup

	// Stop HTTP server
	shutdownWg.Add(1)
	go func() {
		defer shutdownWg.Done()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			log.ErrorWithFields("Error stopping HTTP server", logger.Err(err))
		}
	}()

	// Stop status listener
	shutdownWg.Add(1)
	go func() {
		defer shutdownWg.Done()
		if err := statusListener.Stop(shutdownCtx); err != nil {
			log.ErrorWithFields("Error stopping status listener", logger.Err(err))
		}
	}()

	// Stop authentication service
	shutdownWg.Add(1)
	go func() {
		defer shutdownWg.Done()
		if err := authService.Stop(); err != nil {
			log.ErrorWithFields("Error stopping authentication service", logger.Err(err))
		}
	}()

	// Cancel main context
	cancel()

	// Wait for all services to stop or timeout
	done := make(chan struct{})
	go func() {
		shutdownWg.Wait()
		close(done)
	}()

	select {
	case <-done:
		log.InfoWithFields("All services stopped gracefully")
	case <-shutdownCtx.Done():
		log.WarnWithFields("Shutdown timeout exceeded, forcing exit")
	}

	// Close storage
	if err := store.Close(); err != nil {
		log.WarnWithFields("Error closing storage", logger.Err(err))
	}

	log.InfoWithFields("Mission Control Commander Service shutdown complete")
}
