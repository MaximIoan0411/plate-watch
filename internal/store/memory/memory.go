// Package memory provides an in-memory implementation of the read.Store port,
// backed by a map protected by a sync.RWMutex. Data lives only as long as the
// process.
package memory

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/MaximIoan0411/plate-watch/internal/read"
)

// Fails the build, rather than a caller at run time, if Store drifts from the port.
var _ read.Store = (*Store)(nil)

// Store keeps reads in memory. Create one with New; the zero value is not usable.
//
// Store is safe for concurrent use by multiple goroutines. It never shares
// memory with callers: reads are stored and returned by value, and Search
// returns a new slice on every call.
type Store struct {
	mu    sync.RWMutex
	reads map[string]read.Read
}

// New returns an empty Store.
func New() *Store {
	return &Store{reads: make(map[string]read.Read)}
}

// Save stores r under r.ID. It returns an error and stores nothing if r.ID is
// empty or already stored, and ctx.Err() if ctx is already done.
func (s *Store) Save(ctx context.Context, r read.Read) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if r.ID == "" {
		return errors.New("memory: save read: empty ID")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.reads[r.ID]; exists {
		return fmt.Errorf("memory: save read %q: ID already stored", r.ID)
	}
	s.reads[r.ID] = r
	return nil
}

// Get returns the read with the given ID. It returns an error matching
// read.ErrNotFound if there is none, and ctx.Err() if ctx is already done.
func (s *Store) Get(ctx context.Context, id string) (read.Read, error) {
	if err := ctx.Err(); err != nil {
		return read.Read{}, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()
	r, ok := s.reads[id]
	if !ok {
		return read.Read{}, fmt.Errorf("memory: get read %q: %w", id, read.ErrNotFound)
	}
	return r, nil
}

// Search returns the reads whose plate equals q.Plate exactly and whose
// timestamp falls in q's range (see read.Query.Contains), sorted by timestamp
// and then by ID compared byte by byte. It returns an empty, non-nil slice when nothing matches, and
// ctx.Err() if ctx is already done.
//
// It scans every stored read, which is fine for the in-memory store.
func (s *Store) Search(ctx context.Context, q read.Query) ([]read.Read, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.mu.RLock()
	matches := make([]read.Read, 0)
	for _, r := range s.reads {
		if r.Plate == q.Plate && q.Contains(r.Timestamp) {
			matches = append(matches, r)
		}
	}
	s.mu.RUnlock()

	// Map iteration order is random; the ID tie-break makes equal timestamps
	// come back in the same order on every call.
	slices.SortFunc(matches, func(a, b read.Read) int {
		if c := a.Timestamp.Compare(b.Timestamp); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return matches, nil
}
