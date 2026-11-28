package services

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"html"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/saveplate/backend/models"
)

//go:embed assets/review_safety_model.json
var embeddedReviewSafetyModel []byte

var (
	mlClauseSplitRe = regexp.MustCompile(`[.,!?;:\n/]+`)
	mlTokenRe       = regexp.MustCompile(`[a-z0-9]{2,}`)
)

var (
	mlNegationWords = map[string]bool{
		"tidak": true, "tak": true, "gak": true, "ga": true, "gk": true,
		"nggak": true, "ngga": true, "nga": true, "enggak": true, "bukan": true,
		"belum": true, "blm": true, "tanpa": true, "anti": true, "tdk": true,
	}
	mlContrastWords = map[string]bool{
		"tapi": true, "tetapi": true, "namun": true, "tp": true,
		"cuma": true, "cm": true, "hanya": true, "sayang": true,
		"padahal": true, "malah": true,
	}
	mlNegationFillers = map[string]bool{
		"ada": true, "yg": true, "yang": true, "pernah": true, "sama": true,
		"sekali": true, "terlalu": true, "rasa": true, "terasa": true,
	}
)

const mlDefaultNegationWindow = 2

// TextSafetyClassifier adalah interface untuk model klasifikasi teks ulasan penuh.
type TextSafetyClassifier interface {
	PredictText(text string) ReviewSafetyPrediction
}

// ReviewSafetyPrediction menyimpan hasil prediksi tingkat keamanan ulasan dari ML #1.
type ReviewSafetyPrediction struct {
	Level           string                 `json:"level"`
	Confidence      float64                `json:"confidence"`
	Probabilities   map[string]float64     `json:"probabilities"`
	TopTerms        []string               `json:"top_terms"`
	ModelVersion    string                 `json:"model_version"`
	NeedsLLMCheck   bool                   `json:"needs_llm_check"`
	LLMVerification *LLMReviewVerification `json:"llm_verification,omitempty"`
}

type mlReviewModelPayload struct {
	Version         string         `json:"version"`
	NegationTagging bool           `json:"negation_tagging"`
	NegationWindow  int            `json:"negation_window"`
	Classes         []string       `json:"classes"`
	Vocab           map[string]int `json:"vocab"`
	IDF             []float64      `json:"idf"`
	Intercept       []float64      `json:"intercept"`
	Coef            [][]float64    `json:"coef"`
}

// MLReviewClassifier menjalankan inferensi TF-IDF + Logistic Regression secara native di Go.
type MLReviewClassifier struct {
	model    mlReviewModelPayload
	fallback *SimpleKeywordClassifier
}

// NewMLReviewClassifier memuat model ML #1 dari binary embed.
func NewMLReviewClassifier() (*MLReviewClassifier, error) {
	return LoadMLReviewClassifier(embeddedReviewSafetyModel)
}

// LoadMLReviewClassifier mem-parsing dan memvalidasi payload model JSON.
func LoadMLReviewClassifier(data []byte) (*MLReviewClassifier, error) {
	var payload mlReviewModelPayload
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, fmt.Errorf("gagal parse model ML ulasan: %w", err)
	}
	if len(payload.Classes) == 0 || len(payload.Vocab) == 0 {
		return nil, fmt.Errorf("model ML ulasan tidak valid: classes/vocab kosong")
	}
	if len(payload.IDF) != len(payload.Vocab) {
		return nil, fmt.Errorf("panjang idf (%d) tidak cocok dengan vocab (%d)", len(payload.IDF), len(payload.Vocab))
	}
	if len(payload.Intercept) != len(payload.Classes) || len(payload.Coef) != len(payload.Classes) {
		return nil, fmt.Errorf("dimensi koefisien tidak cocok dengan jumlah kelas")
	}
	for i, row := range payload.Coef {
		if len(row) != len(payload.Vocab) {
			return nil, fmt.Errorf("panjang baris koefisien[%d] (%d) != vocab (%d)", i, len(row), len(payload.Vocab))
		}
	}
	if payload.NegationWindow <= 0 {
		payload.NegationWindow = mlDefaultNegationWindow
	}
	return &MLReviewClassifier{
		model:    payload,
		fallback: NewSimpleKeywordClassifier(),
	}, nil
}

func tokenizeWithNegation(text string, negWindow int) []string {
	cleaned := strings.ToLower(strings.TrimSpace(html.UnescapeString(text)))
	if cleaned == "" {
		return nil
	}
	if negWindow <= 0 {
		negWindow = mlDefaultNegationWindow
	}

	clauses := mlClauseSplitRe.Split(cleaned, -1)
	out := make([]string, 0, 16)
	for _, clause := range clauses {
		tokens := mlTokenRe.FindAllString(clause, -1)
		negLeft := 0
		for _, tok := range tokens {
			if mlNegationWords[tok] {
				out = append(out, tok)
				negLeft = negWindow
			} else if mlContrastWords[tok] {
				out = append(out, tok)
				negLeft = 0
			} else if negLeft > 0 {
				if mlNegationFillers[tok] {
					out = append(out, tok)
				} else {
					out = append(out, "neg_"+tok)
					negLeft--
				}
			} else {
				out = append(out, tok)
			}
		}
	}
	return out
}

func hasNegationToken(text string) bool {
	cleaned := strings.ToLower(strings.TrimSpace(html.UnescapeString(text)))
	for _, tok := range mlTokenRe.FindAllString(cleaned, -1) {
		if mlNegationWords[tok] {
			return true
		}
	}
	return false
}

