#!/usr/bin/env bash
# Tes scripts/secret-scan.sh dan hook pre-commit di repo sementara. Butuh Docker.
# Rahasia palsu dibuat saat tes berjalan, supaya berkas ini tidak ditolak pemindai atau GitHub.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"

# Variabel git dari luar (misalnya dari hook) tidak boleh mengarahkan perintah di bawah ke repo asli.
unset $(git rev-parse --local-env-vars)
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
export GIT_AUTHOR_NAME=Tes GIT_AUTHOR_EMAIL=tes@test.com GIT_COMMITTER_NAME=Tes GIT_COMMITTER_EMAIL=tes@test.com

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
SECRET="ghp_$(openssl rand -hex 18)"
PW="kopisusu$(openssl rand -hex 2)" # password yang mudah dibaca, tidak dikenali aturan bawaan Gitleaks
ACAK="$(openssl rand -hex 24)"
failed=0

# repo_baru membuat repo bersih bertag v1.0-audit, dengan .env berisi rahasia yang tidak ter-commit, lalu masuk ke sana.
repo_baru() {
  local dir
  dir="$(mktemp -d "$TMP/repo XXXXXX")"
  cd "$dir"
  git init -q -b utama
  mkdir -p scripts
  cp -R "$ROOT/scripts/secret-scan.sh" "$ROOT/scripts/hooks" scripts/
  cp "$ROOT/.gitleaks.toml" .
  echo ".env" >.gitignore
  echo "TOKEN=$SECRET" >.env
  echo "halo" >a.txt
  git add .
  git commit -q -m awal
  git tag v1.0-audit
}

simpan() { git add -A && git commit -q -m "$1"; }

bocor() { grep -qF -e "${SECRET#ghp_}" -e "$PW" -e "$ACAK" <<<"$1"; }
samarkan() { sed "s/${SECRET#ghp_}/[disamarkan]/g; s/$PW/[disamarkan]/g; s/$ACAK/[disamarkan]/g; s/^/       /"; }

# periksa <nama> <lolos|gagal> <teks yang harus ada di keluaran> <perintah...>
periksa() {
  local name="$1" want="$2" text="$3" out code=0 got=lolos
  shift 3
  out="$("$@" 2>&1)" || code=$?
  [ "$code" -eq 0 ] || got=gagal
  if [ "$got" != "$want" ]; then
    echo "GAGAL  $name: hasil $got (kode $code), seharusnya $want"
  elif ! grep -qF -- "$text" <<<"$out"; then
    echo "GAGAL  $name: keluaran tidak memuat \"$text\""
  elif bocor "$out"; then
    echo "GAGAL  $name: nilai rahasia muncul di keluaran"
    failed=1
    return
  else
    echo "ok     $name"
    return
  fi
  failed=1
  samarkan <<<"$out"
}

repo_baru
periksa "repo bersih lolos, .env yang tidak ter-commit tidak dipindai" lolos "Tidak ada rahasia" scripts/secret-scan.sh
periksa "staged kosong lolos" lolos "Tidak ada rahasia" scripts/secret-scan.sh --staged
periksa "opsi tidak dikenal" gagal "Pemakaian" scripts/secret-scan.sh --lain

repo_baru
echo "token = $SECRET" >>a.txt
simpan "tambah"
git tag -f v1.0-audit >/dev/null # hanya pemindaian berkas yang bisa menemukannya
periksa "rahasia di berkas ter-commit ditolak" gagal "a.txt:2" scripts/secret-scan.sh

repo_baru
echo "token = $SECRET" >b.txt
simpan "tambah"
git rm -q b.txt
simpan "hapus"
periksa "rahasia yang ditambah lalu dihapus tetap ditemukan" gagal "b.txt:1" scripts/secret-scan.sh
git tag -f v1.0-audit >/dev/null
periksa "riwayat sebelum tag tidak dipindai" lolos "Tidak ada rahasia" scripts/secret-scan.sh

repo_baru
git checkout -q -b cabang
echo "cabang" >c.txt
simpan "cabang"
git checkout -q utama
git merge -q --no-ff --no-commit cabang >/dev/null 2>&1
echo "token = $SECRET" >d.txt
simpan "merge"
git rm -q d.txt
simpan "hapus"
periksa "rahasia yang masuk lewat commit merge ditemukan" gagal "d.txt:1" scripts/secret-scan.sh

repo_baru
echo "token = $SECRET" >>a.txt
periksa "perubahan yang belum di-stage tidak dipindai" lolos "Tidak ada rahasia" scripts/secret-scan.sh --staged
git config core.hooksPath scripts/hooks
periksa "hook menolak git commit -a" gagal "a.txt:2" git commit -a -m tambah
git add a.txt
periksa "rahasia di perubahan staged ditolak" gagal "a.txt:2" scripts/secret-scan.sh --staged
periksa "hook menolak git commit" gagal "a.txt:2" git commit -m tambah
echo "halo lagi" >a.txt
git add a.txt
periksa "hook meloloskan commit bersih" lolos "Tidak ada rahasia" git commit -m bersih

