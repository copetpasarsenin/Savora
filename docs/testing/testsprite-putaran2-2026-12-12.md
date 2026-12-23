# Laporan Uji E2E Savora — TestSprite, Putaran 2 (UMKM + tes ulang keranjang/checkout)

## 1️⃣ Document Metadata

| | |
|---|---|
| Proyek | Savora, branch `chore/rebrand-saveplate-xendit`, HEAD `2435e16` (sudah termasuk `b4e5b5a` tombol keranjang kartu dan perbaikan race lintas-tab keranjang) |
| Tanggal | 2026-12-12, 10:54–12:00 WIB |
| Lingkungan | `backend/scripts/dev/run-local.sh`: frontend Next.js **dev** `http://localhost:3000`, backend Go `http://localhost:3001`, DB lokal `127.0.0.1:5433` (container `savora-local-db`), `PAYMENT_MODE=dev` |
| Alat | TestSprite MCP (`testsprite_check_account_info`, `testsprite_generate_code_and_execute`), curl, psql, browser bawaan aplikasi (zona `Asia/Jakarta`) untuk verifikasi manual |
| Kredit TestSprite | 120,2 → **112,7** |
| Tidak disentuh | URL Supabase/produksi, `backend/.env`, isi `~/.savora-local` selain token webhook dev yang dibaca langsung di shell, folder backup |
| Perubahan kode | Tidak ada. Tidak ada commit/push |

### Cara menangani dua peran (UMKM dan customer)

`testsprite_tests/tmp/config.json` hanya menyimpan satu `loginUser`/`loginPassword`, jadi pengujian dibagi menjadi beberapa batch. Login di config diganti sebelum tiap batch, lalu dipulihkan di akhir.

| Batch | Login di config | Tes | Catatan |
|---|---|---|---|
| A (UMKM) | akun uji `e2e-ts-umkm@savora.test` (UMKM, APPROVED lewat SQL lokal) | TC023–TC033 (11) | selesai normal |
| B (customer) | akun uji `e2e-ts-cust@savora.test` (lewat `/api/auth/register`) | TC010, TC005, TC003, TC034 (4) | tunnel tidak stabil (`read ETIMEDOUT`, 502/504 dari server TestSprite) |
| C (customer) | akun demo `richard@gmail.com` | TC010, TC005, TC003 | gagal start: "Execution environment is not found" karena proses batch B saya hentikan di perintah yang sama. Tidak ada tes yang jalan |
| D (customer, ulang) | akun demo `richard@gmail.com` | TC010, TC005, TC003 (3) | selesai normal, atas permintaan memakai akun demo |

Total tes yang dieksekusi: 11 + 4 + 3 = 18 (batas 15 per eksekusi di dev server tetap dipatuhi). Akun demo `umkm@savora.com` hanya dicek (UMKM / ACTIVE / APPROVED) dan tidak dipakai, karena tidak ada tes UMKM yang perlu diulang. Akun demo tidak diubah.

## 2️⃣ Requirement Validation Summary

### Ringkasan

| Kelompok | Tes TestSprite | Hasil TestSprite | Hasil akhir setelah verifikasi lokal |
|---|---|---|---|
| A. UMKM produk (cakupan 1–6) | TC023–TC027 + uji manual #2 | 4 ✅, 1 ❌ | 6/6 perilaku sesuai |
| B. UMKM pesanan (cakupan 7–8) | TC028, TC029 | 1 ✅, 1 ❌ | 2/2 perilaku sesuai |
| C. Tes ulang putaran 1 (cakupan 9–11) | TC010, TC005, TC003 | 3 ✅ (batch D) | 3/3 sesuai. Bug putaran 1 (F1 label ikon keranjang) sudah tertutup |
| Negatif UMKM / akses | TC030–TC034 | 4 ✅, 1 ⛔ BLOCKED | 5/5 sesuai, tetapi TC034 mengungkap bug login (B-1) |

**Final TestSprite (15 tes unik, hasil terakhir per tes):** 12 ✅, 2 ❌, 1 ⛔. Tidak ada kegagalan yang berasal dari fitur yang diuji. Dua ❌ berasal dari tes (zona waktu, langkah tidak diselesaikan agen) dan ⛔ berasal dari lingkungan. Dari pengujian ini muncul **1 bug aplikasi baru prioritas tinggi** (B-1) dan 1 temuan aksesibilitas (B-2).

