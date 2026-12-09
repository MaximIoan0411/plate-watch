package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MaximIoan0411/plate-watch/internal/read"
)

var searchT0 = testNow.Add(-3 * time.Hour)

func rfc(t time.Time) string { return t.Format(time.RFC3339) }

// seedReads records reads of AB12C at t0, t0+1h and t0+2h (out of order) and
// one of AB12D at t0+1h, and returns their IDs keyed by a short label.
func seedReads(t *testing.T, svc interface {
	Record(context.Context, read.Read) (read.Read, error)
}) map[string]string {
	t.Helper()
	seed := []struct {
		label, plate string
		ts           time.Time
	}{
		{"c+2h", "AB12C", searchT0.Add(2 * time.Hour)},
		{"c+0h", "ab-12c", searchT0},
		{"d+1h", "AB12D", searchT0.Add(time.Hour)},
		{"c+1h", "AB 12 C", searchT0.Add(time.Hour)},
	}
	ids := make(map[string]string, len(seed))
	for _, s := range seed {
		saved, err := svc.Record(context.Background(), read.Read{
			Plate: s.plate, Timestamp: s.ts, CameraID: "cam-1", Lat: 1, Lon: 2, Confidence: 0.5,
		})
		if err != nil {
			t.Fatalf("Record(%s) = %v", s.label, err)
		}
		ids[s.label] = saved.ID
	}
	return ids
}

func TestSearchReads(t *testing.T) {
	tests := []struct {
		name   string
		params url.Values
		want   []string
	}{
		{name: "from included, to excluded", params: url.Values{"plate": {"AB12C"}, "from": {rfc(searchT0)}, "to": {rfc(searchT0.Add(2 * time.Hour))}},
			want: []string{"c+0h", "c+1h"}},
		{name: "to one second after the last read", params: url.Values{"plate": {"AB12C"}, "from": {rfc(searchT0)}, "to": {rfc(searchT0.Add(2*time.Hour + time.Second))}},
			want: []string{"c+0h", "c+1h", "c+2h"}},
		{name: "from one second after the first read", params: url.Values{"plate": {"AB12C"}, "from": {rfc(searchT0.Add(time.Second))}},
			want: []string{"c+1h", "c+2h"}},
		{name: "only from", params: url.Values{"plate": {"AB12C"}, "from": {rfc(searchT0.Add(time.Hour))}},
			want: []string{"c+1h", "c+2h"}},
		{name: "only to", params: url.Values{"plate": {"AB12C"}, "to": {rfc(searchT0.Add(time.Hour))}},
			want: []string{"c+0h"}},
		{name: "neither bound", params: url.Values{"plate": {"AB12C"}},
			want: []string{"c+0h", "c+1h", "c+2h"}},
		{name: "bounds in another time zone", params: url.Values{"plate": {"AB12C"}, "from": {searchT0.Add(time.Hour).In(time.FixedZone("UTC+2", 2*60*60)).Format(time.RFC3339)}},
			want: []string{"c+1h", "c+2h"}},
		{name: "plate normalized like on write", params: url.Values{"plate": {"ab-12c"}},
			want: []string{"c+0h", "c+1h", "c+2h"}},
		{name: "plate with spaces", params: url.Values{"plate": {" ab 12 c "}},
			want: []string{"c+0h", "c+1h", "c+2h"}},
		{name: "other plate", params: url.Values{"plate": {"AB12D"}},
			want: []string{"d+1h"}},
		{name: "from equals to", params: url.Values{"plate": {"AB12C"}, "from": {rfc(searchT0)}, "to": {rfc(searchT0)}},
			want: []string{}},
		{name: "no match", params: url.Values{"plate": {"ZZ99"}},
			want: []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := newRealService()
			ids := seedReads(t, svc)
			srv, _ := newServer(t, svc)

			resp, body := do(t, srv, http.MethodGet, "/reads?"+tt.params.Encode(), "")

			if resp.StatusCode != http.StatusOK {
				t.Fatalf("status = %d, want 200; body %s", resp.StatusCode, body)
			}
			if got := resp.Header.Get("Content-Type"); got != "application/json" {
				t.Errorf("Content-Type = %q, want application/json", got)
			}
			if len(tt.want) == 0 && strings.TrimSpace(string(body)) != "[]" {
				t.Errorf("body = %s, want []", body)
			}
			var got []readBody
			dec := json.NewDecoder(bytes.NewReader(body))
			dec.DisallowUnknownFields()
			if err := dec.Decode(&got); err != nil {
				t.Fatalf("decode %s: %v", body, err)
			}
			want := make([]string, 0, len(tt.want))
			for _, label := range tt.want {
				want = append(want, ids[label])
			}
			gotIDs := make([]string, 0, len(got))
			for _, r := range got {
				gotIDs = append(gotIDs, r.ID)
			}
			if !slices.Equal(gotIDs, want) {
				t.Errorf("ids = %q, want %q (%q)", gotIDs, want, tt.want)
			}
			if !slices.IsSortedFunc(got, func(a, b readBody) int { return strings.Compare(a.Timestamp, b.Timestamp) }) {
				t.Errorf("results not sorted by timestamp: %+v", got)
			}
		})
	}
}

