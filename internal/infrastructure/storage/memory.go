package storage

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"mission-control/internal/domain/auth"
	"mission-control/internal/domain/mission"
	"mission-control/internal/infrastructure/logger"
)

// MemoryStorage implements Storage interface using in-memory storage
type MemoryStorage struct {
	missions      map[string]*mission.Mission
	authSessions  map[string]*auth.AuthSession
	logger        *logger.Logger
	missionsMutex sync.RWMutex
	authMutex     sync.RWMutex
	closed        bool
}

// NewMemoryStorage creates a new in-memory storage instance
func NewMemoryStorage(log *logger.Logger) Storage {
	return &MemoryStorage{
		missions:      make(map[string]*mission.Mission),
		authSessions:  make(map[string]*auth.AuthSession),
		logger:        log,
		missionsMutex: sync.RWMutex{},
		authMutex:     sync.RWMutex{},
		closed:        false,
	}
}

// Missions returns the mission repository
func (s *MemoryStorage) Missions() MissionRepository {
	return &MemoryMissionRepository{
		storage: s,
		logger:  s.logger,
	}
}

// Tokens returns the token repository
func (s *MemoryStorage) Tokens() TokenRepository {
	return &MemoryTokenRepository{
		storage: s,
		logger:  s.logger,
	}
}

// Health checks if the storage is healthy
func (s *MemoryStorage) Health(ctx context.Context) error {
	if s.closed {
		return fmt.Errorf("storage is closed")
	}
	return nil
}

// Close closes the storage
func (s *MemoryStorage) Close() error {
	s.missionsMutex.Lock()
	s.authMutex.Lock()
	defer s.missionsMutex.Unlock()
	defer s.authMutex.Unlock()

	s.closed = true
	s.logger.InfoWithFields("In-memory storage closed")
	return nil
}

// MemoryMissionRepository implements MissionRepository using the shared storage
type MemoryMissionRepository struct {
	storage *MemoryStorage
	logger  *logger.Logger
}

// Store saves a mission to memory
func (r *MemoryMissionRepository) Store(ctx context.Context, missionObj *mission.Mission) error {
	if missionObj == nil {
		return fmt.Errorf("mission cannot be nil")
	}

	r.storage.missionsMutex.Lock()
	defer r.storage.missionsMutex.Unlock()

	if r.storage.closed {
		return fmt.Errorf("storage is closed")
	}

	// Create a copy to avoid shared reference issues
	missionCopy := *missionObj
	r.storage.missions[missionObj.ID] = &missionCopy

	r.logger.DebugWithFields("Mission stored in memory",
		logger.String("mission_id", missionObj.ID),
		logger.String("status", string(missionObj.Status)),
	)

	return nil
}

// Get retrieves a mission by ID
func (r *MemoryMissionRepository) Get(ctx context.Context, missionID string) (*mission.Mission, error) {
	if missionID == "" {
		return nil, fmt.Errorf("mission ID cannot be empty")
	}

	r.storage.missionsMutex.RLock()
	defer r.storage.missionsMutex.RUnlock()

	if r.storage.closed {
		return nil, fmt.Errorf("storage is closed")
	}

	missionObj, exists := r.storage.missions[missionID]
	if !exists {
		return nil, fmt.Errorf("mission not found: %s", missionID)
	}

	// Return a copy to avoid shared reference issues
	missionCopy := *missionObj
	return &missionCopy, nil
}

// UpdateStatus updates the status of a mission
func (r *MemoryMissionRepository) UpdateStatus(ctx context.Context, missionID string, status mission.Status) error {
	if missionID == "" {
		return fmt.Errorf("mission ID cannot be empty")
	}

	r.storage.missionsMutex.Lock()
	defer r.storage.missionsMutex.Unlock()

	if r.storage.closed {
		return fmt.Errorf("storage is closed")
	}

	missionObj, exists := r.storage.missions[missionID]
	if !exists {
		return fmt.Errorf("mission not found: %s", missionID)
	}

	// Validate status transition
	if !missionObj.Status.CanTransitionTo(status) {
		return fmt.Errorf("invalid status transition from %s to %s",
			missionObj.Status, status)
	}

	missionObj.Status = status
	missionObj.UpdatedAt = time.Now()

	r.logger.DebugWithFields("Mission status updated",
		logger.String("mission_id", missionID),
		logger.String("new_status", string(status)),
	)

	return nil
}

