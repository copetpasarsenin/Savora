package services

import (
	"testing"
	"time"

	"github.com/saveplate/backend/models"
)

func TestComputeFoodScore_PRD126Benchmarks(t *testing.T) {
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	prodTime := now.Add(-0 * time.Hour)
	exp8h := now.Add(8 * time.Hour)

	makeProduct := func(remHours float64, status, trust string, stock int) models.Product {
		pTime := now.Add(-time.Duration((8.0-remHours)*60) * time.Minute)
		eTime := now.Add(time.Duration(remHours*60) * time.Minute)
		return models.Product{
			ID:              1,
			Status:          status,
			FoodTrustStatus: trust,
			Stock:           stock,
			ProductionTime:  &pTime,
			ExpiresAt:       &eTime,
		}
	}

	cases := []struct {
		name     string
		remHours float64
		want     int
		wantOK   bool
	}{
		{"8h_left", 8, 100, true},
		{"6h_left", 6, 83, true},
		{"4h_left", 4, 64, true},
		{"2h_left", 2, 41, true},
		{"1h_left", 1, 26, true},
		{"0h_left", 0, 0, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := makeProduct(tc.remHours, models.ProductStatusAktif, "Fresh", 3)
			score, _, ok := ComputeFoodScore(p, now)
			if score != tc.want || ok != tc.wantOK {
				t.Fatalf("got (score=%d, ok=%v), want (%d, %v)", score, ok, tc.want, tc.wantOK)
			}
		})
	}

	// Ineligible edge cases
	zeroStock := models.Product{Status: models.ProductStatusAktif, FoodTrustStatus: "Fresh", Stock: 0, ProductionTime: &prodTime, ExpiresAt: &exp8h}
	if _, _, ok := ComputeFoodScore(zeroStock, now); ok {
		t.Fatal("expected stock=0 to be ineligible")
	}
	inactive := models.Product{Status: models.ProductStatusHabis, FoodTrustStatus: "Fresh", Stock: 3, ProductionTime: &prodTime, ExpiresAt: &exp8h}
	if _, _, ok := ComputeFoodScore(inactive, now); ok {
		t.Fatal("expected status!=Aktif to be ineligible")
	}
	unsafeTrust := models.Product{Status: models.ProductStatusAktif, FoodTrustStatus: "Tidak Layak Konsumsi", Stock: 3, ProductionTime: &prodTime, ExpiresAt: &exp8h}
	if _, _, ok := ComputeFoodScore(unsafeTrust, now); ok {
		t.Fatal("expected Tidak Layak Konsumsi to be ineligible")
	}
}

func TestRankRecommendedProducts_Scenarios(t *testing.T) {
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	prodBase := now.Add(-2 * time.Hour)
	expFresh := now.Add(6 * time.Hour)  // 6/8 left -> low urgency (0.25)
	expUrgent := now.Add(1 * time.Hour) // 1/8 left -> high urgency (0.875)
	prodUrgent := now.Add(-7 * time.Hour)

	candidates := []models.Product{
		{
			ID: 1, UmkmID: 10, Name: "Nasi Campur Bali Ayam", Category: "Nasi",
			Description:   "Nasi campur ayam suwir dan sambal matah hangat",
			OriginalPrice: 30000, RescuePrice: 15000, Stock: 5,
			FoodTrustStatus: "Fresh", Status: models.ProductStatusAktif,
			ProductionTime: &prodBase, ExpiresAt: &expFresh,
		},
		{
			ID: 2, UmkmID: 20, Name: "Roti Sourdough Artisan Bakery", Category: "Bakery",
			Description:   "Roti sourdough panggang pagi renyah lembut",
			OriginalPrice: 40000, RescuePrice: 20000, Stock: 3,
			FoodTrustStatus: "Fresh", Status: models.ProductStatusAktif,
			ProductionTime: &prodBase, ExpiresAt: &expFresh,
		},
		{
			ID: 3, UmkmID: 30, Name: "Croissant Butter Bakery", Category: "Bakery",
			Description:   "Croissant panggang lembut cocok untuk sarapan",
			OriginalPrice: 30000, RescuePrice: 15000, Stock: 4,
			FoodTrustStatus: "Segera Dijual", Status: models.ProductStatusAktif,
			ProductionTime: &prodUrgent, ExpiresAt: &expUrgent,
		},
		{
			ID: 4, UmkmID: 40, Name: "Nasi Goreng Spesial", Category: "Nasi",
			Description:   "Nasi goreng ayam dan telur dadar",
			OriginalPrice: 25000, RescuePrice: 10000, Stock: 4,
			FoodTrustStatus: "Fresh", Status: models.ProductStatusAktif,
			ProductionTime: &prodUrgent, ExpiresAt: &expUrgent,
		},
	}

	safetyAllAman := map[uint]string{
		10: models.KeywordAman,
		20: models.KeywordAman,
		30: models.KeywordAman,
		40: models.KeywordAman,
	}

	t.Run("content_based_query_ranks_bakery_first", func(t *testing.T) {
		res := RankRecommendedProducts(candidates, RecommendationOptions{
			Now:          now,
			Query:        "roti sourdough bakery",
			SafetyByUMKM: safetyAllAman,
		})
		if len(res) != 4 {
			t.Fatalf("expected 4 results, got %d", len(res))
		}
		if res[0].ID != 2 {
			t.Fatalf("expected Roti Sourdough (ID 2) #1, got ID %d (%s, score=%.2f)", res[0].ID, res[0].Name, res[0].SmartScore)
		}
		if res[0].ScoreBreakdown.ContentSimilarity <= 0 {
			t.Fatalf("expected positive ContentSimilarity for ID 2, got %v", res[0].ScoreBreakdown.ContentSimilarity)
		}
	})

	t.Run("similar_product_excludes_self_and_matches_domain", func(t *testing.T) {
		res := RankRecommendedProducts(candidates, RecommendationOptions{
			Now:                now,
			ReferenceProductID: 2, // Roti Sourdough Bakery
			SafetyByUMKM:       safetyAllAman,
		})
		for _, item := range res {
			if item.ID == 2 {
				t.Fatal("reference product ID 2 should be excluded from results")
			}
		}
		if res[0].ID != 3 {
			t.Fatalf("expected Croissant Bakery (ID 3) #1 similar to Roti Sourdough, got ID %d", res[0].ID)
		}
	})

	t.Run("cold_start_prioritizes_urgent_over_fresh", func(t *testing.T) {
		twoNasi := []models.Product{candidates[0], candidates[3]}
		res := RankRecommendedProducts(twoNasi, RecommendationOptions{
			Now:          now,
			SafetyByUMKM: safetyAllAman,
		})
		if res[0].ID != 4 {
			t.Fatalf("expected urgent product ID 4 first, got ID %d", res[0].ID)
		}
	})

	t.Run("gawat_umkm_demoted_below_aman_umkm", func(t *testing.T) {
		twoNasi := []models.Product{candidates[0], candidates[3]}
		res := RankRecommendedProducts(twoNasi, RecommendationOptions{
			Now: now,
			SafetyByUMKM: map[uint]string{
				10: models.KeywordAman,
				40: models.KeywordGawat,
			},
		})
		if res[0].ID != 1 {
			t.Fatalf("expected AMAN product ID 1 above GAWAT ID 4, got ID %d", res[0].ID)
		}
	})

	t.Run("personalized_order_history_boosts_matching_food", func(t *testing.T) {
		res := RankRecommendedProducts([]models.Product{candidates[0], candidates[1]}, RecommendationOptions{
			Now:          now,
			HistoryTexts: []string{"Nasi campur ayam sambal"},
			SafetyByUMKM: safetyAllAman,
		})
		if res[0].ID != 1 {
			t.Fatalf("expected Nasi Campur (ID 1) boosted by history, got ID %d", res[0].ID)
		}
	})
}

