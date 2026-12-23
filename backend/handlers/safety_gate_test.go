package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/saveplate/backend/database"
	"github.com/saveplate/backend/models"
	"github.com/saveplate/backend/services"
)

func TestExcludeGawatProducts(t *testing.T) {
	ps := []models.Product{{ID: 1, UmkmID: 10}, {ID: 2, UmkmID: 20}, {ID: 3, UmkmID: 10}}
	ids := func(ps []models.Product) []uint {
		out := []uint{}
		for _, p := range ps {
			out = append(out, p.ID)
		}
		return out
	}
	if got := ids(services.ExcludeGawatProducts(ps, map[uint]bool{10: true}, 0)); !slices.Equal(got, []uint{2}) {
		t.Errorf("veto penjual 10: %v, want [2]", got)
	}
	if got := ids(services.ExcludeGawatProducts(ps, map[uint]bool{10: true}, 3)); !slices.Equal(got, []uint{2, 3}) {
		t.Errorf("keepID 3 (referensi): %v, want [2 3]", got)
	}
	if got := ids(services.ExcludeGawatProducts(ps, nil, 0)); !slices.Equal(got, []uint{1, 2, 3}) {
		t.Errorf("tanpa GAWAT: %v", got)
	}
}

func TestSafetyStatusOf(t *testing.T) {
	levels := map[uint]string{1: models.KeywordGawat, 2: models.KeywordWarning}
	for _, c := range []struct {
		id      uint
		lvl     string
		blocked bool
	}{{1, "GAWAT", true}, {2, "WARNING", false}, {3, "AMAN", false}} {
		if lvl, b := safetyStatusOf(c.id, levels); lvl != c.lvl || b != c.blocked {
			t.Errorf("penjual %d: %s %v, want %s %v", c.id, lvl, b, c.lvl, c.blocked)
		}
	}
}

// safetyGateFixture: penjual G = GAWAT (3 keyword GAWAT dari 2 customer, 30 hari); S = aman;
// O = GAWAT hanya di luar jendela 30 hari (sudah tidak diveto). Masing-masing satu produk aktif.
type safetyGateFixture struct {
	now            time.Time
	buyer          *models.User
	sellerG        *models.User
	pG, pS, pO     *models.Product
	gawatSellerIDs []uint
}

