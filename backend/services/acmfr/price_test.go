package acmfr

import (
	"encoding/json"
	"math"
	"math/rand"
	"os"
	"slices"
	"testing"
)

func priceProduct(pOrig, pMin float64) Product {
	return product("P", "S1", "Bakery & Pastry", 1, 5, 10, 2.0, 4.5, 10, pOrig, pMin, catVec(3))
}

func TestPriceTiersAtBoundaries(t *testing.T) {
	cfg := DefaultConfig()
	p := priceProduct(20000, 10000)
	below := math.Nextafter(cfg.Tau1, 0)
	for _, c := range []struct {
		sUrg       float64
		tier       string
		raw, price float64
	}{
		{0, "Normal", 20000, 20000},
		{below, "Normal", 20000, 20000},
		{cfg.Tau1, "Moderate", 15000, 15000},
		{math.Nextafter(cfg.Tau2, 0), "Moderate", 15000, 15000},
		{cfg.Tau2, "High Urgency", 10000, 10000},
		{1, "High Urgency", 10000, 10000},
	} {
		got := PriceAt(p, c.sUrg, cfg, "", "")
		if got.Tier != c.tier || got.PCurrRaw != c.raw || got.UnitPrice != c.price || !got.DynamicActive || got.Reason != "" {
			t.Errorf("S_urg=%.17g: got %+v, want tier %s raw %v unit %v", c.sUrg, got, c.tier, c.raw, c.price)
		}
	}
}

func TestChargeRupiah(t *testing.T) {
	for _, c := range []struct {
		name             string
		raw, pMin, pOrig float64
		want             float64
	}{
		{"noise float tidak naik Rp1", 12500.0000001, 10000, 20000, 12500},
		{"noise di bawah 0.005", 12500.004, 10000, 20000, 12500},
		{"sen nyata dibulatkan ke atas", 12500.006, 10000, 20000, 12501},
		{"bulat tetap", 12500, 10000, 20000, 12500},
		{"clamp atas ke P_orig pecahan", 12500.5, 12500.5, 12500.5, 12500.5},
		{"clamp bawah ke ceil(P_min)", 9999.2, 9999.5, 20000, 10000},
	} {
		if got := chargeRupiah(c.raw, c.pMin, c.pOrig); got != c.want {
			t.Errorf("%s: chargeRupiah(%v) = %v, want %v", c.name, c.raw, got, c.want)
		}
	}
}

func TestPriceOddMidpointRoundsUp(t *testing.T) {
	got := PriceAt(priceProduct(15001, 10000), 0.5, DefaultConfig(), "", "")
	if got.PCurrRaw != 12500.5 || got.UnitPrice != 12501 {
		t.Fatalf("got raw %v unit %v, want 12500.5 / 12501", got.PCurrRaw, got.UnitPrice)
	}
}

func TestPriceOffSellsAtPOrig(t *testing.T) {
	got := PriceAt(priceProduct(20000, 10000), 0.9, DefaultConfig(), "", "KILL_SWITCH")
	if got.UnitPrice != 20000 || got.PCurrRaw != 20000 || got.PMin != 20000 || got.DynamicActive || got.Reason != "KILL_SWITCH" {
		t.Fatalf("off: got %+v", got)
	}
	if got.Tier != "High Urgency" {
		t.Fatalf("tier tetap dari S_urg, got %s", got.Tier)
	}
}

// Invarian: P_min <= unit_price <= P_orig saat aktif, untuk banyak input acak (dua mode diskon).
func TestPriceInvariantRandom(t *testing.T) {
	cfg := DefaultConfig()
	rng := rand.New(rand.NewSource(7))
	for i := 0; i < 20000; i++ {
		pOrig := float64(1000 + rng.Intn(99001))
		pMin := math.Max(0.01, math.Round(rng.Float64()*pOrig*100)/100)
		mode := "tiered"
		if i%2 == 1 {
			mode = "continuous"
		}
		got := PriceAt(priceProduct(pOrig, pMin), rng.Float64(), cfg, mode, "")
		if !(pMin <= got.UnitPrice && got.UnitPrice <= pOrig) || got.UnitPrice != math.Ceil(got.UnitPrice) {
			t.Fatalf("i=%d P_orig=%v P_min=%v mode=%s: unit %v (raw %v)", i, pOrig, pMin, mode, got.UnitPrice, got.PCurrRaw)
		}
		if got.PCurrRaw < pMin || got.PCurrRaw > pOrig {
			t.Fatalf("i=%d raw %v di luar [%v,%v]", i, got.PCurrRaw, pMin, pOrig)
		}
	}
}

