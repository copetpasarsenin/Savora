package models

import (
	"errors"
	"slices"
	"strings"
)

// AllowedAllergens = ALLERGEN_OPTIONS di frontend/src/lib/constants.js dan CHECK di migrations/allergens_up.sql.
var AllowedAllergens = []string{"Telur", "Susu", "Seafood", "Kacang", "Kedelai", "Lainnya"}

var ErrAllergenInvalid = errors.New("Alergen tidak valid atau duplikat. Pilih dari: " + strings.Join(AllowedAllergens, ", "))

// ValidateAllergens: tiap nilai harus persis salah satu AllowedAllergens dan tidak berulang.
// Kosong/nil sah. Hasil tidak pernah nil, jadi [] tersimpan sebagai array kosong.
func ValidateAllergens(raw []string) ([]string, error) {
	out := make([]string, 0, len(raw))
	for _, a := range raw {
		if !slices.Contains(AllowedAllergens, a) || slices.Contains(out, a) {
			return nil, ErrAllergenInvalid
		}
		out = append(out, a)
	}
	return out, nil
}
