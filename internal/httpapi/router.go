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
// Every error response uses the shared JSON format, including 404 for an
// unknown path ({"error":"not found"}) and 405 for a wrong method on a known
// path ({"error":"method not allowed"}, with the Allow header).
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
	return jsonMuxErrors(mux)
}

// healthzBody is a constant so the liveness probe cannot fail on encoding.
const healthzBody = `{"status":"ok"}` + "\n"

func handleHealthz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	// A write error means the client went away; there is no one left to tell.
	_, _ = w.Write([]byte(healthzBody))
}

// jsonMuxErrors serves mux, but answers in the shared JSON format when mux
// itself would answer 404 (no route for the path) or 405 (a route for the
// path, not for the method; its Allow header is kept). Requests that match a
// route, including mux's redirects to a cleaned path, go to mux untouched, so
// a handler's own 404 keeps its message.
func jsonMuxErrors(mux *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fallback, pattern := mux.Handler(r)
		if pattern != "" {
			mux.ServeHTTP(w, r)
			return
		}

		// An empty pattern means mux's own 404 or 405 handler. Running it on a
		// recorder tells which one, and gives the Allow header of a 405.
		rec := &statusRecorder{header: make(http.Header), status: http.StatusOK}
		fallback.ServeHTTP(rec, r)

		if rec.status == http.StatusMethodNotAllowed {
			w.Header()["Allow"] = rec.header.Values("Allow")
			writeError(w, http.StatusMethodNotAllowed, "method not allowed", nil)
			return
		}
		writeError(w, http.StatusNotFound, "not found", nil)
	})
}

// statusRecorder records the status and headers of a response and discards
// its body.
type statusRecorder struct {
	header http.Header
	status int
	wrote  bool
}

func (s *statusRecorder) Header() http.Header { return s.header }

func (s *statusRecorder) WriteHeader(status int) {
	if !s.wrote {
		s.status = status
		s.wrote = true
	}
}

func (s *statusRecorder) Write(p []byte) (int, error) {
	s.WriteHeader(http.StatusOK)
	return len(p), nil
}
