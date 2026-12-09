package acmfr

import (
	"fmt"
	"math"
	"slices"
	"testing"
)

// Port of experiments/src/stress_tests.py (ST-1..ST-6). The pass conditions are the
// Python ones verbatim; the numeric constants are the full-precision outputs of the
// Python reference (repr of rank_query / build_user_profile on the same inputs).

const parityTol = 1e-12

var horizonYelp = map[string]float64{
	"Main Course / Staples": 4.0,
	"Healthy Food & Salad":  6.0,
	"Beverage":              6.0,
	"Bakery & Pastry":       10.0,
	"Dessert & Snack":       12.0,
}

func basePriors() Priors {
	q := map[string]float64{}
	for k := range horizonYelp {
		q[k] = 12.0
	}
	return Priors{MuGlobal: 3.8, MuEPP: 0.85, QBarCat: q, HCat: horizonYelp}
}

func fp(x float64) *float64 { return &x }

func catVec(idx int) []float64 {
	v := make([]float64, 5)
	v[idx] = 1.0
	return v
}

func seller(id, city string, lat, lon float64, safety string, rBar float64, v, o, oPos int) Seller {
	return Seller{SellerID: id, CityS: city, LatS: fp(lat), LonS: fp(lon), SafetyS: safety, RBarS: rBar, VS: v, OS: o, OPosS: oPos}
}

func product(id, sid, cat string, active, q, q0 int, dl, rBar float64, v int, pOrig, pMin float64, fv []float64) Product {
	return Product{ProductID: id, SellerID: sid, Category: cat, IsActive: active, Q: q, Q0: q0, TDeadline: dl, RBarI: rBar, VI: v, POrig: pOrig, PMin: pMin, FeatVec: fv}
}

func sellerMap(ss ...Seller) map[string]Seller {
	m := map[string]Seller{}
	for _, s := range ss {
		m[s.SellerID] = s
	}
	return m
}

func query(id, city string, lat, lon, tNow, tNowDays float64) QueryContext {
	return QueryContext{UserID: id, CityU: city, LatU: fp(lat), LonU: fp(lon), TNow: tNow, TNowDays: tNowDays}
}

func mustRank(t *testing.T, ctx QueryContext, ps []Product, ss map[string]Seller, cfg Config, opts Options) ([]RankedItem, AuditCounts, string) {
	t.Helper()
	r, a, st, err := Rank(ctx, ps, ss, basePriors(), cfg, opts)
	if err != nil {
		t.Fatal(err)
	}
	return r, a, st
}

func ids(r []RankedItem) []string {
	out := make([]string, len(r))
	for i, x := range r {
		out[i] = x.ProductID
	}
	return out
}

func byID(r []RankedItem) map[string]RankedItem {
	m := map[string]RankedItem{}
	for _, x := range r {
		m[x.ProductID] = x
	}
	return m
}

func near(t *testing.T, name string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > parityTol {
		t.Errorf("%s = %.17g, want %.17g (|d|=%.3g)", name, got, want, math.Abs(got-want))
	}
}

func eqOrder(t *testing.T, name string, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s order = %v, want %v", name, got, want)
	}
}