// List retrieves missions with optional filtering
func (r *MemoryMissionRepository) List(ctx context.Context, filters MissionFilters) ([]*mission.Mission, error) {
	r.storage.missionsMutex.RLock()
	defer r.storage.missionsMutex.RUnlock()

	if r.storage.closed {
		return nil, fmt.Errorf("storage is closed")
	}

	var results []*mission.Mission

	// Filter missions
	for _, missionObj := range r.storage.missions {
		if r.matchesFilters(missionObj, filters) {
			// Create copy to avoid shared reference issues
			missionCopy := *missionObj
			results = append(results, &missionCopy)
		}
	}

	// Sort by creation time (newest first)
	sort.Slice(results, func(i, j int) bool {
		return results[i].CreatedAt.After(results[j].CreatedAt)
	})

	// Apply limit and offset
	total := len(results)
	start := 0
	end := total

	if filters.Offset != nil {
		start = *filters.Offset
		if start > total {
			start = total
		}
	}

	if filters.Limit != nil {
		requestedEnd := start + *filters.Limit
		if requestedEnd < end {
			end = requestedEnd
		}
	}

	if start >= total {
		return []*mission.Mission{}, nil
	}

	return results[start:end], nil
}

// matchesFilters checks if a mission matches the given filters
func (r *MemoryMissionRepository) matchesFilters(missionObj *mission.Mission, filters MissionFilters) bool {
	if filters.Status != nil && missionObj.Status != *filters.Status {
		return false
	}

	if filters.CreatedAfter != nil && !missionObj.CreatedAt.After(*filters.CreatedAfter) {
		return false
	}

	if filters.CreatedBefore != nil && !missionObj.CreatedAt.Before(*filters.CreatedBefore) {
		return false
	}

	return true
}

// Delete removes a mission from memory
func (r *MemoryMissionRepository) Delete(ctx context.Context, missionID string) error {
	if missionID == "" {
		return fmt.Errorf("mission ID cannot be empty")
	}

	r.storage.missionsMutex.Lock()
	defer r.storage.missionsMutex.Unlock()

	if r.storage.closed {
		return fmt.Errorf("storage is closed")
	}

	if _, exists := r.storage.missions[missionID]; !exists {
		return fmt.Errorf("mission not found: %s", missionID)
	}

	delete(r.storage.missions, missionID)

	r.logger.DebugWithFields("Mission deleted from memory",
		logger.String("mission_id", missionID),
	)

	return nil
}

// Health checks if the repository is healthy
func (r *MemoryMissionRepository) Health(ctx context.Context) error {
	return r.storage.Health(ctx)
}

// Close closes the repository (no-op for in-memory)
func (r *MemoryMissionRepository) Close() error {
	return nil
}

// MemoryTokenRepository implements TokenRepository using the shared storage
type MemoryTokenRepository struct {
	storage *MemoryStorage
	logger  *logger.Logger
}

// Store saves a token to memory with expiration
func (r *MemoryTokenRepository) Store(ctx context.Context, soldierID string, token string, expiration time.Duration) error {
	if soldierID == "" {
		return fmt.Errorf("soldier ID cannot be empty")
	}
	if token == "" {
		return fmt.Errorf("token cannot be empty")
	}

	r.storage.authMutex.Lock()
	defer r.storage.authMutex.Unlock()

	if r.storage.closed {
		return fmt.Errorf("storage is closed")
	}

	// Create auth session
	session := &auth.AuthSession{
		SoldierID: soldierID,
		Token:     token,
		IssuedAt:  time.Now(),
		ExpiresAt: time.Now().Add(expiration),
	}

	r.storage.authSessions[soldierID] = session

	r.logger.DebugWithFields("Token stored in memory",
		logger.String("soldier_id", soldierID),
		logger.Time("expires_at", session.ExpiresAt),
	)

	return nil
}