func newSafetyGateFixture(t *testing.T) safetyGateFixture {
	t.Helper()
	requireTestDB(t)
	t.Setenv("DYNAMIC_PRICING", "")
	db := database.DB
	now := time.Now().UTC().Truncate(time.Second)
	tag := fmt.Sprint(time.Now().UnixNano())
	oldNow := acmfrNow
	acmfrNow = func() time.Time { return now }
	t.Cleanup(func() { acmfrNow = oldNow })

	mustCreate := func(v interface{}, table string, id func() uint) {
		t.Helper()
		if err := db.Create(v).Error; err != nil {
			t.Fatalf("seed %s: %v", table, err)
		}
		cleanupSQL(t, "DELETE FROM "+table+" WHERE id = ?", id())
	}
	newUser := func(role, name string) *models.User {
		u := &models.User{Name: name, Email: fmt.Sprintf("gate_%s_%s@test.com", name, tag), Role: role, Status: models.StatusActive}
		u.SetPassword("password123")
		if err := db.Create(u).Error; err != nil {
			t.Fatalf("seed user: %v", err)
		}
		cleanupUser(t, u.ID)
		return u
	}
	c1, c2 := newUser(models.RoleCustomer, "c1"), newUser(models.RoleCustomer, "c2")
	sg, ss, so := newUser(models.RoleUmkm, "sg"), newUser(models.RoleUmkm, "ss"), newUser(models.RoleUmkm, "so")
	for i, u := range []*models.User{sg, ss, so} {
		lat, lon := -6.88+float64(i)*0.001, 107.58
		p := &models.UMKMProfile{UserID: u.ID, NamaBisnis: "Warung " + u.Name, JenisBisnis: "restoran",
			AlamatOperasional: "Jl. Tes", KontakTelepon: "0800", EstimasiVolumeSampah: "1 kg", JamOperasional: "08-20",
			VerificationStatus: models.VerificationApproved, City: "Bandung", Latitude: &lat, Longitude: &lon}
		mustCreate(p, "umkm_profiles", func() uint { return p.ID })
	}

	at := func(d time.Duration) *time.Time { x := now.Add(d); return &x }
	newProduct := func(u *models.User, name string) *models.Product {
		p := &models.Product{UmkmID: u.ID, Name: name, Category: "Bakery", Status: models.ProductStatusAktif,
			FoodTrustStatus: "Fresh", FoodScore: 90, Stock: 5, InitialStock: 5, WeightPerPortion: 200,
			OriginalPrice: 30000, RescuePrice: 15000, MinPrice: 8000, Tags: []string{},
			PickupDeadline: at(5 * time.Hour), ExpiresAt: at(8 * time.Hour)}
		mustCreate(p, "products", func() uint { return p.ID })
		cleanupSQL(t, "DELETE FROM payments WHERE order_id IN (SELECT id FROM orders WHERE product_id = ?)", p.ID)
		return p
	}
	pG, pS, pO := newProduct(sg, "Roti G "+tag), newProduct(ss, "Roti S "+tag), newProduct(so, "Roti O "+tag)

	review := func(p *models.Product, cust *models.User, created time.Time, levels ...string) {
		o := &models.Order{ProductID: p.ID, CustomerID: cust.ID, Status: models.OrderCompleted, PaymentStatus: models.PaymentPaid, CreatedAt: created}
		mustCreate(o, "orders", func() uint { return o.ID })
		r := &models.Review{OrderID: o.ID, ReviewerID: cust.ID, TargetID: p.UmkmID, Rating: 2, CreatedAt: created}
		mustCreate(r, "reviews", func() uint { return r.ID })
		for i, lv := range levels {
			k := &models.ReviewKeyword{ReviewID: r.ID, Keyword: fmt.Sprintf("kw%d", i), Level: lv, CreatedAt: created}
			mustCreate(k, "review_keywords", func() uint { return k.ID })
		}
	}
	review(pG, c1, now.Add(-5*time.Hour), models.KeywordGawat, models.KeywordGawat)
	review(pG, c2, now.Add(-4*time.Hour), models.KeywordGawat)
	review(pS, c1, now.Add(-5*time.Hour), models.KeywordAman)
	old := now.AddDate(0, 0, -40)
	review(pO, c1, old, models.KeywordGawat, models.KeywordGawat)
	review(pO, c2, old, models.KeywordGawat)

	return safetyGateFixture{now: now, buyer: c1, sellerG: sg, pG: pG, pS: pS, pO: pO, gawatSellerIDs: []uint{sg.ID}}
}

func gateRequest(t *testing.T, app *fiber.App, method, path, body string) (int, []byte) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, b
}

func productIDsIn(t *testing.T, raw []byte, key string) map[uint]bool {
	t.Helper()
	var items []map[string]any
	if key == "" {
		if err := json.Unmarshal(raw, &items); err != nil {
			t.Fatalf("decode %s: %v", raw, err)
		}
	} else {
		var wrap map[string]json.RawMessage
		if err := json.Unmarshal(raw, &wrap); err != nil {
			t.Fatalf("decode %s: %v", raw, err)
		}
		if err := json.Unmarshal(wrap[key], &items); err != nil {
			t.Fatalf("decode %s: %v", key, err)
		}
	}
	out := map[uint]bool{}
	for _, it := range items {
		if id, ok := it["id"].(float64); ok {
			out[uint(id)] = true
		}
	}
	return out
}

