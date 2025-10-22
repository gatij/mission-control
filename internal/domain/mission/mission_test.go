package mission

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewMission(t *testing.T) {
	tests := []struct {
		name       string
		id         string
		mType      string
		priority   int
		parameters map[string]string
		expectOk   bool
	}{
		{
			name:       "valid reconnaissance mission",
			id:         "mission_001",
			mType:      "reconnaissance",
			priority:   5,
			parameters: map[string]string{"target": "sector-7"},
			expectOk:   true,
		},
		{
			name:       "valid high priority assault",
			id:         "mission_002",
			mType:      "assault",
			priority:   10,
			parameters: map[string]string{"target": "facility-x"},
			expectOk:   true,
		},
		{
			name:       "mission with no parameters",
			id:         "mission_003",
			mType:      "stealth",
			priority:   7,
			parameters: nil,
			expectOk:   true,
		},
		{
			name:       "mission with empty parameters",
			id:         "mission_004",
			mType:      "rescue",
			priority:   9,
			parameters: map[string]string{},
			expectOk:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mission := NewMission(tt.id, tt.mType, tt.priority, tt.parameters)

			require.NotNil(t, mission)
			assert.Equal(t, tt.id, mission.ID)
			assert.Equal(t, tt.mType, mission.Type)
			assert.Equal(t, tt.priority, mission.Priority)
			assert.Equal(t, StatusQueued, mission.Status)
			assert.WithinDuration(t, time.Now(), mission.CreatedAt, time.Second)
			assert.WithinDuration(t, time.Now(), mission.UpdatedAt, time.Second)

			if tt.parameters != nil {
				assert.Equal(t, tt.parameters, mission.Parameters)
			} else {
				assert.Nil(t, mission.Parameters)
			}
		})
	}
}

func TestMissionWithParameters(t *testing.T) {
	params := map[string]string{
		"sector":   "Alpha-7",
		"duration": "30m",
		"team":     "Bravo",
	}

	mission := NewMission("test_mission", "patrol", 8, params)
	require.NotNil(t, mission)

	assert.Equal(t, params, mission.Parameters)
	assert.Equal(t, "Alpha-7", mission.Parameters["sector"])
}

func TestMissionSetDeadline(t *testing.T) {
	mission := NewMission("test_mission", "rescue", 9, nil)
	require.NotNil(t, mission)

	// Test setting future deadline
	futureDeadline := time.Now().Add(2 * time.Hour)
	err := mission.SetDeadline(futureDeadline)
	require.NoError(t, err)
	require.NotNil(t, mission.Deadline)
	assert.Equal(t, futureDeadline.Unix(), mission.Deadline.Unix())

	// Test setting past deadline (should fail)
	pastDeadline := time.Now().Add(-1 * time.Hour)
	err = mission.SetDeadline(pastDeadline)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "deadline cannot be in the past")
}

func TestMissionUpdateStatus(t *testing.T) {
	mission := NewMission("test_mission", "stealth", 7, map[string]string{"target": "base"})
	require.NotNil(t, mission)

	// Test valid transition: QUEUED -> IN_PROGRESS
	err := mission.UpdateStatus(StatusInProgress)
	require.NoError(t, err)
	assert.Equal(t, StatusInProgress, mission.Status)

	// Test valid transition: IN_PROGRESS -> COMPLETED
	err = mission.UpdateStatus(StatusCompleted)
	require.NoError(t, err)
	assert.Equal(t, StatusCompleted, mission.Status)
}

func TestMissionUpdateStatusInvalidTransitions(t *testing.T) {
	mission := NewMission("test_mission", "assault", 6, map[string]string{"target": "facility"})
	require.NotNil(t, mission)

	// Complete the mission first
	err := mission.UpdateStatus(StatusInProgress)
	require.NoError(t, err)
	err = mission.UpdateStatus(StatusCompleted)
	require.NoError(t, err)

	// Try to change status after completion - should fail
	err = mission.UpdateStatus(StatusInProgress)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "invalid status transition")
}

func TestMissionCanBeExecuted(t *testing.T) {
	tests := []struct {
		name     string
		mission  *Mission
		expected bool
	}{
		{
			name:     "queued mission with parameters",
			mission:  NewMission("test1", "reconnaissance", 5, map[string]string{"target": "area-51"}),
			expected: true,
		},
		{
			name:     "queued mission without parameters",
			mission:  NewMission("test2", "patrol", 5, nil),
			expected: false,
		},
		{
			name:     "queued mission with empty parameters",
			mission:  NewMission("test3", "stealth", 5, map[string]string{}),
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.mission.CanBeExecuted()
			assert.Equal(t, tt.expected, result)
		})
	}

	// Test mission that has progressed beyond queued
	mission := NewMission("test4", "assault", 8, map[string]string{"target": "base"})
	err := mission.UpdateStatus(StatusInProgress)
	require.NoError(t, err)
	assert.False(t, mission.CanBeExecuted())
}

