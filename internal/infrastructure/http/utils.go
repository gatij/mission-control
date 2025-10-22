package http

import (
	"encoding/json"
	"net/http"
	"time"
)

// ErrorResponse represents an error response structure
type ErrorResponse struct {
	Error     string `json:"error"`
	Message   string `json:"message"`
	RequestID string `json:"request_id,omitempty"`
	Timestamp string `json:"timestamp"`
}

// SuccessResponse represents a success response structure
type SuccessResponse struct {
	Data      interface{} `json:"data"`
	Message   string      `json:"message,omitempty"`
	RequestID string      `json:"request_id,omitempty"`
	Timestamp string      `json:"timestamp"`
}

// WriteJSONResponse writes a JSON response
func WriteJSONResponse(w http.ResponseWriter, statusCode int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)

	if err := json.NewEncoder(w).Encode(data); err != nil {
		// If encoding fails, write a basic error response
		http.Error(w, "Failed to encode response", http.StatusInternalServerError)
	}
}

// WriteErrorResponse writes an error response
func WriteErrorResponse(w http.ResponseWriter, statusCode int, message string, err error) {
	requestID := getRequestIDFromRequest(w)

	errorResp := ErrorResponse{
		Error:     http.StatusText(statusCode),
		Message:   message,
		RequestID: requestID,
		Timestamp: getCurrentTimestamp(),
	}

	// If there's an underlying error, include it in development mode
	if err != nil && isDevelopmentMode() {
		errorResp.Message += ": " + err.Error()
	}

	WriteJSONResponse(w, statusCode, errorResp)
}

// WriteSuccessResponse writes a success response
func WriteSuccessResponse(w http.ResponseWriter, statusCode int, data interface{}, message string) {
	requestID := getRequestIDFromRequest(w)

	successResp := SuccessResponse{
		Data:      data,
		Message:   message,
		RequestID: requestID,
		Timestamp: getCurrentTimestamp(),
	}

	WriteJSONResponse(w, statusCode, successResp)
}

// WriteCreatedResponse writes a 201 Created response
func WriteCreatedResponse(w http.ResponseWriter, data interface{}, message string) {
	WriteSuccessResponse(w, http.StatusCreated, data, message)
}

// WriteAcceptedResponse writes a 202 Accepted response
func WriteAcceptedResponse(w http.ResponseWriter, data interface{}, message string) {
	WriteSuccessResponse(w, http.StatusAccepted, data, message)
}

// WriteNoContentResponse writes a 204 No Content response
func WriteNoContentResponse(w http.ResponseWriter) {
	w.WriteHeader(http.StatusNoContent)
}

// WriteBadRequestResponse writes a 400 Bad Request response
func WriteBadRequestResponse(w http.ResponseWriter, message string, err error) {
	WriteErrorResponse(w, http.StatusBadRequest, message, err)
}

// WriteUnauthorizedResponse writes a 401 Unauthorized response
func WriteUnauthorizedResponse(w http.ResponseWriter, message string) {
	WriteErrorResponse(w, http.StatusUnauthorized, message, nil)
}

// WriteForbiddenResponse writes a 403 Forbidden response
func WriteForbiddenResponse(w http.ResponseWriter, message string) {
	WriteErrorResponse(w, http.StatusForbidden, message, nil)
}

// WriteNotFoundResponse writes a 404 Not Found response
func WriteNotFoundResponse(w http.ResponseWriter, message string) {
	WriteErrorResponse(w, http.StatusNotFound, message, nil)
}

// WriteConflictResponse writes a 409 Conflict response
func WriteConflictResponse(w http.ResponseWriter, message string, err error) {
	WriteErrorResponse(w, http.StatusConflict, message, err)
}

// WriteInternalServerErrorResponse writes a 500 Internal Server Error response
func WriteInternalServerErrorResponse(w http.ResponseWriter, message string, err error) {
	WriteErrorResponse(w, http.StatusInternalServerError, message, err)
}

// WriteServiceUnavailableResponse writes a 503 Service Unavailable response
func WriteServiceUnavailableResponse(w http.ResponseWriter, message string, err error) {
	WriteErrorResponse(w, http.StatusServiceUnavailable, message, err)
}

// Helper functions

// getRequestIDFromRequest extracts request ID from response writer headers
func getRequestIDFromRequest(w http.ResponseWriter) string {
	if requestID := w.Header().Get("X-Request-ID"); requestID != "" {
		return requestID
	}
	return "unknown"
}

// getCurrentTimestamp returns current timestamp in RFC3339 format
func getCurrentTimestamp() string {
	return getCurrentTime().Format("2006-01-02T15:04:05Z07:00")
}

// getCurrentTime returns current time (can be mocked for testing)
var getCurrentTime = func() timeProvider {
	return realTime{}
}

// timeProvider interface for mocking time
type timeProvider interface {
	Format(string) string
}

// realTime implements timeProvider using actual time
type realTime struct{}

func (rt realTime) Format(layout string) string {
	return time.Now().Format(layout)
}

// isDevelopmentMode checks if we're in development mode
func isDevelopmentMode() bool {
	// This should be configurable, but for now return false for security
	return false
}

// ParseJSONRequest parses JSON request body into the provided struct
func ParseJSONRequest(r *http.Request, dest interface{}) error {
	if r.Body == nil {
		return http.ErrMissingFile
	}

	defer r.Body.Close()
	return json.NewDecoder(r.Body).Decode(dest)
}

// ValidateContentType checks if the request has the correct content type
func ValidateContentType(r *http.Request, expectedType string) bool {
	contentType := r.Header.Get("Content-Type")
	return contentType == expectedType
}
