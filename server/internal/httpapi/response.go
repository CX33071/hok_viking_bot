package httpapi

import (
	"encoding/json"
	"net/http"
)

type ErrorBody struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
}

type SuccessResponse struct {
	TraceID string `json:"trace_id"`
	Data    any    `json:"data"`
}

type ErrorResponse struct {
	TraceID string    `json:"trace_id"`
	Error   ErrorBody `json:"error"`
}

func WriteSuccess(w http.ResponseWriter, traceID string, status int, data any) {
	writeJSON(w, status, SuccessResponse{TraceID: traceID, Data: data})
}

func WriteError(w http.ResponseWriter, traceID string, status int, code, message string) {
	writeJSON(w, status, ErrorResponse{
		TraceID: traceID,
		Error: ErrorBody{
			Code:    code,
			Message: message,
		},
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
