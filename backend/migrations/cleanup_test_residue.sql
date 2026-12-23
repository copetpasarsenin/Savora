-- Hapus akun sisa tes (go test handlers/* & Playwright e2e) beserta baris turunannya.
-- Satu transaksi. Urutan anak → induk supaya aman terhadap FK (semua FK public = NO ACTION).
-- Jalankan: psql "<url>" -v ON_ERROR_STOP=1 -f migrations/cleanup_test_residue.sql
-- Untuk pratinjau saja, ganti COMMIT di akhir dengan ROLLBACK.
--
-- Pola email (strict, dari kode tes):
--   handlers/*_test.go : <prefix>_YYYYMMDDHHMMSS@test.com
--   tests/e2e          : test.<kasus>+<Date.now()>@example.com, customer.<Date.now()>@test.savora.app
-- Akun fixture e2e tetap (customer|umkm|admin|mitra).test@savora.app SENGAJA tidak dihapus.
-- Kolom tanpa FK yang menunjuk users.id (products.umkm_id, orders.umkm_id, waste_logs, reviews.target_id,
-- notifications.umkm_id, advertisements.approved_by di iklan non-tes) tidak dihapus otomatis:
-- kalau ada yang menunjuk akun tes, transaksi dibatalkan supaya ditangani manual.

BEGIN;

CREATE TEMP TABLE t_users ON COMMIT DROP AS
SELECT id, email, role, created_at FROM users
WHERE email ~ '^(admin_ad|admin_ad_reject|admin_approve|admin_mod|admin_reject|admin_suspend|admin_test|admin_ticket|admin_umkm|admin_umkm_reject|customer_test|customer_ticket|mitra_reject|mitra_test|target_approve|target_suspend|target_warning|umkm_ad|umkm_ad_reject|umkm_reject|umkm_test)_[0-9]{14}@test\.com$'
   OR email ~ '^test\.(xendit|expired|security|idempotent|stock)\+[0-9]{13}@example\.com$'
   OR email ~ '^customer\.[0-9]{13}@test\.savora\.app$';

CREATE TEMP TABLE t_umkm    ON COMMIT DROP AS SELECT id FROM umkm_profiles         WHERE user_id IN (SELECT id FROM t_users);
CREATE TEMP TABLE t_mitra   ON COMMIT DROP AS SELECT id FROM mitra_donasi_profiles WHERE user_id IN (SELECT id FROM t_users);
CREATE TEMP TABLE t_ads     ON COMMIT DROP AS SELECT id FROM advertisements
  WHERE advertiser_id IN (SELECT id FROM t_users) OR umkm_id IN (SELECT id FROM t_users);
CREATE TEMP TABLE t_orders  ON COMMIT DROP AS SELECT id FROM orders WHERE customer_id IN (SELECT id FROM t_users);
CREATE TEMP TABLE t_tickets ON COMMIT DROP AS SELECT id FROM help_tickets
  WHERE reporter_id IN (SELECT id FROM t_users) OR order_id IN (SELECT id FROM t_orders);
CREATE TEMP TABLE t_offers  ON COMMIT DROP AS SELECT id FROM donation_offers
  WHERE donor_id IN (SELECT id FROM t_users) OR mitra_id IN (SELECT id FROM t_mitra);
CREATE TEMP TABLE t_reviews ON COMMIT DROP AS SELECT id FROM reviews WHERE reviewer_id IN (SELECT id FROM t_users);
CREATE TEMP TABLE t_payments ON COMMIT DROP AS SELECT id FROM payments WHERE order_id IN (SELECT id FROM t_orders);

-- Pengaman: rujukan tanpa FK ke akun tes dari data non-tes → batal.
DO $$
DECLARE msg text := '';
  n bigint;
BEGIN
  SELECT count(*) INTO n FROM products WHERE umkm_id IN (SELECT id FROM t_users);
  IF n > 0 THEN msg := msg || format(' products.umkm_id=%s', n); END IF;
  SELECT count(*) INTO n FROM orders WHERE umkm_id IN (SELECT id FROM t_users) AND id NOT IN (SELECT id FROM t_orders);
  IF n > 0 THEN msg := msg || format(' orders.umkm_id=%s', n); END IF;
  SELECT count(*) INTO n FROM waste_logs WHERE umkm_id IN (SELECT id FROM t_users);
  IF n > 0 THEN msg := msg || format(' waste_logs.umkm_id=%s', n); END IF;
  SELECT count(*) INTO n FROM reviews WHERE (target_id IN (SELECT id FROM t_users) OR umkm_id IN (SELECT id FROM t_users))
    AND id NOT IN (SELECT id FROM t_reviews);
  IF n > 0 THEN msg := msg || format(' reviews.target_id/umkm_id=%s', n); END IF;
  SELECT count(*) INTO n FROM notifications WHERE umkm_id IN (SELECT id FROM t_users) AND user_id NOT IN (SELECT id FROM t_users);
  IF n > 0 THEN msg := msg || format(' notifications.umkm_id=%s', n); END IF;
  SELECT count(*) INTO n FROM advertisements WHERE approved_by IN (SELECT id FROM t_users) AND id NOT IN (SELECT id FROM t_ads);
  IF n > 0 THEN msg := msg || format(' advertisements.approved_by=%s', n); END IF;
  IF msg <> '' THEN
    RAISE EXCEPTION 'Dibatalkan: data non-tes merujuk akun tes:%', msg;
  END IF;
END $$;

-- Pratinjau: akun yang akan dihapus.
SELECT id, email, role, created_at FROM t_users ORDER BY id;

-- Pratinjau: jumlah baris per tabel yang akan dihapus (urutan = urutan hapus).
SELECT * FROM (VALUES
  (1,  'review_keywords',             (SELECT count(*) FROM review_keywords WHERE review_id IN (SELECT id FROM t_reviews))),
  (2,  'reviews',                     (SELECT count(*) FROM t_reviews)),
  (3,  'keyword_scores',              (SELECT count(*) FROM keyword_scores WHERE umkm_id IN (SELECT id FROM t_umkm))),
  (4,  'ad_metrics',                  (SELECT count(*) FROM ad_metrics WHERE ad_id IN (SELECT id FROM t_ads))),
  (5,  'platform_revenue',            (SELECT count(*) FROM platform_revenue WHERE source_type = 'ADVERTISEMENT' AND source_id IN (SELECT id FROM t_ads))),
  (6,  'audit_logs',                  (SELECT count(*) FROM audit_logs WHERE actor_id IN (SELECT id FROM t_users)
                                         OR (target_type = 'USER' AND target_id IN (SELECT id FROM t_users))
                                         OR (target_type = 'UMKM' AND target_id IN (SELECT id FROM t_umkm))
                                         OR (target_type = 'MITRA_DONASI' AND target_id IN (SELECT id FROM t_mitra))
                                         OR (target_type = 'ADVERTISEMENT' AND target_id IN (SELECT id FROM t_ads))
                                         OR (target_type = 'HELP_TICKET' AND target_id IN (SELECT id FROM t_tickets)))),
  (7,  'advertisements',              (SELECT count(*) FROM t_ads)),
  (8,  'donation_history',            (SELECT count(*) FROM donation_history WHERE donor_id IN (SELECT id FROM t_users)
                                         OR mitra_id IN (SELECT id FROM t_mitra) OR offer_id IN (SELECT id FROM t_offers))),
  (9,  'donation_offers',             (SELECT count(*) FROM t_offers)),
  (10, 'payment_logs',                (SELECT count(*) FROM payment_logs WHERE payment_id IN (SELECT id FROM t_payments))),
  (11, 'payments',                    (SELECT count(*) FROM t_payments)),
  (12, 'order_items',                 (SELECT count(*) FROM order_items WHERE order_id IN (SELECT id FROM t_orders))),
  (13, 'help_tickets',                (SELECT count(*) FROM t_tickets)),
  (14, 'orders',                      (SELECT count(*) FROM t_orders)),
  (15, 'notifications',               (SELECT count(*) FROM notifications WHERE user_id IN (SELECT id FROM t_users))),
  (16, 'customer_profiles',           (SELECT count(*) FROM customer_profiles WHERE user_id IN (SELECT id FROM t_users))),
  (17, 'umkm_profiles',               (SELECT count(*) FROM t_umkm)),
  (18, 'mitra_donasi_profiles',       (SELECT count(*) FROM t_mitra)),
  (19, 'mitra_pengolah_applications', (SELECT count(*) FROM mitra_pengolah_applications WHERE user_id IN (SELECT id FROM t_users))),
  (20, 'users',                       (SELECT count(*) FROM t_users))
) AS v(urutan, tabel, akan_dihapus) ORDER BY urutan;

CREATE TEMP TABLE t_before ON COMMIT DROP AS SELECT count(*) AS n FROM users;

DELETE FROM review_keywords WHERE review_id IN (SELECT id FROM t_reviews);
DELETE FROM reviews         WHERE id IN (SELECT id FROM t_reviews);
DELETE FROM keyword_scores  WHERE umkm_id IN (SELECT id FROM t_umkm);
DELETE FROM ad_metrics      WHERE ad_id IN (SELECT id FROM t_ads);
DELETE FROM platform_revenue WHERE source_type = 'ADVERTISEMENT' AND source_id IN (SELECT id FROM t_ads);
DELETE FROM audit_logs WHERE actor_id IN (SELECT id FROM t_users)
   OR (target_type = 'USER' AND target_id IN (SELECT id FROM t_users))
   OR (target_type = 'UMKM' AND target_id IN (SELECT id FROM t_umkm))
   OR (target_type = 'MITRA_DONASI' AND target_id IN (SELECT id FROM t_mitra))
   OR (target_type = 'ADVERTISEMENT' AND target_id IN (SELECT id FROM t_ads))
   OR (target_type = 'HELP_TICKET' AND target_id IN (SELECT id FROM t_tickets));
DELETE FROM advertisements  WHERE id IN (SELECT id FROM t_ads);
DELETE FROM donation_history WHERE donor_id IN (SELECT id FROM t_users)
   OR mitra_id IN (SELECT id FROM t_mitra) OR offer_id IN (SELECT id FROM t_offers);
DELETE FROM donation_offers WHERE id IN (SELECT id FROM t_offers);
DELETE FROM payment_logs    WHERE payment_id IN (SELECT id FROM t_payments);
DELETE FROM payments        WHERE id IN (SELECT id FROM t_payments);
DELETE FROM order_items     WHERE order_id IN (SELECT id FROM t_orders);
DELETE FROM help_tickets    WHERE id IN (SELECT id FROM t_tickets);
DELETE FROM orders          WHERE id IN (SELECT id FROM t_orders);
DELETE FROM notifications   WHERE user_id IN (SELECT id FROM t_users);
DELETE FROM customer_profiles WHERE user_id IN (SELECT id FROM t_users);
DELETE FROM umkm_profiles   WHERE id IN (SELECT id FROM t_umkm);
DELETE FROM mitra_donasi_profiles WHERE id IN (SELECT id FROM t_mitra);
DELETE FROM mitra_pengolah_applications WHERE user_id IN (SELECT id FROM t_users);
DELETE FROM users           WHERE id IN (SELECT id FROM t_users);

-- Pengaman akhir: hanya akun tes yang hilang.
DO $$
BEGIN
  IF (SELECT count(*) FROM users) <> (SELECT n FROM t_before) - (SELECT count(*) FROM t_users) THEN
    RAISE EXCEPTION 'Dibatalkan: jumlah user terhapus tidak sama dengan jumlah akun tes';
  END IF;
END $$;

COMMIT;
