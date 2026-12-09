package memory_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/MaximIoan0411/plate-watch/internal/read"
	"github.com/MaximIoan0411/plate-watch/internal/store/memory"
)

var t0 = time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)

func newRead(id, plate string, ts time.Time) read.Read {
	return read.Read{
		ID:         id,
		Plate:      plate,
		Timestamp:  ts,
		CameraID:   "cam-1",
		Lat:        44.43,
		Lon:        26.10,
		Confidence: 0.9,
	}
}

func mustSave(t *testing.T, s *memory.Store, reads ...read.Read) {
	t.Helper()
	for _, r := range reads {
		if err := s.Save(context.Background(), r); err != nil {
			t.Fatalf("Save(%q) = %v", r.ID, err)
		}
	}
}

func ids(reads []read.Read) []string {
	out := make([]string, 0, len(reads))
	for _, r := range reads {
		out = append(out, r.ID)
	}
	return out
}

func TestSaveThenGet(t *testing.T) {
	tests := []struct {
		name string
		r    read.Read
	}{
		{name: "typical read", r: newRead("id-1", "AB12C", t0)},
		{name: "boundary values", r: read.Read{ID: "id-2", Plate: "A1", Timestamp: t0, CameraID: "c", Lat: -90, Lon: 180, Confidence: 0}},
		{name: "nanosecond timestamp", r: newRead("id-3", "ABCDE12345", t0.Add(time.Nanosecond))},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := memory.New()
			mustSave(t, s, tt.r)

			got, err := s.Get(context.Background(), tt.r.ID)
			if err != nil {
				t.Fatalf("Get(%q) = %v", tt.r.ID, err)
			}
			if got != tt.r {
				t.Errorf("Get(%q) = %+v, want %+v", tt.r.ID, got, tt.r)
			}
		})
	}
}

func TestGetNotFound(t *testing.T) {
	tests := []struct {
		name  string
		saved []read.Read
		id    string
	}{
		{name: "empty store", id: "id-1"},
		{name: "other ids stored", saved: []read.Read{newRead("id-1", "AB12C", t0)}, id: "id-2"},
		{name: "id differs only in case", saved: []read.Read{newRead("id-1", "AB12C", t0)}, id: "ID-1"},
		{name: "empty id", saved: []read.Read{newRead("id-1", "AB12C", t0)}, id: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := memory.New()
			mustSave(t, s, tt.saved...)

			got, err := s.Get(context.Background(), tt.id)
			if !errors.Is(err, read.ErrNotFound) {
				t.Fatalf("Get(%q) error = %v, want ErrNotFound", tt.id, err)
			}
			if got != (read.Read{}) {
				t.Errorf("Get(%q) = %+v, want zero Read", tt.id, got)
			}
		})
	}
}

func TestSaveRejects(t *testing.T) {
	first := newRead("id-1", "AB12C", t0)
	tests := []struct {
		name     string
		saved    []read.Read
		rejected read.Read
	}{
		{name: "empty ID", rejected: newRead("", "XY99Z", t0)},
		{name: "duplicate ID does not overwrite", saved: []read.Read{first}, rejected: newRead("id-1", "XY99Z", t0.Add(time.Hour))},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			s := memory.New()
			mustSave(t, s, tt.saved...)

			err := s.Save(ctx, tt.rejected)
			if err == nil {
				t.Fatal("Save = nil, want error")
			}
			if errors.Is(err, read.ErrNotFound) || errors.Is(err, read.ErrInvalidRead) {
				t.Errorf("Save error %v matches a sentinel, want a plain error", err)
			}

			got, err := s.Search(ctx, read.Query{Plate: tt.rejected.Plate})
			if err != nil {
				t.Fatalf("Search = %v", err)
			}
			if len(got) != 0 {
				t.Errorf("Search(%s) = %q, want nothing: the rejected read must not be stored", tt.rejected.Plate, ids(got))
			}
			for _, r := range tt.saved {
				stored, err := s.Get(ctx, r.ID)
				if err != nil {
					t.Fatalf("Get(%q) = %v", r.ID, err)
				}
				if stored != r {
					t.Errorf("Get(%q) = %+v, want the earlier read %+v unchanged", r.ID, stored, r)
				}
			}
		})
	}
}

