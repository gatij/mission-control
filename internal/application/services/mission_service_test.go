package services

import (
	"context"
	"errors"
	"testing"
	"time"

	"mission-control/internal/config"
	"mission-control/internal/domain/mission"
	"mission-control/internal/infrastructure/logger"
	"mission-control/internal/infrastructure/storage"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// MockMissionStorage implements storage.MissionRepository for testing
type MockMissionStorage struct {
	mock.Mock
}

func (m *MockMissionStorage) Store(ctx context.Context, mission *mission.Mission) error {
	args := m.Called(ctx, mission)
	return args.Error(0)
}

func (m *MockMissionStorage) Get(ctx context.Context, id string) (*mission.Mission, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*mission.Mission), args.Error(1)
}

func (m *MockMissionStorage) List(ctx context.Context, filters storage.MissionFilters) ([]*mission.Mission, error) {
	args := m.Called(ctx, filters)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*mission.Mission), args.Error(1)
}

func (m *MockMissionStorage) Health(ctx context.Context) error {
	args := m.Called(ctx)
	return args.Error(0)
}

func (m *MockMissionStorage) Close() error {
	args := m.Called()
	return args.Error(0)
}

func (m *MockMissionStorage) UpdateStatus(ctx context.Context, id string, status mission.Status) error {
	args := m.Called(ctx, id, status)
	return args.Error(0)
}

func (m *MockMissionStorage) Delete(ctx context.Context, id string) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

// MockPublisher implements queue.Publisher for testing
type MockPublisher struct {
	mock.Mock
}

func (m *MockPublisher) Publish(ctx context.Context, queueName string, message []byte, headers map[string]string) error {
	args := m.Called(ctx, queueName, message, headers)
	return args.Error(0)
}

func (m *MockPublisher) PublishWithDelay(ctx context.Context, queueName string, message []byte, headers map[string]string, delay time.Duration) error {
	args := m.Called(ctx, queueName, message, headers, delay)
	return args.Error(0)
}

func (m *MockPublisher) Close() error {
	args := m.Called()
	return args.Error(0)
}

func setupMissionService(t *testing.T) (*MissionService, *MockStorage, *MockMissionStorage, *MockPublisher) {
	mockStorage := &MockStorage{}
	mockMissionStorage := &MockMissionStorage{}
	mockPublisher := &MockPublisher{}

	// Configure mock to return mission storage
	mockStorage.On("Missions").Return(mockMissionStorage)

	// Create logger for testing
	logConfig := &config.LogConfig{
		Level:  "debug",
		Format: "json",
		Output: "stdout",
	}
	log, err := logger.New(logConfig)
	require.NoError(t, err)

	service := NewMissionService(mockStorage, mockPublisher, log)
	return service, mockStorage, mockMissionStorage, mockPublisher
}

func TestMissionService_CreateMission_Success(t *testing.T) {
	service, mockStorage, mockMissionStorage, mockPublisher := setupMissionService(t)

	request := CreateMissionRequest{
		Type:     "reconnaissance",
		Priority: 8,
		Parameters: map[string]string{
			"target": "sector-7",
		},
	}

	// Mock successful storage and publishing
	mockMissionStorage.On("Store", mock.Anything, mock.AnythingOfType("*mission.Mission")).Return(nil)
	mockPublisher.On("Publish", mock.Anything, "orders", mock.AnythingOfType("[]uint8"), mock.AnythingOfType("map[string]string")).Return(nil)

	response, err := service.CreateMission(context.Background(), request)

	require.NoError(t, err)
	require.NotNil(t, response)
	assert.NotEmpty(t, response.MissionID)
	assert.Equal(t, "QUEUED", response.Status)
	assert.WithinDuration(t, time.Now(), response.CreatedAt, time.Second)

	mockStorage.AssertExpectations(t)
	mockMissionStorage.AssertExpectations(t)
	mockPublisher.AssertExpectations(t)
}

func TestMissionService_CreateMission_InvalidRequest(t *testing.T) {
	service, _, _, _ := setupMissionService(t)

	tests := []struct {
		name    string
		request CreateMissionRequest
		wantErr string
	}{
		{
			name: "empty type",
			request: CreateMissionRequest{
				Type:     "",
				Priority: 5,
				Parameters: map[string]string{
					"target": "test",
				},
			},
			wantErr: "mission type is required",
		},
		{
			name: "invalid priority low",
			request: CreateMissionRequest{
				Type:     "stealth",
				Priority: 0,
				Parameters: map[string]string{
					"target": "test",
				},
			},
			wantErr: "priority must be between 1 and 10",
		},
		{
			name: "invalid priority high",
			request: CreateMissionRequest{
				Type:     "assault",
				Priority: 11,
				Parameters: map[string]string{
					"target": "test",
				},
			},
			wantErr: "priority must be between 1 and 10",
		},
		{
			name: "no parameters",
			request: CreateMissionRequest{
				Type:     "rescue",
				Priority: 7,
			},
			wantErr: "mission parameters are required",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			response, err := service.CreateMission(context.Background(), tt.request)

			assert.Error(t, err)
			assert.Nil(t, response)
			assert.Contains(t, err.Error(), tt.wantErr)
		})
	}
}

