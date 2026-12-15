-- Data uji smoke test browser untuk DB LOKAL (container savora-local-db). Idempoten: jalankan ulang
-- untuk me-refresh batas ambil (produk c), stok, review GAWAT, dan mereset onboarding pembeli.
--   docker exec -i savora-local-db psql -U postgres -d savora -v ON_ERROR_STOP=1 \
--     -c "SET savora.dev_seed='local'" -f - < scripts/seed-smoketest.sql
-- Hapus: scripts/seed-smoketest-down.sql (cara jalan sama). Backend harus RANKER=acmfr.
--
-- ID tetap 910001..910005 (di luar seed demo 9000xx). Semua nama berawalan [UJI].
--   users 910001 pembeli (login), 910002 UMKM A (normal, login), 910003 UMKM B (GAWAT),
--         910004/910005 pengulas (password '!' = tidak bisa login)
--   products 910001 (a) normal, 910002 (b) GAWAT, 910003 (c) batas ambil +10 menit
-- Veto GAWAT berlaku per PENJUAL (reviews.target_id = users.id UMKM), dan detail memeriksa GAWAT
-- sebelum deadline, jadi (b) harus di UMKM terpisah; kalau tidak, (a) dan (c) ikut terblokir.
-- Login (password UjiSavora123): pembeli@smoketest.savora.local, umkm-a@smoketest.savora.local.
-- UMKM A bisa dibuat GAWAT dengan scripts/smoketest-make-gawat.sql; jalankan ulang seed ini untuk mengembalikannya.
BEGIN;

DO $$
BEGIN
  IF current_setting('savora.dev_seed', true) IS DISTINCT FROM 'local' THEN
    RAISE EXCEPTION 'Ditolak: seed smoke test hanya untuk DB lokal (SET savora.dev_seed=''local'')';
  END IF;
  -- users.email tidak UNIQUE: tolak bila email uji sudah dipakai id lain.
  IF EXISTS (SELECT 1 FROM users WHERE email LIKE '%@smoketest.savora.local' AND id NOT BETWEEN 910001 AND 910005)
     OR EXISTS (SELECT 1 FROM users WHERE id BETWEEN 910001 AND 910005 AND email NOT LIKE '%@smoketest.savora.local') THEN
    RAISE EXCEPTION 'Bentrok: id 910001..910005 atau email @smoketest.savora.local sudah dipakai data lain';
  END IF;
END $$;

-- Hash bcrypt cost 10 = bcrypt.DefaultCost di models.User.SetPassword ($2a$ diterima golang bcrypt).
INSERT INTO users (id, name, email, password, role, status, created_at, updated_at) VALUES
  (910001, '[UJI] Pembeli Baru',  'pembeli@smoketest.savora.local',  extensions.crypt('UjiSavora123', extensions.gen_salt('bf', 10)), 'CUSTOMER', 'ACTIVE', now(), now()),
  (910002, '[UJI] UMKM Normal',   'umkm-a@smoketest.savora.local',   extensions.crypt('UjiSavora123', extensions.gen_salt('bf', 10)), 'UMKM',     'ACTIVE', now(), now()),
  (910003, '[UJI] UMKM Gawat',    'umkm-b@smoketest.savora.local',   '!', 'UMKM',     'ACTIVE', now(), now()),
  (910004, '[UJI] Pengulas 1',    'pengulas1@smoketest.savora.local','!', 'CUSTOMER', 'ACTIVE', now(), now()),
  (910005, '[UJI] Pengulas 2',    'pengulas2@smoketest.savora.local','!', 'CUSTOMER', 'ACTIVE', now(), now())
ON CONFLICT (id) DO UPDATE SET name = EXCLUDED.name, email = EXCLUDED.email, password = EXCLUDED.password,
  role = EXCLUDED.role, status = EXCLUDED.status, updated_at = now();

-- food_interests NULL = belum menjawab onboarding; dijalankan ulang = direset ke NULL.
INSERT INTO customer_profiles (id, user_id, phone, address, city, food_interests, created_at, updated_at)
VALUES (910001, 910001, '-', '[UJI] Bandung', 'Bandung', NULL, now(), now())
ON CONFLICT (id) DO UPDATE SET user_id = 910001, city = 'Bandung', food_interests = NULL, updated_at = now();

INSERT INTO umkm_profiles (id, user_id, nama_bisnis, jenis_bisnis, alamat_operasional, kontak_telepon,
  estimasi_volume_sampah, jam_operasional, verification_status, verified_at, city, latitude, longitude, created_at, updated_at)
VALUES
  (910002, 910002, '[UJI] Warung Normal', 'lainnya', '[UJI] Bandung', '-', '-', '08:00-22:00', 'APPROVED', now(), 'Bandung', -6.9147, 107.6098, now(), now()),
  (910003, 910003, '[UJI] Warung Gawat',  'lainnya', '[UJI] Bandung', '-', '-', '08:00-22:00', 'APPROVED', now(), 'Bandung', -6.9175, 107.6191, now(), now())
ON CONFLICT (id) DO UPDATE SET user_id = EXCLUDED.user_id, nama_bisnis = EXCLUDED.nama_bisnis,
  verification_status = 'APPROVED', city = 'Bandung', latitude = EXCLUDED.latitude, longitude = EXCLUDED.longitude, updated_at = now();

