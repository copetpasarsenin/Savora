package handlers

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/saveplate/backend/database"
	"github.com/saveplate/backend/models"
	"github.com/saveplate/backend/services"
)

// productApp: POST/PUT produk dengan JWT UMKM milik umkmID.
func productApp(umkmID uint) *fiber.App {
	app := fiber.New()
	auth := func(c *fiber.Ctx) error {
		c.Locals("user", &JWTClaims{UserID: umkmID, Role: models.RoleUmkm})
		return c.Next()
	}
	app.Post("/products", auth, CreateProduct)
	app.Put("/products/:id", auth, UpdateProduct)
	return app
}

func sendJSON(t *testing.T, app *fiber.App, method, url, body string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(method, url, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	var m map[string]any
	json.Unmarshal(b, &m)
	return resp.StatusCode, m
}

// putFixture: produk pricingFixture (rescue 20000, min 12000, stok 10, q_0 10, harga dinamis on) + PUT body.
func putFixture(t *testing.T, mod func(*models.Product), body string) (models.Product, int, map[string]any, models.Product) {
	t.Helper()
	owner, p := pricingFixture(t, 3*time.Hour, mod)
	code, resp := sendJSON(t, productApp(owner.ID), "PUT", fmt.Sprintf("/products/%d", p.ID), body)
	var got models.Product
	if err := database.DB.First(&got, p.ID).Error; err != nil {
		t.Fatal(err)
	}
	return p, code, resp, got
}

// Nilai nol yang DIKIRIM eksplisit harus tersimpan (min_price, stock); field yang tidak dikirim tetap.
func TestUpdateProductZeroValuesDB(t *testing.T) {
	t.Run("min_price 0 + flag false tersimpan, field lain tetap", func(t *testing.T) {
		before, code, resp, got := putFixture(t, nil, `{"min_price":0,"dynamic_pricing_enabled":false}`)
		if code != 200 || got.MinPrice != 0 || resp["min_price"] != 0.0 || *got.DynamicPricingEnabled {
			t.Fatalf("min_price: code=%d stored=%v resp=%v", code, got.MinPrice, resp["min_price"])
		}
		if got.Name != before.Name || got.RescuePrice != before.RescuePrice || got.OriginalPrice != before.OriginalPrice ||
			got.Stock != before.Stock || got.InitialStock != before.InitialStock || got.WeightPerPortion != before.WeightPerPortion ||
			got.Category != before.Category || !got.PickupDeadline.Equal(*before.PickupDeadline) {
			t.Errorf("field tak dikirim berubah: before=%+v got=%+v", before, got)
		}
	})

	t.Run("produk lama min 0 flag on: edit tanpa harga 200, runtime off", func(t *testing.T) {
		_, code, _, got := putFixture(t, func(p *models.Product) { p.MinPrice = 0 }, `{"stock":4}`)
		if code != 200 || got.Stock != 4 {
			t.Fatalf("code=%d stock=%d", code, got.Stock)
		}
		priors, err := services.LoadPricingPriors(database.DB)
		if err != nil {
			t.Fatal(err)
		}
		if r := services.PriceProduct(got, priors, time.Now()).Reason; r != services.PricingOffInvalidMin {
			t.Errorf("reason=%q, want %q", r, services.PricingOffInvalidMin)
		}
	})

	t.Run("stock 0 tersimpan, q_0 tetap", func(t *testing.T) {
		_, code, resp, got := putFixture(t, nil, `{"stock":0}`)
		if code != 200 || got.Stock != 0 || resp["stock"] != 0.0 || got.InitialStock != 10 {
			t.Fatalf("stock: code=%d stored=%d resp=%v q0=%d", code, got.Stock, resp["stock"], got.InitialStock)
		}
		// Stok tersimpan benar-benar 0: restock ke 15 menaikkan q_0 (initialStockAfterUpdate membaca stok 0).
		if code, _ := sendJSON(t, productApp(got.UmkmID), "PUT", fmt.Sprintf("/products/%d", got.ID), `{"stock":15}`); code != 200 {
			t.Fatalf("restock: %d", code)
		}
		database.DB.First(&got, got.ID)
		if got.Stock != 15 || got.InitialStock != 15 {
			t.Errorf("restock: stock=%d q0=%d, want 15/15", got.Stock, got.InitialStock)
		}
	})

	// stock 0 ikut efek turunan LIMBAH: WasteLog memakai stok baru (0), sama seperti stok lain.
	for _, stock := range []int{0, 3} {
		t.Run(fmt.Sprintf("stock %d + Rusak -> Limbah", stock), func(t *testing.T) {
			body := func(p *models.Product) string {
				return fmt.Sprintf(`{"stock":%d,"packaging_condition":"Rusak","production_time":%q,"expires_at":%q}`,
					stock, p.ProductionTime.Format(time.RFC3339Nano), p.ExpiresAt.Format(time.RFC3339Nano))
			}
			owner, p := pricingFixture(t, 3*time.Hour, nil)
			umkm := owner.ID
			cleanupSQL(t, "DELETE FROM notifications WHERE user_id = ?", umkm)
			cleanupSQL(t, "DELETE FROM waste_logs WHERE umkm_id = ?", umkm)
			code, resp := sendJSON(t, productApp(umkm), "PUT", fmt.Sprintf("/products/%d", p.ID), body(&p))
			var got models.Product
			database.DB.First(&got, p.ID)
			if code != 200 || got.Stock != stock || got.Status != models.ProductStatusLimbah || resp["stock"] != float64(stock) {
				t.Fatalf("code=%d stock=%d status=%s resp=%v", code, got.Stock, got.Status, resp["stock"])
			}
			var w models.WasteLog
			if err := database.DB.Where("umkm_id = ?", umkm).First(&w).Error; err != nil {
				t.Fatal(err)
			}
			if want := float64(stock) * p.WeightPerPortion / 1000; w.EstimatedWeight != want {
				t.Errorf("waste weight=%v, want %v", w.EstimatedWeight, want)
			}
		})
	}

	// Disengaja: rescue_price/original_price 0 tetap diabaikan (rescue 0 = gratis -> invoice Rp0 gagal).
	for _, f := range []string{"rescue_price", "original_price"} {
		t.Run(f+" 0 diabaikan", func(t *testing.T) {
			before, code, _, got := putFixture(t, nil, `{"`+f+`":0}`)
			if code != 200 || got.RescuePrice != before.RescuePrice || got.OriginalPrice != before.OriginalPrice {
				t.Errorf("code=%d rescue=%v orig=%v", code, got.RescuePrice, got.OriginalPrice)
			}
		})
	}

	t.Run("dynamic_pricing_enabled false tertulis", func(t *testing.T) {
		_, code, _, got := putFixture(t, nil, `{"dynamic_pricing_enabled":false}`)
		if code != 200 || *got.DynamicPricingEnabled {
			t.Errorf("code=%d enabled=%v", code, *got.DynamicPricingEnabled)
		}
	})

	t.Run("tags [] menghapus tag", func(t *testing.T) {
		_, code, _, got := putFixture(t, func(p *models.Product) { p.Tags = models.AllowedProductTags[:1] }, `{"tags":[]}`)
		if code != 200 || len(got.Tags) != 0 {
			t.Errorf("code=%d tags=%v", code, got.Tags)
		}
	})
}

// Kasus harga sah pada update parsial (fixture rescue 20000, min 12000, flag on).
func TestUpdateProductMinPriceValidDB(t *testing.T) {
	for _, c := range []struct {
		name, body string
		rescue, mn float64
	}{
		{"min = rescue tanpa flag", `{"min_price":20000}`, 20000, 20000},
		{"rescue turun = min tersimpan", `{"rescue_price":12000}`, 12000, 12000},
		{"rescue 0 diabaikan", `{"rescue_price":0}`, 20000, 12000},
		{"flag false + min null", `{"dynamic_pricing_enabled":false,"min_price":null}`, 20000, 0},
		{"flag true + min sah", `{"dynamic_pricing_enabled":true,"min_price":15000,"rescue_price":18000}`, 18000, 15000},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, code, resp, got := putFixture(t, nil, c.body)
			if code != 200 || got.RescuePrice != c.rescue || got.MinPrice != c.mn {
				t.Errorf("code=%d rescue=%v min=%v resp=%v", code, got.RescuePrice, got.MinPrice, resp)
			}
		})
	}
}

