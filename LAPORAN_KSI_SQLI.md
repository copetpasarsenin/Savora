# LEMBAR KERJA MAHASISWA (LKM) — SQL INJECTION PADA APLIKASI WEB

**Aplikasi: Savora (SavePlate)** · Pendekatan: **Identify → Inspect → Test → Fix → Retest**

> Laporan ini mengikuti urutan Bagian I–XVI pada *Modul_Praktikum_SQL_Injection.docx*.
> **Fitur utama LKM: D. Produk per UMKM** (`GET /api/products/umkm/:umkm_id`). Bagian I–XVI di bawah ditulis penuh untuk fitur ini.
> Tiga fitur lain yang ikut diaudit (A. Login, B. Pencarian user admin, C. Insight UMKM) diringkas di **Lampiran A–C**. Ketiganya sudah aman sejak awal, jadi tidak ada perubahan kode untuk A–C.
> TC-01 s.d. TC-04 sesuai modul. TC-05 dan TC-06 adalah uji tambahan di luar modul.

---

## I. IDENTITAS MAHASISWA DAN KELOMPOK

| | | | |
|---|---|---|---|
| Nama Mahasiswa 1 | Richard Firmansyah | NPM / NIM | 714240047 |
| Nama Mahasiswa 2 | Wa Ode Nur Alia | NPM / NIM | 714240035 |
| Kelas / Semester | D4-3C-TI / 5 | Kelompok | Savora |
| Nama Aplikasi | Savora (SavePlate) — marketplace penyelamatan surplus pangan UMKM | Framework / Teknologi | Backend Go 1.26 + Fiber v2.52 + GORM v1.31 (driver pgx, PostgreSQL); Frontend Next.js 16 / React 19 |
| Database | PostgreSQL 15 (versi tidak terekam dalam file bukti) — database **dummy** `savora_ksi_dummy` (container Docker lokal khusus praktikum) | Tanggal Praktikum | 6 Desember 2026 |

---

## II. CAPAIAN PRAKTIKUM & PETUNJUK PENGERJAAN

**Pemenuhan ketentuan praktikum**

| Ketentuan modul | Pelaksanaan |
|---|---|
| Aplikasi milik kelompok sendiri | Source code Savora (`Savora/backend`, `Savora/frontend`), dikerjakan di branch git `ksi-sqli` |
| Hanya localhost / development dan database dummy | API berjalan di `http://127.0.0.1:3901`, frontend di `http://127.0.0.1:3900`. Database: container baru `savora-ksi-db` (postgres:15-alpine, port `127.0.0.1:55432`), diisi seeder bawaan `cmd/seed` dan data dummy praktikum (`tests/ksi/data_dummy_fitur_c.sql`, `tests/ksi/data_dummy_ui.sql`). Binary dijalankan dari folder tanpa `.env` dan dengan `DATABASE_URL` di-*unset* (tidak terekam dalam file bukti), sehingga tidak mungkin terhubung ke database cloud. |
| Dilarang menguji website publik / sistem produksi | Semua request hanya ke `127.0.0.1` (dicek `assert` di `tests/ksi/sqli_test.py` dan `tests/ksi/ambil_screenshot.cjs`) |
| Hanya pengujian non-destruktif | Payload: `'`, `' OR '1'='1' --`, `1;SELECT pg_sleep(3)--`, `1'OR'1'='1'--`. Tidak ada DROP, DELETE, UPDATE, atau INSERT dalam payload. (INSERT hanya dipakai di file fixture untuk mengisi data dummy, bukan sebagai payload.) |

**Prinsip yang diikuti:** Identify (Bagian V-A) → Inspect (V-B, V-C) → Test (V-D, V-E) → Fix (VIII) → Retest (IX).

---

## III. DASAR TEORI SINGKAT

- **SQL Injection**: input pengguna ikut mengubah struktur perintah SQL. Input seharusnya selalu menjadi DATA, bukan bagian dari sintaks SQL.
- **Raw SQL**: SQL ditulis langsung oleh programmer. Raw SQL tidak otomatis rentan; yang berbahaya adalah menggabungkan input ke string SQL (*concatenation/interpolation*).
- **Parameterized Query**: struktur SQL dan nilai dikirim terpisah, misalnya `WHERE umkm_id = $1` dengan nilai `$1` dikirim sendiri.
- **Prepared Statement**: Prepare SQL → Bind Parameter → Execute. Di Savora, driver pgx menyiapkan statement (`stmtcache_…` di log PostgreSQL) lalu mengikat parameter.
- **ORM**: akses database lewat API bahasa pemrograman. Savora memakai GORM, misalnya `db.Where("umkm_id = ?", id).Find(&products)`. ORM tidak otomatis membuat aplikasi aman; `Raw()`/`Where()` yang diisi `fmt.Sprintf` dari input tetap rentan.

**Prinsip utama:** input pengguna harus tetap menjadi DATA dan tidak boleh mengubah struktur perintah SQL.

---

## IV. TOOLS DAN LINGKUNGAN PRAKTIKUM

- Source code Savora dan code editor; Go toolchain (`go build`, `go vet`)
- Docker Desktop: PostgreSQL 15 dummy; `psql` di dalam container untuk mengisi dan memeriksa data dummy
- Logging SQL di sisi server: `log_statement='all'`, diaktifkan **hanya** di container dummy, untuk melihat query dan parameter yang benar-benar dieksekusi
- Skrip uji otomatis Python (stdlib) `tests/ksi/sqli_test.py`, dijalankan dengan input yang sama ke binary **sebelum** dan **sesudah** perbaikan
- Browser: Google Chrome via Playwright (`tests/ksi/ambil_screenshot.cjs`) untuk screenshot halaman dan rekaman request API
- Akun pengujian dari seeder lokal: `umkm@savora.com` (UMKM), `admin@savora.com` (ADMIN)

---

## V. LANGKAH-LANGKAH PRAKTIKUM

### Inventaris awal (Identify)

Penelusuran `c.Params()`, `c.Query()`, `c.BodyParser()` di `backend/handlers/`, serta semua `Raw()/Exec()/Where()` di `handlers/` dan `services/`, menghasilkan daftar fitur yang menerima input dan menyentuh database:

| Fitur | Endpoint | File : fungsi | Sumber input |
|---|---|---|---|
| **D. Produk per UMKM** (fitur utama) | `GET /api/products/umkm/:umkm_id` | `handlers/product.go : GetProductsByUMKM` | path param |
| A. Login | `POST /api/auth/login` | `handlers/auth.go : LoginHandler` | body JSON |
| B. Pencarian user (admin) | `GET /api/admin/users?search=` | `handlers/admin.go : GetUsersHandler` | query string |
| C. Insight UMKM | `GET /api/analytics/insight/:umkm_id` | `handlers/analytics.go : GetUmkmInsight` (memakai `db.Raw`) | path param |
| Lainnya | register, moderasi produk, listing metrics, donasi, export revenue, order, review, dll. | `handlers/*.go` | body / query / path |

Pencarian pola berbahaya (`fmt.Sprintf` berisi SQL, atau konkatenasi string ke `Where`/`Raw`/`Order`) di seluruh backend **tidak menemukan** query yang dibangun dari input pengguna.

### BAGIAN A — IDENTIFIKASI FITUR APLIKASI

| | |
|---|---|
| Nama Aplikasi | Savora (SavePlate) |
| Nama Fitur | Daftar produk milik satu UMKM |
| URL / Route | Halaman `/produk` (dan `/dashboard`) milik akun UMKM → API `GET /api/products/umkm/:umkm_id` |
| Tujuan Fitur | Menampilkan produk sebuah UMKM, kecuali yang berstatus `Limbah` |
| Input Pengguna | path parameter `umkm_id`. Frontend mengisinya dari ID akun yang login, tetapi nilai ini tetap bisa diganti bebas lewat URL/API karena endpoint-nya publik. |
| Method | GET (tanpa login) |
| Backend File | `backend/handlers/product.go` (`GetProductsByUMKM`); route didaftarkan di `backend/main.go` |
| Model / Repository | `models.Product` melalui GORM (`services.GetDB()`) |
| Tabel Database | `products` |
| Alasan Pemilihan Fitur | Termasuk contoh "halaman detail berdasarkan ID" pada modul; endpoint publik yang menerima input langsung dari URL; dan dari code review terlihat handler mengirim pesan error database mentah (`err.Error()`) ke klien, sehingga perlu diuji apakah input bisa memengaruhi query atau membocorkan informasi database. |

Catatan: kotak "Cari produk atau kategori" di halaman `/produk` dan pencarian di halaman admin `/admin/customers` memfilter data **di browser**, tidak mengirim kata kunci ke server. Pencarian yang sampai ke database ada dua: `search` di `GET /api/admin/users` (fitur B), yang di UI hanya dipanggil dari halaman `/admin/moderasi` (tidak ada di menu admin), dan `search` di `GET /api/admin/products`, yang dikirim halaman `/admin/moderasi-listing` (tertaut di menu sidebar "Moderasi Listing"). Pencarian kedua ini **belum diuji** (lihat Lampiran B). Fitur D dipilih sebagai fitur utama karena inputnya pasti sampai ke database, endpoint-nya publik, dan terdapat temuan yang perlu diperbaiki. Lihat Lampiran B.

