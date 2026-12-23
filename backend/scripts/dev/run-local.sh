#!/usr/bin/env bash
# Jalankan Savora lokal (backend + frontend) terhadap container Postgres savora-local-db.
#   scripts/dev/run-local.sh [--legacy|--shadow] [--seed] [--restore <file.dump>]
# --restore: drop+create DB lokal, pg_restore, migrasi F3a, lalu start seperti biasa (minta konfirmasi).
# Migrasi F7 lalu donation_columns (idempoten) dijalankan tiap start, sesudah F3a.
# Backend dijalankan dari folder sementara di luar repo, jadi backend/.env (Supabase) tidak pernah termuat.
# Kompatibel bash 3.2 (bawaan macOS).
set -euo pipefail

# Job `&` dari shell non-interaktif mewarisi SIGINT yang di-ignore dan bash tidak bisa men-trap-nya: pulihkan lalu exec ulang.
if [ -z "${SAVORA_INT_RESET:-}" ]; then
  if command -v perl >/dev/null 2>&1; then
    SAVORA_INT_RESET=1 exec perl -e '$SIG{INT}="DEFAULT"; exec @ARGV' "$BASH" "$0" "$@"
  fi
  echo "⚠️ perl tidak ada: SIGINT dari job background mungkin diabaikan; pakai kill -TERM." >&2
fi
unset SAVORA_INT_RESET  # jangan diwariskan ke backend/frontend

DB_CONTAINER=savora-local-db
DB_HOSTPORT=127.0.0.1:5433
DB_NAME=savora
BACK_PORT=3001
FRONT_PORT=3000
SECRET_FILE="$HOME/.savora-local/jwt_secret"
CALLBACK_FILE="$HOME/.savora-local/dev_callback_token"
SAVORA="$(cd "$(dirname "$0")/../../.." && pwd)"

mode=acmfr seed=0 restore=""
while [ $# -gt 0 ]; do
  case "$1" in
    --legacy) mode=legacy ;;
    --shadow) mode=shadow ;;
    --seed)   seed=1 ;;
    --restore) [ $# -ge 2 ] || { echo "--restore butuh path file .dump" >&2; exit 2; }; restore="$2"; shift ;;
    -h|--help) sed -n 2,5p "$0"; exit 0 ;;
    *) echo "opsi tidak dikenal: $1 (pakai --legacy, --shadow, --seed, --restore <file.dump>)" >&2; exit 2 ;;
  esac
  shift
done

die() { echo "❌ $*" >&2; exit 1; }

# 1. Docker + DB
docker info >/dev/null 2>&1 || die "Docker tidak jalan. Buka Docker Desktop dulu."
docker inspect "$DB_CONTAINER" >/dev/null 2>&1 || die "Container $DB_CONTAINER tidak ada (lihat docs/RUN_LOCAL.md)."
if [ "$(docker inspect -f '{{.State.Running}}' "$DB_CONTAINER")" != true ]; then
  echo "▶ Menyalakan $DB_CONTAINER…"; docker start "$DB_CONTAINER" >/dev/null
fi
for i in $(seq 1 30); do
  docker exec "$DB_CONTAINER" pg_isready -q -U postgres -d "$DB_NAME" && break
  [ "$i" = 30 ] && die "$DB_CONTAINER tidak siap setelah 30 detik."
  sleep 1
done

for p in $BACK_PORT $FRONT_PORT; do
  ! lsof -nP -iTCP:"$p" -sTCP:LISTEN >/dev/null 2>&1 || die "Port $p sudah dipakai. Hentikan prosesnya dulu."
done
[ -d "$SAVORA/frontend/node_modules" ] || die "frontend/node_modules belum ada. Jalankan: (cd frontend && npm install)"

# 2. Password DB dari env container, tidak pernah dicetak; di-URL-encode lewat stdin.
pw_enc="$(docker inspect -f '{{range .Config.Env}}{{println .}}{{end}}' "$DB_CONTAINER" \
  | sed -n 's/^POSTGRES_PASSWORD=//p' \
  | python3 -I -c 'import sys,urllib.parse; print(urllib.parse.quote(sys.stdin.read().rstrip("\n"), safe=""))')"
