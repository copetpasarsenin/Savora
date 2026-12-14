package handlers

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/saveplate/backend/database"
	"github.com/saveplate/backend/models"
	"github.com/saveplate/backend/services"
	"github.com/saveplate/backend/services/acmfr"
)

// Veto deadline katalog/checkout = DEADLINE_UNREACHABLE Pers. (1) dengan t_travel = 0 (COARSE_LOCATION).
func TestDeadlineUnreachableUnit(t *testing.T) {
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	tBuf := time.Duration(acmfr.DefaultConfig().TBuf * float64(time.Hour))
	at := func(d time.Duration) *time.Time { x := now.Add(d); return &x }
	for _, c := range []struct {
		name            string
		pickup, expires *time.Time
		want            bool
	}{
		{"sisa > t_buf", at(tBuf + time.Second), nil, false},
		{"sisa tepat t_buf (lolos L1)", at(tBuf), nil, false},
		{"sisa < t_buf", at(tBuf - time.Second), nil, true},
		{"sudah lewat", at(-time.Minute), nil, true},
		{"fallback expires_at", nil, at(tBuf - time.Second), true},
		{"pickup_deadline didahulukan", at(2 * time.Hour), at(time.Minute), false},
		{"tanpa batas ambil", nil, nil, false},
	} {
		p := models.Product{PickupDeadline: c.pickup, ExpiresAt: c.expires}
		if got := services.DeadlineUnreachable(p, now); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	ps := []models.Product{{ID: 1, PickupDeadline: at(time.Minute)}, {ID: 2, PickupDeadline: at(time.Hour)}, {ID: 3}}
	if got := services.ExcludeDeadlineUnreachable(ps, now, 0); len(got) != 2 || got[0].ID != 2 || got[1].ID != 3 {
		t.Errorf("exclude: %v", got)
	}
	if got := services.ExcludeDeadlineUnreachable(ps, now, 1); len(got) != 3 {
		t.Errorf("keepID: %v", got)
	}
}

func TestDeadlineGate(t *testing.T) {
	f := newSafetyGateFixture(t)
	db := database.DB
	seller := f.pS.UmkmID
	at := func(d time.Duration) *time.Time { x := f.now.Add(d); return &x }
	mk := func(name string, pickup, expires *time.Time) *models.Product {
		p := &models.Product{UmkmID: seller, Name: name + " " + f.pS.Name, Category: "Bakery", Status: models.ProductStatusAktif,
			FoodTrustStatus: "Fresh", FoodScore: 90, Stock: 5, InitialStock: 5, WeightPerPortion: 200,
			OriginalPrice: 30000, RescuePrice: 15000, MinPrice: 8000, Tags: []string{},
			PickupDeadline: pickup, ExpiresAt: expires}
		if err := db.Create(p).Error; err != nil {
			t.Fatal(err)
		}
		cleanupSQL(t, "DELETE FROM products WHERE id = ?", p.ID)
		cleanupSQL(t, "DELETE FROM payments WHERE order_id IN (SELECT id FROM orders WHERE product_id = ?)", p.ID)
		return p
	}
	pU := mk("Unreach", at(10*time.Minute), at(time.Hour)) // sisa 10 menit < t_buf 15 menit
	pE := mk("ExpOnly", nil, at(10*time.Minute))           // fallback expires_at
	pR := mk("Reach", at(20*time.Minute), at(time.Hour))   // masih terkejar tanpa GPS
	pT := mk("Tepat", at(15*time.Minute), at(time.Hour))   // tepat t_buf: hanya dipakai cek paritas (jam tetap)

	t.Run("sama dengan ranker untuk pembeli tanpa GPS", func(t *testing.T) {
		in, err := services.BuildACMFRInput(db, services.ACMFRQuery{City: "Bandung"}, f.now)
		if err != nil {
			t.Fatal(err)
		}
		codes := map[string]string{}
		opts := acmfr.DefaultOptions()
		opts.K = 1000
		opts.OnBlock = func(id, code string) { codes[id] = code }
		if _, _, _, err := acmfr.Rank(in.Ctx, in.Products, in.Sellers, in.Priors, acmfr.DefaultConfig(), opts); err != nil {
			t.Fatal(err)
		}
		for _, p := range []*models.Product{pU, pE, pR, pT, f.pS} {
			ranker := codes[fmt.Sprintf("%010d", p.ID)] == acmfr.BlockDeadline
			if gate := services.DeadlineUnreachable(*p, f.now); gate != ranker {
				t.Errorf("produk %s: gate %v, ranker DEADLINE_UNREACHABLE %v", p.Name, gate, ranker)
			}
		}
		if codes[fmt.Sprintf("%010d", pU.ID)] != acmfr.BlockDeadline || codes[fmt.Sprintf("%010d", pT.ID)] != "" {
			t.Errorf("kode ranker: %v", codes)
		}
	})

	app := fiber.New()
	app.Get("/products/marketplace", GetActiveMarketplaceProducts)
	app.Get("/products/marketplace/:id", GetMarketplaceProduct)
	app.Get("/products/umkm/:umkm_id", GetProductsByUMKM)
	app.Get("/admin/products", GetProductsHandler)
	app.Get("/products/recommended", GetRecommendedProducts)
	app.Post("/orders", func(c *fiber.Ctx) error {
		c.Locals("user", &JWTClaims{UserID: f.buyer.ID, Role: models.RoleCustomer})
		return NewOrderHandler(nil).CreateOrder(c)
	})

	t.Run("list dan rekomendasi legacy", func(t *testing.T) {
		_, raw := gateRequest(t, app, "GET", "/products/marketplace", "")
		ids := productIDsIn(t, raw, "")
		if ids[pU.ID] || ids[pE.ID] || !ids[pR.ID] || !ids[f.pS.ID] {
			t.Errorf("list: U=%v E=%v R=%v S=%v", ids[pU.ID], ids[pE.ID], ids[pR.ID], ids[f.pS.ID])
		}
		oldMode := rankerMode
		rankerMode = rankerLegacy
		t.Cleanup(func() { rankerMode = oldMode })
		_, raw = gateRequest(t, app, "GET", "/products/recommended?limit=30", "")
		ids = productIDsIn(t, raw, "products")
		if ids[pU.ID] || ids[pE.ID] || !ids[pR.ID] {
			t.Errorf("legacy: U=%v E=%v R=%v", ids[pU.ID], ids[pE.ID], ids[pR.ID])
		}
	})

	t.Run("detail", func(t *testing.T) {
		for _, c := range []struct {
			p      *models.Product
			status int
			code   string
		}{{pU, 409, "DEADLINE_UNREACHABLE"}, {pE, 409, "DEADLINE_UNREACHABLE"}, {pR, 200, ""}} {
			status, raw := gateRequest(t, app, "GET", fmt.Sprintf("/products/marketplace/%d", c.p.ID), "")
			var got map[string]any
			json.Unmarshal(raw, &got)
			if code, _ := got["code"].(string); status != c.status || code != c.code {
				t.Errorf("%s: %d %v, want %d %s", c.p.Name, status, got, c.status, c.code)
			}
		}
	})

	t.Run("create order 409", func(t *testing.T) {
		body := fmt.Sprintf(`{"product_id":%d,"quantity":1,"billing_name":"Tes","billing_phone":"0812"}`, pU.ID)
		status, raw := gateRequest(t, app, "POST", "/orders", body)
		var got map[string]any
		json.Unmarshal(raw, &got)
		if status != 409 || got["code"] != "DEADLINE_UNREACHABLE" {
			t.Errorf("order: %d %v", status, got)
		}
		if s := productStock(t, pU.ID); s != 5 {
			t.Errorf("stok berubah jadi %d", s)
		}
		resp, err := services.CreateOrder(db, f.buyer.ID, orderReq(*pR, 1, nil), fakePayment{})
		if err != nil || resp == nil {
			t.Fatalf("order produk terkejar: %v", err)
		}
		cleanupSQL(t, "DELETE FROM orders WHERE id = ?", resp.OrderID)
		cleanupSQL(t, "DELETE FROM payments WHERE order_id = ?", resp.OrderID)
	})

	t.Run("pemilik dan admin tetap melihat + status", func(t *testing.T) {
		_, raw := gateRequest(t, app, "GET", fmt.Sprintf("/products/umkm/%d", seller), "")
		var own []map[string]any
		if err := json.Unmarshal(raw, &own); err != nil {
			t.Fatal(err)
		}
		want := map[uint]bool{pU.ID: true, pE.ID: true, pR.ID: false, f.pS.ID: false}
		seen := 0
		for _, p := range own {
			id := uint(p["id"].(float64))
			if w, ok := want[id]; ok {
				seen++
				if p["deadline_unreachable"] != w {
					t.Errorf("owner produk %d: deadline_unreachable %v, want %v", id, p["deadline_unreachable"], w)
				}
			}
		}
		if seen != len(want) {
			t.Errorf("owner hanya melihat %d dari %d produk", seen, len(want))
		}
		_, raw = gateRequest(t, app, "GET", "/admin/products?search="+strings.ReplaceAll(pU.Name, " ", "%20"), "")
		var adm struct {
			Data struct {
				Products []map[string]any `json:"products"`
			} `json:"data"`
		}
		json.Unmarshal(raw, &adm)
		if len(adm.Data.Products) != 1 || adm.Data.Products[0]["deadline_unreachable"] != true {
			t.Errorf("admin: %s", raw)
		}
	})
}