// PredictText mengklasifikasikan teks ulasan menjadi AMAN/WARNING/GAWAT beserta confidence.
func (c *MLReviewClassifier) PredictText(text string) ReviewSafetyPrediction {
	var tokens []string
	if c.model.NegationTagging {
		tokens = tokenizeWithNegation(text, c.model.NegationWindow)
	} else {
		cleaned := strings.ToLower(strings.TrimSpace(html.UnescapeString(text)))
		tokens = mlTokenRe.FindAllString(cleaned, -1)
	}

	terms := make([]string, 0, len(tokens)*2)
	terms = append(terms, tokens...)
	for i := 0; i+1 < len(tokens); i++ {
		terms = append(terms, tokens[i]+" "+tokens[i+1])
	}

	tfCounts := make(map[int]int)
	idxToTerm := make(map[int]string)
	for _, term := range terms {
		if idx, ok := c.model.Vocab[term]; ok {
			tfCounts[idx]++
			idxToTerm[idx] = term
		}
	}

	weights := make(map[int]float64, len(tfCounts))
	var sqSum float64
	for idx, tf := range tfCounts {
		w := (1.0 + math.Log(float64(tf))) * c.model.IDF[idx]
		weights[idx] = w
		sqSum += w * w
	}
	if sqSum > 0 {
		invNorm := 1.0 / math.Sqrt(sqSum)
		for idx, w := range weights {
			weights[idx] = w * invNorm
		}
	}

	nClasses := len(c.model.Classes)
	logits := make([]float64, nClasses)
	maxLogit := math.Inf(-1)
	for ci := 0; ci < nClasses; ci++ {
		score := c.model.Intercept[ci]
		row := c.model.Coef[ci]
		for idx, w := range weights {
			score += row[idx] * w
		}
		logits[ci] = score
		if score > maxLogit {
			maxLogit = score
		}
	}

	exps := make([]float64, nClasses)
	var expSum float64
	for ci, l := range logits {
		e := math.Exp(l - maxLogit)
		exps[ci] = e
		expSum += e
	}

	probs := make(map[string]float64, nClasses)
	bestIdx := 0
	bestProb := -1.0
	for ci, cls := range c.model.Classes {
		p := exps[ci] / expSum
		probs[cls] = p
		if p > bestProb {
			bestProb = p
			bestIdx = ci
		}
	}

	type termContrib struct {
		term  string
		score float64
	}
	bestRow := c.model.Coef[bestIdx]
	contribs := make([]termContrib, 0, len(weights))
	for idx, w := range weights {
		s := bestRow[idx] * w
		if s > 0 {
			contribs = append(contribs, termContrib{term: idxToTerm[idx], score: s})
		}
	}
	sort.Slice(contribs, func(i, j int) bool {
		return contribs[i].score > contribs[j].score
	})
	topTerms := make([]string, 0, 5)
	for i := 0; i < len(contribs) && i < 5; i++ {
		topTerms = append(topTerms, contribs[i].term)
	}

	level := c.model.Classes[bestIdx]
	needsLLM := level == models.KeywordGawat || bestProb < 0.70

	return ReviewSafetyPrediction{
		Level:         level,
		Confidence:    bestProb,
		Probabilities: probs,
		TopTerms:      topTerms,
		ModelVersion:  c.model.Version,
		NeedsLLMCheck: needsLLM,
	}
}

// ClassifyKeywords memenuhi interface KeywordClassifier dengan proteksi negasi + fallback ML.
func (c *MLReviewClassifier) ClassifyKeywords(keywords []string) map[string]string {
	result := make(map[string]string, len(keywords))
	for _, kw := range keywords {
		negated := hasNegationToken(kw)
		if !negated && c.fallback != nil {
			if staticRes := c.fallback.ClassifyKeywords([]string{kw}); staticRes[kw] != "" {
				result[kw] = staticRes[kw]
				continue
			}
		}

		pred := c.PredictText(kw)
		if negated || pred.Confidence >= 0.60 {
			result[kw] = pred.Level
		} else {
			result[kw] = ""
		}
	}
	return result
}

// HybridReviewClassifier menggabungkan ML #1 (cepat, lokal) dengan verifikasi LLM saat ambigu/GAWAT.
type HybridReviewClassifier struct {
	ml  *MLReviewClassifier
	llm HybridLLMClient
}

// NewHybridReviewClassifier membungkus MLReviewClassifier dengan lapisan verifikasi LLM opsional.
func NewHybridReviewClassifier(ml *MLReviewClassifier, llm HybridLLMClient) *HybridReviewClassifier {
	return &HybridReviewClassifier{ml: ml, llm: llm}
}

func (h *HybridReviewClassifier) ClassifyKeywords(keywords []string) map[string]string {
	return h.ml.ClassifyKeywords(keywords)
}

func (h *HybridReviewClassifier) PredictText(text string) ReviewSafetyPrediction {
	pred := h.ml.PredictText(text)
	if !pred.NeedsLLMCheck || h.llm == nil || !h.llm.Enabled() {
		return pred
	}

	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()

	ver, err := h.llm.VerifyReviewSafety(ctx, text, pred)
	if err != nil || ver == nil {
		if err != nil {
			logLLMFallback("VerifyReviewSafety", err)
		}
		return pred
	}

	pred.LLMVerification = ver
	pred.Level = ver.VerifiedLevel
	return pred
}
