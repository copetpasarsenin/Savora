-- Fixture KSI: data dummy untuk menguji fitur C (insight UMKM) dan D (produk per UMKM).
-- HANYA untuk database uji `savora_ksi_dummy` di container `savora-ksi-db` (127.0.0.1:55432).
-- Bukan bagian seeder bawaan dan bukan kode aplikasi.
-- Jalankan: docker exec -i savora-ksi-db psql -U ksi -d savora_ksi_dummy -v ON_ERROR_STOP=1 < data_dummy_fitur_c.sql
--
-- Angka yang diharapkan (untuk dicocokkan dengan hasil uji):
--   UMKM 1 : total_revenue 207000, total_units 12, review_count 4, avg_rating 4.5, 3 produk terlaris, 4 produk di daftar produk
--            (order #6 berstatus CANCELLED/EXPIRED = 75000 TIDAK boleh ikut terhitung)
--   UMKM 2 : total_revenue 300000, total_units 12, review_count 3, avg_rating 1.7, 2 produk di daftar produk
--   Jika filter umkm_id berhasil dibobol (OR true): revenue 507000, units 24, review 7, produk 6.
BEGIN;

-- UMKM pembanding (akun tidak bisa login: password bukan hash bcrypt valid)
INSERT INTO users (id, name, email, password, role, status, created_at, updated_at)
VALUES (6, 'UMKM Pembanding KSI', 'umkm2@savora.test', 'x-dummy-bukan-hash', 'UMKM', 'ACTIVE', now(), now());
INSERT INTO umkm_profiles (id, user_id, nama_bisnis, jenis_bisnis, alamat_operasional, kontak_telepon,
                           estimasi_volume_sampah, jam_operasional, verification_status, created_at, updated_at)
VALUES (2, 6, 'Dapur Pembanding', 'katering', 'Jl. Dummy No. 2', '081200000002', '10 kg/hari', '08:00-17:00', 'APPROVED', now(), now());

INSERT INTO products (id, umkm_id, name, category, stock, weight_per_portion, status, original_price, rescue_price, min_price, created_at, updated_at)
VALUES (5, 2, 'Kue Basah Pembanding', 'Kue', 10, 0.2, 'Aktif', 15000, 10000, 8000, now(), now()),
       (6, 2, 'Nasi Kotak Pembanding', 'Makanan Berat', 10, 0.4, 'Aktif', 30000, 25000, 20000, now(), now());

-- Order (customer_id 2 = customer@savora.com). Hanya COMPLETED + PAID + completed_at terisi yang dihitung insight.
INSERT INTO orders (id, product_id, customer_id, quantity, subtotal, service_fee, total_price, payment_method, payment_status,
                    pickup_code, weight_per_portion_snapshot, status, created_at, paid_at, completed_at) VALUES
 (1, 1, 2, 3, 45000, 0, 45000,  'XENDIT_SANDBOX', 'PAID',    'KSI001', 0.3, 'COMPLETED', now() - interval '6 days', now() - interval '6 days', now() - interval '5 days'),
 (2, 1, 2, 2, 30000, 0, 30000,  'XENDIT_SANDBOX', 'PAID',    'KSI002', 0.3, 'COMPLETED', now() - interval '5 days', now() - interval '5 days', now() - interval '4 days'),
 (3, 2, 2, 5, 100000,0, 100000, 'XENDIT_SANDBOX', 'PAID',    'KSI003', 0.3, 'COMPLETED', now() - interval '4 days', now() - interval '4 days', now() - interval '3 days'),
 (4, 3, 2, 1, 12000, 0, 12000,  'XENDIT_SANDBOX', 'PAID',    'KSI004', 0.3, 'COMPLETED', now() - interval '3 days', now() - interval '3 days', now() - interval '2 days'),
 (5, 2, 2, 1, 20000, 0, 20000,  'XENDIT_SANDBOX', 'PAID',    'KSI005', 0.3, 'COMPLETED', now() - interval '2 days', now() - interval '2 days', now() - interval '1 day'),
 (6, 1, 2, 5, 75000, 0, 75000,  'XENDIT_SANDBOX', 'EXPIRED', 'KSI006', 0.3, 'CANCELLED', now() - interval '2 days', NULL, NULL),
 (7, 5, 2, 4, 100000,0, 100000, 'XENDIT_SANDBOX', 'PAID',    'KSI007', 0.2, 'COMPLETED', now() - interval '6 days', now() - interval '6 days', now() - interval '5 days'),
 (8, 6, 2, 6, 150000,0, 150000, 'XENDIT_SANDBOX', 'PAID',    'KSI008', 0.4, 'COMPLETED', now() - interval '5 days', now() - interval '5 days', now() - interval '4 days'),
 (9, 5, 2, 2, 50000, 0, 50000,  'XENDIT_SANDBOX', 'PAID',    'KSI009', 0.2, 'COMPLETED', now() - interval '3 days', now() - interval '3 days', now() - interval '2 days');

-- Ulasan (target_id = id UMKM). Satu ulasan per order (ada unique index pada order_id).
INSERT INTO reviews (id, order_id, reviewer_id, target_id, rating, comment, keywords, created_at) VALUES
 (1, 1, 2, 1, 5, 'Segar dan bersih',        'segar,bersih',        now() - interval '4 days'),
 (2, 2, 2, 1, 4, 'Agak basi dan bau',       'segar,agak basi,bau', now() - interval '3 days'),
 (3, 3, 2, 1, 5, 'Segar, kemasan bersih',   'segar,bersih',        now() - interval '2 days'),
 (4, 4, 2, 1, 4, 'Ada bau kurang sedap',    'bau',                 now() - interval '1 day'),
 (5, 7, 2, 2, 2, 'Sudah basi dan bau',      'basi,bau',            now() - interval '4 days'),
 (6, 8, 2, 2, 1, 'Basi',                    'basi',                now() - interval '3 days'),
 (7, 9, 2, 2, 2, 'Basi',                    'basi',                now() - interval '1 day');

INSERT INTO review_keywords (review_id, keyword, level, created_at) VALUES
 (1, 'segar', 'AMAN', now()), (1, 'bersih', 'AMAN', now()),
 (2, 'segar', 'AMAN', now()), (2, 'agak basi', 'WARNING', now()), (2, 'bau', 'GAWAT', now()),
 (3, 'segar', 'AMAN', now()), (3, 'bersih', 'AMAN', now()),
 (4, 'bau', 'GAWAT', now()),
 (5, 'basi', 'GAWAT', now()), (5, 'bau', 'WARNING', now()),
 (6, 'basi', 'GAWAT', now()),
 (7, 'basi', 'GAWAT', now());

INSERT INTO keyword_scores (umkm_id, total_aman, total_warning, total_gawat, safety_level, updated_at) VALUES
 (1, 5, 1, 2, 'GAWAT', now()),
 (2, 0, 1, 3, 'GAWAT', now());

COMMIT;
