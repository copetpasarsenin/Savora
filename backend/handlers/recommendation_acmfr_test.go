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
	"github.com/saveplate/backend/services/acmfr"
	"gorm.io/gorm"
)

// ---- helper ----

func setRanker(t *testing.T, mode string, allow bool) {
	t.Helper()
	oldMode, oldAllow := rankerMode, rankerAllowOverride
	rankerMode, rankerAllowOverride = mode, allow
	t.Cleanup(func() { rankerMode, rankerAllowOverride = oldMode, oldAllow })
}

// captureACMFRLog mengganti penulis log; kembalian = baris yang ditulis.
func captureACMFRLog(t *testing.T) *[]string {
	t.Helper()
	var lines []string
	old := acmfrLog
	acmfrLog = func(b []byte) { lines = append(lines, string(b)) }
	t.Cleanup(func() { acmfrLog = old })
	return &lines
}

func getRec(t *testing.T, app *fiber.App, url string) (int, string) {
	t.Helper()
	resp, err := app.Test(httptest.NewRequest("GET", url, nil), -1)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func recApp(userID uint) *fiber.App {
	app := fiber.New()
	app.Get("/r", func(c *fiber.Ctx) error {
		if userID != 0 {
			c.Locals("user", &JWTClaims{UserID: userID, Role: models.RoleCustomer})
		}
		return c.Next()
	}, GetRecommendedProducts)
	return app
}

func decodeJSON(t *testing.T, s string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		t.Fatalf("bukan JSON: %v\n%s", err, s)
	}
	return m
}

// ---- unit (tanpa DB) ----

func TestParseRankerEnv(t *testing.T) {
	cases := []struct {
		mode, override string
		want           string
		allow          bool
	}{
		{"", "", rankerLegacy, false},
		{"legacy", "false", rankerLegacy, false},
		{" ACMFR ", "true", rankerACMFR, true},
		{"shadow", "TRUE", rankerShadow, true},
		{"tfidf", "1", rankerLegacy, false},
	}
	for _, c := range cases {
		m, a := parseRankerEnv(c.mode, c.override)
		if m != c.want || a != c.allow {
			t.Errorf("parseRankerEnv(%q,%q) = %s,%v want %s,%v", c.mode, c.override, m, a, c.want, c.allow)
		}
	}
}

func TestSelectRanker(t *testing.T) {
	app := fiber.New()
	app.Get("/r", func(c *fiber.Ctx) error { return c.SendString(selectRanker(c)) })
	cases := []struct {
		mode  string
		allow bool
		query string
		want  string
	}{
		{rankerLegacy, false, "", rankerLegacy},
		{rankerACMFR, false, "", rankerACMFR},
		{rankerShadow, false, "", rankerShadow},
		{rankerLegacy, false, "?ranker=acmfr", rankerLegacy}, // override mati
		{rankerACMFR, false, "?ranker=legacy", rankerACMFR},
		{rankerLegacy, true, "?ranker=acmfr", rankerACMFR},
		{rankerACMFR, true, "?ranker=legacy", rankerLegacy},
		{rankerShadow, true, "?ranker=acmfr", rankerACMFR},
		{rankerLegacy, true, "?ranker=shadow", rankerLegacy},            // hanya acmfr|legacy
		{rankerACMFR, true, "?ranker=acmfr&product_id=3", rankerLegacy}, // K6
		{rankerShadow, false, "?product_id=3", rankerLegacy},
		{rankerACMFR, false, "?product_id=-1", rankerACMFR},
	}
	for _, c := range cases {
		setRanker(t, c.mode, c.allow)
		if _, got := getRec(t, app, "/r"+c.query); got != c.want {
			t.Errorf("mode=%s allow=%v %s: got %s want %s", c.mode, c.allow, c.query, got, c.want)
		}
	}
}

