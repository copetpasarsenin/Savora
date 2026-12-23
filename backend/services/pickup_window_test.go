package services

import (
	"testing"
	"time"

	"github.com/saveplate/backend/models"
)

func TestTBufFromACMFRConfig(t *testing.T) {
	if got := tBuf(); got != 15*time.Minute {
		t.Fatalf("tBuf = %v, want 15m (Table I t_buf 0.25 jam)", got)
	}
}

func TestOrderPickupDeadline(t *testing.T) {
	loc := time.FixedZone("WIB", 7*3600)
	paid := time.Date(2026, 12, 11, 18, 55, 0, 0, loc)
	at19 := time.Date(2026, 12, 11, 19, 0, 0, 0, loc)
	cases := []struct {
		name string
		p    models.Product
		want time.Time
	}{
		{"batas 19.00 bayar 18.55 -> lantai t_buf 19.10", models.Product{PickupDeadline: &at19}, paid.Add(15 * time.Minute)},
		{"batas 1 jam lagi -> batas produk", models.Product{PickupDeadline: tp(paid.Add(time.Hour))}, paid.Add(time.Hour)},
		{"tanpa batas -> +24 jam", models.Product{}, paid.Add(24 * time.Hour)},
		{"batas lusa -> +24 jam", models.Product{PickupDeadline: tp(paid.Add(48 * time.Hour))}, paid.Add(24 * time.Hour)},
		{"fallback expires_at", models.Product{ExpiresAt: tp(paid.Add(2 * time.Hour))}, paid.Add(2 * time.Hour)},
		{"pickup didahulukan dari expires", models.Product{PickupDeadline: tp(paid.Add(time.Hour)), ExpiresAt: tp(paid.Add(3 * time.Hour))}, paid.Add(time.Hour)},
		{"bayar sesudah batas lewat -> paid + t_buf", models.Product{PickupDeadline: tp(paid.Add(-10 * time.Minute))}, paid.Add(15 * time.Minute)},
		{"tepat di lantai", models.Product{PickupDeadline: tp(paid.Add(15 * time.Minute))}, paid.Add(15 * time.Minute)},
	}
	for _, c := range cases {
		if got := OrderPickupDeadline(paid, c.p); !got.Equal(c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
	// Contoh di tugas, tanpa lantai: batas 19.00, bayar 18.30 -> 19.00 (bukan besok 18.30).
	if got := OrderPickupDeadline(paid.Add(-25*time.Minute), models.Product{PickupDeadline: &at19}); !got.Equal(at19) {
		t.Errorf("bayar 18.30: got %v, want 19.00", got)
	}
}

func TestPayWindow(t *testing.T) {
	now := time.Date(2026, 12, 11, 18, 0, 0, 0, time.UTC)
	cases := []struct {
		name string
		dl   *time.Time
		want time.Duration
	}{
		{"batas 10 detik lagi -> minimum", tp(now.Add(10 * time.Second)), minPayWindow},
		{"batas sudah lewat -> minimum", tp(now.Add(-time.Minute)), minPayWindow},
		{"batas 1 jam lagi -> aturan sekarang", tp(now.Add(time.Hour)), reserveWindow},
		{"batas 10 menit lagi -> sisa waktu", tp(now.Add(10 * time.Minute)), 10 * time.Minute},
		{"tanpa batas -> aturan sekarang", nil, reserveWindow},
	}
	for _, c := range cases {
		if got := payWindow(reserveWindow, c.dl, now); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestInvoiceExpiry(t *testing.T) {
	now := time.Date(2026, 12, 11, 18, 0, 0, 0, time.UTC)
	t.Setenv("PAYMENT_EXPIRY_SECONDS", "")
	o := models.Order{Product: models.Product{PickupDeadline: tp(now.Add(10 * time.Second))}}
	if got := invoiceExpiry(o, now); !got.Equal(now.Add(minPayWindow)) {
		t.Errorf("batas 10 detik: %v", got)
	}
	o.Product.PickupDeadline = tp(now.Add(time.Hour))
	if got := invoiceExpiry(o, now); !got.Equal(now.Add(15 * time.Minute)) {
		t.Errorf("batas 1 jam: %v", got)
	}
	if got := invoiceExpiry(models.Order{}, now); !got.Equal(now.Add(900 * time.Second)) {
		t.Errorf("tanpa produk: %v", got)
	}
	t.Setenv("PAYMENT_EXPIRY_SECONDS", "3600")
	o.Product.PickupDeadline = tp(now.Add(20 * time.Minute))
	if got := invoiceExpiry(o, now); !got.Equal(now.Add(20 * time.Minute)) {
		t.Errorf("env 1 jam, batas 20 menit: %v", got)
	}
}

func TestClosingSoonAt(t *testing.T) {
	now := time.Date(2026, 12, 11, 18, 0, 0, 0, time.UTC)
	if ClosingSoonAt(models.Product{}) != nil {
		t.Fatal("tanpa batas harus nil")
	}
	got := ClosingSoonAt(models.Product{PickupDeadline: tp(now.Add(time.Hour)), ExpiresAt: tp(now.Add(3 * time.Hour))})
	if got == nil || !got.Equal(now.Add(45*time.Minute)) {
		t.Fatalf("pickup: %v", got)
	}
	got = ClosingSoonAt(models.Product{ExpiresAt: tp(now.Add(time.Hour))})
	if got == nil || !got.Equal(now.Add(45*time.Minute)) {
		t.Fatalf("fallback expires: %v", got)
	}
	// Ambang: sisa tepat t_buf -> now == ClosingSoonAt -> belum berlabel (label bila now > nilai ini).
	at := *ClosingSoonAt(models.Product{PickupDeadline: tp(now.Add(tBuf()))})
	if now.After(at) {
		t.Fatal("sisa tepat t_buf tidak boleh berlabel")
	}
	at = *ClosingSoonAt(models.Product{PickupDeadline: tp(now.Add(tBuf() - time.Second))})
	if !now.After(at) {
		t.Fatal("sisa t_buf - 1 detik harus berlabel")
	}
}