### BAGIAN B — DATA FLOW ANALYSIS

```
USER (akun UMKM, login di /login)
  ↓
INPUT / FORM   halaman /produk → frontend/src/lib/products.js : fetchUMKMProducts(umkmId)
               (umkmId = getUser().id, yaitu users.id akun login, bukan umkm_profiles.id;
                bisa diganti bebas dengan memanggil URL langsung; lihat Catatan tambahan no. 4)
  ↓
ROUTE          backend/main.go → api.Get("/products/umkm/:umkm_id", handlers.GetProductsByUMKM)
  ↓
CONTROLLER     backend/handlers/product.go : GetProductsByUMKM → c.Params("umkm_id")
  ↓
MODEL / ORM    services.GetDB() + models.Product
  ↓
QUERY / ORM    GORM: Where("umkm_id = ? AND status != ?", umkmID, "Limbah").Order("created_at desc").Find(&products)
               SQL : SELECT * FROM "products" WHERE umkm_id = $1 AND status != $2 ORDER BY created_at desc
  ↓
DATABASE       PostgreSQL — tabel products
```

| | |
|---|---|
| Nama Input | `umkm_id` |
| Route | `GET /api/products/umkm/:umkm_id` |
| Backend / Controller / View | `handlers/product.go : GetProductsByUMKM` |
| Service / Model / Repository | `services.GetDB()`, `models.Product` (tanpa repository layer terpisah) |
| Query / ORM | GORM `Where("umkm_id = ? AND status != ?", …)` → prepared statement pgx |
| Database / Tabel | PostgreSQL, tabel `products` |

**1. Dari mana input berasal?**
Dari segmen path URL `:umkm_id`. Di aplikasi, halaman `/produk` mengisinya otomatis dengan ID akun UMKM yang sedang login. Karena endpoint ini publik dan tidak memeriksa kepemilikan, siapa pun dapat mengirim nilai apa saja lewat URL.

**2. File backend mana yang menerima input?**
`backend/handlers/product.go`, fungsi `GetProductsByUMKM`, melalui `c.Params("umkm_id")`.

**3. Komponen mana yang mengakses database?**
Handler langsung memanggil ORM GORM melalui `services.GetDB()` (objek koneksi yang sama dengan `database.DB`). Tidak ada repository layer terpisah.

**4. Tabel apa yang diakses?**
Tabel `products`.

### BAGIAN C — SOURCE CODE REVIEW

**Source code awal (sebelum audit)** — `backend/handlers/product.go`:
```go
func GetProductsByUMKM(c *fiber.Ctx) error {
    umkmID := c.Params("umkm_id")
    var products []models.Product

    if err := services.GetDB().
        Where("umkm_id = ? AND status != ?", umkmID, models.ProductStatusLimbah).
        Order("created_at desc").
        Find(&products).Error; err != nil {
        return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
    }
    return c.JSON(products)
}
```

**Klasifikasi mekanisme query:**

- ☐ Raw SQL + String Concatenation
- ☐ Raw SQL + String Interpolation
- ☑ Parameterized Query
- ☑ Prepared Statement
- ☑ ORM
- ☑ Query Builder
- ☐ Stored Procedure
- ☐ Tidak dapat ditentukan
- ☐ Lainnya

GORM adalah ORM yang juga berfungsi sebagai query builder (`Where().Order().Find()`). Placeholder `?` diubah menjadi `$1, $2` dan nilainya dikirim terpisah oleh driver pgx. Log PostgreSQL menunjukkan `execute stmtcache_…`, artinya statement disiapkan, di-cache, lalu dieksekusi dengan parameter terikat (Prepare → Bind → Execute).

**Apakah ditemukan pola SQL + USER INPUT + SQL?** ☐ Ya ☑ **Tidak**

**Alasan berdasarkan source code:**
String SQL `"umkm_id = ? AND status != ?"` adalah literal konstan. Nilai `umkmID` dari URL tidak digabungkan ke string itu, melainkan dikirim sebagai argumen terpisah ke `Where`, sehingga menjadi nilai parameter `$1`. Struktur query tidak bisa berubah apa pun isi `umkm_id`.

Dua hal lain yang terlihat dari code review dan perlu diuji:
1. `umkm_id` tidak divalidasi sama sekali, padahal kolomnya bertipe angka (`bigint`). Input non-angka akan diteruskan ke database dan gagal di sana.
2. Jika query gagal, handler mengirim `err.Error()` (pesan error asli PostgreSQL) ke klien.

### BAGIAN D — BASELINE TESTING

Kondisi database dummy saat pengujian (putaran 2, file `putaran2_*`): seeder bawaan + `tests/ksi/data_dummy_fitur_c.sql`, sehingga tabel `products` berisi **6 produk**, tidak ada yang berstatus `Limbah` (UMKM 1: 4 produk dari seeder, UMKM 2: 2 produk dari fixture). Jadi jika filter `umkm_id` berhasil dilewati, respons putaran 2 akan berisi 6 produk. Angka 6 ini **hasil hitung dari fixture, tidak diukur** (tidak ada request yang benar-benar mengembalikan semua produk).

Catatan kondisi database (seberapa pasti): fixture kedua `tests/ksi/data_dummy_ui.sql` (+3 produk salinan untuk `umkm_id` 3) **kemungkinan besar belum dimuat** saat putaran 2. Buktinya hanya waktu file: `data_dummy_fitur_c.sql` terakhir diubah 20:05:11, log database putaran 2 tercatat 20:05:34–20:05:41 (cap waktu log dalam UTC, 13:05:34–13:05:40), sedangkan `data_dummy_ui.sql` terakhir diubah 20:08:01. Kepastiannya tidak 100%: log yang tersimpan tidak memuat INSERT fixture, waktu ubah file hanya mencatat penulisan terakhir, dan tidak ada request putaran 2 yang menyentuh data `umkm_id` 3. Hasil terukur putaran 2 (TC-01 = 4 produk UMKM 1, TC-02 = `[]`, payload = 500/400) tidak bergantung pada fixture UI. Screenshot 06–10 diambil 20:10:57–20:11:08, setelah fixture UI kemungkinan besar sudah dimuat; pada kondisi itu angka hitung "jika filter dilewati" menjadi 9 produk (6 + 3).

| ID | Jenis Test | Input | Expected Result | Actual Result / Status |
|---|---|---|---|---|
| TC-01 | Positive Test | `GET /api/products/umkm/1` | Fungsi normal bekerja | 200, **4 produk** milik UMKM 1 (semua `umkm_id: 1`) — **PASS** |
| TC-02 | Negative Test | `GET /api/products/umkm/999` | Tidak ada data ditemukan; tidak crash | 200, `[]` (0 produk) — **PASS** |

**BT-01 — Bukti Positive Test:** Bukti baseline positif yang sah adalah kotak D-TC-01 di `tests/ksi/screenshots/07_produk_request_payload_SEBELUM_fix.png` (200 OK, 4 produk) dan data mentah `tests/ksi/putaran2_before.json` (ID `D-TC-01`); keduanya berasal dari API versi sebelum perbaikan. `06_produk_halaman.png` diambil dengan binary API sesudah perbaikan (fase `after` di `ambil_screenshot.cjs`, bersamaan dengan screenshot 08), jadi bukan bukti baseline; gambar itu hanya memperlihatkan halaman fitur (BP-01): halaman `/produk` menampilkan 3 produk milik akun UMKM yang login, diambil dari endpoint ini dengan `umkm_id=3`; ketiga produk itu salinan dari fixture `tests/ksi/data_dummy_ui.sql`, bukan data seeder.

**BT-02 — Bukti Negative Test:** `tests/ksi/putaran2_before.json` (ID `D-TC-02`: status 200, respons `[]`) dan log database `tests/ksi/putaran2_db_log_before.txt` (query dengan `$1 = '999'`). Screenshot: `tests/ksi/screenshots/13_produk_TC-02_negatif_SEBELUM_fix.png` — `GET /api/products/umkm/999` ke API versi sebelum perbaikan: 200 OK, respons `[]` (0 produk), tidak crash. Screenshot 13 diambil 14 Desember 2026 pada database dummy yang dibuat ulang (lihat Bagian XII).

### BAGIAN E — SQL INJECTION SECURITY TESTING

Semua pengujian dijalankan ke API lokal yang memakai **kode asli** (sebelum perbaikan), terhadap database dummy.

**TC-03 — Special Character Test**

| | |
|---|---|
| Input | `'` (dikirim sebagai `GET /api/products/umkm/%27`) |
| Expected Secure Behavior | Tidak terjadi SQL error; input diperlakukan sebagai data |
| Actual Result | **HTTP 500** `{"error":"ERROR: invalid input syntax for type bigint: \"%27\" (SQLSTATE 22P02)"}` |
| SQL Error? | **Ya** — pesan error PostgreSQL tampil ke klien |
| Status | **FAIL** |