func TestSearchReadsInvalid(t *testing.T) {
	const (
		required   = "plate: is required"
		fromFormat = "from: must be an RFC3339 date-time"
		toFormat   = "to: must be an RFC3339 date-time"
	)
	tests := []struct {
		name  string
		query string
		want  []string
	}{
		{name: "no parameters", query: "", want: []string{required}},
		{name: "plate missing", query: "from=2026-12-09T08:00:00Z", want: []string{required}},
		{name: "plate empty", query: "plate=", want: []string{required}},
		{name: "plate only separators", query: "plate=+-+", want: []string{required}},
		{name: "plate invalid", query: "plate=_", want: []string{"plate: must be 2-10 characters", "plate: must contain only A-Z and 0-9"}},
		{name: "from not RFC3339", query: "plate=AB12C&from=2026-12-09", want: []string{fromFormat}},
		{name: "to not RFC3339", query: "plate=AB12C&to=yesterday", want: []string{toFormat}},
		{name: "from present but empty", query: "plate=AB12C&from=", want: []string{fromFormat}},
		{name: "to present but empty", query: "plate=AB12C&to=", want: []string{toFormat}},
		{name: "from after to", query: "plate=AB12C&from=2026-12-09T08:00:01Z&to=2026-12-09T08:00:00Z", want: []string{"from: must not be after to"}},
		{name: "every problem at once", query: "from=x&to=y&camera=1",
			want: []string{required, fromFormat, toFormat, "camera: unknown parameter"}},
		{name: "repeated plate", query: "plate=AB12C&plate=AB12D", want: []string{"plate: must be given once"}},
		{name: "repeated from", query: "plate=AB12C&from=2026-12-09T08:00:00Z&from=2026-12-09T09:00:00Z", want: []string{"from: must be given once"}},
		{name: "repeated to", query: "plate=AB12C&to=2026-12-09T08:00:00Z&to=2026-12-09T09:00:00Z", want: []string{"to: must be given once"}},
		{name: "unknown name with a colon is quoted", query: "plate:x=1", want: []string{required, `"plate:x": unknown parameter`}},
		{name: "unknown parameter", query: "plate=AB12C&camera=cam-1", want: []string{"camera: unknown parameter"}},
		{name: "typo of a bound", query: "plate=AB12C&form=2026-12-09T08:00:00Z", want: []string{"form: unknown parameter"}},
		{name: "bad percent-escape in a bound", query: "plate=AB12C&from=%zz", want: []string{"query: must be valid URL encoding"}},
		{name: "semicolon separator", query: "plate=AB12C&to=2026-12-09T08:00:00Z;x", want: []string{"query: must be valid URL encoding"}},
		{name: "10 parameters, the most allowed", query: "plate=AB12C&a=1&b=1&c=1&d=1&e=1&f=1&g=1&h=1&i=1", want: []string{
			"a: unknown parameter", "b: unknown parameter", "c: unknown parameter", "d: unknown parameter", "e: unknown parameter",
			"f: unknown parameter", "g: unknown parameter", "h: unknown parameter", "i: unknown parameter",
		}},
		{name: "11 parameters", query: "plate=AB12C&a=1&b=1&c=1&d=1&e=1&f=1&g=1&h=1&i=1&j=1", want: []string{"query: must have at most 10 parameters"}},
		{name: "repeated names count once", query: "plate=AB12C&a=1&a=2&a=3&a=4&a=5&a=6&a=7&a=8&a=9&a=10&a=11", want: []string{"a: unknown parameter"}},
		{name: "bad percent-escape in a name", query: "plate=AB12C&%zz=1", want: []string{"query: must be valid URL encoding"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv, _ := newServer(t, newRealService())

			resp, body := do(t, srv, http.MethodGet, "/reads?"+tt.query, "")

			e := decodeError(t, resp, body, http.StatusBadRequest)
			if e.Error != "invalid query" || !slices.Equal(e.Details, tt.want) {
				t.Errorf("body = %+v, want error %q with details %q", e, "invalid query", tt.want)
			}
		})
	}
}

func TestSearchReadsUnexpectedError(t *testing.T) {
	srv, logs := newServer(t, &failingService{err: errors.New("disk on fire")})

	resp, body := do(t, srv, http.MethodGet, "/reads?plate=ab-12c&from=2026-12-09T08:00:00Z", "")

	e := decodeError(t, resp, body, http.StatusInternalServerError)
	if e.Error != "internal server error" || len(e.Details) != 0 {
		t.Errorf("body = %+v, want a generic error with no details", e)
	}
	if strings.Contains(string(body), "disk") {
		t.Errorf("body %s leaks the internal error", body)
	}
	for _, want := range []string{`"op":"search reads"`, `"error":"disk on fire"`} {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("logs do not contain %s:\n%s", want, logs.String())
		}
	}
}

func TestSearchReadsOtherValidationErrorIsInternal(t *testing.T) {
	wrongKind := &read.ValidationError{Err: read.ErrInvalidRead, Problems: []string{"plate: is required"}}
	srv, logs := newServer(t, &failingService{err: wrongKind})

	resp, body := do(t, srv, http.MethodGet, "/reads?plate=AB12C", "")

	e := decodeError(t, resp, body, http.StatusInternalServerError)
	if e.Error != "internal server error" || len(e.Details) != 0 {
		t.Errorf("body = %+v, want a generic 500: only ErrInvalidQuery is the client's fault", e)
	}
	if !strings.Contains(logs.String(), `"op":"search reads"`) {
		t.Errorf("logs do not record the failed search:\n%s", logs.String())
	}
}
