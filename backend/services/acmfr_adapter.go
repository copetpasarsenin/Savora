package services

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/saveplate/backend/models"
	"github.com/saveplate/backend/services/acmfr"
	"gorm.io/gorm"
)

// Adapter DB Savora -> input acmfr.Rank (F4, USULAN_INTEGRASI_ACMFR §1–§3, §6).
// Konvensi ID: products.umkm_id = reviews.target_id = umkm_profiles.user_id = users.id.

const (
	acmfrMuEPP            = 0.88 // K5, sesuai naskah
	acmfrMuGlobalDefault  = 4.0  // hanya bila DB belum punya review sama sekali (jurnal & referensi Python tidak mengatur n = 0)
	acmfrQBarEmpty        = 1.0  // klaster tanpa stok > 0: q = 0 -> U_stock = 0 untuk q̄ > 0 berapa pun
	acmfrSafetyWindowDays = 30

	MuGlobalFromDB      = "db"
	MuGlobalFromDefault = "default"

	ExcludedNoDeadline     = "NO_DEADLINE"     // tanpa pickup_deadline maupun expires_at
	ExcludedCategoryFilter = "CATEGORY_FILTER" // pre-filter kategori K6
	ExcludedQueryFilter    = "QUERY_FILTER"    // pre-filter q K6
	ExcludedFTIBlocked     = "FTI_BLOCKED"     // label Food Trust Index, sama dengan checkout
)

// acmfrClusters: urutan tetap = CLUSTERS di experiments/src/config.py (indeks one-hot x_i).
var acmfrClusters = []string{
	"Main Course / Staples",
	"Healthy Food & Salad",
	"Beverage",
	"Bakery & Pastry",
	"Dessert & Snack",
}

// acmfrHCat = HORIZON_YELP (jam). acmfr.DefaultConfig tidak memuat tabel ini, jadi disimpan di sini.
var acmfrHCat = map[string]float64{
	"Main Course / Staples": 4.0,
	"Healthy Food & Salad":  6.0,
	"Beverage":              6.0,
	"Bakery & Pastry":       10.0,
	"Dessert & Snack":       12.0,
}

// ACMFRQuery = sisi pembeli. City kosong dibiarkan: Rank mengembalikan EMPTY_ELIGIBLE_SET (K2).
// Lat/Lon keduanya atau tidak sama sekali. CustomerID nil = guest (tanpa riwayat).
type ACMFRQuery struct {
	City       string
	Lat, Lon   *float64
	CustomerID *uint
	Category   string // pre-filter K6, "" = semua
	Query      string // pre-filter K6: setiap token (huruf kecil, >=2 karakter) harus ada di name+category+description
	// Onboarding p_u^init (nama atribut x_i). BuildACMFRInput mengisinya dari customer_profiles bila
	// CustomerID ada; kosong = tanpa onboarding (Table II: USER_COLD_START_BASE).
	FoodInterests []string `json:"-"` // dari DB, bukan parameter query; tidak masuk log/hash
}

// ACMFRMeta mencatat koreksi/penyaringan adapter (bukan bagian algoritma).
type ACMFRMeta struct {
	Excluded        map[string]int `json:"excluded"` // alasan -> jumlah produk yang tidak dikirim ke Rank
	MuGlobalSource  string         `json:"mu_global_source"`
	MuGlobalReviews int            `json:"mu_global_reviews"`
	PMinFixed       int            `json:"p_min_fixed"` // min_price <= 0 atau > rescue_price -> P_min = P_orig
	// Produk yang lolos status listing/profil/user tetapi is_active=0 karena lokasi UMKM belum lengkap.
	BlockedNoSellerLocation int `json:"blocked_no_seller_location"`
}

// ACMFRInput = argumen acmfr.Rank (Config/Options dipilih pemanggil).
type ACMFRInput struct {
	Ctx      acmfr.QueryContext
	Products []acmfr.Product
	Sellers  map[string]acmfr.Seller
	Priors   acmfr.Priors
	Meta     ACMFRMeta
}

// BuildACMFRInput membaca DB (read-only, satu query per jenis agregat) dan membangun input Rank.
func BuildACMFRInput(db *gorm.DB, q ACMFRQuery, now time.Time) (ACMFRInput, error) {
	d, err := loadACMFRData(db, now.AddDate(0, 0, -acmfrSafetyWindowDays))
	if err != nil {
		return ACMFRInput{}, err
	}
	var hist []PurchaseEvent
	if q.CustomerID != nil {
		if hist, err = LoadPurchaseHistory(db, *q.CustomerID); err != nil {
			return ACMFRInput{}, err
		}
		if q.FoodInterests, err = loadFoodInterests(db, *q.CustomerID); err != nil {
			return ACMFRInput{}, err
		}
	}
	return buildACMFRInput(d, q, hist, now)
}

