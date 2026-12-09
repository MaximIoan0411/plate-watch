package read_test

import (
	"testing"

	"github.com/MaximIoan0411/plate-watch/internal/read"
)

func TestNormalizePlate(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "issue example", in: " ab-12 c ", want: "AB12C"},
		{name: "already normalized", in: "AB12C", want: "AB12C"},
		{name: "lowercase", in: "ab12c", want: "AB12C"},
		{name: "surrounding tabs and newlines", in: "\tAB12C\n", want: "AB12C"},
		{name: "several dashes and spaces", in: "A-B 1-2 C", want: "AB12C"},
		{name: "consecutive separators", in: "AB--  12", want: "AB12"},
		{name: "empty", in: "", want: ""},
		{name: "only separators", in: " - - ", want: ""},
		{name: "inner tab is kept", in: "AB\t12", want: "AB\t12"},
		{name: "other characters are kept", in: "ab_12.c", want: "AB_12.C"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := read.NormalizePlate(tt.in); got != tt.want {
				t.Errorf("NormalizePlate(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}
