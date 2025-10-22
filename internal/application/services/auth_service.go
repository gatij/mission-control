package services

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sync"
	"time"

	"mission-control/internal/domain/auth"
	"mission-control/internal/infrastructure/logger"
	"mission-control/internal/infrastructure/storage"

	"go.uber.org/zap/zapcore"
)

// AuthService handles authentication and token management
type AuthService struct {
	storage        storage.Storage
	logger         *logger.Logger
	tokenConfig    TokenConfig
	activeSessions map[string]*ActiveSession
	mu             sync.RWMutex

	// Token rotation
	rotationTicker *time.Ticker
	stopRotation   chan struct{}
	rotationActive bool
}

// TokenConfig holds token configuration
type TokenConfig struct {
	TokenLifetime     time.Duration
	RotationInterval  time.Duration
	SecretKey         string
	Issuer            string
	MaxActiveSessions int
}

// ActiveSession represents an active authentication session
type ActiveSession struct {
	SoldierID    string
	Token        *auth.Token
	CreatedAt    time.Time
	LastUsed     time.Time
	RefreshCount int
	UserAgent    string
	RemoteIP     string
}

// AuthRequest represents an authentication request
type AuthRequest struct {
	SoldierID string `json:"soldier_id" validate:"required"`
	UserAgent string `json:"user_agent,omitempty"`
	RemoteIP  string `json:"remote_ip,omitempty"`
}

// AuthResponse represents an authentication response
type AuthResponse struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
	TokenType string    `json:"token_type"`
	SoldierID string    `json:"soldier_id"`
}

// TokenRefreshResponse represents a token refresh response
type TokenRefreshResponse struct {
	NewToken    string    `json:"new_token"`
	ExpiresAt   time.Time `json:"expires_at"`
	RefreshedAt time.Time `json:"refreshed_at"`
}

// NewAuthService creates a new authentication service
func NewAuthService(storage storage.Storage, logger *logger.Logger, config TokenConfig) *AuthService {
	return &AuthService{
		storage:        storage,
		logger:         logger,
		tokenConfig:    config,
		activeSessions: make(map[string]*ActiveSession),
		stopRotation:   make(chan struct{}),
	}
}

// Start begins the authentication service and token rotation
func (s *AuthService) Start(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.rotationActive {
		return fmt.Errorf("auth service is already running")
	}

	s.logger.InfoWithFields("Starting authentication service",
		logger.Duration("token_lifetime", s.tokenConfig.TokenLifetime),
		logger.Duration("rotation_interval", s.tokenConfig.RotationInterval),
	)

	// Start token rotation
	s.rotationTicker = time.NewTicker(s.tokenConfig.RotationInterval)
	s.rotationActive = true

	go s.tokenRotationLoop(ctx)

	s.logger.InfoWithFields("Authentication service started successfully")
	return nil
}

// Stop stops the authentication service
func (s *AuthService) Stop() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.rotationActive {
		return fmt.Errorf("auth service is not running")
	}

	s.logger.InfoWithFields("Stopping authentication service")

	// Stop rotation
	close(s.stopRotation)
	s.rotationTicker.Stop()
	s.rotationActive = false

	// Clear active sessions
	sessionCount := len(s.activeSessions)
	s.activeSessions = make(map[string]*ActiveSession)

	s.logger.InfoWithFields("Authentication service stopped",
		logger.Int("cleared_sessions", sessionCount),
	)

	return nil
}