// Get retrieves a token by soldier ID
func (r *MemoryTokenRepository) Get(ctx context.Context, soldierID string) (string, error) {
	if soldierID == "" {
		return "", fmt.Errorf("soldier ID cannot be empty")
	}

	r.storage.authMutex.RLock()
	defer r.storage.authMutex.RUnlock()

	if r.storage.closed {
		return "", fmt.Errorf("storage is closed")
	}

	session, exists := r.storage.authSessions[soldierID]
	if !exists {
		return "", fmt.Errorf("token not found for soldier: %s", soldierID)
	}

	// Check expiration
	if time.Now().After(session.ExpiresAt) {
		// Clean up expired session
		r.storage.authMutex.RUnlock()
		r.storage.authMutex.Lock()
		delete(r.storage.authSessions, soldierID)
		r.storage.authMutex.Unlock()
		r.storage.authMutex.RLock()

		return "", fmt.Errorf("token expired for soldier: %s", soldierID)
	}

	return session.Token, nil
}

// Delete removes an auth session from memory
func (r *MemoryTokenRepository) Delete(ctx context.Context, soldierID string) error {
	if soldierID == "" {
		return fmt.Errorf("soldier ID cannot be empty")
	}

	r.storage.authMutex.Lock()
	defer r.storage.authMutex.Unlock()

	if r.storage.closed {
		return fmt.Errorf("storage is closed")
	}

	delete(r.storage.authSessions, soldierID)

	r.logger.DebugWithFields("Auth session deleted from memory",
		logger.String("soldier_id", soldierID),
	)

	return nil
}

// IsValid checks if a token is valid for a soldier
func (r *MemoryTokenRepository) IsValid(ctx context.Context, soldierID, token string) (bool, error) {
	storedToken, err := r.Get(ctx, soldierID)
	if err != nil {
		return false, err
	}

	return storedToken == token, nil
}

// ListActiveSessions returns all active auth sessions
func (r *MemoryTokenRepository) ListActiveSessions(ctx context.Context) ([]*auth.AuthSession, error) {
	r.storage.authMutex.RLock()
	defer r.storage.authMutex.RUnlock()

	if r.storage.closed {
		return nil, fmt.Errorf("storage is closed")
	}

	var sessions []*auth.AuthSession
	now := time.Now()

	for soldierID, session := range r.storage.authSessions {
		if now.Before(session.ExpiresAt) {
			// Create copy to avoid shared reference issues
			sessionCopy := *session
			sessions = append(sessions, &sessionCopy)
		} else {
			// Mark for cleanup (we'll clean up expired sessions)
			r.storage.authMutex.RUnlock()
			r.storage.authMutex.Lock()
			delete(r.storage.authSessions, soldierID)
			r.storage.authMutex.Unlock()
			r.storage.authMutex.RLock()
		}
	}

	return sessions, nil
}

// Health checks if the repository is healthy
func (r *MemoryTokenRepository) Health(ctx context.Context) error {
	return r.storage.Health(ctx)
}

// Close closes the repository (no-op for in-memory)
func (r *MemoryTokenRepository) Close() error {
	return nil
}

// CleanupExpiredSessions removes expired sessions from memory (utility function)
func (r *MemoryTokenRepository) CleanupExpiredSessions() int {
	r.storage.authMutex.Lock()
	defer r.storage.authMutex.Unlock()

	if r.storage.closed {
		return 0
	}

	now := time.Now()
	cleaned := 0

	for soldierID, session := range r.storage.authSessions {
		if now.After(session.ExpiresAt) {
			delete(r.storage.authSessions, soldierID)
			cleaned++
		}
	}

	if cleaned > 0 {
		r.logger.DebugWithFields("Cleaned up expired auth sessions",
			logger.Int("cleaned_count", cleaned),
		)
	}

	return cleaned
}