### Rincian per tes

Tautan dashboard: `https://www.testsprite.com/dashboard-v3/o/68a8bffc-1c13-55fd-a411-6d129c3ce35e/projects/mcp/b26089b5-a60a-52da-9c54-2247be48fa1e/test/<id>`

| # | ID | Skenario | TestSprite | Verifikasi lokal | Akhir | Test id |
|---|---|---|---|---|---|---|
| 1 | TC023 | Tambah reguler: toggle default aktif + teks bantuan; min > rescue → error di bawah field; bantuan "minimal 15 menit" | ❌ (agen berhenti di tengah) | browser: semua langkah lulus | ✅ | `ea824444-fcb5-4aea-bf6b-7565ced815a0` |
| 2 | — | 422 `INVALID_MIN_PRICE` dari server → pesan di bawah field min_price | tidak dijalankan (lihat catatan) | curl + browser (race data) lulus | ✅ | — |
| 3 | TC024 | Mystery box: toggle + Harga Minimum tersedia; min > rescue → error | ✅ | — | ✅ ⚠️ dangkal | `d7620e2e-299b-4958-a3c1-082b602e6ca3` |
| 4 | TC025 | Edit produk lama (min_price 0, dinamis aktif), hanya ubah stok 5→7 | ✅ | DB: stok 7, rescue 20000, min 0 | ✅ | `afa0046d-46f2-49fc-9fbf-2f35b50b4f6f` |
| 5 | TC026 | Edit stok 3→0 | ✅ | DB: stok 0 | ✅ | `8f47d53a-7264-4cef-9c92-d793f2d43482` |
| 6 | TC027 | Matikan harga dinamis → marketplace = rescue_price | ✅ | DB `dynamic_pricing_enabled=f`. API `pricing.unit_price` 20000 (sebelumnya 15000, tier Moderate) | ✅ | `2d8e81fa-9521-4106-b5cf-4fd8ef41cfc6` |
| 7 | TC028 | Kolom WAKTU PICKUP: PAID = batas ambil order, belum bayar = "-" | ❌ | browser WIB: #37 "16.54 / 12 Des 2026", #38 "-" | ✅ | `33399b86-d4b7-4d05-90c3-b5848cf3423d` |
| 8 | TC029 | Order PAID #39 → Siapkan → kode pickup benar → Selesai | ✅ | DB: #39 `COMPLETED`, `completed_at` terisi | ✅ | `9992ce19-f6e6-4bd9-b7a2-d3e5cb16d948` |
| 9 | TC010 | Ikon keranjang kartu menambah item tanpa pindah halaman; guest → login menggabung | ✅ (D); batch B: ❌ timeout | browser: lulus | ✅ ⚠️ dangkal | `22ebf5e8-9ad9-4eb8-949a-3a7d50520311` |
| 10 | TC005 | Tambah item, buka /cart dari ikon header, reload → item tetap ada | ✅ (D); batch B: ⛔ | browser: lulus | ✅ ⚠️ dangkal | `01afd506-dd76-4c22-892b-1203622e89d5` |
| 11 | TC003 | Checkout → halaman bayar pending "Menunggu Pembayaran" (tanpa "Ambil sebelum") | ✅ (D); batch B: ✅ **palsu** | browser: order #42 lulus; DB: order #43 (batch D) `PAYMENT_PENDING` | ✅ | `69e5d7be-5fc6-4124-b09f-79af7120a097` |
| N1 | TC030 | Produk lama (min kosong, dinamis aktif): ubah rescue → error "Harga minimum wajib diisi dan lebih dari 0.", tidak tersimpan | ✅ | DB: rescue tetap 20000 | ✅ | `74d2a755-e032-4dc1-b8d5-ecea34220f90` |
| N2 | TC031 | Kode pickup salah → error, order tidak selesai | ✅ | DB: #40 tetap `READY_FOR_PICKUP` | ✅ | `d0b8a0c2-412b-43d9-b323-7fb3720b49f0` |
| N3 | TC032 | Order belum bayar tidak bisa "Siapkan Pesanan" | ✅ | DB: #41 tidak pernah `READY_FOR_PICKUP`. Backend memakai `validTransitions` | ✅ | `5eae86ff-c524-4180-a673-2a9c95b0b1e8` |
| N4 | TC033 | Batas ambil melewati kedaluwarsa → error, tombol nonaktif | ✅ | — | ✅ ⚠️ dangkal | `12d341f9-cd8d-4acc-beb4-f5c6902c226b` |
| N5 | TC034 | Customer membuka /produk → dialihkan | ⛔ (login tidak tembus) | browser: dialihkan ke `/`. curl: `PUT /api/products/29` dan `POST /api/orders/40/validate-pickup` dengan token customer → 403, DB tidak berubah | ✅ | `f7d32749-a01e-44d1-8606-6cf385847ddf` |

