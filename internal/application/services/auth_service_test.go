package services

import (
	"context"
	"fmt"
	"testing"
	"time"

	"mission-control/internal/config"
	"mission-control/internal/infrastructure/logger"
	"mission-control/internal/infrastructure/storage"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// MockStorage implements storage.Storage for testing
type MockStorage struct {
	mock.Mock
}

func (m *MockStorage) Missions() storage.MissionRepository {
	args := m.Called()
	return args.Get(0).(storage.MissionRepository)
}

func (m *MockStorage) Tokens() storage.TokenRepository {
	args := m.Called()
	return args.Get(0).(storage.TokenRepository)
}

func (m *MockStorage) Health(ctx context.Context) error {
	args := m.Called(ctx)
	return args.Error(0)
}

func (m *MockStorage) Close() error {
	args := m.Called()
	return args.Error(0)
}

// MockTokenStorage implements storage.TokenRepository for testing
type MockTokenStorage struct {
	mock.Mock
}

func (m *MockTokenStorage) Store(ctx context.Context, soldierID, token string, ttl time.Duration) error {
	args := m.Called(ctx, soldierID, token, ttl)
	return args.Error(0)
}

func (m *MockTokenStorage) Get(ctx context.Context, soldierID string) (string, error) {
	args := m.Called(ctx, soldierID)
	return args.String(0), args.Error(1)
}

func (m *MockTokenStorage) IsValid(ctx context.Context, soldierID, token string) (bool, error) {
	args := m.Called(ctx, soldierID, token)
	return args.Bool(0), args.Error(1)
}

func (m *MockTokenStorage) Delete(ctx context.Context, soldierID string) error {
	args := m.Called(ctx, soldierID)
	return args.Error(0)
}

func (m *MockTokenStorage) Health(ctx context.Context) error {
	args := m.Called(ctx)
	return args.Error(0)
}

func (m *MockTokenStorage) Close() error {
	args := m.Called()
	return args.Error(0)
}

func setupAuthService(t *testing.T) (*AuthService, *MockStorage, *MockTokenStorage) {
	mockStorage := &MockStorage{}
	mockTokenStorage := &MockTokenStorage{}

	// Configure mock to return token storage
	mockStorage.On("Tokens").Return(mockTokenStorage)

	// Create logger for testing
	logConfig := &config.LogConfig{
		Level:  "debug",
		Format: "json",
		Output: "stdout",
	}
	log, err := logger.New(logConfig)
	require.NoError(t, err)

	config := TokenConfig{
		TokenLifetime:     30 * time.Second,
		RotationInterval:  25 * time.Second,
		SecretKey:         "test-secret-key",
		Issuer:            "test-issuer",
		MaxActiveSessions: 100,
	}

	service := NewAuthService(mockStorage, log, config)
	return service, mockStorage, mockTokenStorage
}

func TestAuthService_Authenticate_Success(t *testing.T) {
	service, mockStorage, mockTokenStorage := setupAuthService(t)

	request := AuthRequest{
		SoldierID: "test-soldier-1",
		UserAgent: "test-agent",
		RemoteIP:  "192.168.1.100",
	}

	// Mock successful token storage
	mockTokenStorage.On("Store", mock.Anything, request.SoldierID, mock.AnythingOfType("string"), mock.AnythingOfType("time.Duration")).Return(nil)

	response, err := service.Authenticate(context.Background(), request)

	require.NoError(t, err)
	require.NotNil(t, response)
	assert.Equal(t, request.SoldierID, response.SoldierID)
	assert.Equal(t, "Bearer", response.TokenType)
	assert.NotEmpty(t, response.Token)
	assert.True(t, response.ExpiresAt.After(time.Now()))

	// Verify active session was created
	sessions := service.GetActiveSessions()
	assert.Len(t, sessions, 1)
	assert.Contains(t, sessions, request.SoldierID)

	mockStorage.AssertExpectations(t)
	mockTokenStorage.AssertExpectations(t)
}

func TestAuthService_Authenticate_EmptySoldierID(t *testing.T) {
	service, _, _ := setupAuthService(t)

	request := AuthRequest{
		SoldierID: "",
		UserAgent: "test-agent",
		RemoteIP:  "192.168.1.100",
	}

	response, err := service.Authenticate(context.Background(), request)

	assert.Error(t, err)
	assert.Nil(t, response)
	assert.Contains(t, err.Error(), "soldier_id is required")
}

func TestAuthService_Authenticate_InvalidSoldierID(t *testing.T) {
	service, _, _ := setupAuthService(t)

	request := AuthRequest{
		SoldierID: "ab", // Too short
		UserAgent: "test-agent",
		RemoteIP:  "192.168.1.100",
	}

	response, err := service.Authenticate(context.Background(), request)

	assert.Error(t, err)
	assert.Nil(t, response)
	assert.Contains(t, err.Error(), "invalid soldier credentials")
}

func TestAuthService_Authenticate_StorageError(t *testing.T) {
	service, mockStorage, mockTokenStorage := setupAuthService(t)

	request := AuthRequest{
		SoldierID: "test-soldier-1",
		UserAgent: "test-agent",
		RemoteIP:  "192.168.1.100",
	}

	// Mock storage error
	mockTokenStorage.On("Store", mock.Anything, request.SoldierID, mock.AnythingOfType("string"), mock.AnythingOfType("time.Duration")).Return(assert.AnError)

	response, err := service.Authenticate(context.Background(), request)

	assert.Error(t, err)
	assert.Nil(t, response)
	assert.Contains(t, err.Error(), "failed to store token")

	mockStorage.AssertExpectations(t)
	mockTokenStorage.AssertExpectations(t)
}

func TestAuthService_ValidateToken_Success(t *testing.T) {
	service, mockStorage, mockTokenStorage := setupAuthService(t)

	soldierID := "test-soldier-1"
	tokenValue := "test-token-12345"

	// Mock successful validation
	mockTokenStorage.On("IsValid", mock.Anything, soldierID, tokenValue).Return(true, nil)
	mockTokenStorage.On("Get", mock.Anything, soldierID).Return(tokenValue, nil)

	token, err := service.ValidateToken(context.Background(), soldierID, tokenValue)

	require.NoError(t, err)
	require.NotNil(t, token)
	assert.Equal(t, tokenValue, token.Value)
	assert.Equal(t, soldierID, token.SoldierID)

	mockStorage.AssertExpectations(t)
	mockTokenStorage.AssertExpectations(t)
}

func TestAuthService_ValidateToken_InvalidToken(t *testing.T) {
	service, mockStorage, mockTokenStorage := setupAuthService(t)

	soldierID := "test-soldier-1"
	tokenValue := "invalid-token"

	// Mock invalid token
	mockTokenStorage.On("IsValid", mock.Anything, soldierID, tokenValue).Return(false, nil)

	token, err := service.ValidateToken(context.Background(), soldierID, tokenValue)

	assert.Error(t, err)
	assert.Nil(t, token)
	assert.Contains(t, err.Error(), "invalid token")

	mockStorage.AssertExpectations(t)
	mockTokenStorage.AssertExpectations(t)
}

func TestAuthService_ValidateToken_EmptyFields(t *testing.T) {
	service, _, _ := setupAuthService(t)

	// Test empty token
	token, err := service.ValidateToken(context.Background(), "soldier-1", "")
	assert.Error(t, err)
	assert.Nil(t, token)
	assert.Contains(t, err.Error(), "token is required")

	// Test empty soldier ID
	token, err = service.ValidateToken(context.Background(), "", "token-123")
	assert.Error(t, err)
	assert.Nil(t, token)
	assert.Contains(t, err.Error(), "soldier_id is required")
}

func TestAuthService_RefreshToken_Success(t *testing.T) {
	service, mockStorage, mockTokenStorage := setupAuthService(t)

	// First create a session
	request := AuthRequest{
		SoldierID: "test-soldier-1",
		UserAgent: "test-agent",
		RemoteIP:  "192.168.1.100",
	}

	mockTokenStorage.On("Store", mock.Anything, request.SoldierID, mock.AnythingOfType("string"), mock.AnythingOfType("time.Duration")).Return(nil).Twice()

	// Authenticate to create session
	_, err := service.Authenticate(context.Background(), request)
	require.NoError(t, err)

	// Refresh token
	response, err := service.RefreshToken(context.Background(), request.SoldierID)

	require.NoError(t, err)
	require.NotNil(t, response)
	assert.NotEmpty(t, response.NewToken)
	assert.True(t, response.ExpiresAt.After(time.Now()))
	assert.True(t, response.RefreshedAt.After(time.Now().Add(-time.Second)))

	mockStorage.AssertExpectations(t)
	mockTokenStorage.AssertExpectations(t)
}

func TestAuthService_RefreshToken_NoSession(t *testing.T) {
	service, _, _ := setupAuthService(t)

	response, err := service.RefreshToken(context.Background(), "non-existent-soldier")

	assert.Error(t, err)
	assert.Nil(t, response)
	assert.Contains(t, err.Error(), "no active session")
}

func TestAuthService_RevokeToken_Success(t *testing.T) {
	service, mockStorage, mockTokenStorage := setupAuthService(t)

	soldierID := "test-soldier-1"

	// Mock successful deletion
	mockTokenStorage.On("Delete", mock.Anything, soldierID).Return(nil)

	err := service.RevokeToken(context.Background(), soldierID)

	assert.NoError(t, err)

	mockStorage.AssertExpectations(t)
	mockTokenStorage.AssertExpectations(t)
}

func TestAuthService_StartStop(t *testing.T) {
	service, _, _ := setupAuthService(t)

	// Start service
	err := service.Start(context.Background())
	assert.NoError(t, err)

	// Should not be able to start again
	err = service.Start(context.Background())
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "already running")

	// Stop service
	err = service.Stop()
	assert.NoError(t, err)

	// Should not be able to stop again
	err = service.Stop()
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "not running")
}