// Authenticate creates a new authentication token for a soldier
func (s *AuthService) Authenticate(ctx context.Context, req AuthRequest) (*AuthResponse, error) {
	if req.SoldierID == "" {
		return nil, fmt.Errorf("soldier_id is required")
	}

	// Check if soldier exists (in a real system, this would validate credentials)
	if !s.isValidSoldier(req.SoldierID) {
		s.logger.LogAuthEvent(zapcore.WarnLevel, req.SoldierID, "auth_failed",
			"Invalid soldier ID attempted authentication",
			logger.String("remote_ip", req.RemoteIP),
			logger.String("user_agent", req.UserAgent),
		)
		return nil, fmt.Errorf("invalid soldier credentials")
	}

	// Generate new token
	tokenValue, err := s.generateSecureToken()
	if err != nil {
		s.logger.LogAuthEvent(zapcore.ErrorLevel, req.SoldierID, "token_generation_failed",
			"Failed to generate authentication token",
			logger.Err(err),
		)
		return nil, fmt.Errorf("failed to generate token: %w", err)
	}

	// Create token object
	token := auth.NewTokenWithLifetime(tokenValue, req.SoldierID, s.tokenConfig.TokenLifetime)

	// Store token in storage
	if err := s.storage.Tokens().Store(ctx, req.SoldierID, tokenValue, s.tokenConfig.TokenLifetime); err != nil {
		s.logger.LogAuthEvent(zapcore.ErrorLevel, req.SoldierID, "token_storage_failed",
			"Failed to store authentication token",
			logger.Err(err),
		)
		return nil, fmt.Errorf("failed to store token: %w", err)
	}

	// Create active session
	session := &ActiveSession{
		SoldierID:    req.SoldierID,
		Token:        token,
		CreatedAt:    time.Now(),
		LastUsed:     time.Now(),
		RefreshCount: 0,
		UserAgent:    req.UserAgent,
		RemoteIP:     req.RemoteIP,
	}

	// Store session (use soldier ID as key for simplicity)
	s.mu.Lock()
	s.activeSessions[req.SoldierID] = session
	// Clean up old sessions if needed
	s.cleanupOldSessions()
	s.mu.Unlock()

	s.logger.LogAuthEvent(zapcore.InfoLevel, req.SoldierID, "auth_success",
		"Soldier authenticated successfully",
		logger.String("expires_at", token.ExpiresAt.Format(time.RFC3339)),
		logger.String("remote_ip", req.RemoteIP),
	)

	return &AuthResponse{
		Token:     token.Value,
		ExpiresAt: token.ExpiresAt,
		TokenType: "Bearer",
		SoldierID: req.SoldierID,
	}, nil
}

// ValidateToken validates an authentication token
func (s *AuthService) ValidateToken(ctx context.Context, soldierID, tokenValue string) (*auth.Token, error) {
	if tokenValue == "" {
		return nil, fmt.Errorf("token is required")
	}
	if soldierID == "" {
		return nil, fmt.Errorf("soldier_id is required")
	}

	// Check token validity in storage
	valid, err := s.storage.Tokens().IsValid(ctx, soldierID, tokenValue)
	if err != nil {
		s.logger.LogAuthEvent(zapcore.WarnLevel, soldierID, "token_validation_error",
			"Error validating token",
			logger.Err(err),
		)
		return nil, fmt.Errorf("token validation error: %w", err)
	}

	if !valid {
		s.logger.LogAuthEvent(zapcore.WarnLevel, soldierID, "token_invalid",
			"Invalid token provided",
		)
		return nil, fmt.Errorf("invalid token")
	}

	// Get stored token value to create token object
	storedToken, err := s.storage.Tokens().Get(ctx, soldierID)
	if err != nil {
		return nil, fmt.Errorf("failed to get stored token: %w", err)
	}

	// Create token object (we don't have expiry from storage, so use config)
	token := auth.NewTokenWithLifetime(storedToken, soldierID, s.tokenConfig.TokenLifetime)

	// Update last used time in session
	s.updateSessionLastUsed(soldierID)

	s.logger.LogAuthEvent(zapcore.InfoLevel, soldierID, "token_validated",
		"Token validated successfully",
	)

	return token, nil
}

// RefreshToken creates a new token for an existing session
func (s *AuthService) RefreshToken(ctx context.Context, soldierID string) (*TokenRefreshResponse, error) {
	// Check if soldier has an active session
	s.mu.RLock()
	session, exists := s.activeSessions[soldierID]
	s.mu.RUnlock()

	if !exists {
		return nil, fmt.Errorf("no active session for soldier")
	}

	// Generate new token
	newTokenValue, err := s.generateSecureToken()
	if err != nil {
		return nil, fmt.Errorf("failed to generate new token: %w", err)
	}

	// Create new token object
	newToken := auth.NewTokenWithLifetime(newTokenValue, soldierID, s.tokenConfig.TokenLifetime)

	// Store new token (this will overwrite the old one)
	if err := s.storage.Tokens().Store(ctx, soldierID, newTokenValue, s.tokenConfig.TokenLifetime); err != nil {
		return nil, fmt.Errorf("failed to store new token: %w", err)
	}

	// Update session
	s.mu.Lock()
	session.Token = newToken
	session.RefreshCount++
	session.LastUsed = time.Now()
	s.mu.Unlock()

	s.logger.LogAuthEvent(zapcore.InfoLevel, soldierID, "token_refreshed",
		"Token refreshed successfully",
		logger.Int("refresh_count", session.RefreshCount),
	)

	return &TokenRefreshResponse{
		NewToken:    newToken.Value,
		ExpiresAt:   newToken.ExpiresAt,
		RefreshedAt: time.Now(),
	}, nil
}

// RevokeToken revokes an authentication token
func (s *AuthService) RevokeToken(ctx context.Context, soldierID string) error {
	// Delete token from storage
	if err := s.storage.Tokens().Delete(ctx, soldierID); err != nil {
		return fmt.Errorf("failed to delete token: %w", err)
	}

	// Remove from active sessions
	s.mu.Lock()
	delete(s.activeSessions, soldierID)
	s.mu.Unlock()

	s.logger.LogAuthEvent(zapcore.InfoLevel, soldierID, "token_revoked",
		"Token revoked successfully",
	)

	return nil
}

