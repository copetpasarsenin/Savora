-- ==================================================================================
-- Rollback onboarding minat pembeli (pasangan customer_onboarding_up.sql)
-- ==================================================================================
--
-- Menghapus customer_profiles.food_interests beserta CHECK-nya; pilihan minat pembeli ikut hilang
-- (ranker kembali ke USER_COLD_START_BASE untuk pembeli baru).
-- Backend yang membaca/menulis food_interests harus sudah diturunkan dulu.
-- ==================================================================================

BEGIN;

ALTER TABLE customer_profiles DROP COLUMN IF EXISTS food_interests;

COMMIT;
