# Laporan Uji E2E Savora — TestSprite, Putaran 1 (Alur 1–3)

## 1️⃣ Document Metadata

| | |
|---|---|
| Proyek | Savora (branch `chore/rebrand-saveplate-xendit`, HEAD `b97f531`) |
| Tanggal | 2026-12-12, 07:25–07:33 WIB (eksekusi tes) |
| Lingkungan | `run-local.sh --seed`: frontend Next.js **dev** `http://localhost:3000`, backend Go `http://localhost:3001`, DB lokal `127.0.0.1:5433`, `PAYMENT_MODE=dev` |
| Alat | TestSprite MCP: `testsprite_check_account_info`, `testsprite_bootstrap`, `testsprite_generate_code_summary`, `testsprite_generate_standardized_prd`, `testsprite_generate_frontend_test_plan`, `testsprite_generate_code_and_execute` |
| Cakupan | Alur 1–3. Alur 4 (UMKM) dan 5 (kontrak API) dijadwalkan untuk putaran 2 |
| Jumlah tes | 10 dari 22 rencana (batas 15 tes karena dev server); kredit 133,5 → 120,2 |
| Tidak disentuh | URL Supabase/produksi, `backend/.env`, `~/.savora-local` (selain membaca token webhook untuk curl lokal), folder backup |

## 2️⃣ Requirement Validation Summary

### Ringkasan per alur

| Alur | Tes | Hasil | Catatan |
|---|---|---|---|
| 1. Marketplace & detail | TC004, TC002 | ✅ 2/2 | Harga dinamis, harga coret, label "Segera berakhir", detail → checkout qty 2 |
| 2. Checkout customer | TC003, TC009, TC011, TC017, TC018 | ✅ 4/5, ❌ 1 | TC003 gagal karena instruksi tes keliru, bukan bug aplikasi |
| 3. Keranjang | TC008, TC005, TC010 | ✅ 1/3, ❌ 2 | TC010 dipicu label tombol yang menyesatkan; TC005 tidak bisa direproduksi |
| Tambahan: API checkout (curl) | 4 cek | ✅ 4/4 | 409 PRICE_CHANGED, 409 PICKUP_DEADLINE_PASSED, 404 PRODUCT_NOT_FOUND, 201 → webhook PAID 200 |

**Total TestSprite: 7/10 lulus (70%).** Setelah dianalisis, kegagalan yang berasal dari aplikasi hanya 1, yaitu label tombol (prioritas sedang). Dua kegagalan lain berasal dari tes atau lingkungan uji.

### Rincian per tes

