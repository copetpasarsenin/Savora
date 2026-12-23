# Menjalankan Savora secara lokal

Demo berjalan di laptop terhadap container Postgres `savora-local-db` (`127.0.0.1:5433`, database `savora`).
Belum ada deploy.

> **Catatan:** sejak 2026-12-13 `backend/.env` khusus lokal: `DATABASE_URL` ke `savora-local-db`
> (`127.0.0.1:5433/savora`). Nilai produksi (Supabase) dipindah ke `~/.config/savora/prod.env` (di luar repo,
> chmod 600) dan hanya dipakai runbook rilis. Backend tetap menolak start bila DB-nya bukan lokal, lihat
> [APP_ENV](#app_env-pengaman-db-produksi). `playwright.config.js` juga mengecek `DATABASE_URL` lokal sebelum
> menyalakan server. Untuk demo tetap pakai `run-local.sh` (PAYMENT_MODE=dev, JWT tetap).

## APP_ENV (pengaman DB produksi)

Backend (`main.go`, juga `services.InitDB`) memeriksa host DB **sebelum** konek dan sebelum cron/scheduler
jalan. Host selain `localhost`/`127.0.0.1`/`::1` (termasuk host fallback dan `?host=`) membuat backend berhenti
dengan `log.Fatal`, kecuali `APP_ENV=production` (persis, huruf kecil) diset.

- `APP_ENV` hanya dibaca dari **environment proses**, diambil sebelum `.env` dimuat. `APP_ENV` di file `.env`
  diabaikan (muncul peringatan `APP_ENV=... dari .env DIABAIKAN`). Jadi `go run .` dengan `.env` produksi selalu
  ditolak, walau `.env` itu berisi `APP_ENV=production`.
- Produksi (Railway): set `APP_ENV=production` sebagai variabel environment layanan, bukan lewat file `.env`.
- `run-local.sh` dan `test-local.sh` tidak perlu `APP_ENV` (DB lokal; `run-local.sh` juga membuang `APP_ENV`
  dari shell).
- `PAYMENT_MODE=dev` + DB non-lokal tetap fatal walau `APP_ENV=production`.
- Perintah lain:
  - `cmd/seed` (TRUNCATE semua tabel): **hanya DB lokal**, `APP_ENV` tidak berlaku.
  - `cmd/seed_presentation`: DB non-lokal hanya bila `APP_ENV=production` **dan** `ALLOW_PROD_SEED=yes`,
    keduanya dari environment proses.
  - `cmd/repair-status`: DB non-lokal hanya bila `APP_ENV=production` dari environment proses.
  - `backend/seeder` adalah binary Linux lama yang ter-commit, tanpa pengaman ini: jangan dijalankan.

## Prasyarat

- Docker Desktop jalan, container `savora-local-db` sudah ada (berisi hasil restore, lihat di bawah).
- Go, Node.js, dan `frontend/node_modules` (`cd frontend && npm install` sekali).
- Port 3000 dan 3001 bebas.

## Perintah

Dari folder `Savora/`:

```bash
backend/scripts/dev/run-local.sh
```

Skrip ini:

1. menyalakan `savora-local-db` kalau mati dan menunggu sampai siap;
2. mengambil password DB dari env container (tidak dicetak);
3. build backend ke folder sementara dan menjalankannya **dari folder itu**, jadi `backend/.env` tidak termuat (log menampilkan `.env file not found`; kalau baris itu tidak muncul, skrip batal). Env yang dipakai: `DATABASE_URL` ke `127.0.0.1:5433/savora`, semua `DB_*` kosong, `AUTO_MIGRATE=false`, `PORT=3001`, `RANKER_ALLOW_OVERRIDE=true`, `JWT_SECRET` dari `~/.savora-local/jwt_secret` (dibuat sekali, chmod 600, jadi login tetap berlaku setelah restart), `PAYMENT_MODE=dev` dan `XENDIT_CALLBACK_TOKEN` dari `~/.savora-local/dev_callback_token` (lihat [Pembayaran (mode dev)](#pembayaran-mode-dev)). Skrip menolak jalan kalau host DB bukan `127.0.0.1` atau `localhost`;
4. menjalankan frontend (`npm run dev`) dengan `NEXT_PUBLIC_API_BASE_URL=http://localhost:3001`.

Buka <http://localhost:3000/marketplace>. **Ctrl-C** menghentikan backend dan frontend sekaligus.

## Opsi

| Opsi | Efek |
|---|---|
| (tanpa opsi) | `RANKER=acmfr` |
| `--legacy` | `RANKER=legacy` |
| `--shadow` | `RANKER=shadow` (respons legacy, AC-MFR hanya dicatat di log) |
| `--seed` | pasang data demo AC-MFR (`seed-local.sh`) sebelum start |
| `--restore <file.dump>` | minta konfirmasi y/N, lalu drop+create DB `savora` lokal, `pg_restore`, kedua migrasi F3a, cek kolom `products.initial_stock`, lalu start seperti biasa |

Setiap start, `run-local.sh` juga menjalankan `f7_dynamic_pricing_up.sql` (idempoten, sesudah F3a): kolom
`products.dynamic_pricing_enabled` dan snapshot harga di `orders`. Harga dinamis aktif secara default; matikan
dengan `DYNAMIC_PRICING=off scripts/dev/run-local.sh` (variabel ini diteruskan ke backend).

Migrasi lain yang ikut dijalankan tiap start: `donation_columns_up.sql`, `allergens_up.sql`,
`notifications_umkm_id_nullable_up.sql`, `platform_revenue_source_type.sql`, dan `umkm_role_backfill.sql`. Migrasi notifikasi melepas `NOT NULL`
pada kolom lama `notifications.umkm_id`; tanpa itu setiap notifikasi in-app ditolak database. Migrasi
`platform_revenue` mengganti `source_type` lama `order` dan `ad` menjadi `ORDER` dan `ADVERTISEMENT`; tanpa itu
pendapatan pesanan lama tidak masuk ke kartu "Dari Orders". Migrasi `umkm_role_backfill` mengubah role akun CUSTOMER yang
pendaftaran UMKM-nya sudah disetujui menjadi UMKM. Dua migrasi terakhir ini tidak punya pasangan down.

Karena override diizinkan, satu request bisa memaksa ranker dengan `?ranker=legacy` atau `?ranker=acmfr`.
Contoh:

```bash
curl 'http://localhost:3001/api/products/recommended?city=Bandung&lat=-6.8735&lon=107.5775'
```

Respons AC-MFR memuat `"ranker":"acmfr"`; respons legacy tidak punya field `ranker`.

Seed demo dibatalkan dengan:

```bash
backend/scripts/dev/seed-local.sh undo
```

## Pembayaran (mode dev)

`run-local.sh` menjalankan backend dengan `PAYMENT_MODE=dev`. Di mode ini backend **tidak pernah memanggil
Xendit** dan tidak membuka koneksi keluar untuk pembayaran:

- Checkout membuat order dan record `payments` dengan `provider = 'dev'`, `provider_order_id = 'dev-<order_id>'`,
  dan `payment_url = http://localhost:3000/orders/<order_id>/pay`. Browser diarahkan ke halaman itu, yang
  menampilkan "menunggu pembayaran" dan memeriksa status tiap 3 detik.
- "Sudah bayar" disimulasikan lewat webhook yang sama dengan Xendit, dengan token dari
  `~/.savora-local/dev_callback_token` (acak, dibuat sekali, chmod 600, tidak pernah dicetak):

```bash
curl -X POST localhost:3001/api/payments/xendit-webhook -H "x-callback-token: $(cat ~/.savora-local/dev_callback_token)" -H 'Content-Type: application/json' -d '{"id":"dev-123","status":"PAID"}'
```

Ganti `123` dengan ID order. Respons `200` = diterima. Order menjadi `PAID` dan mendapat pickup code, persis
seperti webhook Xendit. Status `EXPIRED` dan `FAILED` bisa dikirim dengan cara yang sama (stok dikembalikan).
Token salah atau kosong dibalas `401` dan status tidak berubah.

Jaring pengaman opsional: `HTTPS_PROXY` diteruskan ke backend bila di-export, misalnya
`HTTPS_PROXY=http://127.0.0.1:9 backend/scripts/dev/run-local.sh` membuat setiap request HTTPS keluar gagal.

> **Peringatan:** `PAYMENT_MODE=dev` **tidak boleh ada** di environment rilis (`.env` server, dashboard
> hosting, CI). Mode ini menandai order lunas tanpa uang masuk. Backend menolak start (`log.Fatal`) bila
> `PAYMENT_MODE=dev` dipakai dengan database yang host-nya bukan `localhost`/`127.0.0.1`/`::1`, tetapi jangan
> mengandalkan pengaman itu saja. Hanya nilai persis `dev` yang mengaktifkannya; tanpa variabel ini backend
> memakai Xendit.

Di luar mode dev: bila `XENDIT_SECRET_KEY` kosong, membuat order gagal dengan `502 PAYMENT_INIT_FAILED` tanpa
request ke Xendit (ada peringatan saat startup). Bila `XENDIT_CALLBACK_TOKEN` kosong, semua webhook ditolak `401`.

## Fitur yang tidak jalan lokal

- Pembayaran Xendit sungguhan (diganti mode dev di atas).
- Upload gambar ke Supabase Storage. Gambar lama yang URL-nya di Supabase tetap tampil selama ada internet.
- LLM, kecuali `LLM_API_KEY` (dan bila perlu `LLM_BASE_URL`, `LLM_MODEL`) di-export di shell sebelum menjalankan skrip.

## Restore DB lokal dari `~/savora_dumps`

Cara singkat (termasuk migrasi F3a):

```bash
backend/scripts/dev/run-local.sh --restore ~/savora_dumps/savora_2026-12-10.dump
```

Cara manual: hentikan `run-local.sh` dulu (Ctrl-C), lalu jalankan dari folder `Savora/`:

```bash
docker exec savora-local-db dropdb -U postgres --if-exists savora
```

```bash
docker exec savora-local-db createdb -U postgres savora
```

```bash
docker exec -i savora-local-db pg_restore -U postgres -d savora --no-owner --no-privileges < ~/savora_dumps/savora_2026-12-10.dump
```

Dump berasal dari Supabase dan juga memuat skema `auth`, `storage`, dan lain-lain. Error tentang role atau
ekstensi khusus Supabase boleh diabaikan selama tabel `public` terisi.

**Wajib setelah `pg_restore`:** dump di `~/savora_dumps` diambil dari Supabase *sebelum* migrasi F3a. Tanpa
dua migrasi di bawah ini, backend error karena kolom baru (`initial_stock`, `pickup_deadline`, `tags`, `city`,
`latitude`, `longitude`) belum ada. Jalankan berurutan:

```bash
docker exec -i savora-local-db psql -U postgres -d savora -v ON_ERROR_STOP=1 -f - < backend/migrations/f3a_acmfr_schema_up.sql
```

```bash
docker exec -i savora-local-db psql -U postgres -d savora -v ON_ERROR_STOP=1 -f - < backend/migrations/f3a_move_admin_products_up.sql
```

```bash
docker exec -i savora-local-db psql -U postgres -d savora -v ON_ERROR_STOP=1 -f - < backend/migrations/f7_dynamic_pricing_up.sql
```

```bash
docker exec -i savora-local-db psql -U postgres -d savora -v ON_ERROR_STOP=1 -f - < backend/migrations/donation_columns_up.sql
```

```bash
docker exec -i savora-local-db psql -U postgres -d savora -v ON_ERROR_STOP=1 -f - < backend/migrations/allergens_up.sql
```

```bash
docker exec -i savora-local-db psql -U postgres -d savora -v ON_ERROR_STOP=1 -f - < backend/migrations/notifications_umkm_id_nullable_up.sql
```

```bash
docker exec -i savora-local-db psql -U postgres -d savora -v ON_ERROR_STOP=1 -f - < backend/migrations/platform_revenue_source_type.sql
```

```bash
docker exec -i savora-local-db psql -U postgres -d savora -v ON_ERROR_STOP=1 -f - < backend/migrations/umkm_role_backfill.sql
```

Cek hasilnya (harus mencetak `initial_stock`):

```bash
docker exec savora-local-db psql -U postgres -d savora -Atc "select column_name from information_schema.columns where table_name='products' and column_name='initial_stock'"
```

`savora_2026-12-10_pre-cleanup.dump` adalah salinan sebelum pembersihan data. Pakai hanya kalau memang
butuh keadaan sebelum cleanup. Setelah restore, data demo AC-MFR hilang; pasang lagi dengan `--seed`.
