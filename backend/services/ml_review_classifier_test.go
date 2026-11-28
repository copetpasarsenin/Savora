package services

import (
	"math"
	"reflect"
	"testing"

	"github.com/saveplate/backend/models"
)

func TestMLReviewClassifier_TokenizeWithNegation(t *testing.T) {
	got := tokenizeWithNegation("makanan tidak basi, enak", 2)
	want := []string{"makanan", "tidak", "neg_basi", "enak"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("tokenizeWithNegation mismatch: got %v, want %v", got, want)
	}

	gotContrast := tokenizeWithNegation("tidak enak tapi basi", 2)
	wantContrast := []string{"tidak", "neg_enak", "tapi", "basi"}
	if !reflect.DeepEqual(gotContrast, wantContrast) {
		t.Fatalf("contrast reset mismatch: got %v, want %v", gotContrast, wantContrast)
	}

	gotFiller := tokenizeWithNegation("tdk ada yg busuk", 2)
	wantFiller := []string{"tdk", "ada", "yg", "neg_busuk"}
	if !reflect.DeepEqual(gotFiller, wantFiller) {
		t.Fatalf("filler negation mismatch: got %v, want %v", gotFiller, wantFiller)
	}
}

func TestMLReviewClassifier_PythonParityAndPredictions(t *testing.T) {
	clf, err := NewMLReviewClassifier()
	if err != nil {
		t.Fatalf("NewMLReviewClassifier failed: %v", err)
	}

	cases := []struct {
		name         string
		text         string
		wantLevel    string
		wantLLMCheck bool
		wantProbs    map[string]float64
	}{
		{
			name:         "negated_basi_and_long_expiry_is_aman",
			text:         "makanan tidak basi, expired masih lama dan hangat",
			wantLevel:    models.KeywordAman,
			wantLLMCheck: true, // confidence ~0.46 < 0.70 -> flagged for LLM check
			wantProbs:    map[string]float64{"AMAN": 0.459806, "GAWAT": 0.242381, "WARNING": 0.297813},
		},
		{
			name:         "rotten_eggs_is_gawat",
			text:         "telor busuk semua bau tidak enak dan berlendir",
			wantLevel:    models.KeywordGawat,
			wantLLMCheck: true,
			wantProbs:    map[string]float64{"AMAN": 0.000059, "GAWAT": 0.967940, "WARNING": 0.032002},
		},
		{
			name:         "leaking_cold_is_warning",
			text:         "kemasan bocor dan nasi sudah dingin sekali",
			wantLevel:    models.KeywordWarning,
			wantLLMCheck: false,
			wantProbs:    map[string]float64{"AMAN": 0.073229, "GAWAT": 0.009870, "WARNING": 0.916901},
		},
		{
			name:         "positive_review_is_aman",
			text:         "produk mantap segar enak banget recommended",
			wantLevel:    models.KeywordAman,
			wantLLMCheck: false,
			wantProbs:    map[string]float64{"AMAN": 0.999183, "GAWAT": 0.000230, "WARNING": 0.000587},
		},
		{
			name:         "contrast_resets_negation_is_gawat",
			text:         "tidak enak tapi basi",
			wantLevel:    models.KeywordGawat,
			wantLLMCheck: true,
			wantProbs:    map[string]float64{"AMAN": 0.000301, "GAWAT": 0.970880, "WARNING": 0.028819},
		},
		{
			name:         "empty_text_safe",
			text:         "",
			wantLevel:    models.KeywordAman,
			wantLLMCheck: false,
			wantProbs:    map[string]float64{"AMAN": 0.875390, "GAWAT": 0.006481, "WARNING": 0.118130},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pred := clf.PredictText(tc.text)
			if pred.Level != tc.wantLevel {
				t.Errorf("level = %s, want %s (probs=%v, top=%v)", pred.Level, tc.wantLevel, pred.Probabilities, pred.TopTerms)
			}
			if pred.NeedsLLMCheck != tc.wantLLMCheck {
				t.Errorf("NeedsLLMCheck = %v, want %v (conf=%.4f)", pred.NeedsLLMCheck, tc.wantLLMCheck, pred.Confidence)
			}
			for cls, wantP := range tc.wantProbs {
				gotP := pred.Probabilities[cls]
				if math.Abs(gotP-wantP) > 1e-4 {
					t.Errorf("prob[%s] = %.6f, want %.6f", cls, gotP, wantP)
				}
			}
		})
	}
}

func TestMLReviewClassifier_ClassifyKeywordsNegation(t *testing.T) {
	clf, err := NewMLReviewClassifier()
	if err != nil {
		t.Fatalf("NewMLReviewClassifier failed: %v", err)
	}

	got := clf.ClassifyKeywords([]string{"tidak basi", "telor busuk", "segar"})
	if got["tidak basi"] != models.KeywordAman {
		t.Errorf("expected 'tidak basi' -> AMAN, got %q", got["tidak basi"])
	}
	if got["telor busuk"] != models.KeywordGawat {
		t.Errorf("expected 'telor busuk' -> GAWAT, got %q", got["telor busuk"])
	}
	if got["segar"] != models.KeywordAman {
		t.Errorf("expected 'segar' -> AMAN, got %q", got["segar"])
	}
}
