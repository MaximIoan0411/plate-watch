package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/MaximIoan0411/plate-watch/internal/httpapi"
	"github.com/MaximIoan0411/plate-watch/internal/read"
	"github.com/MaximIoan0411/plate-watch/internal/service"
	"github.com/MaximIoan0411/plate-watch/internal/store/memory"
)

var testNow = time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)

// plateSpellings are every way the test plate appears in requests; none may
// ever show up in a log line.
var plateSpellings = []string{"AB12C", " ab-12 c ", "ab-12", "ab12c", "ab 12", "AB 12", "AB12D", "ZZ99"}

// syncBuffer is a bytes.Buffer safe for the concurrent writes of a server.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// newRealService returns the production service over a fresh memory store,
// with a fixed clock.
func newRealService() *service.Service {
	return service.New(memory.New(), func() time.Time { return testNow }, service.NewID)
}

// newServer starts the real router over svc and returns it with its log
// output. At cleanup it fails the test if any log line contains the plate.
func newServer(t *testing.T, svc httpapi.ReadService) (*httptest.Server, *syncBuffer) {
	t.Helper()
	logs := &syncBuffer{}
	srv := httptest.NewServer(httpapi.NewRouter(svc, slog.New(slog.NewJSONHandler(logs, nil))))
	t.Cleanup(func() {
		srv.Close()
		for _, p := range plateSpellings {
			if strings.Contains(logs.String(), p) {
				t.Errorf("logs contain the plate %q:\n%s", p, logs.String())
			}
		}
	})
	return srv, logs
}

// do sends a request and returns the response with its body fully read.
func do(t *testing.T, srv *httptest.Server, method, path, body string) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), method, srv.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			t.Errorf("close body: %v", err)
		}
	}()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return resp, data
}

type errorBody struct {
	Error   string   `json:"error"`
	Details []string `json:"details"`
}

// decodeError checks that resp is an error in the shared format with the
// given status and returns its body.
func decodeError(t *testing.T, resp *http.Response, body []byte, wantStatus int) errorBody {
	t.Helper()
	if resp.StatusCode != wantStatus {
		t.Fatalf("status = %d, want %d; body %s", resp.StatusCode, wantStatus, body)
	}
	if got := resp.Header.Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", got)
	}
	var e errorBody
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&e); err != nil {
		t.Fatalf("decode error body %s: %v", body, err)
	}
	if e.Error == "" {
		t.Errorf("error field is empty in %s", body)
	}
	if e.Details == nil {
		t.Errorf("details is null or missing in %s, want an array", body)
	}
	return e
}

func TestHealthz(t *testing.T) {
	srv, _ := newServer(t, newRealService())

	resp, body := do(t, srv, http.MethodGet, "/healthz", "")

	if resp.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusOK)
	}
	if got := resp.Header.Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q, want %q", got, "application/json")
	}
	var got struct {
		Status string `json:"status"`
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&got); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if got.Status != "ok" {
		t.Errorf("status field = %q, want %q", got.Status, "ok")
	}
}

func TestNewRouterPanicsOnNil(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	tests := []struct {
		name   string
		reads  httpapi.ReadService
		logger *slog.Logger
		want   string
	}{
		{name: "nil service", logger: logger, want: "httpapi: NewRouter called with a nil ReadService"},
		{name: "nil logger", reads: newRealService(), want: "httpapi: NewRouter called with a nil logger"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			defer func() {
				if got := recover(); got != tt.want {
					t.Errorf("panic = %v, want %q", got, tt.want)
				}
			}()
			httpapi.NewRouter(tt.reads, tt.logger)
		})
	}
}

// failingService is a ReadService whose calls fail with err, to drive the
// 500 paths. It counts Get calls.
type failingService struct {
	err      error
	getCalls int
	mu       sync.Mutex
}

func (f *failingService) Record(context.Context, read.Read) (read.Read, error) {
	return read.Read{}, f.err
}

func (f *failingService) Validate(read.Read) error { return f.err }

func (f *failingService) Get(context.Context, string) (read.Read, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.getCalls++
	return read.Read{}, f.err
}

func (f *failingService) Search(context.Context, read.Query) ([]read.Read, error) {
	return nil, f.err
}

func (f *failingService) gets() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.getCalls
}
