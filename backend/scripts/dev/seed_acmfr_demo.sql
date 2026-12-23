-- Data demo AC-MFR untuk DB LOKAL. Jalankan hanya lewat scripts/dev/seed-local.sh;
-- batalkan dengan scripts/dev/seed-local.sh undo.
-- Satu transaksi: bila guard gagal, semua perintah sesudahnya ikut batal.
BEGIN;

DO $$
BEGIN
  IF current_setting('savora.dev_seed', true) IS DISTINCT FROM 'local' THEN
    RAISE EXCEPTION 'Ditolak: seed demo hanya untuk DB lokal (pakai scripts/dev/seed-local.sh)';
  END IF;
  IF (SELECT count(*) FROM umkm_profiles p JOIN users u ON u.id = p.user_id
      WHERE p.user_id IN (3, 156) AND p.verification_status = 'APPROVED' AND u.status = 'ACTIVE') <> 2 THEN
    RAISE EXCEPTION 'Prasyarat gagal: UMKM user 3 dan 156 harus ada, APPROVED, dan ACTIVE';
  END IF;
  -- Undo mengosongkan pin 156, jadi harus kosong sebelum diisi.
  IF EXISTS (SELECT 1 FROM umkm_profiles WHERE user_id = 156 AND (city <> '' OR latitude IS NOT NULL)) THEN
    RAISE EXCEPTION 'UMKM 156 sudah punya lokasi (seed sudah jalan? pakai undo dulu)';
  END IF;
END $$;

UPDATE umkm_profiles SET city = 'Bandung', latitude = -6.9025, longitude = 107.6187 WHERE user_id = 156;

-- UMKM demo tanpa review -> label "UMKM baru". Password '!' bukan hash bcrypt, jadi tidak bisa login.
INSERT INTO users (id, name, email, password, role, status, created_at, updated_at)
VALUES (900001, 'Demo UMKM Baru', 'umkm-baru@demo.savora.local', '!', 'UMKM', 'ACTIVE', now(), now());
INSERT INTO umkm_profiles (id, user_id, nama_bisnis, jenis_bisnis, alamat_operasional, kontak_telepon,
  estimasi_volume_sampah, jam_operasional, verification_status, verified_at, city, latitude, longitude, created_at, updated_at)
VALUES (900001, 900001, 'Warung Demo Baru', 'lainnya', 'Bandung (data demo lokal)', '-',
  '-', '08:00-22:00', 'APPROVED', now(), 'Bandung', -6.9147, 107.6098, now(), now());

-- ID 9000xx: tidak memakai sequence, undo cukup menghapus rentang ini.
-- hours = jam dari sekarang sampai pickup_deadline; expires_at = pickup_deadline + 1 jam.
INSERT INTO products (id, umkm_id, name, category, description, photo_url, original_price, rescue_price, min_price,
  stock, initial_stock, weight_per_portion, pickup_address, food_trust_status, food_score, status, tags,
  packaging_condition, storage_method, production_time, created_at, updated_at, pickup_deadline, expires_at)
SELECT v.id, v.umkm_id, v.name, v.category, 'Data demo lokal AC-MFR.',
  'https://images.unsplash.com/' || v.photo || '?auto=format&fit=crop&w=800&q=80',
  v.original_price, v.rescue_price, v.rescue_price * 0.7, v.stock, v.initial_stock, 300, 'Bandung', 'Fresh', 100, 'Aktif',
  v.tags::jsonb, 'Baik', 'Sesuai',
  now() - interval '2 hours', now() - interval '2 hours', now(),
  now() + make_interval(mins => (v.hours * 60)::int),
  now() + make_interval(mins => (v.hours * 60)::int + 60)
FROM (VALUES
  (900001,   3, 'Demo Nasi Ayam Rempah',     'Makanan Siap Saji', 'photo-1512058564366-18510be2db19', 28000, 14000,  2, 15, 1.0, '["Halal","Pedas"]'),
  (900002,   3, 'Demo Roti Gandum Sore',     'Bakery & Roti',     'photo-1509440159596-0249088772ff', 40000, 20000,  8, 10, 2.0, '["Halal","Vegetarian"]'),
  (900003,   3, 'Demo Smoothie Bowl Mangga', 'Minuman & Bowl',    'photo-1576092768241-dec231879fc3', 32000, 17000,  1, 12, 3.0, '["Vegan","Gluten Free"]'),
  (900004,   3, 'Demo Club Sandwich',        'Sandwich & Wrap',   'photo-1528735602780-2552fd46c7af', 30000, 15000,  5,  8, 5.0, '["Halal"]'),
  (900005,   3, 'Demo Pizza Tiga Slice',     'Pizza & Pasta',     'photo-1513104890138-7c749659a591', 38000, 19000,  9, 10, 7.0, '["Halal"]'),
  (900006,   3, 'Demo Salad Kebun',          'Makanan Sehat',     'photo-1512621776951-a57141f2eefd', 36000, 18000,  3, 10, 4.0, '["Vegetarian","Organik","Vegan"]'),
  (900007,   3, 'Demo Pastry Almond',        'Kue & Pastri',      'photo-1555507036-ab1f4038808a',    35000, 18000, 10, 10, 10.0, '["Vegetarian"]'),
  (900008,   3, 'Demo Donat Camilan',        'Snack & Camilan',   'photo-1551024506-0bccd828d307',    40000, 20000, 12, 12, 1.0, '["Halal","Vegetarian"]'),
  (900009, 156, 'Demo Croissant Roti Kayu',  'Bakery & Roti',     'photo-1549931319-a545dcf3bc73',    45000, 22000,  2, 12, 2.0, '["Vegetarian"]'),
  (900010, 900001, 'Demo Gorengan Warung Baru', 'Snack & Camilan',   'photo-1601050690597-df0568f70950', 15000,  7000, 10, 10, 3.0, '["Halal","Pedas"]')
) AS v(id, umkm_id, name, category, photo, original_price, rescue_price, stock, initial_stock, hours, tags);

-- UMKM 156 -> WASPADA: 3 keyword WARNING dalam 30 hari terakhir.
INSERT INTO reviews (id, order_id, reviewer_id, target_id, rating, comment, created_at)
VALUES (900001, NULL, 157, 156, 3, 'Data demo lokal AC-MFR.', now());
INSERT INTO review_keywords (id, review_id, keyword, level, created_at) VALUES
  (900001, 900001, 'kurang segar', 'WARNING', now()),
  (900002, 900001, 'agak asam', 'WARNING', now()),
  (900003, 900001, 'kemasan rusak', 'WARNING', now());

COMMIT;