| ID | Judul | Status | Dashboard |
|---|---|---|---|
| TC004 | Marketplace: harga & urgensi, buka detail | ✅ | [lihat](https://www.testsprite.com/dashboard-v3/o/68a8bffc-1c13-55fd-a411-6d129c3ce35e/projects/mcp/b26089b5-a60a-52da-9c54-2247be48fa1e/test/f039a545-bc06-4ba5-a4bf-f5f359eef7e0) |
| TC002 | Beli langsung dari detail (qty 2) | ✅ | [lihat](https://www.testsprite.com/dashboard-v3/o/68a8bffc-1c13-55fd-a411-6d129c3ce35e/projects/mcp/b26089b5-a60a-52da-9c54-2247be48fa1e/test/299a64c7-7f21-4852-9d89-a8bf1b6c96b8) |
| TC003 | Checkout sampai halaman status bayar | ❌ | [lihat](https://www.testsprite.com/dashboard-v3/o/68a8bffc-1c13-55fd-a411-6d129c3ce35e/projects/mcp/b26089b5-a60a-52da-9c54-2247be48fa1e/test/4129af69-903a-47c1-9ad8-1e37b5ff8352) |
| TC009 | Order PAID: "Pembayaran Berhasil!", kode pickup, "Ambil sebelum:" | ✅ | [lihat](https://www.testsprite.com/dashboard-v3/o/68a8bffc-1c13-55fd-a411-6d129c3ce35e/projects/mcp/b26089b5-a60a-52da-9c54-2247be48fa1e/test/30b4b18a-023c-4ca6-a254-5573f669d4d7) |
| TC011 | 409 PRICE_CHANGED → dialog → konfirmasi → halaman bayar (URL checkout langsung) | ✅ | [lihat](https://www.testsprite.com/dashboard-v3/o/68a8bffc-1c13-55fd-a411-6d129c3ce35e/projects/mcp/b26089b5-a60a-52da-9c54-2247be48fa1e/test/20ddf175-96b2-445a-a2af-90736a72a92e) |
| TC017 | 409 PRICE_CHANGED lewat marketplace → detail → beli | ✅ | [lihat](https://www.testsprite.com/dashboard-v3/o/68a8bffc-1c13-55fd-a411-6d129c3ce35e/projects/mcp/b26089b5-a60a-52da-9c54-2247be48fa1e/test/d090c68a-b05a-4de3-a1d8-a358d1ab7b3a) |
| TC018 | Produk lewat batas ambil → pesan tidak tersedia, tidak ke halaman bayar | ✅ | [lihat](https://www.testsprite.com/dashboard-v3/o/68a8bffc-1c13-55fd-a411-6d129c3ce35e/projects/mcp/b26089b5-a60a-52da-9c54-2247be48fa1e/test/748febb5-6156-48ab-a3f6-e88c3d528e43) |
| TC008 | Keranjang 2 item, checkout item 1, item 2 tetap | ✅ | [lihat](https://www.testsprite.com/dashboard-v3/o/68a8bffc-1c13-55fd-a411-6d129c3ce35e/projects/mcp/b26089b5-a60a-52da-9c54-2247be48fa1e/test/0f566325-9e4e-48b2-921b-8ba2d627b209) |
| TC005 | Tambah ke keranjang dari detail (qty 2) | ❌ | [lihat](https://www.testsprite.com/dashboard-v3/o/68a8bffc-1c13-55fd-a411-6d129c3ce35e/projects/mcp/b26089b5-a60a-52da-9c54-2247be48fa1e/test/4193b660-1352-444b-b8f8-8f5d76376230) |
| TC010 | Guest → login menggabung keranjang | ❌ | [lihat](https://www.testsprite.com/dashboard-v3/o/68a8bffc-1c13-55fd-a411-6d129c3ce35e/projects/mcp/b26089b5-a60a-52da-9c54-2247be48fa1e/test/63093316-74fe-47dd-a0e4-000b1054e719) |

### Kegagalan

#### F1 — TC010: keranjang akun "hilang" setelah login sebagai guest
- **Prioritas:** Sedang (UX/aksesibilitas; logika merge tidak bermasalah)
- **Dugaan penyebab:** bug aplikasi (label tombol menyesatkan), yang membuat langkah tes keliru.
- **Langkah reproduksi:** login customer → di beranda klik ikon keranjang pada kartu produk (`button.beranda-product-cart`, aria-label "Tambah ke keranjang") → logout → sebagai guest tambah "e2e-ts Sayur Statis" dari detail → login → buka `/cart`.
- **Ekspektasi:** keranjang berisi item akun dan item guest.
- **Hasil:** hanya "e2e-ts Sayur Statis" (1 item).
- **Analisis:** ikon keranjang di kartu beranda/marketplace **tidak menambah ke keranjang**. Tombol itu hanya `window.location.href = /marketplace/<id>` (`frontend/src/app/page.js:348-358`, `frontend/src/app/marketplace/page.js:710-720` dan `:913`), padahal aria-label-nya "Tambah ke keranjang". Agen TestSprite menganggap item akun sudah masuk, padahal belum pernah ditambahkan. Merge-nya sendiri sudah diverifikasi manual di browser lokal: akun berisi Kopi Keranjang, guest menambah Sayur Statis, lalu setelah login `saveplate_cart_user_<id>` berisi keduanya dan `saveplate_cart_guest` dibersihkan. Hasil itu sesuai `resolveNamespaceChange`/`mergeCarts` di `frontend/src/lib/cart.js`.
- **Saran (tanpa diterapkan):** pilih salah satu. Ganti label menjadi "Lihat detail", atau buat tombol itu benar-benar memanggil `addItem`. Setelah itu ulangi TC010.

#### F2 — TC005: item hilang dari keranjang setelah buka `/cart`
- **Prioritas:** Rendah, sampai bisa direproduksi
- **Dugaan penyebab:** lingkungan uji TestSprite (dev server/browser headless `--single-process`). Belum terbukti sebagai bug aplikasi.
- **Langkah tes:** guest → Marketplace → detail "e2e-ts Sayur Statis" → qty + dua kali → "Tambah ke Keranjang" → klik tautan keranjang di header (badge "2") tiga kali tanpa pindah halaman → `page.goto("/cart")`.
- **Ekspektasi:** `/cart` berisi Sayur Statis ×2.
- **Hasil:** toast "2 porsi e2e-ts Sayur Statis ditambahkan ke keranjang." muncul, badge menunjukkan 2, tetapi `/cart` menampilkan "Keranjang Anda kosong".
- **Reproduksi manual (browser lokal):** gagal direproduksi. Setelah klik "Tambah ke Keranjang", `saveplate_cart_guest` terisi dan tetap terisi setelah reload penuh `/cart`. Klik tautan header `/cart` juga berpindah halaman dengan normal. TC008 (lulus) menjalankan langkah serupa dan keranjangnya tetap ada.
- **Tindak lanjut:** tonton video TC005 di dashboard, terutama momen tiga klik header yang tidak berpindah halaman. Ulangi tes di mode produksi (`npm run build && npm run start`).

#### F3 — TC003: "Ambil sebelum:" tidak tampil di halaman pembayaran *pending*
- **Prioritas:** Rendah (keputusan produk)
- **Dugaan penyebab:** instruksi tes keliru. Instruksi tambahan untuk TestSprite meminta "Ambil sebelum:" di status pending, padahal teks itu hanya ada di `PaymentSuccessState` (`frontend/src/app/orders/[id]/pay/page.js:226-230`). `PaymentPendingState` (`:123`) memang tidak menampilkannya.
- **Langkah:** login → detail Sayur Statis → "Selamatkan Sekarang" → isi data → "Buat Pesanan & Lanjut Bayar".
- **Ekspektasi (versi instruksi):** halaman `/orders/33/pay` dengan "Ambil sebelum:".
- **Hasil:** "Menunggu Pembayaran", order 33, subtotal Rp15.000, fee Rp750, total Rp15.750. Teks "Ambil sebelum:" tidak ada.
- **Status terhadap kebutuhan asli:** sudah terpenuhi. Kebutuhannya adalah halaman pay **sukses** menampilkan "Ambil sebelum", dan itu lulus di TC009. Apakah status pending juga perlu menampilkan batas ambil adalah keputusan UX.

### Detail yang lulus
- **Alur 1:** "e2e-ts Nasi Dinamis" tampil dengan harga dinamis Rp16.000 (`pricing.unit_price`, tier Moderate, lebih rendah dari rescue Rp20.000) dan harga coret Rp30.000. "e2e-ts Roti Segera" tampil dalam jendela `closing_soon_at` dengan label "Segera berakhir", harga Rp9.000, harga coret Rp24.000. Detail `/marketplace/21` dibuka agen dan dinyatakan lulus. Catatan: asersi akhir yang diekspor di TC004 hanya "halaman detail terbuka". Pemeriksaan "chip tidak dobel" berasal dari observasi agen saat eksekusi, jadi sebaiknya dipastikan lewat video TC004.
- **Alur 2:** dialog "Harga produk berubah" muncul lalu dikonfirmasi lewat "Setuju & Buat Pesanan", kemudian diarahkan ke `/orders/ID/pay`. Ini berlaku untuk dua jalur masuk (TC011, TC017). Order PAID (order 32, ditandai lewat curl webhook dev) menampilkan "Pembayaran Berhasil!", kode pickup, dan "Ambil sebelum:" (TC009). Checkout `product_id` yang batas ambilnya lewat tetap di halaman checkout dan tidak membuat order (TC018).
- **Alur 3:** checkout "Checkout: e2e-ts Sayur Statis" dari keranjang 2 item. "e2e-ts Kopi Keranjang" tetap ada di keranjang (TC008).
- **API (curl lokal, akun e2e-ts):**
  - `expected_unit_price` 10000 < harga server 15000 → `409 {"code":"PRICE_CHANGED","unit_price":15000,"expected_unit_price":10000}`
  - produk batas ambil lewat → `409 PICKUP_DEADLINE_PASSED`
  - `product_id` 999999 → `404 PRODUCT_NOT_FOUND`
  - order valid → `201 PAYMENT_PENDING`, lalu webhook `{"id":"dev-32","status":"PAID"}` → `200`, `GET /api/orders/32` → `status: PAID`, `paid_at` terisi, `pickup_code` ada.

## 3️⃣ Coverage & Matching Metrics

| Requirement | Total | ✅ | ❌ |
|---|---|---|---|
| Marketplace & detail (harga dinamis, coret, chip, "Segera berakhir") | 2 | 2 | 0 |
| Checkout customer (sukses, PAID, 409 PRICE_CHANGED, batas ambil lewat) | 5 | 4 | 1 |
| Keranjang (tambah, checkout satu item, merge guest) | 3 | 1 | 2 |
| **Total TestSprite** | **10** | **7** | **3** |

Lulus 70%. Berdasarkan penyebab: 1 bug aplikasi (F1, label), 1 instruksi tes keliru (F3), 1 belum terbukti/lingkungan (F2).

Belum dicakup di putaran ini: alur 4 (UMKM: tambah/edit produk, toggle harga dinamis, 422 min_price, kolom WAKTU PICKUP) dan alur 5 (kontrak kode error API 400/404/409/422/502). Rencana TestSprite TC001, TC006, TC007, TC012–TC016, TC019–TC022 tidak dijalankan.

## 4️⃣ Key Gaps / Risks

1. **Data uji yang diubah selama tes.** Dua hal dilakukan agar skenario bisa diuji dari cloud. Pertama, "e2e-ts Harga Naik" dinaikkan Rp100 tiap 30 detik lewat SQL lokal supaya 409 PRICE_CHANGED bisa terpicu dari UI. Kedua, batas ambil "e2e-ts Roti Segera" terus disegarkan ke +14 menit supaya selalu berada dalam jendela "Segera berakhir". Lulusnya TC011/TC017 bergantung pada mekanisme ini, bukan pada perubahan harga yang alami.
2. **Dev server.** Next.js berjalan dalam mode dev, jadi dibatasi 15 tes dan kompilasi on-demand membuat halaman lambat. Log tunnel mencatat beberapa `Yamux ... without SYN`, `Tunnel tcp closed`, dan satu `read ETIMEDOUT`. Semua tes tetap selesai. F2 kemungkinan terkait kondisi ini.
3. **Asersi ekspor lemah.** Sebagian besar asersi di file `.py` hasil ekspor berlabel "not verified — export-time check could not be evaluated". Status lulus/gagal berasal dari agen saat eksekusi. Jika file `.py` dijalankan ulang secara mandiri, asersinya tidak setara dengan eksekusi agen.
4. **Kredensial di `testsprite_tests/tmp/config.json`.** File ini menyimpan `loginUser`/`loginPassword` bawaan TestSprite untuk akun lokal `richard@gmail.com`. Selama eksekusi, login diganti sementara ke akun e2e-ts lalu dikembalikan. Password akun e2e-ts yang tersubstitusi ke file `.py`/`test_results.json` sudah diganti dengan `{{LOGIN_PASSWORD}}`, dan akunnya sudah dihapus. Folder ini **tidak boleh dikomit**.
5. **`.gitignore` diubah otomatis oleh `testsprite_bootstrap`** (07:19), dengan tambahan `testsprite_tests/tmp/` dan `testsprite_tests/tmp/config.json`. Perubahan ini belum dikomit. Usulan pengganti yang lebih aman, karena folder induknya juga berisi kode tes, log 1,6 MB, dan URL video bertanda tangan:

   ```gitignore
   # TestSprite (hasil uji lokal; berisi config login, log, URL bertanda tangan)
   testsprite_tests/
   ```

## Pembersihan data uji

Semua data berprefiks `e2e-ts` dihapus dalam satu transaksi. Rinciannya: 2 users (customer + UMKM), 1 umkm_profiles, 2 customer_profiles, 6 products, 5 orders (32–36), 5 payments, 1 payment_logs, 1 platform_revenue. Hitung ulang setelah pembersihan:

| Tabel | Baris tersisa |
|---|---|
| users (`e2e-ts%`) | 0 |
| umkm_profiles | 0 |
| products (`e2e-ts%`) | 0 |
| orders | 0 |
| payments | 0 |
| payment_logs (yatim) | 0 |
| platform_revenue | 0 |
| customer_profiles | 0 |
| notifications | 0 |
| audit_logs | 0 |

Loop SQL latar sudah dihentikan, localStorage browser diagnosis sudah dikosongkan, dan login di `config.json` sudah dipulihkan. Tidak ada perubahan kode. Tidak ada commit/push.
