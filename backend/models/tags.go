package models

import (
	"errors"
	"strings"
)

// AllowedProductTags = PRODUCT_TAGS di frontend/src/app/produk/tambah/page.js (urutan sama).
var AllowedProductTags = []string{"Halal", "Vegetarian", "Gluten Free", "Pedas", "Vegan", "Organik"}

// NormalizeTags merapikan tag (trim, case-insensitive ke bentuk kanonik, dedupe dengan urutan
// kemunculan pertama). Tag kosong diabaikan; tag tak dikenal -> error. Hasil tidak pernah nil.
func NormalizeTags(raw []string) ([]string, error) {
	out := []string{}
	seen := map[string]bool{}
	for _, r := range raw {
		key := strings.Join(strings.Fields(strings.ToLower(r)), " ")
		if key == "" {
			continue
		}
		canon := ""
		for _, t := range AllowedProductTags {
			if strings.ToLower(t) == key {
				canon = t
				break
			}
		}
		if canon == "" {
			return nil, errors.New("Tag tidak valid: " + strings.TrimSpace(r) + ". Pilih dari: " + strings.Join(AllowedProductTags, ", "))
		}
		if !seen[canon] {
			seen[canon] = true
			out = append(out, canon)
		}
	}
	return out, nil
}