func TestAuthService_TokenRotation(t *testing.T) {
	service, mockStorage, mockTokenStorage := setupAuthService(t)

	// Create short-lived config for testing
	service.tokenConfig.RotationInterval = 50 * time.Millisecond
	service.tokenConfig.TokenLifetime = 100 * time.Millisecond

	// Create a session
	request := AuthRequest{
		SoldierID: "test-soldier-1",
		UserAgent: "test-agent",
		RemoteIP:  "192.168.1.100",
	}

	// Mock multiple token stores for rotation (allow many calls due to timing)
	mockTokenStorage.On("Store", mock.Anything, request.SoldierID, mock.AnythingOfType("string"), mock.AnythingOfType("time.Duration")).Return(nil).Maybe()

	// Authenticate to create session
	_, err := service.Authenticate(context.Background(), request)
	require.NoError(t, err)

	// Start service to begin rotation
	err = service.Start(context.Background())
	require.NoError(t, err)
	defer service.Stop()

	// Wait for at least one rotation cycle
	time.Sleep(150 * time.Millisecond)

	// Verify session still exists but may have been rotated
	sessions := service.GetActiveSessions()
	assert.Len(t, sessions, 1)

	mockStorage.AssertExpectations(t)
}

func TestAuthService_GetActiveSessions(t *testing.T) {
	service, mockStorage, mockTokenStorage := setupAuthService(t)

	// Initially no sessions
	sessions := service.GetActiveSessions()
	assert.Empty(t, sessions)

	// Create a session
	request := AuthRequest{
		SoldierID: "test-soldier-1",
		UserAgent: "test-agent",
		RemoteIP:  "192.168.1.100",
	}

	mockTokenStorage.On("Store", mock.Anything, request.SoldierID, mock.AnythingOfType("string"), mock.AnythingOfType("time.Duration")).Return(nil)

	_, err := service.Authenticate(context.Background(), request)
	require.NoError(t, err)

	// Should have one session
	sessions = service.GetActiveSessions()
	assert.Len(t, sessions, 1)
	assert.Contains(t, sessions, request.SoldierID)

	session := sessions[request.SoldierID]
	assert.Equal(t, request.SoldierID, session.SoldierID)
	assert.Equal(t, request.UserAgent, session.UserAgent)
	assert.Equal(t, request.RemoteIP, session.RemoteIP)
	assert.Equal(t, 0, session.RefreshCount)

	mockStorage.AssertExpectations(t)
	mockTokenStorage.AssertExpectations(t)
}

