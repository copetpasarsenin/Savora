-- ==================================================================================
-- platform_revenue.source_type: samakan baris lama dengan models.RevenueSource*
-- ==================================================================================
--
-- Kode lama menulis "order" (services/xendit.go) dan "ad" (services/ad_revenue.go), sedangkan dashboard
-- keuangan membandingkan dengan "ORDER" dan "ADVERTISEMENT", jadi pendapatan pesanan tampil Rp0.
-- Hanya source_type yang berubah; nominal dan jumlah baris tetap. Idempoten: jalan kedua 0 baris.
-- Tidak ada skrip down: setelah digabung, baris lama tidak bisa dibedakan dari baris baru.
-- ==================================================================================

BEGIN;

UPDATE public.platform_revenue SET source_type = 'ORDER' WHERE source_type = 'order';
UPDATE public.platform_revenue SET source_type = 'ADVERTISEMENT' WHERE source_type = 'ad';

COMMIT;