func TestParseACMFRParams(t *testing.T) {
	app := fiber.New()
	app.Get("/r", func(c *fiber.Ctx) error {
		p, err := parseACMFRParams(c)
		if err != nil {
			return c.Status(400).SendString(err.Error())
		}
		return c.JSON(p)
	})
	ok := []struct {
		url  string
		want string
	}{
		{"/r", `{"Query":{"City":"","Lat":null,"Lon":null,"CustomerID":null,"Category":"","Query":""},"K":8}`},
		{"/r?k=100&city=%20bandung%20&lat=-6.8735&lon=107.5775&q=roti&category=Bakery",
			`{"Query":{"City":"bandung","Lat":-6.8735,"Lon":107.5775,"CustomerID":null,"Category":"Bakery","Query":"roti"},"K":30}`},
		{"/r?k=3&city=Jakarta", `{"Query":{"City":"Jakarta","Lat":null,"Lon":null,"CustomerID":null,"Category":"","Query":""},"K":3}`},
	}
	for _, c := range ok {
		if code, body := getRec(t, app, c.url); code != 200 || body != c.want {
			t.Errorf("%s: %d %s", c.url, code, body)
		}
	}
	for _, url := range []string{"/r?lat=-6.9", "/r?lon=107.6", "/r?lat=abc&lon=107.6", "/r?lat=51.5&lon=-0.12",
		"/r?lat=NaN&lon=107.6", "/r?k=0", "/r?k=-2", "/r?k=abc"} {
		if code, _ := getRec(t, app, url); code != 400 {
			t.Errorf("%s: code %d, want 400", url, code)
		}
	}
}

// Validasi terjadi sebelum DB disentuh, jadi handler penuh bisa dites tanpa DB.
func TestRecommendedACMFRBadParams400(t *testing.T) {
	setRanker(t, rankerACMFR, false)
	app := recApp(0)
	for _, url := range []string{"/r?lat=-6.9", "/r?lat=200&lon=107.6", "/r?k=0"} {
		code, body := getRec(t, app, url)
		if code != 400 || !strings.Contains(body, `"error"`) {
			t.Errorf("%s: %d %s", url, code, body)
		}
	}
}

func TestACMFRReason(t *testing.T) {
	cases := []struct {
		it   acmfr.RankedItem
		want string
	}{
		{acmfr.RankedItem{UrgencyLevel: "High Urgency", SPref: 0.9, DUs: 0.5}, "Segera diselamatkan"},
		{acmfr.RankedItem{UrgencyLevel: "Normal", SPref: 0.6, DUs: 0.5}, "Sesuai seleramu"},
		{acmfr.RankedItem{UrgencyLevel: "Moderate", DUs: 1.9}, "Dekat dari lokasimu"},
		{acmfr.RankedItem{UrgencyLevel: "Moderate", DUs: 0, StatusFlags: []string{"COARSE_LOCATION"}}, "Perlu segera diambil"},
		{acmfr.RankedItem{UrgencyLevel: "Normal", DUs: 5, StatusFlags: []string{"NEW_SELLER_NEUTRAL_EPP"}}, "UMKM baru"},
		{acmfr.RankedItem{UrgencyLevel: "Normal", DUs: 5}, "Produk surplus siap diambil"},
	}
	for i, c := range cases {
		if got := acmfrReason(c.it); got != c.want {
			t.Errorf("#%d: %q want %q", i, got, c.want)
		}
	}
}

