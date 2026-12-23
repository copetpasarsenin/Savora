#!/usr/bin/env bash
# Jalankan seluruh tes backend terhadap DB scratch lokal savora_gotest di container savora-local-db.
# Tidak membaca backend/.env dan mengosongkan DATABASE_URL/DB_* supaya tidak ada jalur ke produksi.
# Setelah tes, DB scratch dicek harus kosong (tidak ada sisa baris tes), lalu di-drop.
set -euo pipefail

CONTAINER="${CONTAINER:-savora-local-db}"
PORT="${PORT:-5433}"
SCRATCH=savora_gotest
MIGDB=savora_gotest_mig
cd "$(dirname "$0")/.."

psql_c() { docker exec -i -e PGOPTIONS='-c client_min_messages=warning' "$CONTAINER" psql -U postgres -v ON_ERROR_STOP=1 -q "$@"; }
migrate() { psql_c -d "$1" -f - <"migrations/$2"; }
copy_schema() {
  psql_c -d "$1" -c "DROP SCHEMA public CASCADE"
  docker exec "$CONTAINER" pg_dump -U postgres -d savora --schema-only -n public --no-owner --no-acl \
    | psql_c -d "$1" >/dev/null
}
f7_cols() {
  psql_c -d "$1" -Atc "SELECT count(*) FROM information_schema.columns WHERE table_schema='public' AND (
    (table_name='products' AND column_name='dynamic_pricing_enabled' AND is_nullable='NO' AND column_default='true') OR
    (table_name='orders' AND column_name IN ('unit_price','price_tier','s_urg') AND is_nullable='YES'))"
}

donation_cols() {
  psql_c -d "$1" -Atc "SELECT count(*) FROM information_schema.columns WHERE table_schema='public'
    AND table_name='donation_offers' AND column_name='title' AND is_nullable='NO' AND column_default IS NOT NULL"
}

price_check() {
  psql_c -d "$1" -Atc "SELECT count(*) FROM pg_constraint WHERE conname='products_min_price_check' AND convalidated"
}

onboarding_cols() {
  psql_c -d "$1" -Atc "SELECT (SELECT count(*) FROM information_schema.columns WHERE table_schema='public'
      AND table_name='customer_profiles' AND column_name='food_interests' AND is_nullable='YES' AND data_type='jsonb')
    + (SELECT count(*) FROM pg_constraint WHERE conname='customer_profiles_food_interests_check')"
}

allergen_cols() {
  psql_c -d "$1" -Atc "SELECT (SELECT count(*) FROM information_schema.columns WHERE table_schema='public'
      AND table_name='products' AND column_name='allergens' AND is_nullable='NO' AND data_type='jsonb')
    + (SELECT count(*) FROM pg_constraint WHERE conname='products_allergens_check')"
}

revenue_sources() {
  psql_c -d "$1" -Atc "SELECT string_agg(source_type || ':' || source_id, ' ' ORDER BY source_id) FROM platform_revenue"
}

approval_roles() {
  psql_c -d "$1" -Atc "SELECT string_agg(name || ':' || role, ' ' ORDER BY name) FROM users WHERE email LIKE 'backfill_%@test.local'"
}

notif_umkm_id_nullable() {
  psql_c -d "$1" -Atc "SELECT count(*) FROM information_schema.columns WHERE table_schema='public'
    AND table_name='notifications' AND column_name='umkm_id' AND is_nullable='YES'"
}

psql_c -c "DROP DATABASE IF EXISTS $SCRATCH WITH (FORCE)" -c "CREATE DATABASE $SCRATCH"
trap 'psql_c -c "DROP DATABASE IF EXISTS '"$SCRATCH"' WITH (FORCE)" -c "DROP DATABASE IF EXISTS '"$MIGDB"' WITH (FORCE)" && echo "DB $SCRATCH & $MIGDB di-drop."' EXIT

