-- Rollback donation_columns_up.sql (idempoten). Menghapus data title bila sudah terisi.
BEGIN;

ALTER TABLE donation_offers DROP COLUMN IF EXISTS title;

COMMIT;
