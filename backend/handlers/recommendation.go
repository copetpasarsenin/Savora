package handlers

import (
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/saveplate/backend/models"
	"github.com/saveplate/backend/services"
)

const legacyHistoryWindow = 10

// GetRecommendedProducts - GET /api/products/recommended
// Mengembalikan produk surplus terurut oleh ML #2 (content-based TF-IDF + FoodScore + keamanan UMKM),
// atau oleh AC-MFR sesuai flag RANKER (lihat recommendation_acmfr.go).
func GetRecommendedProducts(c *fiber.Ctx) error {
	ranker := selectRanker(c)
	if ranker == rankerACMFR {
		return recommendACMFR(c)
	}
	db := services.GetDB()

	query := strings.TrimSpace(c.Query("q"))
	category := strings.TrimSpace(c.Query("category"))
	refProductID := c.QueryInt("product_id", 0)
	if refProductID < 0 {
		refProductID = 0
	}
	limit := c.QueryInt("limit", 8)

	var products []models.Product
	if err := db.Where("status = ? AND stock > 0", models.ProductStatusAktif).Find(&products).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Gagal memuat daftar produk rekomendasi",
		})
	}

	// Veto GAWAT (Pers. (1)) di depan ranker legacy & produk serupa; bobot legacy tidak diubah.
	// Produk referensi tetap disimpan hanya sebagai teks acuan (ranker tidak pernah mengembalikannya).
	gawat, err := services.GawatSellerIDs(db, acmfrNow())
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Gagal memuat daftar produk rekomendasi",
		})
	}
	products = services.ExcludeGawatProducts(products, gawat, uint(refProductID))
	products = services.ExcludeDeadlineUnreachable(products, acmfrNow(), uint(refProductID))

	products = services.ExcludeFTIBlocked(products, uint(refProductID))

	safetyByUMKM := loadUMKMSafetyMap()
	umkmNameByID := loadUMKMNameMap()

	var historyTexts []string
	if userLocal := c.Locals("user"); userLocal != nil {
		if claims, ok := userLocal.(*JWTClaims); ok && claims != nil {
			if history, err := services.LoadPurchaseHistory(db, claims.UserID); err == nil {
				// Ranker TF-IDF lama tetap memakai 10 pembelian sah terbaru (jendela sama seperti sebelumnya).
				if len(history) > legacyHistoryWindow {
					history = history[:legacyHistoryWindow]
				}
				for _, h := range history {
					historyTexts = append(historyTexts, strings.TrimSpace(h.Product.Name+" "+h.Product.Category+" "+h.Product.Description))
				}
			}
		}
	}

	mode := "cold_start"
	switch {
	case refProductID > 0:
		mode = "similar_product"
	case query != "":
		mode = "query"
	case len(historyTexts) > 0:
		mode = "personalized"
	}

	now := acmfrNow() // seam jam yang sama dengan AC-MFR (produksi: time.Now); harga ikut jam ini
	priors, err := services.LoadPricingPriors(db)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Gagal memuat daftar produk rekomendasi",
		})
	}
	recs := services.RankRecommendedProducts(products, services.RecommendationOptions{
		Now:                now,
		Query:              query,
		Category:           category,
		ReferenceProductID: uint(refProductID),
		HistoryTexts:       historyTexts,
		SafetyByUMKM:       safetyByUMKM,
		Limit:              limit,
	})
	for i := range recs {
		recs[i].UmkmName = umkmNameByID[recs[i].UmkmID]
		recs[i].Pricing = services.PriceProduct(recs[i].Product, priors, now)
		recs[i].ClosingSoonAt = services.ClosingSoonAt(recs[i].Product)
	}
	if ranker == rankerShadow {
		shadowACMFR(c, recs)
	}

	return c.JSON(fiber.Map{
		"mode":     mode,
		"total":    len(recs),
		"products": recs,
	})
}
