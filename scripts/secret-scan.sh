#!/usr/bin/env bash
# Pemindai rahasia (F-03) dengan Gitleaks. Butuh Docker dan Git 2.31 atau lebih baru.
#   scripts/secret-scan.sh           berkas di HEAD dan semua commit setelah tag v1.0-audit
#   scripts/secret-scan.sh --staged  perubahan yang akan di-commit
# Yang dibaca hanya isi Git, jadi .env dan berkas lain yang tidak ter-commit tidak ikut dipindai.
# Keluaran hanya memuat aturan, berkas, baris, dan commit, tanpa nilai rahasianya.
set -euo pipefail
cd "$(dirname "$0")/.."

IMAGE="ghcr.io/gitleaks/gitleaks:v8.30.1@sha256:c00b6bd0aeb3071cbcb79009cb16a60dd9e0a7c60e2be9ab65d25e6bc8abbb7f"
BASE="v1.0-audit"
LEAK=3 # kode keluar Gitleaks bila ada temuan; kode lain selain 0 berarti Gitleaks gagal

gagal() { echo "GAGAL: $*" >&2; exit 1; }

MODE="${1:-}"
case "$MODE" in "" | --staged) ;; *) gagal "Pemakaian: scripts/secret-scan.sh [--staged]" ;; esac

docker info >/dev/null 2>&1 || gagal "Docker tidak jalan. Nyalakan Docker, tunggu sampai siap, lalu ulangi."

docker image inspect "$IMAGE" >/dev/null 2>&1 || docker pull -q "$IMAGE" >/dev/null ||
  gagal "Image Gitleaks tidak bisa diunduh. Cek koneksi internet, lalu ulangi."

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
mkdir "$TMP/files"
cp .gitleaks.toml "$TMP/gitleaks.toml" || gagal "Berkas .gitleaks.toml tidak ada. Ambil lagi dengan: git checkout .gitleaks.toml"
cat >"$TMP/report.tmpl" <<'TMPL'
{{ range . }}  {{ .RuleID }}  {{ .File }}:{{ .StartLine }}{{ if .Commit }}  commit {{ .Commit }}{{ end }}
{{ end }}
TMPL

# Path di dalam folder .git utama, supaya git worktree dan index sementara milik `git commit -a` ikut terbaca.
COMMON="$(git rev-parse --path-format=absolute --git-common-dir)" || gagal "Folder ini bukan repo Git, atau Git lebih lama dari 2.31."
GITDIR="$(git rev-parse --absolute-git-dir)"
INDEX="$(git rev-parse --path-format=absolute --git-path index)"
case "$INDEX" in "$COMMON"/*) ;; *) gagal "GIT_INDEX_FILE menunjuk ke luar folder .git. Kosongkan dulu dengan: unset GIT_INDEX_FILE" ;; esac

found=0
scan() {
  local code=0
  docker run --rm --pull never --network none --read-only --cap-drop ALL --security-opt no-new-privileges \
    --user "$(id -u):$(id -g)" -v "$COMMON:/git:ro" -v "$TMP:/scan:ro" -w /scan/files \
    -e GIT_DIR="/git${GITDIR#"$COMMON"}" -e GIT_INDEX_FILE="/git${INDEX#"$COMMON"}" \
    "$IMAGE" "$@" --config /scan/gitleaks.toml --redact --ignore-gitleaks-allow --no-banner --no-color --log-level error \
    --exit-code "$LEAK" --report-format template --report-template /scan/report.tmpl --report-path - 2>"$TMP/err" || code=$?
  # Gitleaks tetap keluar dengan kode 0 bila git di dalamnya gagal, jadi pesan error apa pun dihitung gagal.
  if [ -s "$TMP/err" ] || { [ "$code" -ne 0 ] && [ "$code" -ne "$LEAK" ]; }; then
    cat "$TMP/err" >&2
    gagal "Gitleaks gagal dijalankan (kode $code). Cek pesan di atas dan isi .gitleaks.toml."
  fi
  [ "$code" -eq 0 ] || found=1
}

if [ "$MODE" = --staged ]; then
  echo "Memindai perubahan yang akan di-commit..."
  scan git --pre-commit --staged .
else
  git rev-parse -q --verify "refs/tags/$BASE^{commit}" >/dev/null ||
    gagal "Tag $BASE tidak ada, jadi batas riwayat tidak diketahui. Ambil dengan: git fetch origin tag $BASE"
  git archive HEAD | tar -x -C "$TMP/files" || gagal "Berkas di HEAD tidak bisa disalin. Cek pesan di atas."
  echo "Memindai berkas di HEAD..."
  scan dir .
  echo "Memindai $(git rev-list --count "refs/tags/$BASE..HEAD") commit setelah $BASE..."
  # -m: isi commit merge ikut dibaca; tanpa itu git log melewatinya.
  scan git --log-opts "-m refs/tags/$BASE..HEAD" .
fi

if [ "$found" -ne 0 ]; then
  cat >&2 <<'MSG'
GAGAL: ada yang terlihat seperti rahasia di daftar di atas.
  1. Kalau rahasia sungguhan, cabut atau ganti dulu di layanan asalnya. Menghapus barisnya saja tidak cukup.
  2. Pindahkan nilainya ke .env, lalu hapus dari kode sebelum commit.
  3. Kalau nilainya palsu, kecualikan nilai dan berkas itu saja di .gitleaks.toml, beserta alasannya.
MSG
  exit 1
fi
echo "Tidak ada rahasia yang ditemukan."