func TestMissionService_CreateMission_StorageError(t *testing.T) {
	service, mockStorage, mockMissionStorage, _ := setupMissionService(t)

	request := CreateMissionRequest{
		Type:     "patrol",
		Priority: 5,
		Parameters: map[string]string{
			"area": "sector-1",
		},
	}

	// Mock storage error
	mockMissionStorage.On("Store", mock.Anything, mock.AnythingOfType("*mission.Mission")).Return(errors.New("storage error"))

	response, err := service.CreateMission(context.Background(), request)

	assert.Error(t, err)
	assert.Nil(t, response)
	assert.Contains(t, err.Error(), "failed to store mission")

	mockStorage.AssertExpectations(t)
	mockMissionStorage.AssertExpectations(t)
}

func TestMissionService_CreateMission_PublishError(t *testing.T) {
	service, mockStorage, mockMissionStorage, mockPublisher := setupMissionService(t)

	request := CreateMissionRequest{
		Type:     "stealth",
		Priority: 6,
		Parameters: map[string]string{
			"objective": "infiltrate",
		},
	}

	// Mock successful storage but failed publishing
	mockMissionStorage.On("Store", mock.Anything, mock.AnythingOfType("*mission.Mission")).Return(nil)
	mockPublisher.On("Publish", mock.Anything, "orders", mock.AnythingOfType("[]uint8"), mock.AnythingOfType("map[string]string")).Return(errors.New("publish error"))

	response, err := service.CreateMission(context.Background(), request)

	assert.Error(t, err)
	assert.Nil(t, response)
	assert.Contains(t, err.Error(), "failed to queue mission")

	mockStorage.AssertExpectations(t)
	mockMissionStorage.AssertExpectations(t)
	mockPublisher.AssertExpectations(t)
}

func TestMissionService_GetMissionStatus_Success(t *testing.T) {
	service, mockStorage, mockMissionStorage, _ := setupMissionService(t)

	missionID := "mission_12345"
	testMission := mission.NewMission(missionID, "reconnaissance", 7, map[string]string{
		"target": "base-alpha",
	})

	// Mock successful retrieval
	mockMissionStorage.On("Get", mock.Anything, missionID).Return(testMission, nil)

	response, err := service.GetMissionStatus(context.Background(), missionID)

	require.NoError(t, err)
	require.NotNil(t, response)
	assert.Equal(t, missionID, response.MissionID)
	assert.Equal(t, "reconnaissance", response.Type)
	assert.Equal(t, 7, response.Priority)
	assert.Equal(t, "QUEUED", response.Status)

	mockStorage.AssertExpectations(t)
	mockMissionStorage.AssertExpectations(t)
}

func TestMissionService_GetMissionStatus_NotFound(t *testing.T) {
	service, mockStorage, mockMissionStorage, _ := setupMissionService(t)

	missionID := "nonexistent_mission"

	// Mock mission not found
	mockMissionStorage.On("Get", mock.Anything, missionID).Return(nil, errors.New("mission not found"))

	response, err := service.GetMissionStatus(context.Background(), missionID)

	assert.Error(t, err)
	assert.Nil(t, response)
	assert.Contains(t, err.Error(), "mission not found")

	mockStorage.AssertExpectations(t)
	mockMissionStorage.AssertExpectations(t)
}

func TestMissionService_GetMissionStatus_EmptyID(t *testing.T) {
	service, _, _, _ := setupMissionService(t)

	response, err := service.GetMissionStatus(context.Background(), "")

	assert.Error(t, err)
	assert.Nil(t, response)
	assert.Contains(t, err.Error(), "mission ID cannot be empty")
}

