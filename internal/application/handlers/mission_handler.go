package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"mission-control/internal/application/services"
	"mission-control/internal/domain/mission"
	"mission-control/internal/infrastructure/logger"
	"mission-control/internal/infrastructure/storage"

	"github.com/gorilla/mux"
)

// MissionHandler handles HTTP requests for mission management
type MissionHandler struct {
	service *services.MissionService
	logger  *logger.Logger
}

// NewMissionHandler creates a new mission handler
func NewMissionHandler(service *services.MissionService, logger *logger.Logger) *MissionHandler {
	return &MissionHandler{
		service: service,
		logger:  logger,
	}
}

// CreateMission handles POST /missions
func (h *MissionHandler) CreateMission(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	requestID := getRequestID(ctx)

	h.logger.InfoWithFields("Creating new mission",
		logger.String("request_id", requestID),
	)

	// Validate content type
	if !strings.Contains(r.Header.Get("Content-Type"), "application/json") {
		h.writeErrorResponse(w, http.StatusBadRequest, "Content-Type must be application/json")
		return
	}

	// Parse request body
	var req services.CreateMissionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.logger.WarnWithFields("Failed to parse create mission request",
			logger.String("request_id", requestID),
			logger.Err(err),
		)
		h.writeErrorResponse(w, http.StatusBadRequest, "Invalid JSON payload")
		return
	}

	// Create mission
	response, err := h.service.CreateMission(ctx, req)
	if err != nil {
		h.logger.ErrorWithFields("Failed to create mission",
			logger.String("request_id", requestID),
			logger.Err(err),
		)
		h.writeErrorResponse(w, http.StatusInternalServerError, "Failed to create mission")
		return
	}

	h.logger.InfoWithFields("Mission created successfully",
		logger.String("request_id", requestID),
		logger.String("mission_id", response.MissionID),
	)

	// Return 202 Accepted as per requirements
	h.writeJSONResponse(w, http.StatusAccepted, response)
}

// GetMission handles GET /missions/{mission_id}
func (h *MissionHandler) GetMission(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	requestID := getRequestID(ctx)

	// Extract mission ID from URL
	vars := mux.Vars(r)
	missionID := vars["mission_id"]

	if missionID == "" {
		h.writeErrorResponse(w, http.StatusBadRequest, "Mission ID is required")
		return
	}

	h.logger.InfoWithFields("Getting mission status",
		logger.String("request_id", requestID),
		logger.String("mission_id", missionID),
	)

	// Get mission status
	response, err := h.service.GetMissionStatus(ctx, missionID)
	if err != nil {
		h.logger.WarnWithFields("Failed to get mission",
			logger.String("request_id", requestID),
			logger.String("mission_id", missionID),
			logger.Err(err),
		)
		h.writeErrorResponse(w, http.StatusNotFound, "Mission not found")
		return
	}

	h.logger.InfoWithFields("Mission status retrieved successfully",
		logger.String("request_id", requestID),
		logger.String("mission_id", missionID),
		logger.String("status", response.Status),
	)

	h.writeJSONResponse(w, http.StatusOK, response)
}

// ListMissions handles GET /missions
func (h *MissionHandler) ListMissions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	requestID := getRequestID(ctx)

	h.logger.InfoWithFields("Listing missions",
		logger.String("request_id", requestID),
	)

	// Parse query parameters for filtering
	filters, err := h.parseListFilters(r)
	if err != nil {
		h.logger.WarnWithFields("Invalid filter parameters",
			logger.String("request_id", requestID),
			logger.Err(err),
		)
		h.writeErrorResponse(w, http.StatusBadRequest, "Invalid filter parameters: "+err.Error())
		return
	}

	// List missions
	missions, err := h.service.ListMissions(ctx, filters)
	if err != nil {
		h.logger.ErrorWithFields("Failed to list missions",
			logger.String("request_id", requestID),
			logger.Err(err),
		)
		h.writeErrorResponse(w, http.StatusInternalServerError, "Failed to list missions")
		return
	}

	h.logger.InfoWithFields("Missions listed successfully",
		logger.String("request_id", requestID),
		logger.Int("count", len(missions)),
	)

	// Return missions list
	response := map[string]interface{}{
		"missions": missions,
		"count":    len(missions),
	}

	h.writeJSONResponse(w, http.StatusOK, response)
}

