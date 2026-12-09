package httpapi

import (
	"encoding/json"
	"net/http"
)

// errorResponse is the one JSON error format shared by every handler.
type errorResponse struct {
	Error   string   `json:"error"`
	Details []string `json:"details"`
}

// writeError writes status with {"error": msg, "details": details}. details is
// always a JSON array, never null.
func writeError(w http.ResponseWriter, status int, msg string, details []string) {
	if details == nil {
		details = []string{}
	}
	writeJSON(w, status, errorResponse{Error: msg, Details: details})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	// The status is already sent, so an encoding or write error (in practice a
	// client that went away) cannot be reported to the client anymore.
	_ = json.NewEncoder(w).Encode(v)
}
