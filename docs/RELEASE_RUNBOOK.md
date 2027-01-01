# Runbook Rilis: F3a + F7 + donation_columns + allergens + price_check + customer_onboarding + token_version + audit_log_result

Urutan: backup Supabase → F3a → F3a move → F7 → donation_columns → allergens → price_check → customer_onboarding → token_version → audit_log_result → deploy backend + frontend → `RANKER=shadow`.

Dry-run penuh di salinan produksi (dump 2026-12-13) sudah lulus: semua migrasi sukses, idempoten, punya file down, dan rollback mengembalikan skema persis ke kondisi awal. Ringkasannya ada di [Hasil dry-run](#hasil-dry-run-2026-12-13).

Aturan selama rilis:

- Tidak ada backend lain yang terhubung ke Supabase saat migrasi berjalan.
- Jangan cetak `DATABASE_URL`, password, atau data pengguna ke terminal, chat, atau log.
- Migrasi dijalankan satu per satu. Kalau satu langkah gagal, **berhenti**: setiap file punya `BEGIN/COMMIT` sendiri, jadi langkah yang gagal sudah otomatis dibatalkan.
- File dump disimpan di luar repo (`~/savora_dumps/`, chmod 600).

## 0. Persiapan (sekali, di terminal yang sama)

Butuh Docker (image `postgres:17`, karena server Supabase versi 17.6; pg_dump harus versi yang sama atau lebih baru).

Koneksi produksi diambil dari `~/.config/savora/prod.env` (di luar repo, chmod 600), **bukan** dari `backend/.env`. `backend/.env` khusus DB lokal (`savora-local-db`) dan tidak pernah berisi URL Supabase.

```bash
cd "Savora/backend"   # pgmig membaca migrations/ relatif ke folder ini
PROD_ENV=~/.config/savora/prod.env
[ "$(stat -f %Lp "$PROD_ENV")" = 600 ] || { echo "❌ $PROD_ENV tidak ada / bukan chmod 600"; }
export DBURL="$(grep -E '^DATABASE_URL=' "$PROD_ENV" | head -1 | cut -d= -f2- | sed -E "s/^['\"]//; s/['\"]\s*$//")"
[ -n "$DBURL" ] && echo "DBURL terisi dari prod.env" || echo "❌ DATABASE_URL tidak ada di $PROD_ENV"
mkdir -p ~/savora_dumps && chmod 700 ~/savora_dumps
```

Dua helper. `pgro` membungkus query dalam transaksi READ ONLY. **Pooler Supabase mengabaikan `PGOPTIONS`**, jadi `default_transaction_read_only` lewat env tidak berlaku; pakai `BEGIN READ ONLY`.

```bash
pgro()  { docker run --rm -e DBURL postgres:17 psql "$DBURL" -X -At -v ON_ERROR_STOP=1 -c "BEGIN READ ONLY" -c "$1" -c "ROLLBACK" | grep -vE '^(BEGIN|ROLLBACK)$'; }
pgmig() { docker run --rm -i -e DBURL postgres:17 psql "$DBURL" -X -v ON_ERROR_STOP=1 -f - < "migrations/$1"; }
```

## 1. Backup

```bash
D=~/savora_dumps/savora_prod_$(date +%F_%H%M)_pre-release.dump
docker run --rm -e DBURL -v ~/savora_dumps:/out postgres:17 sh -c "pg_dump -Fc -f /out/$(basename $D) \"\$DBURL\"" && chmod 600 "$D"
ls -l "$D"
docker run --rm -i postgres:17 pg_restore -l < "$D" | grep -c 'TABLE DATA public'
```

**Titik cek 1** (wajib lulus sebelum lanjut):

- pg_dump exit 0, file > 400 KB (dry-run: 485 KB), `TABLE DATA public` = 24.
- Simpan hitungan baris sebagai pembanding:

```bash
pgro "SELECT table_name||'|'||(xpath('/row/c/text()', query_to_xml(format('select count(*) as c from public.%I', table_name), false, true, '')))[1]::text FROM information_schema.tables WHERE table_schema='public' AND table_type='BASE TABLE' ORDER BY 1" > ~/savora_dumps/counts_before.txt
```

- Simpan kategori + pemilik produk. Normalisasi kategori F3a dan `updated_at` produk 5/6 **tidak bisa di-down**; file ini dipakai untuk rollback terarah tanpa restore penuh:

```bash
pgro "SELECT id||'|'||category||'|'||umkm_id||'|'||updated_at FROM products ORDER BY id" > ~/savora_dumps/products_before.txt
chmod 600 ~/savora_dumps/*.txt
```

## 2. Preflight (read-only)

```bash
pgro "select current_setting('server_version')"                                              # 17.x
pgro "select u.role, p.verification_status from users u join umkm_profiles p on p.user_id=u.id where u.id=3"   # UMKM|APPROVED
pgro "select id, umkm_id from products where id in (5,6) order by id"                         # 5|1, 6|1
pgro "select count(*) from information_schema.columns where table_schema='public' and column_name in ('initial_stock','dynamic_pricing_enabled','allergens') and table_name='products'"  # 0
pgro "select count(*) from information_schema.columns where table_schema='public' and table_name='donation_offers' and column_name='title'"  # 0
```

Baris yang melanggar aturan harga (bila > 0, putuskan penanganannya **sebelum** 3.6, lihat [§3.6](#36-baris-yang-melanggar-price_check)):

```bash
pgro "select id||'|'||rescue_price||'|'||coalesce(min_price::text,'NULL')||'|'||status from products where not (coalesce(min_price,0) = 0 or (min_price > 0 and min_price <= coalesce(rescue_price,0))) order by id"   # dry-run: 18|12000|15000|Aktif
```

Kalau user 3 bukan `UMKM|APPROVED`, migrasi move akan `RAISE EXCEPTION`. Jangan lanjut; putuskan dulu target pemindahan produk 5 dan 6.
Kalau kolom sudah ada (hasil ≠ 0), migrasi tetap aman karena idempoten, tapi cari tahu dulu siapa yang menjalankannya.

## 3. Migrasi (urut, satu per satu)

Durasi tiap langkah di dry-run 70–115 ms (lokal). Lock `ACCESS EXCLUSIVE` hanya sebentar; tabelnya kecil (products 14 baris).

| # | Perintah | Output yang diharapkan | Cek sesudahnya |
|---|---|---|---|
| 3.1 | `pgmig f3a_acmfr_schema_up.sql` | `UPDATE 14` (pickup_deadline), `UPDATE 12` (kategori) | `pgro "select count(*) from products where pickup_deadline is distinct from expires_at"` → 0 |
| 3.2 | `pgmig f3a_move_admin_products_up.sql` | `UPDATE 2`, `remaining_admin_products = 0` | `pgro "select id, umkm_id from products where id in (5,6)"` → umkm_id 3 |
| 3.3 | `pgmig f7_dynamic_pricing_up.sql` | tanpa UPDATE | `pgro "select count(*) from products where not dynamic_pricing_enabled"` → 0 |
| 3.4 | `pgmig donation_columns_up.sql` | tanpa UPDATE | `pgro "select column_default from information_schema.columns where table_name='donation_offers' and column_name='title'"` → `''::character varying` |
| 3.5 | `pgmig allergens_up.sql` | tanpa UPDATE | `pgro "select count(*) from products where allergens <> '[]'::jsonb"` → 0 |
| 3.6 | `pgmig price_check_up.sql` | tanpa UPDATE | `pgro "select convalidated from pg_constraint where conname='products_min_price_check'"` → `t` |
| 3.7 | `pgmig customer_onboarding_up.sql` | tanpa UPDATE | `pgro "select count(*) from customer_profiles where food_interests is not null"` → 0 |
| 3.8 | `pgmig token_version_up.sql` | tanpa UPDATE | `pgro "select count(*) from users where token_version <> 1"` → 0 |
| 3.9 | `pgmig audit_log_result_up.sql` | tanpa UPDATE | `pgro "select count(*) from audit_logs where result is not null or ip is not null"` → 0 |

NOTICE `... does not exist, skipping` (DROP CONSTRAINT IF EXISTS) dan `already exists, skipping` (kalau dijalankan ulang) itu normal.

### 3.6 Baris yang melanggar price_check

`price_check_up.sql` tidak mengubah data. Kalau ada baris dengan `min_price < 0` atau `min_price > rescue_price`, migrasi berhenti dengan `ERROR: price_check: products melanggar aturan min_price, id: …` dan tidak ada yang terpasang. Langkah 3.1–3.5 tetap sah (masing-masing sudah COMMIT). Di dry-run, yang melanggar adalah id 18 (`rescue 12000`, `min 15000`, Aktif).

Pilihan penanganan (keputusan tim, ditulis manual sesudah ditinjau, catat id + nilai lama di `~/savora_dumps/`):

| Opsi | Perintah | Efek |
|---|---|---|
| **A (disarankan)** | `UPDATE products SET min_price = 0 WHERE id IN (…)` | Harga jual tidak berubah: runtime sekarang pun sudah menjual di `rescue_price` (reason `INVALID_MIN_PRICE`). UMKM mengisi ulang `min_price` lewat form. |
| B | `UPDATE products SET min_price = rescue_price WHERE id IN (…)` | Harga dinamis aktif tapi tanpa ruang turun (P_min = P_orig). Menebak niat UMKM. |
| C | Minta UMKM mengedit produknya | Paling tepat, tapi menunda rilis; form/API baru sudah menolak nilai tidak sah. |
| D | Lewati 3.6, rilis tanpa CHECK | Backend tetap menolak lewat API (`PRODUCT_MIN_PRICE_INVALID`); jalur SQL/seed tidak terjaga. Jalankan 3.6 belakangan. |

Sesudah opsi dipilih, jalankan ulang `pgmig price_check_up.sql` (idempoten).

### 3.7 customer_onboarding

Menambah `customer_profiles.food_interests jsonb NULL` (onboarding minat pembeli = `p_u^init` AC-MFR, Pers. 11) dan CHECK `customer_profiles_food_interests_check`. DDL saja: semua baris lama tetap NULL (= belum menjawab), sehingga ranker untuk pembeli lama tidak berubah sampai pembeli mengisi minatnya. Wajib **sebelum** deploy backend, karena backend baru membaca kolom ini di setiap rekomendasi AC-MFR dan di `/api/me/preferences`. Tidak bergantung pada hasil 3.6: kalau 3.6 ditunda (opsi D), 3.7 tetap boleh dijalankan.

### 3.8 token_version

Menambah `users.token_version integer NOT NULL DEFAULT 1` (temuan audit F-08). Logout dan suspend menaikkan nilainya, sehingga token lama akun itu ditolak. Wajib **sebelum** deploy backend, karena backend baru membaca kolom ini di setiap request yang memakai token. Token yang terbit dari backend lama tidak punya versi, jadi semua pengguna login ulang sekali. Migrasi ini dibuat sesudah dry-run 2026-12-13 dan belum ikut diuji di salinan produksi.

### 3.9 audit_log_result

Menambah `audit_logs.result varchar(20) NULL` dengan CHECK `audit_logs_result_check` (`SUCCESS`, `FAILED`, `DENIED`) dan `audit_logs.ip varchar(45) NULL` (temuan audit F-09). Baris lama tetap NULL. Wajib **sebelum** deploy backend: tanpa kolom ini request tetap dilayani, tetapi semua audit log gagal ditulis dan log server memuat `AUDIT_LOG_GAGAL`. Migrasi ini dibuat sesudah dry-run 2026-12-13 dan belum ikut diuji di salinan produksi.

**Titik cek 3** (sesudah 3.9):

```bash
pgro "select conname||'|'||convalidated from pg_constraint where conname in ('audit_logs_result_check','chk_umkm_profiles_latitude','chk_umkm_profiles_longitude','chk_umkm_profiles_latlon_pair','customer_profiles_food_interests_check','products_allergens_check','products_min_price_check') order by 1"   # 7 baris, semua t
pgro "SELECT table_name||'|'||(xpath('/row/c/text()', query_to_xml(format('select count(*) as c from public.%I', table_name), false, true, '')))[1]::text FROM information_schema.tables WHERE table_schema='public' AND table_type='BASE TABLE' ORDER BY 1" | diff ~/savora_dumps/counts_before.txt - && echo "jumlah baris sama"
```

**Rollback di fase ini** bila ada langkah gagal atau cek tidak cocok: jalankan down **hanya untuk langkah yang sudah sukses**, urut terbalik (lihat §6). Backend belum di-deploy, jadi tidak ada yang perlu diturunkan lebih dulu.

## 4. Deploy backend + frontend

Backend belum pernah di-deploy (target Railway/Render belum dipastikan). Env proses yang **wajib** di host backend (hanya nama; nilai diisi di dashboard host, bukan di repo):

| Env | Nilai | Catatan |
|---|---|---|
| `APP_ENV` | `production` | Harus env proses, bukan dari `.env`. Tanpa ini backend menolak DB non-lokal dan berhenti. |
| `DATABASE_URL` | URL Supabase | |
| `AUTO_MIGRATE` | `false` | Kalau `true`, GORM AutoMigrate menjalankan DDL ke Supabase saat start. |
| `RANKER` | `legacy` saat deploy pertama | Dinaikkan ke `shadow` di §5. |
| `RANKER_ALLOW_OVERRIDE` | `false` | |
| `JWT_SECRET`, `XENDIT_SECRET_KEY`, `XENDIT_CALLBACK_TOKEN`, `FRONTEND_BASE_URL`, `SUPABASE_*` (storage), `LLM_*` | sesuai produksi | |
| `PAYMENT_MODE` | **jangan** `dev` | |
| `DYNAMIC_PRICING` | kosong | `off` = kill switch harga dinamis tanpa redeploy kode. |

Frontend (Vercel): `NEXT_PUBLIC_API_BASE_URL` diarahkan ke URL backend, lalu deploy.

**Titik cek 4**, log start backend harus berisi:

- `Database connection established`
- `Skipping Database migrations (AUTO_MIGRATE != true)`
- `Ranker rekomendasi: legacy`
- **tidak ada** `PAYMENT_MODE=dev`

Smoke read-only (ganti `$API` dengan URL backend):

```bash
for p in /api/products/marketplace /api/products/umkm/3 /api/products/recommended; do curl -s -o /dev/null -w "$p %{http_code}\n" "$API$p"; done   # semua 200
curl -s "$API/api/products/marketplace" | python3 -c 'import sys,json;j=json.load(sys.stdin);d=j if isinstance(j,list) else j.get("data",j);print(len(d), all("allergens" in p and "pricing" in p for p in d))'   # n>0 True
```

Smoke tulis (hanya dengan akun uji yang memang disiapkan untuk produksi; produk/order uji dinonaktifkan sesudahnya): buat produk dengan alergen + `min_price` lewat form UI, lalu buat 1 order. Harapan: 201, `orders.unit_price`/`price_tier`/`s_urg` terisi, alergen invalid → 422 `PRODUCT_ALLERGEN_INVALID`, `min_price` > `rescue_price` (dengan atau tanpa `dynamic_pricing_enabled`) → 422 `PRODUCT_MIN_PRICE_INVALID`, stok kurang → 409.

**Rollback di fase ini**:

- Backend gagal start atau ada 5xx di endpoint smoke → hentikan backend (atau redeploy versi lama kalau sudah ada). Skema baru kompatibel mundur (kolom baru punya default), jadi DB **tidak perlu** di-down kecuali rilis dibatalkan total.
- Masalah harga → set `DYNAMIC_PRICING=off`, restart. Tidak perlu menyentuh DB.

## 4a. Minta UMKM melengkapi lokasi toko

Wajib selesai sebelum log shadow (§5) dievaluasi. AC-MFR hanya menganggap produk aktif bila profil UMKM punya `city` + `latitude` + `longitude`; F3a membuat kolomnya tetapi kosong untuk ketiga UMKM lama. Koordinat **tidak** diisi tim lewat SQL: tiap UMKM mengisinya sendiri.

1. Kabari ketiga UMKM (APPROVED): login → Dashboard. Banner kuning "Lengkapi lokasi toko agar produkmu muncul di rekomendasi" → **Lengkapi lokasi** (`/profil?tab=informasi`).
2. Di kartu lokasi: pilih kota (Bandung/Cimahi), tentukan titik toko (klik peta, ketik latitude/longitude, atau **Gunakan lokasi saya**), lalu **Simpan Lokasi**. Ini memanggil `PATCH /api/me` (kota wajib bila titik diisi, koordinat wajib di dalam Indonesia).
3. Cek progres (read-only):

```bash
pgro "select count(*) filter (where city = '' or latitude is null or longitude is null) as belum_lengkap, count(*) as total from umkm_profiles where verification_status = 'APPROVED'"   # target: 0|3
pgro "select up.user_id, up.nama_bisnis, count(p.id) filter (where p.status = 'Aktif') as produk_aktif from umkm_profiles up left join products p on p.umkm_id = up.user_id where up.verification_status = 'APPROVED' and (up.city = '' or up.latitude is null or up.longitude is null) group by up.user_id, up.nama_bisnis order by up.user_id"   # UMKM yang masih kosong
```

**Titik cek 4a**: `belum_lengkap = 0`. Selama belum 0, §5 boleh jalan (shadow aman), tapi lognya belum dipakai untuk evaluasi.

## 5. `RANKER=shadow`

Ganti env `RANKER=shadow`, lalu restart backend.

**Titik cek 5**:

- Log start: `Ranker rekomendasi: shadow (override per-request: false)`.
- Panggil `GET /api/products/recommended` beberapa kali; log berisi baris JSON `"event":"acmfr_shadow"` tanpa field `error`, dan respons tetap 200 dengan urutan legacy.
- Setiap baris shadow memuat `meta.blocked_no_seller_location` = jumlah produk yang lolos status listing/profil/user tetapi diblokir karena lokasi UMKM kosong.
- **Sebelum §4a selesai**: baris shadow `reason_code: EMPTY_ELIGIBLE_SET`, `blocked_l1` = jumlah katalog, `overlap_at_k: 0`, `blocked_no_seller_location > 0`. Ini bukan error, tapi data shadow belum bermakna (lihat Masalah #1).
- **Sesudah §4a selesai**: `blocked_no_seller_location: 0` dan `eligible_l1 > 0`. Baru dari titik ini log shadow dievaluasi.

```bash
# dari log backend: sebaran blocked_no_seller_location di baris shadow terakhir
grep '"event":"acmfr_shadow"' backend.log | tail -50 | python3 -c 'import sys,json,collections;print(collections.Counter(json.loads(l[l.index("{"):])["meta"].get("blocked_no_seller_location") for l in sys.stdin))'
```

**Rollback**: ada `error`/`panic` di baris shadow, latensi naik, atau 5xx → kembalikan `RANKER=legacy` dan restart. DB tidak berubah.

Jangan naik ke `RANKER=acmfr` sebelum profil UMKM lengkap dan log shadow menunjukkan `eligible_l1 > 0`.

## 6. Rollback DB (hanya bila rilis dibatalkan)

Syarat: backend yang menulis kolom baru **sudah dimatikan atau diturunkan**, karena INSERT produknya menyebut `allergens`, `tags`, dan kolom lain, dan adapter AC-MFR membaca `customer_profiles.food_interests`. Backend baru juga membaca `users.token_version` di setiap request yang memakai token dan menulis `audit_logs.result` serta `audit_logs.ip`.

```bash
pgmig audit_log_result_down.sql
pgmig token_version_down.sql
pgmig customer_onboarding_down.sql
pgmig price_check_down.sql
pgmig allergens_down.sql
pgmig donation_columns_down.sql
pgmig f7_dynamic_pricing_down.sql
pgmig f3a_move_admin_products_down.sql
pgmig f3a_acmfr_schema_down.sql
```

Semua down idempoten (sudah diuji dua kali). Yang hilang: hasil dan IP di audit log (`audit_logs.result`, `audit_logs.ip`), versi token (`users.token_version`), minat onboarding pembeli (`food_interests`), data alergen, `donation_offers.title`, snapshot harga order (`unit_price`/`price_tier`/`s_urg`), kota/koordinat UMKM dan pembeli, `tags`, `initial_stock`.

Yang **tidak** dikembalikan oleh down:

- `products.category` (normalisasi alias → kanonik, 12 baris)
- `products.updated_at` produk 5 dan 6

Kalau keduanya perlu dipulihkan, pakai `products_before.txt` (UPDATE terarah per id, tulis manual sesudah ditinjau), bukan restore penuh.

Restore penuh dari dump adalah **pilihan terakhir**, karena menghapus semua data yang masuk sesudah backup. Perintahnya jangan dijalankan tanpa keputusan eksplisit:

```bash
# pg_restore --clean --if-exists --no-owner --no-privileges -L <toc tanpa vault> -d "$DBURL" "$D"
```

Kapan harus rollback:

| Gejala | Tindakan |
|---|---|
| Migrasi gagal di tengah | Berhenti. Langkah itu sudah ter-rollback otomatis. Down langkah sebelumnya **hanya** kalau rilis dibatalkan. |
| Hitungan baris beda dari `counts_before.txt` | Berhenti, jangan deploy. Selidiki dulu sebelum down. |
| Backend 5xx atau gagal start | Matikan backend. DB dibiarkan. |
| Harga aneh | `DYNAMIC_PRICING=off` |
| Shadow error atau lambat | `RANKER=legacy` |
| Rilis dibatalkan total | Matikan backend, lalu jalankan down §6 urut terbalik. |

## 7. Sesudah rilis

```bash
unset DBURL
```

Dump dan file `*_before.txt` tetap di `~/savora_dumps/` (chmod 600), jangan di-commit.

## Hasil dry-run (2026-12-13)

Salinan: dump Supabase 2026-12-13 (pg_dump 17.12, server 17.6, 485 KB) direstore ke container terpisah `savora-dryrun` (`127.0.0.1:5434`).

Restore: 3 error, semuanya `supabase_vault` (extension tidak ada di Postgres biasa). Diatasi dengan membuang entri vault dari TOC (`pg_restore -l | grep -vi vault > toc.lst`, lalu `pg_restore -L toc.lst`). Sesudahnya 0 error dan hitungan 24 tabel sama dengan Supabase.

| Migrasi | Waktu | Baris terdampak | Invarian | Idempoten | Down |
|---|---|---|---|---|---|
| f3a_acmfr_schema_up | 113 ms | 14 (pickup_deadline) + 12 (kategori) | lulus | ya | ya (kategori tidak kembali) |
| f3a_move_admin_products_up | 76 ms | 2 | lulus | ya (`UPDATE 0`) | ya (`updated_at` tidak kembali) |
| f7_dynamic_pricing_up | 79 ms | 0 (DDL saja) | lulus | ya | ya |
| donation_columns_up | 75 ms | 0 (tabel kosong) | lulus | ya | ya |
| allergens_up | 82 ms | 0 (DDL saja) | lulus | ya | ya |
| price_check_up | – | 0 (DDL saja) | **gagal keras: id 18**; lulus sesudah opsi A di salinan | ya | ya |

Rollback penuh: skema `public` identik dengan kondisi awal; data lama identik di 23/24 tabel; `products` hanya beda pada `category` (12) dan `updated_at` (id 5, 6), sesuai yang sudah tercatat di file down.

## Masalah terbuka

1. **AC-MFR memblokir 100% katalog.** `acmfrIsActive` mewajibkan profil UMKM punya `city` + `latitude` + `longitude`, sedangkan F3a mengisi `''`/NULL untuk ketiga UMKM. Shadow tetap aman, tapi semua barisnya `EMPTY_ELIGIBLE_SET`. Di dry-run, setelah profil user 3 diisi sementara, shadow langsung menghasilkan ranking (eligible 3, overlap 0.375). Penanganan: app sudah bisa mengisi lokasi (`/profil?tab=informasi`, `PATCH /api/me`), dashboard UMKM menampilkan banner bila lokasi belum lengkap, dan log shadow mencatat `meta.blocked_no_seller_location`. Langkah rilis: §4a.
2. ~~`min_price > rescue_price` lolos lewat API bila `dynamic_pricing_enabled` tidak dikirim.~~ Diperbaiki: `validateMinPrice` dipakai create dan update (nilai gabungan), 422 `PRODUCT_MIN_PRICE_INVALID`, ditambah CHECK `products_min_price_check` (§3.6). Sisa: id 18 di produksi melanggar, putuskan opsinya di §3.6 sebelum 3.6 dijalankan.
3. **Pooler Supabase mengabaikan `PGOPTIONS`**, jadi sesi read-only harus memakai `BEGIN READ ONLY` (sudah dipakai helper `pgro`).
