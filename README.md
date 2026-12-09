# Plate Watch

A small license plate recognition (ALPR) backend in Go. It receives plate reads
from cameras, stores them in PostgreSQL, and lets clients search the reads of a
plate within a time range.

## Run it

Requires Docker with Compose.

```sh
cp .env.example .env    # once; then set POSTGRES_PASSWORD in .env
docker compose up --build
```

The API listens on http://localhost:8080 (`GET /healthz`, `POST /reads`,
`GET /reads/{id}`, `GET /reads?plate=...&from=...&to=...`).