func loadFoodInterests(db *gorm.DB, customerID uint) ([]string, error) {
	var cp models.CustomerProfile
	if err := db.Select("food_interests").Where("user_id = ?", customerID).Limit(1).Find(&cp).Error; err != nil {
		return nil, fmt.Errorf("acmfr adapter: food_interests: %w", err)
	}
	return cp.FoodInterests, nil
}

// ---- baris mentah DB ----

type acmfrProductRow struct {
	ID              uint
	UmkmID          uint
	Name            string
	Description     string
	Category        string
	Status          string
	FoodTrustStatus string
	Stock           int
	InitialStock    int
	PickupDeadline  *time.Time
	ExpiresAt       *time.Time
	RescuePrice     float64 // = P_orig (bukan original_price, lihat acmfrPricing)
	MinPrice        float64
	DynamicPricing  bool     `gorm:"column:dynamic_pricing_enabled"`
	Tags            []string `gorm:"serializer:json"`
	ProfileStatus   string   // '' = tanpa profil UMKM
	UserStatus      string
	City            string
	Latitude        *float64
	Longitude       *float64
}

type acmfrRating struct {
	Avg float64
	N   int
}

type acmfrOrders struct{ OS, OPos int }

type acmfrKeywords struct{ Aman, Warning, Gawat, GawatCustomers int }

type acmfrData struct {
	Products       []acmfrProductRow
	ProductRating  map[uint]acmfrRating   // products.id
	SellerRating   map[uint]acmfrRating   // users.id
	SellerOrders   map[uint]acmfrOrders   // users.id
	SellerKeywords map[uint]acmfrKeywords // users.id, jendela 30 hari
	ReviewCount    int
	ReviewAvg      float64
	StockByCat     map[string][2]int // kategori mentah -> {SUM(stock), COUNT} untuk stock > 0
}

