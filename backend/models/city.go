package models

import "strings"

// SupportedCities = kota yang dilayani (gate kota AC-MFR). Urutan = urutan dropdown.
var SupportedCities = []string{"Bandung", "Cimahi"}

// cityLookup: bentuk ternormalisasi (huruf kecil, spasi dirapatkan) -> kanonik.
var cityLookup = map[string]string{
	"bandung":      "Bandung",
	"kota bandung": "Bandung",
	"cimahi":       "Cimahi",
	"kota cimahi":  "Cimahi",
}

// NormalizeCity memetakan nama kota mentah (case-insensitive, spasi diabaikan di tepi
// dan dirapatkan di tengah, alias "Kota X") ke kota kanonik.
func NormalizeCity(raw string) (string, bool) {
	c, ok := cityLookup[strings.Join(strings.Fields(strings.ToLower(raw)), " ")]
	return c, ok
}
