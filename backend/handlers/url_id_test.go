package handlers

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/saveplate/backend/database"
	"github.com/saveplate/backend/models"
)

// urlIDEndpoints: endpoint di main.go yang mencari data langsung dari ID di URL (temuan F-01).
var urlIDEndpoints = []struct {
	method, path, body string
	public             bool
}{
	{"GET", "/reviews/product/%s", "", true},
	{"GET", "/orders/%s", "", false},
	{"PATCH", "/orders/%s/status", `{"status":"NO_SHOW"}`, false},
	{"POST", "/orders/%s/validate-pickup", `{"pickup_code":"ABC123"}`, false},
	{"PUT", "/products/%s", `{"stock":1}`, false},
	{"DELETE", "/products/%s", "", false},
}

// urlIDApp memasang endpoint di atas; claims nil = belum login.
func urlIDApp(claims *JWTClaims) *fiber.App {
	app := fiber.New()
	app.Use(func(c *fiber.Ctx) error {
		if claims != nil {
			c.Locals("user", claims)
		}
		return c.Next()
	})
	order := &OrderHandler{}
	app.Get("/reviews/product/:product_id", (&ReviewHandler{}).GetReviewsByProduct)
	app.Get("/orders/:id", order.GetOrderDetail)
	app.Patch("/orders/:id/status", order.UpdateOrderStatus)
	app.Post("/orders/:id/validate-pickup", order.ValidatePickupCode)
	app.Put("/products/:id", UpdateProduct)
	app.Delete("/products/:id", DeleteProduct)
	return app
}

func createURLIDOrder(t *testing.T, p models.Product) models.Order {
	t.Helper()
	code := fmt.Sprintf("T%09d", time.Now().UnixNano()%1_000_000_000)
	o := models.Order{ProductID: p.ID, CustomerID: p.UmkmID, Quantity: 1, TotalPrice: 21000,
		Status: models.OrderPaid, PaymentStatus: models.PaymentPaid, PickupCode: &code}
	if err := database.DB.Create(&o).Error; err != nil {
		t.Fatal(err)
	}
	return o // dihapus oleh cleanup pricingFixture
}

func TestURLIDInvalidDB(t *testing.T) {
	_, p := pricingFixture(t, 3*time.Hour, nil) // ada baris yang bisa kena kalau ID mentah masuk ke SQL
	createURLIDOrder(t, p)
	app := urlIDApp(&JWTClaims{UserID: p.UmkmID, Role: models.RoleAdmin})
	for _, e := range urlIDEndpoints {
		// Fiber tidak men-decode parameter, jadi bentuk mentah dan ter-encode sama-sama diuji.
		for _, id := range []string{"abc", "1=1", "1%3D1", "0", "-1"} {
			t.Run(e.method+" "+fmt.Sprintf(e.path, id), func(t *testing.T) {
				code, resp := sendJSON(t, app, e.method, fmt.Sprintf(e.path, id), e.body)
				if code != 400 || resp["error"] != "ID tidak valid" {
					t.Errorf("code=%d resp=%v, want 400 ID tidak valid", code, resp)
				}
			})
		}
	}
}

// Urutan pengecekan: belum login 401, ID tidak valid 400, data tidak ada 404, bukan pemilik 403.
func TestURLIDCheckOrderDB(t *testing.T) {
	_, p := pricingFixture(t, 3*time.Hour, nil)
	o := createURLIDOrder(t, p)
	guest := urlIDApp(nil)
	other := urlIDApp(&JWTClaims{UserID: p.UmkmID + 1_000_000, Role: models.RoleUmkm})
	for _, e := range urlIDEndpoints {
		t.Run(e.method+" "+e.path, func(t *testing.T) {
			if code, resp := sendJSON(t, other, e.method, fmt.Sprintf(e.path, "999999999"), e.body); code != 404 {
				t.Errorf("data tidak ada: code=%d resp=%v, want 404", code, resp)
			}
			if e.public {
				return
			}
			if code, resp := sendJSON(t, guest, e.method, fmt.Sprintf(e.path, "abc"), e.body); code != 401 {
				t.Errorf("belum login: code=%d resp=%v, want 401", code, resp)
			}
			id := o.ID
			if strings.HasPrefix(e.path, "/products") {
				id = p.ID
			}
			if code, resp := sendJSON(t, other, e.method, fmt.Sprintf(e.path, fmt.Sprint(id)), e.body); code != 403 {
				t.Errorf("bukan pemilik: code=%d resp=%v, want 403", code, resp)
			}
		})
	}
}

func TestURLIDValidDB(t *testing.T) {
	_, p := pricingFixture(t, 3*time.Hour, nil)
	o := createURLIDOrder(t, p)
	app := urlIDApp(&JWTClaims{UserID: p.UmkmID, Role: models.RoleAdmin})

	code, resp := sendJSON(t, app, "GET", fmt.Sprintf("/reviews/product/%d", p.ID), "")
	if product, _ := resp["product"].(map[string]any); code != 200 || product["id"] != float64(p.ID) {
		t.Errorf("review produk: code=%d resp=%v", code, resp)
	}
	if code, resp := sendJSON(t, app, "GET", fmt.Sprintf("/orders/%d", o.ID), ""); code != 200 || resp["id"] != float64(o.ID) {
		t.Errorf("detail order: code=%d resp=%v", code, resp)
	}
	// Dua langkah ini memuat ulang order setelah update; respons harus memuat status baru.
	steps := []struct{ path, body, want string }{
		{"/orders/%d/status", `{"status":"` + models.OrderReadyForPickup + `"}`, models.OrderReadyForPickup},
		{"/orders/%d/validate-pickup", `{"pickup_code":"` + *o.PickupCode + `"}`, models.OrderCompleted},
	}
	for i, s := range steps {
		code, resp := sendJSON(t, app, []string{"PATCH", "POST"}[i], fmt.Sprintf(s.path, o.ID), s.body)
		got, _ := resp["order"].(map[string]any)
		if code != 200 || got["id"] != float64(o.ID) || got["status"] != s.want {
			t.Errorf("%s: code=%d resp=%v, want status %s", s.path, code, resp, s.want)
		}
	}
}