-- mins = menit dari sekarang sampai pickup_deadline; expires_at = pickup_deadline + 1 jam.
-- t_buf = 0,25 jam (acmfr.DefaultConfig), jadi (c) dengan 10 menit kena DEADLINE_UNREACHABLE.
INSERT INTO products (id, umkm_id, name, category, description, photo_url, original_price, rescue_price, min_price,
  stock, initial_stock, weight_per_portion, pickup_address, food_trust_status, food_score, status, tags, allergens,
  dynamic_pricing_enabled, packaging_condition, storage_method, production_time, created_at, updated_at, pickup_deadline, expires_at)
SELECT v.id, v.umkm_id, v.name, v.category, 'Data uji smoke test lokal.',
  'https://images.unsplash.com/' || v.photo || '?auto=format&fit=crop&w=800&q=80',
  v.original_price, v.rescue_price, v.rescue_price * 0.7, 10, 10, 300, '[UJI] Bandung', 'Fresh', 100, 'Aktif',
  v.tags::jsonb, v.allergens::jsonb, true, 'Baik', 'Sesuai',
  now() - interval '1 hour', now() - interval '1 hour', now(),
  now() + make_interval(mins => v.mins), now() + make_interval(mins => v.mins + 60)
FROM (VALUES
  (910001, 910002, '[UJI] (a) Nasi Ayam Normal',  'Makanan Siap Saji', 'photo-1512058564366-18510be2db19', 28000, 14000, 240, '["Halal"]',       '["Telur"]'),
  (910002, 910003, '[UJI] (b) Roti Penjual Gawat', 'Bakery & Roti',     'photo-1509440159596-0249088772ff', 30000, 15000, 240, '["Vegetarian"]',  '["Susu"]'),
  (910003, 910002, '[UJI] (c) Donat Batas 10 Menit','Snack & Camilan',  'photo-1551024506-0bccd828d307',    20000, 10000,  10, '["Halal"]',       '[]')
) AS v(id, umkm_id, name, category, photo, original_price, rescue_price, mins, tags, allergens)
ON CONFLICT (id) DO UPDATE SET umkm_id = EXCLUDED.umkm_id, name = EXCLUDED.name, category = EXCLUDED.category,
  original_price = EXCLUDED.original_price, rescue_price = EXCLUDED.rescue_price, min_price = EXCLUDED.min_price,
  stock = 10, initial_stock = 10, status = 'Aktif', tags = EXCLUDED.tags, allergens = EXCLUDED.allergens,
  production_time = EXCLUDED.production_time, updated_at = now(),
  pickup_deadline = EXCLUDED.pickup_deadline, expires_at = EXCLUDED.expires_at;

-- UMKM B -> GAWAT (services.KeywordSafetyLevel): >= 3 keyword GAWAT dari >= 2 pengulas unik dalam 30 hari.
-- created_at di-refresh tiap jalan supaya tetap di dalam jendela.
INSERT INTO reviews (id, order_id, reviewer_id, target_id, rating, comment, created_at) VALUES
  (910001, NULL, 910004, 910003, 1, '[UJI] basi dan berjamur', now()),
  (910002, NULL, 910005, 910003, 1, '[UJI] sakit perut',      now())
ON CONFLICT (id) DO UPDATE SET reviewer_id = EXCLUDED.reviewer_id, target_id = EXCLUDED.target_id, created_at = now();
INSERT INTO review_keywords (id, review_id, keyword, level, created_at) VALUES
  (910001, 910001, 'basi',        'GAWAT', now()),
  (910002, 910001, 'berjamur',    'GAWAT', now()),
  (910003, 910002, 'sakit perut', 'GAWAT', now())
ON CONFLICT (id) DO UPDATE SET review_id = EXCLUDED.review_id, keyword = EXCLUDED.keyword, level = 'GAWAT', created_at = now();

-- Reset hasil smoketest-make-gawat.sql: UMKM A kembali normal.
DELETE FROM review_keywords WHERE id BETWEEN 910004 AND 910006 OR review_id IN (910003, 910004);
DELETE FROM reviews WHERE id IN (910003, 910004);

-- Self-check: hasil seed sesuai aturan gerbang.
DO $$
DECLARE n int; c int;
BEGIN
  SELECT count(*), count(DISTINCT r.reviewer_id) INTO n, c FROM review_keywords rk JOIN reviews r ON r.id = rk.review_id
  WHERE r.target_id = 910003 AND rk.level = 'GAWAT' AND r.created_at > now() - interval '30 days';
  IF n < 3 OR c < 2 THEN RAISE EXCEPTION 'self-check: UMKM B tidak GAWAT (n=%, pengulas=%)', n, c; END IF;
  IF EXISTS (SELECT 1 FROM review_keywords rk JOIN reviews r ON r.id = rk.review_id
             WHERE r.target_id = 910002 AND rk.level IN ('GAWAT','WARNING') AND r.created_at > now() - interval '30 days') THEN
    RAISE EXCEPTION 'self-check: UMKM A punya keyword WARNING/GAWAT dari data lain';
  END IF;
END $$;

COMMIT;

SELECT id, name, umkm_id, stock, pickup_deadline FROM products WHERE id BETWEEN 910001 AND 910003 ORDER BY id;
