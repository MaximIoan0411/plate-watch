//go:build integration

package main

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"log"
	"log/slog"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/MaximIoan0411/plate-watch/internal/config"
	"github.com/MaximIoan0411/plate-watch/internal/read"
	"github.com/MaximIoan0411/plate-watch/internal/store/postgres"
)

const dbPassword = "main-test-pw-5d1e"

var dsn string

func TestMain(m *testing.M) {
	os.Exit(runTests(m))
}

func runTests(m *testing.M) int {
	ctx := context.Background()
	ctr, err := tcpostgres.Run(ctx, "postgres:17-alpine",
		tcpostgres.WithDatabase("platewatch"),
		tcpostgres.WithUsername("platewatch"),
		tcpostgres.WithPassword(dbPassword),
		tcpostgres.BasicWaitStrategies(),
	)
	if err != nil {
		log.Printf("start postgres: %v", err)
		return 1
	}
	defer func() {
		if err := ctr.Terminate(context.Background()); err != nil {
			log.Printf("terminate container: %v", err)
		}
	}()
	dsn, err = ctr.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		log.Printf("connection string: %v", err)
		return 1
	}
	// Migrate up front so every test can truncate the table before openStore.
	// That openStore migrates by itself is proven by the postgres package's
	// tests of Open.
	if err := migrate(ctx); err != nil {
		log.Print(err)
		return 1
	}
	return m.Run()
}

func migrate(ctx context.Context) error {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return fmt.Errorf("migrate: open db: %w", err)
	}
	defer func() { _ = db.Close() }() // best effort; nothing is pending on it
	if err := postgres.Migrate(ctx, db); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	return nil
}

func TestOpenStoreWithDatabaseURLUsesPostgres(t *testing.T) {
	truncate(t)
	ctx := context.Background()
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))

	s, closeStore, err := openStore(ctx, config.Config{Addr: ":8080", DatabaseURL: dsn}, logger)
	if err != nil {
		t.Fatalf("openStore = %v", err)
	}
	defer func() {
		if err := closeStore(); err != nil {
			t.Errorf("close = %v", err)
		}
	}()
	if _, ok := s.(*postgres.Store); !ok {
		t.Fatalf("openStore returned %T, want *postgres.Store", s)
	}

	r := read.Read{ID: "main-1", Plate: "AB12C", Timestamp: time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC), CameraID: "cam-1", Lat: 1, Lon: 2, Confidence: 0.5}
	if err := s.Save(ctx, r); err != nil {
		t.Fatalf("Save = %v", err)
	}
	if got, err := s.Get(ctx, r.ID); err != nil || got != r {
		t.Errorf("Get = %+v, %v, want %+v", got, err, r)
	}

	out := logs.String()
	if !strings.Contains(out, `"store":"postgres"`) {
		t.Errorf("logs = %s, want store=postgres", out)
	}
	if strings.Contains(out, dbPassword) || strings.Contains(out, dsn) {
		t.Errorf("logs contain the database URL or password: %s", out)
	}
}

func TestOpenStoreUnreachableDatabase(t *testing.T) {
	truncate(t)
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatalf("parse dsn: %v", err)
	}
	// Port 1 on the container's host: nothing listens there, so the
	// connection is refused at once.
	u.Host = u.Hostname() + ":1"
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))

	s, _, err := openStore(context.Background(), config.Config{Addr: ":8080", DatabaseURL: u.String()}, logger)
	if err == nil {
		t.Fatalf("openStore = %T, nil; want error", s)
	}
	if strings.Contains(err.Error(), dbPassword) {
		t.Errorf("openStore error = %q, want it not to contain the password", err)
	}
	if strings.Contains(logs.String(), dbPassword) {
		t.Errorf("logs contain the password: %s", logs.String())
	}
}

// truncate empties the reads table, which TestMain created by migrating.
func truncate(t *testing.T) {
	t.Helper()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer func() { _ = db.Close() }() // best effort; nothing is pending on it
	if _, err := db.ExecContext(context.Background(), `TRUNCATE reads`); err != nil {
		t.Fatalf("TRUNCATE reads: %v", err)
	}
}