func TestSearch(t *testing.T) {
	saved := []read.Read{
		newRead("c-2h", "AB12C", t0.Add(2*time.Hour)),
		newRead("c-0h", "AB12C", t0),
		newRead("d-1h", "AB12D", t0.Add(time.Hour)),
		newRead("c-1h", "AB12C", t0.Add(time.Hour)),
		newRead("prefix-1h", "AB12", t0.Add(time.Hour)),
	}
	tests := []struct {
		name  string
		query read.Query
		want  []string
	}{
		{name: "from included, to excluded", query: read.Query{Plate: "AB12C", From: t0, To: t0.Add(2 * time.Hour)}, want: []string{"c-0h", "c-1h"}},
		{name: "to just after last read", query: read.Query{Plate: "AB12C", From: t0, To: t0.Add(2*time.Hour + time.Nanosecond)}, want: []string{"c-0h", "c-1h", "c-2h"}},
		{name: "from just after first read", query: read.Query{Plate: "AB12C", From: t0.Add(time.Nanosecond)}, want: []string{"c-1h", "c-2h"}},
		{name: "only from", query: read.Query{Plate: "AB12C", From: t0.Add(time.Hour)}, want: []string{"c-1h", "c-2h"}},
		{name: "only to", query: read.Query{Plate: "AB12C", To: t0.Add(time.Hour)}, want: []string{"c-0h"}},
		{name: "neither bound", query: read.Query{Plate: "AB12C"}, want: []string{"c-0h", "c-1h", "c-2h"}},
		{name: "from equals to", query: read.Query{Plate: "AB12C", From: t0, To: t0}, want: []string{}},
		{name: "other plate", query: read.Query{Plate: "AB12D"}, want: []string{"d-1h"}},
		{name: "prefix plate matches exactly only itself", query: read.Query{Plate: "AB12"}, want: []string{"prefix-1h"}},
		{name: "no match", query: read.Query{Plate: "ZZ99"}, want: []string{}},
		{name: "range with no reads", query: read.Query{Plate: "AB12C", From: t0.Add(3 * time.Hour)}, want: []string{}},
	}
	s := memory.New()
	mustSave(t, s, saved...)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := s.Search(context.Background(), tt.query)
			if err != nil {
				t.Fatalf("Search = %v", err)
			}
			if got == nil {
				t.Fatal("Search returned a nil slice, want non-nil")
			}
			if !slices.Equal(ids(got), tt.want) {
				t.Errorf("Search = %q, want %q", ids(got), tt.want)
			}
		})
	}
}

func TestSearchSortsTies(t *testing.T) {
	s := memory.New()
	mustSave(t, s,
		newRead("b", "AB12C", t0),
		newRead("c", "AB12C", t0.Add(-time.Minute)),
		newRead("a", "AB12C", t0),
		// Byte order puts uppercase first; a case-insensitive sort would not.
		newRead("B", "AB12C", t0),
	)
	want := []string{"c", "B", "a", "b"}
	for i := range 20 {
		got, err := s.Search(context.Background(), read.Query{Plate: "AB12C"})
		if err != nil {
			t.Fatalf("Search = %v", err)
		}
		if !slices.Equal(ids(got), want) {
			t.Fatalf("call %d: Search = %q, want %q", i, ids(got), want)
		}
	}
}

