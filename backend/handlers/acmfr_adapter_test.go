package handlers

import (
	"fmt"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/saveplate/backend/database"
	"github.com/saveplate/backend/models"
	"github.com/saveplate/backend/services"
	"github.com/saveplate/backend/services/acmfr"
)

// Tes integrasi adapter F4: seed kecil (2 penjual), cek agregat lalu acmfr.Rank.
// Diletakkan di paket handlers karena hanya di sini ada gerbang requireTestDB.
func TestACMFRAdapterIntegration(t *testing.T) {
	requireTestDB(t)
	db := database.DB
	now := time.Now().UTC().Truncate(time.Second)
	tag := now.Format("20060102150405.000000")

	mustCreate := func(v interface{}, table string, id func() uint) {
		t.Helper()
		if err := db.Create(v).Error; err != nil {
			t.Fatalf("seed %s: %v", table, err)
		}
		cleanupSQL(t, "DELETE FROM "+table+" WHERE id = ?", id())
	}
	newUser := func(role, name string) *models.User {
		u := &models.User{Name: name, Email: fmt.Sprintf("acmfr_%s_%s@test.com", name, tag), Role: role, Status: models.StatusActive}
		u.SetPassword("password123")
		if err := db.Create(u).Error; err != nil {
			t.Fatalf("seed user: %v", err)
		}
		cleanupUser(t, u.ID)
		return u
	}
	c1, c2 := newUser(models.RoleCustomer, "c1"), newUser(models.RoleCustomer, "c2")
	sa, sb := newUser(models.RoleUmkm, "sa"), newUser(models.RoleUmkm, "sb")

	newProfile := func(u *models.User, lat, lon float64) *models.UMKMProfile {
		p := &models.UMKMProfile{UserID: u.ID, NamaBisnis: "Warung " + u.Name, JenisBisnis: "restoran",
			AlamatOperasional: "Jl. Tes", KontakTelepon: "0800", EstimasiVolumeSampah: "1 kg", JamOperasional: "08-20",
			VerificationStatus: models.VerificationApproved, City: "Bandung", Latitude: &lat, Longitude: &lon}
		mustCreate(p, "umkm_profiles", func() uint { return p.ID })
		return p
	}
	profA := newProfile(sa, -6.8800, 107.5800)
	newProfile(sb, -6.8900, 107.6000)

	at := func(d time.Duration) *time.Time { x := now.Add(d); return &x }
	newProduct := func(p models.Product) *models.Product {
		if p.Tags == nil {
			p.Tags = []string{}
		}
		mustCreate(&p, "products", func() uint { return p.ID })
		return &p
	}
	pa1 := newProduct(models.Product{UmkmID: sa.ID, Name: "Roti", Category: "Bakery", Status: models.ProductStatusAktif,
		Stock: 3, InitialStock: 10, PickupDeadline: at(5 * time.Hour), ExpiresAt: at(8 * time.Hour),
		OriginalPrice: 99999, RescuePrice: 20000, MinPrice: 8000, Tags: []string{"Halal"}})
	pa2 := newProduct(models.Product{UmkmID: sa.ID, Name: "Nasi", Category: "Nasi", Status: models.ProductStatusAktif,
		Stock: 5, ExpiresAt: at(3 * time.Hour), RescuePrice: 15000, MinPrice: 0})
	pa3 := newProduct(models.Product{UmkmID: sa.ID, Name: "Habis", Category: "Bakery", Status: models.ProductStatusHabis,
		Stock: 0, InitialStock: 6, ExpiresAt: at(2 * time.Hour), RescuePrice: 10000, MinPrice: 5000})
	pb1 := newProduct(models.Product{UmkmID: sb.ID, Name: "Snack", Category: "Snack", Status: models.ProductStatusAktif,
		Stock: 4, InitialStock: 8, ExpiresAt: at(10 * time.Hour), RescuePrice: 12000, MinPrice: 6000})
	newProduct(models.Product{UmkmID: sb.ID, Name: "Tanpa tenggat", Category: "Snack", Status: models.ProductStatusAktif,
		Stock: 1, RescuePrice: 5000, MinPrice: 2000})

	newOrder := func(p *models.Product, cust *models.User, status string, created time.Time) *models.Order {
		o := &models.Order{ProductID: p.ID, CustomerID: cust.ID, Status: status, PaymentStatus: models.PaymentPaid, CreatedAt: created}
		mustCreate(o, "orders", func() uint { return o.ID })
		return o
	}
	newReview := func(o *models.Order, rating int, created time.Time, levels ...string) {
		r := &models.Review{OrderID: o.ID, ReviewerID: o.CustomerID, TargetID: map[uint]uint{pa1.ID: sa.ID, pa2.ID: sa.ID, pb1.ID: sb.ID}[o.ProductID],
			Rating: rating, CreatedAt: created}
		mustCreate(r, "reviews", func() uint { return r.ID })
		for i, lv := range levels {
			k := &models.ReviewKeyword{ReviewID: r.ID, Keyword: fmt.Sprintf("kw%d", i), Level: lv, CreatedAt: created}
			mustCreate(k, "review_keywords", func() uint { return k.ID })
		}
	}
	old := now.AddDate(0, 0, -40)

	// Penjual A: o_s = 5 (4 COMPLETED + 1 HELP_REQUESTED), o⁺_s = 1 (o1 saja).
	o1 := newOrder(pa1, c1, models.OrderCompleted, now.Add(-24*time.Hour))
	newReview(o1, 5, now.Add(-20*time.Hour), models.KeywordAman)
	o2 := newOrder(pa1, c2, models.OrderCompleted, now.Add(-23*time.Hour)) // ada help ticket
	newReview(o2, 4, now.Add(-20*time.Hour))
	ht := &models.HelpTicket{OrderID: &o2.ID, ReporterID: c2.ID, Category: models.CategoryPickupIssue, Description: "tes"}
	mustCreate(ht, "help_tickets", func() uint { return ht.ID })
	o3 := newOrder(pa2, c1, models.OrderCompleted, now.Add(-22*time.Hour)) // review GAWAT
	newReview(o3, 3, now.Add(-20*time.Hour), models.KeywordGawat)
	newOrder(pa2, c2, models.OrderHelpRequested, now.Add(-21*time.Hour))
	newOrder(pa1, c1, models.OrderNoShow, now.Add(-21*time.Hour))
	newOrder(pa2, c1, models.OrderCancelled, now.Add(-21*time.Hour))
	newOrder(pa2, c2, models.OrderExpired, now.Add(-21*time.Hour))
	o0 := newOrder(pa1, c2, models.OrderCompleted, old) // review lama: 2 GAWAT di luar jendela 30 hari
	newReview(o0, 1, old, models.KeywordGawat, models.KeywordGawat)

	// Penjual B: 3 GAWAT dari 2 customer dalam 30 hari -> GAWAT.
	for i, c := range []*models.User{c1, c2, c1} {
		o := newOrder(pb1, c, models.OrderCompleted, now.Add(-time.Duration(10+i)*time.Hour))
		newReview(o, 2, now.Add(-5*time.Hour), models.KeywordGawat)
	}

	q := services.ACMFRQuery{City: "Bandung", Lat: fp(-6.8735), Lon: fp(107.5775)}
	in, err := services.BuildACMFRInput(db, q, now)
	if err != nil {
		t.Fatal(err)
	}

	id := func(x uint) string { return fmt.Sprintf("%010d", x) }
	A, B := in.Sellers[id(sa.ID)], in.Sellers[id(sb.ID)]
	if A.VS != 4 || math.Abs(A.RBarS-3.25) > 1e-12 || A.OS != 5 || A.OPosS != 1 || A.SafetyS != "WASPADA" || A.CityS != "Bandung" {
		t.Errorf("penjual A: %+v (want v=4 r=3.25 o=5 o+=1 WASPADA)", A)
	}
	if B.VS != 3 || B.RBarS != 2 || B.OS != 3 || B.OPosS != 0 || B.SafetyS != "GAWAT" {
		t.Errorf("penjual B: %+v (want v=3 r=2 o=3 o+=0 GAWAT)", B)
	}

	prods := map[string]acmfr.Product{}
	for _, p := range in.Products {
		prods[p.ProductID] = p
	}
	checkP := func(p *models.Product, active, vI int, rBar, pMin float64, cat string) {
		t.Helper()
		g, ok := prods[id(p.ID)]
		if !ok {
			t.Fatalf("produk %d tidak ada di katalog", p.ID)
		}
		// Jurnal P_orig = rescue_price, bukan original_price (pa1 sengaja original_price 99999).
		if g.IsActive != active || g.VI != vI || math.Abs(g.RBarI-rBar) > 1e-12 || g.PMin != pMin || g.Category != cat || g.POrig != p.RescuePrice {
			t.Errorf("produk %s: %+v", p.Name, g)
		}
	}
	checkP(pa1, 1, 3, 10.0/3, 8000, "Bakery & Pastry")
	checkP(pa2, 1, 1, 3, 15000, "Main Course / Staples")
	checkP(pa3, 0, 0, 0, 5000, "Bakery & Pastry")
	checkP(pb1, 1, 3, 2, 6000, "Dessert & Snack")
	if g := prods[id(pa1.ID)]; math.Abs(g.TDeadline-5) > 1e-9 || g.Q != 3 || g.Q0 != 10 || g.FeatVec[5] != 1 {
		t.Errorf("pa1 deadline/stok/tag: %+v", g)
	}
	if g := prods[id(pa2.ID)]; math.Abs(g.TDeadline-3) > 1e-9 {
		t.Errorf("pa2 harus fallback ke expires_at: %v", g.TDeadline)
	}
	if len(in.Products) != 4 || in.Meta.Excluded[services.ExcludedNoDeadline] != 1 || in.Meta.PMinFixed != 1 {
		t.Errorf("katalog=%d meta=%+v", len(in.Products), in.Meta)
	}
	// Ada review di DB -> μ_global = rerata DB, tanpa ambang jumlah (jurnal + referensi Python).
	if in.Meta.MuGlobalReviews == 0 || in.Meta.MuGlobalSource != services.MuGlobalFromDB || in.Priors.MuGlobal == 4.0 {
		t.Errorf("mu_global: %v %s", in.Priors.MuGlobal, in.Meta.MuGlobalSource)
	}
	// q̄_c Bakery = rata-rata stock > 0 (pa1=3; pa3 stok 0 tidak dihitung) = 3.
	if in.Priors.QBarCat["Bakery & Pastry"] != 3 || in.Priors.MuEPP != 0.88 {
		t.Errorf("priors: %+v", in.Priors)
	}

	cfg, opts := acmfr.DefaultConfig(), acmfr.DefaultOptions()
	ranked, audit, _, err := acmfr.Rank(in.Ctx, in.Products, in.Sellers, in.Priors, cfg, opts)
	if err != nil {
		t.Fatal(err)
	}
	order := []string{}
	for _, r := range ranked {
		order = append(order, r.ProductID)
		if !slices.Contains(r.StatusFlags, "WASPADA") || slices.Contains(r.StatusFlags, "COARSE_LOCATION") {
			t.Errorf("%s flags %v", r.ProductID, r.StatusFlags)
		}
	}
	// pb1 ter-veto GAWAT, pa3 tidak aktif; S_urg pa1 (sisa 5 j dari H=10 j, stok 3/10)
	// > pa2 (sisa 3 j dari H=4 j), dan WHM menghukum urgensi rendah -> pa1 di atas.
	if !slices.Equal(order, []string{id(pa1.ID), id(pa2.ID)}) || audit.BlockedL1 != 2 || ranked[0].SUrg <= ranked[1].SUrg {
		t.Errorf("urutan=%v audit=%+v", order, audit)
	}

	// Penjual A kehilangan koordinat -> produknya is_active=0 -> semua ter-veto, tanpa jalur COARSE.
	if err := db.Exec("UPDATE umkm_profiles SET latitude = NULL, longitude = NULL WHERE id = ?", profA.ID).Error; err != nil {
		t.Fatal(err)
	}
	in, err = services.BuildACMFRInput(db, q, now)
	if err != nil {
		t.Fatal(err)
	}
	ranked, audit, status, err := acmfr.Rank(in.Ctx, in.Products, in.Sellers, in.Priors, cfg, opts)
	if err != nil || status != "EMPTY_ELIGIBLE_SET" || len(ranked) != 0 || audit.BlockedL1 != 4 {
		t.Errorf("tanpa koordinat: status=%s ranked=%d audit=%+v err=%v", status, len(ranked), audit, err)
	}
}