func TestMissionService_ListMissions_Success(t *testing.T) {
	service, mockStorage, mockMissionStorage, _ := setupMissionService(t)

	// Create test missions
	missions := []*mission.Mission{
		mission.NewMission("mission_1", "patrol", 3, map[string]string{"area": "north"}),
		mission.NewMission("mission_2", "patrol", 4, map[string]string{"area": "south"}),
		mission.NewMission("mission_3", "patrol", 5, map[string]string{"area": "east"}),
	}

	filters := storage.MissionFilters{}

	// Mock successful listing
	mockMissionStorage.On("List", mock.Anything, filters).Return(missions, nil)

	response, err := service.ListMissions(context.Background(), filters)

	require.NoError(t, err)
	require.NotNil(t, response)
	assert.Len(t, response, 3)

	// Verify mission data
	for i, missionResp := range response {
		assert.Equal(t, missions[i].ID, missionResp.MissionID)
		assert.Equal(t, "patrol", missionResp.Type)
		assert.Equal(t, i+3, missionResp.Priority)
	}

	mockStorage.AssertExpectations(t)
	mockMissionStorage.AssertExpectations(t)
}

func TestMissionService_UpdateMissionStatus_Success(t *testing.T) {
	service, mockStorage, mockMissionStorage, _ := setupMissionService(t)

	missionID := "mission_12345"

	// Mock successful update
	mockMissionStorage.On("UpdateStatus", mock.Anything, missionID, mission.StatusInProgress).Return(nil)

	err := service.UpdateMissionStatus(context.Background(), missionID, mission.StatusInProgress)

	require.NoError(t, err)

	mockStorage.AssertExpectations(t)
	mockMissionStorage.AssertExpectations(t)
}

func TestMissionService_UpdateMissionStatus_Error(t *testing.T) {
	service, mockStorage, mockMissionStorage, _ := setupMissionService(t)

	missionID := "mission_12345"

	// Mock update error
	mockMissionStorage.On("UpdateStatus", mock.Anything, missionID, mission.StatusFailed).Return(errors.New("update error"))

	err := service.UpdateMissionStatus(context.Background(), missionID, mission.StatusFailed)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "failed to update mission status")

	mockStorage.AssertExpectations(t)
	mockMissionStorage.AssertExpectations(t)
}

func TestMissionService_CancelMission_Success(t *testing.T) {
	service, mockStorage, mockMissionStorage, _ := setupMissionService(t)

	missionID := "mission_12345"
	testMission := mission.NewMission(missionID, "assault", 8, map[string]string{
		"target": "facility-x",
	})

	// Mock successful retrieval and update
	mockMissionStorage.On("Get", mock.Anything, missionID).Return(testMission, nil)
	mockMissionStorage.On("UpdateStatus", mock.Anything, missionID, mission.StatusFailed).Return(nil)

	err := service.CancelMission(context.Background(), missionID)

	require.NoError(t, err)

	mockStorage.AssertExpectations(t)
	mockMissionStorage.AssertExpectations(t)
}

// Benchmark tests
func BenchmarkMissionService_CreateMission(b *testing.B) {
	service, mockStorage, mockMissionStorage, mockPublisher := setupMissionServiceBenchmark(b)

	request := CreateMissionRequest{
		Type:     "reconnaissance",
		Priority: 7,
		Parameters: map[string]string{
			"target": "benchmark-target",
		},
	}

	mockMissionStorage.On("Store", mock.Anything, mock.AnythingOfType("*mission.Mission")).Return(nil)
	mockPublisher.On("Publish", mock.Anything, "orders", mock.AnythingOfType("[]uint8"), mock.AnythingOfType("map[string]string")).Return(nil)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := service.CreateMission(context.Background(), request)
		if err != nil {
			b.Fatal(err)
		}
	}

	mockStorage.AssertExpectations(b)
}

func BenchmarkMissionService_GetMissionStatus(b *testing.B) {
	service, mockStorage, mockMissionStorage, _ := setupMissionServiceBenchmark(b)

	missionID := "benchmark_mission"
	testMission := mission.NewMission(missionID, "assault", 8, map[string]string{
		"target": "facility-z",
	})

	mockMissionStorage.On("Get", mock.Anything, missionID).Return(testMission, nil)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := service.GetMissionStatus(context.Background(), missionID)
		if err != nil {
			b.Fatal(err)
		}
	}

	mockStorage.AssertExpectations(b)
}

// Helper function for benchmarks
func setupMissionServiceBenchmark(t testing.TB) (*MissionService, *MockStorage, *MockMissionStorage, *MockPublisher) {
	mockStorage := &MockStorage{}
	mockMissionStorage := &MockMissionStorage{}
	mockPublisher := &MockPublisher{}

	mockStorage.On("Missions").Return(mockMissionStorage)

	// Create simple logger for benchmarks
	log, err := logger.New(&config.LogConfig{
		Level:  "error",
		Format: "json",
		Output: "stdout",
	})
	require.NoError(t, err)

	service := NewMissionService(mockStorage, mockPublisher, log)
	return service, mockStorage, mockMissionStorage, mockPublisher
}