[ -n "$pw_enc" ] || die "POSTGRES_PASSWORD tidak ditemukan di env $DB_CONTAINER."
DATABASE_URL="postgres://postgres:${pw_enc}@${DB_HOSTPORT}/${DB_NAME}?sslmode=disable"
unset pw_enc

# Pengaman: hanya DB lokal.
db_host="${DATABASE_URL#*@}"; db_host="${db_host%%[:/]*}"
case "$db_host" in 127.0.0.1|localhost) ;; *) die "Host DATABASE_URL bukan lokal ($db_host). Batal." ;; esac

# JWT secret tetap, supaya login tidak hilang tiap restart.
if [ ! -s "$SECRET_FILE" ]; then
  mkdir -p "$(dirname "$SECRET_FILE")"; chmod 700 "$(dirname "$SECRET_FILE")"
  (umask 077; openssl rand -hex 32 > "$SECRET_FILE")
fi
chmod 600 "$SECRET_FILE"

# Token webhook untuk PAYMENT_MODE=dev: acak, tidak pernah dicetak (server listen di semua interface).
[ -s "$CALLBACK_FILE" ] || (umask 077; openssl rand -hex 24 > "$CALLBACK_FILE")
chmod 600 "$CALLBACK_FILE"

# Restore opsional. Dump ~/savora_dumps diambil SEBELUM migrasi F3a, jadi migrasinya wajib dijalankan sesudahnya.
if [ -n "$restore" ]; then
  [ -r "$restore" ] || die "File dump tidak bisa dibaca: $restore"
  docker port "$DB_CONTAINER" 5432/tcp | grep -qx "$DB_HOSTPORT" \
    || die "$DB_CONTAINER tidak terpetakan ke $DB_HOSTPORT. Batal."
  echo "⚠️  Database '$DB_NAME' di $DB_CONTAINER ($DB_HOSTPORT) akan DIHAPUS lalu diisi dari:"
  echo "    $restore"
  ans=""; read -r -p "Lanjut? [y/N] " ans || true
  case "$ans" in y|Y) ;; *) die "Restore dibatalkan." ;; esac

  rlog="$(dirname "$SECRET_FILE")/last_restore.log"
  docker exec "$DB_CONTAINER" dropdb -U postgres --if-exists "$DB_NAME"
  docker exec "$DB_CONTAINER" createdb -U postgres "$DB_NAME"
  echo "▶ pg_restore…"
  if ! docker exec -i "$DB_CONTAINER" pg_restore -U postgres -d "$DB_NAME" --no-owner --no-privileges <"$restore" 2>"$rlog"; then
    echo "⚠️  pg_restore: $(grep -c '^pg_restore: error' "$rlog") error (wajar untuk skema/ekstensi khusus Supabase). Detail: $rlog"
  fi
  for m in f3a_acmfr_schema_up.sql f3a_move_admin_products_up.sql; do
    echo "▶ Migrasi $m"
    docker exec -i "$DB_CONTAINER" psql -U postgres -d "$DB_NAME" -v ON_ERROR_STOP=1 -q -f - <"$SAVORA/backend/migrations/$m"
  done
  [ "$(docker exec "$DB_CONTAINER" psql -U postgres -d "$DB_NAME" -Atc \
      "select count(*) from information_schema.columns where table_schema='public' and table_name='products' and column_name='initial_stock'")" = 1 ] \
    || die "Kolom products.initial_stock tidak ada setelah migrasi."
  echo "✅ Restore + migrasi F3a selesai (products.initial_stock ada)."
fi

# Migrasi F7 tiap start (idempoten), selalu sesudah F3a: DB lokal lama belum tentu punya kolomnya.
echo "▶ Migrasi f7_dynamic_pricing_up.sql"
docker exec -i -e PGOPTIONS='-c client_min_messages=warning' "$DB_CONTAINER" \
  psql -U postgres -d "$DB_NAME" -v ON_ERROR_STOP=1 -q -f - <"$SAVORA/backend/migrations/f7_dynamic_pricing_up.sql"

