package models

import "strings"

// CanonicalCategories = kategori form produk, urutan sama dengan dropdown frontend.
var CanonicalCategories = []string{
	"Makanan Siap Saji",
	"Bakery & Roti",
	"Minuman & Bowl",
	"Sandwich & Wrap",
	"Pizza & Pasta",
	"Makanan Sehat",
	"Kue & Pastri",
	"Snack & Camilan",
}

// clusterMainCourse juga klaster untuk kategori tak dikenal (H paling pendek = paling aman).
const clusterMainCourse = "Main Course / Staples"

// categoryCluster: kanonik -> klaster AC-MFR. Nilai harus sama persis dengan key H_cat (Priors.HCat).
var categoryCluster = map[string]string{
	"Makanan Siap Saji": clusterMainCourse,
	"Sandwich & Wrap":   clusterMainCourse,
	"Pizza & Pasta":     clusterMainCourse,
	"Makanan Sehat":     "Healthy Food & Salad",
	"Minuman & Bowl":    "Beverage",
	"Bakery & Roti":     "Bakery & Pastry",
	"Kue & Pastri":      "Bakery & Pastry",
	"Snack & Camilan":   "Dessert & Snack",
}

// categoryLookup: bentuk ternormalisasi (huruf kecil, spasi dirapatkan) -> kanonik.
// Alias sesuai tabel §5 USULAN_INTEGRASI_ACMFR_2026-12-09.
var categoryLookup = map[string]string{
	"makanan siap saji": "Makanan Siap Saji",
	"nasi":              "Makanan Siap Saji",
	"resto":             "Makanan Siap Saji",
	"catering":          "Makanan Siap Saji",
	"makanan berat":     "Makanan Siap Saji",
	"mixed / campuran":  "Makanan Siap Saji",
	"sandwich & wrap":   "Sandwich & Wrap",
	"pizza & pasta":     "Pizza & Pasta",
	"makanan sehat":     "Makanan Sehat",
	"vegan":             "Makanan Sehat",
	"minuman & bowl":    "Minuman & Bowl",
	"minuman":           "Minuman & Bowl",
	"drinks":            "Minuman & Bowl",
	"cafe":              "Minuman & Bowl",
	"bakery & roti":     "Bakery & Roti",
	"bakery":            "Bakery & Roti",
	"bakeri & roti":     "Bakery & Roti",
	"bakery & pastry":   "Bakery & Roti",
	"kue & pastri":      "Kue & Pastri",
	"kue & pastry":      "Kue & Pastri",
	"snack & camilan":   "Snack & Camilan",
	"snack":             "Snack & Camilan",
	"snacks":            "Snack & Camilan",
	"dessert":           "Snack & Camilan",
}

// NormalizeCategory memetakan kategori mentah (kanonik atau alias; case-insensitive,
// spasi diabaikan di tepi dan dirapatkan di tengah) ke kategori kanonik.
func NormalizeCategory(raw string) (string, bool) {
	c, ok := categoryLookup[strings.Join(strings.Fields(strings.ToLower(raw)), " ")]
	return c, ok
}

// ClusterOf mengembalikan klaster AC-MFR untuk kategori mentah; tak dikenal -> Main Course / Staples.
func ClusterOf(raw string) string {
	if c, ok := NormalizeCategory(raw); ok {
		return categoryCluster[c]
	}
	return clusterMainCourse
}
