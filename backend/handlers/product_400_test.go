package handlers

import (
	"fmt"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/saveplate/backend/models"
)

// Setiap 400 create produk punya code stabil; pesan "error" tetap. Semua validasi ini jalan sebelum akses DB.
func TestCreateProduct400Codes(t *testing.T) {
	app := productApp(1)
	future := time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)
	past := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
	later := time.Now().Add(72 * time.Hour).UTC().Format(time.RFC3339)
	base := `"name":"x","stock":1,"weight_per_portion":100,"category":"Makanan Siap Saji","rescue_price":10000,"min_price":7000`
	for _, c := range []struct{ name, body, code string }{
		{"json rusak", `{`, "PRODUCT_BODY_INVALID"},
		{"kategori", `{"name":"x","stock":1,"weight_per_portion":100,"rescue_price":10000,"min_price":7000,"category":"Bukan"}`, "PRODUCT_CATEGORY_INVALID"},
		{"pickup tanpa expires", fmt.Sprintf(`{%s,"pickup_deadline":%q}`, base, future), "PICKUP_NEEDS_EXPIRES_AT"},
		{"pickup lampau", fmt.Sprintf(`{%s,"expires_at":%q,"pickup_deadline":%q}`, base, future, past), "PICKUP_IN_PAST"},
		{"pickup lewat expires", fmt.Sprintf(`{%s,"expires_at":%q,"pickup_deadline":%q}`, base, future, later), "PICKUP_AFTER_EXPIRY"},
		{"tag", fmt.Sprintf(`{%s,"expires_at":%q,"tags":["Bukan Tag"]}`, base, future), "PRODUCT_TAG_INVALID"},
	} {
		t.Run(c.name, func(t *testing.T) {
			status, resp := sendJSON(t, app, "POST", "/products", c.body)
			if status != 400 || resp["code"] != c.code {
				t.Fatalf("status=%d code=%v, mau 400 %s (%v)", status, resp["code"], c.code, resp)
			}
			if msg, _ := resp["error"].(string); msg == "" {
				t.Errorf("error kosong: %v", resp)
			}
		})
	}
}

// Error umkm_id admin: tiap sentinel punya code, pesan tidak berubah.
func TestAdminTargetUMKMErrorCodes(t *testing.T) {
	u := &models.User{ID: 7, Role: models.RoleUmkm}
	for _, c := range []struct {
		err  error
		code string
	}{
		{adminTargetUMKMError(0, nil, nil), "UMKM_ID_REQUIRED"},
		{adminTargetUMKMError(7, nil, nil), "UMKM_ID_NOT_FOUND"},
		{adminTargetUMKMError(7, &models.User{ID: 7, Role: models.RoleCustomer}, nil), "UMKM_ID_NOT_UMKM"},
		{adminTargetUMKMError(7, u, nil), "UMKM_ID_NOT_APPROVED"},
	} {
		body := productErrorBody(c.err)
		if body["code"] != c.code || body["error"] != c.err.Error() {
			t.Errorf("%v: dapat %v, mau code %s", c.err, body, c.code)
		}
	}
}

// Update: tiap 400 punya code; produk tidak berubah.
func TestUpdateProduct400CodesDB(t *testing.T) {
	past := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
	for _, c := range []struct{ name, body, code string }{
		{"json rusak", `{`, "PRODUCT_BODY_INVALID"},
		{"kategori", `{"category":"Bukan"}`, "PRODUCT_CATEGORY_INVALID"},
		{"pickup lampau", fmt.Sprintf(`{"pickup_deadline":%q}`, past), "PICKUP_IN_PAST"},
		{"pickup lewat expires", `{"pickup_deadline":"2099-01-01T00:00:00Z"}`, "PICKUP_AFTER_EXPIRY"},
		{"tag", `{"tags":["Bukan Tag"]}`, "PRODUCT_TAG_INVALID"},
	} {
		t.Run(c.name, func(t *testing.T) {
			before, status, resp, got := putFixture(t, nil, c.body)
			if status != 400 || resp["code"] != c.code {
				t.Fatalf("status=%d code=%v, mau 400 %s (%v)", status, resp["code"], c.code, resp)
			}
			if got.Category != before.Category || got.Stock != before.Stock {
				t.Errorf("400 tapi produk berubah: %+v", got)
			}
		})
	}
}

// umkm_id bukan bilangan bulat tak bertanda ditolak 400 sebelum akses DB; payload modul KSI SQLi (TC-03/04/05/06).
func TestGetProductsByUMKMInvalidID(t *testing.T) {
	app := fiber.New()
	app.Get("/products/umkm/:umkm_id", GetProductsByUMKM)
	for _, id := range []string{"%27", "%27%20OR%20%271%27%3D%271%27%20--", "1;SELECT%20pg_sleep(3)--", "1'OR'1'='1'--", "-1", "abc"} {
		status, raw := gateRequest(t, app, "GET", "/products/umkm/"+id, "")
		if status != 400 || string(raw) != `{"error":"umkm_id tidak valid"}` {
			t.Errorf("%s: status=%d body=%s, mau 400 umkm_id tidak valid", id, status, raw)
		}
	}
}
