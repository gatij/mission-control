package soldier

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"sync"
	"time"

	"mission-control/internal/domain/mission"
	"mission-control/internal/infrastructure/logger"
	"mission-control/internal/infrastructure/queue"

	"go.uber.org/zap/zapcore"
)

// Worker represents a soldier worker that executes missions
type Worker struct {
	id        string
	consumer  queue.Consumer
	publisher queue.Publisher
	logger    *logger.Logger

	// Worker pool configuration
	maxConcurrentMissions int
	missionChan           chan *MissionOrder
	workerPool            sync.WaitGroup

	// State management
	running        bool
	mu             sync.RWMutex
	activeMissions map[string]*ActiveMission

	// Shutdown coordination
	ctx    context.Context
	cancel context.CancelFunc
	done   chan struct{}
}

// MissionOrder represents an order received from the Commander
type MissionOrder struct {
	MissionID   string            `json:"mission_id"`
	Type        string            `json:"type"`
	Priority    int               `json:"priority"`
	Parameters  map[string]string `json:"parameters"`
	Deadline    *time.Time        `json:"deadline,omitempty"`
	CreatedAt   time.Time         `json:"created_at"`
	ExecutionID string            `json:"execution_id,omitempty"`
}

// ActiveMission tracks an executing mission
type ActiveMission struct {
	Order       *MissionOrder
	StartedAt   time.Time
	ExecutionID string
	Cancel      context.CancelFunc
}

// WorkerConfig holds worker configuration
type WorkerConfig struct {
	ID                    string
	MaxConcurrentMissions int
	ExecutionTimeoutSec   int
	RetryAttempts         int
	RetryDelay            time.Duration
}

// NewWorker creates a new soldier worker
func NewWorker(config WorkerConfig, consumer queue.Consumer, publisher queue.Publisher, logger *logger.Logger) *Worker {
	ctx, cancel := context.WithCancel(context.Background())

	return &Worker{
		id:                    config.ID,
		consumer:              consumer,
		publisher:             publisher,
		logger:                logger,
		maxConcurrentMissions: config.MaxConcurrentMissions,
		missionChan:           make(chan *MissionOrder, config.MaxConcurrentMissions*2),
		activeMissions:        make(map[string]*ActiveMission),
		ctx:                   ctx,
		cancel:                cancel,
		done:                  make(chan struct{}),
	}
}

// Start begins the worker operations
func (w *Worker) Start() error {
	w.mu.Lock()
	if w.running {
		w.mu.Unlock()
		return fmt.Errorf("worker %s is already running", w.id)
	}
	w.running = true
	w.mu.Unlock()

	w.logger.InfoWithFields("Starting soldier worker",
		logger.String("worker_id", w.id),
		logger.Int("max_concurrent_missions", w.maxConcurrentMissions),
	)

	// Start the mission consumer
	go w.startConsumer()

	// Start worker pool
	for i := 0; i < w.maxConcurrentMissions; i++ {
		w.workerPool.Add(1)
		go w.missionWorker(i)
	}

	w.logger.InfoWithFields("Soldier worker started successfully",
		logger.String("worker_id", w.id),
	)

	return nil
}

// Stop gracefully stops the worker
func (w *Worker) Stop(timeout time.Duration) error {
	w.mu.Lock()
	if !w.running {
		w.mu.Unlock()
		return fmt.Errorf("worker %s is not running", w.id)
	}
	w.running = false
	w.mu.Unlock()

	w.logger.InfoWithFields("Stopping soldier worker",
		logger.String("worker_id", w.id),
	)

	// Cancel context to signal shutdown
	w.cancel()

	// Wait for graceful shutdown with timeout
	shutdownComplete := make(chan struct{})
	go func() {
		defer close(shutdownComplete)

		// Cancel all active missions
		w.cancelActiveMissions()

		// Close mission channel to stop workers
		close(w.missionChan)

		// Wait for worker pool to finish
		w.workerPool.Wait()

		// Close connections
		if err := w.consumer.Close(); err != nil {
			w.logger.WarnWithFields("Error closing consumer", logger.Err(err))
		}
		if err := w.publisher.Close(); err != nil {
			w.logger.WarnWithFields("Error closing publisher", logger.Err(err))
		}

		close(w.done)
	}()

	// Wait for shutdown completion or timeout
	select {
	case <-shutdownComplete:
		w.logger.InfoWithFields("Soldier worker stopped successfully",
			logger.String("worker_id", w.id),
		)
		return nil
	case <-time.After(timeout):
		w.logger.WarnWithFields("Worker shutdown timeout",
			logger.String("worker_id", w.id),
		)
		return fmt.Errorf("shutdown timeout after %v", timeout)
	}
}