// Sumber safety_s veto = sumber yang dipakai adapter AC-MFR (Pers. (1)); query tidak boleh menyimpang.
func TestSafetyGateMatchesACMFRAdapter(t *testing.T) {
	f := newSafetyGateFixture(t)
	gawat, err := services.GawatSellerIDs(database.DB, f.now)
	if err != nil {
		t.Fatal(err)
	}
	in, err := services.BuildACMFRInput(database.DB, services.ACMFRQuery{City: "Bandung"}, f.now)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []*models.Product{f.pG, f.pS, f.pO} {
		s, ok := in.Sellers[fmt.Sprintf("%010d", p.UmkmID)]
		if !ok {
			t.Fatalf("penjual %d tidak ada di input AC-MFR", p.UmkmID)
		}
		if (s.SafetyS == "GAWAT") != gawat[p.UmkmID] {
			t.Errorf("penjual %d: adapter %s, gate GAWAT=%v", p.UmkmID, s.SafetyS, gawat[p.UmkmID])
		}
	}
	if !gawat[f.pG.UmkmID] || gawat[f.pS.UmkmID] || gawat[f.pO.UmkmID] {
		t.Errorf("gate: %v (want hanya penjual G)", gawat)
	}
}

func TestMarketplaceListExcludesGawat(t *testing.T) {
	f := newSafetyGateFixture(t)
	app := fiber.New()
	app.Get("/products/marketplace", GetActiveMarketplaceProducts)
	status, body := gateRequest(t, app, "GET", "/products/marketplace", "")
	if status != 200 {
		t.Fatalf("status %d: %s", status, body)
	}
	ids := productIDsIn(t, body, "")
	if ids[f.pG.ID] || !ids[f.pS.ID] || !ids[f.pO.ID] {
		t.Errorf("list: G=%v S=%v O=%v (want G disembunyikan, S & O tampil)", ids[f.pG.ID], ids[f.pS.ID], ids[f.pO.ID])
	}
}

func TestMarketplaceDetailSafetyBlocked(t *testing.T) {
	f := newSafetyGateFixture(t)
	app := fiber.New()
	app.Get("/products/marketplace/:id", GetMarketplaceProduct)
	for _, c := range []struct {
		path   string
		status int
		code   string
	}{
		{fmt.Sprintf("/products/marketplace/%d", f.pG.ID), 409, "PRODUCT_SAFETY_BLOCKED"},
		{fmt.Sprintf("/products/marketplace/%d", f.pS.ID), 200, ""},
		{fmt.Sprintf("/products/marketplace/%d", f.pO.ID), 200, ""},
		{"/products/marketplace/4000000000", 404, "PRODUCT_NOT_FOUND"},
		{"/products/marketplace/abc", 404, "PRODUCT_NOT_FOUND"},
	} {
		status, body := gateRequest(t, app, "GET", c.path, "")
		var got map[string]any
		if err := json.Unmarshal(body, &got); err != nil {
			t.Fatalf("%s: decode %s", c.path, body)
		}
		code, _ := got["code"].(string)
		if status != c.status || code != c.code {
			t.Errorf("%s: %d %v, want %d %s", c.path, status, got, c.status, c.code)
		}
		if c.status == 200 && got["pricing"] == nil {
			t.Errorf("%s: detail tanpa pricing: %v", c.path, got)
		}
	}
}

func TestCreateOrderSafetyBlocked(t *testing.T) {
	f := newSafetyGateFixture(t)
	app := fiber.New()
	app.Post("/orders", func(c *fiber.Ctx) error {
		c.Locals("user", &JWTClaims{UserID: f.buyer.ID, Role: models.RoleCustomer})
		return NewOrderHandler(nil).CreateOrder(c) // gagal sebelum payment: xendit nil aman
	})
	body := fmt.Sprintf(`{"product_id":%d,"quantity":1,"billing_name":"Tes","billing_phone":"0812"}`, f.pG.ID)
	status, raw := gateRequest(t, app, "POST", "/orders", body)
	var got map[string]any
	json.Unmarshal(raw, &got)
	if status != 409 || got["code"] != "PRODUCT_SAFETY_BLOCKED" || got["error"] == nil {
		t.Errorf("order produk GAWAT: %d %v, want 409 PRODUCT_SAFETY_BLOCKED", status, got)
	}
	if s := productStock(t, f.pG.ID); s != 5 {
		t.Errorf("stok berubah jadi %d walau order ditolak", s)
	}
	var n int64
	database.DB.Model(&models.Order{}).Where("product_id = ? AND customer_id = ? AND status <> ?", f.pG.ID, f.buyer.ID, models.OrderCompleted).Count(&n)
	if n != 0 {
		t.Errorf("order baru tersimpan (%d) walau ditolak", n)
	}

	// Penjual yang GAWAT-nya sudah di luar jendela 30 hari tetap bisa dipesan.
	resp, err := services.CreateOrder(database.DB, f.buyer.ID, orderReq(*f.pO, 1, nil), fakePayment{})
	if err != nil || resp == nil {
		t.Fatalf("order produk O: %v", err)
	}
	cleanupSQL(t, "DELETE FROM orders WHERE id = ?", resp.OrderID)
	cleanupSQL(t, "DELETE FROM payments WHERE order_id = ?", resp.OrderID) // LIFO: jalan sebelum hapus order
}

