package auth

import (
	"errors"
	"fmt"
	"time"
)

type Token struct {
	Value     string
	SoldierID string
	ExpiresAt time.Time
	IssuedAt  time.Time
}

// Token configuration constants
const (
	DefaultTokenLifetime = 30 * time.Second // 30 seconds as per requirements
	RenewalThreshold     = 5 * time.Second  // Renew when 5 seconds left
)

// Domain errors
var (
	ErrTokenExpired = errors.New("token has expired")
	ErrTokenInvalid = errors.New("token is invalid")
)

// NewToken creates a new authentication token
func NewToken(value, soldierID string) *Token {
	now := time.Now()
	return &Token{
		Value:     value,
		SoldierID: soldierID,
		IssuedAt:  now,
		ExpiresAt: now.Add(DefaultTokenLifetime),
	}
}

// NewTokenWithLifetime creates a token with custom lifetime
func NewTokenWithLifetime(value, soldierID string, lifetime time.Duration) *Token {
	now := time.Now()
	return &Token{
		Value:     value,
		SoldierID: soldierID,
		IssuedAt:  now,
		ExpiresAt: now.Add(lifetime),
	}
}

// IsExpired checks if the token has passed its expiration time
func (t *Token) IsExpired() bool {
	return time.Now().After(t.ExpiresAt)
}

// TimeUntilExpiry returns the duration until the token expires
func (t *Token) TimeUntilExpiry() time.Duration {
	remaining := time.Until(t.ExpiresAt)
	if remaining < 0 {
		return 0 // Already expired
	}
	return remaining
}

// NeedsRenewal checks if the token should be renewed soon
func (t *Token) NeedsRenewal() bool {
	return t.TimeUntilExpiry() <= RenewalThreshold
}

// IsValid performs basic validation on the token
func (t *Token) IsValid() bool {
	// Basic validation rules:
	// 1. Token value is not empty
	// 2. Soldier ID is not empty
	// 3. Token is not expired
	// 4. IssuedAt is not after ExpiresAt
	return t.Value != "" &&
		t.SoldierID != "" &&
		!t.IsExpired() &&
		t.IssuedAt.Before(t.ExpiresAt)
}

// Age returns how long ago the token was issued
func (t *Token) Age() time.Duration {
	return time.Since(t.IssuedAt)
}

// Validate checks token validity and returns appropriate error
func (t *Token) Validate() error {
	if t.Value == "" {
		return fmt.Errorf("%w: empty token value", ErrTokenInvalid)
	}

	if t.SoldierID == "" {
		return fmt.Errorf("%w: empty soldier ID", ErrTokenInvalid)
	}

	if t.IsExpired() {
		return fmt.Errorf("%w: token expired %v ago", ErrTokenExpired, time.Since(t.ExpiresAt))
	}

	if !t.IssuedAt.Before(t.ExpiresAt) {
		return fmt.Errorf("%w: invalid token timestamps", ErrTokenInvalid)
	}

	return nil
}

// String returns a safe string representation (without exposing the actual token)
func (t *Token) String() string {
	return fmt.Sprintf("Token{SoldierID: %s, ExpiresAt: %v, Valid: %t}",
		t.SoldierID, t.ExpiresAt, t.IsValid())
}

// AuthSession represents an authenticated session for a soldier
type AuthSession struct {
	SoldierID string
	Token     string
	IssuedAt  time.Time
	ExpiresAt time.Time
}

// NewAuthSession creates a new authentication session
func NewAuthSession(soldierID, token string, lifetime time.Duration) *AuthSession {
	now := time.Now()
	return &AuthSession{
		SoldierID: soldierID,
		Token:     token,
		IssuedAt:  now,
		ExpiresAt: now.Add(lifetime),
	}
}

// IsExpired checks if the session has expired
func (s *AuthSession) IsExpired() bool {
	return time.Now().After(s.ExpiresAt)
}

// IsValid checks if the session is valid
func (s *AuthSession) IsValid() bool {
	return s.SoldierID != "" && s.Token != "" && !s.IsExpired()
}

// TimeUntilExpiry returns time until expiration
func (s *AuthSession) TimeUntilExpiry() time.Duration {
	remaining := time.Until(s.ExpiresAt)
	if remaining < 0 {
		return 0
	}
	return remaining
}