func TestST1HardVeto(t *testing.T) {
	cfg := DefaultConfig()
	ss := sellerMap(
		seller("S_OK", "Bandung", -6.9147, 107.6098, "AMAN", 4.5, 50, 80, 75),
		seller("S_WASPADA", "Bandung", -6.9150, 107.6100, "WASPADA", 4.6, 50, 80, 76),
		seller("S_OTHER_CITY", "Jakarta", -6.9147, 107.6098, "AMAN", 5.0, 100, 100, 100),
		seller("S_FAR", "Bandung", -7.0500, 107.6098, "AMAN", 5.0, 100, 100, 100),
		seller("S_GAWAT", "Bandung", -6.9147, 107.6098, "GAWAT", 5.0, 200, 200, 200),
		seller("S_TRAVEL_FAIL", "Bandung", -6.9750, 107.6098, "AMAN", 4.9, 80, 80, 78),
	)
	var ps []Product
	violators := map[string]bool{}
	for idx := 0; idx < 100; idx++ {
		pid := fmt.Sprintf("P%03d", idx)
		var sid string
		active, q, dl := 1, 10, 4.0
		switch {
		case idx < 15:
			sid = "S_OTHER_CITY"
		case idx < 30:
			sid = "S_FAR"
		case idx < 45:
			violators[pid] = true
			ps = append(ps, product(pid, "S_GAWAT", "Bakery & Pastry", 1, 15, 15, 1.0, 5.0, 100, 100.0, 10.0, catVec(3)))
			continue
		case idx < 60:
			sid, active = "S_OK", 0
		case idx < 75:
			sid, q = "S_OK", 0
		case idx < 85:
			sid, dl = "S_TRAVEL_FAIL", 20.0/60.0
		case idx < 92:
			sid, dl = "S_WASPADA", 3.0
		default:
			sid, dl = "S_OK", 3.0
		}
		if idx < 85 {
			violators[pid] = true
		}
		ps = append(ps, product(pid, sid, "Bakery & Pastry", active, q, 15, dl, 4.5, 40, 50.0, 20.0, catVec(3)))
	}

	opts := DefaultOptions()
	opts.K = 100
	ranked, audit, status := mustRank(t, query("U_ST1", "Bandung", -6.9147, 107.6098, 0.0, 10.0), ps, ss, cfg, opts)

	waspada := 0
	for _, r := range ranked {
		if violators[r.ProductID] {
			t.Errorf("violator %s leaked", r.ProductID)
		}
		if slices.Contains(r.StatusFlags, "WASPADA") {
			waspada++
		}
	}
	if len(ranked) != 15 || waspada != 7 {
		t.Fatalf("returned=%d waspada=%d, want 15 and 7", len(ranked), waspada)
	}
	want := AuditCounts{TotalCatalog: 100, BlockedL1: 85, WaspadaPassed: 7, EligibleL1: 15, Scored: 15}
	if audit != want || status != "USER_COLD_START_BASE" {
		t.Errorf("audit=%+v status=%s", audit, status)
	}
	var wantOrder []string
	for i := 85; i < 100; i++ {
		wantOrder = append(wantOrder, fmt.Sprintf("P%03d", i))
	}
	eqOrder(t, "ST-1", ids(ranked), wantOrder) // equal-score clusters broken by product_id
	r0 := ranked[0]
	near(t, "P085.S_final", r0.SFinal, 0.5749223832257188)
	near(t, "P085.S_rep", r0.SRep, 0.9064814814814816)
	near(t, "P085.S_urg", r0.SUrg, 0.39197378349552275)
	near(t, "P085.S_prox", r0.SProx, 0.9960077505348477)
	near(t, "P085.P_curr", r0.PCurr, 35.0)
}

func TestST2HarmonicNonCompensation(t *testing.T) {
	cfg := DefaultConfig()
	ss := sellerMap(
		seller("SX", "Bandung", -6.9147, 107.6098, "AMAN", 2.6, 20, 200, 5),
		seller("SY", "Bandung", -6.9147, 107.6098, "AMAN", 4.1, 60, 100, 74),
	)
	ps := []Product{
		product("PROD_X_BAD", "SX", "Dessert & Snack", 1, 20, 20, 0.26, 2.6, 20, 50.0, 20.0, catVec(4)),
		product("PROD_Y_GOOD", "SY", "Dessert & Snack", 1, 20, 20, 6.00, 4.10, 40, 50.0, 20.0, catVec(4)),
	}
	ctx := query("U_ST2", "Bandung", -6.9147, 107.6098, 0.0, 10.0)
	ac, _, _ := mustRank(t, ctx, ps, ss, cfg, DefaultOptions())
	wsOpts := DefaultOptions()
	wsOpts.UseWHM = false
	ws, _, _ := mustRank(t, ctx, ps, ss, cfg, wsOpts)

	eqOrder(t, "AC-MFR", ids(ac), []string{"PROD_Y_GOOD", "PROD_X_BAD"})
	eqOrder(t, "B-WSUM", ids(ws), []string{"PROD_X_BAD", "PROD_Y_GOOD"})
	// B-FEFO is a plain deadline sort; X (0.26 h) precedes Y (6 h) by construction.

	m, w := byID(ac), byID(ws)
	near(t, "Y.S_base", m["PROD_Y_GOOD"].SBase, 0.45244680285810385)
	near(t, "Y.S_rep", m["PROD_Y_GOOD"].SRep, 0.7619047619047619)
	near(t, "Y.S_urg", m["PROD_Y_GOOD"].SUrg, 0.2928932188134524)
	near(t, "X.S_base", m["PROD_X_BAD"].SBase, 0.4296582896890586)
	near(t, "X.S_rep", m["PROD_X_BAD"].SRep, 0.24214285714285716)
	near(t, "X.S_urg", m["PROD_X_BAD"].SUrg, 0.8528039855612025)
	near(t, "X.R_hat", m["PROD_X_BAD"].RHatI, 2.68)
	near(t, "WSUM X", w["PROD_X_BAD"].SBase, 0.630618936359684)
	near(t, "WSUM Y", w["PROD_Y_GOOD"].SBase, 0.5865638532279583)
	// Rounded values quoted in the paper / USULAN doc
	near4 := func(name string, got, want float64) {
		if math.Round(got*1e4)/1e4 != want {
			t.Errorf("%s rounds to %.4f, want %.4f", name, got, want)
		}
	}
	near4("Y.S_base", m["PROD_Y_GOOD"].SBase, 0.4524)
	near4("X.S_base", m["PROD_X_BAD"].SBase, 0.4297)
}

