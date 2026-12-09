package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/MaximIoan0411/plate-watch/internal/read"
)

const (
	// maxBodyBytes caps request bodies; a read is a few hundred bytes.
	maxBodyBytes = 1 << 20
	// maxIDLength bounds IDs taken from the path. Real IDs are 26 characters;
	// longer ones cannot exist, and rejecting them early keeps logs bounded.
	maxIDLength = 64
)

type readHandlers struct {
	reads  ReadService
	logger *slog.Logger
}

// createReadRequest uses pointers so a missing field (or null) can be told
// apart from a zero value such as "lat": 0.
type createReadRequest struct {
	Plate      *string  `json:"plate"`
	Timestamp  *string  `json:"timestamp"`
	CameraID   *string  `json:"camera_id"`
	Lat        *float64 `json:"lat"`
	Lon        *float64 `json:"lon"`
	Confidence *float64 `json:"confidence"`
}

type readResponse struct {
	ID         string  `json:"id"`
	Plate      string  `json:"plate"`
	Timestamp  string  `json:"timestamp"`
	CameraID   string  `json:"camera_id"`
	Lat        float64 `json:"lat"`
	Lon        float64 `json:"lon"`
	Confidence float64 `json:"confidence"`
}

func toResponse(r read.Read) readResponse {
	return readResponse{
		ID:         r.ID,
		Plate:      r.Plate,
		Timestamp:  r.Timestamp.UTC().Format(time.RFC3339Nano),
		CameraID:   r.CameraID,
		Lat:        r.Lat,
		Lon:        r.Lon,
		Confidence: r.Confidence,
	}
}

func (h *readHandlers) create(w http.ResponseWriter, r *http.Request) {
	var req createReadRequest
	if rerr := decodeBody(w, r, &req); rerr != nil {
		writeError(w, rerr.status, rerr.msg, rerr.details)
		return
	}

	candidate, problems := req.toRead()
	if len(problems) > 0 {
		// Record would save a read whose missing numbers became valid zeros, so
		// only validate it, to report the present fields' problems as well.
		if err := h.reads.Validate(candidate); err != nil {
			var ve *read.ValidationError
			if !errors.As(err, &ve) {
				h.internalError(w, r, "validate read", err)
				return
			}
			problems = mergeProblems(problems, ve.Problems)
		}
		writeError(w, http.StatusBadRequest, "invalid read", problems)
		return
	}

	saved, err := h.reads.Record(r.Context(), candidate)
	if err != nil {
		var ve *read.ValidationError
		if errors.As(err, &ve) {
			writeError(w, http.StatusBadRequest, "invalid read", ve.Problems)
			return
		}
		h.internalError(w, r, "record read", err)
		return
	}

	w.Header().Set("Location", "/reads/"+url.PathEscape(saved.ID))
	writeJSON(w, http.StatusCreated, toResponse(saved))
}

func (h *readHandlers) get(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if len(id) > maxIDLength {
		writeError(w, http.StatusNotFound, "read not found", nil)
		return
	}

	found, err := h.reads.Get(r.Context(), id)
	switch {
	case errors.Is(err, read.ErrNotFound):
		writeError(w, http.StatusNotFound, "read not found", nil)
	case err != nil:
		h.internalError(w, r, "get read", err, slog.String("read_id", id))
	default:
		writeJSON(w, http.StatusOK, toResponse(found))
	}
}

// internalError logs err and answers with a generic 500 that reveals nothing
// about it. Errors from the service identify reads by ID, never by plate.
func (h *readHandlers) internalError(w http.ResponseWriter, r *http.Request, op string, err error, attrs ...slog.Attr) {
	attrs = append(attrs, slog.String("op", op), slog.Any("error", err))
	h.logger.LogAttrs(r.Context(), slog.LevelError, "request failed", attrs...)
	writeError(w, http.StatusInternalServerError, "internal server error", nil)
}

