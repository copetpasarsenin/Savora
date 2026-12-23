-- ==================================================================================
-- Perbaikan data: akun CUSTOMER yang pendaftaran UMKM-nya sudah APPROVED -> role UMKM
-- ==================================================================================
--
-- Sebelumnya VerifyUMKMHandler hanya mengubah umkm_profiles.verification_status, padahal
-- PRD REVISI #33 mewajibkan role akun berubah bersamaan. Sekarang keduanya satu transaksi;
-- skrip ini memperbaiki akun yang disetujui sebelum itu.
-- Hanya menyentuh role CUSTOMER (ADMIN dan MITRA_DONASI tidak berubah). users.status tidak
-- diubah, jadi akun SUSPENDED tetap SUSPENDED. umkm_profiles juga tidak diubah: verified_at
-- akun lama tetap kosong karena tanggal aslinya tidak tercatat di profil.
-- Idempoten. Tidak ada pasangan down: sesudahnya akun ini tidak bisa dibedakan dari UMKM lain,
-- jadi catat id yang tampil (RETURNING) atau pakai backup kalau perlu dikembalikan.
-- ==================================================================================

BEGIN;

UPDATE users
SET role = 'UMKM', updated_at = now()
FROM umkm_profiles
WHERE umkm_profiles.user_id = users.id
  AND umkm_profiles.verification_status = 'APPROVED'
  AND users.role = 'CUSTOMER'
RETURNING users.id;

COMMIT;
