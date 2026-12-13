package handlers

import (
	"context"
	"math"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/saveplate/backend/models"
	"github.com/saveplate/backend/services"
)

// Analytics handlers

// umkmRevenueSum: pendapatan UMKM = subtotal tersimpan (unit_price × qty; order pra-F7: rescue_price × qty).
// Bukan total_price: service fee 5% milik platform. Dipakai juga oleh Top UMKM di dashboard admin.
const umkmRevenueSum = "COALESCE(SUM(orders.subtotal), 0)"

func GetUmkmAnalytics(c *fiber.Ctx) error {
	return c.JSON(fiber.Map{"message": "Analytics endpoint - under development"})
}

func GetProductSalesAnalytics(c *fiber.Ctx) error {
	return c.JSON(fiber.Map{"message": "Product sales analytics - under development"})
}

func GetSalesTrend(c *fiber.Ctx) error {
	return c.JSON(fiber.Map{"message": "Sales trend - under development"})
}

func GetAnalyticsDashboard(c *fiber.Ctx) error {
	return c.JSON(fiber.Map{"message": "Analytics dashboard - under development"})
}

func GetAnalyticsSales(c *fiber.Ctx) error {
	return c.JSON(fiber.Map{"message": "Analytics sales - under development"})
}

func GetProductAnalytics(c *fiber.Ctx) error {
	return c.JSON(fiber.Map{"message": "Product analytics - under development"})
}

func GetTopProducts(c *fiber.Ctx) error {
	return c.JSON(fiber.Map{"message": "Top products - under development"})
}

func formatSafetyBadge(level string, reviewCount int64) string {
	if reviewCount < 3 {
		return "Belum Cukup Data"
	}
	switch strings.ToUpper(strings.TrimSpace(level)) {
	case models.KeywordGawat:
		return "Gawat"
	case models.KeywordWarning:
		return "Warning"
	default:
		return "Aman"
	}
}

func GetUmkmInsight(c *fiber.Ctx) error {
	db := services.GetDB()
	umkmID := c.Params("umkm_id")

	var totalRevenue float64
	var totalUnits int64

	// Hitung hanya dari pesanan yang lolos verifikasi pickup (C1–C7: COMPLETED, PAID, completed_at terisi, berat & qty > 0)
	verifiedWhere := `products.umkm_id = ? AND orders.status = ? AND orders.payment_status = ?
		AND orders.completed_at IS NOT NULL AND orders.weight_per_portion_snapshot > 0 AND orders.quantity > 0`

	db.Model(&models.Order{}).
		Joins("JOIN products ON products.id = orders.product_id").
		Where(verifiedWhere, umkmID, models.OrderCompleted, models.PaymentPaid).
		Select(umkmRevenueSum).Scan(&totalRevenue)

	db.Model(&models.Order{}).
		Joins("JOIN products ON products.id = orders.product_id").
		Where(verifiedWhere, umkmID, models.OrderCompleted, models.PaymentPaid).
		Select("COALESCE(SUM(orders.quantity), 0)").Scan(&totalUnits)

	type TopProduct struct {
		ProductID   uint    `json:"product_id"`
		Name        string  `json:"name"`
		Category    string  `json:"category"`
		UnitsSold   int     `json:"units_sold"`
		Revenue     float64 `json:"revenue"`
		OrdersCount int     `json:"orders_count"`
	}

	var topProducts []TopProduct
	db.Model(&models.Order{}).
		Joins("JOIN products ON products.id = orders.product_id").
		Where(verifiedWhere, umkmID, models.OrderCompleted, models.PaymentPaid).
		Select("products.id as product_id, products.name, products.category, SUM(orders.quantity) as units_sold, " + umkmRevenueSum + " as revenue, COUNT(orders.id) as orders_count").
		Group("products.id, products.name, products.category").
		Order("units_sold DESC").
		Limit(3).
		Scan(&topProducts)

	// Agregat rating & jumlah ulasan asli dari tabel reviews
	var reviewStats struct {
		AvgRating   float64
		ReviewCount int64
	}
	db.Model(&models.Review{}).
		Where("target_id = ?", umkmID).
		Select("COALESCE(AVG(rating), 0) as avg_rating, COUNT(*) as review_count").
		Scan(&reviewStats)
	avgRating := math.Round(reviewStats.AvgRating*10) / 10

	// Agregat keyword safety 30 hari terakhir dari tabel review_keywords & keyword_scores
	type keywordAgg struct {
		Keyword string `json:"keyword"`
		Count   int    `json:"count"`
	}
	thirtyDaysAgo := time.Now().AddDate(0, 0, -30)

	var topPositive []keywordAgg
	db.Raw(`
		SELECT rk.keyword, COUNT(*) as count
		FROM review_keywords rk
		JOIN reviews r ON r.id = rk.review_id
		WHERE r.target_id = ? AND r.created_at > ? AND rk.level = ?
		GROUP BY rk.keyword
		ORDER BY count DESC
		LIMIT 5
	`, umkmID, thirtyDaysAgo, models.KeywordAman).Scan(&topPositive)

	var topNegative []keywordAgg
	db.Raw(`
		SELECT rk.keyword, COUNT(*) as count
		FROM review_keywords rk
		JOIN reviews r ON r.id = rk.review_id
		WHERE r.target_id = ? AND r.created_at > ? AND rk.level IN (?, ?)
		GROUP BY rk.keyword
		ORDER BY count DESC
		LIMIT 5
	`, umkmID, thirtyDaysAgo, models.KeywordWarning, models.KeywordGawat).Scan(&topNegative)

	if topPositive == nil {
		topPositive = []keywordAgg{}
	}
	if topNegative == nil {
		topNegative = []keywordAgg{}
	}

	var keywordScore models.KeywordScore
	if err := db.Where("umkm_id = ?", umkmID).First(&keywordScore).Error; err != nil {
		var prof models.UMKMProfile
		if err2 := db.Where("user_id = ?", umkmID).First(&prof).Error; err2 == nil && prof.ID != 0 {
			db.Where("umkm_id = ?", prof.ID).First(&keywordScore)
		}
	}
	safetyBadge := formatSafetyBadge(keywordScore.SafetyLevel, reviewStats.ReviewCount)

	// Ringkasan insight operasional (Hybrid LLM dengan fallback deterministik)
	topProductNames := make([]string, 0, len(topProducts))
	for _, p := range topProducts {
		topProductNames = append(topProductNames, p.Name)
	}
	posWords := make([]string, 0, len(topPositive))
	for _, k := range topPositive {
		posWords = append(posWords, k.Keyword)
	}
	negWords := make([]string, 0, len(topNegative))
	for _, k := range topNegative {
		negWords = append(negWords, k.Keyword)
	}

	insightInput := services.UMKMInsightSummaryInput{
		UMKMID:       umkmID,
		TotalRevenue: totalRevenue,
		TotalUnits:   totalUnits,
		AvgRating:    avgRating,
		ReviewCount:  reviewStats.ReviewCount,
		SafetyBadge:  safetyBadge,
		TopProducts:  topProductNames,
		TopPositive:  posWords,
		TopNegative:  negWords,
	}

	var aiInsight services.LLMInsightSummary
	llmClient := services.NewLLMClientFromEnv()
	if llmClient.Enabled() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		if res, err := llmClient.SummarizeUMKMInsight(ctx, insightInput); err == nil && res != nil {
			aiInsight = *res
		} else {
			aiInsight = services.BuildDeterministicInsightSummary(insightInput)
		}
	} else {
		aiInsight = services.BuildDeterministicInsightSummary(insightInput)
	}

	return c.JSON(fiber.Map{
		"umkm_id":       umkmID,
		"avg_rating":    avgRating,
		"review_count":  reviewStats.ReviewCount,
		"total_revenue": totalRevenue,
		"total_units":   totalUnits,
		"top_products":  topProducts,
		"keyword_safety": fiber.Map{
			"badge":        safetyBadge,
			"top_positive": topPositive,
			"top_negative": topNegative,
		},
		"ai_insight": aiInsight,
	})
}

