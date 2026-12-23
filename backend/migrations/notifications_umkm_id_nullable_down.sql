-- ==================================================================================
-- Rollback notifications.umkm_id (pasangan notifications_umkm_id_nullable_up.sql)
-- ==================================================================================
--
-- Mengembalikan NOT NULL. Baris yang dibuat sesudah migrasi up tidak punya umkm_id, jadi diisi dulu
-- dengan user_id (keduanya menunjuk users.id); tidak ada baris yang dihapus.
-- Sesudah ini notifikasi baru kembali ditolak database. Kolom tidak ada: tidak melakukan apa-apa.
-- Idempoten.
-- ==================================================================================

BEGIN;

DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM information_schema.columns
             WHERE table_schema = 'public' AND table_name = 'notifications' AND column_name = 'umkm_id') THEN
    UPDATE public.notifications SET umkm_id = user_id WHERE umkm_id IS NULL;
    ALTER TABLE public.notifications ALTER COLUMN umkm_id SET NOT NULL;
  END IF;
END $$;

COMMIT;
