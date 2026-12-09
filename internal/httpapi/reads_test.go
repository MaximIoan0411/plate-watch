package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/MaximIoan0411/plate-watch/internal/read"
)

const maxBodyBytes = 1 << 20

type readBody struct {
	ID         string  `json:"id"`
	Plate      string  `json:"plate"`
	Timestamp  string  `json:"timestamp"`
	CameraID   string  `json:"camera_id"`
	Lat        float64 `json:"lat"`
	Lon        float64 `json:"lon"`
	Confidence float64 `json:"confidence"`
}

// validFields returns the fields of a valid POST /reads body as a map, so a
// test can delete or change one before encoding it.
func validFields() map[string]any {
	return map[string]any{
		"plate":      " ab-12 c ",
		"timestamp":  "2026-12-09T13:30:00+02:00",
		"camera_id":  "cam-1",
		"lat":        44.43,
		"lon":        26.1,
		"confidence": 0.9,
	}
}

func encode(t *testing.T, fields map[string]any) string {
	t.Helper()
	b, err := json.Marshal(fields)
	if err != nil {
		t.Fatalf("encode body: %v", err)
	}
	return string(b)
}

func decodeRead(t *testing.T, body []byte) readBody {
	t.Helper()
	var r readBody
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&r); err != nil {
		t.Fatalf("decode read %s: %v", body, err)
	}
	return r
}

// assertNothingStored fails the test if the service holds any read of the
// test plate.
func assertNothingStored(t *testing.T, svc interface {
	Search(context.Context, read.Query) ([]read.Read, error)
}) {
	t.Helper()
	got, err := svc.Search(context.Background(), read.Query{Plate: "AB12C"})
	if err != nil {
		t.Fatalf("Search = %v", err)
	}
	if len(got) != 0 {
		t.Errorf("store holds %d reads, want none", len(got))
	}
}

func TestCreateRead(t *testing.T) {
	srv, _ := newServer(t, newRealService())

	resp, body := do(t, srv, http.MethodPost, "/reads", encode(t, validFields()))

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body %s", resp.StatusCode, body)
	}
	if got := resp.Header.Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", got)
	}
	created := decodeRead(t, body)
	want := readBody{
		ID:         created.ID,
		Plate:      "AB12C",
		Timestamp:  "2026-12-09T11:30:00Z",
		CameraID:   "cam-1",
		Lat:        44.43,
		Lon:        26.1,
		Confidence: 0.9,
	}
	if created != want {
		t.Errorf("body = %+v, want %+v", created, want)
	}
	if len(created.ID) != 26 {
		t.Errorf("id = %q, want a 26-character server ID", created.ID)
	}
	if got, want := resp.Header.Get("Location"), "/reads/"+created.ID; got != want {
		t.Fatalf("Location = %q, want %q", got, want)
	}

	getResp, getBody := do(t, srv, http.MethodGet, resp.Header.Get("Location"), "")
	if getResp.StatusCode != http.StatusOK {
		t.Fatalf("GET Location status = %d, want 200; body %s", getResp.StatusCode, getBody)
	}
	if got := decodeRead(t, getBody); got != created {
		t.Errorf("GET Location = %+v, want %+v", got, created)
	}
}

func TestCreateReadZeroCoordinatesAreValid(t *testing.T) {
	srv, _ := newServer(t, newRealService())
	fields := validFields()
	fields["lat"], fields["lon"], fields["confidence"] = 0, 0, 0

	resp, body := do(t, srv, http.MethodPost, "/reads", encode(t, fields))

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status = %d, want 201: a present 0 is not missing; body %s", resp.StatusCode, body)
	}
}

func TestCreateReadMissingField(t *testing.T) {
	tests := []struct {
		name   string
		modify func(f map[string]any)
		want   []string
	}{
		{name: "plate", modify: func(f map[string]any) { delete(f, "plate") }, want: []string{"plate: is required"}},
		{name: "timestamp", modify: func(f map[string]any) { delete(f, "timestamp") }, want: []string{"timestamp: is required"}},
		{name: "camera_id", modify: func(f map[string]any) { delete(f, "camera_id") }, want: []string{"camera_id: is required"}},
		{name: "lat", modify: func(f map[string]any) { delete(f, "lat") }, want: []string{"lat: is required"}},
		{name: "lon", modify: func(f map[string]any) { delete(f, "lon") }, want: []string{"lon: is required"}},
		{name: "confidence", modify: func(f map[string]any) { delete(f, "confidence") }, want: []string{"confidence: is required"}},
		{name: "lat null", modify: func(f map[string]any) { f["lat"] = nil }, want: []string{"lat: is required"}},
		{name: "every field", modify: func(f map[string]any) { clear(f) }, want: []string{
			"plate: is required", "timestamp: is required", "camera_id: is required",
			"lat: is required", "lon: is required", "confidence: is required",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := newRealService()
			srv, _ := newServer(t, svc)
			fields := validFields()
			tt.modify(fields)

			resp, body := do(t, srv, http.MethodPost, "/reads", encode(t, fields))

			e := decodeError(t, resp, body, http.StatusBadRequest)
			if e.Error != "invalid read" || !slices.Equal(e.Details, tt.want) {
				t.Errorf("body = %+v, want error %q with details %q", e, "invalid read", tt.want)
			}
			assertNothingStored(t, svc)
		})
	}
}