func loadACMFRData(db *gorm.DB, safetySince time.Time) (acmfrData, error) {
	d := acmfrData{
		ProductRating:  map[uint]acmfrRating{},
		SellerRating:   map[uint]acmfrRating{},
		SellerOrders:   map[uint]acmfrOrders{},
		SellerKeywords: map[uint]acmfrKeywords{},
	}
	// shortcut: seluruh tabel products dibaca tiap query (status non-Aktif ikut, jadi is_active=0);
	// batasi ke status Aktif bila katalog sudah ribuan baris.
	if err := db.Raw(`
		SELECT p.id, p.umkm_id, p.name, p.description, p.category, p.status, p.food_trust_status, p.stock, p.initial_stock,
		       p.pickup_deadline, p.expires_at, p.rescue_price, p.min_price, p.dynamic_pricing_enabled, p.tags,
		       COALESCE(up.verification_status, '') AS profile_status,
		       COALESCE(u.status, '') AS user_status,
		       COALESCE(up.city, '') AS city, up.latitude, up.longitude
		FROM products p
		LEFT JOIN umkm_profiles up ON up.user_id = p.umkm_id
		LEFT JOIN users u ON u.id = p.umkm_id
		ORDER BY p.id`).Scan(&d.Products).Error; err != nil {
		return d, fmt.Errorf("acmfr adapter: products: %w", err)
	}

	type ratingRow struct {
		ID  uint
		Avg float64
		N   int
	}
	var rows []ratingRow
	if err := db.Raw(`SELECT target_id AS id, AVG(rating) AS avg, COUNT(*) AS n FROM reviews GROUP BY target_id`).
		Scan(&rows).Error; err != nil {
		return d, fmt.Errorf("acmfr adapter: seller rating: %w", err)
	}
	for _, r := range rows {
		d.SellerRating[r.ID] = acmfrRating{r.Avg, r.N}
	}
	rows = nil
	if err := db.Raw(`
		SELECT o.product_id AS id, AVG(r.rating) AS avg, COUNT(*) AS n
		FROM reviews r JOIN orders o ON o.id = r.order_id
		GROUP BY o.product_id`).Scan(&rows).Error; err != nil {
		return d, fmt.Errorf("acmfr adapter: product rating: %w", err)
	}
	for _, r := range rows {
		d.ProductRating[r.ID] = acmfrRating{r.Avg, r.N}
	}

	// K4: o_s = COMPLETED + HELP_REQUESTED; o⁺_s = COMPLETED tanpa help ticket & tanpa keyword GAWAT.
	var ords []struct {
		UmkmID   uint
		OS, OPos int
	}
	if err := db.Raw(`
		SELECT p.umkm_id, COUNT(*) AS os,
		       COUNT(*) FILTER (WHERE o.status = ?
		         AND NOT EXISTS (SELECT 1 FROM help_tickets h WHERE h.order_id = o.id)
		         AND NOT EXISTS (SELECT 1 FROM reviews r JOIN review_keywords rk ON rk.review_id = r.id
		                         WHERE r.order_id = o.id AND rk.level = ?)) AS o_pos
		FROM orders o JOIN products p ON p.id = o.product_id
		WHERE o.status IN (?, ?)
		GROUP BY p.umkm_id`,
		models.OrderCompleted, models.KeywordGawat, models.OrderCompleted, models.OrderHelpRequested).
		Scan(&ords).Error; err != nil {
		return d, fmt.Errorf("acmfr adapter: orders: %w", err)
	}
	for _, o := range ords {
		d.SellerOrders[o.UmkmID] = acmfrOrders{o.OS, o.OPos}
	}

	// Hitungan sama dengan updateKeywordScores: keyword per level + customer unik, review 30 hari.
	var kws []struct {
		TargetID     uint
		Level        string
		N, Customers int
	}
	if err := db.Raw(`
		SELECT r.target_id, rk.level, COUNT(*) AS n, COUNT(DISTINCT r.reviewer_id) AS customers
		FROM review_keywords rk JOIN reviews r ON r.id = rk.review_id
		WHERE r.created_at > ?
		GROUP BY r.target_id, rk.level`, safetySince).Scan(&kws).Error; err != nil {
		return d, fmt.Errorf("acmfr adapter: keywords: %w", err)
	}
	for _, k := range kws {
		c := d.SellerKeywords[k.TargetID]
		switch k.Level {
		case models.KeywordAman:
			c.Aman = k.N
		case models.KeywordWarning:
			c.Warning = k.N
		case models.KeywordGawat:
			c.Gawat, c.GawatCustomers = k.N, k.Customers
		}
		d.SellerKeywords[k.TargetID] = c
	}

	var all struct {
		N   int
		Avg float64
	}
	if err := db.Raw(`SELECT COUNT(*) AS n, COALESCE(AVG(rating), 0) AS avg FROM reviews`).Scan(&all).Error; err != nil {
		return d, fmt.Errorf("acmfr adapter: mu_global: %w", err)
	}
	d.ReviewCount, d.ReviewAvg = all.N, all.Avg

	var err error
	if d.StockByCat, err = loadStockByCat(db); err != nil {
		return d, fmt.Errorf("acmfr adapter: %w", err)
	}
	return d, nil
}

// ---- pemetaan murni (tanpa DB) ----

func acmfrID(id uint) string { return fmt.Sprintf("%010d", id) } // §2.6: urutan string = urutan angka

// acmfrFeatVec = x_i (D=11): one-hot acmfrClusters lalu tag dengan urutan models.AllowedProductTags.
func acmfrFeatVec(category string, tags []string) []float64 {
	v := make([]float64, len(acmfrClusters)+len(models.AllowedProductTags))
	cl := models.ClusterOf(category)
	for i, c := range acmfrClusters {
		if c == cl {
			v[i] = 1
		}
	}
	for _, t := range tags {
		for j, a := range models.AllowedProductTags {
			if strings.EqualFold(strings.TrimSpace(t), a) {
				v[len(acmfrClusters)+j] = 1
			}
		}
	}
	return v
}

// acmfrAttrs = nama dimensi x_i, urutan sama dengan acmfrFeatVec.
func acmfrAttrs() []string {
	return append(slices.Clone(acmfrClusters), models.AllowedProductTags...)
}

