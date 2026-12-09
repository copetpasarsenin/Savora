package acmfr

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
)

// Golden fixtures come from Docs/juita_alia/experiments/src/export_golden_go.py
// (synthetic catalogs, no Yelp/Amazon data). Regenerate with:
//   cd Docs/juita_alia/experiments/src && ../.venv/bin/python export_golden_go.py

type goldenFile struct {
	Seed     int       `json:"seed"`
	Priors   Priors    `json:"priors"`
	Sellers  []Seller  `json:"sellers"`
	Products []Product `json:"products"`
	Cases    []struct {
		ID       string          `json:"id"`
		Ctx      QueryContext    `json:"ctx"`
		Cfg      Config          `json:"cfg"`
		Options  json.RawMessage `json:"options"`
		Expected struct {
			Items      []RankedItem `json:"items"`
			Audit      AuditCounts  `json:"audit"`
			UserStatus string       `json:"user_status"`
		} `json:"expected"`
	} `json:"cases"`
}

func TestGoldenParity(t *testing.T) {
	files, err := filepath.Glob("testdata/golden_seed*.json")
	if err != nil || len(files) < 5 {
		t.Fatalf("need >= 5 golden fixtures, found %d (err %v)", len(files), err)
	}
	total := 0
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var g goldenFile
		if err := json.Unmarshal(raw, &g); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		sellers := map[string]Seller{}
		for _, s := range g.Sellers {
			sellers[s.SellerID] = s
		}
		for _, c := range g.Cases {
			opts := DefaultOptions()
			if err := json.Unmarshal(c.Options, &opts); err != nil {
				t.Fatalf("%s %s: %v", f, c.ID, err)
			}
			got, audit, status, err := Rank(c.Ctx, g.Products, sellers, g.Priors, c.Cfg, opts)
			if err != nil {
				t.Fatalf("%s %s: %v", f, c.ID, err)
			}
			name := filepath.Base(f) + " " + c.ID
			want := c.Expected
			if status != want.UserStatus || audit != want.Audit {
				t.Errorf("%s: status/audit = %s %+v, want %s %+v", name, status, audit, want.UserStatus, want.Audit)
			}
			if !slices.Equal(ids(got), ids(want.Items)) {
				t.Errorf("%s: order\n got  %v\n want %v", name, ids(got), ids(want.Items))
				continue
			}
			for i, w := range want.Items {
				compareItem(t, name, got[i], w)
			}
			total += len(want.Items)
		}
	}
	t.Logf("%d fixture files, %d ranked items compared at |d| <= %g", len(files), total, parityTol)
}

func compareItem(t *testing.T, name string, g, w RankedItem) {
	t.Helper()
	pre := name + " " + w.ProductID + "."
	for _, f := range []struct {
		n    string
		g, w float64
	}{
		{"S_final", g.SFinal, w.SFinal}, {"S_base", g.SBase, w.SBase}, {"S_rep", g.SRep, w.SRep},
		{"S_urg", g.SUrg, w.SUrg}, {"S_prox", g.SProx, w.SProx}, {"S_pref", g.SPref, w.SPref},
		{"R_hat_i", g.RHatI, w.RHatI}, {"EPP_hat_s", g.EPPHatS, w.EPPHatS}, {"d_us", g.DUs, w.DUs},
	} {
		near(t, pre+f.n, f.g, f.w)
	}
	// P_curr is in rupiah (~1e4); 1 ulp there is ~3.6e-12, so its 1e-12 bound is relative.
	if math.Abs(g.PCurr-w.PCurr) > parityTol*math.Max(1, math.Abs(w.PCurr)) {
		t.Errorf("%sP_curr = %.17g, want %.17g", pre, g.PCurr, w.PCurr)
	}
	if g.SellerID != w.SellerID || g.UrgencyLevel != w.UrgencyLevel || g.ReviewFlag != w.ReviewFlag ||
		!slices.Equal(g.StatusFlags, w.StatusFlags) {
		t.Errorf("%s: labels got (%s %s %s %v) want (%s %s %s %v)", pre, g.SellerID, g.UrgencyLevel, g.ReviewFlag,
			g.StatusFlags, w.SellerID, w.UrgencyLevel, w.ReviewFlag, w.StatusFlags)
	}
}

// TestGoldenSortParity checks SortWithTieTolerance alone against sort_with_tie_tolerance on
// hand-built near-tie chains (S_final steps of 3e-10..2e-9), where anchor-based clustering
// and the 1e-9 tolerance decide the order.
func TestGoldenSortParity(t *testing.T) {
	raw, err := os.ReadFile("testdata/golden_sort.json")
	if err != nil {
		t.Fatal(err)
	}
	var g struct {
		TieTol float64 `json:"tie_tol"`
		Cases  []struct {
			Items         []RankedItem `json:"items"`
			ExpectedOrder []int        `json:"expected_order"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &g); err != nil {
		t.Fatal(err)
	}
	for ci, c := range g.Cases {
		for i := range c.Items {
			c.Items[i].SellerID = strconv.Itoa(i) // carries the input position through the sort
		}
		got := SortWithTieTolerance(c.Items, g.TieTol)
		order := make([]int, len(got))
		for i, it := range got {
			order[i], _ = strconv.Atoi(it.SellerID)
		}
		if !slices.Equal(order, c.ExpectedOrder) {
			t.Errorf("sort case %d: order %v, want %v", ci, order, c.ExpectedOrder)
		}
	}
}
