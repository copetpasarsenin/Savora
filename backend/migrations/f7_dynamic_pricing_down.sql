-- ==================================================================================
-- Rollback F7 harga dinamis (pasangan f7_dynamic_pricing_up.sql)
-- ==================================================================================
--
-- Menghapus kolom F7. Snapshot harga order (unit_price, price_tier, s_urg) ikut hilang;
-- subtotal/service_fee/total_price order tetap utuh. Backend F7 harus sudah diturunkan dulu.
-- ==================================================================================

BEGIN;

ALTER TABLE orders   DROP COLUMN IF EXISTS s_urg;
ALTER TABLE orders   DROP COLUMN IF EXISTS price_tier;
ALTER TABLE orders   DROP COLUMN IF EXISTS unit_price;

ALTER TABLE products DROP COLUMN IF EXISTS dynamic_pricing_enabled;

COMMIT;