// Benchmark tests
func BenchmarkAuthService_Authenticate(b *testing.B) {
	service, mockStorage, mockTokenStorage := setupAuthServiceForBenchmark(b)

	request := AuthRequest{
		SoldierID: "benchmark-soldier",
		UserAgent: "benchmark-agent",
		RemoteIP:  "192.168.1.1",
	}

	mockTokenStorage.On("Store", mock.Anything, mock.AnythingOfType("string"), mock.AnythingOfType("string"), mock.AnythingOfType("time.Duration")).Return(nil)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		request.SoldierID = fmt.Sprintf("benchmark-soldier-%d", i)
		_, err := service.Authenticate(context.Background(), request)
		if err != nil {
			b.Fatal(err)
		}
	}

	mockStorage.AssertExpectations(b)
}

func BenchmarkAuthService_ValidateToken(b *testing.B) {
	service, mockStorage, mockTokenStorage := setupAuthServiceForBenchmark(b)

	soldierID := "benchmark-soldier"
	tokenValue := "benchmark-token"

	mockTokenStorage.On("IsValid", mock.Anything, soldierID, tokenValue).Return(true, nil)
	mockTokenStorage.On("Get", mock.Anything, soldierID).Return(tokenValue, nil)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := service.ValidateToken(context.Background(), soldierID, tokenValue)
		if err != nil {
			b.Fatal(err)
		}
	}

	mockStorage.AssertExpectations(b)
}

// Helper function for benchmarks
func setupAuthServiceForBenchmark(t testing.TB) (*AuthService, *MockStorage, *MockTokenStorage) {
	mockStorage := &MockStorage{}
	mockTokenStorage := &MockTokenStorage{}

	mockStorage.On("Tokens").Return(mockTokenStorage)

	logConfig := &config.LogConfig{
		Level:  "error", // Reduce logging for benchmarks
		Format: "json",
		Output: "stdout",
	}
	log, err := logger.New(logConfig)
	require.NoError(t, err)

	config := TokenConfig{
		TokenLifetime:     30 * time.Second,
		RotationInterval:  25 * time.Second,
		SecretKey:         "test-secret-key",
		Issuer:            "test-issuer",
		MaxActiveSessions: 100,
	}

	service := NewAuthService(mockStorage, log, config)
	return service, mockStorage, mockTokenStorage
}