func TestACMFRResponseContract(t *testing.T) {
	const pCurr = 4321.987
	r := acmfrResult{
		In: services.ACMFRInput{Sellers: map[string]acmfr.Seller{
			"0000000007": {SafetyS: "WASPADA"}, "0000000008": {SafetyS: "AMAN"},
		}},
		Ranked: []acmfr.RankedItem{
			{ProductID: "0000000001", SellerID: "0000000007", SFinal: 0.123456, SUrg: 0.8, PCurr: pCurr,
				UrgencyLevel: "High Urgency", ReviewFlag: "SELLER_FALLBACK", DUs: 1.5, StatusFlags: []string{"WASPADA"}},
			{ProductID: "0000000002", SellerID: "0000000008", SFinal: 0.1, PCurr: pCurr, UrgencyLevel: "Normal",
				StatusFlags: []string{"COARSE_LOCATION"}},
			{ProductID: "0000000099", SellerID: "0000000008", PCurr: pCurr}, // sudah terhapus -> dilewati
		},
		Status: "USER_COLD_START_BASE", UserStatus: "USER_COLD_START_BASE",
		Audit: acmfr.AuditCounts{TotalCatalog: 3, EligibleL1: 3, Scored: 3},
	}
	prods := map[uint]models.Product{
		1: {ID: 1, UmkmID: 7, Name: "Roti", Category: "Bakery & Roti", RescuePrice: 9000, OriginalPrice: 20000, Status: models.ProductStatusAktif, Stock: 2, FoodTrustStatus: "Fresh"},
		2: {ID: 2, UmkmID: 8, Name: "Nasi", Category: "Makanan Siap Saji", RescuePrice: 7000, OriginalPrice: 15000},
	}
	b, _ := json.Marshal(acmfrResponse(r, prods, map[uint]string{7: "Warung A"}, "", time.Now()))
	body := string(b)
	// Harga respons dihitung ulang dari produk (PriceProduct), bukan disalin dari item Rank.
	if strings.Contains(body, "4321.987") {
		t.Fatalf("P_curr item Rank bocor ke respons: %s", body)
	}
	m := decodeJSON(t, body)
	for _, k := range []string{"mode", "total", "products", "ranker", "user_status", "audit"} {
		if _, ok := m[k]; !ok {
			t.Errorf("field top-level %q hilang", k)
		}
	}
	if _, ok := m["block_codes"]; ok {
		t.Errorf("block_codes tidak boleh ada di respons tidak kosong: %v", m)
	}
	if _, ok := m["reason_code"]; ok || m["ranker"] != "acmfr" || m["total"] != 2.0 || m["mode"] != "cold_start" {
		t.Errorf("top-level: %v", m)
	}
	items := m["products"].([]any)
	if len(items) != 2 {
		t.Fatalf("products: %v", items)
	}
	legacyKeys := []string{"id", "umkm_id", "name", "category", "rescue_price", "original_price", "stock", "status",
		"expires_at", "tags", "smart_score", "computed_food_score", "safety_level", "recommendation_reason", "score_breakdown"}
	acmfrKeys := []string{"s_final", "s_base", "s_rep", "s_urg", "s_prox", "s_pref", "urgency_level", "review_flag",
		"status_flags", "distance_km", "safety"}
	pricingKeys := []string{"unit_price", "p_curr_raw", "p_orig", "tier", "s_urg", "dynamic_active"}
	for _, it := range items {
		p := it.(map[string]any)
		pr, _ := p["pricing"].(map[string]any)
		for _, k := range pricingKeys {
			if _, ok := pr[k]; !ok {
				t.Errorf("produk %v: pricing.%s hilang: %v", p["id"], k, pr)
			}
		}
		_, pMin := pr["p_min"]
		_, minPrice := p["min_price"]
		if pMin || minPrice { // F-04: harga minimum rahasia UMKM
			t.Errorf("produk %v: harga minimum terkirim: %v", p["id"], p)
		}
		for _, k := range legacyKeys {
			if _, ok := p[k]; !ok {
				t.Errorf("produk %v: field lama %q hilang", p["id"], k)
			}
		}
		a := p["acmfr"].(map[string]any)
		got := []string{}
		for k := range a {
			got = append(got, k)
		}
		slices.Sort(got)
		if want := slices.Sorted(slices.Values(acmfrKeys)); !slices.Equal(got, want) {
			t.Errorf("blok acmfr: %v want %v", got, want)
		}
	}
	p1, p2 := items[0].(map[string]any), items[1].(map[string]any)
	a1, a2 := p1["acmfr"].(map[string]any), p2["acmfr"].(map[string]any)
	if p1["smart_score"] != 12.35 || p1["safety_level"] != "WARNING" || a1["safety"] != "WASPADA" || a1["distance_km"] != 1.5 ||
		p1["recommendation_reason"] != "Segera diselamatkan" || p1["umkm_name"] != "Warung A" {
		t.Errorf("produk 1: %v", p1)
	}
	if p2["safety_level"] != "AMAN" || a2["distance_km"] != nil || a2["safety"] != "AMAN" {
		t.Errorf("produk 2: %v", p2)
	}

	// Kosong: reason_code ada, products = [] (bukan null).
	b, _ = json.Marshal(acmfrResponse(acmfrResult{Status: "EMPTY_ELIGIBLE_SET", UserStatus: "USER_COLD_START_BASE"}, nil, nil, "", time.Now()))
	if s := string(b); !strings.Contains(s, `"products":[]`) || !strings.Contains(s, `"reason_code":"EMPTY_ELIGIBLE_SET"`) ||
		!strings.Contains(s, `"user_status":"USER_COLD_START_BASE"`) {
		t.Errorf("respons kosong: %s", s)
	}
	if s := string(b); !strings.Contains(s, `"block_codes":{}`) {
		t.Errorf("respons kosong tanpa blokir: block_codes harus {}: %s", s)
	}
	// Kosong dengan blokir: hanya jumlah per kode, tanpa id produk / alasan.
	empty := acmfrResult{Status: "EMPTY_ELIGIBLE_SET", Blocked: []acmfrLogBlock{
		{ID: 11, Code: acmfr.BlockCity, Reason: "x"}, {ID: 12, Code: acmfr.BlockRadius, Reason: "y"}, {ID: 13, Code: acmfr.BlockRadius, Reason: "y"},
	}}
	b, _ = json.Marshal(acmfrResponse(empty, nil, nil, "", time.Now()))
	if s := string(b); !strings.Contains(s, `"block_codes":{"CITY_MISMATCH":1,"OUT_OF_RADIUS":2}`) || strings.Contains(s, `"id":1`) || strings.Contains(s, "reason\":") {
		t.Errorf("block_codes: %s", s)
	}
}