⚠️ dangkal = status lulus berasal dari penilai AI TestSprite saat eksekusi. Asersi di file `.py` yang diekspor berlabel "not verified — the export-time check could not be evaluated" atau hanya memeriksa bahwa URL ada (TC010: `assert current_url is not None`). Untuk tes yang mengubah data (TC025–TC027, TC029–TC032) status lulusnya dikuatkan oleh state DB. Untuk TC010/TC005/TC003 dikuatkan oleh verifikasi browser manual. TC024 dan TC033 hanya bergantung pada observasi agen dan tidak saya ulang manual.

### Kegagalan dan BLOCKED

#### K-1 — TC028: WAKTU PICKUP tampil "09.54", diharapkan "16.54"
- **Klasifikasi:** tes TestSprite keliru, dipicu lingkungan (zona waktu browser). **Bukan bug aplikasi.**
- **Prioritas:** rendah (lihat saran opsional B-3).
- **Langkah reproduksi:** login UMKM → `/pesanan` → baca kolom WAKTU PICKUP untuk #37/#39 (PAID) dan #38 (belum bayar).
- **Ekspektasi (instruksi tes):** "16.54 / 12 Des 2026" untuk PAID, "-" untuk belum bayar.
- **Hasil TestSprite:** #37 dan #39 "09.54 / 12 Des 2026", #38 "-".
- **Verifikasi lokal:** `orders.pickup_deadline` = 16:54:44 WIB = **09:54 UTC**. `created_at` = 10:55 WIB = 03:55 UTC. Browser TestSprite berjalan dalam UTC, dan `frontend/src/lib/orders.js:152-158` memformat dengan `toLocaleTimeString('id-ID')` tanpa `timeZone`. Jadi 09.54 adalah batas ambil yang benar dalam UTC, bukan waktu order dibuat. Di browser lokal (`Asia/Jakarta`) tampil "16.54 / 12 Des 2026" untuk #37 dan #40, "-" untuk #38 dan #41. Ekspektasi jam di instruksi tes saya tulis dalam WIB tanpa memperhitungkan zona browser cloud.

#### K-2 — TC023: status FAILED walau ringkasan agen "PASS"
- **Klasifikasi:** tes TestSprite tidak lengkap. Penyebabnya terkait temuan aksesibilitas B-2.
- **Prioritas:** rendah untuk tes. Temuan B-2 dibahas terpisah.
- **Apa yang terjadi:** agen memverifikasi toggle default, teks bantuan, error min > rescue, dan "minimal 15 menit". Agen tidak mencentang checklist "Jaminan Kualitas", tidak memeriksa tombol "Lanjut Penilaian", dan tidak mengubah min menjadi 15000, sehingga tes ditandai gagal.
- **Verifikasi lokal (browser):** nama "e2e-ts Tambah Reguler", harga normal 30000, rescue 20000, min 25000 → `[role=alert]` "Harga minimum tidak boleh melebihi harga rescue.". Checklist dicentang → tombol tetap **nonaktif**. Min diubah ke 15000 → alert hilang, tombol **aktif**. Klik pada teks checklist tidak mencentang, hanya kotak 16 px yang bisa diklik (B-2). Produk tidak dipublikasikan.

