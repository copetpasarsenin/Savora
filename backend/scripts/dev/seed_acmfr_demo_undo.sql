-- Membatalkan seed_acmfr_demo.sql. Aman diulang. Jalankan: scripts/dev/seed-local.sh undo
BEGIN;

DO $$
BEGIN
  IF current_setting('savora.dev_seed', true) IS DISTINCT FROM 'local' THEN
    RAISE EXCEPTION 'Ditolak: undo seed demo hanya untuk DB lokal (pakai scripts/dev/seed-local.sh undo)';
  END IF;
END $$;

DELETE FROM review_keywords WHERE id BETWEEN 900001 AND 900003;
DELETE FROM reviews WHERE id = 900001;
DELETE FROM products WHERE id BETWEEN 900001 AND 900010;
DELETE FROM umkm_profiles WHERE id = 900001 AND user_id = 900001;
DELETE FROM audit_logs WHERE actor_id = 900001; -- percobaan login ke akun demo ikut tercatat
DELETE FROM users WHERE id = 900001 AND email = 'umkm-baru@demo.savora.local';

-- Hanya mengosongkan pin yang persis ditulis seed.
UPDATE umkm_profiles SET city = '', latitude = NULL, longitude = NULL
WHERE user_id = 156 AND latitude = -6.9025 AND longitude = 107.6187;

COMMIT;
