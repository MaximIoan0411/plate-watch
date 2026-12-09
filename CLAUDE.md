# Plate Watch

Mini ALPR service in Go: receives plate reads, stores them, lets clients search them
and (later) raises alerts for plates on a hotlist.
Module: github.com/MaximIoan0411/plate-watch.
Original requirements: REQUIREMENTS.local.md (local only, not in git) — read it when planning.

## Architecture (hexagonal / ports and adapters)
- cmd/platewatch/         entrypoint: load config, wiring, http.Server, graceful shutdown
- internal/config/        configuration from environment variables (the only place using os.Getenv)
- internal/read/          domain: Read type, plate normalization, validation, sentinel errors, Store port
- internal/service/       business logic; depends only on the domain and the Store port
- internal/store/memory/  in-memory adapter (map + sync.RWMutex)            [M1]
- internal/store/postgres/ PostgreSQL adapter (database/sql + pgx)          [M2]
- internal/httpapi/       handlers and router; maps domain errors to status codes
- migrations/             goose SQL migrations embedded with //go:embed     [M2]

Rules:
- Dependencies point inward: the domain imports nothing from internal/.
- Standard library net/http only (Go 1.22+ ServeMux patterns). No web frameworks.
- context.Context first in anything that does I/O. No global mutable state; constructor injection.
- Sentinel errors in the domain, wrapped with %w, compared with errors.Is/As.
- One JSON error format for every handler: {"error": "...", "details": [...]}.
- New configuration = a field in internal/config with a default and validation + a line in .env.example.
- Every error is checked; an intentionally ignored error uses `_ =` with a comment saying why.

## Comments
- Doc comments on every exported identifier: start with its name, state the contract
  (errors returned, units, concurrency safety). One package comment per package.
- Inline comments only to explain WHY, never to restate WHAT the code does.
- No commented-out code, no history notes ("added for #4", "fixed"), no TODO without an issue number.

## Privacy
- Never log full plate numbers; log the read ID instead.
- Searches must be scoped: plate is required on GET /reads.
- No secrets in code or in the repo; configuration comes from environment variables.

## Commands
make test | make test-integration (Docker) | make lint | make fmt | make vuln | make ci (before every push)

## Testing rules
- Code and its tests in the SAME commit. A behavior change without tests is not done.
- Table-driven tests with t.Run, black-box packages, standard library only (no testify).
- Boundary cases for every validation rule; missing-field cases for every required field.
- Service tests use hand-written fakes of the Store port.
- Handler tests go through the real router with httptest.
- Integration tests: //go:build integration, testcontainers-go, TestMain, real migrations,
  TRUNCATE at the start of each test, no hardcoded host/port.
- Never delete, skip or weaken a failing test to make it pass.

## Git and GitHub
- Never commit or push to main. One issue = one branch = one PR.
- Branch: <type>/<short-description>. Conventional Commits, max ~72 chars.
- PRs are squash-merged: the PR TITLE becomes the commit on main and must be a Conventional Commit.
- PR body: ## What, ## Why, ## How tested, Closes #<issue>.
- Never commit secrets, .env files, built binaries or REQUIREMENTS.local.md.

## How to work with me
- Non-trivial change: propose a short plan and wait for my approval.
- Stay within the issue's scope; list unrelated problems instead of fixing them.
- Ask before adding a dependency or changing .golangci.yml, CI workflows, Makefile targets or applied migrations.
- //nolint only for a verified false positive, with the linter and a reason, after asking.
- Report which commands you ran and their results.

## Workflow
/feature <issue> -> I review the diff -> /pr -> CI -> I squash-merge -> /log-decision.
If a check fails, use the ci-debugger subagent.