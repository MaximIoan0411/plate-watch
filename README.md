# Plate Watch

[![CI](https://github.com/MaximIoan0411/plate-watch/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/MaximIoan0411/plate-watch/actions/workflows/ci.yml)

A small license plate recognition (ALPR) backend in Go. Cameras send plate
reads; the service validates and stores them, and clients search the reads of
one plate within a time range. It uses only the standard library `net/http`,
and stores reads in PostgreSQL (or in memory when no database is configured).

## Architecture

Hexagonal (ports and adapters): business logic in the middle, HTTP and storage
at the edges. Dependencies point inward; the domain imports nothing from the
rest of the project.

```
  HTTP client
      │
  internal/httpapi        handlers, JSON in/out, domain errors → status codes
      │
  internal/service        record, get, search; clock and ID generator injected
      │
  internal/read           domain: Read, Query, plate normalization, validation
      │
  read.Store (port)       Save, Get, Search
      ├── internal/store/memory     map + sync.RWMutex (no DATABASE_URL)
      └── internal/store/postgres   pgx via database/sql, embedded migrations
```

## Quick start

Requires Docker with Compose.

```sh
cp .env.example .env    # then set POSTGRES_PASSWORD in .env
docker compose up --build
```

The API listens on http://localhost:8080. The database schema is created
automatically at startup, and data is kept in a named volume.

## API

Every error uses one format: `{"error": "...", "details": ["<field>: <problem>", ...]}`.
Timestamps are RFC 3339; the service returns them in UTC.

### `GET /healthz`

```sh
curl http://localhost:8080/healthz
```
```json
{"status":"ok"}
```
`200`

### `POST /reads`

All fields are required. `plate` is normalized (see [Design decisions](#design-decisions));
`timestamp` may be at most 5 minutes in the future; `camera_id` is 1-64
characters; `lat` -90..90, `lon` -180..180, `confidence` 0..1.

```sh
curl -i -X POST http://localhost:8080/reads \
  -H 'Content-Type: application/json' \
  -d '{"plate":"ab-12 c","timestamp":"2026-12-09T08:30:00Z","camera_id":"cam-7","lat":44.4268,"lon":26.1025,"confidence":0.93}'
```
```
HTTP/1.1 201 Created
Location: /reads/MCULOZIUDGW76SLHN37PD7WFKC
```
```json
{"id":"MCULOZIUDGW76SLHN37PD7WFKC","plate":"AB12C","timestamp":"2026-12-09T08:30:00Z","camera_id":"cam-7","lat":44.4268,"lon":26.1025,"confidence":0.93}
```

| Status | When |
|---|---|
| `201` | Stored; the body is the stored read, `Location` points to it |
| `400` | Invalid JSON, missing or invalid fields (every problem is listed), e.g. `{"error":"invalid read","details":["plate: must be 2-10 characters","lat: must be between -90 and 90"]}` |
| `413` | Body larger than 1 MiB |
| `500` | Unexpected failure (details are logged, not returned) |

### `GET /reads/{id}`

```sh
curl http://localhost:8080/reads/MCULOZIUDGW76SLHN37PD7WFKC
```
```json
{"id":"MCULOZIUDGW76SLHN37PD7WFKC","plate":"AB12C","timestamp":"2026-12-09T08:30:00Z","camera_id":"cam-7","lat":44.4268,"lon":26.1025,"confidence":0.93}
```

| Status | When |
|---|---|
| `200` | Found |
| `404` | No read with that ID: `{"error":"read not found","details":[]}` |
| `500` | Unexpected failure |

### `GET /reads?plate=P[&from=T][&to=T]`

Returns the reads of one plate in the half-open range `[from, to)`, oldest
first. `plate` is required; `from` and `to` are optional.

```sh
curl 'http://localhost:8080/reads?plate=ab-12c&from=2026-12-09T00:00:00Z&to=2026-12-10T00:00:00Z'
```
```json
[{"id":"MCULOZIUDGW76SLHN37PD7WFKC","plate":"AB12C","timestamp":"2026-12-09T08:30:00Z","camera_id":"cam-7","lat":44.4268,"lon":26.1025,"confidence":0.93}]
```

| Status | When |
|---|---|
| `200` | Matching reads, or `[]` when none match |
| `400` | Missing plate, a bound that is not RFC 3339, `from` after `to`, or an unknown or repeated parameter, e.g. `{"error":"invalid query","details":["plate: is required"]}` |
| `500` | Unexpected failure |

Unknown paths get `404` (`"not found"`) and wrong methods get `405`
(`"method not allowed"`, with an `Allow` header), in the same format.

## Configuration

Environment variables; `.env.example` documents each one.

| Variable | Default | Used by | Meaning |
|---|---|---|---|
| `ADDR` | `:8080` | app | Listen address, `host:port` |
| `DATABASE_URL` | unset (in-memory store) | app | `postgres://` or `postgresql://` URL; compose sets it for you |
| `POSTGRES_USER` | `platewatch` | compose | Database user |
| `POSTGRES_DB` | `platewatch` | compose | Database name |
| `POSTGRES_PASSWORD` | none, required | compose | Database password |
| `APP_PORT` | `8080` | compose | Host port the API is published on |

## Development

Requires Go (version in `go.mod`); Docker for integration tests.
`make tools` installs the pinned golangci-lint and govulncheck.

| Command | What it does |
|---|---|
| `make test` | Unit tests with `-race` and coverage |
| `make test-integration` | Also the integration tests against PostgreSQL in a container (testcontainers) |
| `make lint` | golangci-lint |
| `make vuln` | govulncheck |
| `make ci` | All of the above; run before every push |

`scripts/compose-smoke.sh` checks the whole Docker Compose stack end to end.

## CI

- **Every pull request and every push to `main`** (`.github/workflows/ci.yml`):
  Unit tests, Lint, Vulnerability check and Integration tests.
- **Weekly** (`.github/workflows/vuln-weekly.yml`): govulncheck runs every
  Monday at 06:00 UTC to catch vulnerabilities published between pushes. It
  can also be started by hand from the Actions tab.
- **Rules on `main`**: changes land only through pull requests (squash-merged
  by convention, so the PR title becomes the commit); Unit tests, Lint,
  Vulnerability check and Integration tests must pass; force pushes and
  deleting `main` are blocked.

## Design decisions

- **Plate normalization**: plates are trimmed, spaces and dashes removed, and
  uppercased (`" ab-12 c "` → `AB12C`), then must be 2-10 characters `A-Z0-9`.
  The same rule applies on write and on search, so any spelling finds the read.
- **Half-open range `[from, to)`**: a read at exactly `from` matches, one at
  exactly `to` does not, so consecutive windows never count a read twice.
- **`200 []` on an empty search**: no match is a valid answer, not an error.
- **No plates in logs**: plate data is sensitive, so logs carry the read ID
  instead. Every search must name a plate; there is no "list everything".
- **PostgreSQL behind the Store port**: the service only knows `read.Store`.
  The memory and PostgreSQL adapters follow the same contract (including
  microsecond timestamps and the sort order), so either can be swapped in.

## Project structure

| Path | Contents |
|---|---|
| `cmd/platewatch` | Entry point: configuration, store selection, HTTP server, graceful shutdown |
| `internal/config` | Configuration from environment variables, with defaults and validation |
| `internal/read` | Domain: `Read`, `Query`, plate normalization, validation, errors, `Store` port |
| `internal/service` | Business logic: record, get and search reads |
| `internal/httpapi` | HTTP handlers, router and the shared JSON error format |
| `internal/store/memory` | In-memory `Store` |
| `internal/store/postgres` | PostgreSQL `Store` |
| `migrations` | SQL schema migrations (goose), embedded in the binary |
| `scripts` | Docker Compose smoke test |