#### K-3 — TC034 (batch B): login tidak tembus, URL berisi email dan password
- **Klasifikasi:** BLOCKED karena lingkungan (dev server lambat lewat tunnel). Kejadian ini **mengungkap bug aplikasi B-1**.
- **Hasil TestSprite:** "The page remained at /login with email and password query parameters in the URL."
- **Verifikasi lokal:** lihat B-1. Perilaku yang diuji (customer dialihkan dari `/produk`) lulus manual dan backend menolak dengan 403.

#### K-4 — Batch B: TC010 ❌ timeout, TC005 ⛔, TC003 ✅ palsu
- **Klasifikasi:** lingkungan. Log tunnel mencatat `read ETIMEDOUT` serta 502/504 dari server TestSprite. Agen melihat marketplace "Tidak ada produk ditemukan" dan detail produk tertahan di placeholder.
- **TC003 batch B lulus palsu:** agen tidak pernah mengirim checkout. Tidak ada order baru di DB, dan asersi akhir yang diekspor hanya `assert current_url`. Status ini **tidak dihitung**. Hasil yang dipakai adalah batch D, dengan order #43 tercipta berstatus `PAYMENT_PENDING`.
- **Tindak lanjut yang sudah dilakukan:** batch D dengan akun demo dan instruksi "tunggu konten/hidrasi" berjalan bersih (0 `ETIMEDOUT`), dan ketiga tes lulus.

### Catatan tes #2 (422 INVALID_MIN_PRICE) — tidak dijalankan lewat TestSprite
Validasi klien tidak bisa dilewati dari UI. `minPriceError` (`frontend/src/lib/pricing.js:40`) sama dengan `ValidMinPrice` backend (`0 < min ≤ rescue`). Form tambah selalu mengirim `rescue_price` yang sama dengan yang divalidasi, dan input modal edit bertipe `number`. Karena itu 422 hanya bisa muncul bila data di server berubah setelah halaman dimuat. Slot TestSprite tidak dipakai untuk kasus ini.
- **curl:** `PUT /api/products/29 {"dynamic_pricing_enabled":true,"min_price":50000}` → `422 {"code":"INVALID_MIN_PRICE",...}`. `POST /api/products` dengan dinamis aktif dan min 0 → 422 yang sama. DB tidak berubah, dan produk "e2e-ts API 422" tidak tercipta.
- **Browser (race data):** modal Edit "e2e-ts Race MinPrice" dibuka (dinamis mati, min 15000, rescue 20000). Saat modal terbuka, `min_price` di DB diubah ke 50000. Toggle "Harga dinamis aktif" dicentang, lalu "Simpan Produk" diklik. Klien lolos validasi karena 15000 ≤ 20000 dan hanya mengirim flag. Server memakai min tersimpan 50000 → 422. Pesan server "Harga dinamis aktif: harga minimum wajib lebih dari 0 dan tidak melebihi harga rescue" tampil di bawah field Harga Minimum (`role=alert`) dan modal tetap terbuka. DB tetap `dynamic_pricing_enabled=f`. `min_price` lalu dikembalikan ke 15000.

## 3️⃣ Coverage & Matching Metrics

| Requirement | Tes | ✅ TestSprite | ❌/⛔ TestSprite | Sesuai setelah verifikasi |
|---|---|---|---|---|
| UMKM produk: harga dinamis, min_price, stok, toggle | 5 (+1 manual) | 4 | 1 | 6/6 |
| UMKM pesanan: WAKTU PICKUP, kode pickup | 2 | 1 | 1 | 2/2 |
| Keranjang & checkout (tes ulang putaran 1) | 3 | 3 | 0 | 3/3 |
| Negatif UMKM & kontrol akses | 5 | 4 | 1 | 5/5 |
| **Total** | **15 (+1 manual)** | **12 (80%)** | **3** | **16/16** |

Status kegagalan putaran 1:
- F1 (label ikon keranjang kartu): **tertutup**. Ikon kini menambah item tanpa pindah halaman, dan merge guest → akun lulus (TestSprite + manual).
- F2 (TC005 keranjang hilang): **tidak terulang**. Lulus di batch D dan manual, termasuk setelah reload.
- F3 (TC003 ekspektasi salah): **tertutup**. Halaman pending menampilkan "Menunggu Pembayaran" dan tidak menampilkan "Ambil sebelum", sesuai desain.

## 4️⃣ Key Gaps / Risks