func GetListingMetrics(c *fiber.Ctx) error {
	db := services.GetDB()
	umkmID := c.Params("umkm_id")

	var products []models.Product
	db.Where("umkm_id = ?", umkmID).Order("id ASC").Find(&products)

	type salesAgg struct {
		ProductID   uint
		UnitsSold   int
		Revenue     float64
		OrdersCount int
	}
	verifiedWhere := `products.umkm_id = ? AND orders.status = ? AND orders.payment_status = ?
		AND orders.completed_at IS NOT NULL AND orders.weight_per_portion_snapshot > 0 AND orders.quantity > 0`

	var aggs []salesAgg
	db.Model(&models.Order{}).
		Joins("JOIN products ON products.id = orders.product_id").
		Where(verifiedWhere, umkmID, models.OrderCompleted, models.PaymentPaid).
		Select("orders.product_id as product_id, COALESCE(SUM(orders.quantity), 0) as units_sold, " + umkmRevenueSum + " as revenue, COUNT(orders.id) as orders_count").
		Group("orders.product_id").
		Scan(&aggs)

	salesByProduct := make(map[uint]salesAgg, len(aggs))
	for _, a := range aggs {
		salesByProduct[a.ProductID] = a
	}

	type listingMetric struct {
		ProductID      uint    `json:"product_id"`
		Name           string  `json:"name"`
		UnitsSold      int     `json:"units_sold"`
		Revenue        float64 `json:"revenue"`
		OrdersCount    int     `json:"orders_count"`
		StockLeft      int     `json:"stock_left"`
		SellThrough    float64 `json:"sell_through"`
		Views          int     `json:"views"`
		CTR            float64 `json:"ctr"`
		ConversionRate float64 `json:"conversion_rate"`
	}

	result := make([]listingMetric, 0, len(products))
	for _, p := range products {
		agg := salesByProduct[p.ID]
		denom := agg.UnitsSold + p.Stock
		sellThrough := 0.0
		if denom > 0 {
			sellThrough = float64(agg.UnitsSold) / float64(denom)
		}
		result = append(result, listingMetric{
			ProductID:      p.ID,
			Name:           p.Name,
			UnitsSold:      agg.UnitsSold,
			Revenue:        agg.Revenue,
			OrdersCount:    agg.OrdersCount,
			StockLeft:      p.Stock,
			SellThrough:    sellThrough,
			Views:          0,
			CTR:            0,
			ConversionRate: 0,
		})
	}

	return c.JSON(result)
}
