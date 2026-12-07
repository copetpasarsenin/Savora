-- Fixture KSI (UI): data untuk akun UMKM seeder (umkm@savora.com, users.id = 3).
-- Alasan: halaman /produk dan /analitik memanggil API dengan getUser().id (= 3), sedangkan data seeder
-- terikat ke umkm_profiles.id (= 1). Tanpa baris ber-umkm_id 3 halaman kosong / menampilkan data demo.
-- HANYA untuk DB uji `savora_ksi_dummy` (container savora-ksi-db). Tidak mengubah seeder maupun kode aplikasi.
-- Jalankan SETELAH data_dummy_fitur_c.sql.
BEGIN;

INSERT INTO products (id, umkm_id, name, category, stock, weight_per_portion, status, original_price, rescue_price, min_price, created_at, updated_at)
SELECT id + 6, 3, name, category, stock, weight_per_portion, status, original_price, rescue_price, min_price, now(), now()
FROM products WHERE id IN (1, 2, 3);                       -- -> id 7, 8, 9

INSERT INTO orders (id, product_id, customer_id, quantity, subtotal, service_fee, total_price, payment_method, payment_status,
                    pickup_code, weight_per_portion_snapshot, status, created_at, paid_at, completed_at)
SELECT id + 10, product_id + 6, customer_id, quantity, subtotal, service_fee, total_price, payment_method, payment_status,
       'KSU' || lpad((id + 10)::text, 3, '0'), weight_per_portion_snapshot, status, created_at, paid_at, completed_at
FROM orders WHERE id IN (1, 2, 3, 4, 5);                   -- -> id 11..15 (angka sama dengan UMKM 1: 207000 / 12 unit)

INSERT INTO reviews (id, order_id, reviewer_id, target_id, rating, comment, keywords, created_at)
SELECT id + 10, order_id + 10, reviewer_id, 3, rating, comment, keywords, created_at
FROM reviews WHERE id IN (1, 2, 3, 4);                     -- -> id 11..14, target_id 3

INSERT INTO review_keywords (review_id, keyword, level, created_at)
SELECT review_id + 10, keyword, level, created_at FROM review_keywords WHERE review_id IN (1, 2, 3, 4);

COMMIT;