// CancelMission handles DELETE /missions/{mission_id}
func (h *MissionHandler) CancelMission(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	requestID := getRequestID(ctx)

	// Extract mission ID from URL
	vars := mux.Vars(r)
	missionID := vars["mission_id"]

	if missionID == "" {
		h.writeErrorResponse(w, http.StatusBadRequest, "Mission ID is required")
		return
	}

	h.logger.InfoWithFields("Cancelling mission",
		logger.String("request_id", requestID),
		logger.String("mission_id", missionID),
	)

	// Cancel mission
	if err := h.service.CancelMission(ctx, missionID); err != nil {
		h.logger.ErrorWithFields("Failed to cancel mission",
			logger.String("request_id", requestID),
			logger.String("mission_id", missionID),
			logger.Err(err),
		)

		// Return appropriate error status
		if strings.Contains(err.Error(), "not found") {
			h.writeErrorResponse(w, http.StatusNotFound, "Mission not found")
		} else {
			h.writeErrorResponse(w, http.StatusConflict, "Cannot cancel mission: "+err.Error())
		}
		return
	}

	h.logger.InfoWithFields("Mission cancelled successfully",
		logger.String("request_id", requestID),
		logger.String("mission_id", missionID),
	)

	w.WriteHeader(http.StatusNoContent)
}

// RegisterRoutes registers all mission-related routes
func (h *MissionHandler) RegisterRoutes(router *mux.Router) {
	// Mission CRUD operations
	router.HandleFunc("/missions", h.CreateMission).Methods("POST")
	router.HandleFunc("/missions", h.ListMissions).Methods("GET")
	router.HandleFunc("/missions/{mission_id}", h.GetMission).Methods("GET")
	router.HandleFunc("/missions/{mission_id}", h.CancelMission).Methods("DELETE")
}

// Helper methods

// parseListFilters parses query parameters into mission filters
func (h *MissionHandler) parseListFilters(r *http.Request) (storage.MissionFilters, error) {
	filters := storage.MissionFilters{}
	query := r.URL.Query()

	// Parse status filter
	if statusStr := query.Get("status"); statusStr != "" {
		status := mission.Status(statusStr)
		if !status.IsValid() {
			return filters, fmt.Errorf("invalid status: %s", statusStr)
		}
		filters.Status = &status
	}

	// Parse limit
	if limitStr := query.Get("limit"); limitStr != "" {
		limit, err := strconv.Atoi(limitStr)
		if err != nil || limit < 1 || limit > 100 {
			return filters, fmt.Errorf("invalid limit: must be between 1 and 100")
		}
		filters.Limit = &limit
	}

	// Parse offset
	if offsetStr := query.Get("offset"); offsetStr != "" {
		offset, err := strconv.Atoi(offsetStr)
		if err != nil || offset < 0 {
			return filters, fmt.Errorf("invalid offset: must be >= 0")
		}
		filters.Offset = &offset
	}

	// Parse created_after
	if createdAfterStr := query.Get("created_after"); createdAfterStr != "" {
		createdAfter, err := time.Parse(time.RFC3339, createdAfterStr)
		if err != nil {
			return filters, fmt.Errorf("invalid created_after format: use RFC3339")
		}
		filters.CreatedAfter = &createdAfter
	}

	// Parse created_before
	if createdBeforeStr := query.Get("created_before"); createdBeforeStr != "" {
		createdBefore, err := time.Parse(time.RFC3339, createdBeforeStr)
		if err != nil {
			return filters, fmt.Errorf("invalid created_before format: use RFC3339")
		}
		filters.CreatedBefore = &createdBefore
	}

	return filters, nil
}

// writeJSONResponse writes a JSON response
func (h *MissionHandler) writeJSONResponse(w http.ResponseWriter, statusCode int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)

	if err := json.NewEncoder(w).Encode(data); err != nil {
		h.logger.ErrorWithFields("Failed to encode JSON response", logger.Err(err))
		http.Error(w, "Internal server error", http.StatusInternalServerError)
	}
}

// writeErrorResponse writes an error response
func (h *MissionHandler) writeErrorResponse(w http.ResponseWriter, statusCode int, message string) {
	errorResp := map[string]interface{}{
		"error":     http.StatusText(statusCode),
		"message":   message,
		"timestamp": time.Now().Format(time.RFC3339),
	}

	h.writeJSONResponse(w, statusCode, errorResp)
}

// getRequestID extracts request ID from context
func getRequestID(ctx context.Context) string {
	// For now, return a simple ID since we don't have the middleware context set up
	return fmt.Sprintf("req_%d", time.Now().UnixNano())
}
