package read_test

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/MaximIoan0411/plate-watch/internal/read"
)

func TestValidationErrorError(t *testing.T) {
	tests := []struct {
		name string
		err  *read.ValidationError
		want string
	}{
		{
			name: "read with problems",
			err:  &read.ValidationError{Err: read.ErrInvalidRead, Problems: []string{"plate: is required", "lat: must be between -90 and 90"}},
			want: "invalid read: plate: is required; lat: must be between -90 and 90",
		},
		{
			name: "query with one problem",
			err:  &read.ValidationError{Err: read.ErrInvalidQuery, Problems: []string{"from: must not be after to"}},
			want: "invalid query: from: must not be after to",
		},
		{
			name: "no problems",
			err:  &read.ValidationError{Err: read.ErrInvalidRead},
			want: "invalid read",
		},
		{
			name: "zero value",
			err:  &read.ValidationError{},
			want: "validation failed",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.err.Error(); got != tt.want {
				t.Errorf("Error() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestValidationErrorMatching(t *testing.T) {
	problems := []string{"plate: is required"}
	tests := []struct {
		name      string
		err       error
		wantRead  bool
		wantQuery bool
	}{
		{
			name:     "read validation error",
			err:      &read.ValidationError{Err: read.ErrInvalidRead, Problems: problems},
			wantRead: true,
		},
		{
			name:      "query validation error",
			err:       &read.ValidationError{Err: read.ErrInvalidQuery, Problems: problems},
			wantQuery: true,
		},
		{
			name:     "wrapped read validation error",
			err:      fmt.Errorf("service: record: %w", &read.ValidationError{Err: read.ErrInvalidRead, Problems: problems}),
			wantRead: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := errors.Is(tt.err, read.ErrInvalidRead); got != tt.wantRead {
				t.Errorf("errors.Is(err, ErrInvalidRead) = %v, want %v", got, tt.wantRead)
			}
			if got := errors.Is(tt.err, read.ErrInvalidQuery); got != tt.wantQuery {
				t.Errorf("errors.Is(err, ErrInvalidQuery) = %v, want %v", got, tt.wantQuery)
			}
			if errors.Is(tt.err, read.ErrNotFound) {
				t.Error("errors.Is(err, ErrNotFound) = true, want false")
			}
			var ve *read.ValidationError
			if !errors.As(tt.err, &ve) {
				t.Fatal("errors.As(err, *ValidationError) = false, want true")
			}
			if !slices.Equal(ve.Problems, problems) {
				t.Errorf("Problems = %q, want %q", ve.Problems, problems)
			}
		})
	}
}

func TestErrNotFoundWrapped(t *testing.T) {
	err := fmt.Errorf("store: get %q: %w", "id-1", read.ErrNotFound)
	if !errors.Is(err, read.ErrNotFound) {
		t.Error("errors.Is(wrapped, ErrNotFound) = false, want true")
	}
	var ve *read.ValidationError
	if errors.As(err, &ve) {
		t.Error("errors.As(ErrNotFound, *ValidationError) = true, want false")
	}
}