func TestCreateReadReportsAllProblems(t *testing.T) {
	tests := []struct {
		name   string
		modify func(f map[string]any)
		want   []string
	}{
		{
			name: "missing and invalid fields together",
			modify: func(f map[string]any) {
				f["plate"] = "_"
				f["timestamp"] = "yesterday"
				f["camera_id"] = strings.Repeat("c", 65)
				delete(f, "lat")
				f["confidence"] = 1.5
			},
			want: []string{
				"plate: must be 2-10 characters",
				"plate: must contain only A-Z and 0-9",
				"timestamp: must be an RFC3339 date-time",
				"camera_id: must be at most 64 characters",
				"lat: is required",
				"confidence: must be between 0 and 1",
			},
		},
		{
			name:   "every field present, domain rules only",
			modify: func(f map[string]any) { f["plate"] = "A"; f["lon"] = -180.5 },
			want:   []string{"plate: must be 2-10 characters", "lon: must be between -180 and 180"},
		},
		{
			name:   "timestamp too far in the future",
			modify: func(f map[string]any) { f["timestamp"] = "2026-12-09T12:05:00.000000001Z" },
			want:   []string{"timestamp: must be at most 5 minutes in the future"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := newRealService()
			srv, _ := newServer(t, svc)
			fields := validFields()
			tt.modify(fields)

			resp, body := do(t, srv, http.MethodPost, "/reads", encode(t, fields))

			e := decodeError(t, resp, body, http.StatusBadRequest)
			if e.Error != "invalid read" || !slices.Equal(e.Details, tt.want) {
				t.Errorf("body = %+v, want error %q with details %q", e, "invalid read", tt.want)
			}
			assertNothingStored(t, svc)
		})
	}
}

func TestCreateReadBadBody(t *testing.T) {
	valid := `{"plate":"AB12C","timestamp":"2026-12-09T11:00:00Z","camera_id":"cam-1","lat":1,"lon":2,"confidence":0.5}`
	tests := []struct {
		name        string
		body        string
		wantError   string
		wantDetails []string
	}{
		{name: "truncated JSON", body: `{"plate":`, wantError: "request body is not valid JSON"},
		{name: "invalid JSON", body: `{plate: "AB12C"}`, wantError: "request body is not valid JSON"},
		{name: "empty body", body: "", wantError: "request body is empty"},
		{name: "timestamp not RFC3339", body: strings.Replace(valid, "2026-12-09T11:00:00Z", "2026-12-09 11:00", 1),
			wantError: "invalid read", wantDetails: []string{"timestamp: must be an RFC3339 date-time"}},
		{name: "plate is a number", body: strings.Replace(valid, `"AB12C"`, `12`, 1),
			wantError: "invalid read", wantDetails: []string{"plate: must be a string"}},
		{name: "lat is a string", body: strings.Replace(valid, `"lat":1`, `"lat":"1"`, 1),
			wantError: "invalid read", wantDetails: []string{"lat: must be a number"}},
		{name: "unknown field", body: strings.Replace(valid, `{`, `{"speed":50,`, 1),
			wantError: "invalid read", wantDetails: []string{"speed: unknown field"}},
		{name: "client-sent id is an unknown field", body: strings.Replace(valid, `{`, `{"id":"mine",`, 1),
			wantError: "invalid read", wantDetails: []string{"id: unknown field"}},
		{name: "second JSON value", body: valid + valid, wantError: "request body must contain a single JSON object"},
		{name: "trailing garbage", body: valid + "x", wantError: "request body must contain a single JSON object"},
		{name: "top-level array", body: `[` + valid + `]`, wantError: "request body must be a JSON object"},
		{name: "top-level string", body: `"AB12C"`, wantError: "request body must be a JSON object"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := newRealService()
			srv, _ := newServer(t, svc)

			resp, body := do(t, srv, http.MethodPost, "/reads", tt.body)

			e := decodeError(t, resp, body, http.StatusBadRequest)
			want := tt.wantDetails
			if want == nil {
				want = []string{}
			}
			if e.Error != tt.wantError || !slices.Equal(e.Details, want) {
				t.Errorf("body = %+v, want error %q with details %q", e, tt.wantError, want)
			}
			assertNothingStored(t, svc)
		})
	}
}

