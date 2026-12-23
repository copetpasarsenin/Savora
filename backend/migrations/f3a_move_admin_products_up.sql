-- ==================================================================================
-- F3a: pindahkan produk milik user 1 (ADMIN, tanpa profil UMKM) ke UMKM user 3
-- (Warung Bu Lestari, umkm@savora.com). Temuan audit F2.5, USULAN §6.
-- ==================================================================================
--
-- Produk: id 5 "nasigoren", id 6 "Sate Kambing" (keduanya Suspended).
-- Order 5, 7, 8 (NO_SHOW, PAID) ikut berpindah penjual karena orders tidak punya umkm_id;
-- NO_SHOW tidak dihitung di o_s (K4). Tidak ada review / help ticket / waste log terkait.
--
-- Target 3, bukan 204: user 204 ("Test Warung", umkm_test_<timestamp>@test.com) adalah
-- sisa tes integrasi handlers/admin_umkm_test.go yang memang dirancang menghapus akunnya.
--
-- Idempoten: hanya baris yang masih milik user 1 yang dipindah.
-- Pasangan rollback: f3a_move_admin_products_down.sql.
-- ==================================================================================

BEGIN;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM users u JOIN umkm_profiles p ON p.user_id = u.id
        WHERE u.id = 3 AND u.role = 'UMKM' AND p.verification_status = 'APPROVED'
    ) THEN
        RAISE EXCEPTION 'Target user 3 bukan UMKM APPROVED, migrasi dibatalkan';
    END IF;
END $$;

UPDATE products SET umkm_id = 3, updated_at = now()
WHERE id IN (5, 6) AND umkm_id = 1;

-- Verifikasi: harus 0 (tidak ada lagi produk milik user tanpa profil UMKM di id 5, 6)
SELECT COUNT(*) AS remaining_admin_products FROM products WHERE id IN (5, 6) AND umkm_id = 1;

COMMIT;
