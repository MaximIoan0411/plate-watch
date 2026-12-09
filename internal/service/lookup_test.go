package service_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MaximIoan0411/plate-watch/internal/read"
	"github.com/MaximIoan0411/plate-watch/internal/service"
)

func ids(reads []read.Read) []string {
	out := make([]string, 0, len(reads))
	for _, r := range reads {
		out = append(out, r.ID)
	}
	return out
}

func TestGet(t *testing.T) {
	errBoom := errors.New("disk on fire")
	tests := []struct {
		name     string
		id       string
		storeErr error
		wantErr  error
	}{
		{name: "found", id: "id-1"},
		{name: "unknown id", id: "id-404", wantErr: read.ErrNotFound},
		{name: "unknown id with control characters", id: "x\n\x1b[31mfake log line", wantErr: read.ErrNotFound},
		{name: "store failure", id: "id-1", storeErr: errBoom, wantErr: errBoom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, store, _ := newTestService(t)
			saved, err := svc.Record(context.Background(), validRead())
			if err != nil {
				t.Fatalf("Record = %v", err)
			}
			store.getErr = tt.storeErr

			got, err := svc.Get(context.Background(), tt.id)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("errors.Is(err, %v) = false for %v", tt.wantErr, err)
				}
				if want := fmt.Sprintf("service: get read %q: ", tt.id); !strings.HasPrefix(err.Error(), want) {
					t.Errorf("error = %q, want prefix %q", err.Error(), want)
				}
				if strings.ContainsAny(err.Error(), "\n\x1b") {
					t.Errorf("error %q contains raw control characters from the client's ID", err.Error())
				}
				if got != (read.Read{}) {
					t.Errorf("Get returned %+v, want zero Read", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("Get = %v", err)
			}
			if got != saved {
				t.Errorf("Get = %+v, want %+v", got, saved)
			}
		})
	}
}

func TestSearch(t *testing.T) {
	t0 := fixedNow.Add(-3 * time.Hour)
	recordAt := func(t *testing.T, svc *service.Service, plate string, ts time.Time) string {
		t.Helper()
		r := validRead()
		r.Plate = plate
		r.Timestamp = ts
		saved, err := svc.Record(context.Background(), r)
		if err != nil {
			t.Fatalf("Record = %v", err)
		}
		return saved.ID
	}
	tests := []struct {
		name      string
		query     read.Query
		wantIDs   []string
		wantQuery read.Query
	}{
		{
			name:      "messy plate finds normalized reads",
			query:     read.Query{Plate: "ab-12c"},
			wantIDs:   []string{"id-1", "id-2", "id-3"},
			wantQuery: read.Query{Plate: "AB12C"},
		},
		{
			name:      "both bounds, half-open",
			query:     read.Query{Plate: "AB12C", From: t0, To: t0.Add(2 * time.Hour)},
			wantIDs:   []string{"id-1", "id-2"},
			wantQuery: read.Query{Plate: "AB12C", From: t0, To: t0.Add(2 * time.Hour)},
		},
		{
			name:      "only from",
			query:     read.Query{Plate: "AB12C", From: t0.Add(time.Hour)},
			wantIDs:   []string{"id-2", "id-3"},
			wantQuery: read.Query{Plate: "AB12C", From: t0.Add(time.Hour)},
		},
		{
			name:      "only to",
			query:     read.Query{Plate: "AB12C", To: t0.Add(time.Hour)},
			wantIDs:   []string{"id-1"},
			wantQuery: read.Query{Plate: "AB12C", To: t0.Add(time.Hour)},
		},
		{
			name:      "from equals to",
			query:     read.Query{Plate: "AB12C", From: t0, To: t0},
			wantIDs:   []string{},
			wantQuery: read.Query{Plate: "AB12C", From: t0, To: t0},
		},
		{
			name:      "no match",
			query:     read.Query{Plate: "ZZ99"},
			wantIDs:   []string{},
			wantQuery: read.Query{Plate: "ZZ99"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, store, _ := newTestService(t)
			recordAt(t, svc, "AB-12C", t0)
			recordAt(t, svc, "ab12c", t0.Add(time.Hour))
			recordAt(t, svc, "AB12C", t0.Add(2*time.Hour))
			recordAt(t, svc, "AB12D", t0.Add(time.Hour))

			got, err := svc.Search(context.Background(), tt.query)
			if err != nil {
				t.Fatalf("Search = %v", err)
			}
			if got == nil {
				t.Fatal("Search returned nil, want a non-nil slice")
			}
			if !slices.Equal(ids(got), tt.wantIDs) {
				t.Errorf("Search = %q, want %q", ids(got), tt.wantIDs)
			}
			if store.searchCalls != 1 {
				t.Errorf("searchCalls = %d, want 1", store.searchCalls)
			}
			if store.lastQuery != tt.wantQuery {
				t.Errorf("store received %+v, want %+v", store.lastQuery, tt.wantQuery)
			}
		})
	}
}

