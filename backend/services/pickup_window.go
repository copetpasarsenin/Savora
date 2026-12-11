package services

import (
	"time"

	"github.com/saveplate/backend/models"
	"github.com/saveplate/backend/services/acmfr"
)

const (
	reserveWindow     = 15 * time.Minute // batas bayar order (ReservedUntil) sebelum dipotong batas ambil produk
	orderPickupWindow = 24 * time.Hour   // batas ambil order maksimal setelah PAID
	// shortcut: minimum invoice_duration Xendit tidak tercantum di dokumentasi resmi yang bisa diakses
	// (dicek 2026-12, halaman Create Invoice legacy tidak tersedia), jadi dipakai 5 menit.
	// Naikkan bila Xendit menyebut batas minimum lebih besar.
	minPayWindow = 5 * time.Minute
)

// tBuf = t_buf AC-MFR (Table I, jam). Ranker runtime memakai acmfr.DefaultConfig() tanpa override,
// jadi sumbernya sama.
func tBuf() time.Duration {
	return time.Duration(acmfr.DefaultConfig().TBuf * float64(time.Hour))
}

// productDeadline = batas ambil produk: pickup_deadline, fallback expires_at (sama dengan T_deadline adapter).
func productDeadline(pickup, expires *time.Time) *time.Time {
	if pickup != nil {
		return pickup
	}
	return expires
}

// ClosingSoonAt = saat label "Segera berakhir" mulai berlaku: batas ambil − t_buf.
// Label tampil bila now > nilai ini (sisa tepat t_buf masih lolos L1, jadi belum berlabel). nil = tanpa batas.
func ClosingSoonAt(p models.Product) *time.Time {
	dl := productDeadline(p.PickupDeadline, p.ExpiresAt)
	if dl == nil {
		return nil
	}
	t := dl.Add(-tBuf())
	return &t
}

// payWindow = max(minPayWindow, min(base, batas ambil − now)). Dipakai ReservedUntil dan kedaluwarsa invoice.
// Pembayaran yang lunas setelah batas ambil tetap aman lewat lantai t_buf di OrderPickupDeadline.
func payWindow(base time.Duration, dl *time.Time, now time.Time) time.Duration {
	if dl != nil {
		base = min(base, dl.Sub(now))
	}
	return max(minPayWindow, base)
}

// OrderPickupDeadline = max(min(paid_at + 24 jam, batas ambil produk), paid_at + t_buf).
// Lantai t_buf menjamin pembeli yang lunas mepet/sesudah batas produk tidak langsung NO_SHOW.
func OrderPickupDeadline(paidAt time.Time, p models.Product) time.Time {
	d := paidAt.Add(orderPickupWindow)
	if dl := productDeadline(p.PickupDeadline, p.ExpiresAt); dl != nil && dl.Before(d) {
		d = *dl
	}
	if floor := paidAt.Add(tBuf()); d.Before(floor) {
		d = floor
	}
	return d
}

// invoiceExpiry = kedaluwarsa invoice (Xendit & dev). order.Product boleh kosong: aturan lama.
func invoiceExpiry(order models.Order, now time.Time) time.Time {
	base := time.Duration(paymentExpirySeconds()) * time.Second
	return now.Add(payWindow(base, productDeadline(order.Product.PickupDeadline, order.Product.ExpiresAt), now))
}