// Cermin ST-5: stok lebih banyak -> S_urg naik dan P_curr turun (PriceFor saja, tanpa Rank).
func TestPriceForST5Mirror(t *testing.T) {
	cfg := DefaultConfig()
	low := product("LOW", "S1", "Bakery & Pastry", 1, 1, 20, 2.0, 4.5, 20, 100.0, 40.0, catVec(3))
	high := low
	high.Q = 16
	for _, mode := range []string{"tiered", "continuous"} {
		pl, err := PriceFor(low, 0, basePriors(), cfg, mode, "")
		if err != nil {
			t.Fatal(err)
		}
		ph, err := PriceFor(high, 0, basePriors(), cfg, mode, "")
		if err != nil {
			t.Fatal(err)
		}
		if !(ph.SUrg > pl.SUrg) {
			t.Errorf("%s: S_urg high %v <= low %v", mode, ph.SUrg, pl.SUrg)
		}
		if mode == "continuous" && !(ph.PCurrRaw < pl.PCurrRaw) || !(ph.PCurrRaw <= pl.PCurrRaw) {
			t.Errorf("%s: P_curr high %v, low %v", mode, ph.PCurrRaw, pl.PCurrRaw)
		}
	}
}

// K4/K5: deadline lewat tidak menghasilkan NaN; tanpa deadline (+Inf) -> S_urg 0, Normal, P_orig.
func TestPriceForDeadlineEdges(t *testing.T) {
	cfg := DefaultConfig()
	p := priceProduct(20000, 10000)
	p.TDeadline = -3
	got, err := PriceFor(p, 0, basePriors(), cfg, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if math.IsNaN(got.SUrg) || math.IsNaN(got.PCurrRaw) || got.SUrg <= 0 || got.SUrg > 1 {
		t.Fatalf("deadline lewat: %+v", got)
	}
	p.TDeadline = math.Inf(1)
	got, err = PriceFor(p, 0, basePriors(), cfg, "", "NO_DEADLINE")
	if err != nil {
		t.Fatal(err)
	}
	if got.SUrg != 0 || got.Tier != "Normal" || got.UnitPrice != 20000 || got.DynamicActive {
		t.Fatalf("tanpa deadline: %+v", got)
	}
}

func loadGolden(t *testing.T, path string) goldenFile {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var g goldenFile
	if err := json.Unmarshal(raw, &g); err != nil {
		t.Fatal(err)
	}
	return g
}

// One-way: mengacak P_orig/P_min tidak mengubah urutan maupun S_final (identik bit), dan
// P_curr/unit_price di hasil Rank sama persis dengan PriceFor (satu sumber kebenaran).
func TestPriceIsOneWay(t *testing.T) {
	g := loadGolden(t, "testdata/golden_seed42.json")
	sellers := map[string]Seller{}
	for _, s := range g.Sellers {
		sellers[s.SellerID] = s
	}
	rng := rand.New(rand.NewSource(11))
	shuffled := slices.Clone(g.Products)
	for i := range shuffled {
		shuffled[i].POrig = float64(1000 + rng.Intn(50000))
		shuffled[i].PMin = math.Round(rng.Float64()*shuffled[i].POrig*100) / 100
	}
	byProduct := map[string]Product{}
	for _, p := range g.Products {
		byProduct[p.ProductID] = p
	}
	for _, c := range g.Cases {
		opts := DefaultOptions()
		if err := json.Unmarshal(c.Options, &opts); err != nil {
			t.Fatal(err)
		}
		a, _, _, err := Rank(c.Ctx, g.Products, sellers, g.Priors, c.Cfg, opts)
		if err != nil {
			t.Fatal(err)
		}
		b, _, _, err := Rank(c.Ctx, shuffled, sellers, g.Priors, c.Cfg, opts)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(ids(a), ids(b)) {
			t.Fatalf("%s: urutan berubah karena harga", c.ID)
		}
		for i := range a {
			if a[i].SFinal != b[i].SFinal || a[i].SUrg != b[i].SUrg {
				t.Fatalf("%s %s: S_final/S_urg berubah karena harga", c.ID, a[i].ProductID)
			}
			mode := c.Cfg.DiscountMode
			if opts.DiscountMode != "" {
				mode = opts.DiscountMode
			}
			pr, err := PriceFor(byProduct[a[i].ProductID], c.Ctx.TNow, g.Priors, c.Cfg, mode, "")
			if err != nil {
				t.Fatal(err)
			}
			if pr.PCurrRaw != a[i].PCurr || pr.UnitPrice != a[i].UnitPrice || pr.SUrg != a[i].SUrg || pr.Tier != a[i].UrgencyLevel {
				t.Fatalf("%s %s: PriceFor %+v != Rank item %+v", c.ID, a[i].ProductID, pr, a[i])
			}
		}
	}
}
