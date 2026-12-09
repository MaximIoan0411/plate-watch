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
// None of the arguments may be nil.
func New(store read.Store, now func() time.Time, newID func() string) *Service {
	return &Service{store: store, now: now, newID: newID}
}

// Record normalizes r (plate and UTC timestamp), validates it against the
// current time, gives it a new server-generated ID (any ID in r is ignored),
// saves it, and returns the saved read.
//
// If r is invalid it returns an error matching read.ErrInvalidRead whose
// *read.ValidationError lists every problem; nothing is saved and no ID is
// generated. A store failure is returned wrapped, matching the store's error.
func (s *Service) Record(ctx context.Context, r read.Read) (read.Read, error) {
	r = r.Normalize()
	if err := r.Validate(s.now()); err != nil {
		return read.Read{}, fmt.Errorf("service: record read: %w", err)
	}

	r.ID = s.newID()
	if err := s.store.Save(ctx, r); err != nil {
		return read.Read{}, fmt.Errorf("service: record read %s: %w", r.ID, err)
	}
	return r, nil
}
