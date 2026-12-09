//go:build integration

package postgres_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"math"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/MaximIoan0411/plate-watch/internal/read"
	"github.com/MaximIoan0411/plate-watch/internal/store/postgres"
)

const (
	image    = "postgres:17-alpine"
	password = "test-pw-7f3a"
)

// Shared by every test in the package; each test truncates the table first.
var (
	dsn   string
	store *postgres.Store
	rawDB *sql.DB
)

func TestMain(m *testing.M) {
	os.Exit(runTests(m))
}

func runTests(m *testing.M) int {
	ctx := context.Background()
	ctr, err := tcpostgres.Run(ctx, image,
		tcpostgres.WithDatabase("platewatch"),
		tcpostgres.WithUsername("platewatch"),
		tcpostgres.WithPassword(password),
		// A linguistic default collation, as on most production servers, so
		// the tests prove ordering does not depend on it (musl's default
		// already sorts byte by byte).
		testcontainers.WithEnv(map[string]string{"POSTGRES_INITDB_ARGS": "--locale-provider=icu --icu-locale=en-US"}),
		tcpostgres.BasicWaitStrategies(),
	)
	if err != nil {
		log.Printf("start %s: %v", image, err)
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
	store, err = postgres.Open(ctx, dsn)
	if err != nil {
		log.Printf("open store: %v", err)
		return 1
	}
	defer func() { _ = store.Close() }() // best effort; the container goes away next
	rawDB, err = sql.Open("pgx", dsn)
	if err != nil {
		log.Printf("open raw db: %v", err)
		return 1
	}
	defer func() { _ = rawDB.Close() }() // best effort; the container goes away next

	return m.Run()
}

func truncate(t *testing.T) {
	t.Helper()
	if _, err := rawDB.ExecContext(context.Background(), `TRUNCATE reads`); err != nil {
		t.Fatalf("TRUNCATE reads: %v", err)
	}
}

var t0 = time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)

func newRead(id, plate string, ts time.Time) read.Read {
	return read.Read{ID: id, Plate: plate, Timestamp: ts, CameraID: "cam-1", Lat: 44.43, Lon: 26.10, Confidence: 0.9}
}

func mustSave(t *testing.T, reads ...read.Read) {
	t.Helper()
	for _, r := range reads {
		if err := store.Save(context.Background(), r); err != nil {
			t.Fatalf("Save(%q) = %v", r.ID, err)
		}
	}
}

func ids(reads []read.Read) []string {
	out := make([]string, 0, len(reads))
	for _, r := range reads {
		out = append(out, r.ID)
	}
	return out
}

func TestSaveThenGet(t *testing.T) {
	tests := []struct {
		name string
		r    read.Read
	}{
		{name: "typical read", r: newRead("id-1", "AB12C", t0)},
		{name: "lower boundaries", r: read.Read{ID: "id-2", Plate: "A1", Timestamp: t0, CameraID: "c", Lat: -90, Lon: -180, Confidence: 0}},
		{name: "upper boundaries", r: read.Read{ID: "id-3", Plate: "ABCDE12345", Timestamp: t0, CameraID: strings.Repeat("c", 64), Lat: 90, Lon: 180, Confidence: 1}},
		{name: "microsecond timestamp", r: newRead("id-4", "AB12C", t0.Add(123_456*time.Microsecond))},
		{name: "last microsecond of a second", r: newRead("id-5", "AB12C", t0.Add(time.Second-time.Microsecond))},
		{name: "before 1970", r: newRead("id-6", "AB12C", time.Date(1969, 12, 31, 23, 59, 59, 999_999_000, time.UTC))},
		{name: "unicode camera id", r: read.Read{ID: "id-7", Plate: "AB12C", Timestamp: t0, CameraID: "cameră-ș", Lat: 1, Lon: 1, Confidence: 0.5}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			truncate(t)
			mustSave(t, tt.r)

			got, err := store.Get(context.Background(), tt.r.ID)
			if err != nil {
				t.Fatalf("Get = %v", err)
			}
			if got != tt.r {
				t.Errorf("Get = %+v, want %+v", got, tt.r)
			}
			if got.Timestamp.Location() != time.UTC {
				t.Errorf("Timestamp location = %v, want UTC", got.Timestamp.Location())
			}
		})
	}
}