# Skema public (tanpa data) dari DB lokal savora, supaya FK/constraint sama seperti produksi.
if [ "$(psql_c -Atc "SELECT 1 FROM pg_database WHERE datname='savora'")" = 1 ]; then
  copy_schema "$SCRATCH"
  migrate "$SCRATCH" f7_dynamic_pricing_up.sql # sesudah F3a (sudah ada di skema savora); idempoten
  migrate "$SCRATCH" donation_columns_up.sql # sesudah F7; idempoten
  migrate "$SCRATCH" allergens_up.sql # sesudah donation_columns; idempoten
  migrate "$SCRATCH" price_check_up.sql # sesudah allergens; idempoten
  migrate "$SCRATCH" customer_onboarding_up.sql # sesudah price_check; idempoten
  migrate "$SCRATCH" notifications_umkm_id_nullable_up.sql # sesudah customer_onboarding; idempoten
  migrate "$SCRATCH" platform_revenue_source_type.sql # sesudah notifications; idempoten
  migrate "$SCRATCH" umkm_role_backfill.sql # sesudah platform_revenue; idempoten
  echo "Skema public disalin dari DB lokal savora + migrasi F7 + donation_columns + allergens + price_check + customer_onboarding + notifications_umkm_id_nullable + platform_revenue_source_type + umkm_role_backfill."

  # Migrasi F7 down -> up -> up (idempoten) -> down -> up di DB scratch terpisah.
  psql_c -c "DROP DATABASE IF EXISTS $MIGDB WITH (FORCE)" -c "CREATE DATABASE $MIGDB"
  copy_schema "$MIGDB"
  got=""
  for step in down up up down up; do
    migrate "$MIGDB" "f7_dynamic_pricing_$step.sql"
    got="$got $step=$(f7_cols "$MIGDB")"
  done
  [ "$got" = " down=0 up=4 up=4 down=0 up=4" ] || { echo "Migrasi F7 tidak bersih:$got"; exit 1; }
  echo "Migrasi F7 bersih:$got"

  # Migrasi donation_columns down -> up -> up (idempoten) -> down -> up di DB scratch yang sama.
  got=""
  for step in down up up down up; do
    migrate "$MIGDB" "donation_columns_$step.sql"
    got="$got $step=$(donation_cols "$MIGDB")"
  done
  [ "$got" = " down=0 up=1 up=1 down=0 up=1" ] || { echo "Migrasi donation_columns tidak bersih:$got"; exit 1; }
  echo "Migrasi donation_columns bersih:$got"

  # Migrasi allergens down -> up -> up (idempoten) -> down -> up di DB scratch yang sama.
  got=""
  for step in down up up down up; do
    migrate "$MIGDB" "allergens_$step.sql"
    got="$got $step=$(allergen_cols "$MIGDB")"
  done
  [ "$got" = " down=0 up=2 up=2 down=0 up=2" ] || { echo "Migrasi allergens tidak bersih:$got"; exit 1; }
  echo "Migrasi allergens bersih:$got"

  # Migrasi price_check down -> up -> up (idempoten) -> down -> up; lalu baris melanggar harus menggagalkan up.
  got=""
  for step in down up up down up; do
    migrate "$MIGDB" "price_check_$step.sql"
    got="$got $step=$(price_check "$MIGDB")"
  done
  [ "$got" = " down=0 up=1 up=1 down=0 up=1" ] || { echo "Migrasi price_check tidak bersih:$got"; exit 1; }
  migrate "$MIGDB" price_check_down.sql
  psql_c -d "$MIGDB" -c "INSERT INTO products (name, rescue_price, min_price) VALUES ('price_check_bad', 1000, 2000)"
  if migrate "$MIGDB" price_check_up.sql 2>/dev/null; then echo "price_check_up lolos padahal ada baris melanggar"; exit 1; fi
  [ "$(price_check "$MIGDB")" = 0 ] || { echo "price_check gagal tapi constraint terpasang"; exit 1; }
  echo "Migrasi price_check bersih:$got; baris melanggar -> gagal keras"

  # Migrasi customer_onboarding down -> up -> up (idempoten) -> down -> up; nilai di luar atribut x_i ditolak CHECK.
  got=""
  for step in down up up down up; do
    migrate "$MIGDB" "customer_onboarding_$step.sql"
    got="$got $step=$(onboarding_cols "$MIGDB")"
  done
  [ "$got" = " down=0 up=2 up=2 down=0 up=2" ] || { echo "Migrasi customer_onboarding tidak bersih:$got"; exit 1; }
  # CHECK dievaluasi sebelum FK (trigger AFTER), jadi error harus menyebut nama constraint-nya.
  err="$(psql_c -d "$MIGDB" -c "INSERT INTO customer_profiles (user_id, food_interests) VALUES (0, '[\"Sushi\"]')" 2>&1 || true)"
  case "$err" in
    *customer_profiles_food_interests_check*) ;;
    *) echo "CHECK food_interests tidak menolak nilai di luar atribut x_i: $err"; exit 1 ;;
  esac
  echo "Migrasi customer_onboarding bersih:$got; nilai tak dikenal -> ditolak CHECK"

  # Migrasi notifications down -> up -> up (idempoten) -> down -> up; tanpa kolom umkm_id keduanya tidak berbuat apa-apa.
  psql_c -d "$MIGDB" -c "ALTER TABLE notifications ADD COLUMN IF NOT EXISTS umkm_id bigint"
  got=""
  for step in down up up down up; do
    migrate "$MIGDB" "notifications_umkm_id_nullable_$step.sql"
    got="$got $step=$(notif_umkm_id_nullable "$MIGDB")"
  done
  [ "$got" = " down=0 up=1 up=1 down=0 up=1" ] || { echo "Migrasi notifications tidak bersih:$got"; exit 1; }
  psql_c -d "$MIGDB" -c "ALTER TABLE notifications DROP COLUMN umkm_id"
  for step in up down; do migrate "$MIGDB" "notifications_umkm_id_nullable_$step.sql"; done
  echo "Migrasi notifications bersih:$got; tanpa kolom umkm_id -> dilewati"

  # Migrasi platform_revenue dua kali: nilai lama diganti, nilai baru tetap, jalan kedua tidak mengubah apa pun.
  psql_c -d "$MIGDB" -c "INSERT INTO platform_revenue (source_type, source_id, amount, service_fee_amount)
    VALUES ('order',1,100,5), ('ad',2,100,5), ('ORDER',3,100,5), ('ADVERTISEMENT',4,100,5)"
  want="ORDER:1 ADVERTISEMENT:2 ORDER:3 ADVERTISEMENT:4"
  for step in 1 2; do
    migrate "$MIGDB" platform_revenue_source_type.sql
    got="$(revenue_sources "$MIGDB")"
    [ "$got" = "$want" ] || { echo "Migrasi platform_revenue tidak bersih (jalan ke-$step): $got"; exit 1; }
  done
  echo "Migrasi platform_revenue bersih: $got"

  # Migrasi umkm_role dua kali: hanya CUSTOMER dengan profil APPROVED yang menjadi UMKM.
  psql_c -d "$MIGDB" <<'SQL'
