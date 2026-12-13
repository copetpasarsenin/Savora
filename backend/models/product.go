package models

import (
	"time"

	"gorm.io/gorm"
)

type Product struct {
	ID            uint    `gorm:"primaryKey" json:"id"`
	UmkmID        uint    `json:"umkm_id"`
	Name          string  `json:"name"`
	Category      string  `json:"category"`
	Description   string  `json:"description"`
	PhotoURL      string  `json:"photo_url"`
	OriginalPrice float64 `json:"original_price"`
	RescuePrice   float64 `json:"rescue_price"`
	MinPrice      float64 `json:"min_price"` // P_min harga dinamis F7; sah bila 0 < min_price <= rescue_price
	// F7: harga dinamis per produk. *bool supaya false tersimpan (GORM melewati false pada kolom ber-default)
	// dan nil = tidak dikirim. Dinormalisasi nil -> true oleh hook di bawah, jadi tidak pernah null di JSON.
	DynamicPricingEnabled *bool      `gorm:"not null;default:true" json:"dynamic_pricing_enabled"`
	Stock                 int        `json:"stock"`
	InitialStock          int        `gorm:"not null;default:0" json:"initial_stock"` // q_0 AC-MFR; 0 = data lama -> ESTIMATED_STOCK_RATIO
	WeightPerPortion      float64    `json:"weight_per_portion"`
	PickupAddress         string     `json:"pickup_address"`
	FoodTrustStatus       string     `json:"food_trust_status"` // Fresh, Layak Dijual, Segera Dijual, dll
	FoodScore             int        `json:"food_score"`        // 0-100, decay seiring waktu
	ProductionTime        *time.Time `json:"production_time"`
	ExpiresAt             *time.Time `json:"expires_at"`
	PickupDeadline        *time.Time `gorm:"type:timestamptz" json:"pickup_deadline"`                      // t_deadline AC-MFR, <= expires_at
	PackagingCondition    string     `json:"packaging_condition"`                                          // Baik, Standar, Rusak
	StorageMethod         string     `json:"storage_method"`                                               // Sesuai, Tidak Sesuai
	Status                string     `json:"status"`                                                       // Aktif, Habis, Kedaluwarsa, Limbah, Suspended
	Tags                  []string   `gorm:"type:jsonb;serializer:json;not null;default:'[]'" json:"tags"`      // subset AllowedProductTags
	Allergens             []string   `gorm:"type:jsonb;serializer:json;not null;default:'[]'" json:"allergens"` // subset AllowedAllergens; info pembeli, bukan fitur AC-MFR
	CreatedAt             time.Time  `json:"created_at"`
	UpdatedAt             time.Time  `json:"updated_at"`
}

// Konstanta status produk (nilai kanonik dalam Bahasa Indonesia)
const (
	ProductStatusAktif       = "Aktif"
	ProductStatusHabis       = "Habis"
	ProductStatusKedaluwarsa = "Kedaluwarsa"
	ProductStatusLimbah      = "Limbah"
	ProductStatusSuspended   = "Suspended" // dari admin moderation
)

// DynamicPricingOn: nil (tidak dikirim / belum dibaca dari DB) = default true.
func (p *Product) DynamicPricingOn() bool {
	return p.DynamicPricingEnabled == nil || *p.DynamicPricingEnabled
}

// normalizeDynamicPricing mengisi nil -> true (= default DB) supaya respons API tidak berisi null.
func (p *Product) normalizeDynamicPricing() {
	if p.DynamicPricingEnabled == nil {
		on := true
		p.DynamicPricingEnabled = &on
	}
}

func (p *Product) AfterFind(*gorm.DB) error   { p.normalizeDynamicPricing(); return nil }
func (p *Product) AfterCreate(*gorm.DB) error { p.normalizeDynamicPricing(); return nil }