Catatan: error ini **bukan** *syntax error* SQL (struktur query tidak rusak). Yang terjadi, nilai parameter `$1` gagal dikonversi ke tipe `bigint`. Namun aplikasi tetap gagal memenuhi expected behavior karena pesan error database sampai ke klien.

**TC-04 — Boolean-Oriented Injection Test**

| | |
|---|---|
| Input | `' OR '1'='1' --` (persis payload modul; dikirim URL-encoded `GET /api/products/umkm/%27%20OR%20%271%27%3D%271%27%20--`) |
| Expected Secure Behavior | Input diperlakukan sebagai data |
| Actual Result | **HTTP 500** `{"error":"ERROR: invalid input syntax for type bigint: \"%27%20OR%20%271%27%3D%271%27%20--\" (SQLSTATE 22P02)"}` |
| Jumlah Record Baseline | 4 (TC-01, UMKM 1). Jika filter dilewati: 6 (hasil hitung dari fixture putaran 2, tidak diukur) |
| Jumlah Record Saat Test | tidak ada (HTTP 500, query gagal); hasil fungsional ini tidak informatif untuk membedakan aman vs rentan, karena input non-angka pasti gagal dikonversi ke `bigint` |
| Filter / Query dapat dilewati? | ☐ Ya ☑ **Tidak** |
| Status | **NEED REVIEW** — teks SQL di log tidak berubah dan error terjadi saat pengikatan nilai parameter `$1` (disimpulkan dari log, lihat Status awal poin 2), tetapi pesan error database bocor ke klien |

**TC-05 dan TC-06 — Uji tambahan (di luar modul)**

| ID | Input | Tujuan | Actual Result | Status |
|---|---|---|---|---|
| TC-05 | `1;SELECT pg_sleep(3)--` | Time-based / stacked query | 500 + pesan error PostgreSQL, respons **0,00 detik** (tidak ada jeda 3 detik → `pg_sleep` tidak dieksekusi) | NEED REVIEW (bocor error) |
| TC-06 | `1'OR'1'='1'--` dengan **tanda kutip mentah** (tidak di-URL-encode) | Memastikan hasil tidak hanya karena payload tiba dalam bentuk `%27` | 500 `{"error":"ERROR: invalid input syntax for type bigint: \"1'OR'1'='1'--\" (SQLSTATE 22P02)"}` — kutip asli sampai ke database; error terjadi saat konversi nilai parameter `$1` | NEED REVIEW (bocor error) |

Mengapa TC-06 ditambahkan: Fiber v2 tidak men-*decode* path parameter, sehingga payload TC-03/04/05 tiba di handler dalam bentuk `%27…`. TC-06 mengirim tanda kutip asli lewat request line HTTP (tanpa spasi, karena spasi tidak sah di request line). Hasilnya sama: struktur query tidak berubah.

**ST-01 — Bukti SQL Injection Security Test**

Screenshot: `tests/ksi/screenshots/07_produk_request_payload_SEBELUM_fix.png` — rekaman request dan respons nyata dari browser ke API lokal (D-TC-01 normal, D-TC-04 payload modul, D-TC-06 kutip mentah), memperlihatkan HTTP 500 dan pesan error PostgreSQL. Ini render dari rekaman request, bukan tampilan tab Network DevTools.

Screenshot TC-03: `tests/ksi/screenshots/14_produk_TC-03_kutip_SEBELUM_fix.png` — input `'` (`GET /api/products/umkm/%27`) ke API versi sebelum perbaikan: HTTP 500 dengan pesan error PostgreSQL `invalid input syntax for type bigint: "%27" (SQLSTATE 22P02)`, sama dengan hasil TC-03 di tabel. Diambil 14 Desember 2026 (lihat Bagian XII).

Log server PostgreSQL (`tests/ksi/putaran2_db_log_before.txt`), dipotong:
```
-- TC-01 (normal): struktur query, nilai dikirim sebagai parameter
LOG:  execute stmtcache_86f2…: SELECT * FROM "products" WHERE umkm_id = $1 AND status != $2 ORDER BY created_at desc
DETAIL:  parameters: $1 = '1', $2 = 'Limbah'

-- TC-04 (payload modul): teks SQL SAMA; error konversi bigint terjadi saat pengikatan parameter $1 (nilainya tidak ditampilkan log)
ERROR:  invalid input syntax for type bigint: "%27%20OR%20%271%27%3D%271%27%20--"
CONTEXT:  unnamed portal parameter $1 = '...'
STATEMENT:  SELECT * FROM "products" WHERE umkm_id = $1 AND status != $2 ORDER BY created_at desc

-- TC-06 (kutip mentah): kutip asli terlihat di pesan error konversi parameter $1; teks SQL tetap sama
ERROR:  invalid input syntax for type bigint: "1'OR'1'='1'--"
CONTEXT:  unnamed portal parameter $1 = '...'
STATEMENT:  SELECT * FROM "products" WHERE umkm_id = $1 AND status != $2 ORDER BY created_at desc
```

---

## VI. ANALISIS HASIL SECURITY TEST

- ☐ Vulnerable
- ☐ Potentially Vulnerable
- ☑ **Secure Implementation** (dari sisi SQL injection), **dengan temuan kebocoran pesan error database**
- ☐ Need Further Review

**Status awal dan alasan berdasarkan bukti:**
1. **Source code**: query dibangun dengan placeholder `?` dan nilai dikirim terpisah (Bagian C). Tidak ada concatenation/interpolation.
2. **Log database**: untuk input normal maupun payload, teks SQL yang dieksekusi selalu sama (`WHERE umkm_id = $1 AND status != $2`). Untuk payload, log mencatat `ERROR: invalid input syntax for type bigint: "<payload>"` dengan `CONTEXT: unnamed portal parameter $1 = '...'` (nilai parameter tidak ditampilkan di log). Kesimpulan bahwa payload diperlakukan sebagai nilai `$1` ditarik dari error saat pengikatan parameter ini, bukan dari nilai `$1` yang terlihat langsung. Sebagai pendukung, log yang sama untuk fitur A dan B (juga GORM dengan driver pgx) menampilkan nilai `$1` secara langsung: `putaran2_db_log_before.txt` baris 11 (`$1 = ''' OR ''1''=''1'' --'`, email login A-TC-04) dan baris 22 (`$1 = '%'' OR ''1''=''1'' --%'`, pencarian B-TC-04; lihat Lampiran A dan B). Payload tercatat utuh di dalam nilai `$1` (tanda kutipnya ditulis ganda oleh log), sedangkan teks SQL tetap `WHERE email = $1` dan `WHERE name ILIKE $1 OR email ILIKE $2`.
3. **Hasil uji**: TC-03 s.d. TC-06 tidak mengembalikan record (HTTP 500, query gagal), `pg_sleep(3)` tidak menimbulkan jeda, dan kutip mentah (TC-06) menghasilkan error konversi yang sama. Hasil fungsional ini tidak informatif untuk membedakan aman vs rentan (lihat catatan di bawah).

Penting dicatat: tidak adanya record pada TC-03 s.d. TC-06 terjadi karena nilai payload tidak bisa dikonversi ke `bigint`, sehingga database menolak query. Ini sendiri **bukan** bukti keamanan. Bukti bahwa input tidak mengubah struktur query adalah poin 1 dan 2 (kode dan log database).

**Temuan:** TC-03/04/05/06 menghasilkan HTTP 500 yang menampilkan pesan error PostgreSQL (jenis DBMS, tipe kolom `bigint`, kode `SQLSTATE 22P02`, dan payload yang dikirim). Ini kelemahan **CWE-209 — Generation of Error Message Containing Sensitive Information**. Informasi ini bisa dipakai penyerang untuk memetakan sistem (*reconnaissance*) sebelum mencari celah lain. Status FAIL pada TC-03 dan NEED REVIEW pada TC-04 mengacu ke kebocoran pesan error ke klien (CWE-209), bukan ke SQL Injection.

---

## VII. ROOT CAUSE ANALYSIS

- ☐ String concatenation
- ☐ String interpolation
- ☐ Dynamic query tidak terparameterisasi
- ☐ Raw SQL dari input pengguna
- ☑ Validasi tidak memadai
- ☐ Penggunaan fungsi database tidak aman
- ☐ Tidak menggunakan ORM / prepared statement pada tempat yang sesuai
- ☑ Lainnya: pesan error database (`err.Error()`) dikirim mentah ke klien

**Root cause / kontrol keamanan yang ditemukan:**
- **Kontrol yang membuat fitur aman dari SQL injection:** placeholder `?` GORM yang oleh driver pgx dijalankan sebagai prepared statement dengan parameter terikat (`$1`, `$2`). Struktur SQL dan nilai dikirim terpisah, sehingga input selalu menjadi DATA.
- **Root cause temuan kebocoran error:** (1) `umkm_id` tidak divalidasi sebagai angka sebelum dipakai, sehingga input apa pun diteruskan ke database; (2) handler mengembalikan `err.Error()` dari database langsung ke klien.