func TestSaveDuplicateID(t *testing.T) {
	truncate(t)
	first := newRead("dup", "AB12C", t0)
	mustSave(t, first)

	second := newRead("dup", "ZZ99", t0.Add(time.Hour))
	err := store.Save(context.Background(), second)
	if err == nil {
		t.Fatal("Save with a duplicate ID = nil, want error")
	}
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); !ok || pgErr.Code != "23505" {
		t.Errorf("Save error = %v, want a *pgconn.PgError with code 23505", err)
	}
	if strings.Contains(err.Error(), second.Plate) {
		t.Errorf("Save error %q contains the plate", err)
	}

	got, err := store.Get(context.Background(), "dup")
	if err != nil {
		t.Fatalf("Get = %v", err)
	}
	if got != first {
		t.Errorf("Get after duplicate = %+v, want the first read %+v", got, first)
	}
}

func TestSaveEmptyID(t *testing.T) {
	truncate(t)
	if err := store.Save(context.Background(), newRead("", "AB12C", t0)); err == nil {
		t.Fatal("Save with an empty ID = nil, want error")
	}
	got, err := store.Search(context.Background(), read.Query{Plate: "AB12C"})
	if err != nil || len(got) != 0 {
		t.Errorf("Search after rejected Save = %v, %v, want no reads", ids(got), err)
	}
}

func TestGetNotFound(t *testing.T) {
	truncate(t)
	mustSave(t, newRead("id-1", "AB12C", t0))

	for _, id := range []string{"missing", "", "ID-1"} {
		t.Run(fmt.Sprintf("%q", id), func(t *testing.T) {
			_, err := store.Get(context.Background(), id)
			if !errors.Is(err, read.ErrNotFound) {
				t.Errorf("Get(%q) error = %v, want read.ErrNotFound", id, err)
			}
		})
	}
}

func TestCheckConstraints(t *testing.T) {
	const tiny = 1e-9
	tests := []struct {
		name    string
		mutate  func(*read.Read)
		wantErr bool
	}{
		{name: "lat -90", mutate: func(r *read.Read) { r.Lat = -90 }},
		{name: "lat 90", mutate: func(r *read.Read) { r.Lat = 90 }},
		{name: "lat below -90", mutate: func(r *read.Read) { r.Lat = -90 - tiny }, wantErr: true},
		{name: "lat above 90", mutate: func(r *read.Read) { r.Lat = 90 + tiny }, wantErr: true},
		{name: "lat NaN", mutate: func(r *read.Read) { r.Lat = math.NaN() }, wantErr: true},
		{name: "lon -180", mutate: func(r *read.Read) { r.Lon = -180 }},
		{name: "lon 180", mutate: func(r *read.Read) { r.Lon = 180 }},
		{name: "lon below -180", mutate: func(r *read.Read) { r.Lon = -180 - tiny }, wantErr: true},
		{name: "lon above 180", mutate: func(r *read.Read) { r.Lon = 180 + tiny }, wantErr: true},
		{name: "lon NaN", mutate: func(r *read.Read) { r.Lon = math.NaN() }, wantErr: true},
		{name: "confidence 0", mutate: func(r *read.Read) { r.Confidence = 0 }},
		{name: "confidence 1", mutate: func(r *read.Read) { r.Confidence = 1 }},
		{name: "confidence below 0", mutate: func(r *read.Read) { r.Confidence = -tiny }, wantErr: true},
		{name: "confidence above 1", mutate: func(r *read.Read) { r.Confidence = 1 + tiny }, wantErr: true},
		{name: "confidence NaN", mutate: func(r *read.Read) { r.Confidence = math.NaN() }, wantErr: true},
		{name: "confidence +Inf", mutate: func(r *read.Read) { r.Confidence = math.Inf(1) }, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			truncate(t)
			r := newRead("id-1", "AB12C", t0)
			tt.mutate(&r)

			err := store.Save(context.Background(), r)
			if !tt.wantErr {
				if err != nil {
					t.Fatalf("Save = %v, want nil", err)
				}
				return
			}
			if pgErr, ok := errors.AsType[*pgconn.PgError](err); !ok || pgErr.Code != "23514" {
				t.Fatalf("Save error = %v, want a *pgconn.PgError with code 23514 (check_violation)", err)
			}
			if _, err := store.Get(context.Background(), "id-1"); !errors.Is(err, read.ErrNotFound) {
				t.Errorf("Get after rejected Save error = %v, want read.ErrNotFound", err)
			}
		})
	}
}