func TestNoSharedMemory(t *testing.T) {
	ctx := context.Background()
	original := newRead("id-1", "AB12C", t0)

	t.Run("caller changes its read after Save", func(t *testing.T) {
		s := memory.New()
		r := original
		mustSave(t, s, r)
		r.Plate = "CHANGED"
		r.Lat = 0

		got, err := s.Get(ctx, "id-1")
		if err != nil {
			t.Fatalf("Get = %v", err)
		}
		if got != original {
			t.Errorf("stored read = %+v, want %+v", got, original)
		}
	})

	t.Run("caller changes a read returned by Get", func(t *testing.T) {
		s := memory.New()
		mustSave(t, s, original)
		got, err := s.Get(ctx, "id-1")
		if err != nil {
			t.Fatalf("Get = %v", err)
		}
		got.Plate = "CHANGED"

		again, err := s.Get(ctx, "id-1")
		if err != nil {
			t.Fatalf("Get = %v", err)
		}
		if again != original {
			t.Errorf("stored read = %+v, want %+v", again, original)
		}
	})

	t.Run("caller changes the slice returned by Search", func(t *testing.T) {
		s := memory.New()
		mustSave(t, s, original)
		q := read.Query{Plate: "AB12C"}
		got, err := s.Search(ctx, q)
		if err != nil {
			t.Fatalf("Search = %v", err)
		}
		got[0].Plate = "CHANGED"
		got[0].ID = "other"

		again, err := s.Search(ctx, q)
		if err != nil {
			t.Fatalf("Search = %v", err)
		}
		if len(again) != 1 || again[0] != original {
			t.Errorf("Search after change = %+v, want [%+v]", again, original)
		}
	})
}

func TestCanceledContext(t *testing.T) {
	tests := []struct {
		name string
		call func(ctx context.Context, s *memory.Store) error
	}{
		{name: "Save", call: func(ctx context.Context, s *memory.Store) error {
			return s.Save(ctx, newRead("id-1", "AB12C", t0))
		}},
		{name: "Get", call: func(ctx context.Context, s *memory.Store) error {
			_, err := s.Get(ctx, "id-1")
			return err
		}},
		{name: "Search", call: func(ctx context.Context, s *memory.Store) error {
			_, err := s.Search(ctx, read.Query{Plate: "AB12C"})
			return err
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			s := memory.New()

			if err := tt.call(ctx, s); !errors.Is(err, context.Canceled) {
				t.Errorf("%s error = %v, want context.Canceled", tt.name, err)
			}
			got, err := s.Search(context.Background(), read.Query{Plate: "AB12C"})
			if err != nil {
				t.Fatalf("Search = %v", err)
			}
			if len(got) != 0 {
				t.Errorf("store holds %q after a canceled call, want nothing", ids(got))
			}
		})
	}
}

func TestConcurrentAccess(t *testing.T) {
	const (
		workers = 8
		perWork = 100
	)
	ctx := context.Background()
	s := memory.New()
	q := read.Query{Plate: "AB12C"}

	var wg sync.WaitGroup
	errs := make(chan error, workers*perWork*3)
	for w := range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range perWork {
				id := fmt.Sprintf("w%d-%d", w, i)
				if err := s.Save(ctx, newRead(id, "AB12C", t0.Add(time.Duration(w*perWork+i)*time.Second))); err != nil {
					errs <- fmt.Errorf("Save(%q): %w", id, err)
				}
				if _, err := s.Get(ctx, id); err != nil {
					errs <- fmt.Errorf("Get(%q): %w", id, err)
				}
				if _, err := s.Search(ctx, q); err != nil {
					errs <- fmt.Errorf("Search: %w", err)
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}

	got, err := s.Search(ctx, q)
	if err != nil {
		t.Fatalf("Search = %v", err)
	}
	if len(got) != workers*perWork {
		t.Fatalf("Search returned %d reads, want %d", len(got), workers*perWork)
	}
	if !slices.IsSortedFunc(got, func(a, b read.Read) int { return a.Timestamp.Compare(b.Timestamp) }) {
		t.Error("Search result is not sorted by timestamp")
	}
}
