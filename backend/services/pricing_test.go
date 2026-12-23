package services

import (
	"testing"
	"time"

	"github.com/saveplate/backend/models"
	"github.com/saveplate/backend/services/acmfr"
)

func pricingPriors() acmfr.Priors {
	qBar, hCat := acmfrPricingPriors(nil)
	return acmfr.Priors{QBarCat: qBar, HCat: hCat}
}

// Produk mendesak: deadline 10 menit (H=4 jam), stok penuh -> S_urg ~0.80, tier High Urgency.
func urgentProduct(now time.Time) models.Product {
	dl := now.Add(10 * time.Minute)
	on := true
	return models.Product{
		ID: 1, Category: "Makanan Siap Saji", Stock: 10, InitialStock: 10, PickupDeadline: &dl,
		OriginalPrice: 50000, RescuePrice: 20000, MinPrice: 12000, DynamicPricingEnabled: &on,
	}
}

func TestPriceProductActive(t *testing.T) {
	t.Setenv("DYNAMIC_PRICING", "")
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	got := PriceProduct(urgentProduct(now), pricingPriors(), now)
	// P_orig = rescue_price (20000), bukan original_price (50000).
	if got.Tier != "High Urgency" || got.UnitPrice != 12000 || got.POrig != 20000 || got.PMin != 12000 || !got.DynamicActive || got.Reason != "" {
		t.Fatalf("got %+v", got)
	}
}

func TestPriceProductOffConditions(t *testing.T) {
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	off := false
	cases := []struct {
		name   string
		mod    func(*models.Product)
		env    string
		reason string
	}{
		{"3a flag produk false", func(p *models.Product) { p.DynamicPricingEnabled = &off }, "", PricingOffProduct},
		{"3b kill-switch", func(*models.Product) {}, "off", PricingOffKillSwitch},
		{"3b kill-switch huruf besar", func(*models.Product) {}, " OFF ", PricingOffKillSwitch},
		{"3c min_price 0", func(p *models.Product) { p.MinPrice = 0 }, "", PricingOffInvalidMin},
		{"3c min_price negatif", func(p *models.Product) { p.MinPrice = -5 }, "", PricingOffInvalidMin},
		{"3c min_price > rescue_price", func(p *models.Product) { p.MinPrice = 20001 }, "", PricingOffInvalidMin},
		{"3d tanpa deadline", func(p *models.Product) { p.PickupDeadline, p.ExpiresAt = nil, nil }, "", PricingOffNoDeadline},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("DYNAMIC_PRICING", c.env)
			p := urgentProduct(now)
			c.mod(&p)
			got := PriceProduct(p, pricingPriors(), now)
			if got.UnitPrice != p.RescuePrice || got.PCurrRaw != p.RescuePrice || got.PMin != p.RescuePrice ||
				got.DynamicActive || got.Reason != c.reason {
				t.Fatalf("got %+v, want unit = rescue_price %v, reason %s", got, p.RescuePrice, c.reason)
			}
		})
	}
}

func TestPriceProductDefaults(t *testing.T) {
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	t.Setenv("DYNAMIC_PRICING", "")
	p := urgentProduct(now)
	p.DynamicPricingEnabled = nil // belum dibaca dari DB = default on
	if got := PriceProduct(p, pricingPriors(), now); !got.DynamicActive {
		t.Fatalf("nil harus dianggap aktif: %+v", got)
	}
	// Tanpa deadline: S_urg 0 terdefinisi (bukan NaN), tier Normal.
	p.PickupDeadline = nil
	if got := PriceProduct(p, pricingPriors(), now); got.SUrg != 0 || got.Tier != "Normal" {
		t.Fatalf("tanpa deadline: %+v", got)
	}
	// Deadline sudah lewat: tidak NaN.
	past := now.Add(-time.Hour)
	p.PickupDeadline = &past
	if got := PriceProduct(p, pricingPriors(), now); got.SUrg != got.SUrg || got.SUrg <= 0 {
		t.Fatalf("deadline lewat: %+v", got)
	}
}

// K6: kategori tanpa prior tidak menggagalkan list/checkout; dijual di rescue_price.
func TestPriceProductUnknownCategory(t *testing.T) {
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	got := PriceProduct(urgentProduct(now), acmfr.Priors{}, now)
	if got.UnitPrice != 20000 || got.DynamicActive || got.Reason != PricingOffUnknownCategory {
		t.Fatalf("got %+v", got)
	}
}
