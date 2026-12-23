package services

import (
	"slices"
	"testing"
	"time"

	"github.com/saveplate/backend/models"
	"github.com/saveplate/backend/services/acmfr"
)

func adPtr[T any](v T) *T { return &v }

func TestKeywordSafetyLevel(t *testing.T) {
	A, W, G := models.KeywordAman, models.KeywordWarning, models.KeywordGawat
	// want[gawat][uniq-1] untuk WARNING < 3 dan WARNING >= 3.
	wantNoWarn := [4][2]string{{A, A}, {W, W}, {W, W}, {W, G}}
	wantWarn := [4][2]string{{W, W}, {W, W}, {W, W}, {W, G}}
	for gawat := 0; gawat <= 3; gawat++ {
		for uniq := 1; uniq <= 2; uniq++ {
			for _, warn := range []int{0, 2, 3} {
				want := wantNoWarn[gawat][uniq-1]
				if warn >= 3 {
					want = wantWarn[gawat][uniq-1]
				}
				if got := KeywordSafetyLevel(0, warn, gawat, uniq); got != want {
					t.Errorf("gawat=%d uniq=%d warn=%d: got %s want %s", gawat, uniq, warn, got, want)
				}
			}
		}
	}
	if got := KeywordSafetyLevel(50, 0, 0, 0); got != A {
		t.Errorf("AMAN saja: got %s", got)
	}
}

// Menambah keyword GAWAT (atau WARNING, atau customer GAWAT) tidak pernah menurunkan level.
func TestKeywordSafetyLevelMonotone(t *testing.T) {
	rank := map[string]int{models.KeywordAman: 0, models.KeywordWarning: 1, models.KeywordGawat: 2}
	for warn := 0; warn <= 5; warn++ {
		for gawat := 0; gawat <= 6; gawat++ {
			for uniq := 0; uniq <= gawat; uniq++ {
				lv := rank[KeywordSafetyLevel(0, warn, gawat, uniq)]
				next := []int{
					rank[KeywordSafetyLevel(0, warn, gawat+1, uniq)],   // GAWAT dari customer lama
					rank[KeywordSafetyLevel(0, warn, gawat+1, uniq+1)], // GAWAT dari customer baru
					rank[KeywordSafetyLevel(0, warn+1, gawat, uniq)],
				}
				for i, n := range next {
					if n < lv {
						t.Errorf("warn=%d gawat=%d uniq=%d: langkah %d menurunkan level %d -> %d", warn, gawat, uniq, i, lv, n)
					}
				}
			}
		}
	}
}

func TestACMFRSafety(t *testing.T) {
	cases := []struct {
		k    acmfrKeywords
		want string
	}{
		{acmfrKeywords{}, "AMAN"},
		{acmfrKeywords{Warning: 3}, "WASPADA"},
		{acmfrKeywords{Gawat: 1, GawatCustomers: 1}, "WASPADA"},
		{acmfrKeywords{Gawat: 3, GawatCustomers: 2}, "GAWAT"},
	}
	for _, c := range cases {
		if got := acmfrSafety(c.k); got != c.want {
			t.Errorf("%+v: got %s want %s", c.k, got, c.want)
		}
	}
}

func okRow() acmfrProductRow {
	return acmfrProductRow{
		ID: 9, UmkmID: 3, Category: "Bakery", Status: models.ProductStatusAktif, Stock: 4, InitialStock: 10,
		RescuePrice: 20000, MinPrice: 8000, DynamicPricing: true, Tags: []string{"Halal", "Vegan"},
		ProfileStatus: models.VerificationApproved, UserStatus: models.StatusActive,
		City: "Bandung", Latitude: adPtr(-6.87), Longitude: adPtr(107.57),
	}
}

