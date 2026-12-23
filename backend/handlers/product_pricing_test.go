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
)

func TestValidateMinPrice(t *testing.T) {
	for _, c := range []struct {
		require    bool
		rescue, mn float64
		want       error
	}{
		{true, 10000, 0, errMinPriceInvalid}, // on: wajib diisi
		{true, 10000, -1, errMinPriceInvalid},
		{true, 10000, 10001, errMinPriceInvalid},
		{true, 10000, 10000, nil}, // min = rescue sah
		{true, 10000, 7000, nil},
		{false, 10000, 0, nil}, // off / tidak menyentuh harga: 0 = belum diisi
		{false, 10000, 10001, errMinPriceOutOfRange},
		{false, 10000, -1, errMinPriceOutOfRange},
		{false, 10000, 10000, nil},
	} {
		if err := validateMinPrice(c.require, c.rescue, c.mn); err != c.want {
			t.Errorf("require=%v rescue=%v min=%v: err=%v want %v", c.require, c.rescue, c.mn, err, c.want)
		}
	}
}

// K1 + K3: create/update menyimpan dynamic_pricing_enabled dengan benar dan tidak pernah null di respons.
func TestProductDynamicPricingFlagDB(t *testing.T) {
	requireTestDB(t)
	umkm := models.User{Name: "UMKM F7", Email: fmt.Sprintf("umkm_f7_%d@test.com", time.Now().UnixNano()), Role: models.RoleUmkm, Status: models.StatusActive}
	umkm.SetPassword("password123")
	if err := database.DB.Create(&umkm).Error; err != nil {
		t.Fatal(err)
	}
	cleanupUser(t, umkm.ID)
	cleanupSQL(t, "DELETE FROM products WHERE umkm_id = ?", umkm.ID)

	app := fiber.New()
	auth := func(c *fiber.Ctx) error {
		c.Locals("user", &JWTClaims{UserID: umkm.ID, Role: models.RoleUmkm})
		return c.Next()
	}
	app.Post("/products", auth, CreateProduct)
	app.Put("/products/:id", auth, UpdateProduct)
	app.Get("/marketplace", GetActiveMarketplaceProducts)

	call := func(method, url, body string) (int, string) {
		t.Helper()
		req := httptest.NewRequest(method, url, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req, -1)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	now := time.Now()
	base := fmt.Sprintf(`"name":"Roti F7","category":"Bakery & Roti","original_price":20000,"rescue_price":10000,
		"stock":5,"weight_per_portion":150,"packaging_condition":"Baik","storage_method":"Sesuai","status":"Aktif",
		"production_time":%q,"expires_at":%q`, now.Add(-10*time.Minute).Format(time.RFC3339), now.Add(6*time.Hour).Format(time.RFC3339))
	create := func(extra string) (int, map[string]any) {
		t.Helper()
		code, body := call("POST", "/products", "{"+base+extra+"}")
		var m map[string]any
		json.Unmarshal([]byte(body), &m)
		return code, m
	}
	stored := func(id any) bool {
		t.Helper()
		var p models.Product
		if err := database.DB.First(&p, uint(id.(float64))).Error; err != nil {
			t.Fatal(err)
		}
		return *p.DynamicPricingEnabled
	}

	// Create tanpa flag = harga dinamis on: min_price wajib 0 < min <= rescue.
	for _, mn := range []string{"0", "null", "-1", "10001"} {
		if code, m := create(`,"min_price":` + mn); code != 422 || m["code"] != "PRODUCT_MIN_PRICE_INVALID" {
			t.Errorf("create tanpa flag min=%s: %d %v", mn, code, m)
		}
	}
	// Create tanpa flag, min = rescue: tersimpan true, respons true (bukan null).
	code, def := create(`,"min_price":10000`)
	if code != 201 || def["dynamic_pricing_enabled"] != true || !stored(def["id"]) {
		t.Fatalf("create tanpa field: %d %v", code, def)
	}
	// Create false: tersimpan false; min 0/null boleh, min > rescue tetap 422.
	code, offP := create(`,"min_price":0,"dynamic_pricing_enabled":false`)
	if code != 201 || offP["dynamic_pricing_enabled"] != false || stored(offP["id"]) {
		t.Fatalf("create false: %d %v", code, offP)
	}
	if code, m := create(`,"min_price":null,"dynamic_pricing_enabled":false`); code != 201 || m["min_price"] != 0.0 {
		t.Errorf("create false min null: %d %v", code, m)
	}
	if code, m := create(`,"min_price":10001,"dynamic_pricing_enabled":false`); code != 422 || m["code"] != "PRODUCT_MIN_PRICE_INVALID" {
		t.Errorf("create false min > rescue: %d %v", code, m)
	}
	// Create true eksplisit dengan min_price tidak sah: 422.
	for _, mn := range []string{"0", "10001"} {
		if code, m := create(`,"min_price":` + mn + `,"dynamic_pricing_enabled":true`); code != 422 {
			t.Errorf("create true min=%s: %d %v", mn, code, m)
		}
	}
	code, onP := create(`,"min_price":7000,"dynamic_pricing_enabled":true`)
	if code != 201 || !stored(onP["id"]) {
		t.Fatalf("create true sah: %d %v", code, onP)
	}

	put := func(id any, body string) (int, map[string]any) {
		t.Helper()
		code, b := call("PUT", fmt.Sprintf("/products/%v", id), body)
		var m map[string]any
		json.Unmarshal([]byte(b), &m)
		return code, m
	}
	// Update false -> false.
	if code, m := put(onP["id"], `{"dynamic_pricing_enabled":false}`); code != 200 || m["dynamic_pricing_enabled"] != false || stored(onP["id"]) {
		t.Fatalf("update false: %d %v", code, m)
	}
	// Update tanpa field -> nilai lama tetap (false tetap false, true tetap true).
	if code, m := put(onP["id"], `{"stock":4}`); code != 200 || m["dynamic_pricing_enabled"] != false || stored(onP["id"]) {
		t.Fatalf("update tanpa field (false): %d %v", code, m)
	}
	if code, m := put(def["id"], `{"stock":4}`); code != 200 || m["dynamic_pricing_enabled"] != true || !stored(def["id"]) {
		t.Fatalf("update tanpa field (true): %d %v", code, m)
	}
	// Update true eksplisit memakai min_price tersimpan (0) -> 422; dengan min_price sah -> 200.
	if code, m := put(offP["id"], `{"dynamic_pricing_enabled":true}`); code != 422 {
		t.Fatalf("update true, min tersimpan 0: %d %v", code, m)
	}
	if code, m := put(offP["id"], `{"dynamic_pricing_enabled":true,"min_price":8000}`); code != 200 || m["dynamic_pricing_enabled"] != true || !stored(offP["id"]) {
		t.Fatalf("update true sah: %d %v", code, m)
	}

	// Marketplace: flag tidak null dan blok pricing ada untuk setiap produk.
	_, body := call("GET", "/marketplace", "")
	var list []map[string]any
	if err := json.Unmarshal([]byte(body), &list); err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, p := range list {
		if uint(p["umkm_id"].(float64)) != umkm.ID {
			continue
		}
		seen++
		pr, ok := p["pricing"].(map[string]any)
		if _, isBool := p["dynamic_pricing_enabled"].(bool); !isBool || !ok || pr["p_orig"] != p["rescue_price"] {
			t.Errorf("marketplace produk %v: flag=%v pricing=%v", p["id"], p["dynamic_pricing_enabled"], p["pricing"])
		}
	}
	if seen != 4 { // def, offP, onP, + create false dengan min null
		t.Errorf("marketplace: %d produk tes, want 4", seen)
	}
}
