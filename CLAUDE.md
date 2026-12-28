# SavePlate

Food rescue marketplace: UMKM kuliner menjual surplus makanan yang masih layak ke customer dengan ambil sendiri. Proyek 3 D4 Teknik Informatika ULBI.

## Acuan

- Aturan bisnis, scope, stack, dan API: `docs/SavePlate_PRD_v3.9.md` (isinya sudah v3.10; nama file tidak diganti). Perubahan aturan bisnis, stack, atau endpoint di luar daftar PRD Section 19 dicatat di PRD dulu dengan nomor revisi baru, supaya PRD dan kode tidak berbeda lagi.
- Algoritma AC-MFR: naskah jurnal, dengan implementasi acuan `../Docs/juita_alia/experiments/src/savora_rank.py`. Sebut rumus dengan namanya (urgensi, harga dinamis), bukan nomor persamaan, karena nomornya berubah saat naskah direvisi. `docs/JOURNAL_CONFORMANCE.md` masih mengaudit naskah v28.
- Dashboard admin: `docs/admin-dashboard-spec.md`.
- Jika PRD, jurnal, dan kode saling bertentangan, berhenti dan tanyakan. Jangan menganggap salah satunya otomatis benar.

## Perintah

Jalankan dari root repo:

- Aplikasi lokal: `backend/scripts/dev/run-local.sh` (`RANKER=acmfr`; opsi `--legacy`, `--shadow`, `--seed`). Backend yang dijalankan langsung tanpa `RANKER` memakai ranker legacy. Detail di `docs/RUN_LOCAL.md`.
- Semua pengecekan sebelum PR: `scripts/check.sh` (lint, tes, dan build; butuh Docker). CI menjalankan skrip yang sama di setiap PR. Setelah menambah migrasi, buat ulang `scripts/check-schema.sql` dengan perintah di awal file itu.
- Tes backend: `backend/scripts/test-local.sh`; tambahkan `-run NamaTes` untuk sebagian. Pakai skrip ini, bukan `go test ./...` langsung, karena skrip ini membuat DB scratch dan mengosongkan `DATABASE_URL`/`DB_*` sehingga tes tidak bisa menyentuh produksi. Butuh Docker.
- Tes, lint, dan build frontend: `cd frontend && npm test`, `npm run lint`, `npm run build`.
- E2E: `npx playwright test` (menulis data, hanya ke DB lokal).
- `backend/cmd/seed` mengosongkan semua tabel. Jalankan hanya jika diminta.

Saat mengerjakan, cukup jalankan tes untuk bagian yang diubah. Jalankan `scripts/check.sh` sekali di akhir. Periksa lebih dalam hanya untuk migrasi, pembayaran, dan bug yang sulit direproduksi.

## Cara kerja

- Jangan menambah folder baru di root repo tanpa diminta.
- Kerjakan hanya yang diminta. Tulis pekerjaan lain yang layak dilakukan di ringkasan akhir, jangan langsung dikerjakan.
- Setelah selesai, beri ringkasan perubahan dan saran pesan commit, lalu berhenti.
- `backend/.env` khusus lokal; kredensial produksi disimpan di luar repo. Jangan membuka, menampilkan, atau meng-commit kredensial.

## Stack

- Stack dikunci di PRD Section 17: Next.js, Go + Fiber v2, GORM, PostgreSQL, Xendit Invoice sandbox. Versi mengikuti `go.mod` dan `package.json`.
- Supabase hanya dipakai sebagai host PostgreSQL. Akses database lewat GORM dan `DATABASE_URL`, tanpa client SDK atau fitur BaaS, supaya bisa pindah host. Satu pengecualian yang sudah berjalan: upload gambar ke Supabase Storage di `backend/handlers/upload.go`.

## Frontend

- Next.js 16 dan React 19 bisa berbeda dari yang kamu tahu. Baca `frontend/node_modules/next/dist/docs/` sebelum memakai API yang tidak kamu yakini.
- Pakai JavaScript, jangan konversi ke TypeScript.
- Cari komponen yang sudah ada di `frontend/src/components/` (atomic design) sebelum membuat yang baru. Atom dan molecule menerima data lewat props; pemanggilan API dilakukan di level page atau feature.
- Warna dan tema berasal dari CSS variables di `frontend/src/app/globals.css`. Jangan menambah hex baru, palet baru, atau UI library. Inline style hanya untuk nilai dinamis.
- Referensi visual customer: `frontend/docs/design/`. Untuk halaman tanpa desain, tiru layout dan komponen halaman yang ada.
- Setiap halaman punya loading state, empty state, dan validasi form.
- Halaman `/`, `/dashboard`, `/analitik`, `/insight`, `/pesanan`, `/produk`, `/profil`, dan `/marketplace` milik anggota lain; jangan diubah kecuali diminta. Halaman admin baru dibuat di bawah `/admin/`.
- Pendaftaran UMKM ada di `/gabung-umkm`. `/mitra` adalah halaman info, dan pendaftaran mitra di UI masih bertahap (cari "Implementasi bertahap" di PRD).

## Backend