func assert422Code(t *testing.T, code int, resp map[string]any, want error, wantCode string) {
	t.Helper()
	if code != 422 || resp["code"] != wantCode || resp["error"] != want.Error() {
		t.Errorf("got %d %v, want 422 code=%s error=%q", code, resp, wantCode, want)
	}
}

// Setiap 422 create punya code stabil; pesan tidak berubah. Validasi jalan sebelum akses DB.
func TestCreateProduct422Codes(t *testing.T) {
	app := productApp(1)
	for _, c := range []struct {
		body string
		err  error
		code string
	}{
		{`{"name":" ","stock":1,"weight_per_portion":100}`, errProductNameRequired, "PRODUCT_NAME_REQUIRED"},
		{`{"name":"x","stock":-1,"weight_per_portion":100}`, errProductStockNegative, "PRODUCT_STOCK_NEGATIVE"},
		{`{"name":"x","stock":1,"weight_per_portion":0}`, errProductWeightInvalid, "PRODUCT_WEIGHT_INVALID"},
		{`{"name":"x","stock":1,"weight_per_portion":100,"rescue_price":10000,"min_price":0,"dynamic_pricing_enabled":true}`, errMinPriceInvalid, "PRODUCT_MIN_PRICE_INVALID"},
		{`{"name":"x","stock":1,"weight_per_portion":100,"rescue_price":10000,"min_price":10001}`, errMinPriceInvalid, "PRODUCT_MIN_PRICE_INVALID"},
		{`{"name":"x","stock":1,"weight_per_portion":100,"rescue_price":10000}`, errMinPriceInvalid, "PRODUCT_MIN_PRICE_INVALID"},
		{`{"name":"x","stock":1,"weight_per_portion":100,"rescue_price":10000,"min_price":10001,"dynamic_pricing_enabled":false}`, errMinPriceOutOfRange, "PRODUCT_MIN_PRICE_INVALID"},
	} {
		code, resp := sendJSON(t, app, "POST", "/products", c.body)
		assert422Code(t, code, resp, c.err, c.code)
	}
}

