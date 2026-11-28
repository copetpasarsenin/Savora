package handlers

import (
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/saveplate/backend/models"
	"github.com/saveplate/backend/services"
)

// GetRecommendedProducts - GET /api/products/recommended
// Mengembalikan produk surplus terurut oleh ML #2 (content-based TF-IDF + FoodScore + keamanan UMKM).
func GetRecommendedProducts(c *fiber.Ctx) error {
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

	safetyByUMKM := loadUMKMSafetyMap()
	umkmNameByID := loadUMKMNameMap()

	var historyTexts []string
	if userLocal := c.Locals("user"); userLocal != nil {
		if claims, ok := userLocal.(*JWTClaims); ok && claims != nil {
			var recentOrders []models.Order
			if err := db.Preload("Product").
				Where("customer_id = ?", claims.UserID).
				Order("created_at desc").
				Limit(10).
				Find(&recentOrders).Error; err == nil {
				for _, o := range recentOrders {
					if o.Product.ID != 0 {
						historyTexts = append(historyTexts, strings.TrimSpace(o.Product.Name+" "+o.Product.Category+" "+o.Product.Description))
					}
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

	recs := services.RankRecommendedProducts(products, services.RecommendationOptions{
		Now:                time.Now(),
		Query:              query,
		Category:           category,
		ReferenceProductID: uint(refProductID),
		HistoryTexts:       historyTexts,
		SafetyByUMKM:       safetyByUMKM,
		Limit:              limit,
	})
	for i := range recs {
		recs[i].UmkmName = umkmNameByID[recs[i].UmkmID]
	}

	return c.JSON(fiber.Map{
		"mode":     mode,
		"total":    len(recs),
		"products": recs,
	})
}