# bentuk <nama> <aturan|lolos> <berkas> <isi> menaruh satu kasus di repo. Dengan nama aturan, setiap baris isi harus
# ditandai aturan itu; dengan "lolos", tidak satu baris pun boleh ditandai aturan apa pun.
kasus=()
bentuk() {
  local file="kasus/${#kasus[@]}/$3"
  mkdir -p "$(dirname "$file")"
  printf '%s\n' "$4" >"$file"
  kasus+=("$1|$2|$file")
}

# periksa_bentuk <mode> <perintah...> memindai sekali, lalu mencocokkan hasilnya dengan setiap kasus.
periksa_bentuk() {
  local mode="$1" out code=0 item name rule file i salah
  shift
  out="$("$@" 2>&1)" || code=$?
  if ! grep -qF -e "ada yang terlihat seperti rahasia" -e "Tidak ada rahasia" <<<"$out"; then
    echo "GAGAL  [$mode] pemindaian tidak selesai (kode $code)"
    samarkan <<<"$out"
    failed=1
    return
  fi
  if bocor "$out"; then
    echo "GAGAL  [$mode] nilai rahasia muncul di keluaran"
    failed=1
  fi
  for item in "${kasus[@]}"; do
    IFS='|' read -r name rule file <<<"$item"
    salah=""
    if [ "$rule" = lolos ]; then
      salah="$(grep -F "  $file:" <<<"$out" | sed 's/  commit .*//' | sort -u | tr '\n' ' ')" || true
    else
      for ((i = 1; i <= $(wc -l <"$file"); i++)); do
        grep -qE "^  $rule  $file:$i( |\$)" <<<"$out" || salah="$salah baris $i tidak ditandai;"
      done
    fi
    if [ -z "$salah" ]; then
      echo "ok     [$mode] $name"
    else
      echo "GAGAL  [$mode] $name:$salah"
      failed=1
    fi
  done
}

repo_baru
KEYS=(DB_PASSWORD PGPASSWORD JWT_SECRET XENDIT_SECRET_KEY XENDIT_CALLBACK_TOKEN SUPABASE_SERVICE_ROLE_KEY FIGMA_TOKEN)
DB="db.contoh.com"

bentuk "URL database di .env" savora-database-url .env "DATABASE_URL=postgres://savora:$PW@$DB:5432/savora
DATABASE_URL=\"postgresql://postgres.abc:$PW@$DB:6543/postgres?sslmode=require\"
DATABASE_URL=postgresql+psycopg2://savora:$PW@10.0.0.5/savora
DATABASE_URL=postgres://savora:$PW@\${DB_HOST}:5432/savora"
bentuk "URL database di skrip, YAML, dan dokumen" savora-database-url catatan.md "psql 'postgres://savora:$PW@$DB/savora'
  DATABASE_URL: postgres://savora:$PW@$DB/savora