INSERT INTO users (name, email, password, role, status) VALUES
  ('a', 'backfill_a@test.local', 'x', 'CUSTOMER', 'ACTIVE'),
  ('b', 'backfill_b@test.local', 'x', 'CUSTOMER', 'ACTIVE'),
  ('c', 'backfill_c@test.local', 'x', 'ADMIN', 'ACTIVE'),
  ('d', 'backfill_d@test.local', 'x', 'CUSTOMER', 'ACTIVE');
INSERT INTO umkm_profiles (user_id, nama_bisnis, jenis_bisnis, alamat_operasional, kontak_telepon,
    estimasi_volume_sampah, jam_operasional, verification_status)
  SELECT id, name, 'warteg', '-', '-', '-', '-', CASE name WHEN 'b' THEN 'PENDING' ELSE 'APPROVED' END
  FROM users WHERE name IN ('a', 'b', 'c') AND email LIKE 'backfill_%@test.local';
SQL
  want="a:UMKM b:CUSTOMER c:ADMIN d:CUSTOMER"
  for step in 1 2; do
    migrate "$MIGDB" umkm_role_backfill.sql >/dev/null # RETURNING mencetak id
    got="$(approval_roles "$MIGDB")"
    [ "$got" = "$want" ] || { echo "Migrasi umkm_role tidak bersih (jalan ke-$step): $got"; exit 1; }
  done
  echo "Migrasi umkm_role bersih: $got"
else
  echo "DB lokal savora tidak ada; tabel dibuat oleh AutoMigrate di tes."
fi

# Password lewat PGPASSWORD (dibaca pgx), bukan di URL, supaya tidak pernah tercetak.
PGPASSWORD="$(docker exec "$CONTAINER" printenv POSTGRES_PASSWORD)"
export PGPASSWORD

set +e
env -u DATABASE_URL -u DB_HOST -u DB_PORT -u DB_USER -u DB_PASSWORD -u DB_NAME -u DB_SSLMODE \
  -u RUN_LIVE_LLM_SMOKE -u DYNAMIC_PRICING \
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
