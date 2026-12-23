-- Menghapus data seed-smoketest.sql beserta jejak smoke test (order, pembayaran, tiket bantuan, notifikasi, review) yang menempel
-- ke akun/produk uji. Aman diulang. Hanya DB lokal:
--   docker exec -i savora-local-db psql -U postgres -d savora -v ON_ERROR_STOP=1 \
--     -c "SET savora.dev_seed='local'" -f - < scripts/seed-smoketest-down.sql
BEGIN;

DO $$
BEGIN
  IF current_setting('savora.dev_seed', true) IS DISTINCT FROM 'local' THEN
    RAISE EXCEPTION 'Ditolak: hapus data smoke test hanya untuk DB lokal (SET savora.dev_seed=''local'')';
  END IF;
END $$;

-- Hanya baris uji: id di rentang DAN email/nama penanda.
CREATE TEMP TABLE uji_users ON COMMIT DROP AS
  SELECT id FROM users WHERE id BETWEEN 910001 AND 910005 AND email LIKE '%@smoketest.savora.local';
CREATE TEMP TABLE uji_products ON COMMIT DROP AS
  SELECT id FROM products WHERE (id BETWEEN 910001 AND 910003 AND name LIKE '[UJI]%') OR umkm_id IN (SELECT id FROM uji_users);
CREATE TEMP TABLE uji_orders ON COMMIT DROP AS
  SELECT id FROM orders WHERE customer_id IN (SELECT id FROM uji_users) OR umkm_id IN (SELECT id FROM uji_users)
    OR product_id IN (SELECT id FROM uji_products);
CREATE TEMP TABLE uji_reviews ON COMMIT DROP AS
  SELECT id FROM reviews WHERE reviewer_id IN (SELECT id FROM uji_users) OR target_id IN (SELECT id FROM uji_users)
    OR order_id IN (SELECT id FROM uji_orders);

DELETE FROM review_keywords WHERE review_id IN (SELECT id FROM uji_reviews);
DELETE FROM reviews WHERE id IN (SELECT id FROM uji_reviews);
DELETE FROM order_items WHERE order_id IN (SELECT id FROM uji_orders) OR product_id IN (SELECT id FROM uji_products);
-- Anak orders (FK tanpa CASCADE): payment_logs -> payments -> orders, help_tickets -> orders/users.
DELETE FROM payment_logs WHERE payment_id IN (SELECT id FROM payments WHERE order_id IN (SELECT id FROM uji_orders));
DELETE FROM payments WHERE order_id IN (SELECT id FROM uji_orders);
DELETE FROM help_tickets WHERE order_id IN (SELECT id FROM uji_orders) OR reporter_id IN (SELECT id FROM uji_users);
DELETE FROM orders WHERE id IN (SELECT id FROM uji_orders);
DELETE FROM products WHERE id IN (SELECT id FROM uji_products);
DELETE FROM notifications WHERE user_id IN (SELECT id FROM uji_users) OR umkm_id IN (SELECT id FROM uji_users);
DELETE FROM audit_logs WHERE actor_id IN (SELECT id FROM uji_users);
DELETE FROM keyword_scores WHERE umkm_id IN (SELECT id FROM umkm_profiles WHERE user_id IN (SELECT id FROM uji_users));
DELETE FROM umkm_profiles WHERE user_id IN (SELECT id FROM uji_users);
DELETE FROM customer_profiles WHERE user_id IN (SELECT id FROM uji_users);
DELETE FROM users WHERE id IN (SELECT id FROM uji_users);

COMMIT;

SELECT count(*) AS sisa_uji FROM users WHERE email LIKE '%@smoketest.savora.local';
