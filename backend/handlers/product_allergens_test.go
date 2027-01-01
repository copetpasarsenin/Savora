package handlers

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/saveplate/backend/database"
	"github.com/saveplate/backend/models"
)

// Nilai di luar daftar / duplikat = 422 sebelum akses DB.
func TestCreateProductAllergen422(t *testing.T) {
	app := productApp(1)
	for _, a := range []string{`["Gluten"]`, `["Telur","Telur"]`, `["telur"]`} {
		code, resp := sendJSON(t, app, "POST", "/products", `{"name":"x","stock":1,"weight_per_portion":100,"rescue_price":10000,"min_price":7000,"allergens":`+a+`}`)
		assert422Code(t, code, resp, models.ErrAllergenInvalid, "PRODUCT_ALLERGEN_INVALID")
	}
}

func TestCreateProductAllergensDB(t *testing.T) {
	requireTestDB(t)
	owner := models.User{Name: "UMKM Alergen", Email: fmt.Sprintf("alergen_%d@test.com", time.Now().UnixNano()), Role: models.RoleUmkm, Status: models.StatusActive}
	owner.SetPassword("password123")
	if err := database.DB.Create(&owner).Error; err != nil {
		t.Fatal(err)
	}
	cleanupUser(t, owner.ID)
	cleanupSQL(t, "DELETE FROM products WHERE umkm_id = ?", owner.ID)

	exp := time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)
	produced := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
	base := fmt.Sprintf(`"name":"Roti Alergen","stock":3,"weight_per_portion":100,"category":"Makanan Siap Saji","rescue_price":10000,"min_price":7000,"production_time":%q,"expires_at":%q`, produced, exp)
	for _, c := range []struct {
		name, extra string
		want        []string
	}{
		{"dua alergen", `,"allergens":["Susu","Telur"]`, []string{"Susu", "Telur"}},
		{"array kosong", `,"allergens":[]`, []string{}},
		{"tidak dikirim", ``, []string{}},
	} {
		t.Run(c.name, func(t *testing.T) {
			code, resp := sendJSON(t, productApp(owner.ID), "POST", "/products", "{"+base+c.extra+"}")
			if code != 201 || !sameStrings(resp["allergens"], c.want) {
				t.Fatalf("code=%d allergens=%v, mau 201 %v (%v)", code, resp["allergens"], c.want, resp)
			}
			var got models.Product
			if err := database.DB.First(&got, resp["id"]).Error; err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got.Allergens, c.want) {
				t.Errorf("tersimpan %q, mau %q", got.Allergens, c.want)
			}
		})
	}
}

// Produk lama (kolom tidak diisi -> default DB) tampil sebagai [] di GET UMKM & marketplace.
func TestProductWithoutAllergensGetDB(t *testing.T) {
	owner, p := pricingFixture(t, 3*time.Hour, nil) // Allergens nil -> GORM melewati kolom, default '[]'
	var raw string
	if err := database.DB.Raw("SELECT allergens::text FROM products WHERE id = ?", p.ID).Scan(&raw).Error; err != nil || raw != "[]" {
		t.Fatalf("allergens DB = %q, %v; mau []", raw, err)
	}

	app := fiber.New()
	app.Get("/products/umkm/:umkm_id", GetProductsByUMKM)
	app.Get("/products/marketplace", GetActiveMarketplaceProducts)
	for _, url := range []string{fmt.Sprintf("/products/umkm/%d", owner.ID), "/products/marketplace"} {
		resp, err := app.Test(httptest.NewRequest("GET", url, nil), -1)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		var list []map[string]any
		if err := json.Unmarshal(b, &list); err != nil {
			t.Fatalf("%s: %v %s", url, err, b)
		}
		found := false
		for _, item := range list {
			if item["id"] == float64(p.ID) {
				found = true
				if a, ok := item["allergens"].([]any); !ok || len(a) != 0 {
					t.Errorf("%s: allergens = %#v, mau []", url, item["allergens"])
				}
			}
		}
		if !found {
			t.Errorf("%s: produk %d tidak ada", url, p.ID)
		}
	}
}

func TestUpdateProductAllergensDB(t *testing.T) {
	withTelur := func(p *models.Product) { p.Allergens = []string{"Telur"} }

	t.Run("dikirim -> tersimpan & di respons", func(t *testing.T) {
		_, code, resp, got := putFixture(t, nil, `{"allergens":["Kacang","Kedelai"]}`)
		want := []string{"Kacang", "Kedelai"}
		if code != 200 || !reflect.DeepEqual(got.Allergens, want) || !sameStrings(resp["allergens"], want) {
			t.Errorf("code=%d stored=%q resp=%v", code, got.Allergens, resp["allergens"])
		}
	})
	t.Run("tidak dikirim -> tetap", func(t *testing.T) {
		_, code, _, got := putFixture(t, withTelur, `{"stock":4}`)
		if code != 200 || !reflect.DeepEqual(got.Allergens, []string{"Telur"}) {
			t.Errorf("code=%d allergens=%q", code, got.Allergens)
		}
	})
	t.Run("[] menghapus alergen", func(t *testing.T) {
		_, code, _, got := putFixture(t, withTelur, `{"allergens":[]}`)
		if code != 200 || len(got.Allergens) != 0 {
			t.Errorf("code=%d allergens=%q", code, got.Allergens)
		}
	})
	t.Run("nilai salah -> 422, tidak berubah", func(t *testing.T) {
		_, code, resp, got := putFixture(t, withTelur, `{"allergens":["Telur","Gandum"],"stock":2}`)
		assert422Code(t, code, resp, models.ErrAllergenInvalid, "PRODUCT_ALLERGEN_INVALID")
		if !reflect.DeepEqual(got.Allergens, []string{"Telur"}) || got.Stock != 10 {
			t.Errorf("422 tapi produk berubah: allergens=%q stock=%d", got.Allergens, got.Stock)
		}
	})
}

// CHECK migrasi allergens_up.sql menolak nilai di luar daftar walau lewat SQL langsung.
func TestAllergensCheckConstraintDB(t *testing.T) {
	_, p := pricingFixture(t, 3*time.Hour, nil)
	var n int
	database.DB.Raw("SELECT count(*) FROM pg_constraint WHERE conname = 'products_allergens_check'").Scan(&n)
	if n == 0 {
		t.Skip("CHECK belum ada (skema dari AutoMigrate, bukan allergens_up.sql)")
	}
	for _, bad := range []string{`["Gandum"]`, `"Telur"`, `[["Telur"]]`, `null`} {
		if err := database.DB.Exec("UPDATE products SET allergens = ?::jsonb WHERE id = ?", bad, p.ID).Error; err == nil {
			t.Errorf("CHECK menerima %s", bad)
		}
	}
	if err := database.DB.Exec(`UPDATE products SET allergens = '["Seafood","Lainnya"]' WHERE id = ?`, p.ID).Error; err != nil {
		t.Errorf("nilai sah ditolak: %v", err)
	}
}

// sameStrings: nilai JSON array dari respons sama dengan want (urutan dijaga).
func sameStrings(v any, want []string) bool {
	arr, ok := v.([]any)
	if !ok || len(arr) != len(want) {
		return false
	}
	for i, x := range arr {
		if x != want[i] {
			return false
		}
	}
	return true
}
