package services

import (
	"fmt"
	"log"
	"math"
	"os"
	"strings"
	"time"

	"github.com/saveplate/backend/models"
	"github.com/saveplate/backend/services/acmfr"
	"gorm.io/gorm"
)

// Harga dinamis F7 (USULAN_INTEGRASI_ACMFR §8). Rumus ada di acmfr.PriceFor; di sini hanya
// pemetaan Savora: kapan harga dinamis tidak berlaku ("off") dan sumber prior yang sama dengan adapter.

// Alasan harga dinamis tidak berlaku (Price.Reason). Urutan cek = urutan spek 3a–3d.
const (
	PricingOffProduct         = "DISABLED_BY_PRODUCT" // products.dynamic_pricing_enabled = false
	PricingOffKillSwitch      = "KILL_SWITCH"         // env DYNAMIC_PRICING=off
	PricingOffInvalidMin      = "INVALID_MIN_PRICE"   // bukan 0 < min_price <= rescue_price
	PricingOffNoDeadline      = "NO_DEADLINE"         // tanpa pickup_deadline maupun expires_at
	PricingOffUnknownCategory = "UNKNOWN_CATEGORY"    // kategori tanpa prior H_cat/q̄_c
)

// DynamicPricingKillSwitch: env DYNAMIC_PRICING=off mematikan harga dinamis global (kosong = on).
// Dibaca per panggilan supaya bisa diubah tanpa restart di tes.
func DynamicPricingKillSwitch() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv("DYNAMIC_PRICING")), "off")
}

// ValidMinPrice = syarat P_min Savora (keputusan §8 #5).
func ValidMinPrice(minPrice, rescuePrice float64) bool {
	return minPrice > 0 && minPrice <= rescuePrice
}

// dynamicPricingOff = satu-satunya penentu off. "" = harga dinamis berlaku.
func dynamicPricingOff(enabled bool, rescuePrice, minPrice float64, hasDeadline bool) string {
	switch {
	case !enabled:
		return PricingOffProduct
	case DynamicPricingKillSwitch():
		return PricingOffKillSwitch
	case !ValidMinPrice(minPrice, rescuePrice):
		return PricingOffInvalidMin
	case !hasDeadline:
		return PricingOffNoDeadline
	}
	return ""
}

// pricingFields = kolom produk yang dibutuhkan harga (dipakai adapter dan models.Product).
type pricingFields struct {
	Category                string
	Stock, InitialStock     int
	PickupDeadline, Expires *time.Time
	RescuePrice, MinPrice   float64
	Enabled                 bool
}

// acmfrPricing memetakan kolom harga ke acmfr.Product dan menentukan off.
// Jurnal: P_orig = harga listing sebelum diskon dinamis; di Savora itu rescue_price. Jangan diganti ke original_price.
// Tanpa tenggat: T_deadline = +Inf (S_urg = 0, tanpa NaN); off = NO_DEADLINE membuat P_min = P_orig.
func acmfrPricing(f pricingFields, now time.Time) (acmfr.Product, string) {
	dl := f.PickupDeadline
	if dl == nil {
		dl = f.Expires
	}
	tDeadline := math.Inf(1)
	if dl != nil {
		tDeadline = dl.Sub(now).Hours()
	}
	off := dynamicPricingOff(f.Enabled, f.RescuePrice, f.MinPrice, dl != nil)
	pMin := f.MinPrice
	if off != "" {
		pMin = f.RescuePrice
	}
	return acmfr.Product{
		Category:  models.ClusterOf(f.Category),
		Q:         f.Stock,
		Q0:        f.InitialStock,
		TDeadline: tDeadline,
		POrig:     f.RescuePrice,
		PMin:      pMin,
	}, off
}

// acmfrPricingPriors = H_cat statis + q̄_c dari seluruh katalog: sumber yang sama dengan adapter.
func acmfrPricingPriors(stockByCat map[string][2]int) (qBar, hCat map[string]float64) {
	hCat = make(map[string]float64, len(acmfrHCat))
	for k, v := range acmfrHCat {
		hCat[k] = v
	}
	return acmfrQBarCat(stockByCat), hCat
}

func loadStockByCat(db *gorm.DB) (map[string][2]int, error) {
	var stocks []struct {
		Category string
		Sum, N   int
	}
	if err := db.Raw(`
		SELECT category, SUM(initial_stock) AS sum, COUNT(*) AS n
		FROM products WHERE initial_stock > 0 GROUP BY category`).Scan(&stocks).Error; err != nil {
		return nil, fmt.Errorf("q_bar: %w", err)
	}
	out := make(map[string][2]int, len(stocks))
	for _, s := range stocks {
		out[s.Category] = [2]int{s.Sum, s.N}
	}
	return out, nil
}

// LoadPricingPriors membaca prior harga dari DB (satu query). Dipakai list dan checkout.
func LoadPricingPriors(db *gorm.DB) (acmfr.Priors, error) {
	s, err := loadStockByCat(db)
	if err != nil {
		return acmfr.Priors{}, fmt.Errorf("pricing priors: %w", err)
	}
	qBar, hCat := acmfrPricingPriors(s)
	return acmfr.Priors{QBarCat: qBar, HCat: hCat}, nil
}

// PriceProduct = harga satu produk saat now. Tidak bergantung RANKER maupun user.
// Kategori tanpa prior tidak menggagalkan list/checkout: dijual di rescue_price (UNKNOWN_CATEGORY).
func PriceProduct(p models.Product, priors acmfr.Priors, now time.Time) acmfr.Price {
	ap, off := acmfrPricing(pricingFields{
		Category: p.Category, Stock: p.Stock, InitialStock: p.InitialStock,
		PickupDeadline: p.PickupDeadline, Expires: p.ExpiresAt,
		RescuePrice: p.RescuePrice, MinPrice: p.MinPrice, Enabled: p.DynamicPricingOn(),
	}, now)
	cfg := acmfr.DefaultConfig()
	price, err := acmfr.PriceFor(ap, 0, priors, cfg, "", off)
	if err != nil {
		log.Printf("⚠️ harga dinamis produk %d: %v; dijual di rescue_price", p.ID, err)
		return acmfr.PriceAt(ap, 0, cfg, "", PricingOffUnknownCategory) // S_urg tidak terdefinisi, dipakai 0
	}
	return price
}
