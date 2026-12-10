package models

import (
	"time"
)

type Product struct {
	ID                 uint       `gorm:"primaryKey" json:"id"`
	UmkmID             uint       `json:"umkm_id"`
	Name               string     `json:"name"`
	Category           string     `json:"category"`
	Description        string     `json:"description"`
	PhotoURL           string     `json:"photo_url"`
	OriginalPrice      float64    `json:"original_price"`
	RescuePrice        float64    `json:"rescue_price"`
	MinPrice           float64    `json:"min_price"` // guardrail harga minimum (REVISI #34)
	Stock              int        `json:"stock"`
	InitialStock       int        `gorm:"not null;default:0" json:"initial_stock"` // q_0 AC-MFR; 0 = data lama -> ESTIMATED_STOCK_RATIO
	WeightPerPortion   float64    `json:"weight_per_portion"`
	PickupAddress      string     `json:"pickup_address"`
	FoodTrustStatus    string     `json:"food_trust_status"` // Fresh, Layak Dijual, Segera Dijual, dll
	FoodScore          int        `json:"food_score"`        // 0-100, decay seiring waktu
	ProductionTime     *time.Time `json:"production_time"`
	ExpiresAt          *time.Time `json:"expires_at"`
	PickupDeadline     *time.Time `gorm:"type:timestamptz" json:"pickup_deadline"`                      // t_deadline AC-MFR, <= expires_at
	PackagingCondition string     `json:"packaging_condition"`                                          // Baik, Standar, Rusak
	StorageMethod      string     `json:"storage_method"`                                               // Sesuai, Tidak Sesuai
	Status             string     `json:"status"`                                                       // Aktif, Habis, Kedaluwarsa, Limbah, Suspended
	Tags               []string   `gorm:"type:jsonb;serializer:json;not null;default:'[]'" json:"tags"` // subset AllowedProductTags
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
}

// Konstanta status produk (nilai kanonik dalam Bahasa Indonesia)
const (
	ProductStatusAktif       = "Aktif"
	ProductStatusHabis       = "Habis"
	ProductStatusKedaluwarsa = "Kedaluwarsa"
	ProductStatusLimbah      = "Limbah"
	ProductStatusSuspended   = "Suspended" // dari admin moderation
)