// toRead converts the request into a read, using zero values for missing
// fields, and returns the problems found while doing so: missing fields and a
// timestamp that is not RFC3339.
func (req createReadRequest) toRead() (read.Read, []string) {
	var r read.Read
	var problems []string
	required := func(field string) { problems = append(problems, field+": is required") }

	if req.Plate == nil {
		required("plate")
	} else {
		r.Plate = *req.Plate
	}
	if req.Timestamp == nil {
		required("timestamp")
	} else if ts, err := time.Parse(time.RFC3339, *req.Timestamp); err != nil {
		problems = append(problems, "timestamp: must be an RFC3339 date-time")
	} else {
		r.Timestamp = ts
	}
	if req.CameraID == nil {
		required("camera_id")
	} else {
		r.CameraID = *req.CameraID
	}
	if req.Lat == nil {
		required("lat")
	} else {
		r.Lat = *req.Lat
	}
	if req.Lon == nil {
		required("lon")
	} else {
		r.Lon = *req.Lon
	}
	if req.Confidence == nil {
		required("confidence")
	} else {
		r.Confidence = *req.Confidence
	}
	return r, problems
}

// mergeProblems combines request-level problems with the domain's problems.
// For a field the request already reported (missing or unparsable), the
// domain's problem about its zero value is dropped. The result follows
// fieldRank (the read's JSON fields, then the search parameters, then
// anything else such as unknown names), keeping each field's problems in
// their original order.
func mergeProblems(request, domain []string) []string {
	reported := make(map[string]bool, len(request))
	for _, p := range request {
		reported[problemField(p)] = true
	}
	merged := slices.Clone(request)
	for _, p := range domain {
		if !reported[problemField(p)] {
			merged = append(merged, p)
		}
	}
	slices.SortStableFunc(merged, func(a, b string) int {
		return fieldRank(problemField(a)) - fieldRank(problemField(b))
	})
	return merged
}

func fieldRank(field string) int {
	switch field {
	case "plate":
		return 0
	case "timestamp":
		return 1
	case "camera_id":
		return 2
	case "lat":
		return 3
	case "lon":
		return 4
	case "confidence":
		return 5
	case "from":
		return 6
	case "to":
		return 7
	default:
		return 8
	}
}

func problemField(problem string) string {
	field, _, _ := strings.Cut(problem, ":")
	return field
}

// requestError is a request that cannot be decoded, with the response to send.
type requestError struct {
	status  int
	msg     string
	details []string
}

// decodeBody decodes exactly one JSON object of at most maxBodyBytes from the
// request body into dst, rejecting unknown fields.
func decodeBody(w http.ResponseWriter, r *http.Request, dst any) *requestError {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		return decodeError(err)
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		if tooLarge := asTooLarge(err); tooLarge != nil {
			return tooLarge
		}
		return &requestError{status: http.StatusBadRequest, msg: "request body must contain a single JSON object"}
	}
	return nil
}

func decodeError(err error) *requestError {
	if tooLarge := asTooLarge(err); tooLarge != nil {
		return tooLarge
	}
	badRequest := func(msg string, details ...string) *requestError {
		return &requestError{status: http.StatusBadRequest, msg: msg, details: details}
	}

	var typeErr *json.UnmarshalTypeError
	switch {
	case errors.Is(err, io.EOF):
		return badRequest("request body is empty")
	case errors.As(err, &typeErr):
		if typeErr.Field == "" {
			return badRequest("request body must be a JSON object")
		}
		return badRequest("invalid read", typeErr.Field+": "+expectedType(typeErr.Type))
	}
	// encoding/json has no exported error type for unknown fields, so this
	// matches its message text, which is not part of its API;
	// TestCreateReadBadBody fails if a Go release changes it.
	if name, ok := strings.CutPrefix(err.Error(), `json: unknown field "`); ok {
		return badRequest("invalid read", strings.TrimSuffix(name, `"`)+": unknown field")
	}
	return badRequest("request body is not valid JSON")
}

func asTooLarge(err error) *requestError {
	var maxErr *http.MaxBytesError
	if !errors.As(err, &maxErr) {
		return nil
	}
	return &requestError{
		status:  http.StatusRequestEntityTooLarge,
		msg:     "request body is too large",
		details: []string{fmt.Sprintf("body: must be at most %d bytes", maxErr.Limit)},
	}
}

func expectedType(t reflect.Type) string {
	switch t.Kind() {
	case reflect.String:
		return "must be a string"
	case reflect.Float32, reflect.Float64:
		return "must be a number"
	default:
		return "has the wrong type"
	}
}
