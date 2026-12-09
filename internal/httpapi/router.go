// Package httpapi exposes the Plate Watch HTTP API: it decodes and checks
// requests, calls the read service, maps domain errors to status codes, and
// writes every error in one JSON format: {"error": "...", "details": [...]}.
package httpapi

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/MaximIoan0411/plate-watch/internal/read"
)

// ReadService is what the handlers need from the business logic; the
// service.Service type implements it. Implementations must be safe for
// concurrent use, since handlers run on many goroutines.
type ReadService interface {
	// Record validates, stores and returns a read with a server-generated ID.
	// Invalid input yields an error matching read.ErrInvalidRead.
	Record(ctx context.Context, r read.Read) (read.Read, error)
	// Validate checks r without storing it. Invalid input yields an error
	// matching read.ErrInvalidRead.
	Validate(r read.Read) error
	// Get returns the read with the given ID, or an error matching
	// read.ErrNotFound.
	Get(ctx context.Context, id string) (read.Read, error)
	// Search returns the reads of q.Plate in [q.From, q.To), sorted by
	// timestamp, and a non-nil empty slice when none match. An invalid query
	// yields an error matching read.ErrInvalidQuery.
	Search(ctx context.Context, q read.Query) ([]read.Read, error)
}

// NewRouter returns the HTTP handler for the whole API. It serves:
//
//	GET  /healthz     200 {"status":"ok"}
//	POST /reads       201 with the stored read and a Location header; 400, 413, 500
//	GET  /reads/{id}  200 with the read; 404, 500
//	GET  /reads?plate=P[&from=T][&to=T]
//	                  200 with the plate's reads in [from, to), oldest first; 400, 500
//
// Error responses use the shared JSON format. Requests to unknown paths get
// 404 and wrong methods on known paths get 405 from http.ServeMux, in its own
// plain-text format (see issue #15).
//
// Unexpected errors are logged to logger, with the read ID when one is known
// and never with the plate.
// NewRouter panics if reads or logger is nil.
func NewRouter(reads ReadService, logger *slog.Logger) http.Handler {
	if reads == nil {
		panic("httpapi: NewRouter called with a nil ReadService")
	}
	if logger == nil {
		panic("httpapi: NewRouter called with a nil logger")
	}
	h := &readHandlers{reads: reads, logger: logger}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", handleHealthz)
	mux.HandleFunc("POST /reads", h.create)
	mux.HandleFunc("GET /reads/{id}", h.get)
	mux.HandleFunc("GET /reads", h.search)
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
