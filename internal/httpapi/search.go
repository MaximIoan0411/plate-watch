package httpapi

import (
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/MaximIoan0411/plate-watch/internal/read"
)

// maxSearchParams caps the distinct query parameter names of GET /reads. Only
// three are valid; the rest of the headroom lets a client see several mistakes
// at once.
const maxSearchParams = 10

// isSearchParam reports whether name is one of the query parameters GET /reads accepts.
func isSearchParam(name string) bool {
	return name == "plate" || name == "from" || name == "to"
}

func (h *readHandlers) search(w http.ResponseWriter, r *http.Request) {
	// Not r.URL.Query(): it silently drops pairs it cannot parse, so a
	// malformed bound such as from=%zz would quietly widen the search.
	values, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid query", []string{"query: must be valid URL encoding"})
		return
	}
	// Every unknown parameter becomes one entry in details, so without a cap
	// a long query string would make the 400 response many times larger.
	if len(values) > maxSearchParams {
		writeError(w, http.StatusBadRequest, "invalid query",
			[]string{fmt.Sprintf("query: must have at most %d parameters", maxSearchParams)})
		return
	}

	q, problems := parseSearchQuery(values)
	if len(problems) > 0 {
		// The parameters that did parse still get the domain's checks, so one
		// 400 lists every problem.
		if err := q.Validate(); err != nil {
			var ve *read.ValidationError
			if errors.As(err, &ve) {
				problems = mergeProblems(problems, ve.Problems)
			}
		}
		writeError(w, http.StatusBadRequest, "invalid query", problems)
		return
	}

	found, err := h.reads.Search(r.Context(), q)
	if err != nil {
		var ve *read.ValidationError
		if errors.Is(err, read.ErrInvalidQuery) && errors.As(err, &ve) {
			writeError(w, http.StatusBadRequest, "invalid query", ve.Problems)
			return
		}
		h.internalError(w, r, "search reads", err)
		return
	}

	out := make([]readResponse, 0, len(found))
	for _, rd := range found {
		out = append(out, toResponse(rd))
	}
	writeJSON(w, http.StatusOK, out)
}

// parseSearchQuery turns the query parameters into a read.Query and returns
// the problems found while doing so: unknown or repeated parameters and
// bounds that are not RFC3339. A bound that is absent stays zero (open); a
// bound that is present but empty is a problem. The plate's own rules are
// left to read.Query.Validate.
func parseSearchQuery(values url.Values) (read.Query, []string) {
	var q read.Query
	var problems []string

	// Sorted so the problems come out in the same order on every request.
	for _, name := range slices.Sorted(maps.Keys(values)) {
		if !isSearchParam(name) {
			problems = append(problems, problemName(name)+": unknown parameter")
		}
	}

	single := func(name string) (string, bool) {
		vals, ok := values[name]
		if !ok {
			return "", false
		}
		if len(vals) > 1 {
			problems = append(problems, name+": must be given once")
			return "", false
		}
		return vals[0], true
	}
	bound := func(name string) time.Time {
		v, ok := single(name)
		if !ok {
			return time.Time{}
		}
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			problems = append(problems, name+": must be an RFC3339 date-time")
			return time.Time{}
		}
		return t
	}

	q.Plate, _ = single("plate")
	q.From = bound("from")
	q.To = bound("to")
	return q, problems
}

// problemName returns a client-supplied parameter name for use in a
// "<field>: <problem>" entry. A name containing ':' is quoted, so the entry
// cannot be mistaken for a problem of another field (e.g. "plate:x"):
// mergeProblems takes a problem's field to be the text before its first ':',
// which for a quoted name starts with '"' and so matches no real field.
func problemName(name string) string {
	if strings.Contains(name, ":") {
		return strconv.Quote(name)
	}
	return name
}