**Alur yang dianalisis:**
```
USER INPUT   path /api/products/umkm/:umkm_id  (contoh: ' OR '1'='1' --)
     ↓
ROUTE        main.go → api.Get("/products/umkm/:umkm_id")
     ↓
CONTROLLER   handlers/product.go : GetProductsByUMKM → c.Params("umkm_id")   ← tidak ada validasi tipe
     ↓
QUERY / ORM  GORM Where("umkm_id = ? AND status != ?", umkmID, "Limbah")    ← parameterized (aman dari SQLi)
     ↓
DATABASE     PostgreSQL, tabel products → ERROR 22P02 (nilai bukan bigint)
     ↓
RESPONSE     500 + err.Error() mentah ke klien                               ← kebocoran informasi
```

---

## VIII. MITIGASI

Query tetap dipertahankan dalam bentuk parameterized (tidak ada yang perlu diubah dari sisi SQL). Mitigasi ditujukan pada dua root cause di Bagian VII. Sesuai modul, aplikasi tidak sengaja dibuat rentan.

**Source code setelah mitigasi** — `backend/handlers/product.go`:
```go
func GetProductsByUMKM(c *fiber.Ctx) error {
    umkmID, err := strconv.ParseUint(c.Params("umkm_id"), 10, 64)
    if err != nil {
        return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "umkm_id tidak valid"})
    }
    var products []models.Product

    if err := services.GetDB().
        Where("umkm_id = ? AND status != ?", umkmID, models.ProductStatusLimbah).
        Order("created_at desc").
        Find(&products).Error; err != nil {
        // Detail error DB hanya ke log server, jangan ke klien (CWE-209)
        log.Printf("GetProductsByUMKM: %v", err)
        return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Gagal mengambil data produk"})
    }
    return c.JSON(products)
}
```

Diff (sebelum → sesudah):
```diff
 import (
 	"encoding/json"
 	"errors"
+	"log"
+	"strconv"
 	"strings"
 	"time"
@@ func GetProductsByUMKM(c *fiber.Ctx) error {
-	umkmID := c.Params("umkm_id")
+	umkmID, err := strconv.ParseUint(c.Params("umkm_id"), 10, 64)
+	if err != nil {
+		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "umkm_id tidak valid"})
+	}
 	var products []models.Product
 
 	if err := services.GetDB().
 		Where("umkm_id = ? AND status != ?", umkmID, models.ProductStatusLimbah).
 		Order("created_at desc").
 		Find(&products).Error; err != nil {
-		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
+		// Detail error DB hanya ke log server, jangan ke klien (CWE-209)
+		log.Printf("GetProductsByUMKM: %v", err)
+		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Gagal mengambil data produk"})
 	}
```

**Apa yang diubah dan mengapa lebih aman?**
1. **Validasi tipe di batas kepercayaan.** `umkm_id` harus bilangan bulat tak bertanda (`strconv.ParseUint`). Input berisi `'`, `OR`, `--`, atau `;` langsung ditolak dengan HTTP 400 sebelum ada query ke database.
2. **Pesan error generik.** Detail error database hanya ditulis ke log server; klien hanya menerima "Gagal mengambil data produk". Penyerang tidak lagi mendapat jenis DBMS, tipe kolom, atau kode SQLSTATE.
3. **Parameterized query dipertahankan**, dan nilai yang di-bind sekarang bertipe angka (`uint64`). Hasilnya dua lapis pertahanan (*defense in depth*): validasi input + parameterisasi.

Verifikasi: `go build` dan `go vet ./handlers/` lolos (tidak terekam dalam file bukti). Satu-satunya pemanggil di frontend (`frontend/src/lib/products.js`) selalu mengirim ID numerik, sehingga tidak terdampak. Ini satu-satunya perubahan kode aplikasi dalam praktikum ini.

---

## IX. RETESTING

Test case yang **sama persis** (`tests/ksi/sqli_test.py`, input tidak diubah) dijalankan ke binary **sebelum** perbaikan (dibangun dari kode asli) dan **sesudah** perbaikan, terhadap database dummy yang sama dan data yang sama.

| ID | Test Case | Input | Sebelum | Sesudah / Status |
|---|---|---|---|---|
| RT-01 | Positive Test | `umkm_id=1` | 200, 4 produk | 200, 4 produk — **PASS** |
| RT-02 | Negative Test | `umkm_id=999` | 200, `[]` | 200, `[]` — **PASS** |
| RT-03 | Special Character | `'` | 500 + error PostgreSQL bocor | 400 `{"error":"umkm_id tidak valid"}`, tanpa query ke database — **PASS** |
| RT-04 | SQL Injection Test | `' OR '1'='1' --` | 500 + error PostgreSQL bocor; tidak ada record (query gagal) | 400 `{"error":"umkm_id tidak valid"}`, tanpa query ke database — **PASS** |
| RT-05 (tambahan) | Time-based | `1;SELECT pg_sleep(3)--` | 500 + error bocor, 0,00 detik | 400, 0,00 detik — **PASS** |
| RT-06 (tambahan) | Kutip mentah | `1'OR'1'='1'--` | 500 + error bocor | 400 — **PASS** |

**RT-01 — Bukti Retesting:**
- **Bukti utama RT-01:** `tests/ksi/putaran2_after.json` (ID `D-TC-01`: `GET /api/products/umkm/1`, status 200, 4 produk), dibandingkan dengan `tests/ksi/putaran2_before.json` (ID `D-TC-01`, input dan hasil sama). Data mentah RT-02 s.d. RT-06 ada di file yang sama.
- Screenshot RT-01: `tests/ksi/screenshots/16_produk_RT-01_normal_SESUDAH_fix.png` — `GET /api/products/umkm/1`, input yang sama dengan kotak D-TC-01 di `07_produk_request_payload_SEBELUM_fix.png`, ke API versi sesudah perbaikan: 200 OK, 4 produk, semua `umkm_id` 1. Screenshot ini pasangan kotak D-TC-01 di screenshot 07.
- Screenshot `tests/ksi/screenshots/08_produk_request_payload_SESUDAH_fix.png`: payload TC-04 dan TC-06 menjadi 400 `"umkm_id tidak valid"`. Koreksi label: kotak berlabel "D-TC-01" di screenshot ini **bukan** input D-TC-01. Isinya request normal `umkm_id=3` (dipanggil halaman `/produk` akun UMKM yang login), 200 dengan 3 produk, sedangkan D-TC-01 memakai `umkm_id=1` (4 produk, seperti di `07_…SEBELUM_fix.png` dan `putaran2_after.json`). Jadi kotak itu hanya menunjukkan bahwa request normal tetap 200 setelah perbaikan, bukan retest dengan input yang sama. Gambar tidak diubah; pasangan retest dengan input yang sama ada di screenshot 16.
- Screenshot RT-03: `tests/ksi/screenshots/15_produk_RT-03_kutip_SESUDAH_fix.png` — input `'` yang sama dengan TC-03 (screenshot 14) ke API versi sesudah perbaikan: 400 `{"error":"umkm_id tidak valid"}`. Saat screenshot ini diambil, log container database tidak mencatat query `products` untuk input `'` (dicek langsung; log itu tidak disimpan sebagai file bukti). Data mentah RT-03: `putaran2_before.json` / `putaran2_after.json` (ID `D-TC-03`).
- TC-05/RT-05 tetap **tidak punya screenshot**; buktinya hanya `putaran2_before.json` / `putaran2_after.json` (ID `D-TC-05`) dan log database.
- Log database: di `putaran2_db_log_before.txt` query `SELECT * FROM "products" WHERE umkm_id = $1 …` tercatat **6 kali** (TC-01, TC-02, ditambah 4 kali gagal untuk TC-03/04/05/06). Di `putaran2_db_log_after.txt` hanya **2 kali** (TC-01 dan TC-02). Artinya setelah perbaikan payload ditolak sebelum menyentuh database.
- Hasil yang sama juga didapat pada putaran 1 (database tanpa data order/ulasan): `putaran1_before_tanpa_data.json` / `putaran1_after_tanpa_data.json`, log 5 kali → 2 kali (putaran 1 belum memuat TC-06).

---

## X. PENGUJIAN DAN PENCATATAN HASIL

| ID | Jenis Test | Input | Actual Result | Status |
|---|---|---|---|---|
| TC-01 | Positive | `umkm_id=1` | 200, 4 produk | PASS |
| TC-02 | Negative | `umkm_id=999` | 200, `[]` | PASS |
| TC-03 | Special Character | `'` | 500, pesan error PostgreSQL tampil ke klien | FAIL |
| TC-04 | SQL Injection | `' OR '1'='1' --` | 500, error PostgreSQL bocor; tidak ada record (HTTP 500, query gagal) | NEED REVIEW |
| RT-01 | Retest Positive | `umkm_id=1` | 200, 4 produk | PASS |
| RT-02 | Retest Negative | `umkm_id=999` | 200, `[]` | PASS |
| RT-03 | Retest Special Character | `'` | 400 "umkm_id tidak valid", tanpa query ke DB | PASS |
| RT-04 | Retest SQL Injection | `' OR '1'='1' --` | 400 "umkm_id tidak valid", tanpa query ke DB | PASS |