func TestOwnerAndAdminSeeGawatProducts(t *testing.T) {
	f := newSafetyGateFixture(t)
	app := fiber.New()
	app.Get("/products/umkm/:umkm_id", GetProductsByUMKM)
	app.Get("/admin/products", GetProductsHandler)

	status, raw := gateRequest(t, app, "GET", fmt.Sprintf("/products/umkm/%d", f.sellerG.ID), "")
	if status != 200 {
		t.Fatalf("owner: %d %s", status, raw)
	}
	var own []map[string]any
	if err := json.Unmarshal(raw, &own); err != nil {
		t.Fatal(err)
	}
	if len(own) != 1 || uint(own[0]["id"].(float64)) != f.pG.ID || own[0]["safety_level"] != "GAWAT" || own[0]["safety_blocked"] != true {
		t.Errorf("owner list: %v (want produk G, GAWAT, safety_blocked)", own)
	}

	status, raw = gateRequest(t, app, "GET", "/admin/products?search="+strings.ReplaceAll(f.pG.Name, " ", "%20"), "")
	if status != 200 {
		t.Fatalf("admin: %d %s", status, raw)
	}
	var adm struct {
		Data struct {
			Products []map[string]any `json:"products"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &adm); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, p := range adm.Data.Products {
		if uint(p["id"].(float64)) == f.pG.ID {
			found = true
			if p["safety_level"] != "GAWAT" || p["safety_blocked"] != true {
				t.Errorf("admin: produk G tanpa status veto: %v", p)
			}
		}
	}
	if !found {
		t.Errorf("admin tidak melihat produk G: %s", raw)
	}
}

func TestLegacyRecommendationsExcludeGawat(t *testing.T) {
	f := newSafetyGateFixture(t)
	oldMode := rankerMode
	rankerMode = rankerLegacy
	t.Cleanup(func() { rankerMode = oldMode })
	app := fiber.New()
	app.Get("/products/recommended", GetRecommendedProducts)

	for _, path := range []string{
		"/products/recommended?limit=30",
		"/products/recommended?limit=30&q=Roti",
		fmt.Sprintf("/products/recommended?limit=30&product_id=%d", f.pS.ID), // produk serupa
		fmt.Sprintf("/products/recommended?limit=30&product_id=%d", f.pG.ID), // referensi GAWAT: tetap 200
	} {
		status, raw := gateRequest(t, app, "GET", path, "")
		if status != 200 {
			t.Fatalf("%s: %d %s", path, status, raw)
		}
		ids := productIDsIn(t, raw, "products")
		if ids[f.pG.ID] {
			t.Errorf("%s: produk GAWAT ikut direkomendasikan", path)
		}
		if path != fmt.Sprintf("/products/recommended?limit=30&product_id=%d", f.pS.ID) && !ids[f.pS.ID] {
			t.Errorf("%s: produk aman hilang", path)
		}
	}
}

func TestRecommendationsExcludeFTIBlocked(t *testing.T) {
	f := newSafetyGateFixture(t)
	add := func(label string) uint {
		p := *f.pS
		p.ID, p.FoodTrustStatus, p.Name = 0, label, f.pS.Name+" "+label
		if err := database.DB.Create(&p).Error; err != nil {
			t.Fatalf("seed %q: %v", label, err)
		}
		cleanupSQL(t, "DELETE FROM products WHERE id = ?", p.ID)
		return p.ID
	}
	blocked := []uint{add("Tidak Disarankan Dijual"), add("Tidak Layak Konsumsi")}
	layak, noLabel := add("Layak Dijual"), add("")

	app := fiber.New()
	app.Get("/products/recommended", GetRecommendedProducts)
	const path = "/products/recommended?city=Bandung&limit=30&k=30"
	check := func(name string, ids map[uint]bool, wantNoLabel bool) {
		t.Helper()
		if ids[blocked[0]] || ids[blocked[1]] {
			t.Errorf("%s: produk berlabel FTI ikut: %v", name, ids)
		}
		if !ids[f.pS.ID] || !ids[layak] || ids[noLabel] != wantNoLabel {
			t.Errorf("%s: Fresh=%v Layak=%v tanpaLabel=%v", name, ids[f.pS.ID], ids[layak], ids[noLabel])
		}
	}
	get := func(url string) []byte {
		t.Helper()
		status, raw := gateRequest(t, app, "GET", url, "")
		if status != 200 {
			t.Fatalf("%s: %d %s", url, status, raw)
		}
		return raw
	}

	// Ranker legacy sejak dulu menolak produk tanpa label (InitialFoodScore); tidak diubah.
	setRanker(t, rankerLegacy, false)
	check("legacy", productIDsIn(t, get(path), "products"), false)
	check("similar", productIDsIn(t, get(fmt.Sprintf("%s&product_id=%d", path, f.pO.ID)), "products"), false)
	setRanker(t, rankerACMFR, false)
	check("acmfr", productIDsIn(t, get(path), "products"), true)

	setRanker(t, rankerShadow, false)
	logs := captureACMFRLog(t)
	check("shadow respons", productIDsIn(t, get(path), "products"), false)
	if len(*logs) != 1 {
		t.Fatalf("log shadow: %v", *logs)
	}
	var line struct {
		Top []uint `json:"acmfr_top_k"`
	}
	if err := json.Unmarshal([]byte((*logs)[0]), &line); err != nil {
		t.Fatal(err)
	}
	top := map[uint]bool{}
	for _, id := range line.Top {
		top[id] = true
	}
	check("shadow sisi AC-MFR", top, true)

	for _, id := range blocked {
		p := *f.pS
		p.ID = id
		if _, err := services.CreateOrder(database.DB, f.buyer.ID, orderReq(p, 1, nil), fakePayment{}); !errors.Is(err, services.ErrProductUnsafe) {
			t.Errorf("checkout produk %d: %v, want ErrProductUnsafe", id, err)
		}
	}
}

func TestMarketplaceDetailFTIBlocked(t *testing.T) {
	f := newSafetyGateFixture(t)
	app := fiber.New()
	app.Get("/products/marketplace/:id", GetMarketplaceProduct)
	for label, want := range map[string]int{
		"Tidak Disarankan Dijual": 409, "Tidak Layak Konsumsi": 409,
		"Fresh": 200, "Layak Dijual": 200, "": 200,
	} {
		p := *f.pS
		p.ID, p.FoodTrustStatus, p.Name = 0, label, f.pS.Name+" detail "+label
		if err := database.DB.Create(&p).Error; err != nil {
			t.Fatalf("seed %q: %v", label, err)
		}
		cleanupSQL(t, "DELETE FROM products WHERE id = ?", p.ID)
		status, body := gateRequest(t, app, "GET", fmt.Sprintf("/products/marketplace/%d", p.ID), "")
		var got map[string]any
		if err := json.Unmarshal(body, &got); err != nil {
			t.Fatalf("%q: decode %s", label, body)
		}
		if status != want {
			t.Errorf("label %q: %d %v, want %d", label, status, got, want)
		}
		if want == 409 && (got["code"] != "PRODUCT_UNSAFE" || got["error"] != services.ErrProductUnsafe.Error()) {
			t.Errorf("label %q: body %v, want PRODUCT_UNSAFE", label, got)
		}
		if want == 200 && got["pricing"] == nil {
			t.Errorf("label %q: detail tanpa pricing: %v", label, got)
		}
	}
}
