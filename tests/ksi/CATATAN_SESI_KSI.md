# Catatan Sesi KSI (SQL Injection) — serah terima

Semua isi dicek lewat perintah pada 2026-12-06.

## File bukti di tests/ksi/
- Skrip/data: ambil_screenshot.cjs, data_dummy_fitur_c.sql, data_dummy_ui.sql, sqli_test.py
- JSON: putaran1_before_tanpa_data.json, putaran1_after_tanpa_data.json, putaran2_before.json, putaran2_after.json
- Log DB: putaran1_db_log_before.txt, putaran1_db_log_after.txt, putaran2_db_log_before.txt, putaran2_db_log_after.txt
- screenshots/ (12 file, semua dirujuk laporan dan ada):
  01_login_form_normal, 02_login_hasil_normal, 03_login_form_payload, 04_login_hasil_payload,
  05_login_request_payload_penuh_API, 06_produk_halaman, 07_produk_request_payload_SEBELUM_fix,
  08_produk_request_payload_SESUDAH_fix, 09_analitik_halaman, 10_analitik_request_payload,
  11_admin_users_halaman, 12_admin_users_request_payload (semua .png)

## SHA-1 LAPORAN_KSI_SQLI.md (saat dicek)
5b490dd7cf0802a4e26ae30779ea78cac6ab7cb0

## Status
- Port 3901: API praktikum (PID 20795, binary savora-api-after) dimatikan; lsof memastikan tidak listen lagi.
- Port 3900: dev server node (PID 20180) di 127.0.0.1 masih listen, sengaja dibiarkan.
- Container savora-ksi-db: Up (127.0.0.1:55432->5432), tidak disentuh.
- git status (Savora/): M backend/handlers/product.go; M ml/data/processed/base_food_reviews.csv dan ?? ml/data/raw.zip (ada sebelum praktikum, tidak disentuh); ?? LAPORAN_KSI_SQLI.md; ?? tests/ksi/. Tidak ada commit.

## Belum diverifikasi
- Isi dan kebenaran klaim dalam laporan (hanya nama file rujukan yang dicek).
- Isi gambar screenshot (hanya keberadaan file).
- Laporan menyebut hasil.json (output sqli_test.py), tidak ada di tests/ksi/.
- Retest/build fix product.go tidak dijalankan ulang di sesi ini; API sudah dimatikan.
- Bahwa PID 20795 adalah API Savora: berdasarkan nama binary, string handlers/product.go di binary, dan lokasi; hash binary tidak dicocokkan dengan laporan.

## Revisi B1 (2026-12-06)

Revisi LAPORAN_KSI_SQLI.md atas temuan review independen. Hanya LAPORAN_KSI_SQLI.md dan file ini yang diubah. Salinan asli: /tmp/LAPORAN_KSI_SQLI.md.bak (di luar repo).

SHA-1 sebelum: 5b490dd7cf0802a4e26ae30779ea78cac6ab7cb0
SHA-1 sesudah: d4a347636a9effdfde6d06d3bacc39fa62f83eba

### Poin 1 — DIUBAH
- Temuan reviewer benar: AdminSidebar.js menautkan "Moderasi Listing" ke /admin/moderasi-listing; moderasi-listing/page.js:98 menambah `search` dan :105 memanggil `/admin/products`; routes.go:52 `admin.Get("/products", handlers.GetProductsHandler)`; admin.go:726 `ILIKE ?` terparameterisasi.
- Kalimat "Satu-satunya pencarian yang sampai ke database" (Bagian pemilihan fitur) dan paragraf pemilihan fitur D diganti: ada dua pencarian ke database; pencarian produk admin belum diuji.
- Lampiran B: ditambah paragraf "Pencarian lain yang belum diuji" (GET /api/admin/products?search=) dan catatan di luar lingkup: admin.go:718/726 merujuk `umkm_profiles.business_name`, model `UMKMProfile` memakai `NamaBisnis` (`json:"nama_bisnis"`, models/umkm.go:12). Belum diverifikasi apakah endpoint error.