func TestACMFRIsActive(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*acmfrProductRow)
		want bool
	}{
		{"lengkap", func(*acmfrProductRow) {}, true},
		{"status Habis", func(r *acmfrProductRow) { r.Status = models.ProductStatusHabis }, false},
		{"profil PENDING", func(r *acmfrProductRow) { r.ProfileStatus = models.VerificationPending }, false},
		{"tanpa profil", func(r *acmfrProductRow) { r.ProfileStatus, r.City, r.Latitude, r.Longitude = "", "", nil, nil }, false},
		{"user SUSPENDED", func(r *acmfrProductRow) { r.UserStatus = models.StatusSuspended }, false},
		{"tanpa kota", func(r *acmfrProductRow) { r.City = "" }, false},
		{"tanpa koordinat", func(r *acmfrProductRow) { r.Latitude, r.Longitude = nil, nil }, false},
	}
	for _, c := range cases {
		r := okRow()
		c.mod(&r)
		if got := acmfrIsActive(r); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

func TestACMFRProduct(t *testing.T) {
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	pick, exp := now.Add(3*time.Hour), now.Add(5*time.Hour)

	cases := []struct {
		name      string
		mod       func(*acmfrProductRow)
		ok        bool
		deadline  float64
		pMin      float64
		pMinFixed bool
	}{
		{"pickup_deadline dipakai", func(r *acmfrProductRow) { r.PickupDeadline, r.ExpiresAt = &pick, &exp }, true, 3, 8000, false},
		{"fallback expires_at", func(r *acmfrProductRow) { r.ExpiresAt = &exp }, true, 5, 8000, false},
		{"tanpa tenggat", func(*acmfrProductRow) {}, false, 0, 0, false},
		{"P_min 0", func(r *acmfrProductRow) { r.ExpiresAt, r.MinPrice = &exp, 0 }, true, 5, 20000, true},
		{"P_min negatif", func(r *acmfrProductRow) { r.ExpiresAt, r.MinPrice = &exp, -1 }, true, 5, 20000, true},
		{"P_min > rescue_price", func(r *acmfrProductRow) { r.ExpiresAt, r.MinPrice = &exp, 25000 }, true, 5, 20000, true},
		{"P_min = rescue_price sah", func(r *acmfrProductRow) { r.ExpiresAt, r.MinPrice = &exp, 20000 }, true, 5, 20000, false},
		{"dinamis dimatikan produk", func(r *acmfrProductRow) { r.ExpiresAt, r.DynamicPricing = &exp, false }, true, 5, 20000, false},
	}
	for _, c := range cases {
		r := okRow()
		c.mod(&r)
		p, fixed, ok := acmfrProduct(r, acmfrRating{Avg: 4.5, N: 2}, now)
		if ok != c.ok {
			t.Fatalf("%s: ok=%v want %v", c.name, ok, c.ok)
		}
		if !ok {
			continue
		}
		if p.TDeadline != c.deadline || p.PMin != c.pMin || fixed != c.pMinFixed {
			t.Errorf("%s: deadline=%v pMin=%v fixed=%v, want %v %v %v", c.name, p.TDeadline, p.PMin, fixed, c.deadline, c.pMin, c.pMinFixed)
		}
	}

	r := okRow()
	r.ExpiresAt = &exp
	p, _, _ := acmfrProduct(r, acmfrRating{Avg: 4.5, N: 2}, now)
	want := acmfr.Product{
		ProductID: "0000000009", SellerID: "0000000003", Category: "Bakery & Pastry", IsActive: 1,
		Q: 4, Q0: 10, TDeadline: 5, RBarI: 4.5, VI: 2, POrig: 20000, PMin: 8000, // POrig = RescuePrice
		FeatVec: []float64{0, 0, 0, 1, 0, 1, 0, 0, 0, 1, 0},
	}
	if p.ProductID != want.ProductID || p.SellerID != want.SellerID || p.Category != want.Category ||
		p.IsActive != 1 || p.Q != 4 || p.Q0 != 10 || p.RBarI != 4.5 || p.VI != 2 || !slices.Equal(p.FeatVec, want.FeatVec) ||
		p.POrig != want.POrig || p.PMin != want.PMin || p.TDeadline != want.TDeadline {
		t.Errorf("got %+v\nwant %+v", p, want)
	}
	r.Status = models.ProductStatusKedaluwarsa
	if p, _, _ := acmfrProduct(r, acmfrRating{}, now); p.IsActive != 0 {
		t.Errorf("produk Kedaluwarsa harus is_active=0")
	}
}

func TestACMFRIDOrder(t *testing.T) {
	if !(acmfrID(9) < acmfrID(10)) || acmfrID(42) != "0000000042" {
		t.Errorf("acmfrID harus zero-padded: %s %s %s", acmfrID(9), acmfrID(10), acmfrID(42))
	}
}

func TestACMFRFeatVec(t *testing.T) {
	cases := []struct {
		cat  string
		tags []string
		want []float64
	}{
		{"Nasi", nil, []float64{1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}},
		{"Makanan Sehat", []string{"Organik"}, []float64{0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 1}},
		{"Cafe", []string{"Halal", "Vegetarian", "Gluten Free", "Pedas", "Vegan", "Organik"}, []float64{0, 0, 1, 0, 0, 1, 1, 1, 1, 1, 1}},
		{"Dessert", []string{"tidak dikenal"}, []float64{0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0}},
		{"kategori aneh", nil, []float64{1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}},
	}
	for _, c := range cases {
		if got := acmfrFeatVec(c.cat, c.tags); !slices.Equal(got, c.want) {
			t.Errorf("%s %v: got %v want %v", c.cat, c.tags, got, c.want)
		}
	}
}

// §6 butir 3: setiap hasil ClusterOf harus punya H_c (Rank error kalau tidak) dan slot one-hot.
func TestClusterOfCoveredByHCat(t *testing.T) {
	raws := append(slices.Clone(models.CanonicalCategories),
		"Nasi", "Resto", "Catering", "Makanan Berat", "Mixed / Campuran", "Vegan", "Minuman", "Drinks",
		"Cafe", "Bakery", "Bakeri & Roti", "Bakery & Pastry", "Kue & Pastry", "Snack", "Snacks", "Dessert",
		"", "tidak dikenal")
	for _, raw := range raws {
		cl := models.ClusterOf(raw)
		if _, ok := acmfrHCat[cl]; !ok {
			t.Errorf("ClusterOf(%q)=%q tidak ada di H_cat", raw, cl)
		}
		if !slices.Contains(acmfrClusters, cl) {
			t.Errorf("ClusterOf(%q)=%q tidak ada di acmfrClusters", raw, cl)
		}
	}
	if len(acmfrHCat) != len(acmfrClusters) {
		t.Errorf("H_cat (%d) dan acmfrClusters (%d) tidak sejajar", len(acmfrHCat), len(acmfrClusters))
	}
}

func TestACMFRMuGlobal(t *testing.T) {
	if mu, src := acmfrMuGlobal(0, 0); mu != 4.0 || src != MuGlobalFromDefault {
		t.Errorf("0 review: got %v %s", mu, src)
	}
	if mu, src := acmfrMuGlobal(1, 3.1); mu != 3.1 || src != MuGlobalFromDB {
		t.Errorf("1 review: got %v %s", mu, src)
	}
}

func TestACMFRQBarCat(t *testing.T) {
	got := acmfrQBarCat(map[string][2]int{"Bakery": {10, 1}, "Kue & Pastri": {20, 2}, "Nasi": {7, 1}})
	want := map[string]float64{
		"Bakery & Pastry": 10, "Main Course / Staples": 7,
		"Healthy Food & Salad": 1, "Beverage": 1, "Dessert & Snack": 1,
	}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: got %v want %v", k, got[k], v)
		}
	}
}

