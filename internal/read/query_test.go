package read_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/MaximIoan0411/plate-watch/internal/read"
)

func TestQueryValidate(t *testing.T) {
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	to := from.Add(24 * time.Hour)
	tests := []struct {
		name  string
		query read.Query
		want  []string
	}{
		{name: "plate and both bounds", query: read.Query{Plate: "AB12C", From: from, To: to}},
		{name: "plate only", query: read.Query{Plate: "AB12C"}},
		{name: "only from", query: read.Query{Plate: "AB12C", From: from}},
		{name: "only to", query: read.Query{Plate: "AB12C", To: to}},
		{name: "from equals to", query: read.Query{Plate: "AB12C", From: from, To: from}},
		{name: "from one nanosecond after to", query: read.Query{Plate: "AB12C", From: to.Add(time.Nanosecond), To: to}, want: []string{"from: must not be after to"}},
		{name: "from after to in other zones", query: read.Query{
			Plate: "AB12C",
			From:  to.Add(time.Hour).In(time.FixedZone("UTC+2", 2*60*60)),
			To:    to,
		}, want: []string{"from: must not be after to"}},
		{name: "plate normalized like on write", query: read.Query{Plate: " ab-12 c "}},
		{name: "plate missing", query: read.Query{From: from, To: to}, want: []string{"plate: is required"}},
		{name: "plate only separators", query: read.Query{Plate: " - "}, want: []string{"plate: is required"}},
		{name: "plate length 1", query: read.Query{Plate: "A"}, want: []string{"plate: must be 2-10 characters"}},
		{name: "plate length 2", query: read.Query{Plate: "A1"}},
		{name: "plate length 10", query: read.Query{Plate: "ABCDE12345"}},
		{name: "plate length 11", query: read.Query{Plate: "ABCDE123456"}, want: []string{"plate: must be 2-10 characters"}},
		{name: "plate invalid character", query: read.Query{Plate: "AB_12"}, want: []string{"plate: must contain only A-Z and 0-9"}},
		{name: "all problems at once", query: read.Query{Plate: "_", From: to, To: from}, want: []string{
			"plate: must be 2-10 characters",
			"plate: must contain only A-Z and 0-9",
			"from: must not be after to",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.query.Validate()
			if tt.want == nil {
				if err != nil {
					t.Fatalf("Validate() = %v, want nil", err)
				}
				return
			}
			if !errors.Is(err, read.ErrInvalidQuery) {
				t.Fatalf("errors.Is(err, ErrInvalidQuery) = false for %v", err)
			}
			if errors.Is(err, read.ErrInvalidRead) {
				t.Errorf("errors.Is(err, ErrInvalidRead) = true, want false")
			}
			var ve *read.ValidationError
			if !errors.As(err, &ve) {
				t.Fatalf("errors.As(err, *ValidationError) = false for %v", err)
			}
			if !slices.Equal(ve.Problems, tt.want) {
				t.Errorf("problems = %q, want %q", ve.Problems, tt.want)
			}
		})
	}
}

func TestQueryNormalize(t *testing.T) {
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	in := read.Query{Plate: " ab-12 c ", From: from, To: from.Add(time.Hour)}
	want := read.Query{Plate: "AB12C", From: in.From, To: in.To}

	if got := in.Normalize(); got != want {
		t.Errorf("Normalize() = %+v, want %+v", got, want)
	}
	if got := in.Normalize().Plate; got != read.NormalizePlate(in.Plate) {
		t.Errorf("query plate %q differs from write normalization %q", got, read.NormalizePlate(in.Plate))
	}
}

func TestQueryContains(t *testing.T) {
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	to := from.Add(time.Hour)
	tests := []struct {
		name  string
		query read.Query
		t     time.Time
		want  bool
	}{
		{name: "exactly at from", query: read.Query{From: from, To: to}, t: from, want: true},
		{name: "inside", query: read.Query{From: from, To: to}, t: from.Add(30 * time.Minute), want: true},
		{name: "one nanosecond before to", query: read.Query{From: from, To: to}, t: to.Add(-time.Nanosecond), want: true},
		{name: "exactly at to", query: read.Query{From: from, To: to}, t: to, want: false},
		{name: "one nanosecond before from", query: read.Query{From: from, To: to}, t: from.Add(-time.Nanosecond), want: false},
		{name: "after to", query: read.Query{From: from, To: to}, t: to.Add(time.Hour), want: false},
		{name: "from equals to matches nothing", query: read.Query{From: from, To: from}, t: from, want: false},
		{name: "only from: far future", query: read.Query{From: from}, t: from.AddDate(100, 0, 0), want: true},
		{name: "only from: before from", query: read.Query{From: from}, t: from.Add(-time.Nanosecond), want: false},
		{name: "only to: far past", query: read.Query{To: to}, t: to.AddDate(-100, 0, 0), want: true},
		{name: "only to: exactly at to", query: read.Query{To: to}, t: to, want: false},
		{name: "no bounds", query: read.Query{}, t: from, want: true},
		{name: "same instant in another zone", query: read.Query{From: from, To: to}, t: from.In(time.FixedZone("UTC-5", -5*60*60)), want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.query.Contains(tt.t); got != tt.want {
				t.Errorf("Contains(%v) = %v, want %v", tt.t, got, tt.want)
			}
		})
	}
}
