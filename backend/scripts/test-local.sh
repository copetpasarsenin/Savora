#!/usr/bin/env bash
# Jalankan seluruh tes backend terhadap DB scratch lokal savora_gotest di container savora-local-db.
# Tidak membaca backend/.env dan mengosongkan DATABASE_URL/DB_* supaya tidak ada jalur ke produksi.
# Setelah tes, DB scratch dicek harus kosong (tidak ada sisa baris tes), lalu di-drop.
set -euo pipefail

CONTAINER="${CONTAINER:-savora-local-db}"
PORT="${PORT:-5433}"
SCRATCH=savora_gotest
cd "$(dirname "$0")/.."

psql_c() { docker exec -i "$CONTAINER" psql -U postgres -v ON_ERROR_STOP=1 -q "$@"; }

psql_c -c "DROP DATABASE IF EXISTS $SCRATCH WITH (FORCE)" -c "CREATE DATABASE $SCRATCH"
trap 'psql_c -c "DROP DATABASE IF EXISTS '"$SCRATCH"' WITH (FORCE)" && echo "DB $SCRATCH di-drop."' EXIT

# Skema public (tanpa data) dari DB lokal savora, supaya FK/constraint sama seperti produksi.
if [ "$(psql_c -Atc "SELECT 1 FROM pg_database WHERE datname='savora'")" = 1 ]; then
  psql_c -d "$SCRATCH" -c "DROP SCHEMA public CASCADE"
  docker exec "$CONTAINER" pg_dump -U postgres -d savora --schema-only -n public --no-owner --no-acl \
    | psql_c -d "$SCRATCH" >/dev/null
  echo "Skema public disalin dari DB lokal savora."
else
  echo "DB lokal savora tidak ada; tabel dibuat oleh AutoMigrate di tes."
fi

# Password lewat PGPASSWORD (dibaca pgx), bukan di URL, supaya tidak pernah tercetak.
PGPASSWORD="$(docker exec "$CONTAINER" printenv POSTGRES_PASSWORD)"
export PGPASSWORD

set +e
env -u DATABASE_URL -u DB_HOST -u DB_PORT -u DB_USER -u DB_PASSWORD -u DB_NAME -u DB_SSLMODE \
  -u RUN_LIVE_LLM_SMOKE \
  TEST_DATABASE_URL="postgres://postgres@127.0.0.1:${PORT}/${SCRATCH}?sslmode=disable" \
  go test ./... -count=1 "$@"
rc=$?
set -e

# Cek sisa: DB scratch mulai kosong, jadi tabel apa pun yang berisi = cleanup tes bocor.
residue="$(psql_c -d "$SCRATCH" -At <<'SQL'
SELECT table_name || '=' || n FROM (
  SELECT table_name,
         (xpath('/row/c/text()', query_to_xml(format('SELECT count(*) AS c FROM public.%I', table_name), false, true, '')))[1]::text::int AS n
  FROM information_schema.tables WHERE table_schema = 'public' AND table_type = 'BASE TABLE'
) s WHERE n > 0 ORDER BY 1;
SQL
)"
if [ -n "$residue" ]; then
  echo "SISA BARIS TES di $SCRATCH:"; echo "$residue"; rc=1
else
  echo "Cek sisa: $SCRATCH bersih (semua tabel public 0 baris)."
fi
exit $rc
