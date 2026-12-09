package read

import (
	"errors"
	"strings"
)

// Sentinel errors. Read.Validate and Query.Validate return the first two
// (inside a *ValidationError); Store implementations return ErrNotFound.
// Callers compare with errors.Is; they may be wrapped with %w.
var (
	// ErrInvalidRead means a Read failed validation. The concrete error is a
	// *ValidationError listing every problem.
	ErrInvalidRead = errors.New("invalid read")

	// ErrInvalidQuery means a Query failed validation. The concrete error is a
	// *ValidationError listing every problem.
	ErrInvalidQuery = errors.New("invalid query")

	// ErrNotFound means no read exists with the requested ID.
	ErrNotFound = errors.New("not found")
)

// ValidationError reports every problem found while validating a Read or a
// Query. Each entry of Problems has the form "<field>: <problem>", uses the
// JSON field name, and never contains the submitted value, so it is safe to
// log and to return to clients.
//
// Err is the sentinel the error unwraps to (ErrInvalidRead or ErrInvalidQuery),
// so errors.Is matches the sentinel and errors.As extracts the problems.
type ValidationError struct {
	Err      error
	Problems []string
}

// Error returns the sentinel message followed by the problems, separated by
// "; ". If Err is nil the message is "validation failed".
func (e *ValidationError) Error() string {
	msg := "validation failed"
	if e.Err != nil {
		msg = e.Err.Error()
	}
	if len(e.Problems) == 0 {
		return msg
	}
	return msg + ": " + strings.Join(e.Problems, "; ")
}

// Unwrap returns the sentinel error, so errors.Is(err, ErrInvalidRead) and
// errors.Is(err, ErrInvalidQuery) work on a *ValidationError.
func (e *ValidationError) Unwrap() error {
	return e.Err
}