// GetActiveSessions returns information about active sessions
func (s *AuthService) GetActiveSessions() map[string]*ActiveSession {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make(map[string]*ActiveSession)
	for k, v := range s.activeSessions {
		result[k] = &ActiveSession{
			SoldierID:    v.SoldierID,
			Token:        v.Token,
			CreatedAt:    v.CreatedAt,
			LastUsed:     v.LastUsed,
			RefreshCount: v.RefreshCount,
			UserAgent:    v.UserAgent,
			RemoteIP:     v.RemoteIP,
		}
	}
	return result
}

// Private helper methods

// tokenRotationLoop handles automatic token rotation
func (s *AuthService) tokenRotationLoop(ctx context.Context) {
	s.logger.InfoWithFields("Token rotation loop started",
		logger.Duration("interval", s.tokenConfig.RotationInterval),
	)

	for {
		select {
		case <-s.rotationTicker.C:
			s.performTokenRotation(ctx)
		case <-s.stopRotation:
			s.logger.InfoWithFields("Token rotation loop stopped")
			return
		case <-ctx.Done():
			s.logger.InfoWithFields("Token rotation loop context cancelled")
			return
		}
	}
}

// performTokenRotation rotates tokens for active sessions
func (s *AuthService) performTokenRotation(ctx context.Context) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.logger.InfoWithFields("Performing token rotation",
		logger.Int("active_sessions", len(s.activeSessions)),
	)

	rotatedCount := 0
	errorCount := 0

	for soldierID, session := range s.activeSessions {
		// Only rotate tokens that are close to expiry or old enough
		timeUntilExpiry := time.Until(session.Token.ExpiresAt)
		sessionAge := time.Since(session.CreatedAt)

		if timeUntilExpiry < s.tokenConfig.RotationInterval*2 ||
			sessionAge > s.tokenConfig.TokenLifetime/2 {

			// Generate new token
			newTokenValue, err := s.generateSecureToken()
			if err != nil {
				s.logger.LogAuthEvent(zapcore.ErrorLevel, soldierID, "rotation_failed",
					"Failed to generate token during rotation",
					logger.Err(err),
				)
				errorCount++
				continue
			}

			// Create new token object
			newToken := auth.NewTokenWithLifetime(newTokenValue, soldierID, s.tokenConfig.TokenLifetime)

			// Store new token
			if err := s.storage.Tokens().Store(ctx, soldierID, newTokenValue, s.tokenConfig.TokenLifetime); err != nil {
				s.logger.LogAuthEvent(zapcore.ErrorLevel, soldierID, "rotation_storage_failed",
					"Failed to store rotated token",
					logger.Err(err),
				)
				errorCount++
				continue
			}

			// Update session
			session.Token = newToken
			session.RefreshCount++

			s.logger.LogAuthEvent(zapcore.InfoLevel, soldierID, "token_rotated",
				"Token rotated successfully",
				logger.Int("refresh_count", session.RefreshCount),
			)

			rotatedCount++
		}
	}

	s.logger.InfoWithFields("Token rotation completed",
		logger.Int("rotated_count", rotatedCount),
		logger.Int("error_count", errorCount),
		logger.Int("total_sessions", len(s.activeSessions)),
	)
}

// generateSecureToken generates a secure random token value
func (s *AuthService) generateSecureToken() (string, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes), nil
}

// isValidSoldier validates if a soldier ID is valid (simplified for demo)
func (s *AuthService) isValidSoldier(soldierID string) bool {
	// In a real system, this would validate against a soldier registry
	// For demo purposes, we accept any non-empty soldier ID that follows a pattern
	return len(soldierID) >= 3 && len(soldierID) <= 50
}

// updateSessionLastUsed updates the last used timestamp for a session
func (s *AuthService) updateSessionLastUsed(soldierID string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if session, exists := s.activeSessions[soldierID]; exists {
		session.LastUsed = time.Now()
	}
}

// cleanupOldSessions removes expired or excessive sessions
func (s *AuthService) cleanupOldSessions() {
	if len(s.activeSessions) <= s.tokenConfig.MaxActiveSessions {
		return
	}

	// Remove oldest sessions that exceed the limit
	// This is a simplified cleanup - in production, you'd want more sophisticated logic
	sessionsToRemove := len(s.activeSessions) - s.tokenConfig.MaxActiveSessions

	for soldierID := range s.activeSessions {
		if sessionsToRemove <= 0 {
			break
		}
		delete(s.activeSessions, soldierID)
		sessionsToRemove--
	}
}
