package services

import (
	"math"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/saveplate/backend/models"
	"github.com/saveplate/backend/services/acmfr"
)

const (
	foodScoreDecayExponent = 0.65
	defaultRecLimit        = 8
	maxRecLimit            = 30
)

var recTokenRe = regexp.MustCompile(`[a-z0-9]{2,}`)

// RecommendationOptions mengatur parameter perankingan ML #2.
type RecommendationOptions struct {
	Now                time.Time
	Query              string
	Category           string
	ReferenceProductID uint
	HistoryTexts       []string
	SafetyByUMKM       map[uint]string
	Limit              int
}

// RecommendationBreakdown merinci kontribusi tiap komponen skor [0..1].
type RecommendationBreakdown struct {
	ContentSimilarity float64 `json:"content_similarity"`
	UrgencyScore      float64 `json:"urgency_score"`
	DiscountScore     float64 `json:"discount_score"`
	SafetyScore       float64 `json:"safety_score"`
}

// RecommendedProduct menyertakan data produk beserta skor ranking ML #2.
type RecommendedProduct struct {
	models.Product
	MinPrice             *float64                `json:"min_price,omitempty"` // selalu nil: menutupi min_price milik Product
	UmkmName             string                  `json:"umkm_name,omitempty"`
	SmartScore           float64                 `json:"smart_score"`
	ComputedFoodScore    int                     `json:"computed_food_score"`
	SafetyLevel          string                  `json:"safety_level"`
	RecommendationReason string                  `json:"recommendation_reason"`
	ScoreBreakdown       RecommendationBreakdown `json:"score_breakdown"`
	Pricing              acmfr.Price             `json:"pricing"`         // F7: diisi handler lewat PriceProduct, sama untuk semua ranker
	ClosingSoonAt        *time.Time              `json:"closing_soon_at"` // label "Segera berakhir" bila now > nilai ini
}

// InitialFoodScore mengembalikan skor awal terkunci sesuai PRD Section 12.6.
func InitialFoodScore(foodTrustStatus string) (int, bool) {
	switch strings.TrimSpace(foodTrustStatus) {
	case "Fresh":
		return 100, true
	case "Layak Dijual":
		return 85, true
	case "Segera Dijual":
		return 70, true
	default:
		return 0, false
	}
}

// ComputeFoodScore menghitung FoodScore (0..100) dan fraksi sisa masa layak sesuai PRD 12.6.
func ComputeFoodScore(p models.Product, now time.Time) (score int, freshnessFraction float64, eligible bool) {
	if p.Status != models.ProductStatusAktif || p.Stock <= 0 {
		return 0, 0, false
	}
	base, ok := InitialFoodScore(p.FoodTrustStatus)
	if !ok {
		return 0, 0, false
	}

	if p.ProductionTime != nil && p.ExpiresAt != nil {
		total := p.ExpiresAt.Sub(*p.ProductionTime).Seconds()
		remaining := p.ExpiresAt.Sub(now).Seconds()
		if total <= 0 || remaining <= 0 {
			return 0, 0, false
		}
		f := remaining / total
		if f > 1 {
			f = 1
		} else if f < 0 {
			f = 0
		}
		score = int(math.Round(float64(base) * math.Pow(f, foodScoreDecayExponent)))
		return score, f, score > 0
	}

	score = p.FoodScore
	if score <= 0 {
		score = base
	}
	if score > 100 {
		score = 100
	}
	f := float64(score) / float64(base)
	if f > 1 {
		f = 1
	} else if f < 0 {
		f = 0
	}
	return score, f, score > 0
}

// sameCategory membandingkan dua kategori lewat bentuk kanonik (alias "Bakery" = "Bakery & Roti");
// bila salah satu tak dikenal, jatuh ke perbandingan teks case-insensitive.
func sameCategory(a, b string) bool {
	ca, okA := models.NormalizeCategory(a)
	cb, okB := models.NormalizeCategory(b)
	if okA && okB {
		return ca == cb
	}
	return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
}

func productDocumentText(p models.Product) string {
	return strings.TrimSpace(p.Name + " " + p.Category + " " + p.Description)
}

func tokenizeProductText(text string) []string {
	cleaned := strings.ToLower(strings.TrimSpace(text))
	if cleaned == "" {
		return nil
	}
	return recTokenRe.FindAllString(cleaned, -1)
}

