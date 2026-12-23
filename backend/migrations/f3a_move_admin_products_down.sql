-- Rollback f3a_move_admin_products_up.sql: kembalikan produk 5 & 6 ke user 1.
-- updated_at tidak dipulihkan ke nilai lama.
BEGIN;

UPDATE products SET umkm_id = 1, updated_at = now()
WHERE id IN (5, 6) AND umkm_id = 3;

COMMIT;
