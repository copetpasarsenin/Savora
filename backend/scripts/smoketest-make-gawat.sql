-- Smoke test langkah 11: jadikan UMKM A (users 910002, pemilik produk 910001) GAWAT setelah produk 910001
-- masuk keranjang pembeli uji. Butuh seed-smoketest.sql sudah jalan. Hanya DB lokal:
--   docker exec -i savora-local-db psql -U postgres -d savora -v ON_ERROR_STOP=1 \
--     -c "SET savora.dev_seed='local'" -f - < scripts/smoketest-make-gawat.sql
-- Kembalikan: jalankan ulang seed-smoketest.sql (menghapus review 910003/910004). Dibersihkan juga oleh
-- seed-smoketest-down.sql (review dengan target akun uji).
BEGIN;

DO $$
BEGIN
  IF current_setting('savora.dev_seed', true) IS DISTINCT FROM 'local' THEN
    RAISE EXCEPTION 'Ditolak: make-gawat hanya untuk DB lokal (SET savora.dev_seed=''local'')';
  END IF;
  IF NOT EXISTS (SELECT 1 FROM users WHERE id = 910002 AND email = 'umkm-a@smoketest.savora.local')
     OR (SELECT count(*) FROM users WHERE id IN (910004, 910005) AND email LIKE '%@smoketest.savora.local') <> 2 THEN
    RAISE EXCEPTION 'Akun uji belum ada: jalankan seed-smoketest.sql dulu';
  END IF;
END $$;

-- Aturan sama dengan UMKM B: >= 3 keyword GAWAT dari >= 2 pengulas unik dalam 30 hari.
INSERT INTO reviews (id, order_id, reviewer_id, target_id, rating, comment, created_at) VALUES
  (910003, NULL, 910004, 910002, 1, '[UJI] basi dan berjamur', now()),
  (910004, NULL, 910005, 910002, 1, '[UJI] sakit perut',      now())
ON CONFLICT (id) DO UPDATE SET reviewer_id = EXCLUDED.reviewer_id, target_id = EXCLUDED.target_id, created_at = now();
INSERT INTO review_keywords (id, review_id, keyword, level, created_at) VALUES
  (910004, 910003, 'basi',        'GAWAT', now()),
  (910005, 910003, 'berjamur',    'GAWAT', now()),
  (910006, 910004, 'sakit perut', 'GAWAT', now())
ON CONFLICT (id) DO UPDATE SET review_id = EXCLUDED.review_id, keyword = EXCLUDED.keyword, level = 'GAWAT', created_at = now();

DO $$
DECLARE n int; c int;
BEGIN
  SELECT count(*), count(DISTINCT r.reviewer_id) INTO n, c FROM review_keywords rk JOIN reviews r ON r.id = rk.review_id
  WHERE r.target_id = 910002 AND rk.level = 'GAWAT' AND r.created_at > now() - interval '30 days';
  IF n < 3 OR c < 2 THEN RAISE EXCEPTION 'self-check: UMKM A tidak GAWAT (n=%, pengulas=%)', n, c; END IF;
END $$;

COMMIT;
