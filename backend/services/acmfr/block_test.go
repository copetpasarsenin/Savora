package acmfr

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// Satu produk per kode blokir + satu yang lolos; OnBlock tidak boleh mengubah hasil Rank.
func TestOnBlockCodes(t *testing.T) {
	const mc = "Main Course / Staples"
	ss := sellerMap(
		seller("S_OK", "Bandung", -6.90, 107.60, "AMAN", 4.5, 20, 10, 9),
		seller("S_JKT", "Jakarta", -6.20, 106.80, "AMAN", 4.5, 20, 10, 9),
		seller("S_GAWAT", "Bandung", -6.90, 107.60, "GAWAT", 5.0, 20, 10, 10),
		seller("S_FAR", "Bandung", -7.20, 107.90, "AMAN", 4.5, 20, 10, 9),
		seller("S_BAD", "Bandung", -6.90, 107.60, "AMAN", 1.2, 30, 10, 2),
	)
	ps := []Product{
		product("P_OK", "S_OK", mc, 1, 5, 10, 3.0, 4.5, 10, 20000, 10000, catVec(0)),
		product("P_CITY", "S_JKT", mc, 1, 5, 10, 3.0, 4.5, 10, 20000, 10000, catVec(0)),
		product("P_GAWAT", "S_GAWAT", mc, 1, 5, 10, 3.0, 5.0, 10, 20000, 10000, catVec(0)),
		product("P_OFF", "S_OK", mc, 0, 5, 10, 3.0, 4.5, 10, 20000, 10000, catVec(0)),
		product("P_EMPTY", "S_OK", mc, 1, 0, 10, 3.0, 4.5, 10, 20000, 10000, catVec(0)),
		product("P_FAR", "S_FAR", mc, 1, 5, 10, 3.0, 4.5, 10, 20000, 10000, catVec(0)),
		product("P_LATE", "S_OK", mc, 1, 5, 10, 0.1, 4.5, 10, 20000, 10000, catVec(0)),
		product("P_BAD", "S_BAD", mc, 1, 5, 10, 3.0, 1.0, 10, 20000, 10000, catVec(0)),
	}
	ctx := query("u", "Bandung", -6.90, 107.60, 0, 0)
	cfg := DefaultConfig()

	plainR, plainA, plainSt := mustRank(t, ctx, ps, ss, cfg, DefaultOptions())
	got := map[string]string{}
	opts := DefaultOptions()
	opts.OnBlock = func(id, code string) { got[id] = code }
	r, a, st := mustRank(t, ctx, ps, ss, cfg, opts)
	if !reflect.DeepEqual(r, plainR) || a != plainA || st != plainSt {
		t.Fatalf("OnBlock mengubah hasil Rank")
	}
	want := map[string]string{
		"P_CITY": BlockCity, "P_GAWAT": BlockGawat, "P_OFF": BlockInactive, "P_EMPTY": BlockNoStock,
		"P_FAR": BlockRadius, "P_LATE": BlockDeadline, "P_BAD": BlockLowQuality,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("kode blokir = %v, want %v", got, want)
	}
	if len(r) != 1 || r[0].ProductID != "P_OK" || a.BlockedL1 != 6 || a.LowQualityBlocked != 1 {
		t.Errorf("hasil %v audit %+v", ids(r), a)
	}
}

// Di semua fixture golden: jumlah kode = hitungan audit, dan hasil sama dengan tanpa OnBlock.
func TestOnBlockMatchesAuditGolden(t *testing.T) {
	files, _ := filepath.Glob("testdata/golden_seed*.json")
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var g goldenFile
		if err := json.Unmarshal(raw, &g); err != nil {
			t.Fatal(err)
		}
		sellers := map[string]Seller{}
		for _, s := range g.Sellers {
			sellers[s.SellerID] = s
		}
		for _, c := range g.Cases {
			opts := DefaultOptions()
			if err := json.Unmarshal(c.Options, &opts); err != nil {
				t.Fatal(err)
			}
			plain, _, _, _ := Rank(c.Ctx, g.Products, sellers, g.Priors, c.Cfg, opts)
			l1, lq := 0, 0
			opts.OnBlock = func(_, code string) {
				if code == BlockLowQuality {
					lq++
				} else {
					l1++
				}
			}
			got, audit, _, err := Rank(c.Ctx, g.Products, sellers, g.Priors, c.Cfg, opts)
			if err != nil {
				t.Fatal(err)
			}
			if l1 != audit.BlockedL1 || lq != audit.LowQualityBlocked || !reflect.DeepEqual(got, plain) {
				t.Errorf("%s %s: kode L1=%d LQ=%d, audit %+v", filepath.Base(f), c.ID, l1, lq, audit)
			}
		}
	}
}
