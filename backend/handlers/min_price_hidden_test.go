package handlers

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/saveplate/backend/database"
	"github.com/saveplate/backend/models"
	"github.com/saveplate/backend/services"
)

// minPriceKeys mencari key min_price dan p_min di semua tingkat JSON.
func minPriceKeys(v any, path string) (found []string) {
	switch x := v.(type) {
	case map[string]any:
		for k, child := range x {
			if k == "min_price" || k == "p_min" {
				found = append(found, path+"."+k)
			}
			found = append(found, minPriceKeys(child, path+"."+k)...)
		}
	case []any:
		for i, child := range x {
			found = append(found, minPriceKeys(child, fmt.Sprintf("%s[%d]", path, i))...)
		}
	}
	return found
}

func getAny(t *testing.T, app *fiber.App, url string) any {
	t.Helper()
	code, body := getRec(t, app, url)
	var v any
	if err := json.Unmarshal([]byte(body), &v); err != nil || code != 200 {
		t.Fatalf("GET %s: %d %s", url, code, body)
	}
	return v
}

func minPriceApp(claims *JWTClaims) *fiber.App {
	app := fiber.New()
	app.Use(recover.New(), func(c *fiber.Ctx) error {
		if claims != nil {
			c.Locals("user", claims)
		}
		return c.Next()
	})
	app.Get("/marketplace", GetActiveMarketplaceProducts)
	app.Get("/marketplace/:id", GetMarketplaceProduct)
	app.Get("/recommended", GetRecommendedProducts)
	app.Get("/reviews/product/:product_id", (&ReviewHandler{}).GetReviewsByProduct)
	app.Get("/orders", (&OrderHandler{}).GetOrders)
	app.Get("/orders/:id", (&OrderHandler{}).GetOrderDetail)
	return app
}

// Temuan F-04: harga minimum tidak ikut di respons publik, harga dinamis tetap dihitung dari min_price asli.
func TestMinPriceHiddenPublicDB(t *testing.T) {
	requireTestDB(t)
	captureACMFRLog(t)
	products := map[uint]models.Product{}
	lat, lon := -6.8800, 107.5800
	for _, d := range []time.Duration{18 * time.Minute, 30 * time.Minute, 3 * time.Hour} { // High Urgency, Moderate, Normal
		seller, p := pricingFixture(t, d, nil)
		profile := models.UMKMProfile{UserID: seller.ID, NamaBisnis: "Warung F04", JenisBisnis: "restoran", AlamatOperasional: "Jl. Tes",
			KontakTelepon: "0800", EstimasiVolumeSampah: "1 kg", JamOperasional: "08-20",
			VerificationStatus: models.VerificationApproved, City: "Bandung", Latitude: &lat, Longitude: &lon}
		if err := database.DB.Create(&profile).Error; err != nil {
			t.Fatal(err)
		}
		cleanupSQL(t, "DELETE FROM umkm_profiles WHERE id = ?", profile.ID)
		products[p.ID] = p
	}
	priors, err := services.LoadPricingPriors(database.DB)
	if err != nil {
		t.Fatal(err)
	}
	app := minPriceApp(nil)

	// checkItems: tiap produk tes ada, tanpa harga minimum, dan harganya sama dengan PriceProduct.
	checkItems := func(t *testing.T, items []any) {
		t.Helper()
		tiers := map[string]bool{}
		for _, it := range items {
			item := it.(map[string]any)
			p, ok := products[uint(item["id"].(float64))]
			if !ok {
				continue
			}
			want := services.PriceProduct(p, priors, time.Now())
			got, _ := item["pricing"].(map[string]any)
			if got["unit_price"] != want.UnitPrice || got["p_orig"] != want.POrig || got["tier"] != want.Tier || got["dynamic_active"] != true {
				t.Errorf("produk %d: pricing=%v, want %+v", p.ID, got, want)
			}
			if item["name"] != p.Name || item["rescue_price"] != p.RescuePrice {
				t.Errorf("produk %d: field lain hilang: %v", p.ID, item)
			}
			tiers[want.Tier] = true
		}
		if len(tiers) != 3 {
			t.Errorf("tier yang teruji: %v, want 3", tiers)
		}
	}
	noKeys := func(t *testing.T, v any) {
		t.Helper()
		if found := minPriceKeys(v, ""); len(found) > 0 {
			t.Errorf("harga minimum terkirim: %v", found)
		}
	}

	t.Run("marketplace", func(t *testing.T) {
		v := getAny(t, app, "/marketplace")
		noKeys(t, v)
		checkItems(t, v.([]any))
	})
	t.Run("marketplace detail", func(t *testing.T) {
		var items []any
		for id := range products {
			items = append(items, getAny(t, app, fmt.Sprintf("/marketplace/%d", id)))
		}
		noKeys(t, items)
		checkItems(t, items)
	})
	t.Run("recommended ranker lama", func(t *testing.T) {
		setRanker(t, rankerLegacy, false)
		v := getAny(t, app, "/recommended?limit=50")
		noKeys(t, v)
		items := v.(map[string]any)["products"].([]any)
		checkItems(t, items)

		var all []models.Product
		if err := database.DB.Where("status = ? AND stock > 0", models.ProductStatusAktif).Find(&all).Error; err != nil {
			t.Fatal(err)
		}
		var got, want []uint
		for _, it := range items {
			got = append(got, uint(it.(map[string]any)["id"].(float64)))
		}
		for _, r := range services.RankRecommendedProducts(all, services.RecommendationOptions{Now: time.Now(), SafetyByUMKM: loadUMKMSafetyMap(), Limit: 50}) {
			want = append(want, r.ID)
		}
		if !slices.Equal(got, want) {
			t.Errorf("urutan %v, want %v", got, want)
		}
	})
	t.Run("recommended AC-MFR", func(t *testing.T) { // urutannya dijaga TestRecommendedRankerDB
		setRanker(t, rankerACMFR, false)
		v := getAny(t, app, "/recommended?k=10&city=Bandung&lat=-6.8735&lon=107.5775")
		noKeys(t, v)
		checkItems(t, v.(map[string]any)["products"].([]any))
	})
	t.Run("review produk", func(t *testing.T) {
		for id, p := range products {
			v := getAny(t, app, fmt.Sprintf("/reviews/product/%d", id))
			noKeys(t, v)
			if got, _ := v.(map[string]any)["product"].(map[string]any); got["name"] != p.Name || got["rescue_price"] != p.RescuePrice {
				t.Errorf("field produk hilang: %v", got)
			}
		}
	})
}