func TestSearch(t *testing.T) {
	ns := time.Nanosecond
	us := time.Microsecond
	tests := []struct {
		name string
		q    read.Query
		want []string
	}{
		{name: "no bounds, sorted by time then id", q: read.Query{Plate: "AB12C"}, want: []string{"a-early", "b-mid", "c-tie", "d-tie", "e-late"}},
		{name: "from inclusive", q: read.Query{Plate: "AB12C", From: t0.Add(time.Hour)}, want: []string{"b-mid", "c-tie", "d-tie", "e-late"}},
		{name: "to exclusive", q: read.Query{Plate: "AB12C", To: t0.Add(time.Hour)}, want: []string{"a-early"}},
		{name: "from and to", q: read.Query{Plate: "AB12C", From: t0.Add(time.Hour), To: t0.Add(3 * time.Hour)}, want: []string{"b-mid", "c-tie", "d-tie"}},
		{name: "from equals to matches nothing", q: read.Query{Plate: "AB12C", From: t0.Add(time.Hour), To: t0.Add(time.Hour)}, want: []string{}},
		{name: "from 1us after a read excludes it", q: read.Query{Plate: "AB12C", From: t0.Add(us)}, want: []string{"b-mid", "c-tie", "d-tie", "e-late"}},
		{name: "from 1ns after a read excludes it", q: read.Query{Plate: "AB12C", From: t0.Add(ns)}, want: []string{"b-mid", "c-tie", "d-tie", "e-late"}},
		{name: "from 1ns before a read includes it", q: read.Query{Plate: "AB12C", From: t0.Add(time.Hour - ns)}, want: []string{"b-mid", "c-tie", "d-tie", "e-late"}},
		{name: "to 1ns after a read includes it", q: read.Query{Plate: "AB12C", To: t0.Add(ns)}, want: []string{"a-early"}},
		{name: "to 1ns before a read excludes it", q: read.Query{Plate: "AB12C", To: t0.Add(time.Hour - ns)}, want: []string{"a-early"}},
		{name: "bounds in another time zone", q: read.Query{Plate: "AB12C", From: t0.Add(time.Hour).In(time.FixedZone("UTC+2", 2*60*60))}, want: []string{"b-mid", "c-tie", "d-tie", "e-late"}},
		{name: "other plate only", q: read.Query{Plate: "ZZ99"}, want: []string{"z-other"}},
		{name: "plate must match exactly", q: read.Query{Plate: "AB12"}, want: []string{}},
		{name: "no match", q: read.Query{Plate: "NONE1"}, want: []string{}},
		{name: "ID ties compared byte by byte", q: read.Query{Plate: "CASE1"}, want: []string{"B-upper", "a-lower", "b-lower"}},
	}

	truncate(t)
	// Saved out of order so the result order comes from ORDER BY, not insertion.
	mustSave(t,
		newRead("e-late", "AB12C", t0.Add(3*time.Hour)),
		newRead("d-tie", "AB12C", t0.Add(2*time.Hour)),
		newRead("a-early", "AB12C", t0),
		newRead("z-other", "ZZ99", t0.Add(time.Hour)),
		newRead("c-tie", "AB12C", t0.Add(2*time.Hour)),
		newRead("b-mid", "AB12C", t0.Add(time.Hour)),
		// A linguistic collation would sort these a, B, b; bytes give B, a, b.
		newRead("b-lower", "CASE1", t0),
		newRead("a-lower", "CASE1", t0),
		newRead("B-upper", "CASE1", t0),
	)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := store.Search(context.Background(), tt.q)
			if err != nil {
				t.Fatalf("Search = %v", err)
			}
			if got == nil {
				t.Fatal("Search returned a nil slice, want non-nil")
			}
			if !slices.Equal(ids(got), tt.want) {
				t.Errorf("Search ids = %v, want %v", ids(got), tt.want)
			}
			for _, r := range got {
				if r.Timestamp.Location() != time.UTC {
					t.Errorf("read %s timestamp location = %v, want UTC", r.ID, r.Timestamp.Location())
				}
			}
		})
	}
}

