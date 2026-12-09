package main

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/MaximIoan0411/plate-watch/internal/config"
	"github.com/MaximIoan0411/plate-watch/internal/store/memory"
)

func TestOpenStoreWithoutDatabaseURLUsesMemory(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))

	s, closeStore, err := openStore(context.Background(), config.Config{Addr: ":8080"}, logger)
	if err != nil {
		t.Fatalf("openStore = %v", err)
	}
	if _, ok := s.(*memory.Store); !ok {
		t.Errorf("openStore returned %T, want *memory.Store", s)
	}
	if err := closeStore(); err != nil {
		t.Errorf("close = %v, want nil", err)
	}
	if !strings.Contains(logs.String(), `"store":"memory"`) {
		t.Errorf("logs = %s, want store=memory", logs.String())
	}
}
