package handlers

import (
	"testing"

	"github.com/saveplate/backend/models"
)

// Penjual A: users.id=100, umkm_profiles.id=7. Penjual B: users.id=7, umkm_profiles.id=3.
// profil.id A == users.id B, jadi map lama (dua ruang ID) bisa menempelkan GAWAT A ke B.
var (
	profA = models.UMKMProfile{ID: 7, UserID: 100, NamaBisnis: "Toko A"}
	profB = models.UMKMProfile{ID: 3, UserID: 7, NamaBisnis: "Toko B"}
)

func TestBuildUMKMSafetyMap_IDCollision(t *testing.T) {
	cases := []struct {
		name   string
		scores []models.KeywordScore
		want   map[uint]string
	}{
		{
			name:   "GAWAT A tidak menempel ke B yang belum punya skor",
			scores: []models.KeywordScore{{UmkmID: 7, Umkm: profA, SafetyLevel: models.KeywordGawat}},
			want:   map[uint]string{100: models.KeywordGawat},
		},
		{
			name: "A GAWAT lalu B AMAN",
			scores: []models.KeywordScore{
				{UmkmID: 7, Umkm: profA, SafetyLevel: models.KeywordGawat},
				{UmkmID: 3, Umkm: profB, SafetyLevel: models.KeywordAman},
			},
			want: map[uint]string{100: models.KeywordGawat, 7: models.KeywordAman},
		},
		{
			name: "B AMAN lalu A GAWAT (urutan tidak berpengaruh)",
			scores: []models.KeywordScore{
				{UmkmID: 3, Umkm: profB, SafetyLevel: models.KeywordAman},
				{UmkmID: 7, Umkm: profA, SafetyLevel: models.KeywordGawat},
			},
			want: map[uint]string{100: models.KeywordGawat, 7: models.KeywordAman},
		},
		{
			name: "B GAWAT tidak menempel ke A",
			scores: []models.KeywordScore{
				{UmkmID: 7, Umkm: profA, SafetyLevel: models.KeywordAman},
				{UmkmID: 3, Umkm: profB, SafetyLevel: models.KeywordGawat},
			},
			want: map[uint]string{100: models.KeywordAman, 7: models.KeywordGawat},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, orphans := buildUMKMSafetyMap(tc.scores)
			if orphans != 0 {
				t.Fatalf("orphans = %d, want 0", orphans)
			}
			assertStringMap(t, got, tc.want)
		})
	}
}

func TestBuildUMKMSafetyMap_OrphanRowsSkippedAndCounted(t *testing.T) {
	scores := []models.KeywordScore{
		// Baris lama hasil fallback users.id: tidak ada profil dengan id=7 di preload.
		{UmkmID: 7, SafetyLevel: models.KeywordGawat},
		{UmkmID: 999, SafetyLevel: ""},
		{UmkmID: 3, Umkm: profB, SafetyLevel: models.KeywordWarning},
		{UmkmID: 7, Umkm: profA, SafetyLevel: "  "},
	}
	got, orphans := buildUMKMSafetyMap(scores)
	if orphans != 2 {
		t.Fatalf("orphans = %d, want 2", orphans)
	}
	assertStringMap(t, got, map[uint]string{7: models.KeywordWarning})
}

func TestBuildUMKMNameMap_KeyedByUserIDOnly(t *testing.T) {
	got := buildUMKMNameMap([]models.UMKMProfile{profA, profB, {ID: 9, UserID: 0, NamaBisnis: "Tanpa User"}, {ID: 10, UserID: 55, NamaBisnis: " "}})
	assertStringMap(t, got, map[uint]string{100: "Toko A", 7: "Toko B"})
}

func assertStringMap(t *testing.T, got, want map[uint]string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("key %d: got %q, want %q (full: %v)", k, got[k], v, got)
		}
	}
}

func TestCategoryForUpdate(t *testing.T) {
	cases := []struct {
		name, sent, stored, want string
		ok                       bool
	}{
		{"tidak dikirim = tidak diubah", "", "Kategori Lama Aneh", "", true},
		{"spasi saja = tidak diubah", "   ", "Nasi", "", true},
		{"alias dinormalisasi", " nasi ", "Nasi", "Makanan Siap Saji", true},
		{"ganti ke kanonik", "Kue & Pastri", "Bakery & Roti", "Kue & Pastri", true},
		{"produk lama tak dikenal, dikirim ulang apa adanya", "Kategori Lama Aneh", "Kategori Lama Aneh", "Kategori Lama Aneh", true},
		{"produk lama tak dikenal, beda huruf/spasi", " kategori lama ANEH ", "Kategori Lama Aneh", "Kategori Lama Aneh", true},
		{"produk lama tak dikenal pindah ke kanonik", "Makanan Sehat", "Kategori Lama Aneh", "Makanan Sehat", true},
		{"nilai baru tak dikenal ditolak", "Fruits", "Bakery & Roti", "", false},
		{"nilai baru tak dikenal ditolak walau lama juga tak dikenal", "UMKM", "Kategori Lama Aneh", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := categoryForUpdate(tc.sent, tc.stored)
			if got != tc.want || ok != tc.ok {
				t.Fatalf("categoryForUpdate(%q, %q) = (%q, %v), want (%q, %v)", tc.sent, tc.stored, got, ok, tc.want, tc.ok)
			}
		})
	}
}
