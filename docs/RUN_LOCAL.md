# Menjalankan Savora secara lokal

Demo berjalan di laptop terhadap container Postgres `savora-local-db` (`127.0.0.1:5433`, database `savora`).
Belum ada deploy.

> **Peringatan:** jangan jalankan backend dengan `backend/.env` biasa (`go run .` dari folder `backend/`).
> `.env` itu mengarah ke Supabase, yang belum dimigrasi untuk AC-MFR. Selalu pakai `run-local.sh`.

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
3. build backend ke folder sementara dan menjalankannya **dari folder itu**, jadi `backend/.env` tidak termuat (log menampilkan `.env file not found`; kalau baris itu tidak muncul, skrip batal). Env yang dipakai: `DATABASE_URL` ke `127.0.0.1:5433/savora`, semua `DB_*` kosong, `AUTO_MIGRATE=false`, `PORT=3001`, `RANKER_ALLOW_OVERRIDE=true`, `JWT_SECRET` dari `~/.savora-local/jwt_secret` (dibuat sekali, chmod 600, jadi login tetap berlaku setelah restart). Skrip menolak jalan kalau host DB bukan `127.0.0.1` atau `localhost`;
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

## Fitur yang tidak jalan lokal

- Pembayaran Xendit (kunci Xendit tidak diisi).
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

Cek hasilnya (harus mencetak `initial_stock`):

```bash
docker exec savora-local-db psql -U postgres -d savora -Atc "select column_name from information_schema.columns where table_name='products' and column_name='initial_stock'"
```

`savora_2026-12-10_pre-cleanup.dump` adalah salinan sebelum pembersihan data. Pakai hanya kalau memang
butuh keadaan sebelum cleanup. Setelah restore, data demo AC-MFR hilang; pasang lagi dengan `--seed`.
