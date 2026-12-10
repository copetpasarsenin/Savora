-- ==================================================================================
-- F3a integrasi AC-MFR: kolom input baru (USULAN_INTEGRASI_ACMFR_2026-12-09 §1, K1–K3, §5)
-- ==================================================================================
--
-- umkm_profiles     : city, latitude, longitude  (lokasi penjual, K1)
-- customer_profiles : city                       (kota pembeli, K2)
-- products          : initial_stock, pickup_deadline, tags  (q_0, t_deadline K3, x_i)
--
-- Idempoten: aman dijalankan ulang. Pasangan rollback: f3a_acmfr_schema_down.sql.
-- initial_stock data lama SENGAJA dibiarkan 0 -> AC-MFR memakai fallback
-- ESTIMATED_STOCK_RATIO. Jangan diisi = stock.
-- ==================================================================================

BEGIN;

-- ---------- umkm_profiles ----------
ALTER TABLE umkm_profiles ADD COLUMN IF NOT EXISTS city      varchar(100) NOT NULL DEFAULT '';
ALTER TABLE umkm_profiles ADD COLUMN IF NOT EXISTS latitude  double precision;
ALTER TABLE umkm_profiles ADD COLUMN IF NOT EXISTS longitude double precision;

ALTER TABLE umkm_profiles DROP CONSTRAINT IF EXISTS chk_umkm_profiles_latitude;
ALTER TABLE umkm_profiles ADD  CONSTRAINT chk_umkm_profiles_latitude  CHECK (latitude  BETWEEN -90  AND 90);
ALTER TABLE umkm_profiles DROP CONSTRAINT IF EXISTS chk_umkm_profiles_longitude;
ALTER TABLE umkm_profiles ADD  CONSTRAINT chk_umkm_profiles_longitude CHECK (longitude BETWEEN -180 AND 180);
ALTER TABLE umkm_profiles DROP CONSTRAINT IF EXISTS chk_umkm_profiles_latlon_pair;
ALTER TABLE umkm_profiles ADD  CONSTRAINT chk_umkm_profiles_latlon_pair CHECK ((latitude IS NULL) = (longitude IS NULL));

-- ---------- customer_profiles ----------
ALTER TABLE customer_profiles ADD COLUMN IF NOT EXISTS city varchar(100) NOT NULL DEFAULT '';

-- ---------- products ----------
ALTER TABLE products ADD COLUMN IF NOT EXISTS initial_stock   bigint      NOT NULL DEFAULT 0;
ALTER TABLE products ADD COLUMN IF NOT EXISTS pickup_deadline timestamptz;
ALTER TABLE products ADD COLUMN IF NOT EXISTS tags            jsonb       NOT NULL DEFAULT '[]'::jsonb;

-- Backfill t_deadline = expires_at (default K3).
UPDATE products SET pickup_deadline = expires_at
WHERE pickup_deadline IS NULL AND expires_at IS NOT NULL;

-- Normalisasi kategori: alias -> kanonik, persis tabel §5 / models.categoryLookup
-- (pencocokan: huruf kecil, spasi tepi dibuang, spasi tengah dirapatkan).
-- Kategori di luar tabel TIDAK disentuh.
UPDATE products p
SET category = m.canon
FROM (VALUES
    ('makanan siap saji', 'Makanan Siap Saji'),
    ('nasi',              'Makanan Siap Saji'),
    ('resto',             'Makanan Siap Saji'),
    ('catering',          'Makanan Siap Saji'),
    ('makanan berat',     'Makanan Siap Saji'),
    ('mixed / campuran',  'Makanan Siap Saji'),
    ('sandwich & wrap',   'Sandwich & Wrap'),
    ('pizza & pasta',     'Pizza & Pasta'),
    ('makanan sehat',     'Makanan Sehat'),
    ('vegan',             'Makanan Sehat'),
    ('minuman & bowl',    'Minuman & Bowl'),
    ('minuman',           'Minuman & Bowl'),
    ('drinks',            'Minuman & Bowl'),
    ('cafe',              'Minuman & Bowl'),
    ('bakery & roti',     'Bakery & Roti'),
    ('bakery',            'Bakery & Roti'),
    ('bakeri & roti',     'Bakery & Roti'),
    ('bakery & pastry',   'Bakery & Roti'),
    ('kue & pastri',      'Kue & Pastri'),
    ('kue & pastry',      'Kue & Pastri'),
    ('snack & camilan',   'Snack & Camilan'),
    ('snack',             'Snack & Camilan'),
    ('snacks',            'Snack & Camilan'),
    ('dessert',           'Snack & Camilan')
) AS m(alias, canon)
WHERE lower(regexp_replace(btrim(p.category), '\s+', ' ', 'g')) = m.alias
  AND p.category IS DISTINCT FROM m.canon;

COMMIT;
