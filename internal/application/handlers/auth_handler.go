package handlers

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"mission-control/internal/application/services"
	"mission-control/internal/infrastructure/logger"

	"github.com/gorilla/mux"
)

// AuthHandler handles authentication-related HTTP requests
type AuthHandler struct {
	authService *services.AuthService
	logger      *logger.Logger
}

// NewAuthHandler creates a new authentication handler
func NewAuthHandler(authService *services.AuthService, logger *logger.Logger) *AuthHandler {
	return &AuthHandler{
		authService: authService,
		logger:      logger,
	}
}

// Authenticate handles POST /auth/login
func (h *AuthHandler) Authenticate(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	requestID := getRequestID(ctx)

	h.logger.InfoWithFields("Processing authentication request",
		logger.String("request_id", requestID),
	)

	// Validate content type
	if !strings.Contains(r.Header.Get("Content-Type"), "application/json") {
		h.writeErrorResponse(w, http.StatusBadRequest, "Content-Type must be application/json")
		return
	}

	// Parse request body
	var req services.AuthRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.logger.WarnWithFields("Failed to parse authentication request",
			logger.String("request_id", requestID),
			logger.Err(err),
		)
		h.writeErrorResponse(w, http.StatusBadRequest, "Invalid JSON payload")
		return
	}

	// Extract client information
	req.RemoteIP = getClientIP(r)
	req.UserAgent = r.Header.Get("User-Agent")

	// Authenticate soldier
	response, err := h.authService.Authenticate(ctx, req)
	if err != nil {
		h.logger.WarnWithFields("Authentication failed",
			logger.String("request_id", requestID),
			logger.String("soldier_id", req.SoldierID),
			logger.Err(err),
		)
		h.writeErrorResponse(w, http.StatusUnauthorized, "Authentication failed")
		return
	}

	h.logger.InfoWithFields("Authentication successful",
		logger.String("request_id", requestID),
		logger.String("soldier_id", req.SoldierID),
	)

	h.writeJSONResponse(w, http.StatusOK, response)
}

// RefreshToken handles POST /auth/refresh
func (h *AuthHandler) RefreshToken(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	requestID := getRequestID(ctx)

	// Extract soldier ID from context (set by auth middleware)
	soldierID, ok := ctx.Value("soldier_id").(string)
	if !ok {
		h.writeErrorResponse(w, http.StatusUnauthorized, "Authentication required")
		return
	}

	h.logger.InfoWithFields("Processing token refresh request",
		logger.String("request_id", requestID),
		logger.String("soldier_id", soldierID),
	)

	// Refresh token
	response, err := h.authService.RefreshToken(ctx, soldierID)
	if err != nil {
		h.logger.WarnWithFields("Token refresh failed",
			logger.String("request_id", requestID),
			logger.String("soldier_id", soldierID),
			logger.Err(err),
		)
		h.writeErrorResponse(w, http.StatusUnauthorized, "Token refresh failed")
		return
	}

	h.logger.InfoWithFields("Token refresh successful",
		logger.String("request_id", requestID),
		logger.String("soldier_id", soldierID),
	)

	h.writeJSONResponse(w, http.StatusOK, response)
}

// RevokeToken handles POST /auth/revoke
func (h *AuthHandler) RevokeToken(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	requestID := getRequestID(ctx)

	// Extract soldier ID from context (set by auth middleware)
	soldierID, ok := ctx.Value("soldier_id").(string)
	if !ok {
		h.writeErrorResponse(w, http.StatusUnauthorized, "Authentication required")
		return
	}

	h.logger.InfoWithFields("Processing token revocation request",
		logger.String("request_id", requestID),
		logger.String("soldier_id", soldierID),
	)

	// Revoke token
	if err := h.authService.RevokeToken(ctx, soldierID); err != nil {
		h.logger.ErrorWithFields("Token revocation failed",
			logger.String("request_id", requestID),
			logger.String("soldier_id", soldierID),
			logger.Err(err),
		)
		h.writeErrorResponse(w, http.StatusInternalServerError, "Token revocation failed")
		return
	}

	h.logger.InfoWithFields("Token revocation successful",
		logger.String("request_id", requestID),
		logger.String("soldier_id", soldierID),
	)

	w.WriteHeader(http.StatusNoContent)
}