// Temuan F-04: Customer tidak menerima min_price di order miliknya; UMKM pemilik dan Admin tetap.
func TestMinPriceHiddenOrdersDB(t *testing.T) {
	user, p := pricingFixture(t, 3*time.Hour, nil)
	order := createURLIDOrder(t, p)
	payment := models.Payment{OrderID: order.ID, Provider: "fake", ProviderOrderID: fmt.Sprintf("f04-%d", order.ID), Amount: 21000, PaymentStatus: models.PaymentPaid}
	if err := database.DB.Create(&payment).Error; err != nil {
		t.Fatal(err)
	}
	for _, role := range []string{models.RoleCustomer, models.RoleUmkm, models.RoleAdmin} {
		app := minPriceApp(&JWTClaims{UserID: user.ID, Role: role})
		for name, url := range map[string]string{"daftar": "/orders", "detail": fmt.Sprintf("/orders/%d", order.ID)} {
			t.Run(role+" "+name, func(t *testing.T) {
				v := getAny(t, app, url)
				detail, isDetail := v.(map[string]any)
				if !isDetail {
					for _, it := range v.([]any) {
						if it.(map[string]any)["id"] == float64(order.ID) {
							detail = it.(map[string]any)
						}
					}
				}
				product, _ := detail["product"].(map[string]any)
				if product["name"] != p.Name || product["rescue_price"] != p.RescuePrice || detail["total_price"] != 21000.0 {
					t.Fatalf("field order atau produk hilang: %v", detail)
				}
				if pay, _ := detail["payment"].(map[string]any); isDetail && pay["amount"] != 21000.0 {
					t.Errorf("pembayaran hilang: %v", detail["payment"])
				}
				if role == models.RoleCustomer {
					if found := minPriceKeys(v, ""); len(found) > 0 {
						t.Errorf("harga minimum terkirim: %v", found)
					}
				} else if product["min_price"] != p.MinPrice {
					t.Errorf("min_price=%v, want %v", product["min_price"], p.MinPrice)
				}
			})
		}
	}
	t.Run("Customer tanpa order", func(t *testing.T) {
		app := minPriceApp(&JWTClaims{UserID: user.ID + 1_000_000, Role: models.RoleCustomer})
		if _, body := getRec(t, app, "/orders"); body != "[]" {
			t.Errorf("body=%s, want []", body)
		}
	})
}
