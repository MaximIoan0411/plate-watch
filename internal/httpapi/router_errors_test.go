package httpapi_test

import (
	"context"
	"io"
	"net/http"
	"testing"
)

func TestUnknownRouteAndWrongMethod(t *testing.T) {
	tests := []struct {
		name      string
		method    string
		path      string
		want      int
		wantError string
		wantAllow string
	}{
		{name: "unknown path", method: http.MethodGet, path: "/nope", want: http.StatusNotFound, wantError: "not found"},
		{name: "root", method: http.MethodGet, path: "/", want: http.StatusNotFound, wantError: "not found"},
		{name: "unknown path with POST", method: http.MethodPost, path: "/nope", want: http.StatusNotFound, wantError: "not found"},
		{name: "reads with empty id", method: http.MethodGet, path: "/reads/", want: http.StatusNotFound, wantError: "not found"},
		{name: "extra path segment", method: http.MethodGet, path: "/reads/x/y", want: http.StatusNotFound, wantError: "not found"},
		{name: "healthz with trailing slash", method: http.MethodGet, path: "/healthz/", want: http.StatusNotFound, wantError: "not found"},
		{name: "DELETE on reads/{id}", method: http.MethodDelete, path: "/reads/x", want: http.StatusMethodNotAllowed, wantError: "method not allowed", wantAllow: "GET, HEAD"},
		{name: "POST on reads/{id}", method: http.MethodPost, path: "/reads/x", want: http.StatusMethodNotAllowed, wantError: "method not allowed", wantAllow: "GET, HEAD"},
		{name: "PUT on healthz", method: http.MethodPut, path: "/healthz", want: http.StatusMethodNotAllowed, wantError: "method not allowed", wantAllow: "GET, HEAD"},
		{name: "POST on healthz", method: http.MethodPost, path: "/healthz", want: http.StatusMethodNotAllowed, wantError: "method not allowed", wantAllow: "GET, HEAD"},
		{name: "DELETE on reads", method: http.MethodDelete, path: "/reads", want: http.StatusMethodNotAllowed, wantError: "method not allowed", wantAllow: "GET, HEAD, POST"},
		{name: "OPTIONS on reads", method: http.MethodOptions, path: "/reads", want: http.StatusMethodNotAllowed, wantError: "method not allowed", wantAllow: "GET, HEAD, POST"},
	}
	srv, _ := newServer(t, newRealService())
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp, body := do(t, srv, tt.method, tt.path, "")

			e := decodeError(t, resp, body, tt.want)
			if e.Error != tt.wantError || len(e.Details) != 0 {
				t.Errorf("body = %+v, want error %q with no details", e, tt.wantError)
			}
			if got := resp.Header.Get("Allow"); got != tt.wantAllow {
				t.Errorf("Allow = %q, want %q", got, tt.wantAllow)
			}
		})
	}
}

func TestUnknownRouteHead(t *testing.T) {
	srv, _ := newServer(t, newRealService())

	resp, body := do(t, srv, http.MethodHead, "/nope", "")

	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("status = %d, want 404", resp.StatusCode)
	}
	if got := resp.Header.Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", got)
	}
	if len(body) != 0 {
		t.Errorf("HEAD body = %q, want empty", body)
	}
}

func TestRouteResponsesUnchanged(t *testing.T) {
	srv, _ := newServer(t, newRealService())

	t.Run("handler's own 404 keeps its message", func(t *testing.T) {
		resp, body := do(t, srv, http.MethodGet, "/reads/AAAAAAAAAAAAAAAAAAAAAAAAAA", "")
		e := decodeError(t, resp, body, http.StatusNotFound)
		if e.Error != "read not found" {
			t.Errorf("error = %q, want %q", e.Error, "read not found")
		}
	})
	t.Run("healthz", func(t *testing.T) {
		resp, body := do(t, srv, http.MethodGet, "/healthz", "")
		if resp.StatusCode != http.StatusOK || string(body) != `{"status":"ok"}`+"\n" {
			t.Errorf("GET /healthz = %d %q, want 200 {\"status\":\"ok\"}", resp.StatusCode, body)
		}
	})
	t.Run("search", func(t *testing.T) {
		resp, body := do(t, srv, http.MethodGet, "/reads?plate=AB12C", "")
		if resp.StatusCode != http.StatusOK || string(body) != "[]\n" {
			t.Errorf("GET /reads?plate=AB12C = %d %q, want 200 []", resp.StatusCode, body)
		}
	})
}

// TestCleanPathRedirectsPassThrough checks that mux's redirects to a cleaned
// path reach the client unchanged, whether or not the cleaned path has a
// route for the method: the JSON 404 and 405 come only after following them.
func TestCleanPathRedirectsPassThrough(t *testing.T) {
	tests := []struct {
		name         string
		method       string
		path         string
		wantLocation string
	}{
		{name: "matching method", method: http.MethodGet, path: "//healthz", wantLocation: "/healthz"},
		{name: "dot segments", method: http.MethodGet, path: "/reads/../healthz", wantLocation: "/healthz"},
		{name: "wrong method on a known path", method: http.MethodDelete, path: "//reads/x", wantLocation: "/reads/x"},
		{name: "wrong method with dot segments", method: http.MethodPut, path: "/x/../healthz", wantLocation: "/healthz"},
		{name: "unknown path", method: http.MethodGet, path: "//nope", wantLocation: "/nope"},
		{name: "query string kept", method: http.MethodGet, path: "//reads?plate=AB12C", wantLocation: "/reads?plate=AB12C"},
	}
	srv, _ := newServer(t, newRealService())
	// A copy, so the shared client keeps following redirects for other tests.
	client := *srv.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req, err := http.NewRequestWithContext(context.Background(), tt.method, srv.URL+tt.path, nil)
			if err != nil {
				t.Fatalf("new request: %v", err)
			}
			resp, err := client.Do(req)
			if err != nil {
				t.Fatalf("%s %s: %v", tt.method, tt.path, err)
			}
			defer func() {
				if err := resp.Body.Close(); err != nil {
					t.Errorf("close body: %v", err)
				}
			}()
			if _, err := io.Copy(io.Discard, resp.Body); err != nil {
				t.Fatalf("read body: %v", err)
			}
			if resp.StatusCode != http.StatusTemporaryRedirect || resp.Header.Get("Location") != tt.wantLocation {
				t.Errorf("%s %s = %d Location %q, want 307 to %q", tt.method, tt.path, resp.StatusCode, resp.Header.Get("Location"), tt.wantLocation)
			}
		})
	}
}

func TestCleanPathRedirectsLeadToJSONErrors(t *testing.T) {
	tests := []struct {
		name      string
		method    string
		path      string
		want      int
		wantError string
		wantAllow string
	}{
		{name: "wrong method on a known path", method: http.MethodDelete, path: "//reads/x", want: http.StatusMethodNotAllowed, wantError: "method not allowed", wantAllow: "GET, HEAD"},
		{name: "unknown path", method: http.MethodGet, path: "//nope", want: http.StatusNotFound, wantError: "not found"},
	}
	srv, _ := newServer(t, newRealService())
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// do uses the default client, which follows the 307 with the same method.
			resp, body := do(t, srv, tt.method, tt.path, "")

			e := decodeError(t, resp, body, tt.want)
			if e.Error != tt.wantError {
				t.Errorf("error = %q, want %q", e.Error, tt.wantError)
			}
			if got := resp.Header.Get("Allow"); got != tt.wantAllow {
				t.Errorf("Allow = %q, want %q", got, tt.wantAllow)
			}
		})
	}
}