// Respons tidak kosong identik dengan atau tanpa daftar blokir (Paket A hanya menambah field saat kosong).
func TestACMFRResponseNonEmptyUnchangedByBlocked(t *testing.T) {
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	r := acmfrResult{
		In:     services.ACMFRInput{Sellers: map[string]acmfr.Seller{"0000000007": {SafetyS: "AMAN"}}},
		Ranked: []acmfr.RankedItem{{ProductID: "0000000001", SellerID: "0000000007", SFinal: 0.4, UrgencyLevel: "Normal"}},
		Status: "USER_COLD_START_BASE", UserStatus: "USER_COLD_START_BASE",
	}
	prods := map[uint]models.Product{1: {ID: 1, UmkmID: 7, Name: "Roti", RescuePrice: 9000, OriginalPrice: 20000}}
	a, _ := json.Marshal(acmfrResponse(r, prods, nil, "", now))
	r.Blocked = []acmfrLogBlock{{ID: 2, Code: acmfr.BlockDeadline}}
	b, _ := json.Marshal(acmfrResponse(r, prods, nil, "", now))
	if string(a) != string(b) {
		t.Errorf("respons tidak kosong berubah:\n%s\n%s", a, b)
	}
}

func TestACMFRLogLine(t *testing.T) {
	cid := uint(4242)
	p := acmfrParams{K: 2, Query: services.ACMFRQuery{City: "Bandung", Lat: fp(-6.87), Lon: fp(107.57), CustomerID: &cid}}
	r := acmfrResult{Ranked: []acmfr.RankedItem{{ProductID: "0000000005", PCurr: 12500.4, UnitPrice: 12501}}, UserStatus: "USER_WARM_UP"}
	b, _ := json.Marshal(newACMFRLogLine("acmfr_rank", p, r, nil))
	s := string(b)
	if !strings.Contains(s, `"acmfr_top_k":[5]`) || !strings.Contains(s, `"p_curr":[12500.4]`) || !strings.Contains(s, `"unit_price":[12501]`) || !strings.Contains(s, `"guest":false`) ||
		strings.Contains(s, "4242") || strings.Contains(s, "107.57") {
		t.Errorf("log: %s", s)
	}
	if acmfrQueryHash(p.Query, 2) == acmfrQueryHash(p.Query, 3) {
		t.Errorf("hash harus berubah bila k berubah")
	}
}

