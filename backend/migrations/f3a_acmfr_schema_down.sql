-- ==================================================================================
-- Rollback F3a integrasi AC-MFR (pasangan f3a_acmfr_schema_up.sql)
-- ==================================================================================
--
-- Menghapus kolom baru. CHECK pasangan lat/lon di-drop eksplisit; CHECK rentang ikut terhapus bersama kolomnya.
--
-- TIDAK BISA di-rollback: normalisasi products.category (alias -> kanonik). Nilai alias
-- asli tidak disimpan; satu-satunya cara memulihkannya adalah restore dari dump
-- yang diambil sebelum up dijalankan.
-- ==================================================================================

BEGIN;

ALTER TABLE umkm_profiles     DROP CONSTRAINT IF EXISTS chk_umkm_profiles_latlon_pair;
ALTER TABLE umkm_profiles     DROP COLUMN IF EXISTS city;
ALTER TABLE umkm_profiles     DROP COLUMN IF EXISTS latitude;
ALTER TABLE umkm_profiles     DROP COLUMN IF EXISTS longitude;

ALTER TABLE customer_profiles DROP COLUMN IF EXISTS city;

ALTER TABLE products          DROP COLUMN IF EXISTS initial_stock;
ALTER TABLE products          DROP COLUMN IF EXISTS pickup_deadline;
ALTER TABLE products          DROP COLUMN IF EXISTS tags;

COMMIT;
