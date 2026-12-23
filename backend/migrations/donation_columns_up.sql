-- ==================================================================================
-- Kolom donasi: donation_offers.title (model GORM sejak commit 68caf0e, tidak ada di Supabase)
-- ==================================================================================
--
-- Tanpa kolom ini DB.Save(&offer) di accept/reject penawaran gagal ("column title does not exist").
-- weight_kg (offers) dan notes (history) TIDAK ditambah: model dipetakan ke kolom produksi
-- yang sudah ada (donation_offers.weight, donation_history.pickup_notes) lewat tag gorm column:.
--
-- NOT NULL DEFAULT '' : baris lama aman (di backup 2026-12-12 tabel kosong) dan insert SQL lama
-- yang tidak menyebut title tetap jalan. Idempoten. Pasangan rollback: donation_columns_down.sql.
-- Urutan ke Supabase: F3a -> F3a move -> F7 -> donation_columns.
-- ==================================================================================

BEGIN;

ALTER TABLE donation_offers ADD COLUMN IF NOT EXISTS title varchar(255) NOT NULL DEFAULT '';

COMMIT;