func TestSearchInvalid(t *testing.T) {
	t0 := fixedNow
	tests := []struct {
		name  string
		query read.Query
		want  []string
	}{
		{name: "plate missing", query: read.Query{From: t0}, want: []string{"plate: is required"}},
		{name: "plate only separators", query: read.Query{Plate: " - "}, want: []string{"plate: is required"}},
		{name: "plate bad character", query: read.Query{Plate: "AB_12"}, want: []string{"plate: must contain only A-Z and 0-9"}},
		{name: "from after to", query: read.Query{Plate: "AB12C", From: t0.Add(time.Nanosecond), To: t0}, want: []string{"from: must not be after to"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, store, _ := newTestService(t)

			got, err := svc.Search(context.Background(), tt.query)
			if !errors.Is(err, read.ErrInvalidQuery) {
				t.Fatalf("errors.Is(err, ErrInvalidQuery) = false for %v", err)
			}
			var ve *read.ValidationError
			if !errors.As(err, &ve) {
				t.Fatalf("errors.As(err, *ValidationError) = false for %v", err)
			}
			if !slices.Equal(ve.Problems, tt.want) {
				t.Errorf("problems = %q, want %q", ve.Problems, tt.want)
			}
			if got != nil {
				t.Errorf("Search returned %v, want nil on error", got)
			}
			if store.searchCalls != 0 {
				t.Errorf("searchCalls = %d, want 0: the store must not be called", store.searchCalls)
			}
		})
	}
}

func TestSearchWrapsStoreError(t *testing.T) {
	errBoom := errors.New("disk on fire")
	svc, store, _ := newTestService(t)
	store.searchErr = errBoom

	got, err := svc.Search(context.Background(), read.Query{Plate: "AB12C"})
	if !errors.Is(err, errBoom) {
		t.Fatalf("errors.Is(err, errBoom) = false for %v", err)
	}
	if errors.Is(err, read.ErrInvalidQuery) {
		t.Error("store error matches ErrInvalidQuery, want only the store error")
	}
	if !strings.HasPrefix(err.Error(), "service: search reads: ") {
		t.Errorf("error = %q, want the service prefix", err.Error())
	}
	if got != nil {
		t.Errorf("Search returned %v, want nil on error", got)
	}
}

func TestErrorsNeverContainPlate(t *testing.T) {
	const plate = "secret-99"
	leaks := []string{plate, "SECRET99", "SECRET-99", "secret99"}
	errBoom := errors.New("disk on fire")
	tests := []struct {
		name string
		run  func(svc *service.Service, store *fakeStore) error
	}{
		{name: "invalid record", run: func(svc *service.Service, _ *fakeStore) error {
			r := validRead()
			r.Plate = plate
			r.CameraID = ""
			_, err := svc.Record(context.Background(), r)
			return err
		}},
		{name: "record store failure", run: func(svc *service.Service, store *fakeStore) error {
			store.saveErr = errBoom
			r := validRead()
			r.Plate = plate
			_, err := svc.Record(context.Background(), r)
			return err
		}},
		{name: "invalid search", run: func(svc *service.Service, _ *fakeStore) error {
			_, err := svc.Search(context.Background(), read.Query{Plate: plate, From: fixedNow, To: fixedNow.Add(-time.Hour)})
			return err
		}},
		{name: "search store failure", run: func(svc *service.Service, store *fakeStore) error {
			store.searchErr = errBoom
			_, err := svc.Search(context.Background(), read.Query{Plate: plate})
			return err
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, store, _ := newTestService(t)
			err := tt.run(svc, store)
			if err == nil {
				t.Fatal("error = nil, want an error")
			}
			for _, leak := range leaks {
				if strings.Contains(err.Error(), leak) {
					t.Errorf("error %q contains the plate as %q", err.Error(), leak)
				}
			}
		})
	}
}