func TestUpdateProduct422CodesDB(t *testing.T) {
	for _, c := range []struct {
		name string
		mod  func(*models.Product)
		body string
		err  error
		code string
	}{
		{"berat dikirim 0", nil, `{"weight_per_portion":0}`, errProductWeightInvalid, "PRODUCT_WEIGHT_INVALID"},
		{"berat tersimpan 0", func(p *models.Product) { p.WeightPerPortion = 0 }, `{"stock":5}`, errProductWeightInvalid, "PRODUCT_WEIGHT_INVALID"},
		{"stok negatif", nil, `{"stock":-1}`, errProductStockNegative, "PRODUCT_STOCK_NEGATIVE"},
		{"min_price 0 + flag true", nil, `{"min_price":0,"dynamic_pricing_enabled":true}`, errMinPriceInvalid, "PRODUCT_MIN_PRICE_INVALID"},
		// Fixture: rescue 20000, min 12000, flag on. Tanpa flag dikirim = nilai gabungan.
		{"min > rescue tanpa flag", nil, `{"min_price":20001}`, errMinPriceInvalid, "PRODUCT_MIN_PRICE_INVALID"},
		{"min 0 tanpa flag", nil, `{"min_price":0}`, errMinPriceInvalid, "PRODUCT_MIN_PRICE_INVALID"},
		{"min negatif tanpa flag", nil, `{"min_price":-1}`, errMinPriceInvalid, "PRODUCT_MIN_PRICE_INVALID"},
		{"min null tanpa flag", nil, `{"min_price":null}`, errMinPriceInvalid, "PRODUCT_MIN_PRICE_INVALID"},
		{"rescue turun di bawah min tersimpan", nil, `{"rescue_price":11999}`, errMinPriceInvalid, "PRODUCT_MIN_PRICE_INVALID"},
		{"flag false + min > rescue", nil, `{"dynamic_pricing_enabled":false,"min_price":20001}`, errMinPriceOutOfRange, "PRODUCT_MIN_PRICE_INVALID"},
		{"flag false + min negatif", nil, `{"dynamic_pricing_enabled":false,"min_price":-5}`, errMinPriceOutOfRange, "PRODUCT_MIN_PRICE_INVALID"},
		{"tersimpan off, rescue di bawah min", func(p *models.Product) { off := false; p.DynamicPricingEnabled = &off }, `{"rescue_price":11999}`, errMinPriceOutOfRange, "PRODUCT_MIN_PRICE_INVALID"},
		{"produk lama min 0 + ubah rescue", func(p *models.Product) { p.MinPrice = 0 }, `{"rescue_price":15000}`, errMinPriceInvalid, "PRODUCT_MIN_PRICE_INVALID"},
	} {
		t.Run(c.name, func(t *testing.T) {
			before, code, resp, got := putFixture(t, c.mod, c.body)
			assert422Code(t, code, resp, c.err, c.code)
			if got.Stock != before.Stock || got.MinPrice != before.MinPrice || got.WeightPerPortion != before.WeightPerPortion {
				t.Errorf("422 tapi produk berubah: %+v", got)
			}
		})
	}
}
