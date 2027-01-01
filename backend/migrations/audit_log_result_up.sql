-- ==================================================================================
-- Hasil dan alamat IP di audit log: audit_logs.result, audit_logs.ip (temuan audit F-09)
-- ==================================================================================
--
-- result: SUCCESS, FAILED, atau DENIED. Baris lama tetap NULL karena hasilnya memang tidak pernah dicatat.
-- ip: alamat IP pengirim request; NULL untuk baris lama dan kejadian tanpa pengguna (webhook, scheduler).
-- Idempoten: aman dijalankan ulang, isi baris tidak berubah.
-- Pasangan rollback: audit_log_result_down.sql.
-- Urutan ke Supabase: ... -> customer_onboarding -> token_version -> audit_log_result, SEBELUM deploy backend.
-- ==================================================================================

BEGIN;

ALTER TABLE audit_logs ADD COLUMN IF NOT EXISTS result varchar(20);
ALTER TABLE audit_logs ADD COLUMN IF NOT EXISTS ip varchar(45);

ALTER TABLE audit_logs DROP CONSTRAINT IF EXISTS audit_logs_result_check;
ALTER TABLE audit_logs ADD CONSTRAINT audit_logs_result_check CHECK (result IN ('SUCCESS', 'FAILED', 'DENIED'));

COMMIT;
