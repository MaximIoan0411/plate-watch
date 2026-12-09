package read

import "time"

// Query selects the reads of one plate within an optional time range.
//
// The range is half-open, [From, To): a read at exactly From matches, a read at
// exactly To does not. A zero From or To leaves that end of the range open.
type Query struct {
	// Plate is the plate to search for. It is required: searches are always
	// scoped to one plate. In a validated query it is normalized.
	Plate string
	// From is the inclusive start of the range; zero means no lower bound.
	From time.Time
	// To is the exclusive end of the range; zero means no upper bound.
	To time.Time
}

// Normalize returns a copy of q with the plate normalized the same way as on
// write (see NormalizePlate). The bounds are unchanged.
func (q Query) Normalize() Query {
	q.Plate = NormalizePlate(q.Plate)
	return q
}

// Validate checks q and reports all problems at once. The plate is checked in
// its normalized form with the same rules as Read.Validate, so q need not be
// normalized first. When both bounds are set, From must not be after To;
// From equal to To is valid and matches nothing.
//
// It returns nil if q is valid, otherwise a *ValidationError that unwraps to
// ErrInvalidQuery.
func (q Query) Validate() error {
	problems := plateProblems(NormalizePlate(q.Plate))
	if !q.From.IsZero() && !q.To.IsZero() && q.From.After(q.To) {
		problems = append(problems, "from: must not be after to")
	}
	if len(problems) > 0 {
		return &ValidationError{Err: ErrInvalidQuery, Problems: problems}
	}
	return nil
}

// Contains reports whether t falls in the query's range [From, To), treating a
// zero bound as open. It ignores the plate.
func (q Query) Contains(t time.Time) bool {
	if !q.From.IsZero() && t.Before(q.From) {
		return false
	}
	if !q.To.IsZero() && !t.Before(q.To) {
		return false
	}
	return true
}
