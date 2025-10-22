package services

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"mission-control/internal/domain/mission"
	"mission-control/internal/infrastructure/logger"
	"mission-control/internal/infrastructure/queue"
	"mission-control/internal/infrastructure/storage"

	"go.uber.org/zap/zapcore"
)

// MissionService handles mission business logic
type MissionService struct {
	storage   storage.Storage
	publisher queue.Publisher
	logger    *logger.Logger
}

// NewMissionService creates a new mission service
func NewMissionService(storage storage.Storage, publisher queue.Publisher, logger *logger.Logger) *MissionService {
	return &MissionService{
		storage:   storage,
		publisher: publisher,
		logger:    logger,
	}
}

// CreateMissionRequest represents a request to create a mission
type CreateMissionRequest struct {
	Type       string            `json:"type" validate:"required"`
	Priority   int               `json:"priority" validate:"min=1,max=10"`
	Parameters map[string]string `json:"parameters" validate:"required"`
	Deadline   *time.Time        `json:"deadline,omitempty"`
}

// CreateMissionResponse represents the response after creating a mission
type CreateMissionResponse struct {
	MissionID string    `json:"mission_id"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}

// MissionStatusResponse represents mission status information
type MissionStatusResponse struct {
	MissionID  string            `json:"mission_id"`
	Type       string            `json:"type"`
	Priority   int               `json:"priority"`
	Status     string            `json:"status"`
	CreatedAt  time.Time         `json:"created_at"`
	Deadline   *time.Time        `json:"deadline,omitempty"`
	Parameters map[string]string `json:"parameters"`
}

// CreateMission creates a new mission and queues it for execution
func (s *MissionService) CreateMission(ctx context.Context, req CreateMissionRequest) (*CreateMissionResponse, error) {
	// Validate request
	if err := s.validateCreateMissionRequest(req); err != nil {
		return nil, fmt.Errorf("invalid mission request: %w", err)
	}

	// Generate unique mission ID
	missionID := s.generateMissionID()

	// Create mission domain object
	missionObj := mission.NewMission(missionID, req.Type, req.Priority, req.Parameters)

	// Set deadline if provided
	if req.Deadline != nil {
		if err := missionObj.SetDeadline(*req.Deadline); err != nil {
			return nil, fmt.Errorf("invalid deadline: %w", err)
		}
	}

	// Store mission
	if err := s.storage.Missions().Store(ctx, missionObj); err != nil {
		s.logger.LogMissionEvent(zapcore.ErrorLevel, missionID, "storage_failed",
			"Failed to store mission",
			logger.Err(err),
		)
		return nil, fmt.Errorf("failed to store mission: %w", err)
	}

	// Queue mission for execution
	if err := s.queueMission(ctx, missionObj); err != nil {
		s.logger.LogMissionEvent(zapcore.ErrorLevel, missionID, "queue_failed",
			"Failed to queue mission",
			logger.Err(err),
		)
		return nil, fmt.Errorf("failed to queue mission: %w", err)
	}

	s.logger.LogMissionEvent(zapcore.InfoLevel, missionID, "mission_created",
		"Mission created and queued successfully",
		logger.String("type", req.Type),
		logger.Int("priority", req.Priority),
	)

	return &CreateMissionResponse{
		MissionID: missionID,
		Status:    string(mission.StatusQueued),
		CreatedAt: missionObj.CreatedAt,
	}, nil
}

// GetMissionStatus retrieves the current status of a mission
func (s *MissionService) GetMissionStatus(ctx context.Context, missionID string) (*MissionStatusResponse, error) {
	if missionID == "" {
		return nil, fmt.Errorf("mission ID cannot be empty")
	}

	// Retrieve mission from storage
	missionObj, err := s.storage.Missions().Get(ctx, missionID)
	if err != nil {
		s.logger.LogMissionEvent(zapcore.WarnLevel, missionID, "get_failed",
			"Failed to retrieve mission",
			logger.Err(err),
		)
		return nil, fmt.Errorf("mission not found: %w", err)
	}

	return &MissionStatusResponse{
		MissionID:  missionObj.ID,
		Type:       missionObj.Type,
		Priority:   missionObj.Priority,
		Status:     string(missionObj.Status),
		CreatedAt:  missionObj.CreatedAt,
		Deadline:   missionObj.Deadline,
		Parameters: missionObj.Parameters,
	}, nil
}

// ListMissions retrieves missions with optional filtering
func (s *MissionService) ListMissions(ctx context.Context, filters storage.MissionFilters) ([]*MissionStatusResponse, error) {
	missions, err := s.storage.Missions().List(ctx, filters)
	if err != nil {
		s.logger.ErrorWithFields("Failed to list missions", logger.Err(err))
		return nil, fmt.Errorf("failed to list missions: %w", err)
	}

	responses := make([]*MissionStatusResponse, len(missions))
	for i, missionObj := range missions {
		responses[i] = &MissionStatusResponse{
			MissionID:  missionObj.ID,
			Type:       missionObj.Type,
			Priority:   missionObj.Priority,
			Status:     string(missionObj.Status),
			CreatedAt:  missionObj.CreatedAt,
			Deadline:   missionObj.Deadline,
			Parameters: missionObj.Parameters,
		}
	}

	return responses, nil
}

// UpdateMissionStatus updates the status of a mission (called by status queue listener)
func (s *MissionService) UpdateMissionStatus(ctx context.Context, missionID string, status mission.Status) error {
	if missionID == "" {
		return fmt.Errorf("mission ID cannot be empty")
	}

	// Update status in storage
	if err := s.storage.Missions().UpdateStatus(ctx, missionID, status); err != nil {
		s.logger.LogMissionEvent(zapcore.ErrorLevel, missionID, "status_update_failed",
			"Failed to update mission status",
			logger.String("new_status", string(status)),
			logger.Err(err),
		)
		return fmt.Errorf("failed to update mission status: %w", err)
	}

	s.logger.LogMissionEvent(zapcore.InfoLevel, missionID, "status_updated",
		"Mission status updated successfully",
		logger.String("new_status", string(status)),
	)

	return nil
}

// CancelMission cancels a mission if it's still queued
func (s *MissionService) CancelMission(ctx context.Context, missionID string) error {
	if missionID == "" {
		return fmt.Errorf("mission ID cannot be empty")
	}

	// Get current mission
	missionObj, err := s.storage.Missions().Get(ctx, missionID)
	if err != nil {
		return fmt.Errorf("mission not found: %w", err)
	}

	// Check if mission can be cancelled
	if missionObj.IsTerminal() {
		return fmt.Errorf("mission is already in terminal state: %s", missionObj.Status)
	}

	if missionObj.Status != mission.StatusQueued {
		return fmt.Errorf("cannot cancel mission in status: %s", missionObj.Status)
	}

	// Update status to failed (representing cancellation)
	if err := s.UpdateMissionStatus(ctx, missionID, mission.StatusFailed); err != nil {
		return fmt.Errorf("failed to cancel mission: %w", err)
	}

	s.logger.LogMissionEvent(zapcore.InfoLevel, missionID, "mission_cancelled",
		"Mission cancelled successfully")

	return nil
}

// Private helper methods

// validateCreateMissionRequest validates the create mission request
func (s *MissionService) validateCreateMissionRequest(req CreateMissionRequest) error {
	if req.Type == "" {
		return fmt.Errorf("mission type is required")
	}

	if req.Priority < 1 || req.Priority > 10 {
		return fmt.Errorf("priority must be between 1 and 10")
	}

	if len(req.Parameters) == 0 {
		return fmt.Errorf("mission parameters are required")
	}

	if req.Deadline != nil && req.Deadline.Before(time.Now()) {
		return fmt.Errorf("deadline cannot be in the past")
	}

	return nil
}

// generateMissionID generates a unique mission ID
func (s *MissionService) generateMissionID() string {
	return fmt.Sprintf("mission_%d", time.Now().UnixNano())
}

// queueMission publishes a mission to the orders queue
func (s *MissionService) queueMission(ctx context.Context, missionObj *mission.Mission) error {
	// Create message payload
	message := map[string]interface{}{
		"mission_id": missionObj.ID,
		"type":       missionObj.Type,
		"priority":   missionObj.Priority,
		"parameters": missionObj.Parameters,
		"deadline":   missionObj.Deadline,
		"created_at": missionObj.CreatedAt,
	}

	// Serialize to JSON
	messageBytes, err := json.Marshal(message)
	if err != nil {
		return fmt.Errorf("failed to serialize mission: %w", err)
	}

	// Create headers
	headers := map[string]string{
		"mission_id":   missionObj.ID,
		"mission_type": missionObj.Type,
		"priority":     fmt.Sprintf("%d", missionObj.Priority),
		"created_at":   missionObj.CreatedAt.Format(time.RFC3339),
	}

	// Publish to orders queue
	if err := s.publisher.Publish(ctx, "orders", messageBytes, headers); err != nil {
		return fmt.Errorf("failed to publish mission to queue: %w", err)
	}

	return nil
}