# Migrasi donation_columns tiap start (idempoten), sesudah F7: donation_offers.title untuk accept/reject.
echo "▶ Migrasi donation_columns_up.sql"
docker exec -i -e PGOPTIONS='-c client_min_messages=warning' "$DB_CONTAINER" \
  psql -U postgres -d "$DB_NAME" -v ON_ERROR_STOP=1 -q -f - <"$SAVORA/backend/migrations/donation_columns_up.sql"

# Migrasi allergens tiap start (idempoten), sesudah donation_columns: products.allergens + CHECK.
echo "▶ Migrasi allergens_up.sql"
docker exec -i -e PGOPTIONS='-c client_min_messages=warning' "$DB_CONTAINER" \
  psql -U postgres -d "$DB_NAME" -v ON_ERROR_STOP=1 -q -f - <"$SAVORA/backend/migrations/allergens_up.sql"

# Migrasi notifications tiap start (idempoten): kolom lama umkm_id NOT NULL menolak semua notifikasi.
echo "▶ Migrasi notifications_umkm_id_nullable_up.sql"
docker exec -i -e PGOPTIONS='-c client_min_messages=warning' "$DB_CONTAINER" \
  psql -U postgres -d "$DB_NAME" -v ON_ERROR_STOP=1 -q -f - <"$SAVORA/backend/migrations/notifications_umkm_id_nullable_up.sql"

# Migrasi platform_revenue tiap start (idempoten): baris lama "order"/"ad" -> konstanta models.RevenueSource*.
echo "▶ Migrasi platform_revenue_source_type.sql"
docker exec -i -e PGOPTIONS='-c client_min_messages=warning' "$DB_CONTAINER" \
  psql -U postgres -d "$DB_NAME" -v ON_ERROR_STOP=1 -q -f - <"$SAVORA/backend/migrations/platform_revenue_source_type.sql"

# Perbaikan role tiap start (idempoten): akun CUSTOMER yang pendaftaran UMKM-nya sudah APPROVED -> role UMKM.
echo "▶ Migrasi umkm_role_backfill.sql"
docker exec -i -e PGOPTIONS='-c client_min_messages=warning' "$DB_CONTAINER" \
  psql -U postgres -d "$DB_NAME" -v ON_ERROR_STOP=1 -q -f - <"$SAVORA/backend/migrations/umkm_role_backfill.sql"

# 5. Seed opsional
if [ "$seed" = 1 ]; then
  echo "▶ Memasang data demo AC-MFR…"
  "$SAVORA/backend/scripts/dev/seed-local.sh"
fi

# 7. Ringkasan
llm="tidak aktif (LLM_API_KEY kosong; export di shell untuk mengaktifkan)"
[ -n "${LLM_API_KEY:-}" ] && llm="aktif (LLM_API_KEY dari shell)"
cat <<EOF

════════ Savora lokal ════════
 Frontend : http://localhost:$FRONT_PORT   (marketplace: /marketplace)
 Backend  : http://localhost:$BACK_PORT
 RANKER   : $mode   (override ?ranker=legacy|acmfr diizinkan)
 DB       : $DB_HOSTPORT/$DB_NAME   (container $DB_CONTAINER, AUTO_MIGRATE=false)
 Pembayaran: PAYMENT_MODE=dev (simulasi, tanpa Xendit). Tandai order lunas:
   curl -X POST localhost:$BACK_PORT/api/payments/xendit-webhook -H "x-callback-token: \$(cat $CALLBACK_FILE)" \\
     -H 'Content-Type: application/json' -d '{"id":"dev-<order_id>","status":"PAID"}'
 Tidak jalan lokal:
   - Upload gambar ke Supabase Storage (SUPABASE_* kosong)
   - LLM: $llm
EOF
[ "$seed" = 1 ] && echo " Seed demo terpasang. Batalkan dengan: backend/scripts/dev/seed-local.sh undo"
echo "══════════════════════════════ (Ctrl-C untuk berhenti)"
echo