// NormalizeFoodInterests memvalidasi pilihan onboarding: tiap nilai harus nama klaster atau tag
// (case-insensitive, spasi dirapatkan). Hasil kanonik, tanpa duplikat, urutan dimensi x_i, tidak pernah nil.
func NormalizeFoodInterests(raw []string) ([]string, error) {
	attrs := acmfrAttrs()
	picked := make([]bool, len(attrs))
	for _, r := range raw {
		key := strings.Join(strings.Fields(strings.ToLower(r)), " ")
		i := slices.IndexFunc(attrs, func(a string) bool { return strings.ToLower(a) == key })
		if i < 0 {
			return nil, fmt.Errorf("Minat tidak valid: %q. Pilih dari: %s", strings.TrimSpace(r), strings.Join(attrs, ", "))
		}
		picked[i] = true
	}
	out := []string{}
	for i, a := range attrs {
		if picked[i] {
			out = append(out, a)
		}
	}
	return out, nil
}

// acmfrInitVec = p_u^init di ruang x_i: 1 untuk atribut yang dipilih pembeli. Tanpa pilihan -> nil
// (cabang non-onboarding Pers. 11). Normalisasi p_init/‖p_init‖ dilakukan acmfr.BuildUserProfile.
func acmfrInitVec(interests []string) []float64 {
	if len(interests) == 0 {
		return nil
	}
	attrs := acmfrAttrs()
	v := make([]float64, len(attrs))
	for _, s := range interests {
		if i := slices.Index(attrs, s); i >= 0 {
			v[i] = 1
		}
	}
	return v
}

// acmfrSafety: safety_s segar (§6 butir 2) dengan aturan KeywordSafetyLevel; WARNING -> WASPADA.
func acmfrSafety(k acmfrKeywords) string {
	lvl := KeywordSafetyLevel(k.Aman, k.Warning, k.Gawat, k.GawatCustomers)
	if lvl == models.KeywordWarning {
		return "WASPADA"
	}
	return lvl
}

// acmfrIsActive: listing Aktif, profil APPROVED, user ACTIVE, dan profil lengkap city+lat+lon
// (jalur COARSE seller-tanpa-koordinat §2.5 tidak pernah dicapai).
func acmfrIsActive(r acmfrProductRow) bool {
	return acmfrListingActive(r) && acmfrHasSellerLocation(r)
}

func acmfrListingActive(r acmfrProductRow) bool {
	return r.Status == models.ProductStatusAktif &&
		r.ProfileStatus == models.VerificationApproved &&
		r.UserStatus == models.StatusActive
}

func acmfrHasSellerLocation(r acmfrProductRow) bool {
	return r.City != "" && r.Latitude != nil && r.Longitude != nil
}

// acmfrProduct memetakan satu baris produk. ok=false bila produk tidak punya tenggat sama sekali.
// Harga (P_orig = rescue_price, P_min efektif) dari acmfrPricing, sama dengan list & checkout.
func acmfrProduct(r acmfrProductRow, rating acmfrRating, now time.Time) (p acmfr.Product, pMinFixed, ok bool) {
	if r.PickupDeadline == nil && r.ExpiresAt == nil {
		return p, false, false
	}
	p, _ = acmfrPricing(pricingFields{
		Category: r.Category, Stock: r.Stock, InitialStock: r.InitialStock,
		PickupDeadline: r.PickupDeadline, Expires: r.ExpiresAt,
		RescuePrice: r.RescuePrice, MinPrice: r.MinPrice, Enabled: r.DynamicPricing,
	}, now)
	if acmfrIsActive(r) {
		p.IsActive = 1
	}
	p.ProductID, p.SellerID = acmfrID(r.ID), acmfrID(r.UmkmID)
	p.RBarI, p.VI = rating.Avg, rating.N
	p.FeatVec = acmfrFeatVec(r.Category, r.Tags)
	return p, !ValidMinPrice(r.MinPrice, r.RescuePrice), true
}

func acmfrSeller(r acmfrProductRow, rating acmfrRating, o acmfrOrders, k acmfrKeywords) acmfr.Seller {
	return acmfr.Seller{
		SellerID: acmfrID(r.UmkmID),
		CityS:    r.City,
		LatS:     r.Latitude,
		LonS:     r.Longitude,
		SafetyS:  acmfrSafety(k),
		RBarS:    rating.Avg,
		VS:       rating.N,
		OS:       o.OS,
		OPosS:    o.OPos,
	}
}

// acmfrMuGlobal = rerata seluruh review (jurnal: training-data mean rating; Python data_loader tanpa ambang).
func acmfrMuGlobal(n int, avg float64) (float64, string) {
	if n > 0 {
		return avg, MuGlobalFromDB
	}
	return acmfrMuGlobalDefault, MuGlobalFromDefault
}

