-- ==================================================================================
-- Rollback versi token (pasangan token_version_up.sql)
-- ==================================================================================
--
-- Menghapus users.token_version; catatan token yang sudah dicabut ikut hilang.
-- Backend yang membaca token_version harus sudah diturunkan dulu. Backend lama tidak mengecek versi,
-- jadi token yang sudah dicabut diterima lagi sampai masa berlakunya habis.
-- ==================================================================================

BEGIN;

ALTER TABLE users DROP COLUMN IF EXISTS token_version;

COMMIT;