### Poin 2 — DIUBAH
- Bukti: D-TC-03..05 (putaran1_before, putaran2_before) dan D-TC-06 (putaran2_before) = HTTP 500, records=None. Versi after = HTTP 400, records=None.
- Log: `CONTEXT: unnamed portal parameter $1 = '...'` (nilai tidak ditampilkan); payload hanya terlihat di teks `ERROR: invalid input syntax for type bigint: "..."`; STATEMENT tetap `WHERE umkm_id = $1 AND status != $2`.
- "0 record"/"0 produk (bukan 9)" untuk D-TC-03..06 diganti "tidak ada (HTTP 500, query gagal)" dengan label "tidak informatif untuk membedakan aman vs rentan" (TC-04 tabel, status awal poin 3, paragraf "Penting dicatat", tabel retest RT-04, ringkasan TC-04, jawaban pertanyaan analisis).
- "payload muncul sebagai nilai $1" diubah jadi kesimpulan dari error saat pengikatan parameter, di: status TC-04, TC-06, status awal poin 2, jawaban analisis, kesimpulan akhir, dan Lampiran C (kalimat yang sama, ikut diselaraskan). Poin 2/3 status awal kini selaras dengan paragraf "Penting dicatat".

### Poin 3 — DIUBAH
- grep pola eyJ: tidak ada token utuh di tests/ksi/ maupun laporan; satu-satunya kemunculan adalah pola regex di fungsi `mask` (sqli_test.py:7). JSON memuat `"token":"***"`.
- "Token disamarkan" diganti penjelasan: screenshot disamarkan oleh ambil_screenshot.cjs; JSON bukti diganti *** setelah pengujian; sqli_test.py versi sekarang menyamarkan token.
- Dasar "setelah pengujian": waktu ubah (mtime) keempat JSON dan sqli_test.py = 22:33:47, log DB pengujian 19:57–20:05. Mtime adalah bukti tidak langsung; proses penggantian itu sendiri tidak terekam.

### Poin 4 — DIUBAH
- `hasil.json` diganti nama file putaran yang ada (putaran1_before_tanpa_data.json, putaran1_after_tanpa_data.json, putaran2_before.json, putaran2_after.json).
- Dicek: sqli_test.py memuat C-TC-06/D-TC-06 tanpa syarat (23 kasus); putaran2 = 23 kasus dengan TC-06; putaran1 = 21 kasus tanpa TC-06. Ditulis bahwa putaran 1 tidak bisa dibuat ulang persis.

### Tidak diubah
- Baris "Satu-satunya pemanggil di frontend (frontend/src/lib/products.js)" (bagian perbaikan): konteks berbeda (pemanggil product.go), bukan klaim pencarian; tidak dicek ulang di revisi ini.
- Baris TC-02 "200, [] (0 produk)": benar (records=0, HTTP 200).
- Baris "Filter / Query dapat dilewati? Tidak" pada TC-04 dibiarkan; dasarnya kini kode + log, bukan hasil fungsional.

### Belum diverifikasi
- Apakah GET /api/admin/products error karena `business_name` vs `nama_bisnis` (server tidak dijalankan).
- Pencarian `search` di /api/admin/products tidak diuji dinamis.
- Waktu penggantian token di JSON hanya dari mtime; tidak terekam langsung.
- Tidak ada server/tes yang dijalankan di revisi ini.

## Revisi B2 (3 temuan sisa review independen)

Shasum-256 LAPORAN_KSI_SQLI.md sebelum: d4f05b7f41a17f154ba8d451ee534d057d6aa206fde8fbcc531c4eccb7cf0b74 (salinan: /tmp/LAPORAN_KSI_SQLI.sebelum_B2.md)
Shasum-256 LAPORAN_KSI_SQLI.md sesudah: 8f213d2c8fe2f592153fa8d9477258e46ba04ae4e52e9f36723a89156fbc8172
/tmp/LAPORAN_KSI_SQLI.md.bak tidak disentuh.