- Pertahankan struktur flat di `backend/`, satu file per domain. Jangan merestrukturisasi ke `internal/` atau `pkg/`. Business logic yang perlu unit test dibuat sebagai fungsi murni.
- Semua route ada di bawah `/api`, terdaftar di `backend/main.go` dan `backend/routes/routes.go`. Endpoint lama dengan pola berbeda dibiarkan; endpoint baru mengikuti PRD Section 19.
- Response: `{ "success": bool, "data": ..., "error": { "code", "message" } | null }`. `message` berbahasa Indonesia, `code` berbahasa Inggris (`VALIDATION_ERROR`).
- Validasi input di handler dan pakai struct bertipe untuk request dan response, bukan `map[string]interface{}`.
- 401 jika belum login, 403 jika role tidak sesuai.
- Setiap aksi admin yang mengubah atau mengekspor data dicatat ke `audit_logs`.
- Skema mengikuti PRD Section 18. Selaraskan model hanya jika task membutuhkannya: tambah kolom dulu, jangan drop kolom atau hapus data di langkah yang sama, lalu perbarui handler yang memakainya. Laporkan perubahan pada `products`, `orders`, `payments`, atau `reviews` di ringkasan akhir.
- Penyimpangan yang diketahui: `umkm_profiles` belum punya `keyword_safety_level`. Sumber klasifikasi badge adalah `review_keywords` dan `keyword_scores`; `reviews.keywords` hanya untuk tampilan.

Nama variabel, fungsi, dan file berbahasa Inggris. Komentar boleh berbahasa Indonesia.

## Aturan bisnis yang mudah salah

Detail lengkap ada di PRD. Food Score, service fee, harga dinamis, dan verifikasi webhook wajib punya unit test.

**Food Score Decay (PRD 12.6)**
- `f = clamp((expires_at − now) / (expires_at − publish_at), 0, 1)`; `skor = round(skor_awal × f^0,65)`. Jangan ganti dengan model linear atau bertahap.
- `skor_awal` dikunci saat publish. Total masa layak ≤ 0 berarti listing ditolak atau skor 0.
- Kasus uji (`skor_awal` 100, masa layak 8 jam): sisa 8 jam→100, 6→83, 4→64, 2→41, 1→26, 0→0.
- Warna memakai jam absolut (merah <1 jam, kuning 1–3, hijau >3), sedangkan band skor memakai skor. Keduanya bisa berbeda dan itu bukan bug.

**Harga dan service fee (PRD 13, 14.4)**
- `subtotal = unit_price × quantity`; `service_fee = 5% × subtotal`; `total_price = subtotal + service_fee`. Fee ditambahkan ke customer, bukan dipotong dari UMKM, dan berlaku juga untuk iklan.
- Pendapatan UMKM adalah `SUM(orders.subtotal)`, bukan `total_price`. Service fee masuk ke `platform_revenue`.
- `unit_price` adalah harga dinamis AC-MFR yang dibulatkan ke atas ke Rp1 dan dikunci server saat order dibuat. Order lama dengan `unit_price` NULL memakai `subtotal` tersimpan.
- Diskon ditentukan urgensi `S_urg`: di bawah 0,35 `g = 0`; 0,35 sampai di bawah 0,70 `g = 0,5`; mulai 0,70 `g = 1`. Harga = `max(min_price, rescue_price − (rescue_price − min_price) × g)`. Kode: `backend/services/acmfr/price.go`.
- Produk dijual di `rescue_price` jika harga dinamis tidak berlaku; syaratnya di `backend/services/pricing.go`.
- Food Trust Index tidak menentukan diskon, tetapi produk berstatus Tidak Disarankan Dijual atau Tidak Layak Konsumsi tidak boleh dijual.

**Order dan pembayaran (PRD 14)**
- Status hanya yang ada di `backend/models/const.go`. `CREATED` transien dan langsung menjadi `PAYMENT_PENDING` setelah invoice dibuat.
- Batas bayar 15 menit (`invoice_duration: 900`). Stok dilepas jika gagal atau kedaluwarsa, dan tetap terkunci sampai batas pickup jika dibayar.
- Webhook Xendit: bandingkan `x-callback-token` dengan `subtle.ConstantTimeCompare`, catat semua event ke `payment_logs`, dan jangan ubah status order jika token tidak cocok. Tanpa ini siapa pun bisa menandai order lunas.

**Badge keamanan (PRD 12.7)**
- Rolling 30 hari, minimal 3 review. Gawat: ≥3 keyword Gawat dari ≥2 customer. Warning: ≥3 keyword Warning atau 1–2 keyword Gawat. Selain itu Aman.
- Jangan ubah ke worst-case, karena satu review palsu bisa menjatuhkan UMKM. Keyword Gawat ditandai ke admin sebelum badge diturunkan.

## Scope

- MVP ada di PRD 9.1. Fitur 9.2 tidak boleh mengganggu alur inti.
- Di luar scope: delivery, COD atau pembayaran tunai, payment gateway selain Xendit sandbox, dan aplikasi native.
- Fitur Demo Only (PRD 9.3) memakai data dummy. Jangan campur dengan ringkasan dampak dari transaksi nyata (FR-13).