func TestCreateReadBodyLimit(t *testing.T) {
	valid := encode(t, validFields())
	tests := []struct {
		name         string
		size         int
		insideObject bool
		wantStatus   int
	}{
		{name: "exactly 1 MiB", size: maxBodyBytes, wantStatus: http.StatusCreated},
		{name: "1 MiB plus one byte", size: maxBodyBytes + 1, wantStatus: http.StatusRequestEntityTooLarge},
		{name: "far over the limit", size: 4 * maxBodyBytes, wantStatus: http.StatusRequestEntityTooLarge},
		{name: "limit crossed inside the JSON object", size: maxBodyBytes, insideObject: true, wantStatus: http.StatusRequestEntityTooLarge},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := newRealService()
			srv, _ := newServer(t, svc)
			// Trailing whitespace is valid JSON, so only the size decides the outcome.
			body := valid + strings.Repeat(" ", tt.size-len(valid))
			if tt.insideObject {
				body = strings.Replace(valid, `"cam-1"`, `"`+strings.Repeat("c", tt.size)+`"`, 1)
			}

			resp, respBody := do(t, srv, http.MethodPost, "/reads", body)

			if tt.wantStatus == http.StatusCreated {
				if resp.StatusCode != http.StatusCreated {
					t.Fatalf("status = %d, want 201; body %s", resp.StatusCode, respBody)
				}
				return
			}
			e := decodeError(t, resp, respBody, tt.wantStatus)
			want := []string{"body: must be at most 1048576 bytes"}
			if e.Error != "request body is too large" || !slices.Equal(e.Details, want) {
				t.Errorf("body = %+v, want error %q with details %q", e, "request body is too large", want)
			}
			assertNothingStored(t, svc)
		})
	}
}

func TestGetRead(t *testing.T) {
	svc := newRealService()
	srv, _ := newServer(t, svc)
	resp, body := do(t, srv, http.MethodPost, "/reads", encode(t, validFields()))
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create: status = %d; body %s", resp.StatusCode, body)
	}
	created := decodeRead(t, body)

	tests := []struct {
		name string
		id   string
		want int
	}{
		{name: "known id", id: created.ID, want: http.StatusOK},
		{name: "unknown id", id: "AAAAAAAAAAAAAAAAAAAAAAAAAA", want: http.StatusNotFound},
		{name: "id in another case", id: strings.ToLower(created.ID), want: http.StatusNotFound},
		{name: "64-character unknown id", id: strings.Repeat("A", 64), want: http.StatusNotFound},
		{name: "65-character id", id: strings.Repeat("A", 65), want: http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp, body := do(t, srv, http.MethodGet, "/reads/"+tt.id, "")

			if tt.want == http.StatusOK {
				if resp.StatusCode != http.StatusOK {
					t.Fatalf("status = %d, want 200; body %s", resp.StatusCode, body)
				}
				if got := decodeRead(t, body); got != created {
					t.Errorf("body = %+v, want %+v", got, created)
				}
				return
			}
			e := decodeError(t, resp, body, tt.want)
			if e.Error != "read not found" || len(e.Details) != 0 {
				t.Errorf("body = %+v, want error %q with no details", e, "read not found")
			}
		})
	}
}

func TestGetReadOverlongIDSkipsService(t *testing.T) {
	failing := &failingService{err: errors.New("disk on fire")}
	srv, _ := newServer(t, failing)

	resp, body := do(t, srv, http.MethodGet, "/reads/"+strings.Repeat("A", 65), "")

	decodeError(t, resp, body, http.StatusNotFound)
	if failing.gets() != 0 {
		t.Errorf("service Get called %d times, want 0", failing.gets())
	}
}

func TestUnexpectedErrors(t *testing.T) {
	missingLat := validFields()
	delete(missingLat, "lat")
	tests := []struct {
		name    string
		method  string
		path    string
		body    string
		wantLog []string
	}{
		{name: "record fails", method: http.MethodPost, path: "/reads", body: encode(t, validFields()), wantLog: []string{`"op":"record read"`}},
		{name: "validate fails", method: http.MethodPost, path: "/reads", body: encode(t, missingLat), wantLog: []string{`"op":"validate read"`}},
		{name: "get fails", method: http.MethodGet, path: "/reads/ID123", wantLog: []string{`"op":"get read"`, `"read_id":"ID123"`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv, logs := newServer(t, &failingService{err: errors.New("disk on fire")})

			resp, body := do(t, srv, tt.method, tt.path, tt.body)

			e := decodeError(t, resp, body, http.StatusInternalServerError)
			if e.Error != "internal server error" || len(e.Details) != 0 {
				t.Errorf("body = %+v, want a generic error with no details", e)
			}
			if strings.Contains(string(body), "disk") {
				t.Errorf("body %s leaks the internal error", body)
			}
			for _, want := range append(tt.wantLog, `"error":"disk on fire"`) {
				if !strings.Contains(logs.String(), want) {
					t.Errorf("logs do not contain %s:\n%s", want, logs.String())
				}
			}
		})
	}
}