### Poin 1 — angka "jika bobol" dan Lampiran C: DIUBAH
Bukti yang dibaca/dijalankan:
- data_dummy_fitur_c.sql baris 10: "Jika filter umkm_id berhasil dibobol (OR true): revenue 507000, units 24, review 7, produk 6."
- data_dummy_ui.sql baris 8-10: menyalin produk 1-3 ke umkm_id 3 (id 7-9); baris 12-23: menyalin order 1-5 (id 11-15), ulasan 1-4 (target_id 3) dan review_keywords.
- stat (WIB): data_dummy_fitur_c.sql 20:05:11; data_dummy_ui.sql 20:08:01; putaran2_db_log_before.txt 20:05:35, putaran2_db_log_after.txt 20:05:41; isi log 13:05:34.519-13:05:34.736 dan 13:05:40.263-13:05:40.466 UTC. Screenshot 06 20:11:04, 07 20:10:57, 08 20:11:04, 09 20:11:07, 10 20:11:08.
- grep INSERT di keempat log putaran: 0 baris. putaran2_*.json: semua request C/D memakai umkm_id 1, 999, atau payload; tidak ada yang menyentuh umkm_id 3.
- Seeder backend/cmd/seed/main.go: 4 produk UmkmID = umkmProfile.ID (3 Aktif, 1 Habis, tidak ada Limbah). D-TC-01 putaran 2 = 4 produk umkm_id 1.
- Screenshot 08 (20:11:04) memuat respons umkm_id 3 dengan produk id 7, jadi fixture UI sudah ada di DB paling lambat saat itu.
Kesimpulan (a): putaran 2 kemungkinan besar berjalan dengan seeder + data_dummy_fitur_c.sql saja (6 produk). Tidak 100% pasti: mtime hanya mencatat penulisan terakhir, INSERT fixture tidak terekam di log, dan tidak ada request putaran 2 yang bisa membedakan. Hasil terukur putaran 2 tidak bergantung pada fixture UI.
Cara hitung (hasil hitung, tidak diukur):
- Produk non-Limbah tanpa fixture UI: 4 (seeder, UMKM 1) + 2 (produk 5,6, UMKM 2) = 6. Dengan fixture UI: 6 + 3 (id 7-9) = 9.
- Insight menghitung order COMPLETED + PAID + completed_at terisi (handlers/analytics.go baris 65-67, tanpa batas waktu). UMKM 1: order 1-5 = 45000+30000+100000+12000+20000 = 207000; unit 3+2+5+1+1 = 12. UMKM 2: order 7-9 = 100000+150000+50000 = 300000; unit 4+6+2 = 12. Order 6 (CANCELLED/EXPIRED, 75000) tidak dihitung. Ulasan: 4 (UMKM 1) + 3 (UMKM 2) = 7. Total tanpa fixture UI: 507000 / 24 / 7.
- Dengan fixture UI: + salinan order 1-5 (207000, 12 unit) dan ulasan 1-4 (4) => 714000 / 36 / 11.
- Asumsi: "bobol" = hanya syarat umkm_id/target_id yang menjadi benar; syarat lain tetap berlaku.
Perubahan laporan: Bagian V-D paragraf kondisi DB (9 -> 6, label hasil hitung, catatan kepastian, 9 hanya untuk kondisi saat screenshot); tabel TC-04 "Jika filter dilewati: 9" -> "6 (hasil hitung ...)"; Lampiran C baris "jika bobol" diberi label hasil hitung + cara hitung + angka 714000/36/11 untuk kondisi dengan fixture UI; catatan screenshot 10 (label 507000/24/7 kemungkinan tidak cocok dengan DB saat 20:11:08; gambar tidak diubah); paragraf putaran di Lampiran diberi kalimat bahwa fixture UI kemungkinan besar dimuat setelah putaran 2.
Tidak diubah: baris sekitar 258, 369, 388, 416 (sekarang bergeser). Isinya hanya "tidak ada record / query gagal" tanpa angka 9 atau "jika bobol", jadi tetap benar. Gambar screenshot 10 tidak diubah.

### Poin 2 — screenshot retest: DIUBAH
Bukti: screenshot 07 kotak "D-TC-01 normal (umkm_id=1)", GET /api/products/umkm/1, "4 produk". Screenshot 08 kotak "D-TC-01 normal (umkm_id=3, dipanggil halaman /produk)", GET /api/products/umkm/3, produk id 7, "3 produk". putaran2_after.json D-TC-01: GET /api/products/umkm/1, 200, records 4. Screenshot 07/08 hanya memuat TC-01, TC-04, TC-06.
Perubahan: bukti RT-01 di Bagian IX (putaran2_after.json sebagai bukti utama dengan umkm_id=1; koreksi label kotak D-TC-01 di screenshot 08; TC-03/RT-03 dan TC-05/RT-05 tanpa screenshot); BP-05 dan BP-07; baris Retesting di Bagian XIV. File gambar tidak diubah.