// startConsumer starts consuming orders from the queue
func (w *Worker) startConsumer() {
	defer func() {
		if r := recover(); r != nil {
			w.logger.ErrorWithFields("Consumer panic recovered",
				logger.String("worker_id", w.id),
				logger.Any("panic", r),
			)
		}
	}()

	messageHandler := func(ctx context.Context, msg *queue.Message) error {
		return w.handleOrderMessage(ctx, msg)
	}

	if err := w.consumer.Consume(w.ctx, "orders", messageHandler); err != nil {
		w.logger.ErrorWithFields("Consumer error",
			logger.String("worker_id", w.id),
			logger.Err(err),
		)
	}
}

// handleOrderMessage processes an order message from the queue
func (w *Worker) handleOrderMessage(ctx context.Context, msg *queue.Message) error {
	// Parse mission order
	var order MissionOrder
	if err := json.Unmarshal(msg.Body, &order); err != nil {
		w.logger.ErrorWithFields("Failed to parse mission order",
			logger.String("worker_id", w.id),
			logger.Err(err),
			logger.String("raw_body", string(msg.Body)),
		)
		return fmt.Errorf("invalid order format: %w", err)
	}

	// Generate execution ID if not present
	if order.ExecutionID == "" {
		order.ExecutionID = fmt.Sprintf("exec_%s_%d", w.id, time.Now().UnixNano())
	}

	w.logger.LogMissionEvent(zapcore.InfoLevel, order.MissionID, "order_received",
		"Received mission order from commander",
		logger.String("worker_id", w.id),
		logger.String("mission_type", order.Type),
		logger.Int("priority", order.Priority),
		logger.String("execution_id", order.ExecutionID),
	)

	// Try to queue mission for execution
	select {
	case w.missionChan <- &order:
		w.logger.LogMissionEvent(zapcore.InfoLevel, order.MissionID, "order_queued",
			"Mission queued for execution",
			logger.String("worker_id", w.id),
			logger.String("execution_id", order.ExecutionID),
		)
		return nil
	case <-ctx.Done():
		return ctx.Err()
	default:
		// Worker pool is full
		w.logger.LogMissionEvent(zapcore.WarnLevel, order.MissionID, "worker_pool_full",
			"Worker pool full, rejecting mission",
			logger.String("worker_id", w.id),
			logger.String("execution_id", order.ExecutionID),
		)
		return fmt.Errorf("worker pool full, cannot accept mission %s", order.MissionID)
	}
}

// missionWorker is a worker goroutine that executes missions
func (w *Worker) missionWorker(workerID int) {
	defer w.workerPool.Done()

	w.logger.InfoWithFields("Mission worker started",
		logger.String("worker_id", w.id),
		logger.Int("worker_goroutine_id", workerID),
	)

	for {
		select {
		case order, ok := <-w.missionChan:
			if !ok {
				// Channel closed, worker should exit
				w.logger.InfoWithFields("Mission worker stopping",
					logger.String("worker_id", w.id),
					logger.Int("worker_goroutine_id", workerID),
				)
				return
			}

			// Execute the mission
			w.executeMission(order, workerID)

		case <-w.ctx.Done():
			w.logger.InfoWithFields("Mission worker context cancelled",
				logger.String("worker_id", w.id),
				logger.Int("worker_goroutine_id", workerID),
			)
			return
		}
	}
}