// Seed murni: penjual 3 sehat, penjual 4 GAWAT, penjual 5 tanpa koordinat.
func pureData(now time.Time) acmfrData {
	exp := now.Add(6 * time.Hour)
	r3 := okRow()
	r3.ID, r3.ExpiresAt = 1, &exp
	r3b := okRow()
	r3b.ID, r3b.Category, r3b.ExpiresAt = 2, "Nasi", &exp
	r4 := okRow()
	r4.ID, r4.UmkmID, r4.ExpiresAt = 3, 4, &exp
	r5 := okRow()
	r5.ID, r5.UmkmID, r5.ExpiresAt, r5.Latitude, r5.Longitude = 4, 5, &exp, nil, nil
	noDL := okRow()
	noDL.ID = 5
	return acmfrData{
		Products:       []acmfrProductRow{r3, r3b, r4, r5, noDL},
		ProductRating:  map[uint]acmfrRating{},
		SellerRating:   map[uint]acmfrRating{3: {4.5, 4}, 4: {4.9, 9}},
		SellerOrders:   map[uint]acmfrOrders{3: {5, 4}},
		SellerKeywords: map[uint]acmfrKeywords{4: {Gawat: 3, GawatCustomers: 2}},
		StockByCat:     map[string][2]int{},
	}
}