### Poin 3 — ketergantungan fixture: DIUBAH
Bukti: frontend/src/lib/products.js baris 90 `const resolvedId = umkmId ?? getUser()?.id ?? DEFAULT_UMKM_ID;`; app/produk/page.js baris 47 `getUser()?.id || 1`; app/analitik/page.js baris 40 `getUser()?.id || 1`; lib/auth.js getUser() membaca localStorage 'saveplate_user'; seeder `UmkmID: umkmProfile.ID`; data_dummy_ui.sql baris 1-3 (users.id 3 vs umkm_profiles.id 1); screenshot 06 menampilkan 3 produk (Nasi Goreng Spesial, Ayam Geprek, Roti Sobek Coklat); screenshot 08 request /api/products/umkm/3.
Perubahan: diagram data flow (getUser().id = users.id); BT-01 (screenshot 06 memakai umkm_id=3, produk salinan fixture); jawaban XI no. 12; BP-01; catatan screenshot 06/08 di Bagian XII; Catatan tambahan no. 4 (ketidakcocokan ID, di luar lingkup, tanpa usulan perubahan kode).

### Belum diverifikasi (Revisi B2)
- Urutan pemuatan fixture vs putaran 2 hanya disimpulkan dari mtime; INSERT fixture tidak terekam.
- users.id = 3 untuk umkm@savora.com diambil dari komentar fixture dan URL request di screenshot 08, bukan dari query DB (container tidak disentuh).
- Isi halaman /produk dan /analitik tanpa fixture UI (kosong/demo) tidak diuji ulang.
- Angka "jika bobol" (6/9 produk, 507000/24/7, 714000/36/11) tidak diukur; hanya dihitung dari fixture.
- Tidak ada server, tes, atau container yang dijalankan di revisi ini.

## Revisi B3 (revisi terakhir dan baca ulang utuh, 2026-12-06)

Hanya LAPORAN_KSI_SQLI.md dan file ini yang diubah. Salinan sebelum: /tmp/LAPORAN_KSI_SQLI.sebelum_B3.md. /tmp/LAPORAN_KSI_SQLI.md.bak dan /tmp/LAPORAN_KSI_SQLI.sebelum_B2.md tidak ditimpa. Tidak ada server, tes, container, atau perubahan kode aplikasi.

SHA-1 (shasum) sebelum: 41edbf593151a35537821a56a3001a3b21179564
SHA-1 (shasum) sesudah: 9cb5aaa8c179f2a7d6edae60858281e3ccdab09e
SHA-256 (shasum -a 256) sebelum: 8f213d2c8fe2f592153fa8d9477258e46ba04ae4e52e9f36723a89156fbc8172
SHA-256 (shasum -a 256) sesudah: 8950c8482245e6d0fbbf84a7cbcf0620a0d749076733a20d52e65db43fb724ae

### Langkah 0 — perbandingan hash
- Algoritma berbeda antar catatan: bagian awal dan Revisi B1 memakai SHA-1; Revisi B2 memakai SHA-256 (ditulis "Shasum-256"). Hash B1 "sesudah" (SHA-1) dan B2 "sebelum" (SHA-256) tidak bisa dibandingkan langsung.
- Dijembatani lewat salinan /tmp: /tmp/LAPORAN_KSI_SQLI.sebelum_B2.md SHA-1 = d4a347636a9e… (= B1 sesudah) dan SHA-256 = d4f05b7f41a1… (= B2 sebelum). /tmp/LAPORAN_KSI_SQLI.md.bak SHA-1 = 5b490dd7cf08… (= B1 sebelum / "SHA-1 saat dicek").
- SHA-256 laporan sebelum B3 = 8f213d2c… = B2 sesudah. Rantai hash konsisten; tidak ada ketidakcocokan.

