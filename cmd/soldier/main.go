package main

import (
	"context"
	"fmt"
	"math/rand"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"mission-control/internal/config"
	"mission-control/internal/infrastructure/logger"
	"mission-control/internal/infrastructure/queue"
	"mission-control/internal/soldier"
)

func main() {
	// Seed random number generator for truly random mission outcomes
	rand.Seed(time.Now().UnixNano())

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

	log.InfoWithFields("Starting Mission Control Soldier Worker",
		logger.String("version", "1.0.0"),
		logger.Int("worker_pool_size", cfg.App.WorkerPoolSize),
	)

	// Initialize queue consumer for orders
	consumer, err := queue.NewConsumer(cfg.Queue.URL, log)
	if err != nil {
		log.ErrorWithFields("Failed to initialize queue consumer", logger.Err(err))
		os.Exit(1)
	}
	defer consumer.Close()

	// Initialize queue publisher for status updates
	publisher, err := queue.NewPublisher(cfg.Queue.URL, log)
	if err != nil {
		log.ErrorWithFields("Failed to initialize queue publisher", logger.Err(err))
		os.Exit(1)
	}
	defer publisher.Close()

	// Create soldier worker configuration
	soldierID := fmt.Sprintf("soldier-%d", time.Now().Unix())
	workerConfig := soldier.WorkerConfig{
		ID:                    soldierID,
		MaxConcurrentMissions: cfg.App.WorkerPoolSize,
		ExecutionTimeoutSec:   60, // 60 seconds max per mission
		RetryAttempts:         cfg.Queue.RetryAttempts,
		RetryDelay:            cfg.Queue.RetryDelay,
	}

	// Initialize soldier worker
	worker := soldier.NewWorker(workerConfig, consumer, publisher, log)

	log.InfoWithFields("Starting soldier worker",
		logger.String("soldier_id", soldierID),
		logger.Int("max_concurrent_missions", cfg.App.WorkerPoolSize),
	)

	// Start worker
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		if err := worker.Start(); err != nil {
			log.ErrorWithFields("Worker failed to start", logger.Err(err))
		}
	}()

	log.InfoWithFields("Mission Control Soldier Worker started successfully",
		logger.String("soldier_id", soldierID),
	)

	// Wait for interrupt signal
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	<-sigChan

	log.InfoWithFields("Shutdown signal received, starting graceful shutdown...")

	// Create shutdown context with timeout
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer shutdownCancel()

	// Stop worker gracefully
	var shutdownWg sync.WaitGroup
	shutdownWg.Add(1)
	go func() {
		defer shutdownWg.Done()
		if err := worker.Stop(30 * time.Second); err != nil {
			log.ErrorWithFields("Error stopping worker", logger.Err(err))
		}
	}()

	// Wait for worker to stop or timeout
	done := make(chan struct{})
	go func() {
		shutdownWg.Wait()
		close(done)
	}()

	select {
	case <-done:
		log.InfoWithFields("Soldier worker stopped gracefully")
	case <-shutdownCtx.Done():
		log.WarnWithFields("Shutdown timeout exceeded, forcing exit")
	}

	log.InfoWithFields("Mission Control Soldier Worker shutdown complete")
}
