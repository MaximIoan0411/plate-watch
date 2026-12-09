package read

import "strings"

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