Sambungkan ke \`postgres://savora:$PW@$DB/savora\` dulu."
bentuk "URL database yang hanya terlihat lokal" savora-database-url .env "A=postgres://savora:$PW@localhost:5432,$DB:5432/savora
A=postgres://savora:$PW@localhost/savora?host=$DB
A=postgres://savora:$PW@localhost/savora?sslmode=disable&host=$DB
A=postgres://savora:$PW@127.0.0.1.nip.io/savora
A=postgres://savora:$PW@localhost/savora,postgres://savora:$PW@$DB/savora
A=postgres://savora:\${DB_PASSWORD:-$PW}@$DB/savora"
bentuk "DSN password=..." savora-database-dsn koneksi.sh "DSN=\"host=$DB user=savora password=$PW dbname=savora\"
DSN=\"password=$PW host=$DB\"
DSN=\"user=savora password='$PW' host=$DB port=5432 sslmode=require\"
DSN=\"user=savora password=$PW dbname=savora\"
DSN=\"host=localhost,$DB user=savora password=$PW\""

bentuk "nilai langsung di .env" savora-env-value .env "$(printf "%s=$PW\n" "${KEYS[@]}")"
bentuk "nilai langsung di YAML" savora-env-value compose.yml "$(printf "  %s: $PW\n" "${KEYS[@]}")"
bentuk "nilai langsung di skrip" savora-env-value jalan.sh "$(printf "export %s=\"$PW\"\n" "${KEYS[@]}")"
bentuk "nilai langsung di dokumen" savora-env-value panduan.md "$(printf "Isi \`%s=$PW\` lalu jalankan.\n" "${KEYS[@]}")"
bentuk "nilai langsung, penulisan lain" savora-env-value lain.txt "DB_PASSWORD= $PW
DB_PASSWORD = $PW
DB_PASSWORD='$PW'
- DB_PASSWORD=$PW
DB_PASSWORD: \"$PW\" # komentar
\"DB_PASSWORD\": \"$PW\",
DB_PASSWORD=\"\${DB_PASSWORD:-$PW}\"
TEST_DB_PASSWORD=$PW ./jalan.sh
DB_PASSWORD=\$DB_PASSWORD$PW
curl -d \"{\\\"DB_PASSWORD\\\":\\\"$PW\\\"}\""
bentuk "placeholder .env.example di berkas lain" savora-env-value .env "$(grep -E '^(JWT_SECRET|XENDIT_[A-Z_]+)=' "$ROOT/backend/.env.example")"
bentuk "kunci Xendit" savora-xendit-key kunci.js "const a = 'xnd_development_$ACAK'
const b = 'xnd_production_$ACAK'
const c = 'xnd_public_development_$ACAK'
const d = 'xnd_$ACAK'
const e = 'xnd_development_Ab1+/${ACAK:0:12}/+x=='"

bentuk "rujukan variabel di URL dan DSN" lolos .env "A=postgres://savora:\$DB_PASSWORD@$DB/savora
A=postgres://savora:\${DB_PASSWORD}@$DB/savora
A=postgres://savora:\${DB_PASSWORD:-}@$DB/savora
A=postgres://savora:%s@$DB/savora
A=postgres://savora@$DB/savora
A=postgres://savora:@$DB/savora
A=\"host=$DB user=savora password=\$DB_PASSWORD dbname=savora\"
A=\"host=$DB user=savora password=\${DB_PASSWORD} dbname=savora\"
A=\"host=%s user=%s password=%s dbname=%s\"
A=\"host=$DB user= password= dbname=savora\"
A=\"postgres://savora:\\\$DB_PASSWORD@$DB/savora\"
A=\"postgres://savora:\\\${DB_PASSWORD}@$DB/savora\"
A=\"DSN=\\\"host=$DB user=savora password=\$DB_PASSWORD\\\"\""
bentuk "rujukan variabel" lolos jalan.sh "$(printf '%s=$DB_PASSWORD\n' "${KEYS[@]}")
$(printf '%s: ${DB_PASSWORD}\n' "${KEYS[@]}")
DB_PASSWORD=\"\$DB_PASSWORD\"
DB_PASSWORD=\"\$(cat \"\$BERKAS\")\"
DB_PASSWORD=\$(cat rahasia)
DB_PASSWORD=\${DB_PASSWORD:?wajib diisi}
DB_PASSWORD=\${DB_PASSWORD:-}
DB_PASSWORD=\${DB_PASSWORD:-\$LAIN}
DB_PASSWORD: \${{ secrets.DB_PASSWORD }}
const JWT_SECRET = process.env.JWT_SECRET;
echo \"{\\\"DB_PASSWORD\\\":\\\"\$DB_PASSWORD\\\"}\"
unset DB_PASSWORD JWT_SECRET"
bentuk "nilai kosong" lolos .env "$(printf '%s=\n' "${KEYS[@]}")
$(printf '%s: ""\n' "${KEYS[@]}")
DB_PASSWORD=''
DB_PASSWORD:
DB_PASSWORD=  # isi sendiri
DB_PASSWORD= DB_NAME= ./jalan.sh
curl -d \"{\\\"DB_PASSWORD\\\":\\\"\\\"}\"
\`JWT_SECRET\`: kunci untuk menandatangani token."
bentuk "host lokal" lolos .env "A=postgres://savora:$PW@localhost:5432/savora?sslmode=disable
A=postgresql://savora:$PW@127.0.0.1/savora?sslmode=disable&TimeZone=UTC
A=postgres://savora:$PW@[::1]:5432/savora
A=postgres://savora:$PW@localhost
A=\"host=localhost user=savora password=$PW dbname=savora\"
A=\"user=savora password=$PW host=127.0.0.1\"
A=\"host=::1 password=$PW\""
# Berkas contoh asli di path aslinya, karena pengecualian placeholder hanya berlaku di sana.
mkdir backend frontend
cp "$ROOT/backend/.env.example" backend/
cp "$ROOT/frontend/.env.example" frontend/
kasus+=("placeholder di backend/.env.example|lolos|backend/.env.example" "placeholder di frontend/.env.example|lolos|frontend/.env.example")

git add -f kasus backend frontend
periksa_bentuk staged scripts/secret-scan.sh --staged
git commit -q -m "bentuk"
periksa_bentuk biasa scripts/secret-scan.sh

repo_baru
echo "rusak" >e.txt
simpan "tambah"
blob="$(git rev-parse HEAD:e.txt)"
git rm -q e.txt
simpan "hapus"
rm -f ".git/objects/${blob:0:2}/${blob:2}"
periksa "riwayat yang tidak terbaca tidak dianggap bersih" gagal "Gitleaks gagal dijalankan" scripts/secret-scan.sh

repo_baru
periksa "Docker tidak jalan" gagal "Docker" env DOCKER_HOST="unix://$TMP/tidak-ada.sock" scripts/secret-scan.sh
echo "[[rules]" >.gitleaks.toml
periksa "Gitleaks gagal dijalankan" gagal "Gitleaks gagal dijalankan" scripts/secret-scan.sh
git checkout -q .gitleaks.toml
git tag -d v1.0-audit >/dev/null
periksa "tag v1.0-audit tidak ada" gagal "git fetch origin tag v1.0-audit" scripts/secret-scan.sh

[ "$failed" -eq 0 ] || { echo "Tes pemindai gagal."; exit 1; }
echo "Semua tes pemindai lolos."
