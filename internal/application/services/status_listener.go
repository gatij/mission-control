package services

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"mission-control/internal/domain/mission"
	"mission-control/internal/infrastructure/logger"
	"mission-control/internal/infrastructure/queue"

	"go.uber.org/zap/zapcore"
)

// StatusListener handles incoming status updates from soldier workers
type StatusListener struct {
	consumer       queue.Consumer
	missionService *MissionService
	logger         *logger.Logger
	done           chan struct{}
	running        bool
}

// NewStatusListener creates a new status listener
func NewStatusListener(consumer queue.Consumer, missionService *MissionService, logger *logger.Logger) *StatusListener {
	return &StatusListener{
		consumer:       consumer,
		missionService: missionService,
		logger:         logger,
		done:           make(chan struct{}),
	}
}

// StatusUpdateMessage represents a status update message from soldier worker
type StatusUpdateMessage struct {
	MissionID   string            `json:"mission_id"`
	Status      string            `json:"status"`
	SoldierID   string            `json:"soldier_id"`
	Message     string            `json:"message,omitempty"`
	Timestamp   time.Time         `json:"timestamp"`
	Metadata    map[string]string `json:"metadata,omitempty"`
	ExecutionID string            `json:"execution_id,omitempty"`
}

// Start begins listening for status updates
func (s *StatusListener) Start(ctx context.Context) error {
	if s.running {
		return fmt.Errorf("status listener is already running")
	}

	s.running = true
	s.logger.InfoWithFields("Starting status listener",
		logger.String("queue", "status"),
	)

	// Start consuming status updates
	messageHandler := func(ctx context.Context, msg *queue.Message) error {
		return s.handleStatusUpdate(ctx, msg.Body, msg.Headers)
	}

	// Start the consumer in a goroutine
	go func() {
		defer func() {
			s.running = false
			close(s.done)
		}()

		if err := s.consumer.Consume(ctx, "status", messageHandler); err != nil {
			s.logger.ErrorWithFields("Status consumer error",
				logger.Err(err),
			)
		}
	}()

	s.logger.InfoWithFields("Status listener started successfully")
	return nil
}

// Stop stops the status listener
func (s *StatusListener) Stop(ctx context.Context) error {
	if !s.running {
		return fmt.Errorf("status listener is not running")
	}

	s.logger.InfoWithFields("Stopping status listener")

	// Stop the consumer
	if err := s.consumer.Close(); err != nil {
		s.logger.WarnWithFields("Error closing consumer", logger.Err(err))
	}

	// Wait for consumer to finish or timeout
	select {
	case <-s.done:
		s.logger.InfoWithFields("Status listener stopped successfully")
	case <-ctx.Done():
		s.logger.WarnWithFields("Status listener stop timeout")
		return ctx.Err()
	}

	return nil
}

// handleStatusUpdate processes a single status update message
func (s *StatusListener) handleStatusUpdate(ctx context.Context, body []byte, headers map[string]string) error {
	// Parse the message
	var statusMsg StatusUpdateMessage
	if err := json.Unmarshal(body, &statusMsg); err != nil {
		s.logger.ErrorWithFields("Failed to parse status update message",
			logger.Err(err),
			logger.String("raw_body", string(body)),
		)
		return fmt.Errorf("invalid status message format: %w", err)
	}

	// Validate the message
	if err := s.validateStatusMessage(statusMsg); err != nil {
		s.logger.WarnWithFields("Invalid status update message",
			logger.Err(err),
			logger.String("mission_id", statusMsg.MissionID),
			logger.String("soldier_id", statusMsg.SoldierID),
		)
		return fmt.Errorf("invalid status message: %w", err)
	}

	s.logger.LogMissionEvent(zapcore.InfoLevel, statusMsg.MissionID, "status_received",
		"Received status update from soldier",
		logger.String("soldier_id", statusMsg.SoldierID),
		logger.String("new_status", statusMsg.Status),
		logger.String("message", statusMsg.Message),
	)

	// Convert string status to domain status
	status := mission.Status(statusMsg.Status)
	if !status.IsValid() {
		s.logger.LogMissionEvent(zapcore.ErrorLevel, statusMsg.MissionID, "invalid_status",
			"Received invalid status from soldier",
			logger.String("soldier_id", statusMsg.SoldierID),
			logger.String("invalid_status", statusMsg.Status),
		)
		return fmt.Errorf("invalid status: %s", statusMsg.Status)
	}

	// Update mission status
	if err := s.missionService.UpdateMissionStatus(ctx, statusMsg.MissionID, status); err != nil {
		// Handle "mission not found" errors gracefully (race condition from restarts)
		if s.isMissionNotFoundError(err) {
			s.logger.LogMissionEvent(zapcore.WarnLevel, statusMsg.MissionID, "mission_not_found",
				"Mission not found for status update - likely due to commander restart",
				logger.String("soldier_id", statusMsg.SoldierID),
				logger.String("status", statusMsg.Status),
				logger.String("message", statusMsg.Message),
				logger.Err(err),
			)

			// Log the status update attempt for audit trail
			s.logger.LogMissionEvent(zapcore.InfoLevel, statusMsg.MissionID, "orphaned_status_update",
				"Received status update for unknown mission - acknowledging to prevent requeue",
				logger.String("soldier_id", statusMsg.SoldierID),
				logger.String("status", statusMsg.Status),
				logger.String("execution_id", statusMsg.ExecutionID),
				logger.String("recovery_action", "acknowledged_orphaned_message"),
			)

			// Don't return error - acknowledge the message to prevent infinite requeue
			// This handles race conditions where missions are lost due to restarts
		} else {
			// For other errors, maintain existing error handling
			s.logger.LogMissionEvent(zapcore.ErrorLevel, statusMsg.MissionID, "status_update_failed",
				"Failed to update mission status",
				logger.String("soldier_id", statusMsg.SoldierID),
				logger.String("status", statusMsg.Status),
				logger.Err(err),
			)
			return fmt.Errorf("failed to update mission status: %w", err)
		}
	} else {
		// Log successful status update
		s.logger.LogMissionEvent(zapcore.InfoLevel, statusMsg.MissionID, "status_updated",
			"Mission status updated successfully",
			logger.String("soldier_id", statusMsg.SoldierID),
			logger.String("new_status", statusMsg.Status),
			logger.String("execution_id", statusMsg.ExecutionID),
		)
	}

	// Handle special statuses
	if err := s.handleSpecialStatuses(ctx, statusMsg, status); err != nil {
		s.logger.LogMissionEvent(zapcore.WarnLevel, statusMsg.MissionID, "special_status_handling_failed",
			"Failed to handle special status logic",
			logger.String("soldier_id", statusMsg.SoldierID),
			logger.String("status", statusMsg.Status),
			logger.Err(err),
		)
		// Don't return error as the status was already updated successfully
	}

	return nil
}