func buildIDF(docs [][]string) map[string]float64 {
	n := len(docs)
	df := make(map[string]int)
	for _, tokens := range docs {
		seen := make(map[string]bool, len(tokens))
		for _, tok := range tokens {
			if !seen[tok] {
				seen[tok] = true
				df[tok]++
			}
		}
	}
	idf := make(map[string]float64, len(df))
	for term, count := range df {
		idf[term] = math.Log(float64(1+n)/float64(1+count)) + 1.0
	}
	return idf
}

func vectorizeTokens(tokens []string, idf map[string]float64) map[string]float64 {
	if len(tokens) == 0 {
		return nil
	}
	tf := make(map[string]int, len(tokens))
	for _, tok := range tokens {
		tf[tok]++
	}
	vec := make(map[string]float64, len(tf))
	var sqSum float64
	for term, count := range tf {
		termIDF, ok := idf[term]
		if !ok {
			termIDF = 1.0
		}
		w := (1.0 + math.Log(float64(count))) * termIDF
		vec[term] = w
		sqSum += w * w
	}
	if sqSum > 0 {
		invNorm := 1.0 / math.Sqrt(sqSum)
		for term, w := range vec {
			vec[term] = w * invNorm
		}
	}
	return vec
}

func cosineSimilarity(a, b map[string]float64) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	if len(a) > len(b) {
		a, b = b, a
	}
	var dot float64
	for term, wa := range a {
		if wb, ok := b[term]; ok {
			dot += wa * wb
		}
	}
	if dot < 0 {
		return 0
	}
	if dot > 1 {
		return 1
	}
	return dot
}

