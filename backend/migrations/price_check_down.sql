-- ==================================================================================
-- Rollback CHECK harga F7 (pasangan price_check_up.sql)
-- ==================================================================================
--
-- Hanya menghapus constraint; tidak ada data yang hilang. Idempoten.
-- ==================================================================================

BEGIN;

ALTER TABLE products DROP CONSTRAINT IF EXISTS products_min_price_check;

COMMIT;