// executeMission executes a single mission
func (w *Worker) executeMission(order *MissionOrder, workerID int) {
	startTime := time.Now()

	// Create execution context with timeout
	executionTimeout := w.getExecutionTimeout(order)
	execCtx, cancel := context.WithTimeout(w.ctx, executionTimeout)
	defer cancel()

	// Track active mission
	activeMission := &ActiveMission{
		Order:       order,
		StartedAt:   startTime,
		ExecutionID: order.ExecutionID,
		Cancel:      cancel,
	}

	w.trackActiveMission(order.MissionID, activeMission)
	defer w.untrackActiveMission(order.MissionID)

	// Report mission started
	if err := w.reportStatus(execCtx, order.MissionID, mission.StatusInProgress,
		"Mission execution started", nil); err != nil {
		w.logger.LogMissionEvent(zapcore.WarnLevel, order.MissionID, "status_report_failed",
			"Failed to report IN_PROGRESS status",
			logger.String("worker_id", w.id),
			logger.String("execution_id", order.ExecutionID),
			logger.Err(err),
		)
	}

	w.logger.LogMissionEvent(zapcore.InfoLevel, order.MissionID, "execution_started",
		"Mission execution started",
		logger.String("worker_id", w.id),
		logger.Int("worker_goroutine_id", workerID),
		logger.String("execution_id", order.ExecutionID),
		logger.String("mission_type", order.Type),
	)

	// Execute the mission with simulation
	success, message, metadata := w.simulateMissionExecution(execCtx, order)

	// Determine final status
	var finalStatus mission.Status
	if success {
		finalStatus = mission.StatusCompleted
	} else {
		finalStatus = mission.StatusFailed
	}

	// Report final status
	if err := w.reportStatus(execCtx, order.MissionID, finalStatus, message, metadata); err != nil {
		w.logger.LogMissionEvent(zapcore.ErrorLevel, order.MissionID, "final_status_report_failed",
			"Failed to report final status",
			logger.String("worker_id", w.id),
			logger.String("execution_id", order.ExecutionID),
			logger.String("final_status", string(finalStatus)),
			logger.Err(err),
		)
	}

	executionDuration := time.Since(startTime)
	w.logger.LogMissionEvent(zapcore.InfoLevel, order.MissionID, "execution_completed",
		"Mission execution completed",
		logger.String("worker_id", w.id),
		logger.String("execution_id", order.ExecutionID),
		logger.String("final_status", string(finalStatus)),
		logger.Duration("execution_duration", executionDuration),
		logger.Bool("success", success),
	)
}

// simulateMissionExecution simulates the execution of a mission
func (w *Worker) simulateMissionExecution(ctx context.Context, order *MissionOrder) (bool, string, map[string]string) {
	// Simulate variable execution time based on mission type and priority
	executionTime := w.calculateExecutionTime(order)

	w.logger.LogMissionEvent(zapcore.InfoLevel, order.MissionID, "execution_simulation",
		"Simulating mission execution",
		logger.String("worker_id", w.id),
		logger.String("execution_id", order.ExecutionID),
		logger.Duration("estimated_duration", executionTime),
	)

	// Use a ticker to simulate progress updates
	ticker := time.NewTicker(executionTime / 4)
	defer ticker.Stop()

	progress := 0
	for progress < 100 {
		select {
		case <-ctx.Done():
			// Mission was cancelled or timeout
			return false, "Mission cancelled or timeout", map[string]string{
				"cancellation_reason": ctx.Err().Error(),
				"progress":            fmt.Sprintf("%d%%", progress),
			}
		case <-ticker.C:
			progress += 25
			w.logger.LogMissionEvent(zapcore.InfoLevel, order.MissionID, "execution_progress",
				"Mission execution progress",
				logger.String("worker_id", w.id),
				logger.String("execution_id", order.ExecutionID),
				logger.Int("progress", progress),
			)
		}
	}

	// Simulate success/failure based on mission complexity
	successRate := w.calculateSuccessRate(order)
	success := rand.Float64() < successRate

	var message string
	metadata := make(map[string]string)

	if success {
		message = "Mission completed successfully"
		metadata["completion_time"] = time.Now().Format(time.RFC3339)
		metadata["worker_id"] = w.id
		metadata["mission_type"] = order.Type
		metadata["execution_duration"] = time.Since(time.Now().Add(-executionTime)).String()
	} else {
		message = "Mission failed during execution"
		metadata["failure_reason"] = "Simulated execution failure"
		metadata["failure_time"] = time.Now().Format(time.RFC3339)
		metadata["worker_id"] = w.id
	}

	return success, message, metadata
}

// Helper methods for mission execution

// calculateExecutionTime determines execution time based on mission characteristics
func (w *Worker) calculateExecutionTime(order *MissionOrder) time.Duration {
	baseTime := 5 * time.Second

	// Adjust based on mission type
	switch order.Type {
	case "reconnaissance":
		baseTime = 3 * time.Second
	case "assault":
		baseTime = 10 * time.Second
	case "stealth":
		baseTime = 15 * time.Second
	case "rescue":
		baseTime = 8 * time.Second
	}

	// Adjust based on priority (higher priority = more resources = faster execution)
	priorityMultiplier := float64(11-order.Priority) / 10.0
	baseTime = time.Duration(float64(baseTime) * priorityMultiplier)

	// Add some randomness (±25%)
	randomFactor := 0.75 + rand.Float64()*0.5
	finalTime := time.Duration(float64(baseTime) * randomFactor)

	// Ensure minimum execution time
	if finalTime < 2*time.Second {
		finalTime = 2 * time.Second
	}

	return finalTime
}

