-- ==================================================================================
-- Rollback hasil dan alamat IP di audit log (pasangan audit_log_result_up.sql)
-- ==================================================================================
--
-- Menghapus audit_logs.result (beserta CHECK-nya) dan audit_logs.ip; barisnya tetap ada, tetapi hasil dan IP hilang.
-- Backend yang menulis kedua kolom harus sudah diturunkan dulu, karena tanpa kolom ini semua audit log gagal ditulis.
-- ==================================================================================

BEGIN;

ALTER TABLE audit_logs DROP COLUMN IF EXISTS result;
ALTER TABLE audit_logs DROP COLUMN IF EXISTS ip;

COMMIT;