### Poin 1 — klaim tanpa file bukti: DIUBAH
Dicari di tests/ksi/ (grep): tidak ada catatan `go build`/`go vet`, `DATABASE_URL`/unset, versi PostgreSQL (log tidak memuat versi), input `search=%` (sqli_test.py, JSON, dan log hanya memuat admin, tidakada, ', ' OR '1'='1' --, x%' OR 1=1 --), maupun hash lengkap binary. Label `binary <12 karakter>` di screenshot request API berasal dari argumen ke ambil_screenshot.cjs (baris 14, 18, 71), bukan dihitung skrip.
Ditambah "(tidak terekam dalam file bukti)" pada: identitas Database (PostgreSQL 15), Bagian II baris DATABASE_URL di-unset, Bagian VIII "go build dan go vet lolos", XI no. 12 "go build dan go vet lolos", Lampiran B catatan `search=%`. Ditambah satu kalimat di Bagian XII tentang label hash 10b5c6473515 (screenshot 07) / c6aff842f92c (screenshot 08). Klaim tidak dihapus.

### Poin 2 — tanggal statis dan akun login: DIUBAH
- Screenshot 02 "Kamis, 9 Juli 2026": teks statis di frontend/src/app/dashboard/page.js baris 118 (`subtitle="Kamis, 9 Juli 2026"`). Catatan baru ditambah di paragraf screenshot Lampiran A (sebelumnya tidak ada catatan).
- Screenshot 09 "Juni 2025": nilai awal state di frontend/src/app/analitik/page.js baris 28 (`useState("Juni 2025")`). Catatan lama hanya menyebut "label bulan" statis; diperjelas dengan sumber dan bahwa itu bukan tanggal pengujian.
- Screenshot 01 kolom email = umkm@savora.com (dilihat di gambar; ambil_screenshot.cjs baris 119-124 mengisi umkm@savora.com/umkm123 lalu mengambil 01 dan 02). A-TC-01 di keempat putaran*.json = admin@savora.com, status 200, records 1. Penjelasan ditambah di paragraf screenshot Lampiran A (laporan tidak punya baris "567" yang tepat; tabel A-TC-01 ada di baris 565 sekarang).

### Poin 3 — baca ulang utuh: DIUBAH (4 koreksi)
Dicek dari JSON (diambil langsung, bukan dari laporan): putaran1 21 kasus, putaran2 23 kasus. Semua angka A/B/C/D di Bagian D, E, IX, X, XIII dan Lampiran A-C cocok (D-TC-01 4, D-TC-02 0, D-TC-03..06 500→400 records None, 0.0 s; B-REF 5/6; C-TC-01 207000/12/4/4.5/3; C-TC-05 0.01 s). Log: query products 5→2 (putaran 1) dan 6→2 (putaran 2); ERROR putaran2 after = 32, semua dari query fitur C (tidak ada STATEMENT products). File bukti yang dirujuk ada semua (12 screenshot, 4 JSON, 4 log, 2 SQL, cjs, py). grep "eyJ" di laporan: 0. Struktur: I-XVI, Bagian A-E, 14 pertanyaan XI, BP-01..BP-07 lengkap.
Koreksi:
1. ST-01 (kutipan log): komentar TC-04 "payload hanya menjadi nilai $1" dan TC-06 "kutip asli tetap berada di dalam nilai $1" diselaraskan dengan VI poin 2 (nilai $1 tidak ditampilkan log). Kutipan TC-06 dilengkapi baris ERROR/CONTEXT nyata (putaran2_db_log_before.txt baris 278-280).
2. Bagian XIV "log DB: payload = `$1`" → "teks SQL tetap, error terjadi saat pengikatan `$1`" (bertentangan dengan VI poin 2 dan revisi B1).
3. Bagian XII "log database pengujian 19:57–20:05": 19:57 adalah mtime file log putaran 1; isi log tercatat 12:56:14–13:05:40 UTC (19:56–20:05 WIB). Diganti dengan rentang isi log.
4. Lampiran C "UMKM 2 bernilai 300.000/12/3/rating 1,7": tidak ada request ke UMKM 2 di putaran2_*.json; angka berasal dari komentar data_dummy_fitur_c.sql baris 9 (dicek: order 7-9 = 300000, unit 12; rating (2+1+2)/3 ≈ 1,7). Diberi label "nilai harapan, tidak diukur".

### Hal yang meragukan (tidak diedit)
- Laporan memuat kata sandi seeder lokal `admin123` (Lampiran A, A-TC-01/02); juga ada di JSON dan ambil_screenshot.cjs (umkm123). Kredensial dummy lokal yang memang input uji; dibiarkan, putuskan sendiri apakah perlu disamarkan.
- ambil_screenshot.cjs: teks "Ringkasan: daftar produk UMKM 3 (3 produk)" di screenshot 08 ditulis statis di skrip (baris ~131), bukan dihitung dari respons. Kemungkinan sama untuk "4 produk" di screenshot 07 (tidak dicek baris before-nya). Isi respons yang terekam (id 7, umkm_id 3) tetap nyata.
- Bagian IV baris "Docker Desktop: PostgreSQL 15 dummy" dan Bagian II "postgres:15-alpine": versi sama tidak terekam; hanya baris identitas yang diberi catatan.
- Catatan tambahan no. 1: "go test ./handlers/ sempat dijalankan dan koneksinya ditolak" tidak terekam dalam file bukti; tidak diberi catatan (di luar daftar Poin 1).
- Bagian VIII "products.js selalu mengirim ID numerik": pemanggil tunggal dicek (lib/products.js:94 satu-satunya yang memanggil /products/umkm), tetapi "selalu numerik" tidak diverifikasi.

### Belum diverifikasi
- Kecocokan hash binary 10b5c6473515/c6aff842f92c dengan binary sebenarnya (binary tidak dibuka).
- Versi PostgreSQL container (container tidak disentuh).
- Isi screenshot 03-05, 10-12 tidak dibuka di revisi ini (01, 02, 07, 08, 09 dibuka).


## Revisi C1 — pembersihan data sensitif (7 Des 2026)

Nilai kata sandi dan hash commit sengaja tidak dicantumkan di sini; hanya lokasi dan jumlah.

### Poin 1 — kata sandi seeder: DIUBAH
- LKM_SQLI_Savora.docx, Lampiran A, tabel A-TC-01 dan A-TC-02 (kolom Input): 2 kemunculan diganti "(kata sandi akun seeder)". Tidak ada kemunculan di header/footer/catatan kaki docx.
- LAPORAN_KSI_SQLI.md baris 565 dan 566 (tabel A-TC-01 dan A-TC-02): 2 kemunculan diganti dengan teks yang sama.
- Masih memuat kata sandi, TIDAK diedit (file bukti/skrip/catatan): CATATAN_SESI_KSI.md baris 139 (1x, di bagian revisi sebelumnya); ambil_screenshot.cjs baris 20, 168, 183 (3x); sqli_test.py baris 47, 64, 65 (5x); putaran1_before_tanpa_data.json, putaran1_after_tanpa_data.json, putaran2_before.json, putaran2_after.json masing-masing baris 6, 7, 18, 19 (4x per file, 16x total). putaran*_db_log_*.txt dan file .sql: 0 kemunculan.

### Poin 2 — hash commit backend/.env: DIUBAH
- Catatan tambahan no. 2 di docx dan di LAPORAN_KSI_SQLI.md (baris 644): dua hash commit (masing-masing 1 kemunculan per file) dihapus; kalimat kini "backend/.env pernah ter-commit (kemudian dihapus pada commit berikutnya), sehingga kredensial lama masih ada di history. Rekomendasi: rotasi kredensial tersebut."
- Riwayat git tidak dibuka; isi .env tidak dilihat. Hash itu tidak muncul di file lain di tests/ksi/.

### Poin 3 — Savora/docs/admin-endpoints.md: hanya diperiksa, TIDAK diedit
- Pola "eyJ" muncul 1x, baris 62 (nilai field "token"), panjang 39 karakter.
- Bukan JWT sungguhan: 36 karakter pertama (header standar, alg HS256, typ JWT) disusul "..."; tidak ada bagian payload dan tanda tangan, jadi tidak ada klaim role/exp yang bisa di-decode. Itu placeholder yang dipotong.
- File ter-track di git (git ls-files menemukannya), tanpa perubahan lokal.

### SHA-1
- LKM_SQLI_Savora.docx: sebelum a4a5ae7f6bd1a13ecce8b95207a3f79b971894e3, sesudah c1d48e5b9a786e9544cb8747c02791b09b33c824.
- LAPORAN_KSI_SQLI.md: sebelum 9cb5aaa8c179f2a7d6edae60858281e3ccdab09e, sesudah 76184af6b7dc4cd0802e4b1475cdf178ac0cebf2.
- Salinan asli (berisi kata sandi lama) ada di scratchpad sesi: /private/tmp/claude-501/s/828569910412/scratchpad/orig/; perlu dihapus manual.

### Verifikasi
- Docx dan laporan: kata sandi seeder 0 kemunculan, kedua hash commit 0 kemunculan.
- Docx: 12 gambar, tiap gambar identik byte (SHA-1) dengan satu file di tests/ksi/screenshots/. Hanya word/document.xml yang berbeda dari docx asal; urutan dan nama entri zip sama.
- Render LibreOffice ke PDF (36 halaman): tabel Lampiran A (hal. 26) dan Catatan tambahan (hal. 35) utuh.

### Belum diverifikasi
- Tampilan di Microsoft Word (hanya dirender lewat LibreOffice).
- Apakah kata sandi seeder juga ada di file lain di luar tests/ksi/ dan LAPORAN (mis. kode seeder, README): tidak dicari.
- Kata sandi dan kredensial lama di file bukti/skrip di atas masih terbuka; pertimbangkan rotasi atau penyamaran sebelum repo dibagikan.

## Revisi C2 — temuan audit independen (7 Des 2026)

Hanya LKM_SQLI_Savora.docx (word/document.xml) dan LAPORAN_KSI_SQLI.md yang diubah, ditambah bagian ini. Tidak ada server, tes, container, commit, atau perubahan kode. Langkah 0: tidak ada file ~$M_SQLI_Savora.docx di tests/ksi/. Salinan sebelum revisi: /private/tmp/claude-501/s/664553572913/scratchpad/backup/.

### SHA-1
- LKM_SQLI_Savora.docx: sebelum c1d48e5b9a786e9544cb8747c02791b09b33c824 (= C1 sesudah), sesudah 5715e6b777d52b53ceedda178922635bc8f266d0.
- LAPORAN_KSI_SQLI.md: sebelum 76184af6b7dc4cd0802e4b1475cdf178ac0cebf2 (= C1 sesudah), sesudah 4dec38dded70de3de1376128c2736987cbbe1458.

### Poin 1 — screenshot 06 di BT-01: DIUBAH
- Bukti: ambil_screenshot.cjs baris 2-4 (fase before hanya file 07), baris 102-111 (before → 07), baris 116-130 (after → 06 diambil di fase after). mtime 06 = 20:11:04, sama dengan 08; 07 = 20:10:57. putaran2_before.json D-TC-01: GET /api/products/umkm/1, 200, records 4.
- Kotak BT-01 (docx Bagian V-D, laporan baris 189) ditulis ulang: bukti baseline positif yang sah = kotak D-TC-01 di screenshot 07 + putaran2_before.json (D-TC-01); 06 diambil dengan binary sesudah perbaikan (fase after), bukan bukti baseline, hanya memperlihatkan halaman fitur (BP-01).
- XI no. 12 memakai 06 (dan 08) sebagai bukti halaman tetap berfungsi setelah perbaikan; cocok dengan fase after, tidak bertabrakan, tidak diubah.

### Poin 2 — Catatan tambahan no. 1: DIUBAH (tidak dihapus)
- Dicari di tests/ksi/ dan laporan: tidak ada rekaman go test, keluaran, penolakan koneksi, maupun "tidak ada data tersentuh". backend/handlers/*_test.go memang memanggil godotenv.Load("../.env") lalu database.ConnectDB() (dibaca, tidak diubah). Kata "cloud" tidak bisa diverifikasi tanpa membuka backend/.env (tidak dibuka).
- Kalimat baru: judul diberi "(bukan bagian dari pengujian SQL Injection)"; "database cloud" → "database yang ditunjuk DATABASE_URL di backend/.env"; run go test diberi "(tidak terekam dalam file bukti)"; "ditolak … tidak ada data yang tersentuh" → hasil koneksi dan ada tidaknya data tersentuh tidak terekam; kalimat "Setelah itu verifikasi hanya memakai go build, go vet, dan retest" dihapus (go build/vet tidak terekam) dan diganti: percobaan tidak dipakai sebagai bukti, pengujian SQLi memakai database dummy savora-ksi-db (Bagian II). Frasa "sudah dicegah setelahnya" tidak ada di versi sebelumnya. Nilai DATABASE_URL tidak dicetak.

### Poin 3 — sisa catatan kerja: DIUBAH
- (a) Kotak pembuka sebelum Bagian I: anak kalimat ", sehingga isi tiap bagian bisa langsung disalin ke kolom LKM yang sama" dihapus; sisa kalimat "Laporan ini mengikuti urutan Bagian I–XVI pada Modul_Praktikum_SQL_Injection.docx." dipertahankan karena fakta netral.
- (b) Lampiran B: temuan benar, tetapi letaknya di daftar butir (bukan kotak kode). "Koreksi atas versi laporan sebelumnya: fitur B bukan "fitur search yang paling sesuai saran modul"." → "Kesesuaian dengan saran modul: fitur B bukan fitur pencarian yang paling sesuai dengan saran modul." Sub-butir rincian tidak diubah.
- "Koreksi label" di catatan screenshot 08 (Bagian IX) tidak diubah: merujuk label di gambar, bukan versi laporan.

### Poin 4 — Bagian VI: DIUBAH
- (a) putaran2_db_log_before.txt baris 11: DETAIL `$1` = payload login A-TC-04 (tanda kutip ditulis ganda), SQL `WHERE email = $1`; baris 22: `$1` = `%payload%` B-TC-04, SQL `WHERE name ILIKE $1 OR email ILIKE $2`. Log fitur D (mis. baris 94, 98, 102) hanya `CONTEXT: unnamed portal parameter $1 = '...'`. A = auth.go:169, B = admin.go:167, keduanya GORM `Where(... ?)`; go.mod: gorm.io/driver/postgres v1.6.0, jackc/pgx/v5 (indirect). Satu kalimat pendukung ditambah di akhir VI poin 2 (Status awal).
- (b) Tabel: TC-03 FAIL ("pesan error PostgreSQL tampil ke klien"), TC-04 NEED REVIEW ("…tetapi pesan error database bocor ke klien"); VI memilih Secure Implementation (SQLi) dengan temuan CWE-209. Cocok; kalimat ditambah di akhir paragraf "Temuan" Bagian VI.
- Bagian VII tidak diubah (rujukan cukup di VI).

### Poin 5 — versi PostgreSQL: TIDAK DIUBAH
- "postgres:15-alpine" hanya ada di laporan (Bagian II) dan backend/docker-compose.yml. Compose itu untuk service db (DB savora, port 5432), bukan container praktikum savora-ksi-db (DB savora_ksi_dummy, port 55432). Tidak ada file bukti yang mencatat image/versi container praktikum (lihat Revisi B3). Menyeragamkan ke "PostgreSQL 15 (postgres:15-alpine)" akan menghapus catatan "tidak terekam" tanpa bukti; memeriksa container dilarang.

### Verifikasi
- Render LibreOffice → PDF: 36 halaman (sama dengan C1). Halaman yang berubah dilihat: 1 (kotak pembuka), 10 (BT-01), 14 (VI), 30 (Lampiran B), 35 (Catatan tambahan); tabel dan kotak utuh.
- Docx: hanya word/document.xml yang berbeda; urutan/nama entri zip sama; XML valid (parse). 12 gambar, semuanya identik byte (SHA-1) dengan 12 file di tests/ksi/screenshots/.
- Docx (teks dan XML mentah) dan laporan: eyJ 0, kata sandi seeder 0, kedua hash commit (diambil dari salinan C1) 0.
- Perbedaan teks: tepat 6 paragraf/baris, sama di docx dan laporan.

### Belum diverifikasi
- Tampilan di Microsoft Word (hanya LibreOffice).
- Hasil go test ./handlers/ dan apakah database di backend/.env adalah database cloud (tidak terekam; .env tidak dibuka).
- Versi PostgreSQL container savora-ksi-db.
- Baris XV "Baseline & security testing … screenshot 06–07" tidak diubah (di luar poin); 06 di sana kini bermakna halaman fitur, bukan baseline.