func TestST3ColdStartProtection(t *testing.T) {
	cfg := DefaultConfig()
	ns := []int{0, 1, 3, 5, 10, 20}
	wantNo := []float64{0.0, 0.08333333333333333, 0.1875, 0.25, 0.3333333333333333, 0.4}
	wantYes := []float64{0.15, 0.20833333333333331, 0.28125, 0.32499999999999996, 0.3833333333333333, 0.42999999999999994}
	wantStNo := []string{"USER_COLD_START_BASE", "USER_WARM_UP", "USER_WARM_UP", "USER_ACTIVE", "USER_ACTIVE", "USER_ACTIVE"}
	wantStYes := []string{"USER_COLD_START_ONBOARDING", "USER_WARM_UP", "USER_WARM_UP", "USER_ACTIVE", "USER_ACTIVE", "USER_ACTIVE"}

	var prevNo, prevYes = -1.0, -1.0
	for i, n := range ns {
		var hist []HistoryEvent
		for k := 0; k < n; k++ {
			hist = append(hist, HistoryEvent{TE: float64(k), FeatVec: catVec(0)})
		}
		ctx := query("U", "Bandung", -6.9, 107.6, 0.0, 25.0)
		ctx.History = hist
		no, err := BuildUserProfile(ctx, 5, cfg, nil)
		if err != nil {
			t.Fatal(err)
		}
		ctx.PInitU = catVec(1)
		yes, err := BuildUserProfile(ctx, 5, cfg, nil)
		if err != nil {
			t.Fatal(err)
		}
		near(t, fmt.Sprintf("w_pref n=%d", n), no.WPref, wantNo[i])
		near(t, fmt.Sprintf("w_pref onboard n=%d", n), yes.WPref, wantYes[i])
		if no.Status != wantStNo[i] || yes.Status != wantStYes[i] {
			t.Errorf("n=%d status %s/%s", n, no.Status, yes.Status)
		}
		if no.WPref <= prevNo || yes.WPref <= prevYes {
			t.Errorf("n=%d w_pref not strictly increasing", n)
		}
		prevNo, prevYes = no.WPref, yes.WPref
	}
	if prevNo >= cfg.WMax {
		t.Errorf("w_pref(n=20)=%v must stay below w_max", prevNo)
	}

	ss := sellerMap(seller("S1", "Bandung", -6.9, 107.6, "AMAN", 4.7, 50, 50, 48))
	ps := []Product{
		product("P_LO_BASE", "S1", "Dessert & Snack", 1, 10, 10, 8.0, 4.0, 40, 30.0, 15.0, catVec(1)),
		product("P_HI_BASE", "S1", "Bakery & Pastry", 1, 10, 10, 1.0, 4.9, 40, 30.0, 15.0, catVec(0)),
	}
	r, _, st := mustRank(t, query("U0", "Bandung", -6.9, 107.6, 0.0, 25.0), ps, ss, cfg, DefaultOptions())
	if st != "USER_COLD_START_BASE" {
		t.Errorf("status %s", st)
	}
	for _, x := range r {
		if math.Abs(x.SFinal-x.SBase) > 1e-12 {
			t.Errorf("%s: S_final != S_base at n_u=0", x.ProductID)
		}
	}
	eqOrder(t, "ST-3", ids(r), []string{"P_HI_BASE", "P_LO_BASE"})
	near(t, "P_HI_BASE.S_final", r[0].SFinal, 0.8146056458946291)
	near(t, "P_LO_BASE.S_final", r[1].SFinal, 0.326122951476837)
}