// isMissionNotFoundError checks if the error is a "mission not found" error
func (s *StatusListener) isMissionNotFoundError(err error) bool {
	if err == nil {
		return false
	}

	// Check for common "not found" error patterns
	errMsg := err.Error()
	return strings.Contains(errMsg, "mission not found") ||
		strings.Contains(errMsg, "not found") ||
		strings.Contains(errMsg, "does not exist")
}

// validateStatusMessage validates the status update message
func (s *StatusListener) validateStatusMessage(msg StatusUpdateMessage) error {
	if msg.MissionID == "" {
		return fmt.Errorf("mission_id is required")
	}

	if msg.Status == "" {
		return fmt.Errorf("status is required")
	}

	if msg.SoldierID == "" {
		return fmt.Errorf("soldier_id is required")
	}

	if msg.Timestamp.IsZero() {
		return fmt.Errorf("timestamp is required")
	}

	// Validate timestamp is not too far in the future or past
	now := time.Now()
	if msg.Timestamp.After(now.Add(5*time.Minute)) || msg.Timestamp.Before(now.Add(-24*time.Hour)) {
		return fmt.Errorf("timestamp is out of acceptable range")
	}

	return nil
}

// handleSpecialStatuses handles special status-specific logic
func (s *StatusListener) handleSpecialStatuses(ctx context.Context, msg StatusUpdateMessage, status mission.Status) error {
	switch status {
	case mission.StatusInProgress:
		// Log mission start with soldier assignment
		s.logger.LogMissionEvent(zapcore.InfoLevel, msg.MissionID, "mission_started",
			"Mission execution started by soldier",
			logger.String("soldier_id", msg.SoldierID),
			logger.String("execution_id", msg.ExecutionID),
			logger.String("start_message", msg.Message),
		)

	case mission.StatusCompleted:
		// Log successful mission completion
		s.logger.LogMissionEvent(zapcore.InfoLevel, msg.MissionID, "mission_completed",
			"Mission completed successfully",
			logger.String("soldier_id", msg.SoldierID),
			logger.String("execution_id", msg.ExecutionID),
			logger.String("completion_message", msg.Message),
		)

		// Log any metadata if present
		if len(msg.Metadata) > 0 {
			s.logger.LogMissionEvent(zapcore.InfoLevel, msg.MissionID, "mission_results",
				"Mission completion results",
				logger.String("soldier_id", msg.SoldierID),
				logger.Any("results", msg.Metadata),
			)
		}

	case mission.StatusFailed:
		// Log mission failure with details
		s.logger.LogMissionEvent(zapcore.WarnLevel, msg.MissionID, "mission_failed",
			"Mission execution failed",
			logger.String("soldier_id", msg.SoldierID),
			logger.String("execution_id", msg.ExecutionID),
			logger.String("failure_reason", msg.Message),
			logger.Any("failure_metadata", msg.Metadata),
		)

	default:
		// Unknown status - this shouldn't happen due to validation
		s.logger.LogMissionEvent(zapcore.WarnLevel, msg.MissionID, "unknown_status",
			"Received unknown status from soldier",
			logger.String("soldier_id", msg.SoldierID),
			logger.String("unknown_status", string(status)),
		)
	}

	return nil
}

// IsRunning returns whether the listener is currently running
func (s *StatusListener) IsRunning() bool {
	return s.running
}

// GetStats returns listener statistics (for monitoring/health checks)
func (s *StatusListener) GetStats() map[string]interface{} {
	return map[string]interface{}{
		"running":   s.running,
		"queue":     "status",
		"component": "status_listener",
	}
}
