package service

import (
	"context"
	"fmt"
	"time"

	"github.com/MaximIoan0411/plate-watch/internal/read"
)

// Service records, fetches and searches reads. Create one with New.
//
// Service holds no mutable state of its own: it is safe for concurrent use as
// long as its store and its clock and ID functions are. Its errors never
// contain plate numbers; reads are identified by ID.
type Service struct {
	store read.Store
	now   func() time.Time
	newID func() string
}

// New returns a Service that persists reads in store, takes the current time
// from now (used to reject timestamps too far in the future), and gives each
// recorded read an ID from newID. In production pass time.Now and NewID.
//
// New panics if any argument is nil: that is a wiring bug, and failing at
// startup is better than a nil-pointer panic on the first request.
func New(store read.Store, now func() time.Time, newID func() string) *Service {
	switch {
	case store == nil:
		panic("service: New called with a nil store")
	case now == nil:
		panic("service: New called with a nil clock")
	case newID == nil:
		panic("service: New called with a nil ID generator")
	}
	return &Service{store: store, now: now, newID: newID}
}

// Record validates r against the current time, normalizes it (see
// read.Read.Normalize), gives it a new server-generated ID (any ID in r is
// ignored), saves it, and returns the saved read.
//
// If r is invalid it returns an error matching read.ErrInvalidRead whose
// *read.ValidationError lists every problem; nothing is saved and no ID is
// generated. A store failure is returned wrapped, matching the store's error.
func (s *Service) Record(ctx context.Context, r read.Read) (read.Read, error) {
	// Validate before normalizing: truncating the timestamp first would let a
	// read a few nanoseconds past the future limit through.
	if err := s.Validate(r); err != nil {
		return read.Read{}, fmt.Errorf("service: record read: %w", err)
	}
	r = r.Normalize()

	r.ID = s.newID()
	if err := s.store.Save(ctx, r); err != nil {
		return read.Read{}, fmt.Errorf("service: record read %s: %w", r.ID, err)
	}
	return r, nil
}

// Validate checks r with the same rules and clock as Record, without saving
// anything or generating an ID; r need not be normalized first. Callers use it
// to report every problem of an input they cannot pass to Record as is, such
// as a request with missing fields.
//
// It returns nil if r is valid, otherwise an error matching read.ErrInvalidRead
// whose *read.ValidationError lists every problem.
func (s *Service) Validate(r read.Read) error {
	return r.Validate(s.now())
}

// Get returns the read with the given ID. It returns an error matching
// read.ErrNotFound if there is none; other store failures are returned
// wrapped, matching the store's error.
func (s *Service) Get(ctx context.Context, id string) (read.Read, error) {
	r, err := s.store.Get(ctx, id)
	if err != nil {
		return read.Read{}, fmt.Errorf("service: get read %q: %w", id, err)
	}
	return r, nil
}

// Search returns the reads of q.Plate whose timestamp falls in [q.From, q.To),
// sorted by timestamp, oldest first; a zero bound leaves that end open. The
// plate is normalized the same way as on write, so "ab-12c" finds reads
// recorded as "AB12C". It returns an empty, non-nil slice when nothing matches.
//
// If q is invalid (missing plate, or From after To) it returns an error
// matching read.ErrInvalidQuery and does not call the store. A store failure
// is returned wrapped, matching the store's error.
func (s *Service) Search(ctx context.Context, q read.Query) ([]read.Read, error) {
	q = q.Normalize()
	if err := q.Validate(); err != nil {
		return nil, fmt.Errorf("service: search reads: %w", err)
	}

	reads, err := s.store.Search(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("service: search reads: %w", err)
	}
	return reads, nil
}
