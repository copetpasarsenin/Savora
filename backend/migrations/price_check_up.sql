-- ==================================================================================
-- CHECK harga F7: products.min_price = 0/NULL (belum diisi) atau 0 < min_price <= rescue_price
-- ==================================================================================
--
-- Sama dengan aturan "selalu" di handlers.validateMinPrice. Aturan "harga dinamis aktif ->
-- min_price wajib > 0" SENGAJA tidak di sini: produk lama (min_price 0, flag on) tetap sah dan
-- runtime-nya off (INVALID_MIN_PRICE, dijual di rescue_price).
-- Hanya menyentuh min_price/rescue_price (sudah ada sebelum F7); TIDAK mengubah data.
-- Ada baris melanggar -> RAISE EXCEPTION berisi id-nya, transaksi batal, tidak ada yang berubah.
-- Idempoten. Pasangan rollback: price_check_down.sql.
-- Urutan ke Supabase: F3a -> F3a move -> F7 -> donation_columns -> allergens -> price_check, SEBELUM deploy backend.
-- ==================================================================================

BEGIN;

DO $$
DECLARE bad text;
BEGIN
  SELECT string_agg(id::text, ', ' ORDER BY id) INTO bad FROM products
  WHERE NOT (coalesce(min_price, 0) = 0 OR (min_price > 0 AND min_price <= coalesce(rescue_price, 0)));
  IF bad IS NOT NULL THEN
    RAISE EXCEPTION 'price_check: products melanggar aturan min_price, id: %', bad
      USING HINT = 'Perbaiki dulu (lihat RELEASE_RUNBOOK.md §3.6), lalu jalankan ulang.';
  END IF;
END $$;

ALTER TABLE products DROP CONSTRAINT IF EXISTS products_min_price_check;
ALTER TABLE products ADD CONSTRAINT products_min_price_check CHECK (
  coalesce(min_price, 0) = 0 OR (min_price > 0 AND min_price <= coalesce(rescue_price, 0))
);

COMMIT;