Uji tambahan: TC-05 (`pg_sleep`) dan TC-06 (kutip mentah) sebelum perbaikan sama-sama 500 + error bocor tanpa jeda waktu; sesudah perbaikan keduanya 400 (PASS).

---

## XI. ANALISIS DAN PERTANYAAN

**1. Fitur apa yang dipilih sebagai objek pengujian dan mengapa?**
Daftar produk per UMKM (`GET /api/products/umkm/:umkm_id`). Fitur ini menerima input langsung dari URL, endpoint-nya publik, termasuk contoh "halaman berdasarkan ID" pada modul, dan dari code review terlihat handler mengirim pesan error database mentah ke klien. Pencarian di halaman `/produk` dan `/admin/customers` hanya memfilter data di browser; pencarian yang sampai ke database khusus admin: pencarian user (fitur B) diaudit di Lampiran B, sedangkan pencarian produk admin (`/api/admin/products`) belum diuji.

**2. Jelaskan aliran data dari input pengguna sampai database.**
Halaman `/produk` memanggil `fetchUMKMProducts(umkmId)` di `frontend/src/lib/products.js`, yang mengirim `GET /api/products/umkm/:umkm_id`. Route di `backend/main.go` meneruskannya ke `GetProductsByUMKM` di `handlers/product.go`, yang membaca `c.Params("umkm_id")` lalu memanggil GORM `Where("umkm_id = ? AND status != ?", …)`. GORM/pgx mengirim `SELECT * FROM "products" WHERE umkm_id = $1 AND status != $2` ke PostgreSQL dengan nilai parameter terpisah.

**3. Bagaimana aplikasi kelompok membangun query database?**
Hampir seluruhnya dengan ORM/query builder GORM (`Where("kolom = ?", nilai)`, `Order`, `Find`, `First`). Untuk agregasi yang rumit dipakai `db.Raw()` dengan string SQL konstan dan placeholder `?`. Driver pgx menjalankan keduanya sebagai prepared statement dengan parameter terikat.

**4. Apakah ditemukan penggunaan raw SQL? Jika ya, jelaskan.**
Pada fitur D tidak. Di bagian lain aplikasi ada: `db.Raw` di `handlers/analytics.go` (fitur C, agregat keyword ulasan) dan `services/review.go`. Semuanya string literal dengan placeholder `?`, sedangkan input dikirim sebagai argumen, jadi termasuk raw SQL yang **terparameterisasi**, bukan concatenation (lihat Lampiran C).

**5. Apa perbedaan Raw SQL, Parameterized Query, dan ORM?**
*Raw SQL*: programmer menulis teks SQL langsung; aman jika nilai dikirim sebagai parameter, rentan jika input digabung ke string. *Parameterized query*: struktur SQL dan nilai dikirim terpisah (`WHERE umkm_id = $1` + nilai `$1`), sehingga input selalu menjadi data. *ORM*: operasi database lewat API bahasa (misalnya `db.Where("umkm_id = ?", id).Find(&products)`), yang membangun SQL berparameter secara otomatis untuk operasi umum, tetapi tetap bisa rentan jika programmer menyisipkan input ke bagian SQL mentah (`Where(fmt.Sprintf(...))`, `Order(input)`).

**6. Apakah input pengguna dapat mengubah struktur query aplikasi? Jelaskan buktinya.**
Tidak. Log PostgreSQL menunjukkan teks query yang sama persis untuk input normal maupun payload (`SELECT * FROM "products" WHERE umkm_id = $1 AND status != $2 …`). Untuk payload, log mencatat error konversi `bigint` saat pengikatan parameter `$1` (`unnamed portal parameter $1 = '...'`, nilainya tidak ditampilkan), termasuk saat tanda kutip dikirim mentah (TC-06); dari situ disimpulkan payload diperlakukan sebagai nilai `$1`. Hasil fungsional (tidak ada record, HTTP 500) tidak informatif untuk membedakan aman vs rentan, karena input non-angka pasti gagal dikonversi ke `bigint`.