// Log per item memuat komponen skor (Pers. 1–13) + status cold start; item terblokir memuat kode +
// alasan; minat pembeli (food_interests / p_u^init) tidak pernah masuk log.
func TestACMFRLogItemsAndBlocked(t *testing.T) {
	cid := uint(4242)
	p := acmfrParams{K: 2, Query: services.ACMFRQuery{City: "Bandung", CustomerID: &cid, FoodInterests: []string{"Vegan", "Organik"}}}
	r := acmfrResult{
		In: services.ACMFRInput{Ctx: acmfr.QueryContext{UserID: "0000004242", PInitU: []float64{0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 1}}},
		Ranked: []acmfr.RankedItem{{ProductID: "0000000005", SellerID: "0000000007", SFinal: 0.61, SBase: 0.55, SRep: 0.7,
			SUrg: 0.8, SProx: 0.9, SPref: 0.95, RHatI: 4.1, EPPHatS: 0.88, PCurr: 12500.4, UnitPrice: 12501,
			UrgencyLevel: "High Urgency", ReviewFlag: "INSUFFICIENT_REVIEW_DATA", DUs: 1.2,
			StatusFlags: []string{"NEW_SELLER_NEUTRAL_EPP", "ESTIMATED_STOCK_RATIO"}}},
		UserStatus: "USER_COLD_START_ONBOARDING", WPref: 0.15,
		Blocked: []acmfrLogBlock{
			{ID: 6, Code: acmfr.BlockGawat, Reason: acmfrBlockReasons[acmfr.BlockGawat]},
			{ID: 9, Code: acmfr.BlockLowQuality, Reason: acmfrBlockReasons[acmfr.BlockLowQuality]},
		},
	}
	for _, event := range []string{"acmfr_rank", "acmfr_shadow"} {
		b, _ := json.Marshal(newACMFRLogLine(event, p, r, nil))
		s := string(b)
		for _, bad := range []string{"food_interests", "p_init", "Vegan", "Organik", "4242"} {
			if strings.Contains(s, bad) {
				t.Errorf("%s: log memuat %q: %s", event, bad, s)
			}
		}
		l := decodeJSON(t, s)
		if l["user_status"] != "USER_COLD_START_ONBOARDING" {
			t.Errorf("%s: user_status %v", event, l["user_status"])
		}
		items := l["items"].([]any)
		if len(items) != 1 {
			t.Fatalf("%s: items %v", event, items)
		}
		it := items[0].(map[string]any)
		want := map[string]any{"id": 5.0, "S_final": 0.61, "S_base": 0.55, "S_rep": 0.7, "S_urg": 0.8, "S_prox": 0.9,
			"S_pref": 0.95, "w_pref": 0.15, "R_hat_i": 4.1, "EPP_hat_s": 0.88, "P_curr": 12500.4, "unit_price": 12501.0,
			"urgency_level": "High Urgency", "review_flag": "INSUFFICIENT_REVIEW_DATA", "d_us": 1.2}
		for k, v := range want {
			if it[k] != v {
				t.Errorf("%s: item.%s = %v, want %v", event, k, it[k], v)
			}
		}
		if fl := it["status_flags"].([]any); len(fl) != 2 || fl[0] != "NEW_SELLER_NEUTRAL_EPP" {
			t.Errorf("%s: status_flags %v", event, fl)
		}
		bl := l["blocked"].([]any)
		if len(bl) != 2 {
			t.Fatalf("%s: blocked %v", event, bl)
		}
		b0 := bl[0].(map[string]any)
		if b0["id"] != 6.0 || b0["code"] != "GAWAT" || b0["reason"] == "" || bl[1].(map[string]any)["code"] != "LOW_QUALITY_BLOCKED" {
			t.Errorf("%s: blocked %v", event, bl)
		}
	}

	// Hasil kosong: items/blocked tetap array (bukan null) supaya parser log tidak perlu kasus khusus.
	b, _ := json.Marshal(newACMFRLogLine("acmfr_rank", p, acmfrResult{Status: "EMPTY_ELIGIBLE_SET"}, nil))
	if s := string(b); !strings.Contains(s, `"items":[]`) || !strings.Contains(s, `"blocked":[]`) {
		t.Errorf("log kosong: %s", s)
	}
}

// ---- integrasi (DB lokal) ----