func TestMissionIsExpired(t *testing.T) {
	mission := NewMission("test_mission", "stealth", 8, nil)
	require.NotNil(t, mission)

	// No deadline set
	assert.False(t, mission.IsExpired())

	// Set deadline in the future
	futureDeadline := time.Now().Add(1 * time.Hour)
	err := mission.SetDeadline(futureDeadline)
	require.NoError(t, err)
	assert.False(t, mission.IsExpired())

	// Manually set deadline in the past for testing
	pastDeadline := time.Now().Add(-1 * time.Hour)
	mission.Deadline = &pastDeadline
	assert.True(t, mission.IsExpired())
}

func TestMissionGetExecutionDuration(t *testing.T) {
	mission := NewMission("test_mission", "patrol", 6, map[string]string{"area": "north"})
	require.NotNil(t, mission)

	// Mission not in progress yet
	assert.Zero(t, mission.GetExecutionDuration())

	// Start the mission
	err := mission.UpdateStatus(StatusInProgress)
	require.NoError(t, err)

	// Sleep briefly to ensure some duration
	time.Sleep(10 * time.Millisecond)

	duration := mission.GetExecutionDuration()
	assert.True(t, duration > 0)
	assert.True(t, duration < time.Second)

	// Complete the mission
	err = mission.UpdateStatus(StatusCompleted)
	require.NoError(t, err)

	// Should return 0 for completed missions
	assert.Zero(t, mission.GetExecutionDuration())
}

func TestMissionIsTerminal(t *testing.T) {
	tests := []struct {
		name     string
		status   Status
		expected bool
	}{
		{"queued", StatusQueued, false},
		{"in progress", StatusInProgress, false},
		{"completed", StatusCompleted, true},
		{"failed", StatusFailed, true},
		{"timeout", StatusTimeout, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mission := NewMission("test", "patrol", 5, map[string]string{"area": "test"})
			mission.Status = tt.status

			result := mission.IsTerminal()
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestMissionHasValidParameters(t *testing.T) {
	tests := []struct {
		name       string
		mType      string
		parameters map[string]string
		expected   bool
	}{
		{
			name:       "valid parameters",
			mType:      "reconnaissance",
			parameters: map[string]string{"target": "sector-7"},
			expected:   true,
		},
		{
			name:       "nil parameters",
			mType:      "patrol",
			parameters: nil,
			expected:   false,
		},
		{
			name:       "empty parameters",
			mType:      "stealth",
			parameters: map[string]string{},
			expected:   false,
		},
		{
			name:       "empty mission type",
			mType:      "",
			parameters: map[string]string{"target": "base"},
			expected:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mission := NewMission("test", tt.mType, 5, tt.parameters)

			// Use CanBeExecuted as a proxy to test hasValidParameters
			// since hasValidParameters is private
			result := mission.CanBeExecuted()
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestMissionUpdateStatusWithExpiredMission(t *testing.T) {
	mission := NewMission("test_mission", "rescue", 9, map[string]string{"location": "grid-7"})
	require.NotNil(t, mission)

	// Set deadline in the past
	pastDeadline := time.Now().Add(-1 * time.Hour)
	mission.Deadline = &pastDeadline

	// Try to update status of expired mission
	err := mission.UpdateStatus(StatusInProgress)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "mission has expired")
}

func TestMissionStatusTransitionValidation(t *testing.T) {
	mission := NewMission("test_mission", "assault", 8, map[string]string{"target": "facility"})
	require.NotNil(t, mission)

	// Test invalid status
	mission.Status = StatusQueued
	err := mission.UpdateStatus(Status("INVALID_STATUS"))
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "invalid status")
}

// Benchmark tests
func BenchmarkNewMission(b *testing.B) {
	params := map[string]string{"sector": "Alpha-1", "team": "Bravo"}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		mission := NewMission("benchmark_mission", "patrol", 5, params)
		_ = mission // Use the mission to prevent compiler optimization
	}
}

func BenchmarkMissionUpdateStatus(b *testing.B) {
	mission := NewMission("benchmark_mission", "stealth", 7, map[string]string{"target": "facility"})

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		// Alternate between states to test transitions
		if i%2 == 0 {
			mission.Status = StatusQueued
			_ = mission.UpdateStatus(StatusInProgress)
		} else {
			mission.Status = StatusInProgress
			_ = mission.UpdateStatus(StatusCompleted)
			mission.Status = StatusQueued // Reset for next iteration
		}
	}
}

func BenchmarkMissionCanBeExecuted(b *testing.B) {
	mission := NewMission("benchmark_mission", "reconnaissance", 6, map[string]string{"area": "sector-9"})

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		result := mission.CanBeExecuted()
		_ = result // Use the result to prevent compiler optimization
	}
}

func BenchmarkMissionIsExpired(b *testing.B) {
	mission := NewMission("benchmark_mission", "patrol", 4, map[string]string{"zone": "alpha"})
	futureDeadline := time.Now().Add(1 * time.Hour)
	_ = mission.SetDeadline(futureDeadline)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		result := mission.IsExpired()
		_ = result // Use the result to prevent compiler optimization
	}
}