### Bug / temuan aplikasi baru (tidak diperbaiki)

**B-1 — Form login mengirim password di URL bila disubmit sebelum hidrasi** · bug aplikasi · **prioritas tinggi**
- **Bukti:** HTML hasil SSR `GET /login` berisi `<form>` tanpa atribut `method`/`action`, sementara input punya `name="email"` dan `name="password"` (`frontend/src/app/(auth)/login/page.js:133,139,155`). Sebelum JavaScript terhidrasi, klik "Masuk" menjalankan submit native, yaitu **GET** `/login?email=…&password=…`. Ini persis yang terekam agen TestSprite di TC034.
- **Dampak:** password muncul di address bar, riwayat browser, log akses server/proxy/CDN, dan berpotensi di header Referer. Risikonya paling besar di jaringan lambat atau perangkat lemah, karena jendela sebelum hidrasi lebih panjang.
- **Reproduksi:** `curl -s http://localhost:3000/login | grep -o '<form[^>]*>'` → `<form>`. Di browser, perlambat jaringan (throttling) atau matikan JS, isi form, lalu klik Masuk. URL akan berisi kredensial.
- **Saran (tidak diterapkan):** tambahkan `method="post"` (dan `action` yang aman) pada form, dan/atau nonaktifkan tombol submit sampai komponen ter-mount. Periksa juga `register/page.js` yang memakai pola serupa.

**B-2 — Checklist "Jaminan Kualitas" di /produk/tambah tidak aksesibel** · bug aplikasi (aksesibilitas) · prioritas sedang
- `QualityChecklist` (`frontend/src/app/produk/tambah/page.js:782-794`) memakai `<div onClick>` di dalam `<label>` tanpa `<input>`, tanpa `role="checkbox"`, tanpa `tabindex`/`aria-checked`. Klik pada teks label tidak mencentang. Pengguna keyboard dan pembaca layar tidak bisa mencentangnya, padahal checklist ini wajib dicentang untuk melanjutkan. Agen TestSprite juga gagal menemukannya (K-2).
- Nit: teksnya masih "standar keamanan pangan **Lestari Market**", sisa merek lama di branch rebrand.

**B-3 — Jam di dashboard UMKM bergantung zona waktu perangkat** · saran · prioritas rendah
- `frontend/src/lib/orders.js` memformat `pickup_deadline`/`created_at` tanpa `timeZone`. Perangkat dengan zona selain WIB (laptop berzona UTC, atau UMKM di WITA/WIT) akan melihat jam berbeda. Bila jam harus selalu WIB, tambahkan `timeZone: 'Asia/Jakarta'`. Bila jam lokal perangkat memang diinginkan, cukup dicatat.

**B-4 — Pesan 422 dari race data membingungkan** · UX · prioritas rendah
- Pada skenario #2, field menampilkan 15000 (sah) sementara pesan menyatakan harga minimum tidak sah, karena server menilai nilai tersimpan 50000. Saran: setelah 422 `INVALID_MIN_PRICE` pada edit, muat ulang data produk ke modal supaya nilai yang ditampilkan sama dengan yang dinilai server.

### Risiko pengujian
1. **Asersi ekspor dangkal.** Hampir semua asersi `.py` berlabel "not verified", dan TC010 hanya memeriksa URL. TC003 batch B bahkan lulus tanpa checkout. Status TestSprite tidak bisa dipakai tanpa cek silang. Laporan ini menguatkan setiap kelulusan penting dengan DB atau browser.
2. **Zona waktu browser cloud = UTC.** Instruksi tes berikutnya yang menyebut jam harus ditulis relatif (misalnya "sama dengan pickup_deadline API dalam zona browser") atau memeriksa tanggal/menit saja.
3. **Dev server + tunnel.** Batch B terdampak `ETIMEDOUT`/502/504. Instruksi "tunggu konten, reload sekali, tunggu 8 detik sebelum login" di batch D efektif. Mode produksi (`npm run build && npm run start`) tetap disarankan untuk putaran admin.
4. **Order pending kedaluwarsa otomatis.** Order belum bayar #38, #41, #42 menjadi `EXPIRED` oleh scheduler saat tes berlangsung. TC028/TC032 sempat melihat status "Menunggu" sebelum kedaluwarsa. Tes berikutnya yang bergantung pada order pending perlu menyiapkan order sesaat sebelum eksekusi.

