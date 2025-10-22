package mission

import (
	"errors"
	"fmt"
	"time"
)

type Mission struct {
	ID         string
	Type       string
	Priority   int
	Parameters map[string]string
	CreatedAt  time.Time
	UpdatedAt  time.Time
	Deadline   *time.Time
	Status     Status
}

// Domain errors - these represent business rule violations
var (
	ErrInvalidStatusTransition = errors.New("invalid status transition")
	ErrMissionExpired          = errors.New("mission has expired")
	ErrMissionAlreadyComplete  = errors.New("mission is already complete")
)

// NewMission creates a new mission with initial QUEUED status
func NewMission(id, missionType string, priority int, parameters map[string]string) *Mission {
	now := time.Now()
	return &Mission{
		ID:         id,
		Type:       missionType,
		Priority:   priority,
		Parameters: parameters,
		CreatedAt:  now,
		UpdatedAt:  now,
		Status:     StatusQueued,
		Deadline:   nil, // Can be set later if needed
	}
}

// CanBeExecuted checks if the mission is ready for execution
func (m *Mission) CanBeExecuted() bool {
	// Mission can be executed if:
	// 1. Status is QUEUED (not already in progress or complete)
	// 2. Mission has not expired
	// 3. Mission has valid parameters
	return m.Status == StatusQueued && !m.IsExpired() && m.hasValidParameters()
}

// UpdateStatus changes the mission status following business rules
func (m *Mission) UpdateStatus(newStatus Status) error {
	// Validate the new status
	if !newStatus.IsValid() {
		return fmt.Errorf("invalid status: %s", newStatus)
	}

	// Check if transition is allowed
	if !m.Status.CanTransitionTo(newStatus) {
		return fmt.Errorf("%w: cannot transition from %s to %s",
			ErrInvalidStatusTransition, m.Status, newStatus)
	}

	// Check if mission has expired (can't update expired missions)
	if m.IsExpired() {
		return fmt.Errorf("%w: cannot update status of expired mission", ErrMissionExpired)
	}

	// Update the status
	m.Status = newStatus
	return nil
}

// IsExpired checks if the mission has passed its deadline
func (m *Mission) IsExpired() bool {
	if m.Deadline == nil {
		return false // No deadline means never expires
	}
	return time.Now().After(*m.Deadline)
}

// SetDeadline sets a deadline for the mission
func (m *Mission) SetDeadline(deadline time.Time) error {
	if deadline.Before(time.Now()) {
		return errors.New("deadline cannot be in the past")
	}
	m.Deadline = &deadline
	return nil
}

// GetExecutionDuration returns how long the mission has been in progress
func (m *Mission) GetExecutionDuration() time.Duration {
	if m.Status != StatusInProgress {
		return 0
	}
	return time.Since(m.CreatedAt)
}

// IsTerminal returns true if the mission is in a final state
func (m *Mission) IsTerminal() bool {
	return m.Status == StatusCompleted || m.Status == StatusFailed || m.Status == StatusTimeout
}

// hasValidParameters checks if the mission has required parameters
func (m *Mission) hasValidParameters() bool {
	// Basic validation - ensure we have some parameters
	// In a real system, this would validate based on mission type
	return len(m.Parameters) > 0 && m.Type != ""
}