// GetSessions handles GET /auth/sessions (admin endpoint)
func (h *AuthHandler) GetSessions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	requestID := getRequestID(ctx)

	h.logger.InfoWithFields("Retrieving active sessions",
		logger.String("request_id", requestID),
	)

	// Get active sessions
	sessions := h.authService.GetActiveSessions()

	// Convert to response format (without sensitive token data)
	sessionList := make([]map[string]interface{}, 0, len(sessions))
	for _, session := range sessions {
		sessionInfo := map[string]interface{}{
			"soldier_id":    session.SoldierID,
			"created_at":    session.CreatedAt,
			"last_used":     session.LastUsed,
			"refresh_count": session.RefreshCount,
			"user_agent":    session.UserAgent,
			"remote_ip":     session.RemoteIP,
			"expires_at":    session.Token.ExpiresAt,
			"needs_renewal": session.Token.NeedsRenewal(),
		}
		sessionList = append(sessionList, sessionInfo)
	}

	response := map[string]interface{}{
		"sessions": sessionList,
		"count":    len(sessionList),
	}

	h.logger.InfoWithFields("Active sessions retrieved",
		logger.String("request_id", requestID),
		logger.Int("session_count", len(sessionList)),
	)

	h.writeJSONResponse(w, http.StatusOK, response)
}

// RegisterRoutes registers all authentication-related routes
func (h *AuthHandler) RegisterRoutes(router *mux.Router) {
	// Public authentication routes
	router.HandleFunc("/auth/login", h.Authenticate).Methods("POST")

	// Protected routes (require authentication)
	authRouter := router.PathPrefix("/auth").Subrouter()
	// Note: These routes would use authentication middleware in a complete setup
	authRouter.HandleFunc("/refresh", h.RefreshToken).Methods("POST")
	authRouter.HandleFunc("/revoke", h.RevokeToken).Methods("POST")
	authRouter.HandleFunc("/sessions", h.GetSessions).Methods("GET")
}

// Helper methods

// writeJSONResponse writes a JSON response
func (h *AuthHandler) writeJSONResponse(w http.ResponseWriter, statusCode int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)

	if err := json.NewEncoder(w).Encode(data); err != nil {
		h.logger.ErrorWithFields("Failed to encode JSON response", logger.Err(err))
		http.Error(w, "Internal server error", http.StatusInternalServerError)
	}
}

// writeErrorResponse writes an error response
func (h *AuthHandler) writeErrorResponse(w http.ResponseWriter, statusCode int, message string) {
	errorResp := map[string]interface{}{
		"error":     http.StatusText(statusCode),
		"message":   message,
		"timestamp": time.Now().Format(time.RFC3339),
	}

	h.writeJSONResponse(w, statusCode, errorResp)
}

// getClientIP extracts the client IP address from the request
func getClientIP(r *http.Request) string {
	// Check X-Forwarded-For header first (in case of proxy)
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		// X-Forwarded-For can contain multiple IPs, take the first one
		if idx := strings.Index(xff, ","); idx != -1 {
			return strings.TrimSpace(xff[:idx])
		}
		return strings.TrimSpace(xff)
	}

	// Check X-Real-IP header
	if xri := r.Header.Get("X-Real-IP"); xri != "" {
		return strings.TrimSpace(xri)
	}

	// Fall back to RemoteAddr
	if idx := strings.LastIndex(r.RemoteAddr, ":"); idx != -1 {
		return r.RemoteAddr[:idx]
	}
	return r.RemoteAddr
}
