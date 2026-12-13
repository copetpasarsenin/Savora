package models

import (
	"errors"
	"reflect"
	"testing"
)

func TestValidateAllergens(t *testing.T) {
	for _, c := range []struct {
		raw  []string
		want []string
		ok   bool
	}{
		{nil, []string{}, true},
		{[]string{}, []string{}, true},
		{[]string{"Telur", "Lainnya"}, []string{"Telur", "Lainnya"}, true},
		{AllowedAllergens, AllowedAllergens, true},
		{[]string{"Telur", "Telur"}, nil, false}, // duplikat
		{[]string{"telur"}, nil, false},          // harus persis, sama dengan CHECK DB
		{[]string{" Susu"}, nil, false},
		{[]string{""}, nil, false},
		{[]string{"Gluten"}, nil, false},
	} {
		got, err := ValidateAllergens(c.raw)
		if c.ok && (err != nil || got == nil || !reflect.DeepEqual(got, c.want)) {
			t.Errorf("ValidateAllergens(%q) = %q, %v; mau %q", c.raw, got, err, c.want)
		}
		if !c.ok && !errors.Is(err, ErrAllergenInvalid) {
			t.Errorf("ValidateAllergens(%q) err = %v; mau ErrAllergenInvalid", c.raw, err)
		}
	}
}
