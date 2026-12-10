package services

import (
	"strings"

	"github.com/saveplate/backend/models"
)

// Kamus keyword sesuai PRD 12.7
var (
	keywordAman = []string{
		"enak", "segar", "fresh", "hangat", "bersih", "layak", "sesuai deskripsi",
		"lezat", "nikmat", "mantap", "oke", "recommended", "porsi pas", "worth it",
	}
	keywordWarning = []string{
		"kurang segar", "dingin", "keras", "agak asam", "bau kurang sedap",
		"kemasan rusak", "porsi kurang", "kurang hangat", "agak lembek",
	}
	keywordGawat = []string{
		"basi", "bau busuk", "berjamur", "berlendir", "sakit perut", "keracunan",
		"busuk", "mual", "diare", "tidak layak", "berbahaya",
	}
)

// ClassifyKeyword mengklasifikasikan keyword tunggal ke level (Aman/Warning/Gawat)
// Sesuai PRD 12.7: case-insensitive, substring match
func ClassifyKeyword(keyword string) string {
	keywordLower := strings.ToLower(strings.TrimSpace(keyword))
	
	// Check Gawat first (highest priority)
	for _, gawat := range keywordGawat {
		if strings.Contains(keywordLower, gawat) {
			return "Gawat"
		}
	}
	
	// Check Warning
	for _, warning := range keywordWarning {
		if strings.Contains(keywordLower, warning) {
			return "Warning"
		}
	}
	
	// Check Aman
	for _, aman := range keywordAman {
		if strings.Contains(keywordLower, aman) {
			return "Aman"
		}
	}
	
	// Keyword tidak dikenali - dikategorikan Unknown (tidak mempengaruhi badge)
	return "Unknown"
}

// ClassifyKeywords mengklasifikasikan array keyword dari free-text review
func ClassifyKeywords(keywords []string) []models.ReviewKeyword {
	var result []models.ReviewKeyword
	
	for _, kw := range keywords {
		level := ClassifyKeyword(kw)
		if level != "Unknown" { // Only save recognized keywords
			result = append(result, models.ReviewKeyword{
				Keyword: strings.TrimSpace(kw),
				Level:   level,
			})
		}
	}
	
	return result
}
