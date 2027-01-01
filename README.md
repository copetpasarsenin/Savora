# SavePlate — Food Rescue Marketplace untuk UMKM

SavePlate adalah aplikasi web food rescue marketplace yang mempertemukan UMKM kuliner dengan konsumen untuk memanfaatkan makanan surplus yang masih layak konsumsi dengan harga terjangkau melalui mekanisme self-pickup.

Proyek ini dikembangkan untuk Mata Kuliah Proyek 3 Program Studi D4 Teknik Informatika, Universitas Logistik & Bisnis Internasional (ULBI) Bandung:
- Richard Firmansyah (714240047)
- Wa Ode Nur Alia (714240035)

## Fitur Utama

- Marketplace makanan surplus dengan pencarian, filter kategori/harga/lokasi, dan keranjang belanja.
- Indikator kelayakan berbasis aturan: Food Trust Index dan Food Score Decay (`gamma = 0.65`) disertai disclaimer non-laboratorium.
- Rekomendasi diskon dinamis berbasis aturan dengan guardrail `min_price`.
- Checkout cashless menggunakan **Xendit Invoice Sandbox** (`XENDIT_SANDBOX`, durasi pembayaran 15 menit, service fee 5%, verifikasi callback `x-callback-token` secara constant-time, dan audit `payment_logs`).
- Penerbitan dan validasi `pickup_code` oleh UMKM serta penanganan `EXPIRED` / `NO_SHOW` via scheduler.
- Ulasan pelanggan pasca-transaksi selesai dengan klasifikasi keyword (`AMAN`, `WARNING`, `GAWAT`) dan moderasi Admin.
- Modul perluasan: Dashboard Admin, Verifikasi UMKM & Mitra, Help Center, Waste Log, Iklan, dan Analitik UMKM.

## Teknologi

| Komponen | Teknologi |
|---|---|
| Frontend | Next.js 16, React 19, JavaScript, Tailwind CSS 4, Recharts, Lucide React |
| Backend | Go 1.26.2, Fiber v2.52.14, JWT v5.2.1, bcrypt |
| ORM & Database | GORM v1.31.2, PostgreSQL |
| Payment Gateway | Xendit Invoice API v2 (Sandbox) |
| Pengujian | Node Test Runner (`node --test`), Go Test (`go test`), Playwright E2E |

## Struktur Proyek

```text
SavePlate/
├── backend/                  # REST API Go + Fiber + GORM
├── frontend/                 # Aplikasi web Next.js 16 + React 19
├── tests/                    # Skenario E2E Playwright & dokumentasi cakupan uji
├── docs/
│   └── SavePlate_PRD_v3.9.md # Product Requirements Document (isi v3.10, sumber kebenaran)
├── CLAUDE.md                 # Panduan arsitektur & aturan bisnis teknis
└── playwright.config.js
```

## Instalasi

Prasyarat: Git, Docker, Go 1.26.2 atau lebih baru, dan Node.js 20.9 atau lebih baru. Perintah di bawah ditulis untuk bash/zsh; di Windows gunakan Git Bash atau WSL.

```bash
git clone -b ksi-lkm06 https://github.com/copetpasarsenin/Savora.git
cd Savora
cp -n backend/.env.example backend/.env
cp -n frontend/.env.example frontend/.env.local
(cd frontend && npm install)
```

Nilai bawaan di kedua berkas `.env` sudah cocok dengan langkah di bawah dan hanya untuk pengembangan lokal. Penjelasan tiap variabel ada di `backend/.env.example`.

## Menyiapkan Database

Semua perintah dijalankan dari root repo.

### 1. Membuat PostgreSQL lokal

```bash
docker run -d --name savora-db -e POSTGRES_PASSWORD=savora_lokal -e POSTGRES_DB=savora -p 127.0.0.1:5434:5432 postgres:17
until docker exec savora-db pg_isready -q -h 127.0.0.1 -U postgres -d savora; do sleep 1; done
```

### 2. Membuat skema

`scripts/check-schema.sql` membuat schema `public` sendiri, jadi schema bawaan yang masih kosong dihapus lebih dulu. Tidak ada ekstensi PostgreSQL yang perlu dipasang.

```bash
docker exec savora-db psql -U postgres -d savora -c 'DROP SCHEMA public CASCADE'
docker exec -i savora-db psql -U postgres -d savora -q -v ON_ERROR_STOP=1 < scripts/check-schema.sql
```

`AUTO_MIGRATE=true` bukan pengganti langkah ini karena tidak membuat tabel `audit_logs`, `app_settings`, `order_items`, dan `platform_revenues`.

### 3. Mengisi data dummy

> **Peringatan:** seeder mengosongkan semua tabel di database yang ditunjuk `DATABASE_URL` pada `backend/.env`. Pakai hanya untuk database lokal yang isinya boleh hilang. Seeder menolak database yang bukan lokal.

