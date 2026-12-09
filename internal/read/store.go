package read

import "context"

// Store is the port through which the service persists and finds reads.
// Adapters (in-memory, PostgreSQL) implement it; callers pass already
// normalized and validated values.
//
// Implementations must be safe for concurrent use, must not share memory with
// callers (values passed in or returned can be modified freely), and should
// stop work and return ctx.Err() when ctx is cancelled. Errors other than the
// documented sentinels are infrastructure failures.
type Store interface {
	// Save stores r under r.ID. r must be normalized and valid, and r.ID must
	// be set and not used by another stored read. Callers guarantee unique IDs
	// (the service generates them); saving an ID that is already stored is a
	// programming error, and whether the implementation overwrites the read or
	// returns an error is not specified.
	Save(ctx context.Context, r Read) error

	// Get returns the read with the given ID. It returns an error matching
	// ErrNotFound if there is none.
	Get(ctx context.Context, id string) (Read, error)

	// Search returns the reads whose plate equals q.Plate exactly and whose
	// timestamp falls in q's range (see Query.Contains), sorted by timestamp,
	// oldest first. q must be normalized and valid. When nothing matches it
	// returns an empty, non-nil slice and a nil error.
	Search(ctx context.Context, q Query) ([]Read, error)
}