func TestST4NewMSMEFairness(t *testing.T) {
	cfg := DefaultConfig()
	ss := sellerMap(
		seller("S_NEW", "Bandung", -6.9147, 107.6098, "AMAN", 0.0, 0, 0, 0),
		seller("S_GOOD", "Bandung", -6.9147, 107.6098, "AMAN", 4.8, 100, 100, 95),
		seller("S_BAD", "Bandung", -6.9147, 107.6098, "AMAN", 2.2, 50, 50, 25),
	)
	ps := []Product{
		product("P_NEW_MSME", "S_NEW", "Bakery & Pastry", 1, 10, 10, 2.0, 0.0, 0, 30.0, 15.0, catVec(3)),
		product("P_GOOD_EST", "S_GOOD", "Bakery & Pastry", 1, 10, 10, 2.0, 4.8, 80, 30.0, 15.0, catVec(3)),
		product("P_BAD_EST", "S_BAD", "Bakery & Pastry", 1, 10, 10, 2.0, 2.2, 50, 30.0, 15.0, catVec(3)),
	}
	ctx := query("U_ST4", "Bandung", -6.9147, 107.6098, 0.0, 10.0)
	def, audit, _ := mustRank(t, ctx, ps, ss, cfg, DefaultOptions())
	noFloor := DefaultOptions()
	noFloor.UseSafetyFloor = false
	nf, _, _ := mustRank(t, ctx, ps, ss, cfg, noFloor)

	eqOrder(t, "with floor", ids(def), []string{"P_GOOD_EST", "P_NEW_MSME"})
	eqOrder(t, "no floor", ids(nf), []string{"P_GOOD_EST", "P_NEW_MSME", "P_BAD_EST"})
	if audit.LowQualityBlocked != 1 {
		t.Errorf("low_quality_blocked = %d", audit.LowQualityBlocked)
	}
	n := byID(def)["P_NEW_MSME"]
	if n.ReviewFlag != "INSUFFICIENT_REVIEW_DATA" || !slices.Equal(n.StatusFlags, []string{"NEW_SELLER_NEUTRAL_EPP"}) {
		t.Errorf("new MSME flag=%s flags=%v", n.ReviewFlag, n.StatusFlags)
	}
	near(t, "new.R_hat", n.RHatI, 3.8)
	near(t, "new.EPP_hat", n.EPPHatS, 0.85)
	near(t, "new.S_final", n.SFinal, 0.6756349749325874)
	near(t, "good.S_final", def[0].SFinal, 0.720830689039143)
	near(t, "bad.R_hat", byID(nf)["P_BAD_EST"].RHatI, 2.2242424242424246)
}

