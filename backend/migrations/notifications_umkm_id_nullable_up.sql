-- ==================================================================================
-- notifications.umkm_id (kolom lama) boleh NULL
-- ==================================================================================
--
-- Database lama punya kolom umkm_id NOT NULL yang tidak dikenal models.Notification (penerima
-- sekarang = user_id), jadi setiap INSERT notifikasi ditolak. Kolomnya tidak dihapus karena masih
-- dibaca scripts/seed-smoketest-down.sql dan cleanup_test_residue.sql.
-- Database yang dibuat AutoMigrate tidak punya kolom ini: skrip tidak melakukan apa-apa.
-- Tidak mengubah data. Idempoten. Pasangan rollback: notifications_umkm_id_nullable_down.sql.
-- ==================================================================================

BEGIN;

DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM information_schema.columns
             WHERE table_schema = 'public' AND table_name = 'notifications' AND column_name = 'umkm_id') THEN
    ALTER TABLE public.notifications ALTER COLUMN umkm_id DROP NOT NULL;
  END IF;
END $$;

COMMIT;
