package main

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/MaximIoan0411/plate-watch/internal/config"
	"github.com/MaximIoan0411/plate-watch/internal/read"
	"github.com/MaximIoan0411/plate-watch/internal/store/memory"
	"github.com/MaximIoan0411/plate-watch/internal/store/postgres"
)

// connectTimeout bounds connecting to PostgreSQL and migrating at startup, so
// an unreachable database fails the start instead of hanging it.
const connectTimeout = 30 * time.Second

// openStore returns the store selected by cfg, PostgreSQL when DatabaseURL is
// set and memory otherwise, and a function that releases it. It logs which
// store it chose, never the URL.
func openStore(ctx context.Context, cfg config.Config, logger *slog.Logger) (read.Store, func() error, error) {
	if cfg.DatabaseURL == "" {
		logger.Info("using in-memory store, reads are lost on restart", "store", "memory")
		return memory.New(), func() error { return nil }, nil
	}

	ctx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	s, err := postgres.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, nil, fmt.Errorf("open store: %w", err)
	}
	logger.Info("using PostgreSQL store, migrations applied", "store", "postgres")
	return s, s.Close, nil
}