```bash
(cd backend && go run cmd/seed/main.go)
```

Seeder membuat akun dummy, 4 produk, dan 6 iklan. Produk dummy kedaluwarsa 2 sampai 6 jam setelah dibuat; jalankan seeder lagi bila marketplace sudah kosong.

## Menjalankan Secara Lokal

Jalankan backend dan frontend di dua terminal terpisah, dari root repo.

### 1. Backend (`:3001`)

```bash
cd backend
go run main.go
```

### 2. Frontend (`:3000`)

```bash
cd frontend
npm run dev
```

Buka <http://localhost:3000/marketplace>, lalu masuk dengan salah satu [akun dummy](#akun-dummy).

### Batasan di lokal

- Pembayaran disimulasikan (`PAYMENT_MODE=dev`), tanpa panggilan ke Xendit. Untuk menandai pesanan lunas, ganti `1` pada `dev-1` dengan ID pesanan:

  ```bash
  curl -X POST http://localhost:3001/api/payments/xendit-webhook \
    -H 'x-callback-token: your-xendit-callback-token-here' \
    -H 'Content-Type: application/json' \
    -d '{"id":"dev-1","status":"PAID"}'
  ```

- Upload gambar butuh kredensial Supabase Storage (`SUPABASE_*`).
- Fitur LLM butuh `LLM_API_KEY` yang valid.

### Pilihan untuk anggota kelompok

Anggota yang sudah punya container `savora-local-db` berisi data lokal bisa menjalankan backend dan frontend sekaligus dengan `backend/scripts/dev/run-local.sh`. Lihat `docs/RUN_LOCAL.md`.

## Akun Dummy

Akun berikut dibuat oleh seeder dan hanya berlaku di database lokal.

| Role | Email | Password |
|---|---|---|
| Admin | `admin@savora.com` | `admin123` |
| Customer | `customer@savora.com` | `customer123` |
| UMKM | `umkm@savora.com` | `umkm123` |
| Mitra Donasi | `mitra@savora.com` | `mitra123` |

## Pengujian

```bash
# Semua pengecekan sekaligus (lint, tes, build), sama dengan CI. Butuh Docker.
scripts/check.sh

# Dari root repo. Unit test frontend
(cd frontend && npm test)

# Build & test backend (DB scratch lokal di Docker, tidak menyentuh produksi)
(cd backend && go build ./...) && backend/scripts/test-local.sh

# End-to-End Playwright (membutuhkan backend & frontend aktif + data uji)
npx playwright test
```

## Pemindai Rahasia

Gitleaks mencari token, kunci API, dan nilai acak yang ikut ter-commit. Aturan tambahan di `.gitleaks.toml` mencari:

- password di URL dan DSN PostgreSQL, kecuali untuk host `localhost`, `127.0.0.1`, dan `::1`
- nilai yang diisikan langsung ke `DB_PASSWORD`, `PGPASSWORD`, `JWT_SECRET`, `XENDIT_SECRET_KEY`, `XENDIT_CALLBACK_TOKEN`, `SUPABASE_SERVICE_ROLE_KEY`, dan `FIGMA_TOKEN`
- kunci Xendit berawalan `xnd_`

Password yang mudah dibaca di variabel lain dan nilai cadangan di kode, misalnya `process.env.JWT_SECRET || "..."`, bisa tidak terdeteksi, jadi tetap periksa diff sebelum commit. Butuh Docker. Berkas `.env` yang tidak ter-commit tidak dibaca.

Aktifkan hook sekali di setiap komputer, supaya commit yang berisi rahasia langsung ditolak:

```bash
git config core.hooksPath scripts/hooks
```

Menjalankan pemindai secara manual:

```bash
# Berkas di commit terakhir dan semua commit setelah tag v1.0-audit, sama dengan workflow di GitHub
scripts/secret-scan.sh

# Perubahan yang akan di-commit, sama dengan hook
scripts/secret-scan.sh --staged

# Tes pemindainya sendiri
scripts/secret-scan-test.sh
```

Kalau ada temuan:

1. Cabut atau ganti rahasianya dulu di layanan asalnya. Menghapus barisnya saja tidak cukup, karena nilainya tetap ada di riwayat Git dan mungkin sudah disalin orang.
2. Pindahkan nilai baru ke `.env`, lalu hapus nilai lama dari kode.
3. Kalau nilainya palsu, kecualikan nilai dan berkas itu saja di `.gitleaks.toml`, beserta alasannya.

## Dokumentasi Terkait

- PRD v3.10: `docs/SavePlate_PRD_v3.9.md` dan `frontend/docs/PRD.md`
- Spesifikasi Admin: `docs/admin-dashboard-spec.md`, `docs/admin-endpoints.md`
- Panduan Pengujian E2E: `tests/README-PLAYWRIGHT.md`, `tests/TEST-COVERAGE-SUMMARY.md`
