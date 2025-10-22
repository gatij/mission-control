package storage

import (
	"context"
	"time"

	"mission-control/internal/domain/mission"
)

// MissionRepository defines the interface for mission storage operations
type MissionRepository interface {
	// Store saves a mission to storage
	Store(ctx context.Context, mission *mission.Mission) error

	// Get retrieves a mission by ID
	Get(ctx context.Context, missionID string) (*mission.Mission, error)

	// UpdateStatus updates the status of a mission
	UpdateStatus(ctx context.Context, missionID string, status mission.Status) error

	// List retrieves missions with optional filtering
	List(ctx context.Context, filters MissionFilters) ([]*mission.Mission, error)

	// Delete removes a mission from storage
	Delete(ctx context.Context, missionID string) error

	// Health checks if the storage is healthy
	Health(ctx context.Context) error

	// Close closes any underlying connections
	Close() error
}

// MissionFilters defines filter options for listing missions
type MissionFilters struct {
	Status        *mission.Status `json:"status,omitempty"`
	CreatedBy     *string         `json:"created_by,omitempty"`
	CreatedAfter  *time.Time      `json:"created_after,omitempty"`
	CreatedBefore *time.Time      `json:"created_before,omitempty"`
	Limit         *int            `json:"limit,omitempty"`
	Offset        *int            `json:"offset,omitempty"`
}

// TokenRepository defines the interface for authentication token storage
type TokenRepository interface {
	// Store saves a token to storage with expiration
	Store(ctx context.Context, soldierID string, token string, expiration time.Duration) error

	// Get retrieves a token by soldier ID
	Get(ctx context.Context, soldierID string) (string, error)

	// Delete removes a token from storage
	Delete(ctx context.Context, soldierID string) error

	// IsValid checks if a token is valid for a soldier
	IsValid(ctx context.Context, soldierID, token string) (bool, error)

	// Health checks if the storage is healthy
	Health(ctx context.Context) error

	// Close closes any underlying connections
	Close() error
}

// StorageConfig holds storage configuration
type StorageConfig struct {
	Type             string        `json:"type"`              // memory, redis
	ConnectionString string        `json:"connection_string"` // Redis connection string
	Database         int           `json:"database"`          // Redis database number
	Password         string        `json:"password"`          // Redis password
	MaxRetries       int           `json:"max_retries"`       // Connection retry attempts
	RetryDelay       time.Duration `json:"retry_delay"`       // Delay between retries
	DialTimeout      time.Duration `json:"dial_timeout"`      // Connection timeout
	ReadTimeout      time.Duration `json:"read_timeout"`      // Read timeout
	WriteTimeout     time.Duration `json:"write_timeout"`     // Write timeout
	PoolSize         int           `json:"pool_size"`         // Connection pool size
}

// Storage combines both repositories
type Storage interface {
	Missions() MissionRepository
	Tokens() TokenRepository
	Health(ctx context.Context) error
	Close() error
}