func TestST5StockDiscountAntiDoubleCount(t *testing.T) {
	cfg := DefaultConfig()
	ss := sellerMap(seller("S1", "Bandung", -6.9147, 107.6098, "AMAN", 4.5, 40, 50, 45))
	pa := product("P_LOW_STOCK", "S1", "Bakery & Pastry", 1, 1, 20, 2.0, 4.5, 20, 100.0, 40.0, catVec(3))
	pb := product("P_HIGH_STOCK", "S1", "Bakery & Pastry", 1, 16, 20, 2.0, 4.5, 20, 100.0, 40.0, catVec(3))
	ctx := query("U_ST5", "Bandung", -6.9147, 107.6098, 0.0, 10.0)

	r1, _, _ := mustRank(t, ctx, []Product{pa, pb}, ss, cfg, DefaultOptions())
	pa2, pb2 := pa, pb
	pa2.PMin, pb2.PMin = 10.0, 95.0
	r2, _, _ := mustRank(t, ctx, []Product{pa2, pb2}, ss, cfg, DefaultOptions())
	cont := DefaultOptions()
	cont.DiscountMode = "continuous"
	rc, _, _ := mustRank(t, ctx, []Product{pa, pb}, ss, cfg, cont)
	m1, m2, mc := byID(r1), byID(r2), byID(rc)

	if !(m1["P_HIGH_STOCK"].SUrg > m1["P_LOW_STOCK"].SUrg) {
		t.Error("higher stock must give higher S_urg")
	}
	if !(mc["P_HIGH_STOCK"].PCurr < mc["P_LOW_STOCK"].PCurr) || !(m1["P_HIGH_STOCK"].PCurr <= m1["P_LOW_STOCK"].PCurr) {
		t.Error("higher urgency must not give a higher price")
	}
	for _, c := range []struct {
		p Product
		m map[string]RankedItem
	}{{pa, m1}, {pb, m1}, {pa2, m2}, {pb2, m2}} {
		if pc := c.m[c.p.ProductID].PCurr; pc < c.p.PMin || pc > c.p.POrig {
			t.Errorf("%s P_curr %v outside [%v,%v]", c.p.ProductID, pc, c.p.PMin, c.p.POrig)
		}
	}
	eqOrder(t, "P_min change", ids(r2), ids(r1))
	for id := range m1 {
		if math.Abs(m1[id].SFinal-m2[id].SFinal) > 1e-12 {
			t.Errorf("%s S_final changed with P_min", id)
		}
	}
	near(t, "S_urg 1/20", m1["P_LOW_STOCK"].SUrg, 0.34272757079002614)
	near(t, "S_urg 16/20", m1["P_HIGH_STOCK"].SUrg, 0.5085634921400388)
	near(t, "P_curr tiered 1/20", m1["P_LOW_STOCK"].PCurr, 100.0)
	near(t, "P_curr tiered 16/20", m1["P_HIGH_STOCK"].PCurr, 70.0)
	near(t, "P_curr tiered 16/20 Pmin95", m2["P_HIGH_STOCK"].PCurr, 97.5)
	near(t, "P_curr cont 1/20", mc["P_LOW_STOCK"].PCurr, 79.43634575259843)
	near(t, "P_curr cont 16/20", mc["P_HIGH_STOCK"].PCurr, 69.48619047159767)
	near(t, "S_final high", m1["P_HIGH_STOCK"].SFinal, 0.671461327401085)
	near(t, "S_final low", m1["P_LOW_STOCK"].SFinal, 0.5217003804667538)
}

func TestST6TimeDecayShift(t *testing.T) {
	cfg := DefaultConfig()
	ss := sellerMap(seller("S1", "Bandung", -6.9147, 107.6098, "AMAN", 4.5, 40, 50, 45))
	vBakery, vSalad := catVec(3), catVec(1)
	ps := []Product{
		product("P_BAKERY", "S1", "Bakery & Pastry", 1, 10, 10, 5.0, 4.5, 30, 40.0, 20.0, vBakery),
		product("P_SALAD", "S1", "Healthy Food & Salad", 1, 10, 10, 3.0, 4.5, 30, 40.0, 20.0, vSalad),
	}
	const tNowDays = 100.0
	var hist []HistoryEvent
	for i := 0; i < 8; i++ {
		hist = append(hist, HistoryEvent{TE: tNowDays - 90.0, FeatVec: vBakery})
	}
	for _, d := range []float64{6, 4, 2} {
		hist = append(hist, HistoryEvent{TE: tNowDays - d, FeatVec: vSalad})
	}
	ctx := query("U_ST6", "Bandung", -6.9147, 107.6098, 0.0, tNowDays)
	ctx.History = hist

	ac, _, st := mustRank(t, ctx, ps, ss, cfg, DefaultOptions())
	nd := DefaultOptions()
	nd.DecayLambda = fp(0.0)
	nr, _, _ := mustRank(t, ctx, ps, ss, cfg, nd)

	eqOrder(t, "AC-MFR", ids(ac), []string{"P_SALAD", "P_BAKERY"})
	eqOrder(t, "ABL-NoDecay", ids(nr), []string{"P_BAKERY", "P_SALAD"})
	if st != "USER_ACTIVE" {
		t.Errorf("status %s", st)
	}
	a, n := byID(ac), byID(nr)
	near(t, "S_pref salad", a["P_SALAD"].SPref, 0.9392759393065853)
	near(t, "S_pref bakery", a["P_BAKERY"].SPref, 0.3431628036948819)
	near(t, "nodecay S_pref salad", n["P_SALAD"].SPref, 0.3511234415883917)
	near(t, "nodecay S_pref bakery", n["P_BAKERY"].SPref, 0.9363291775690445)
	near(t, "S_final salad", a["P_SALAD"].SFinal, 0.629651770091592)
	near(t, "S_base", a["P_SALAD"].SBase, 0.46746768145516704)
}