**7. Apakah aplikasi mengalami error ketika menerima karakter apostrof (')? Apa artinya?**
Sebelum perbaikan, ya: HTTP 500 dengan `invalid input syntax for type bigint … (SQLSTATE 22P02)`. Ini bukan *syntax error* SQL, karena struktur query tidak rusak; nilai parameter gagal dikonversi ke `bigint`. Artinya query aman dari injeksi, tetapi aplikasi membocorkan informasi internal database ke klien. Setelah perbaikan, input itu ditolak dengan 400 dan pesan generik.

**8. Apa hasil pengujian SQL Injection?**
Tidak ada SQL injection yang berhasil (TC-03 s.d. TC-06, sebelum maupun sesudah perbaikan). Ditemukan satu kelemahan terkait: kebocoran pesan error database (CWE-209). Kelemahan ini sudah diperbaiki dan dibuktikan dengan retest.

**9. Jika ditemukan kerentanan, apa root cause-nya?**
Tidak ada kerentanan SQL injection. Root cause kebocoran error: `umkm_id` tidak divalidasi sebagai angka, dan handler mengirim `err.Error()` dari database secara mentah ke klien.

**10. Mitigasi apa yang diterapkan?**
Validasi `umkm_id` dengan `strconv.ParseUint` (input tidak valid → 400) dan pesan error generik ke klien, dengan detail error hanya di log server. Parameterized query dipertahankan.

**11. Mengapa mitigasi tersebut lebih aman?**
Input jahat ditolak sebelum menyentuh database, dan penyerang tidak lagi mendapat informasi jenis DBMS, tipe kolom, atau kode error untuk menyusun serangan lanjutan. Validasi + parameterisasi memberi dua lapis pertahanan.

**12. Apakah fungsi normal aplikasi tetap bekerja setelah mitigasi?**
Ya. RT-01 tetap 4 produk dan RT-02 tetap `[]`, identik dengan sebelum perbaikan. Halaman `/produk` tetap menampilkan produk (screenshot 06 dan 08, `umkm_id=3`, berisi produk salinan dari fixture `data_dummy_ui.sql`). `go build` dan `go vet` lolos (tidak terekam dalam file bukti).

**13. Mengapa retesting menggunakan input yang sama penting dilakukan?**
Agar perbandingan sebelum dan sesudah adil dan bisa diulang. Jika input diganti, aplikasi bisa tampak aman hanya karena payload-nya berbeda. Input yang sama juga membuktikan fungsi normal tidak rusak (tidak ada regresi).

**14. Apakah menggunakan ORM berarti aplikasi otomatis 100% aman dari seluruh jenis kerentanan? Jelaskan.**
Tidak. ORM hanya melindungi query yang dibangun lewat API-nya dengan parameter. Risiko tetap ada jika programmer memakai `Raw`/`Exec`/`Where` dengan `fmt.Sprintf`, atau meneruskan input ke `Order()`/`Select()`/nama kolom. ORM juga tidak mencegah kerentanan lain. Contoh dari audit ini: fitur D memakai ORM dengan benar tetapi tetap membocorkan pesan error database; endpoint yang sama juga publik tanpa cek kepemilikan, dan pencarian `LIKE` di fitur B menerima wildcard `%`.

---

## XII. BUKTI PENGERJAAN DAN PENGUMPULAN

Semua screenshot ada di `tests/ksi/screenshots/`. Screenshot request API adalah render dari rekaman request/respons nyata yang dikirim Chrome (via Playwright) ke API lokal, bukan tangkapan tab Network DevTools. Pada screenshot, header `Authorization` dan token di respons login disamarkan oleh skrip render (`tests/ksi/ambil_screenshot.cjs`). Pada file JSON bukti (`tests/ksi/putaran*.json`), token JWT **tidak** disamarkan saat pengujian; nilainya diganti `***` setelah pengujian selesai (waktu ubah keempat file JSON 22:33:47, sedangkan isi log database pengujian tercatat 12:56–13:05 UTC = 19:56–20:05 WIB, 6 Desember 2026). Skrip `tests/ksi/sqli_test.py` versi sekarang sudah menyamarkan token (fungsi `mask`) sebelum menulis hasil. Label `binary …` pada screenshot request API (misalnya `10b5c6473515` di screenshot 07 dan `c6aff842f92c` di screenshot 08) adalah 12 karakter pertama argumen yang diberikan ke `ambil_screenshot.cjs`, bukan dihitung oleh skrip; hash lengkap dan kecocokannya dengan binary yang berjalan tidak terekam dalam file bukti.

| Kode | Bukti Wajib | Tersedia di | Checklist |
|---|---|---|---|
| BP-01 | Screenshot fitur yang diuji (nama aplikasi, halaman fitur, field input) | `06_produk_halaman.png` — halaman `/produk` (SavePlate, akun UMKM) yang memanggil endpoint ini; isinya bergantung pada fixture `data_dummy_ui.sql` (lihat catatan di bawah tabel). Input `umkm_id` tidak berupa kolom form, melainkan bagian URL request; nilainya terlihat di `07_…` dan `08_…`. | ☑ |
| BP-02 | Diagram Input → Backend → Query → Database | Bagian V-B dan VII | ☑ |
| BP-03 | Source code sebelum audit | Bagian V-C | ☑ |
| BP-04 | Baseline Positive dan Negative Testing | Bagian V-D; `07_…SEBELUM_fix.png` (positive); `13_produk_TC-02_negatif_SEBELUM_fix.png` (negative); `putaran2_before.json` (positive & negative) | ☑ |
| BP-05 | SQL Injection Security Test (input dan hasil) | Bagian V-E; `07_produk_request_payload_SEBELUM_fix.png` (TC-04, TC-06); `14_produk_TC-03_kutip_SEBELUM_fix.png` (TC-03); `putaran2_before.json`; `putaran2_db_log_before.txt` | ☑ |
| BP-06 | Source code setelah mitigasi | Bagian VIII (kode + diff) | ☑ |
| BP-07 | Hasil retesting dengan input yang sama | Bagian IX; `putaran2_after.json` (bukti utama, RT-01 dengan `umkm_id=1`); `putaran2_db_log_after.txt`; `08_produk_request_payload_SESUDAH_fix.png` (payload TC-04/TC-06; kotak normalnya memakai `umkm_id=3`, bukan input RT-01); `16_produk_RT-01_normal_SESUDAH_fix.png` (RT-01, `umkm_id=1`); `15_produk_RT-03_kutip_SESUDAH_fix.png` (RT-03). | ☑ |

Catatan screenshot `06_produk_halaman.png` dan `08_…`: halaman `/produk` meminta `GET /api/products/umkm/3` (ID akun login), dan tabel produknya hanya terisi karena fixture `tests/ksi/data_dummy_ui.sql` menyalin produk 1–3 ke `umkm_id` 3; tanpa fixture itu data seeder tidak muncul di halaman ini (lihat Catatan tambahan no. 4). Tabel produk (3 produk) berasal dari API ini. Angka di kartu ringkasan atas (Total Produk 10, Produk Aktif 5, dst.) adalah nilai statis bawaan tampilan, bukan hasil query.

Catatan screenshot 13–16 (diambil 14 Desember 2026): container `savora-ksi-db` yang dipakai 6 Desember sudah tidak ada, jadi database dummy dibuat ulang dengan nama, port, dan isi yang sama (container baru postgres:15-alpine di `127.0.0.1:55432`, database `savora_ksi_dummy`, diisi `cmd/seed`, `data_dummy_fitur_c.sql`, lalu `data_dummy_ui.sql`; hasilnya UMKM 1 = 4 produk, UMKM 2 = 2, UMKM 3 = 3). Binary sebelum perbaikan dibangun dari kode branch `ksi-sqli` dengan `backend/handlers/product.go` versi sebelum commit perbaikan (dipasang lewat `go build -overlay`, file di repo tidak diubah); binary sesudah perbaikan dibangun dari kode branch apa adanya. Label `binary 07b5dc4f9df7` (sebelum) dan `ff212b5544b1` (sesudah) adalah 12 karakter pertama SHA-256 binary yang berjalan saat itu. Keduanya dijalankan di `127.0.0.1:3901` tanpa `.env` dan tanpa `DATABASE_URL`. Request dikirim Chrome (via Playwright) dari halaman API lokal itu sendiri, tanpa frontend, dengan `node tests/ksi/ambil_screenshot.cjs before2|after2 <sha256-binary>`. Hasilnya sama dengan putaran 2: TC-02 `[]`, TC-03 500 + error PostgreSQL, RT-03 400, RT-01 4 produk.

---

## XIII. RINGKASAN HASIL

| | |
|---|---|
| Nama Aplikasi | Savora (SavePlate) |
| Fitur yang Diuji | Daftar produk per UMKM |
| Route / URL | `GET /api/products/umkm/:umkm_id` (dipakai halaman `/produk`) |
| Input | path parameter `umkm_id` |
| Backend File | `backend/handlers/product.go` (`GetProductsByUMKM`) |
| Tabel Database | `products` |
| Mekanisme Query Awal | ORM GORM, parameterized query / prepared statement (`WHERE umkm_id = $1 AND status != $2`) |
| Status Awal | Secure Implementation (SQLi), dengan temuan kebocoran pesan error database (CWE-209) |
| Root Cause / Kontrol | Kontrol: placeholder `?` → prepared statement. Root cause temuan: `umkm_id` tanpa validasi tipe + `err.Error()` dikirim ke klien |
| Mitigasi | Validasi `strconv.ParseUint` (400 untuk input tidak valid) + pesan error generik, detail error hanya di log server |
| Mekanisme Query Akhir | ORM GORM parameterized, nilai parameter bertipe `uint64` |
| Hasil Retesting | RT-01/02 identik dengan sebelum; RT-03/04 (dan tambahan RT-05/06) berubah dari 500 + error bocor menjadi 400 tanpa query ke database |
| Status Akhir | Secure |

---

## XIV. FORMAT PRESENTASI HASIL KELOMPOK

Bahan presentasi 5–7 menit:

| Bagian | Durasi | Isi (sumber di laporan ini) |
|---|---|---|
| Feature | ±1 menit | Daftar produk per UMKM, `GET /api/products/umkm/:umkm_id` (Bagian V-A) |
| Data Flow | ±1 menit | `/produk` → `products.js` → `main.go` → `product.go` → GORM → tabel `products` (V-B) |
| Code Review | ±1 menit | `Where("umkm_id = ? AND status != ?", …)`: parameterized; tetapi tanpa validasi dan `err.Error()` ke klien (V-C) |
| Security Test | ±1 menit | `'` dan `' OR '1'='1' --` → 500 + error PostgreSQL bocor; filter tidak terlewati; log DB: teks SQL tetap, error terjadi saat pengikatan `$1` (V-E, screenshot 07) |
| Mitigation | ±1 menit | `ParseUint` + pesan error generik (VIII) |
| Retesting | ±1 menit | Normal (`umkm_id=1`) tetap 4 produk (`putaran2_after.json`); payload → 400 (screenshot 08); query ke DB 6 → 2 kali (IX) |

**Jawaban pertanyaan utama — "Apakah input pengguna pada fitur aplikasi kami dapat mengubah struktur SQL?"**
**Tidak.** Query memakai parameterized query (GORM → prepared statement pgx). Log PostgreSQL menunjukkan teks SQL tidak berubah dan payload memicu error saat pengikatan parameter `$1`, sehingga disimpulkan payload diperlakukan sebagai nilai parameter. Satu kelemahan terkait, yaitu kebocoran pesan error database, ditemukan dan sudah diperbaiki.

---

## XV. RUBRIK PENILAIAN PRAKTIKUM

Pemetaan aspek rubrik ke bagian laporan (bukan penilaian mandiri):

| Aspek Penilaian | Bobot | Dibahas di |
|---|---|---|
| Identifikasi fitur & data flow | 15% | V-A, V-B |
| Analisis source code | 20% | V-C |
| Baseline & security testing | 20% | V-D, V-E, screenshot 06–07, 13–14 |
| Analisis kerentanan / root cause | 15% | VI, VII |
| Mitigasi / pembuktian aman | 15% | VIII |
| Retesting | 10% | IX, X, screenshot 08, 15–16 |
| Dokumentasi & bukti | 5% | XII, folder `tests/ksi/` |

---

## XVI. CHECKLIST SEBELUM PENGUMPULAN

- ☐ Identitas kelompok
- ☑ Fitur yang diuji
- ☑ Data flow
- ☑ Source code awal
- ☑ Klasifikasi query
- ☑ Baseline Positive Test
- ☑ Baseline Negative Test
- ☑ Security Test
- ☑ Analisis hasil
- ☑ Root Cause Analysis
- ☑ Mitigasi / pembuktian implementasi aman
- ☑ Source code akhir
- ☑ Retesting
- ☑ Screenshot bukti
- ☑ Ringkasan hasil audit
- ☑ Kesimpulan

Mahasiswa Praktikan: ______________________________
Dosen / Asisten: ______________________________

---

## KESIMPULAN

Fitur daftar produk per UMKM pada Savora tidak rentan SQL injection karena query dibangun dengan parameterized query melalui GORM, yang dijalankan sebagai prepared statement. Pengujian terkontrol dengan payload non-destruktif dari modul (`'` dan `' OR '1'='1' --`) serta uji tambahan (time-based `pg_sleep` dan kutip mentah) tidak mengubah struktur query, seperti terlihat di log PostgreSQL. Ditemukan satu kelemahan terkait, yaitu kebocoran pesan error database ke klien (CWE-209), akibat tidak adanya validasi tipe `umkm_id` dan pengiriman `err.Error()` mentah. Kelemahan ini diperbaiki dengan validasi `strconv.ParseUint` dan pesan error generik. Retest dengan input yang sama membuktikan payload kini ditolak sebelum menyentuh database, sementara fungsi normal tetap bekerja.

---

# LAMPIRAN — Fitur tambahan yang diaudit (ringkas)

Ketiga fitur di bawah diaudit dengan langkah dan test case yang sama (TC-01 s.d. TC-05, serta TC-06 untuk C). Hasil sebelum dan sesudah perbaikan **identik**, karena kode A–C tidak diubah. Data lengkap: `tests/ksi/putaran2_before.json`, `putaran2_after.json`, dan log database `putaran2_db_log_*.txt`.

Ada dua putaran uji. **Putaran 1** memakai database berisi seeder bawaan saja (tanpa order dan ulasan): file `putaran1_*`. **Putaran 2** memakai seeder + data dummy praktikum `tests/ksi/data_dummy_fitur_c.sql` (1 UMKM pembanding, 9 order, 7 ulasan), sehingga jumlah record fitur C bermakna: file `putaran2_*`. Fixture `tests/ksi/data_dummy_ui.sql` (data untuk akun UMKM yang login, dipakai screenshot halaman) kemungkinan besar baru dimuat setelah putaran 2 (lihat catatan kondisi database di Bagian V-D). Data dummy hanya dimasukkan ke database uji, tidak ke seeder maupun kode aplikasi.

## Lampiran A — Login (`POST /api/auth/login`)

- **Kode**: `handlers/auth.go : LoginHandler` → `database.DB.Where("email = ?", req.Email).First(&user)`; password dicek dengan bcrypt di aplikasi, tidak masuk SQL.
- **Klasifikasi**: ORM GORM, parameterized / prepared statement. Pola SQL + INPUT + SQL: **Tidak**.

| ID | Input (email / password) | Sebelum = Sesudah | Status |
|---|---|---|---|
| A-TC-01 | `admin@savora.com` / (kata sandi akun seeder) | 200, token diterbitkan (1 sesi) | PASS |
| A-TC-02 | `tidakada@savora.com` / (kata sandi akun seeder) | 401 "Kata sandi/email salah" | PASS |
| A-TC-03 | `'` / `'` | 401, tanpa SQL error | PASS |
| A-TC-04 | `' OR '1'='1' --` / sama | 401, token tidak diterbitkan (0 sesi) | PASS |
| A-TC-05 | `admin@savora.com' --` / `x` | 401, tidak bypass | PASS |

Log database A-TC-04: `SELECT * FROM "users" WHERE email = $1 … LIMIT $2` dengan `$1 = ''' OR ''1''=''1'' --'`, artinya payload menjadi nilai parameter.

Screenshot: `01_login_form_normal.png`, `02_login_hasil_normal.png` (login normal berhasil), `03_login_form_payload.png`, `04_login_hasil_payload.png`, `05_login_request_payload_penuh_API.png`. Screenshot 01/02 memakai akun `umkm@savora.com` (terlihat di kolom email screenshot 01; `ambil_screenshot.cjs` baris 120), sehingga screenshot 02 menampilkan dashboard akun UMKM ("Halo, UMKM SavePlate"), sedangkan A-TC-01 di tabel dan di `putaran*.json` memakai `admin@savora.com`. Jadi screenshot 01/02 menunjukkan login normal lewat UI, bukan rekaman input A-TC-01. Tanggal "Kamis, 9 Juli 2026" di screenshot 02 adalah teks statis bawaan tampilan (`frontend/src/app/dashboard/page.js` baris 118, `subtitle="Kamis, 9 Juli 2026"`), bukan tanggal pengujian (6 Desember 2026). Kolom email di halaman `/login` bertipe `type="email"`, sehingga browser menolak payload modul sebelum dikirim. Validasi ini hanya di sisi klien dan bisa dilewati, jadi di UI dipakai varian yang lolos validasi HTML5 (`'or'1'='1'--@x.com`), sedangkan payload modul utuh dikirim langsung ke API (screenshot 05).

**Status**: Secure Implementation. Tidak perlu mitigasi.

## Lampiran B — Pencarian user oleh admin (`GET /api/admin/users?search=`)

- **Kode**: `handlers/admin.go : GetUsersHandler` → `Where("name ILIKE ? OR email ILIKE ?", "%"+s+"%", "%"+s+"%")`. Konkatenasi `"%"+s+"%"` hanya membentuk **nilai parameter**, bukan teks SQL.
- **Klasifikasi**: ORM GORM, parameterized. Pola SQL + INPUT + SQL: **Tidak**.
- **Kesesuaian dengan saran modul:** fitur B **bukan** fitur pencarian yang paling sesuai dengan saran modul. Rinciannya:
  - Halaman admin yang ada di menu, `/admin/customers`, memanggil endpoint ini **tanpa** parameter `search` (hanya `role` dan `status`); kotak pencarian di halaman itu memfilter daftar user **di browser**, jadi kata kuncinya tidak sampai ke database.
  - Parameter `search` hanya dikirim ke server oleh halaman `/admin/moderasi` (`frontend/src/app/admin/moderasi/page.js`), yang **tidak tertaut di menu sidebar admin** dan hanya bisa dibuka dengan mengetik URL-nya.
  - Karena itu pengujian B dilakukan dengan memanggil API langsung memakai token admin.

| ID | Input `search` | Jumlah record (sebelum = sesudah) | Status |
|---|---|---|---|
| B-REF | (tanpa filter) | 6 user (putaran 1: 5) | referensi |
| B-TC-01 | `admin` | 1 | PASS |
| B-TC-02 | `tidakada` | 0 | PASS |
| B-TC-03 | `'` | 0, tanpa SQL error | PASS |
| B-TC-04 | `' OR '1'='1' --` | 0 (bukan 6) | PASS |
| B-TC-05 | `x%' OR 1=1 --` | 0 | PASS |

Log database B-TC-04: `WHERE name ILIKE $1 OR email ILIKE $2` dengan `$1 = '%'' OR ''1''=''1'' --%'`.

Screenshot: `11_admin_users_halaman.png` (halaman admin `/admin/customers`, yang memanggil endpoint ini tanpa `search`), `12_admin_users_request_payload.png` (rekaman request API B-REF, B-TC-01, B-TC-04).

**Status**: Secure Implementation. Catatan: `search=%` mengembalikan semua user karena `%` adalah wildcard `LIKE` (tidak terekam dalam file bukti; input `search=%` tidak ada di `sqli_test.py`, JSON, maupun log putaran). Ini bukan SQL injection (tetap parameter) dan endpoint khusus admin, tetapi `%`/`_` sebaiknya di-*escape* jika pencarian dibuka ke publik.

**Pencarian lain yang belum diuji:** `GET /api/admin/products?search=` (`handlers/admin.go : GetProductsHandler`), dikirim oleh halaman `/admin/moderasi-listing` yang tertaut di menu sidebar admin. Dari pembacaan kode, `search` masuk lewat placeholder terparameterisasi (`ILIKE ?`), tetapi tidak ada pengujian dinamis untuk endpoint ini: **belum diuji**.

**Di luar lingkup:** handler tersebut merujuk kolom `umkm_profiles.business_name`, sedangkan model `UMKMProfile` memakai field `NamaBisnis` (`json:"nama_bisnis"`, `models/umkm.go`). Belum diverifikasi apakah endpoint error karena perbedaan nama ini.

## Lampiran C — Insight UMKM (`GET /api/analytics/insight/:umkm_id`, raw SQL)

- **Kode**: `handlers/analytics.go : GetUmkmInsight`, memakai GORM dan `db.Raw(` … `WHERE r.target_id = ? AND r.created_at > ? AND rk.level = ?` … `, umkmID, …)`. Teks raw SQL berupa literal konstan; `umkmID` dikirim sebagai argumen.
- **Klasifikasi**: Raw SQL **terparameterisasi** + ORM. Pola SQL + INPUT + SQL: **Tidak**.

**Tabel jumlah record (putaran 2, dengan data dummy) — sebelum = sesudah:**

| ID | Input `umkm_id` | Pendapatan | Unit terjual | Jumlah ulasan | Rating | Produk terlaris | Status |
|---|---|---|---|---|---|---|---|
| C-TC-01 | `1` (normal) | 207.000 | 12 | 4 | 4,5 | 3 | PASS |
| C-TC-02 | `999` | 0 | 0 | 0 | 0 | 0 | PASS |
| C-TC-03 | `'` | 0 | 0 | 0 | 0 | 0 | PASS |
| C-TC-04 | `' OR '1'='1' --` | 0 | 0 | 0 | 0 | 0 | PASS |
| C-TC-05 | `1;SELECT pg_sleep(3)--` | 0 (0,01 detik, tanpa jeda) | 0 | 0 | 0 | 0 | PASS |
| C-TC-06 | `1'OR'1'='1'--` (kutip mentah) | 0 | 0 | 0 | 0 | 0 | PASS |
| *Jika filter bobol (hasil hitung, tidak diukur)* | — | *507.000* | *24* | *7* | — | — | — |

Baris "jika filter bobol" adalah **hasil hitung dari fixture `data_dummy_fitur_c.sql`, tidak diukur**, untuk kondisi database putaran 2 (seeder + fixture fitur C, tanpa `data_dummy_ui.sql`; sama dengan dasar angka 6 produk di Bagian V-D). Cara hitung: jumlahkan order yang dihitung insight (COMPLETED + PAID + `completed_at` terisi): UMKM 1 = order 1–5 = 45.000 + 30.000 + 100.000 + 12.000 + 20.000 = 207.000 (3 + 2 + 5 + 1 + 1 = 12 unit); UMKM 2 = order 7–9 = 100.000 + 150.000 + 50.000 = 300.000 (4 + 6 + 2 = 12 unit); ulasan 4 + 3 = 7. Total 507.000 / 24 unit / 7 ulasan. Setelah `data_dummy_ui.sql` dimuat (kemungkinan besar sesudah putaran 2), fixture itu menyalin order 1–5 dan ulasan 1–4 ke UMKM 3, sehingga angka hitungnya menjadi 507.000 + 207.000 = 714.000 / 24 + 12 = 36 unit / 7 + 4 = 11 ulasan (juga hasil hitung, tidak diukur).

Pembanding: UMKM 2 (data dummy) bernilai 300.000 / 12 unit / 3 ulasan / rating 1,7 (nilai harapan menurut komentar `data_dummy_fitur_c.sql` baris 9; tidak ada request uji ke UMKM 2, jadi tidak diukur). Order berstatus CANCELLED (75.000) tidak ikut terhitung. Pada putaran 1 (tanpa order/ulasan) semua kasus bernilai 0, sehingga TC-01 dan TC-04 tidak bisa dibedakan; inilah alasan putaran 2 dibuat.

**Penting:** angka 0 pada C-TC-03 s.d. C-TC-06 terjadi karena nilai payload gagal dikonversi ke `bigint` di database, lalu handler **mengabaikan error itu diam-diam** dan mengembalikan insight kosong (HTTP 200). Jadi angka 0 sendiri bukan bukti aman. Buktinya adalah log database: teks raw SQL tetap `WHERE r.target_id = $1 …` dan error terjadi saat pengikatan parameter `$1` (nilainya tidak ditampilkan di log, hanya `'...'`):
```
ERROR:  invalid input syntax for type bigint: "%27%20OR%20%271%27%3D%271%27%20--"
CONTEXT:  unnamed portal parameter $1 = '...'
```
Satu request payload memicu ±8 query gagal (32 error untuk C-TC-03 s.d. 06 di `putaran2_db_log_after.txt`). Error ini tidak terlihat oleh klien, tetapi membuang resource database.

Screenshot: `09_analitik_halaman.png` (halaman `/analitik` akun UMKM; data diambil dari endpoint ini melalui fixture `tests/ksi/data_dummy_ui.sql`), `10_analitik_request_payload.png` (rekaman request C-TC-01, C-TC-04, C-TC-06). Beberapa elemen halaman (persentase pertumbuhan, label bulan) adalah nilai statis tampilan. Label "Juni 2025" di screenshot 09 adalah nilai awal filter tanggal (`frontend/src/app/analitik/page.js` baris 28, `useState("Juni 2025")`), bukan tanggal pengujian.

Catatan screenshot 10: label di bagian atas gambar, "Jika filter bobol: revenue 507000 / unit 24 / review 7 (gabungan UMKM 1+2)", sesuai kondisi database putaran 2. Screenshot ini diambil 20:11:08, saat `data_dummy_ui.sql` kemungkinan besar sudah dimuat (screenshot 09, 20:11:07, sudah menampilkan data UMKM 3). Pada kondisi itu angka hitung "jika bobol" adalah 714.000 / 36 / 11 (gabungan UMKM 1+2+3), jadi label tersebut kemungkinan tidak cocok dengan isi database saat screenshot diambil. Isi request/respons yang terekam (C-TC-01 = 207.000 / 12 / 4; payload = 0) tidak terpengaruh. Gambar tidak diubah.

**Status**: Secure Implementation. Rekomendasi (tidak dikerjakan): validasi `umkm_id` dengan `ParseUint` seperti fitur D, agar input tidak valid langsung ditolak.

---

## Catatan tambahan (di luar ruang lingkup LKM)

1. **Test suite bawaan memakai `../.env` (bukan bagian dari pengujian SQL Injection).** `handlers/*_test.go` memanggil `godotenv.Load("../.env")` lalu `ConnectDB()`, sehingga `go test` terhubung ke database yang ditunjuk `DATABASE_URL` di `backend/.env`, bukan ke database dummy praktikum. Selama praktikum, satu kali `go test ./handlers/` sempat dijalankan (tidak terekam dalam file bukti). Keluarannya tidak ada di file bukti, sehingga hasil koneksinya dan ada tidaknya data yang tersentuh tidak terekam. Percobaan ini tidak dipakai sebagai bukti; seluruh pengujian SQL Injection dalam laporan ini memakai database dummy `savora-ksi-db` (Bagian II). Rekomendasi: arahkan test ke database test terpisah.
2. **Kredensial di history git.** `backend/.env` pernah ter-commit (kemudian dihapus pada commit berikutnya), sehingga kredensial lama masih ada di history. Rekomendasi: rotasi kredensial tersebut.
3. **Server mendengarkan semua antarmuka jaringan.** `main.go` memakai `app.Listen(":" + port)`, sehingga API selama praktikum dapat dijangkau dari jaringan lokal, bukan hanya `127.0.0.1`. Rekomendasi untuk lingkungan pengembangan: `app.Listen("127.0.0.1:" + port)`.
4. **ID akun dan ID UMKM tidak cocok (temuan, di luar lingkup).** Frontend mengirim `getUser().id` (= `users.id` akun login) sebagai `umkm_id` (`frontend/src/lib/products.js`, fungsi `fetchUMKMProducts`; `frontend/src/app/produk/page.js` memanggilnya dengan `getUser()?.id`). Data seeder terikat ke `umkm_profiles.id` (`backend/cmd/seed/main.go`: `UmkmID: umkmProfile.ID`). Untuk akun seeder `umkm@savora.com`, `users.id` = 3 sedangkan `umkm_profiles.id` = 1 (sesuai komentar `tests/ksi/data_dummy_ui.sql` baris 1–3 dan request `/api/products/umkm/3` di screenshot 08). `frontend/src/app/analitik/page.js` juga memakai `getUser()?.id`. Karena itu halaman `/produk` dan `/analitik` baru menampilkan data dari database setelah fixture menyalin data ke ID 3 (tanpa fixture: kosong atau data demo, menurut komentar fixture; tidak diuji ulang). Temuan ini dicatat saja dan tidak diperbaiki dalam praktikum ini.

## Cara reproduksi

1. Jalankan PostgreSQL dummy (`savora-ksi-db`, port 55432), isi dengan `cmd/seed`, lalu `tests/ksi/data_dummy_fitur_c.sql` dan `tests/ksi/data_dummy_ui.sql`.
2. Jalankan backend dengan env database dummy (tanpa `.env` dan tanpa `DATABASE_URL`) di port 3901.
3. `python3 -I tests/ksi/sqli_test.py <file-output>.json`, misalnya `tests/ksi/putaran2_before.json` (API versi asli) lalu `tests/ksi/putaran2_after.json` (API setelah perbaikan). File putaran yang tersimpan di `tests/ksi/`: `putaran1_before_tanpa_data.json`, `putaran1_after_tanpa_data.json`, `putaran2_before.json`, `putaran2_after.json`. Catatan: `sqli_test.py` versi sekarang memuat C-TC-06 dan D-TC-06 (23 kasus, sama dengan file putaran 2), sedangkan file putaran 1 hanya berisi 21 kasus tanpa TC-06. Jadi file putaran 1 tidak bisa dibuat ulang persis dengan skrip versi sekarang.
4. Screenshot: jalankan frontend di `127.0.0.1:3900` dengan `NEXT_PUBLIC_API_BASE_URL` diarahkan ke API lokal port 3901, lalu `node tests/ksi/ambil_screenshot.cjs <before|after> <sha256-binary-API>` (`before` hanya untuk screenshot 07, saat API versi asli yang berjalan).
5. Screenshot 13–16: jalankan API versi asli di port 3901, lalu `node tests/ksi/ambil_screenshot.cjs before2 <sha256-binary-API>` (13, 14); ganti ke API versi perbaikan, lalu `node tests/ksi/ambil_screenshot.cjs after2 <sha256-binary-API>` (15, 16). Frontend tidak diperlukan. Jika `frontend/node_modules` belum terpasang, arahkan `PW_CORE` ke folder `playwright-core` yang ada.