func TestRecommendedRankerDB(t *testing.T) {
	requireTestDB(t)
	db := database.DB
	now := time.Now().UTC().Truncate(time.Second)
	tag := now.Format("20060102150405.000000")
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
		u := &models.User{Name: name, Email: fmt.Sprintf("rec_%s_%s@test.com", name, tag), Role: role, Status: models.StatusActive}
		u.SetPassword("password123")
		if err := db.Create(u).Error; err != nil {
			t.Fatalf("seed user: %v", err)
		}
		cleanupUser(t, u.ID)
		return u
	}
	sa, sb := newUser(models.RoleUmkm, "sa"), newUser(models.RoleUmkm, "sb")
	cust := newUser(models.RoleCustomer, "cust")
	newProfile := func(u *models.User, city string, lat, lon float64) {
		p := &models.UMKMProfile{UserID: u.ID, NamaBisnis: "Warung " + u.Name, JenisBisnis: "restoran",
			AlamatOperasional: "Jl. Tes", KontakTelepon: "0800", EstimasiVolumeSampah: "1 kg", JamOperasional: "08-20",
			VerificationStatus: models.VerificationApproved, City: city, Latitude: &lat, Longitude: &lon}
		mustCreate(p, "umkm_profiles", func() uint { return p.ID })
	}
	newProfile(sa, "Bandung", -6.8800, 107.5800)
	newProfile(sb, "Cimahi", -6.8722, 107.5425)
	cp := &models.CustomerProfile{UserID: cust.ID, City: "Bandung"}
	mustCreate(cp, "customer_profiles", func() uint { return cp.ID })

	at := func(d time.Duration) *time.Time { x := now.Add(d); return &x }
	// Tanpa production_time: FoodScore legacy statis, jadi body legacy deterministik antar-request.
	newProduct := func(p models.Product) *models.Product {
		p.Status, p.FoodTrustStatus, p.FoodScore, p.Tags = models.ProductStatusAktif, "Fresh", 90, []string{}
		mustCreate(&p, "products", func() uint { return p.ID })
		return &p
	}
	p1 := newProduct(models.Product{UmkmID: sa.ID, Name: "Roti Keju", Category: "Bakery & Roti", Stock: 3, InitialStock: 10,
		PickupDeadline: at(5 * time.Hour), ExpiresAt: at(8 * time.Hour), OriginalPrice: 20000, RescuePrice: 10000, MinPrice: 8000})
	newProduct(models.Product{UmkmID: sa.ID, Name: "Nasi Ayam", Category: "Makanan Siap Saji", Stock: 5,
		ExpiresAt: at(3 * time.Hour), OriginalPrice: 15000, RescuePrice: 9000, MinPrice: 6000})
	newProduct(models.Product{UmkmID: sa.ID, Name: "Brownies", Category: "Snack & Camilan", Stock: 4, InitialStock: 8,
		ExpiresAt: at(10 * time.Hour), OriginalPrice: 12000, RescuePrice: 6000, MinPrice: 6000})
	pCimahi := newProduct(models.Product{UmkmID: sb.ID, Name: "Roti Cimahi", Category: "Bakery & Roti", Stock: 2, InitialStock: 4,
		ExpiresAt: at(6 * time.Hour), OriginalPrice: 18000, RescuePrice: 9000, MinPrice: 7000})

	app := recApp(0)
	const geo = "city=Bandung&lat=-6.8735&lon=107.5775"
	logs := captureACMFRLog(t)

	setRanker(t, rankerLegacy, false)
	code, legacyBody := getRec(t, app, "/r?"+geo)
	if code != 200 || strings.Contains(legacyBody, `"ranker"`) || len(decodeJSON(t, legacyBody)["products"].([]any)) != 4 {
		t.Fatalf("legacy: %d %s", code, legacyBody)
	}
	for _, it := range decodeJSON(t, legacyBody)["products"].([]any) {
		p := it.(map[string]any)
		if pr, ok := p["pricing"].(map[string]any); !ok || pr["p_orig"] != p["rescue_price"] || pr["unit_price"].(float64) > p["rescue_price"].(float64) {
			t.Errorf("legacy pricing produk %v: %v", p["id"], p["pricing"])
		}
	}
	if len(*logs) != 0 {
		t.Errorf("legacy tidak boleh menulis log AC-MFR: %v", *logs)
	}

	t.Run("shadow = body legacy + 1 baris log", func(t *testing.T) {
		setRanker(t, rankerShadow, false)
		*logs = nil
		code, body := getRec(t, app, "/r?"+geo)
		if code != 200 || body != legacyBody {
			t.Fatalf("shadow mengubah respons: %d\n%s\nvs\n%s", code, body, legacyBody)
		}
		if len(*logs) != 1 {
			t.Fatalf("log shadow: %v", *logs)
		}
		l := decodeJSON(t, (*logs)[0])
		if l["event"] != "acmfr_shadow" || l["error"] != nil || len(l["legacy_top_k"].([]any)) != 4 ||
			len(l["acmfr_top_k"].([]any)) != 3 || l["overlap_at_k"] != 3.0/8 || l["user_status"] != "USER_COLD_START_BASE" ||
			l["p_curr"] == nil || l["meta"] == nil {
			t.Errorf("log shadow: %s", (*logs)[0])
		}
		// Komponen skor per item + kode blokir ikut di log shadow (G8–G10).
		items, blocked := l["items"].([]any), l["blocked"].([]any)
		if len(items) != 3 || items[0].(map[string]any)["w_pref"] != 0.0 || items[0].(map[string]any)["S_base"] == nil {
			t.Errorf("items shadow: %v", items)
		}
		if len(blocked) != 1 || blocked[0].(map[string]any)["code"] != acmfr.BlockCity ||
			uint(blocked[0].(map[string]any)["id"].(float64)) != pCimahi.ID {
			t.Errorf("blocked shadow: %v", blocked)
		}
	})

	t.Run("shadow tetap 200 walau AC-MFR gagal", func(t *testing.T) {
		setRanker(t, rankerShadow, false)
		oldB, oldR := acmfrBuildInput, acmfrRank
		t.Cleanup(func() { acmfrBuildInput, acmfrRank = oldB, oldR })
		inject := []struct {
			name, url, wantErr string
			set                func()
		}{
			{"adapter error", "/r?" + geo, "injected", func() {
				acmfrBuildInput = func(*gorm.DB, services.ACMFRQuery, time.Time) (services.ACMFRInput, error) {
					return services.ACMFRInput{}, errors.New("injected")
				}
			}},
			{"rank panic", "/r?" + geo, "panic: boom", func() {
				acmfrBuildInput = oldB
				acmfrRank = func(acmfr.QueryContext, []acmfr.Product, map[string]acmfr.Seller, acmfr.Priors, acmfr.Config, acmfr.Options) ([]acmfr.RankedItem, acmfr.AuditCounts, string, error) {
					panic("boom")
				}
			}},
			{"param tidak valid", "/r?city=Bandung&lat=abc&lon=107.5", "lat harus berupa angka", func() { acmfrRank = oldR }},
		}
		for _, c := range inject {
			c.set()
			*logs = nil
			code, body := getRec(t, app, c.url)
			if code != 200 || len(decodeJSON(t, body)["products"].([]any)) != 4 || strings.Contains(body, `"ranker"`) {
				t.Errorf("%s: %d %s", c.name, code, body)
			}
			if len(*logs) != 1 || !strings.Contains(decodeJSON(t, (*logs)[0])["error"].(string), c.wantErr) {
				t.Errorf("%s: log %v", c.name, *logs)
			}
		}
		if _, body := getRec(t, app, "/r?"+geo); body != legacyBody {
			t.Errorf("body shadow setelah error berbeda dari legacy")
		}
	})

	t.Run("acmfr = acmfr.Rank langsung", func(t *testing.T) {
		setRanker(t, rankerACMFR, false)
		*logs = nil
		code, body := getRec(t, app, "/r?"+geo)
		if code != 200 {
			t.Fatalf("%d %s", code, body)
		}
		in, err := services.BuildACMFRInput(db, services.ACMFRQuery{City: "Bandung", Lat: fp(-6.8735), Lon: fp(107.5775)}, now)
		if err != nil {
			t.Fatal(err)
		}
		opts := acmfr.DefaultOptions()
		opts.K = acmfrDefaultK
		ranked, audit, _, err := acmfr.Rank(in.Ctx, in.Products, in.Sellers, in.Priors, acmfr.DefaultConfig(), opts)
		if err != nil {
			t.Fatal(err)
		}
		m := decodeJSON(t, body)
		items := m["products"].([]any)
		if len(items) != len(ranked) || len(ranked) != 3 {
			t.Fatalf("jumlah: respons %d, Rank %d", len(items), len(ranked))
		}
		for i, it := range items {
			p := it.(map[string]any)
			if uint(p["id"].(float64)) != acmfrProductID(ranked[i].ProductID) || p["acmfr"].(map[string]any)["s_final"] != ranked[i].SFinal {
				t.Errorf("#%d: respons id=%v s=%v, Rank %s s=%v", i, p["id"], p["acmfr"].(map[string]any)["s_final"], ranked[i].ProductID, ranked[i].SFinal)
			}
			// Harga respons (PriceProduct) = harga di jalur Rank: satu sumber, P_orig = rescue_price.
			pr := p["pricing"].(map[string]any)
			if pr["p_curr_raw"] != ranked[i].PCurr || pr["unit_price"] != ranked[i].UnitPrice || pr["s_urg"] != ranked[i].SUrg ||
				pr["tier"] != ranked[i].UrgencyLevel || pr["p_orig"] != p["rescue_price"] || pr["dynamic_active"] != true {
				t.Errorf("#%d pricing %v, Rank P_curr=%v unit=%v", i, pr, ranked[i].PCurr, ranked[i].UnitPrice)
			}
		}
		if m["ranker"] != "acmfr" || m["audit"].(map[string]any)["blocked_l1"] != float64(audit.BlockedL1) || audit.BlockedL1 != 1 {
			t.Errorf("top-level: %v / %+v", m, audit)
		}
		if len(*logs) != 1 || decodeJSON(t, (*logs)[0])["event"] != "acmfr_rank" {
			t.Errorf("log acmfr: %v", *logs)
		}
	})

	t.Run("pre-filter q, kota kosong/tak dikenal, kota profil", func(t *testing.T) {
		setRanker(t, rankerACMFR, false)
		m := decodeJSON(t, func() string { _, b := getRec(t, app, "/r?q=ROTI%20keju&"+geo); return b }())
		if items := m["products"].([]any); len(items) != 1 || uint(items[0].(map[string]any)["id"].(float64)) != p1.ID || m["mode"] != "query" {
			t.Errorf("q=roti keju: %v", m)
		}
		for _, url := range []string{"/r", "/r?city=Jakarta&lat=-6.2&lon=106.8"} {
			_, b := getRec(t, app, url)
			m := decodeJSON(t, b)
			if m["reason_code"] != "EMPTY_ELIGIBLE_SET" || m["total"] != 0.0 || m["user_status"] != "USER_COLD_START_BASE" {
				t.Errorf("%s: %s", url, b)
			}
			if bc, ok := m["block_codes"].(map[string]any); !ok || bc["CITY_MISMATCH"] == nil {
				t.Errorf("%s: block_codes: %s", url, b)
			}
		}
		_, b := getRec(t, recApp(cust.ID), "/r") // kota dari customer_profiles, tanpa GPS
		if m := decodeJSON(t, b); m["total"] != 3.0 || m["reason_code"] != nil {
			t.Errorf("kota profil: %s", b)
		}
		// Pembeli onboarding tanpa riwayat + hasil kosong: status tetap terhitung (bukan 500), w_pref = 0.15 di log.
		if err := db.Model(cp).Select("food_interests").Updates(models.CustomerProfile{FoodInterests: []string{"Vegan"}}).Error; err != nil {
			t.Fatal(err)
		}
		*logs = nil
		code, b := getRec(t, recApp(cust.ID), "/r?city=Jakarta")
		if m := decodeJSON(t, b); code != 200 || m["reason_code"] != "EMPTY_ELIGIBLE_SET" || m["user_status"] != "USER_COLD_START_ONBOARDING" {
			t.Errorf("onboarding kosong: %d %s", code, b)
		}
		_, b = getRec(t, recApp(cust.ID), "/r")
		if len(*logs) != 2 || strings.Contains((*logs)[1], "Vegan") || !strings.Contains((*logs)[1], `"w_pref":0.15`) {
			t.Errorf("log onboarding: %v", *logs)
		}
	})

	t.Run("override & product_id", func(t *testing.T) {
		setRanker(t, rankerLegacy, true)
		if _, b := getRec(t, app, "/r?ranker=acmfr&"+geo); decodeJSON(t, b)["ranker"] != "acmfr" {
			t.Errorf("override on: %s", b)
		}
		setRanker(t, rankerLegacy, false)
		if _, b := getRec(t, app, "/r?ranker=acmfr&"+geo); b != legacyBody {
			t.Errorf("override off harus legacy: %s", b)
		}
		setRanker(t, rankerACMFR, false)
		_, b := getRec(t, app, fmt.Sprintf("/r?product_id=%d&%s", p1.ID, geo))
		if m := decodeJSON(t, b); m["mode"] != "similar_product" || m["ranker"] != nil {
			t.Errorf("product_id harus legacy: %s", b)
		}
	})
}