// calculateSuccessRate determines success probability based on mission characteristics
func (w *Worker) calculateSuccessRate(order *MissionOrder) float64 {
	baseSuccessRate := 0.90 // 90% base success rate

	// Adjust based on mission type
	switch order.Type {
	case "reconnaissance":
		baseSuccessRate = 0.95 // Recon is generally safer
	case "assault":
		baseSuccessRate = 0.80 // Assault is more dangerous
	case "stealth":
		baseSuccessRate = 0.85 // Stealth has moderate risk
	case "rescue":
		baseSuccessRate = 0.75 // Rescue is complex and risky
	}

	// Higher priority missions get better resources/planning
	priorityBonus := float64(order.Priority) * 0.01

	return baseSuccessRate + priorityBonus
}

// getExecutionTimeout determines the maximum execution time for a mission
func (w *Worker) getExecutionTimeout(order *MissionOrder) time.Duration {
	// Default timeout
	timeout := 30 * time.Second

	// Check if mission has a deadline
	if order.Deadline != nil {
		timeUntilDeadline := time.Until(*order.Deadline)
		if timeUntilDeadline > 0 && timeUntilDeadline < timeout {
			timeout = timeUntilDeadline
		}
	}

	// Ensure minimum timeout
	if timeout < 5*time.Second {
		timeout = 5 * time.Second
	}

	return timeout
}

// Active mission tracking

// trackActiveMission adds a mission to the active missions map
func (w *Worker) trackActiveMission(missionID string, mission *ActiveMission) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.activeMissions[missionID] = mission
}

// untrackActiveMission removes a mission from the active missions map
func (w *Worker) untrackActiveMission(missionID string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	delete(w.activeMissions, missionID)
}

// cancelActiveMissions cancels all currently active missions
func (w *Worker) cancelActiveMissions() {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.logger.InfoWithFields("Cancelling active missions",
		logger.String("worker_id", w.id),
		logger.Int("active_count", len(w.activeMissions)),
	)

	for missionID, mission := range w.activeMissions {
		w.logger.LogMissionEvent(zapcore.InfoLevel, missionID, "mission_cancelled",
			"Cancelling mission due to worker shutdown",
			logger.String("worker_id", w.id),
			logger.String("execution_id", mission.ExecutionID),
		)
		mission.Cancel()
	}
}

// reportStatus sends a status update to the Commander
func (w *Worker) reportStatus(ctx context.Context, missionID string, status mission.Status, message string, metadata map[string]string) error {
	statusUpdate := map[string]interface{}{
		"mission_id":   missionID,
		"status":       string(status),
		"soldier_id":   w.id,
		"message":      message,
		"timestamp":    time.Now(),
		"metadata":     metadata,
		"execution_id": fmt.Sprintf("exec_%s_%d", w.id, time.Now().UnixNano()),
	}

	// Marshal to JSON
	statusBytes, err := json.Marshal(statusUpdate)
	if err != nil {
		return fmt.Errorf("failed to marshal status update: %w", err)
	}

	// Create headers
	headers := map[string]string{
		"mission_id": missionID,
		"soldier_id": w.id,
		"status":     string(status),
		"timestamp":  time.Now().Format(time.RFC3339),
	}

	// Publish to status queue
	if err := w.publisher.Publish(ctx, "status", statusBytes, headers); err != nil {
		return fmt.Errorf("failed to publish status update: %w", err)
	}

	return nil
}

// GetStats returns worker statistics for monitoring
func (w *Worker) GetStats() map[string]interface{} {
	w.mu.RLock()
	defer w.mu.RUnlock()

	return map[string]interface{}{
		"worker_id":            w.id,
		"running":              w.running,
		"max_concurrent":       w.maxConcurrentMissions,
		"active_missions":      len(w.activeMissions),
		"mission_channel_size": len(w.missionChan),
		"mission_channel_cap":  cap(w.missionChan),
	}
}

// GetActiveMissions returns a copy of currently active missions
func (w *Worker) GetActiveMissions() map[string]*ActiveMission {
	w.mu.RLock()
	defer w.mu.RUnlock()

	result := make(map[string]*ActiveMission)
	for k, v := range w.activeMissions {
		result[k] = &ActiveMission{
			Order:       v.Order,
			StartedAt:   v.StartedAt,
			ExecutionID: v.ExecutionID,
			// Don't copy Cancel function for safety
		}
	}
	return result
}

// IsRunning returns whether the worker is currently running
func (w *Worker) IsRunning() bool {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.running
}
