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
	// Save stores r under r.ID. r must be normalized and valid.
	//
	// If r.ID is empty, or a read with the same ID is already stored, Save
	// returns a non-nil error and stores nothing; it never overwrites. Such an
	// error means a bug in the caller (the service generates unique IDs), so it
	// is not a sentinel and callers need not tell it apart from other failures.
	Save(ctx context.Context, r Read) error

	// Get returns the read with the given ID. It returns an error matching
	// ErrNotFound if there is none.
	Get(ctx context.Context, id string) (Read, error)

	// Search returns the reads whose plate equals q.Plate exactly and whose
	// timestamp falls in q's range (see Query.Contains), sorted by timestamp,
	// oldest first, then by ID compared byte by byte. q must be normalized
	// and valid. When nothing matches it returns an empty, non-nil slice and
	// a nil error.
	Search(ctx context.Context, q Query) ([]Read, error)
}
