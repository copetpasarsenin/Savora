#!/usr/bin/env bash
# Semua pengecekan sebelum PR: lint, tes, dan build. Dipakai juga oleh CI (.github/workflows/check.yml).
# Butuh Docker, Go, Node. Postgres dibuat sementara di container sendiri; backend/.env dan savora-local-db tidak dipakai.
set -euo pipefail
cd "$(dirname "$0")/.."

docker info >/dev/null 2>&1 || { echo "GAGAL: Docker tidak jalan. Tanpa DB, tes backend dilewati diam-diam."; exit 1; }

unset DATABASE_URL DB_HOST DB_PORT DB_USER DB_PASSWORD DB_NAME DB_SSLMODE APP_ENV RUN_LIVE_LLM_SMOKE DYNAMIC_PRICING
TMP="$(mktemp -d)"
DB="savora-check-$$"
trap 'docker rm -f "$DB" >/dev/null 2>&1 || true; rm -rf "$TMP"' EXIT

backend() {
  docker run -d --rm --name "$DB" --tmpfs /var/lib/postgresql/data -p 127.0.0.1::5432 \
    -e POSTGRES_PASSWORD=check -e POSTGRES_DB=check postgres:17
  local dsn i ready=""
  dsn="postgres://postgres:check@127.0.0.1:$(docker port "$DB" 5432/tcp | head -1 | sed 's/.*://')/check?sslmode=disable"
  # -h: server sementara milik entrypoint image hanya mendengar di socket.
  for i in $(seq 60); do docker exec "$DB" pg_isready -q -h 127.0.0.1 && ready=1 && break; sleep 0.5; done
  [ -n "$ready" ] || { echo "Postgres tidak siap"; return 1; }
  { echo "DROP SCHEMA public CASCADE;"; cat scripts/check-schema.sql; } |
    docker exec -i "$DB" psql -U postgres -d check -q -v ON_ERROR_STOP=1 -f - >/dev/null

  cd backend
  go vet ./...
  TEST_DATABASE_URL="$dsn" go test ./... -count=1 -v
}

[ -d frontend/node_modules ] || (cd frontend && npm ci --no-audit --no-fund)

names=(backend lint test build)
pids=()
(backend) >"$TMP/backend.log" 2>&1 & pids+=($!)
(cd frontend && npm run lint) >"$TMP/lint.log" 2>&1 & pids+=($!)
(cd frontend && npm test) >"$TMP/test.log" 2>&1 & pids+=($!)
(cd frontend && npm run build) >"$TMP/build.log" 2>&1 & pids+=($!)

failed=()
for i in "${!names[@]}"; do
  n="${names[$i]}"
  if ! wait "${pids[$i]}"; then
    failed+=("$n")
  elif [ "$n" = backend ] && grep -q "tes DB dilewati" "$TMP/backend.log"; then
    echo "Tes DB dilewati padahal Postgres ada." >>"$TMP/backend.log"
    failed+=("$n")
  else
    echo "ok     $n"
    continue
  fi
  echo "GAGAL  $n"
  if [ "$n" = backend ]; then
    grep -E -B 15 '^[[:space:]]*--- FAIL|^panic:' "$TMP/backend.log" | grep -vE '^=== |--- (PASS|SKIP)' | tail -n 80 || true
  fi
  tail -n 40 "$TMP/$n.log"
done

[ "${#failed[@]}" -eq 0 ] || { echo "Pengecekan gagal: ${failed[*]}"; exit 1; }
echo "Semua pengecekan lolos."