func TestMigrations(t *testing.T) {
	truncate(t)
	ctx := context.Background()

	var indexDef string
	err := rawDB.QueryRowContext(ctx,
		`SELECT indexdef FROM pg_indexes WHERE tablename = 'reads' AND indexname = 'reads_plate_ts_idx'`).Scan(&indexDef)
	if err != nil {
		t.Fatalf("look up index reads_plate_ts_idx: %v", err)
	}
	if !strings.Contains(indexDef, "(plate, ts)") {
		t.Errorf("index definition = %q, want it on (plate, ts)", indexDef)
	}

	if err := postgres.Migrate(ctx, rawDB); err != nil {
		t.Errorf("second Migrate = %v, want nil (nothing pending)", err)
	}
	reopened, err := postgres.Open(ctx, dsn)
	if err != nil {
		t.Fatalf("Open on a migrated database = %v", err)
	}
	if err := reopened.Close(); err != nil {
		t.Errorf("Close = %v", err)
	}
}

func TestCancelledContext(t *testing.T) {
	truncate(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := store.Save(ctx, newRead("id-1", "AB12C", t0)); !errors.Is(err, context.Canceled) {
		t.Errorf("Save error = %v, want context.Canceled", err)
	}
	if _, err := store.Get(ctx, "id-1"); !errors.Is(err, context.Canceled) {
		t.Errorf("Get error = %v, want context.Canceled", err)
	}
	if _, err := store.Search(ctx, read.Query{Plate: "AB12C"}); !errors.Is(err, context.Canceled) {
		t.Errorf("Search error = %v, want context.Canceled", err)
	}
	if _, err := store.Get(context.Background(), "id-1"); !errors.Is(err, read.ErrNotFound) {
		t.Errorf("Get after cancelled Save error = %v, want read.ErrNotFound", err)
	}
}

func TestConcurrentSaveAndSearch(t *testing.T) {
	truncate(t)
	const writers, perWriter = 8, 25
	ctx := context.Background()

	var wg sync.WaitGroup
	errs := make(chan error, writers*perWriter*2)
	for w := range writers {
		wg.Go(func() {
			for i := range perWriter {
				id := fmt.Sprintf("w%d-%03d", w, i)
				if err := store.Save(ctx, newRead(id, "AB12C", t0.Add(time.Duration(i)*time.Second))); err != nil {
					errs <- fmt.Errorf("Save(%s): %w", id, err)
				}
				got, err := store.Search(ctx, read.Query{Plate: "AB12C"})
				if err != nil {
					errs <- fmt.Errorf("Search: %w", err)
					continue
				}
				if !slices.IsSortedFunc(got, func(a, b read.Read) int {
					if c := a.Timestamp.Compare(b.Timestamp); c != 0 {
						return c
					}
					return strings.Compare(a.ID, b.ID)
				}) {
					errs <- errors.New("Search returned reads out of order")
				}
			}
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}

	got, err := store.Search(ctx, read.Query{Plate: "AB12C"})
	if err != nil {
		t.Fatalf("final Search = %v", err)
	}
	if len(got) != writers*perWriter {
		t.Errorf("final Search returned %d reads, want %d", len(got), writers*perWriter)
	}
}

func TestOpenErrorHidesPassword(t *testing.T) {
	truncate(t)
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatalf("parse dsn: %v", err)
	}
	const wrong = "wrong-pw-91c2"
	u.User = url.UserPassword(u.User.Username(), wrong)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	s, err := postgres.Open(ctx, u.String())
	if err == nil {
		_ = s.Close() // the test fails anyway; closing just frees the pool
		t.Fatal("Open with a wrong password = nil, want error")
	}
	if msg := err.Error(); strings.Contains(msg, wrong) || strings.Contains(msg, password) {
		t.Errorf("Open error = %q, want it not to contain any password", msg)
	}
}