# 3. Build ke folder sementara, jalankan dari sana.
TMP="$(mktemp -d "${TMPDIR:-/tmp}/savora-run.XXXXXX")"
BACK_PID="" FRONT_PID="" TAIL_PID=""
cleanup() {
  trap - EXIT
  # Terminal bisa sudah tertutup: echo yang gagal (atau sinyal susulan) tidak boleh memotong cleanup.
  trap '' HUP INT TERM PIPE
  set +e
  exec 2>/dev/null  # sembunyikan pesan "Terminated" dari job control
  echo; echo "▶ Menghentikan backend & frontend…"
  # Tiap job punya process group sendiri (set -m), jadi anak-cucu (next dev, worker) ikut berhenti.
  for pid in $FRONT_PID $BACK_PID $TAIL_PID; do kill -TERM -- "-$pid" 2>/dev/null || true; done
  for _ in 1 2 3 4 5 6 7 8 9 10; do
    alive=0; for pid in $FRONT_PID $BACK_PID $TAIL_PID; do kill -0 -- "-$pid" 2>/dev/null && alive=1; done
    [ "$alive" = 0 ] && break; sleep 0.5
  done
  for pid in $FRONT_PID $BACK_PID $TAIL_PID; do kill -KILL -- "-$pid" 2>/dev/null || true; done
  rm -rf "$TMP"
  echo "✅ Berhenti."
}
trap cleanup EXIT
trap 'exit 130' HUP INT TERM  # exit memicu cleanup lewat trap EXIT

echo "▶ Build backend…"
(cd "$SAVORA/backend" && go build -o "$TMP/savora-backend" .)

# Env dibersihkan di subshell (bukan via argv `env -i`, supaya password/secret tidak terlihat di `ps`):
# tidak ada DB_*, PG*, SUPABASE_*, dll. dari shell yang ikut.
set -m  # tiap job background dapat process group sendiri
(
  cd "$TMP"
  for v in $(compgen -e); do
    case "$v" in PATH|HOME|TZ|LLM_API_KEY|LLM_BASE_URL|LLM_MODEL|DYNAMIC_PRICING|HTTPS_PROXY) ;; *) unset "$v" 2>/dev/null || true ;; esac
  done
  export DATABASE_URL JWT_SECRET="$(cat "$SECRET_FILE")" TZ="${TZ:-Asia/Jakarta}" \
    DB_HOST= DB_PORT= DB_USER= DB_PASSWORD= DB_NAME= DB_SSLMODE= \
    AUTO_MIGRATE=false PORT=$BACK_PORT RANKER=$mode RANKER_ALLOW_OVERRIDE=true \
    FRONTEND_BASE_URL="http://localhost:$FRONT_PORT" \
    PAYMENT_MODE=dev XENDIT_CALLBACK_TOKEN="$(cat "$CALLBACK_FILE")"
  exec ./savora-backend
) >"$TMP/backend.log" 2>&1 &
BACK_PID=$!
set +m
unset DATABASE_URL

for i in $(seq 1 30); do
  curl -s -o /dev/null "http://127.0.0.1:$BACK_PORT/" && break
  kill -0 "$BACK_PID" 2>/dev/null || { cat "$TMP/backend.log"; die "Backend mati saat start."; }
  [ "$i" = 30 ] && { cat "$TMP/backend.log"; die "Backend tidak merespons setelah 30 detik."; }
  sleep 1
done
grep -q '.env file not found' "$TMP/backend.log" || { cat "$TMP/backend.log"; die "Log backend tidak menunjukkan .env dilewati. Batal."; }
grep -q 'PAYMENT_MODE=dev: pembayaran DISIMULASIKAN' "$TMP/backend.log" || { cat "$TMP/backend.log"; die "Log backend tidak menunjukkan PAYMENT_MODE=dev. Batal."; }
echo "✅ Backend siap di :$BACK_PORT (.env tidak termuat: \"$(grep -m1 '.env file not found' "$TMP/backend.log" | sed 's/^.*⚠️ //')\")"

set -m
(tail -n +1 -f "$TMP/backend.log" | sed -u 's/^/[backend] /') &
TAIL_PID=$!

# 4. Frontend
(cd "$SAVORA/frontend" && NEXT_PUBLIC_API_BASE_URL="http://localhost:$BACK_PORT" PORT=$FRONT_PORT exec npm run dev 2>&1 | sed -u 's/^/[frontend] /') &
FRONT_PID=$!
set +m

while kill -0 "$BACK_PID" 2>/dev/null && kill -0 "$FRONT_PID" 2>/dev/null; do sleep 1; done
echo "⚠️ Backend atau frontend berhenti sendiri."
