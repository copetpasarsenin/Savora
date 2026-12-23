package services

import (
	"errors"
	"fmt"
	"time"

	"github.com/saveplate/backend/models"
	"gorm.io/gorm"
)

// Veto GAWAT di luar ranker (G7/WP-12). safety_s dihitung dengan sumber dan aturan yang sama dengan
// adapter AC-MFR untuk Pers. (1): review_keywords dalam jendela acmfrSafetyWindowDays + KeywordSafetyLevel.
// keyword_scores sengaja tidak dipakai untuk veto karena nilainya tidak meluruh setelah jendela 30 hari.
// Query di sini harus tetap identik dengan loadACMFRData (dijaga TestSafetyGateMatchesACMFRAdapter).

// ErrProductSafetyBlocked: penjual sedang GAWAT, produk tidak boleh tampil ke pembeli maupun dipesan.
var ErrProductSafetyBlocked = errors.New("produk sedang tidak tersedia karena laporan keamanan pangan dari pembeli")

// SafetyWindowSince = batas bawah created_at review yang dihitung untuk safety_s.
func SafetyWindowSince(now time.Time) time.Time {
	return now.AddDate(0, 0, -acmfrSafetyWindowDays)
}

// loadSellerKeywords: hitungan keyword per penjual (users.id) dalam jendela; sellerIDs kosong = semua penjual.
func loadSellerKeywords(db *gorm.DB, since time.Time, sellerIDs []uint) (map[uint]acmfrKeywords, error) {
	var kws []struct {
		TargetID     uint
		Level        string
		N, Customers int
	}
	q := db.Table("review_keywords rk").
		Select("r.target_id, rk.level, COUNT(*) AS n, COUNT(DISTINCT r.reviewer_id) AS customers").
		Joins("JOIN reviews r ON r.id = rk.review_id").
		Where("r.created_at > ?", since)
	if len(sellerIDs) > 0 {
		q = q.Where("r.target_id IN ?", sellerIDs)
	}
	if err := q.Group("r.target_id, rk.level").Scan(&kws).Error; err != nil {
		return nil, fmt.Errorf("safety gate: keywords: %w", err)
	}
	out := map[uint]acmfrKeywords{}
	for _, k := range kws {
		c := out[k.TargetID]
		switch k.Level {
		case models.KeywordAman:
			c.Aman = k.N
		case models.KeywordWarning:
			c.Warning = k.N
		case models.KeywordGawat:
			c.Gawat, c.GawatCustomers = k.N, k.Customers
		}
		out[k.TargetID] = c
	}
	return out, nil
}

// SellerSafetyLevels: users.id -> AMAN/WARNING/GAWAT untuk penjual yang punya keyword di jendela.
// Penjual yang tidak ada di map = AMAN (sama dengan adapter: tanpa review = AMAN).
func SellerSafetyLevels(db *gorm.DB, now time.Time, sellerIDs ...uint) (map[uint]string, error) {
	kws, err := loadSellerKeywords(db, SafetyWindowSince(now), sellerIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[uint]string, len(kws))
	for id, k := range kws {
		out[id] = KeywordSafetyLevel(k.Aman, k.Warning, k.Gawat, k.GawatCustomers)
	}
	return out, nil
}

// GawatSellerIDs: himpunan users.id penjual dengan safety_s = GAWAT saat ini.
func GawatSellerIDs(db *gorm.DB, now time.Time) (map[uint]bool, error) {
	levels, err := SellerSafetyLevels(db, now)
	if err != nil {
		return nil, err
	}
	out := map[uint]bool{}
	for id, lvl := range levels {
		if lvl == models.KeywordGawat {
			out[id] = true
		}
	}
	return out, nil
}

// SellerIsGawat: cek satu penjual (dipakai CreateOrder di dalam transaksi).
func SellerIsGawat(db *gorm.DB, sellerID uint, now time.Time) (bool, error) {
	levels, err := SellerSafetyLevels(db, now, sellerID)
	if err != nil {
		return false, err
	}
	return levels[sellerID] == models.KeywordGawat, nil
}

// ExcludeGawatProducts membuang produk milik penjual GAWAT. keepID (opsional, 0 = tidak ada) tetap
// dipertahankan, mis. produk referensi mode "produk serupa" yang hanya dipakai sebagai teks acuan.
func ExcludeGawatProducts(products []models.Product, gawat map[uint]bool, keepID uint) []models.Product {
	if len(gawat) == 0 {
		return products
	}
	out := make([]models.Product, 0, len(products))
	for _, p := range products {
		if gawat[p.UmkmID] && (keepID == 0 || p.ID != keepID) {
			continue
		}
		out = append(out, p)
	}
	return out
}

// IsFTIBlocked: label Food Trust Index yang tidak boleh dipesan (checkout) maupun direkomendasikan.
func IsFTIBlocked(status string) bool {
	return status == "Tidak Disarankan Dijual" || status == "Tidak Layak Konsumsi"
}

// ExcludeFTIBlocked membuang produk berlabel FTI terblokir. keepID sama dengan ExcludeGawatProducts.
func ExcludeFTIBlocked(products []models.Product, keepID uint) []models.Product {
	out := make([]models.Product, 0, len(products))
	for _, p := range products {
		if IsFTIBlocked(p.FoodTrustStatus) && (keepID == 0 || p.ID != keepID) {
			continue
		}
		out = append(out, p)
	}
	return out
}
