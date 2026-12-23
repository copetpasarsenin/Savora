#!/usr/bin/env bash
# Pasang / batalkan data demo AC-MFR di container Postgres lokal savora-local-db.
#   scripts/dev/seed-local.sh        pasang
#   scripts/dev/seed-local.sh undo   batalkan
# Nama container sengaja tidak bisa diganti, dan SQL-nya menolak jalan tanpa savora.dev_seed.
set -euo pipefail
cd "$(dirname "$0")"

case "${1:-}" in
  "")   file=seed_acmfr_demo.sql ;;
  undo) file=seed_acmfr_demo_undo.sql ;;
  *)    echo "pakai: $0 [undo]" >&2; exit 2 ;;
esac

docker exec -i savora-local-db psql -U postgres -d savora -v ON_ERROR_STOP=1 \
  -c "SET savora.dev_seed='local'" -f - < "$file"
echo "Selesai: $file"