func TestBuildACMFRInput(t *testing.T) {
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	d := pureData(now)

	if _, err := buildACMFRInput(d, ACMFRQuery{City: "Bandung", Lat: adPtr(-6.87)}, nil, now); err == nil {
		t.Errorf("lat tanpa lon harus error")
	}

	in, err := buildACMFRInput(d, ACMFRQuery{City: " kota bandung ", Lat: adPtr(-6.8735), Lon: adPtr(107.5775)}, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	if in.Ctx.CityU != "Bandung" || in.Ctx.UserID != "guest" || len(in.Ctx.History) != 0 || in.Ctx.PInitU != nil {
		t.Errorf("ctx: %+v", in.Ctx)
	}
	// Penjual 5 (produk 4) lolos status tapi tanpa koordinat -> dihitung di meta.
	if len(in.Products) != 4 || in.Meta.Excluded[ExcludedNoDeadline] != 1 || in.Meta.BlockedNoSellerLocation != 1 {
		t.Errorf("produk=%d meta=%+v", len(in.Products), in.Meta)
	}
	if in.Priors.MuEPP != 0.88 || in.Priors.MuGlobal != 4.0 || in.Meta.MuGlobalSource != MuGlobalFromDefault {
		t.Errorf("priors %+v meta %+v", in.Priors, in.Meta)
	}
	s3, s4 := in.Sellers["0000000003"], in.Sellers["0000000004"]
	if s3.SafetyS != "AMAN" || s3.VS != 4 || s3.RBarS != 4.5 || s3.OS != 5 || s3.OPosS != 4 || s4.SafetyS != "GAWAT" {
		t.Errorf("sellers: %+v %+v", s3, s4)
	}

	ranked, audit, status, err := acmfr.Rank(in.Ctx, in.Products, in.Sellers, in.Priors, acmfr.DefaultConfig(), acmfr.DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	got := []string{}
	for _, r := range ranked {
		got = append(got, r.ProductID)
		if slices.Contains(r.StatusFlags, "COARSE_LOCATION") {
			t.Errorf("%s: COARSE_LOCATION tidak boleh muncul untuk pembeli ber-GPS", r.ProductID)
		}
	}
	// GAWAT (produk 3) & tanpa koordinat (produk 4) ter-veto L1.
	if !slices.Equal(slices.Sorted(slices.Values(got)), []string{"0000000001", "0000000002"}) || audit.BlockedL1 != 2 {
		t.Errorf("ranked=%v audit=%+v status=%s", got, audit, status)
	}

	// Kota kosong -> EMPTY_ELIGIBLE_SET, tidak dilonggarkan.
	in, _ = buildACMFRInput(d, ACMFRQuery{}, nil, now)
	if _, _, status, _ := acmfr.Rank(in.Ctx, in.Products, in.Sellers, in.Priors, acmfr.DefaultConfig(), acmfr.DefaultOptions()); status != "EMPTY_ELIGIBLE_SET" {
		t.Errorf("kota kosong: status=%s", status)
	}

	// Pre-filter kategori K6 (alias "Bakery & Pastry" = "Bakery & Roti") + riwayat.
	cid := uint(77)
	hist := []PurchaseEvent{{OrderID: 1, TE: now.Add(-48 * time.Hour), Product: models.Product{Category: "Nasi", Tags: []string{"Pedas"}}}}
	in, _ = buildACMFRInput(d, ACMFRQuery{City: "Bandung", CustomerID: &cid, Category: "bakery & pastry"}, hist, now)
	if len(in.Products) != 3 || in.Meta.Excluded[ExcludedCategoryFilter] != 1 {
		t.Errorf("pre-filter: produk=%d meta=%+v", len(in.Products), in.Meta)
	}
	if in.Ctx.UserID != "0000000077" || len(in.Ctx.History) != 1 || in.Ctx.History[0].TE != -2 ||
		!slices.Equal(in.Ctx.History[0].FeatVec, []float64{1, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0}) {
		t.Errorf("history: %+v", in.Ctx)
	}
}

func TestBuildACMFRInputQueryFilter(t *testing.T) {
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	exp := now.Add(6 * time.Hour)
	row := func(id uint, name, cat, desc string) acmfrProductRow {
		r := okRow()
		r.ID, r.Name, r.Category, r.Description, r.ExpiresAt = id, name, cat, desc, &exp
		return r
	}
	d := pureData(now)
	d.Products = []acmfrProductRow{
		row(1, "Roti Coklat Keju", "Bakery", ""),
		row(2, "Nasi Goreng", "Nasi", "pakai KEJU parut"),
		row(3, "Brownies", "Kue & Pastri", "coklat pekat"),
	}
	cases := []struct {
		q    string
		want []string
	}{
		{"", []string{"0000000001", "0000000002", "0000000003"}},
		{"  KEJU ", []string{"0000000001", "0000000002"}},         // huruf kecil, description ikut
		{"coklat keju", []string{"0000000001"}},                   // AND
		{"bakery", []string{"0000000001"}},                        // category ikut
		{"cok", []string{"0000000001", "0000000003"}},             // substring
		{"a", []string{"0000000001", "0000000002", "0000000003"}}, // token < 2 karakter diabaikan
		{"pizza", nil},
	}
	for _, c := range cases {
		in, err := buildACMFRInput(d, ACMFRQuery{City: "Bandung", Query: c.q}, nil, now)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, p := range in.Products {
			got = append(got, p.ProductID)
		}
		if !slices.Equal(got, c.want) || in.Meta.Excluded[ExcludedQueryFilter] != 3-len(c.want) {
			t.Errorf("q=%q: got %v excluded=%v, want %v", c.q, got, in.Meta.Excluded, c.want)
		}
	}
}

func TestNormalizeFoodInterests(t *testing.T) {
	got, err := NormalizeFoodInterests([]string{" pedas ", "bakery  &  pastry", "Halal", "PEDAS", "Main Course / Staples"})
	if err != nil {
		t.Fatal(err)
	}
	// Kanonik, tanpa duplikat, urutan dimensi x_i (klaster dulu, lalu tag).
	if want := []string{"Main Course / Staples", "Bakery & Pastry", "Halal", "Pedas"}; !slices.Equal(got, want) {
		t.Errorf("got %v want %v", got, want)
	}
	if got, err := NormalizeFoodInterests([]string{}); err != nil || got == nil || len(got) != 0 {
		t.Errorf("kosong (lewati) harus [] non-nil: %v %v", got, err)
	}
	for _, bad := range [][]string{{"Sushi"}, {"Halal", ""}, {"Makanan Sehat"}} { // kategori form bukan atribut x_i
		if _, err := NormalizeFoodInterests(bad); err == nil {
			t.Errorf("%q harus ditolak", bad)
		}
	}
	if len(acmfrAttrs()) != len(acmfrFeatVec("", nil)) {
		t.Errorf("acmfrAttrs dan acmfrFeatVec beda dimensi")
	}
}

// Cabang onboarding Pers. (11)/(13) dan Table II lewat adapter: p_init -> USER_COLD_START_ONBOARDING, w_pref = 0.15.
func TestBuildACMFRInputOnboarding(t *testing.T) {
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	d := pureData(now)
	cfg := acmfr.DefaultConfig()
	cid := uint(77)
	gps := ACMFRQuery{City: "Bandung", Lat: adPtr(-6.8735), Lon: adPtr(107.5775), CustomerID: &cid}
	dim := len(acmfrAttrs())

	profile := func(q ACMFRQuery, hist []PurchaseEvent) (ACMFRInput, acmfr.UserProfile) {
		t.Helper()
		in, err := buildACMFRInput(d, q, hist, now)
		if err != nil {
			t.Fatal(err)
		}
		up, err := acmfr.BuildUserProfile(in.Ctx, dim, cfg, nil)
		if err != nil {
			t.Fatal(err)
		}
		return in, up
	}

	// Tanpa p_init (belum menjawab = nil, dilewati = []): USER_COLD_START_BASE, w_pref = 0.
	for _, fi := range [][]string{nil, {}} {
		q := gps
		q.FoodInterests = fi
		in, up := profile(q, nil)
		if in.Ctx.PInitU != nil || up.Status != "USER_COLD_START_BASE" || up.WPref != 0 {
			t.Errorf("tanpa onboarding %v: p_init=%v status=%s w_pref=%v", fi, in.Ctx.PInitU, up.Status, up.WPref)
		}
	}

	// Dengan p_init, n_u = 0: vektor biner D=11, status onboarding, w_pref = w_init onboarding = 0.15.
	q := gps
	q.FoodInterests = []string{"Main Course / Staples", "Pedas"}
	in, up := profile(q, nil)
	if want := []float64{1, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0}; !slices.Equal(in.Ctx.PInitU, want) {
		t.Errorf("p_init = %v want %v", in.Ctx.PInitU, want)
	}
	if up.Status != "USER_COLD_START_ONBOARDING" || up.WPref != 0.15 || cfg.WInitOnboard != 0.15 {
		t.Errorf("onboarding: status=%s w_pref=%v", up.Status, up.WPref)
	}
	ranked, _, status, err := acmfr.Rank(in.Ctx, in.Products, in.Sellers, in.Priors, cfg, acmfr.DefaultOptions())
	if err != nil || status != "USER_COLD_START_ONBOARDING" || len(ranked) == 0 {
		t.Fatalf("rank: status=%s n=%d err=%v", status, len(ranked), err)
	}
	for _, r := range ranked { // Pers. (13): S_final = 0.85·S_base + 0.15·S_pref
		if diff := r.SFinal - (0.85*r.SBase + 0.15*r.SPref); diff > 1e-12 || diff < -1e-12 {
			t.Errorf("%s: S_final=%v S_base=%v S_pref=%v", r.ProductID, r.SFinal, r.SBase, r.SPref)
		}
		if r.ProductID == "0000000002" && r.SPref <= 0 { // produk 2 = Nasi (Main Course), cocok dengan minat
			t.Errorf("produk Main Course harus S_pref > 0, got %v", r.SPref)
		}
	}

	// n_u = 1 < κ dengan p_init: USER_WARM_UP, w_pref = 0.15 + (0.50-0.15)·α, α = 1/(1+5).
	hist := []PurchaseEvent{{OrderID: 1, TE: now.Add(-48 * time.Hour), Product: models.Product{Category: "Bakery", Tags: []string{"Halal"}}}}
	_, up = profile(q, hist)
	if want := 0.15 + 0.35*(1.0/6.0); up.Status != "USER_WARM_UP" || up.WPref-want > 1e-12 || want-up.WPref > 1e-12 {
		t.Errorf("warm-up: status=%s w_pref=%v want %v", up.Status, up.WPref, want)
	}
	q.FoodInterests = nil
	_, up = profile(q, hist)
	if want := 0.50 * (1.0 / 6.0); up.Status != "USER_WARM_UP" || up.WPref-want > 1e-12 || want-up.WPref > 1e-12 {
		t.Errorf("warm-up tanpa onboarding: w_pref=%v want %v", up.WPref, want)
	}
}

func TestFTIBlockedFilter(t *testing.T) {
	for status, want := range map[string]bool{
		"Tidak Disarankan Dijual": true, "Tidak Layak Konsumsi": true,
		"": false, "Fresh": false, "Layak Dijual": false, "Segera Dijual": false,
		" Tidak Layak Konsumsi": false, // perbandingan persis, sama dengan checkout lama
	} {
		if got := IsFTIBlocked(status); got != want {
			t.Errorf("IsFTIBlocked(%q) = %v", status, got)
		}
	}

	ps := []models.Product{{ID: 1, FoodTrustStatus: "Tidak Disarankan Dijual"}, {ID: 2}, {ID: 3, FoodTrustStatus: "Fresh"}, {ID: 4, FoodTrustStatus: "Tidak Layak Konsumsi"}}
	ids := func(in []models.Product) (out []uint) {
		for _, p := range in {
			out = append(out, p.ID)
		}
		return
	}
	if got := ids(ExcludeFTIBlocked(ps, 0)); !slices.Equal(got, []uint{2, 3}) {
		t.Errorf("ExcludeFTIBlocked: %v", got)
	}
	if got := ids(ExcludeFTIBlocked(ps, 4)); !slices.Equal(got, []uint{2, 3, 4}) {
		t.Errorf("ExcludeFTIBlocked keepID: %v", got)
	}

	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	d := pureData(now)
	d.Products[0].FoodTrustStatus = "Tidak Disarankan Dijual"
	d.Products[1].FoodTrustStatus = "Tidak Layak Konsumsi"
	d.Products[2].FoodTrustStatus = "Fresh" // d.Products[3] tanpa label
	in, err := buildACMFRInput(d, ACMFRQuery{City: "Bandung"}, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range in.Products {
		got = append(got, p.ProductID)
	}
	if !slices.Equal(got, []string{acmfrID(3), acmfrID(4)}) || in.Meta.Excluded[ExcludedFTIBlocked] != 2 {
		t.Errorf("adapter: %v excluded=%v", got, in.Meta.Excluded)
	}
}
