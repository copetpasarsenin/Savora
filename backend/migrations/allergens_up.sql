-- ==================================================================================
-- Alergen produk: products.allergens (pilihan penjual di form tambah/edit produk)
-- ==================================================================================
--
-- jsonb + serializer json di GORM, sama dengan products.tags (F3a): []string tidak bisa
-- di-scan dari text[] lewat database/sql tanpa tipe tambahan.
-- NOT NULL DEFAULT '[]' : produk lama = tanpa alergen. CHECK = models.AllowedAllergens.
-- Informasi untuk pembeli saja; TIDAK dipakai AC-MFR (bukan fitur x_i, tidak masuk skor).
-- Idempoten. Pasangan rollback: allergens_down.sql.
-- Urutan ke Supabase: F3a -> F3a move -> F7 -> donation_columns -> allergens, SEBELUM deploy backend.
-- ==================================================================================

BEGIN;

ALTER TABLE products ADD COLUMN IF NOT EXISTS allergens jsonb NOT NULL DEFAULT '[]'::jsonb;

ALTER TABLE products DROP CONSTRAINT IF EXISTS products_allergens_check;
ALTER TABLE products ADD CONSTRAINT products_allergens_check CHECK (
  jsonb_typeof(allergens) = 'array'
  AND allergens <@ '["Telur","Susu","Seafood","Kacang","Kedelai","Lainnya"]'::jsonb
);

COMMIT;
