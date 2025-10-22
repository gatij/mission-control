package mission

type Status string

const (
	StatusQueued     Status = "QUEUED"
	StatusInProgress Status = "IN_PROGRESS"
	StatusCompleted  Status = "COMPLETED"
	StatusFailed     Status = "FAILED"
	StatusTimeout    Status = "TIMEOUT"
)

// IsValid checks if the status is one of the defined constants
func (s Status) IsValid() bool {
	switch s {
	case StatusQueued, StatusInProgress, StatusCompleted, StatusFailed, StatusTimeout:
		return true
	default:
		return false
	}
}

// CanTransitionTo defines valid state transitions based on business rules
func (s Status) CanTransitionTo(newStatus Status) bool {
	// Define valid transitions as a map for clear business rules
	validTransitions := map[Status][]Status{
		StatusQueued:     {StatusInProgress, StatusFailed},               // Can start execution or fail during queuing
		StatusInProgress: {StatusCompleted, StatusFailed, StatusTimeout}, // Can complete, fail, or timeout
		StatusCompleted:  {},                                             // Terminal state - no further transitions
		StatusFailed:     {},                                             // Terminal state - no further transitions
		StatusTimeout:    {},                                             // Terminal state - no further transitions
	}

	allowedTransitions, exists := validTransitions[s]
	if !exists {
		return false
	}

	// Check if the new status is in the allowed transitions
	for _, allowed := range allowedTransitions {
		if newStatus == allowed {
			return true
		}
	}
	return false
}

// String returns the string representation of the status
func (s Status) String() string {
	return string(s)
}
