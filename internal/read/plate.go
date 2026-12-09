package read

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// plateSeparators are characters drivers and cameras put inside plates that
// are not part of the plate's identity, so "AB-12 C" and "ab12c" match.
var plateSeparators = strings.NewReplacer(" ", "", "-", "")

// NormalizePlate returns the canonical form of a plate: surrounding whitespace
// trimmed, spaces and dashes removed, letters uppercased. The same
// normalization applies on write and on search. It does not validate: the
// result may still be empty or contain characters outside A-Z and 0-9.
func NormalizePlate(s string) string {
	return strings.ToUpper(plateSeparators.Replace(strings.TrimSpace(s)))
}

// plateProblems returns the problems of an already normalized plate, each in
// the "plate: <problem>" form; nil means the plate is valid.
func plateProblems(plate string) []string {
	if plate == "" {
		return []string{"plate: is required"}
	}
	var problems []string
	if n := utf8.RuneCountInString(plate); n < MinPlateLength || n > MaxPlateLength {
		problems = append(problems, fmt.Sprintf("plate: must be %d-%d characters", MinPlateLength, MaxPlateLength))
	}
	for _, c := range plate {
		if (c < 'A' || c > 'Z') && (c < '0' || c > '9') {
			problems = append(problems, "plate: must contain only A-Z and 0-9")
			break
		}
	}
	return problems
}
