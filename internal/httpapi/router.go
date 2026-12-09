// Package httpapi exposes the Plate Watch HTTP API.
package httpapi

import (
	"net/http"
)

// NewRouter returns the HTTP handler for the whole API. It serves:
//
//	GET /healthz  200, application/json, {"status":"ok"}
//
// Requests to unknown paths get 404 and wrong methods on known paths get 405.
func NewRouter() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", handleHealthz)
	return mux
}

// healthzBody is a constant so the liveness probe cannot fail on encoding.
const healthzBody = `{"status":"ok"}` + "\n"

func handleHealthz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	// A write error means the client went away; there is no one left to tell.
	_, _ = w.Write([]byte(healthzBody))
}
