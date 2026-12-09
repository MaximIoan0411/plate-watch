// Package postgres provides a PostgreSQL implementation of the read.Store
// port, using pgx through database/sql. Open applies the embedded schema
// migrations (see package migrations) before returning.
package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	// Registers the "pgx" database/sql driver.
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/MaximIoan0411/plate-watch/internal/read"
	"github.com/MaximIoan0411/plate-watch/migrations"
)

// Pool limits. A small fixed pool keeps one instance from exhausting the
// server's connection slots; idle connections are recycled so a database
// failover or restart is picked up without restarting the service.
const (
	maxOpenConns    = 10
	maxIdleConns    = 10
	connMaxIdleTime = 5 * time.Minute
	connMaxLifetime = 30 * time.Minute
)

// uniqueViolation is the PostgreSQL SQLSTATE for a duplicate key.
const uniqueViolation = "23505"

// Fails the build, rather than a caller at run time, if Store drifts from the port.
var _ read.Store = (*Store)(nil)

// Store keeps reads in the PostgreSQL table "reads". Create one with Open;
// the zero value is not usable.
//
// Store is safe for concurrent use by multiple goroutines: *sql.DB pools the
// connections and PostgreSQL isolates the statements, so Store itself holds
// no lock. Returned reads and slices are new on every call.
type Store struct {
	db *sql.DB
}

// Open connects to the database at url (a postgres:// or postgresql:// URL),
// checks that it is reachable, and applies every pending migration. It
// returns an error if any step fails; the error never contains the password.
// The caller must Close the returned Store.
func Open(ctx context.Context, url string) (*Store, error) {
	db, err := sql.Open("pgx", url)
	if err != nil {
		return nil, fmt.Errorf("postgres: open: %w", err)
	}
	db.SetMaxOpenConns(maxOpenConns)
	db.SetMaxIdleConns(maxIdleConns)
	db.SetConnMaxIdleTime(connMaxIdleTime)
	db.SetConnMaxLifetime(connMaxLifetime)

	if err := db.PingContext(ctx); err != nil {
		return nil, errors.Join(fmt.Errorf("postgres: connect: %w", err), db.Close())
	}
	if err := Migrate(ctx, db); err != nil {
		return nil, errors.Join(err, db.Close())
	}
	return &Store{db: db}, nil
}

// Migrate applies every pending embedded migration to db, in version order.
// Applied versions are recorded in goose's version table, so it is safe to
// call on every startup; with nothing pending it does nothing.
func Migrate(ctx context.Context, db *sql.DB) error {
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS())
	if err != nil {
		return fmt.Errorf("postgres: migrate: %w", err)
	}
	if _, err := provider.Up(ctx); err != nil {
		return fmt.Errorf("postgres: migrate: %w", err)
	}
	return nil
}

// Close closes the connection pool, waiting for running statements to finish.
func (s *Store) Close() error {
	return s.db.Close()
}

// Save inserts r. It returns an error and stores nothing if r.ID is empty or
// already stored (the error then wraps a *pgconn.PgError with code 23505), if
// a value breaks a CHECK constraint, or if ctx is done.
func (s *Store) Save(ctx context.Context, r read.Read) error {
	if r.ID == "" {
		return errors.New("postgres: save read: empty ID")
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO reads (id, plate, ts, camera_id, lat, lon, confidence)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		r.ID, r.Plate, r.Timestamp, r.CameraID, r.Lat, r.Lon, r.Confidence)
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == uniqueViolation {
		return fmt.Errorf("postgres: save read %q: ID already stored: %w", r.ID, err)
	}
	if err != nil {
		return fmt.Errorf("postgres: save read %q: %w", r.ID, err)
	}
	return nil
}

// Get returns the read with the given ID, with its timestamp in UTC. It
// returns an error matching read.ErrNotFound if there is none, and one
// matching ctx.Err() if ctx is done.
func (s *Store) Get(ctx context.Context, id string) (read.Read, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, plate, ts, camera_id, lat, lon, confidence FROM reads WHERE id = $1`, id)
	r, err := scanRead(row)
	if errors.Is(err, sql.ErrNoRows) {
		return read.Read{}, fmt.Errorf("postgres: get read %q: %w", id, read.ErrNotFound)
	}
	if err != nil {
		return read.Read{}, fmt.Errorf("postgres: get read %q: %w", id, err)
	}
	return r, nil
}

// Search returns the reads whose plate equals q.Plate exactly and whose
// timestamp falls in [q.From, q.To), a zero bound leaving that end open,
// sorted by timestamp and then by ID compared byte by byte, timestamps in
// UTC. It returns an empty, non-nil slice when nothing matches, and an error
// matching ctx.Err() if ctx is done.
func (s *Store) Search(ctx context.Context, q read.Query) ([]read.Read, error) {
	var sb strings.Builder
	sb.WriteString(`SELECT id, plate, ts, camera_id, lat, lon, confidence FROM reads WHERE plate = $1`)
	args := []any{q.Plate}
	// Stored timestamps are whole microseconds (read.TimestampPrecision), so
	// rounding a bound up to the next microsecond selects exactly the same
	// reads; PostgreSQL would otherwise round it to the nearest one, which
	// can move a read across the bound.
	if !q.From.IsZero() {
		args = append(args, ceilPrecision(q.From))
		sb.WriteString(` AND ts >= $`)
		sb.WriteString(strconv.Itoa(len(args)))
	}
	if !q.To.IsZero() {
		args = append(args, ceilPrecision(q.To))
		sb.WriteString(` AND ts < $`)
		sb.WriteString(strconv.Itoa(len(args)))
	}
	// COLLATE "C" compares IDs byte by byte, like the memory store, whatever
	// the database's default collation.
	sb.WriteString(` ORDER BY ts, id COLLATE "C"`)

	rows, err := s.db.QueryContext(ctx, sb.String(), args...)
	if err != nil {
		return nil, fmt.Errorf("postgres: search reads: %w", err)
	}
	defer func() {
		// Rows are fully read below and rows.Err is checked; Close only
		// returns the connection to the pool.
		_ = rows.Close()
	}()

	reads := make([]read.Read, 0)
	for rows.Next() {
		r, err := scanRead(rows)
		if err != nil {
			return nil, fmt.Errorf("postgres: search reads: %w", err)
		}
		reads = append(reads, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: search reads: %w", err)
	}
	return reads, nil
}

type scanner interface {
	Scan(dest ...any) error
}

func scanRead(sc scanner) (read.Read, error) {
	var r read.Read
	if err := sc.Scan(&r.ID, &r.Plate, &r.Timestamp, &r.CameraID, &r.Lat, &r.Lon, &r.Confidence); err != nil {
		return read.Read{}, err
	}
	r.Timestamp = r.Timestamp.UTC()
	return r, nil
}

func ceilPrecision(t time.Time) time.Time {
	c := t.Truncate(read.TimestampPrecision)
	if c.Before(t) {
		c = c.Add(read.TimestampPrecision)
	}
	return c
}