// acmfrQBarCat = rata-rata stok saat ini (stock > 0) per klaster, sama dengan referensi Python
// (augmenter.py: q_sum_cat/q_cnt_cat atas q > 0). Produk ber-q > 0 selalu ikut menyusun q̄ klasternya.
func acmfrQBarCat(stockByCat map[string][2]int) map[string]float64 {
	sum, n := map[string]int{}, map[string]int{}
	for cat, s := range stockByCat {
		cl := models.ClusterOf(cat)
		sum[cl] += s[0]
		n[cl] += s[1]
	}
	out := make(map[string]float64, len(acmfrClusters))
	for _, cl := range acmfrClusters {
		// shortcut: stok yang naik di antara query katalog dan query ini memakai acmfrQBarEmpty sampai request berikutnya.
		out[cl] = acmfrQBarEmpty
		if n[cl] > 0 {
			out[cl] = float64(sum[cl]) / float64(n[cl])
		}
	}
	return out
}

// containsAllTokens: AND substring; tanpa token = lolos.
func containsAllTokens(text string, tokens []string) bool {
	for _, t := range tokens {
		if !strings.Contains(text, t) {
			return false
		}
	}
	return true
}

func buildACMFRInput(d acmfrData, q ACMFRQuery, hist []PurchaseEvent, now time.Time) (ACMFRInput, error) {
	if (q.Lat == nil) != (q.Lon == nil) {
		return ACMFRInput{}, errors.New("lat dan lon harus diisi keduanya atau tidak sama sekali")
	}
	city := strings.TrimSpace(q.City)
	if c, ok := models.NormalizeCity(city); ok {
		city = c
	}
	in := ACMFRInput{
		Sellers: map[string]acmfr.Seller{},
		Meta:    ACMFRMeta{Excluded: map[string]int{}},
	}
	catFilter := strings.TrimSpace(q.Category)
	qTokens := tokenizeProductText(q.Query) // tokenizer = ranker lama: [a-z0-9]{2,}
	for _, r := range d.Products {
		if catFilter != "" && !sameCategory(r.Category, catFilter) { // K6, perbandingan = ranker lama
			in.Meta.Excluded[ExcludedCategoryFilter]++
			continue
		}
		if !containsAllTokens(strings.ToLower(r.Name+" "+r.Category+" "+r.Description), qTokens) {
			in.Meta.Excluded[ExcludedQueryFilter]++
			continue
		}
		if IsFTIBlocked(r.FoodTrustStatus) {
			in.Meta.Excluded[ExcludedFTIBlocked]++
			continue
		}
		p, fixed, ok := acmfrProduct(r, d.ProductRating[r.ID], now)
		if !ok {
			in.Meta.Excluded[ExcludedNoDeadline]++
			continue
		}
		if fixed {
			in.Meta.PMinFixed++
		}
		if acmfrListingActive(r) && !acmfrHasSellerLocation(r) {
			in.Meta.BlockedNoSellerLocation++
		}
		in.Products = append(in.Products, p)
		if _, seen := in.Sellers[p.SellerID]; !seen {
			in.Sellers[p.SellerID] = acmfrSeller(r, d.SellerRating[r.UmkmID], d.SellerOrders[r.UmkmID], d.SellerKeywords[r.UmkmID])
		}
	}

	mu, src := acmfrMuGlobal(d.ReviewCount, d.ReviewAvg)
	in.Meta.MuGlobalSource, in.Meta.MuGlobalReviews = src, d.ReviewCount
	qBar, hCat := acmfrPricingPriors(d.StockByCat)
	in.Priors = acmfr.Priors{MuGlobal: mu, MuEPP: acmfrMuEPP, QBarCat: qBar, HCat: hCat}

	userID := "guest"
	if q.CustomerID != nil {
		userID = acmfrID(*q.CustomerID)
	}
	events := make([]acmfr.HistoryEvent, 0, len(hist))
	for _, e := range hist {
		events = append(events, acmfr.HistoryEvent{
			TE:      -now.Sub(e.TE).Hours() / 24,
			FeatVec: acmfrFeatVec(e.Product.Category, e.Product.Tags),
		})
	}
	in.Ctx = acmfr.QueryContext{
		UserID: userID, CityU: city, LatU: q.Lat, LonU: q.Lon,
		TNow: 0, TNowDays: 0, PInitU: acmfrInitVec(q.FoodInterests), History: events,
	}
	return in, nil
}