func TestRankRecommendedProducts_ExcludesPassedPickupDeadline(t *testing.T) {
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	prod, exp := now.Add(-2*time.Hour), now.Add(6*time.Hour)
	passed, open := now.Add(-time.Minute), now.Add(time.Hour)
	mk := func(id uint, pickup *time.Time) models.Product {
		return models.Product{ID: id, UmkmID: 10, Name: "Nasi Campur", Category: "Nasi", Stock: 3,
			FoodTrustStatus: "Fresh", Status: models.ProductStatusAktif,
			ProductionTime: &prod, ExpiresAt: &exp, PickupDeadline: pickup}
	}
	res := RankRecommendedProducts([]models.Product{mk(1, &passed), mk(2, &open), mk(3, nil)}, RecommendationOptions{Now: now})
	if len(res) != 2 {
		t.Fatalf("expected 2 results, got %d", len(res))
	}
	for _, r := range res {
		if r.ID == 1 {
			t.Fatal("produk dengan pickup_deadline lewat masih direkomendasikan")
		}
	}
}

func TestRankRecommendedProducts_CategoryFilterCanonical(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	mk := func(id uint, cat string) models.Product {
		return models.Product{ID: id, UmkmID: 1, Name: "Produk", Category: cat, Status: models.ProductStatusAktif, FoodTrustStatus: "Fresh", Stock: 1, FoodScore: 90}
	}
	candidates := []models.Product{
		mk(1, "Bakery & Roti"),      // data baru (kanonik)
		mk(2, "Bakery"),             // data lama (alias)
		mk(3, " bakeri & roti "),    // data lama (alias, variasi)
		mk(4, "Kue & Pastri"),       // klaster sama, kanonik beda -> tidak ikut
		mk(5, "Makanan Siap Saji"),  // kategori lain
		mk(6, "Kategori Lama Aneh"), // tak dikenal
	}
	ids := func(cat string) map[uint]bool {
		got := map[uint]bool{}
		for _, r := range RankRecommendedProducts(candidates, RecommendationOptions{Now: now, Category: cat, Limit: 30}) {
			got[r.ID] = true
		}
		return got
	}
	cases := []struct {
		filter string
		want   []uint
	}{
		{"Bakery", []uint{1, 2, 3}},
		{"bakery & roti", []uint{1, 2, 3}},
		{"Resto", []uint{5}},
		{"kategori lama aneh", []uint{6}}, // fallback EqualFold
		{"Fruits", nil},
	}
	for _, tc := range cases {
		got := ids(tc.filter)
		if len(got) != len(tc.want) {
			t.Fatalf("filter %q: got %v, want %v", tc.filter, got, tc.want)
		}
		for _, id := range tc.want {
			if !got[id] {
				t.Fatalf("filter %q: got %v, want %v", tc.filter, got, tc.want)
			}
		}
	}
}
