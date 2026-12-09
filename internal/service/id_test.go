package service_test

import (
	"testing"

	"github.com/MaximIoan0411/plate-watch/internal/service"
)

func TestNewID(t *testing.T) {
	const n = 10_000
	seen := make(map[string]struct{}, n)
	for range n {
		id := service.NewID()
		if len(id) != 26 {
			t.Fatalf("NewID() = %q, length %d, want 26", id, len(id))
		}
		for _, c := range id {
			if (c < 'A' || c > 'Z') && (c < '2' || c > '7') {
				t.Fatalf("NewID() = %q contains %q, want only base32 A-Z and 2-7", id, c)
			}
		}
		if _, dup := seen[id]; dup {
			t.Fatalf("NewID() returned %q twice", id)
		}
		seen[id] = struct{}{}
	}
}
