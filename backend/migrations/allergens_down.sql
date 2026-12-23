-- ==================================================================================
-- Rollback alergen produk (pasangan allergens_up.sql)
-- ==================================================================================
--
-- Menghapus products.allergens beserta CHECK-nya; data alergen ikut hilang.
-- Backend yang menulis allergens harus sudah diturunkan dulu (INSERT-nya menyebut kolom ini).
-- ==================================================================================

BEGIN;

ALTER TABLE products DROP COLUMN IF EXISTS allergens;

COMMIT;
