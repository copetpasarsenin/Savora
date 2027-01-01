-- ==================================================================================
-- Versi token: users.token_version (temuan audit F-08)
-- ==================================================================================
--
-- Nilainya ikut disimpan di JWT. Logout dan suspend menaikkannya satu angka, sehingga semua token
-- lama akun itu ditolak AuthMiddleware. Token yang terbit sebelum migrasi tidak punya versi, jadi
-- semua pengguna perlu login ulang sekali setelah backend baru dinyalakan.
-- Idempoten: aman dijalankan ulang, versi yang sudah naik tidak kembali ke 1.
-- Pasangan rollback: token_version_down.sql.
-- Urutan ke Supabase: ... -> price_check -> customer_onboarding -> token_version, SEBELUM deploy backend.
-- ==================================================================================

BEGIN;

ALTER TABLE users ADD COLUMN IF NOT EXISTS token_version integer NOT NULL DEFAULT 1;

COMMIT;
