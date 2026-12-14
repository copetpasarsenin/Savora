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

// DeadlineUnreachable = veto L1 DEADLINE_UNREACHABLE Pers. (1) tanpa lokasi pembeli: t_travel = 0
// (cabang COARSE_LOCATION Table II), jadi now + t_buf > batas ambil. Karena t_travel >= 0, produk yang
// lolos di sini belum tentu terkejar oleh pembeli jauh, tetapi yang gagal tidak terkejar oleh siapa pun.
// Batas ambil sama dengan ranker (pickup_deadline, fallback expires_at); tanpa keduanya = tidak diveto.
func DeadlineUnreachable(p models.Product, now time.Time) bool {
	at := ClosingSoonAt(p)
	return at != nil && now.After(*at)
}

// ExcludeDeadlineUnreachable membuang produk yang DeadlineUnreachable. keepID sama dengan ExcludeGawatProducts.
func ExcludeDeadlineUnreachable(products []models.Product, now time.Time, keepID uint) []models.Product {
	out := make([]models.Product, 0, len(products))
	for _, p := range products {
		if DeadlineUnreachable(p, now) && (keepID == 0 || p.ID != keepID) {
			continue
		}
		out = append(out, p)
	}
	return out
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
