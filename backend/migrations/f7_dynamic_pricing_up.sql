-- ==================================================================================
-- F7 harga dinamis AC-MFR (USULAN_INTEGRASI_ACMFR_2026-12-09 §8)
-- ==================================================================================
--
-- products : dynamic_pricing_enabled  (aktif default, bisa dimatikan per produk)
-- orders   : unit_price, price_tier, s_urg  (snapshot harga saat order dibuat)
--
-- Kolom orders NULLABLE: order sebelum F7 tetap valid (NULL = dibuat sebelum harga dinamis).
-- Idempoten: aman dijalankan ulang. Pasangan rollback: f7_dynamic_pricing_down.sql.
-- Jalankan SETELAH f3a_acmfr_schema_up.sql dan SEBELUM backend F7 dirilis.
-- ==================================================================================

BEGIN;

ALTER TABLE products ADD COLUMN IF NOT EXISTS dynamic_pricing_enabled boolean NOT NULL DEFAULT true;

ALTER TABLE orders ADD COLUMN IF NOT EXISTS unit_price numeric;
ALTER TABLE orders ADD COLUMN IF NOT EXISTS price_tier text;
ALTER TABLE orders ADD COLUMN IF NOT EXISTS s_urg      double precision;

COMMIT;
