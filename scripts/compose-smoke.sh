#!/usr/bin/env bash
# End-to-end smoke test of docker-compose.yml: builds and starts app + db,
# checks /healthz, the non-root UID, POST /reads, GET /reads/{id},
# GET /reads?plate= and that the logs hold no plate or password, recreates
# both containers and checks the read is still there (named volume), then
# removes everything, volume included.
#
# It uses its own compose project, port and throwaway credentials, so it never
# touches your .env or a stack you started with docker compose up.
# Usage: scripts/compose-smoke.sh   (needs docker, curl)
set -euo pipefail

cd "$(dirname "$0")/.."

project=platewatch-smoke
port=${SMOKE_PORT:-18080}
base="http://127.0.0.1:${port}"
env_file=$(mktemp)
password="smoke$(date +%s)"

cat >"$env_file" <<ENV
POSTGRES_USER=platewatch
POSTGRES_DB=platewatch
POSTGRES_PASSWORD=${password}
APP_PORT=${port}
ENV

compose() { docker compose -p "$project" --env-file "$env_file" "$@"; }

cleanup() {
	compose down -v --remove-orphans >/dev/null 2>&1 || true
	rm -f "$env_file"
}
trap cleanup EXIT

fail() {
	echo "FAIL: $*" >&2
	compose logs --no-color >&2 || true
	exit 1
}

wait_healthy() {
	for _ in $(seq 60); do
		if curl -fsS "$base/healthz" >/dev/null 2>&1; then
			return 0
		fi
		sleep 1
	done
	fail "/healthz did not answer within 60s"
}

echo "== build and start"
compose build --quiet
compose up -d --quiet-pull
wait_healthy
echo "ok   /healthz"

echo "== image runs as non-root"
# Numeric UID: docker top would otherwise map it to a name from this host.
uid=$(docker top "$(compose ps -q app)" -o pid,uid | awk 'NR == 2 { print $2 }')
[[ "$uid" =~ ^[0-9]+$ ]] && [ "$uid" -ne 0 ] || fail "app process UID is '${uid}', want non-zero"
echo "ok   app process UID: ${uid}"

echo "== app chose the PostgreSQL store (migrations run before this log line)"
compose logs app | grep -q '"store":"postgres"' || fail "app did not log store=postgres"
echo "ok   store=postgres"

echo "== POST /reads"
body='{"plate":"sm-01 k","timestamp":"2026-01-02T03:04:05Z","camera_id":"cam-smoke","lat":44.43,"lon":26.1,"confidence":0.9}'
created=$(curl -fsS -X POST -H 'Content-Type: application/json' -d "$body" "$base/reads") || fail "POST /reads"
id=$(printf '%s' "$created" | sed -n 's/.*"id":"\([^"]*\)".*/\1/p')
[ -n "$id" ] || fail "no id in POST response: $created"
printf '%s' "$created" | grep -q '"plate":"SM01K"' || fail "plate not normalized: $created"
echo "ok   created ${id}"

echo "== GET /reads/{id} and search"
curl -fsS "$base/reads/$id" | grep -q "\"id\":\"$id\"" || fail "GET /reads/$id"
curl -fsS "$base/reads?plate=SM01K" | grep -q "\"id\":\"$id\"" || fail "search by plate"
echo "ok   get and search"

echo "== logs hold no plate or password"
# Checked before recreating the containers, which discards these logs.
logs=$(compose logs --no-color app)
grep -q '"server listening"' <<<"$logs" || fail "could not read the app logs"
if grep -qE "SM01K|sm-01 k|${password}" <<<"$logs"; then
	fail "app logs contain the plate or the password"
fi
echo "ok   logs clean"

echo "== data survives recreating the containers (named volume)"
compose down >/dev/null 2>&1 || fail "compose down"
compose up -d --quiet-pull >/dev/null 2>&1 || fail "compose up after down"
wait_healthy
curl -fsS "$base/reads/$id" | grep -q "\"id\":\"$id\"" || fail "read lost after down and up"
echo "ok   read still there after down and up"

echo "PASS"
