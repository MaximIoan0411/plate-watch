package service

import "crypto/rand"

// NewID returns a new random read ID: 128 bits from crypto/rand encoded as a
// 26-character base32 string (A-Z, 2-7), safe to use in URLs. It never fails
// and is safe for concurrent use.
func NewID() string {
	return rand.Text()
}