### Data uji yang diubah selama tes
- "e2e-ts Toggle Dinamis": `pickup_deadline` disegarkan ke +50 menit sesaat sebelum batch A, supaya harga dinamis aktif (15000 < rescue 20000) dan produk belum lewat batas ambil.
- "e2e-ts Race MinPrice": `min_price` diubah 15000 → 50000 lewat SQL saat modal edit terbuka (uji #2), lalu dikembalikan ke 15000.
- Order #37, #39, #40 ditandai PAID lewat webhook dev (`POST /api/payments/xendit-webhook` dengan token dari `~/.savora-local/dev_callback_token`, dibaca di shell). Tidak ada loop SQL latar seperti di putaran 1.

## Data uji, pembersihan, dan config

**Data yang dibuat:** 2 users e2e-ts (UMKM id 272, customer id 273), 1 umkm_profiles, 2 customer_profiles (otomatis dari register), 7 products (id 26–32, semua "e2e-ts …"), 7 orders (#37–#43, termasuk #42 dari uji manual dan #43 dari batch D milik `richard@gmail.com` pada produk e2e-ts), 7 payments, 3 payment_logs, 3 platform_revenue. Keranjang hanya tersimpan di localStorage browser, tidak ada tabel keranjang. Dihapus dalam satu transaksi dengan pengecekan jumlah baris per tabel. Akun demo tidak dihapus atau diubah.

Jumlah baris seluruh tabel `public`, sebelum tes vs sesudah pembersihan:

| Tabel | Sebelum | Sesudah | |
|---|---|---|---|
| ad_metrics | 0 | 0 | ✅ |
| advertisements | 6 | 6 | ✅ |
| app_settings | 1 | 1 | ✅ |
| audit_logs | 10 | 10 | ✅ |
| customer_profiles | 7 | 7 | ✅ |
| donation_history | 0 | 0 | ✅ |
| donation_offers | 0 | 0 | ✅ |
| help_tickets | 1 | 1 | ✅ |
| keyword_scores | 1 | 1 | ✅ |
| mitra_donasi_profiles | 2 | 2 | ✅ |
| mitra_pengolah_applications | 1 | 1 | ✅ |
| notifications | 0 | 0 | ✅ |
| order_items | 0 | 0 | ✅ |
| orders | 17 | 17 | ✅ |
| payment_logs | 8 | 8 | ✅ |
| payments | 11 | 11 | ✅ |
| platform_revenue | 12 | 12 | ✅ |
| platform_revenues | 0 | 0 | ✅ |
| products | 14 | 14 | ✅ |
| review_keywords | 6 | 6 | ✅ |
| reviews | 3 | 3 | ✅ |
| umkm_profiles | 5 | 5 | ✅ |
| users | 25 | 25 | ✅ |
| waste_logs | 13 | 13 | ✅ |

Cek tambahan: `users` dengan email `e2e-ts%` = 0, `products` bernama `e2e-ts%` = 0. Akun demo tetap: `umkm@savora.com` UMKM/ACTIVE/APPROVED, `richard@gmail.com` CUSTOMER/ACTIVE, `admin@savora.com` ADMIN/ACTIVE. localStorage browser verifikasi lokal sudah dikosongkan.

**config.json:** login asli (`richard@gmail.com`) dicatat dan file dicadangkan sebelum tes, diganti sementara per batch, lalu dipulihkan dari cadangan. Checksum sama dengan aslinya (`sha1 fd77423d2bc6…`).

**Password di file hasil:** semua password yang tersubstitusi (akun e2e-ts dan akun demo) diganti `{{LOGIN_PASSWORD}}` di 15 file: 14 file `TC0xx_*.py` dan `tmp/test_results.json`. Pemindaian ulang `testsprite_tests/` (selain `tmp/config.json`) tidak menemukan sisa.

**Perubahan lain di `testsprite_tests/` (folder diabaikan git):** `testsprite_frontend_test_plan.json` kini berisi kasus putaran 2 (TC023–TC034, serta TC003/TC005/TC010 versi baru). File `.py` hasil ekspor putaran 2 juga ditambahkan.
