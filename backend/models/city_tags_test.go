package models

import (
	"reflect"
	"testing"
)

func TestNormalizeCity(t *testing.T) {
	cases := []struct {
		raw, want string
		ok        bool
	}{
		{"Bandung", "Bandung", true},
		{"  bandung ", "Bandung", true},
		{"BANDUNG", "Bandung", true},
		{"Kota Bandung", "Bandung", true},
		{"kota   BANDUNG", "Bandung", true},
		{"Cimahi", "Cimahi", true},
		{"Kota Cimahi", "Cimahi", true},
		{"", "", false},
		{"   ", "", false},
		{"Jakarta", "", false},
		{"Kabupaten Bandung", "", false},
		{"Bandung Barat", "", false},
	}
	for _, tc := range cases {
		got, ok := NormalizeCity(tc.raw)
		if got != tc.want || ok != tc.ok {
			t.Errorf("NormalizeCity(%q) = (%q, %v), want (%q, %v)", tc.raw, got, ok, tc.want, tc.ok)
		}
	}
}

func TestSupportedCitiesAllNormalizeToThemselves(t *testing.T) {
	for _, c := range SupportedCities {
		if got, ok := NormalizeCity(c); !ok || got != c {
			t.Errorf("NormalizeCity(%q) = (%q, %v)", c, got, ok)
		}
	}
}

func TestNormalizeTags(t *testing.T) {
	cases := []struct {
		name    string
		raw     []string
		want    []string
		wantErr bool
	}{
		{"nil -> kosong non-nil", nil, []string{}, false},
		{"kanonik apa adanya", []string{"Halal", "Pedas"}, []string{"Halal", "Pedas"}, false},
		{"trim + beda huruf", []string{" halal ", "GLUTEN  free"}, []string{"Halal", "Gluten Free"}, false},
		{"dedupe, urutan kemunculan pertama", []string{"Vegan", "halal", "VEGAN", "Halal"}, []string{"Vegan", "Halal"}, false},
		{"string kosong diabaikan", []string{"", "  ", "Organik"}, []string{"Organik"}, false},
		{"semua 6 tag", AllowedProductTags, AllowedProductTags, false},
		{"tak dikenal ditolak", []string{"Halal", "Keto"}, nil, true},
		{"mirip tapi tak dikenal", []string{"Glutenfree"}, nil, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := NormalizeTags(tc.raw)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if !tc.wantErr && (got == nil || !reflect.DeepEqual(got, tc.want)) {
				t.Fatalf("got %#v, want %#v", got, tc.want)
			}
		})
	}
}