func safetyWeight(rawLevel string) (string, float64) {
	switch strings.ToUpper(strings.TrimSpace(rawLevel)) {
	case models.KeywordAman:
		return models.KeywordAman, 1.0
	case models.KeywordWarning:
		return models.KeywordWarning, 0.50
	case models.KeywordGawat:
		return models.KeywordGawat, 0.0
	default:
		return "BELUM_CUKUP_DATA", 0.85
	}
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

func round4(v float64) float64 {
	return math.Round(v*10000) / 10000
}

func buildRecommendationReason(hasContent bool, b RecommendationBreakdown, safety string) string {
	switch {
	case hasContent && b.ContentSimilarity >= 0.25 && b.UrgencyScore >= 0.55:
		return "Cocok dengan preferensi & segera diselamatkan"
	case hasContent && b.ContentSimilarity >= 0.25:
		return "Relevan dengan minat pencarian Anda"
	case safety == models.KeywordGawat:
		return "Prioritas rendah karena peringatan keamanan ulasan"
	case b.UrgencyScore >= 0.65:
		return "Segera diselamatkan sebelum kedaluwarsa"
	case b.DiscountScore >= 0.65 && safety == models.KeywordAman:
		return "Diskon tinggi & reputasi keamanan UMKM Aman"
	case b.DiscountScore >= 0.65:
		return "Diskon hemat tinggi"
	default:
		return "Produk surplus layak & siap pickup"
	}
}

// RankRecommendedProducts memberi skor dan mengurutkan produk surplus berdasarkan
// content-based TF-IDF, urgensi FoodScore, diskon, dan keamanan ulasan ML #1.
func RankRecommendedProducts(candidates []models.Product, opts RecommendationOptions) []RecommendedProduct {
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	limit := opts.Limit
	if limit <= 0 {
		limit = defaultRecLimit
	} else if limit > maxRecLimit {
		limit = maxRecLimit
	}

	// Cari produk referensi sebelum filter kategori agar "produk serupa" lintas kategori tetap punya teks referensi.
	var refTokens []string
	var docTokensList [][]string
	if opts.ReferenceProductID > 0 {
		for _, p := range candidates {
			if p.ID == opts.ReferenceProductID {
				refTokens = tokenizeProductText(productDocumentText(p))
				break
			}
		}
	}

	catFilter := strings.TrimSpace(opts.Category)
	eligibleProducts := make([]models.Product, 0, len(candidates))
	eligibleScores := make([]int, 0, len(candidates))
	eligibleFractions := make([]float64, 0, len(candidates))

	for _, p := range candidates {
		if opts.ReferenceProductID > 0 && p.ID == opts.ReferenceProductID {
			continue
		}
		if catFilter != "" && !sameCategory(p.Category, catFilter) {
			continue
		}
		// Disaring di sini (bukan di query) agar produk referensi yang sudah lewat tetap memberi teks referensi.
		if p.PickupDeadline != nil && !p.PickupDeadline.After(now) {
			continue
		}
		score, f, ok := ComputeFoodScore(p, now)
		if !ok {
			continue
		}
		eligibleProducts = append(eligibleProducts, p)
		eligibleScores = append(eligibleScores, score)
		eligibleFractions = append(eligibleFractions, f)
		docTokensList = append(docTokensList, tokenizeProductText(productDocumentText(p)))
	}

	if len(eligibleProducts) == 0 {
		return []RecommendedProduct{}
	}

	// Gabungkan query, produk referensi, dan riwayat order menjadi profil konten pengguna.
	profileParts := make([]string, 0, len(opts.HistoryTexts)+2)
	if q := strings.TrimSpace(opts.Query); q != "" {
		profileParts = append(profileParts, q)
	}
	if len(refTokens) > 0 {
		profileParts = append(profileParts, strings.Join(refTokens, " "))
	}
	for _, h := range opts.HistoryTexts {
		if trimmed := strings.TrimSpace(h); trimmed != "" {
			profileParts = append(profileParts, trimmed)
		}
	}

	hasContentProfile := len(profileParts) > 0
	var idf map[string]float64
	var profileVec map[string]float64
	if hasContentProfile {
		profileTokens := tokenizeProductText(strings.Join(profileParts, " "))
		if len(profileTokens) > 0 {
			idf = buildIDF(append(docTokensList, profileTokens))
			profileVec = vectorizeTokens(profileTokens, idf)
		} else {
			hasContentProfile = false
		}
	}

	ranked := make([]RecommendedProduct, 0, len(eligibleProducts))
	for i, p := range eligibleProducts {
		urgency := 1.0 - eligibleFractions[i]
		if urgency < 0 {
			urgency = 0
		} else if urgency > 1 {
			urgency = 1
		}

		var discountScore float64
		if p.OriginalPrice > 0 && p.OriginalPrice > p.RescuePrice {
			ratio := (p.OriginalPrice - p.RescuePrice) / p.OriginalPrice
			discountScore = math.Min(1.0, ratio/0.50)
		}

		rawSafety := ""
		if opts.SafetyByUMKM != nil {
			rawSafety = opts.SafetyByUMKM[p.UmkmID]
		}
		safetyLabel, safetyVal := safetyWeight(rawSafety)

		var contentSim float64
		if hasContentProfile {
			candVec := vectorizeTokens(docTokensList[i], idf)
			contentSim = cosineSimilarity(profileVec, candVec)
		}

		var rawScore float64
		if hasContentProfile {
			rawScore = 0.40*contentSim + 0.25*urgency + 0.15*discountScore + 0.20*safetyVal
		} else {
			rawScore = 0.45*urgency + 0.25*discountScore + 0.30*safetyVal
		}

		breakdown := RecommendationBreakdown{
			ContentSimilarity: round4(contentSim),
			UrgencyScore:      round4(urgency),
			DiscountScore:     round4(discountScore),
			SafetyScore:       round4(safetyVal),
		}

		ranked = append(ranked, RecommendedProduct{
			Product:              p,
			SmartScore:           round2(rawScore * 100.0),
			ComputedFoodScore:    eligibleScores[i],
			SafetyLevel:          safetyLabel,
			RecommendationReason: buildRecommendationReason(hasContentProfile, breakdown, safetyLabel),
			ScoreBreakdown:       breakdown,
		})
	}

	sort.SliceStable(ranked, func(i, j int) bool {
		if ranked[i].SmartScore != ranked[j].SmartScore {
			return ranked[i].SmartScore > ranked[j].SmartScore
		}
		if ranked[i].ScoreBreakdown.UrgencyScore != ranked[j].ScoreBreakdown.UrgencyScore {
			return ranked[i].ScoreBreakdown.UrgencyScore > ranked[j].ScoreBreakdown.UrgencyScore
		}
		if ranked[i].RescuePrice != ranked[j].RescuePrice {
			return ranked[i].RescuePrice < ranked[j].RescuePrice
		}
		return ranked[i].ID < ranked[j].ID
	})

	if len(ranked) > limit {
		ranked = ranked[:limit]
	}
	return ranked
}
