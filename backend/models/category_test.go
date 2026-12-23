package models

import "testing"

func TestNormalizeCategory_Table(t *testing.T) {
	cases := []struct {
		raw  string
		want string
	}{
		// kanonik
		{"Makanan Siap Saji", "Makanan Siap Saji"},
		{"Bakery & Roti", "Bakery & Roti"},
		{"Minuman & Bowl", "Minuman & Bowl"},
		{"Sandwich & Wrap", "Sandwich & Wrap"},
		{"Pizza & Pasta", "Pizza & Pasta"},
		{"Makanan Sehat", "Makanan Sehat"},
		{"Kue & Pastri", "Kue & Pastri"},
		{"Snack & Camilan", "Snack & Camilan"},
		// alias §5
		{"Nasi", "Makanan Siap Saji"},
		{"Resto", "Makanan Siap Saji"},
		{"Catering", "Makanan Siap Saji"},
		{"Makanan Berat", "Makanan Siap Saji"},
		{"Mixed / Campuran", "Makanan Siap Saji"},
		{"Vegan", "Makanan Sehat"},
		{"Minuman", "Minuman & Bowl"},
		{"Drinks", "Minuman & Bowl"},
		{"Cafe", "Minuman & Bowl"},
		{"Bakery", "Bakery & Roti"},
		{"Bakeri & Roti", "Bakery & Roti"},
		{"Bakery & Pastry", "Bakery & Roti"},
		{"Kue & Pastry", "Kue & Pastri"},
		{"Snack", "Snack & Camilan"},
		{"Snacks", "Snack & Camilan"},
		{"Dessert", "Snack & Camilan"},
		// variasi huruf & spasi
		{"  makanan siap saji  ", "Makanan Siap Saji"},
		{"BAKERY & ROTI", "Bakery & Roti"},
		{"bAkErY", "Bakery & Roti"},
		{"Kue  &   Pastri", "Kue & Pastri"},
		{"\tmixed /  campuran\n", "Makanan Siap Saji"},
		{"dessert ", "Snack & Camilan"},
	}
	for _, tc := range cases {
		got, ok := NormalizeCategory(tc.raw)
		if !ok || got != tc.want {
			t.Errorf("NormalizeCategory(%q) = (%q, %v), want (%q, true)", tc.raw, got, ok, tc.want)
		}
	}
}

func TestNormalizeCategory_Unknown(t *testing.T) {
	for _, raw := range []string{"", "   ", "UMKM", "Fruits", "Semua", "donasi", "Mixed/Campuran", "Bakery &", "Kue"} {
		if got, ok := NormalizeCategory(raw); ok || got != "" {
			t.Errorf("NormalizeCategory(%q) = (%q, %v), want (\"\", false)", raw, got, ok)
		}
	}
}

func TestCanonicalCategories_OrderAndCoverage(t *testing.T) {
	want := []string{"Makanan Siap Saji", "Bakery & Roti", "Minuman & Bowl", "Sandwich & Wrap", "Pizza & Pasta", "Makanan Sehat", "Kue & Pastri", "Snack & Camilan"}
	if len(CanonicalCategories) != len(want) {
		t.Fatalf("got %d canonical categories, want %d", len(CanonicalCategories), len(want))
	}
	for i, c := range want {
		if CanonicalCategories[i] != c {
			t.Fatalf("CanonicalCategories[%d] = %q, want %q", i, CanonicalCategories[i], c)
		}
		if got, ok := NormalizeCategory(c); !ok || got != c {
			t.Fatalf("kanonik %q tidak menormalisasi ke dirinya sendiri", c)
		}
		if _, ok := categoryCluster[c]; !ok {
			t.Fatalf("kanonik %q tidak punya klaster", c)
		}
	}
	for alias, canon := range categoryLookup {
		if _, ok := categoryCluster[canon]; !ok {
			t.Fatalf("alias %q menunjuk ke %q yang bukan kanonik", alias, canon)
		}
	}
}

func TestClusterOf(t *testing.T) {
	// Nama klaster = key H_cat di services/acmfr (lihat horizonYelp di stress_test.go).
	cases := []struct {
		raw  string
		want string
	}{
		{"Makanan Siap Saji", "Main Course / Staples"},
		{"Sandwich & Wrap", "Main Course / Staples"},
		{"Pizza & Pasta", "Main Course / Staples"},
		{"Makanan Sehat", "Healthy Food & Salad"},
		{"Minuman & Bowl", "Beverage"},
		{"Bakery & Roti", "Bakery & Pastry"},
		{"Kue & Pastri", "Bakery & Pastry"},
		{"Snack & Camilan", "Dessert & Snack"},
		// lewat alias
		{"vegan", "Healthy Food & Salad"},
		{"Cafe", "Beverage"},
		{"Kue & Pastry", "Bakery & Pastry"},
		{"dessert", "Dessert & Snack"},
		// tak dikenal -> fallback
		{"", "Main Course / Staples"},
		{"Fruits", "Main Course / Staples"},
		{"UMKM", "Main Course / Staples"},
	}
	for _, tc := range cases {
		if got := ClusterOf(tc.raw); got != tc.want {
			t.Errorf("ClusterOf(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}
