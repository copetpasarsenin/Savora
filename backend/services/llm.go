package services

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/saveplate/backend/models"
)

const (
	defaultLLMBaseURL = "https://api.groq.com/openai/v1"
	defaultLLMModel   = "openai/gpt-oss-120b"
	defaultLLMTimeout = 10 * time.Second
)

// LLMConfig menyimpan konfigurasi endpoint OpenAI-compatible (Groq / OpenRouter / Ollama).
type LLMConfig struct {
	BaseURL string
	APIKey  string
	Model   string
	Timeout time.Duration
}

// LLMReviewVerification adalah hasil verifikasi & penjelasan LLM untuk ulasan ambigu/GAWAT.
type LLMReviewVerification struct {
	VerifiedLevel string `json:"verified_level"`
	Reason        string `json:"reason"`
	Action        string `json:"action"`
	Model         string `json:"model"`
}

// UMKMInsightSummaryInput merangkum metrik terverifikasi UMKM untuk diringkas oleh LLM.
type UMKMInsightSummaryInput struct {
	UMKMID       string   `json:"umkm_id"`
	TotalRevenue float64  `json:"total_revenue"`
	TotalUnits   int64    `json:"total_units"`
	AvgRating    float64  `json:"avg_rating"`
	ReviewCount  int64    `json:"review_count"`
	SafetyBadge  string   `json:"safety_badge"`
	TopProducts  []string `json:"top_products"`
	TopPositive  []string `json:"top_positive"`
	TopNegative  []string `json:"top_negative"`
}

// LLMInsightSummary berisi ringkasan & saran operasional berbahasa Indonesia untuk UMKM.
type LLMInsightSummary struct {
	Summary         string   `json:"summary"`
	Recommendations []string `json:"recommendations"`
	Model           string   `json:"model,omitempty"`
	Source          string   `json:"source"` // llm | deterministic_fallback
}

// HybridLLMClient adalah antarmuka klien LLM dengan fallback aman.
type HybridLLMClient interface {
	Enabled() bool
	VerifyReviewSafety(ctx context.Context, text string, mlPred ReviewSafetyPrediction) (*LLMReviewVerification, error)
	SummarizeUMKMInsight(ctx context.Context, input UMKMInsightSummaryInput) (*LLMInsightSummary, error)
}

// OpenAICompatibleLLMClient memanggil endpoint /chat/completions standar OpenAI (Groq, dll.).
type OpenAICompatibleLLMClient struct {
	cfg        LLMConfig
	httpClient *http.Client
}

// LoadLLMConfigFromEnv membaca konfigurasi LLM dari environment tanpa membocorkan API key.
func LoadLLMConfigFromEnv() LLMConfig {
	baseURL := strings.TrimSpace(os.Getenv("LLM_BASE_URL"))
	if baseURL == "" {
		baseURL = defaultLLMBaseURL
	}
	baseURL = strings.TrimRight(baseURL, "/")

	model := strings.TrimSpace(os.Getenv("LLM_MODEL"))
	if model == "" {
		model = defaultLLMModel
	}

	timeout := defaultLLMTimeout
	if rawTimeout := strings.TrimSpace(os.Getenv("LLM_TIMEOUT_SECONDS")); rawTimeout != "" {
		if sec, err := strconv.Atoi(rawTimeout); err == nil {
			if sec < 2 {
				sec = 2
			} else if sec > 30 {
				sec = 30
			}
			timeout = time.Duration(sec) * time.Second
		}
	}

	return LLMConfig{
		BaseURL: baseURL,
		APIKey:  strings.TrimSpace(os.Getenv("LLM_API_KEY")),
		Model:   model,
		Timeout: timeout,
	}
}

// NewLLMClientFromEnv membuat HybridLLMClient berdasarkan variabel .env saat ini.
func NewLLMClientFromEnv() HybridLLMClient {
	return NewOpenAICompatibleLLMClient(LoadLLMConfigFromEnv())
}

// NewOpenAICompatibleLLMClient membuat OpenAICompatibleLLMClient dari LLMConfig.
func NewOpenAICompatibleLLMClient(cfg LLMConfig) *OpenAICompatibleLLMClient {
	cfg.BaseURL = strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if cfg.BaseURL == "" {
		cfg.BaseURL = defaultLLMBaseURL
	}
	if strings.TrimSpace(cfg.Model) == "" {
		cfg.Model = defaultLLMModel
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = defaultLLMTimeout
	}
	return &OpenAICompatibleLLMClient{
		cfg:        cfg,
		httpClient: &http.Client{Timeout: cfg.Timeout},
	}
}

func (c *OpenAICompatibleLLMClient) Enabled() bool {
	return c != nil && c.cfg.APIKey != "" && c.cfg.BaseURL != ""
}

func (c *OpenAICompatibleLLMClient) ModelName() string {
	if c == nil {
		return ""
	}
	return c.cfg.Model
}

func (c *OpenAICompatibleLLMClient) chatJSON(ctx context.Context, systemPrompt, userPrompt string) (string, error) {
	if !c.Enabled() {
		return "", errors.New("LLM client tidak aktif (LLM_API_KEY kosong)")
	}

	type chatMessage struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	}
	payload := map[string]any{
		"model":       c.cfg.Model,
		"temperature": 0.1,
		"max_tokens":  800,
		"response_format": map[string]string{
			"type": "json_object",
		},
		"messages": []chatMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: userPrompt},
		},
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.BaseURL+"/chat/completions", bytes.NewReader(bodyBytes))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("gagal memanggil LLM endpoint: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", fmt.Errorf("gagal membaca respons LLM: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("LLM endpoint HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(respBytes)))
	}

	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return "", fmt.Errorf("gagal parse respons chat completion: %w", err)
	}
	if len(parsed.Choices) == 0 || strings.TrimSpace(parsed.Choices[0].Message.Content) == "" {
		return "", errors.New("respons LLM kosong")
	}

	return extractJSONObject(parsed.Choices[0].Message.Content)
}

func extractJSONObject(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if strings.HasPrefix(s, "```") {
		if nl := strings.IndexByte(s, '\n'); nl != -1 {
			s = s[nl+1:]
		}
		if end := strings.LastIndex(s, "```"); end != -1 {
			s = s[:end]
		}
		s = strings.TrimSpace(s)
	}
	start := strings.IndexByte(s, '{')
	end := strings.LastIndexByte(s, '}')
	if start == -1 || end <= start {
		return "", errors.New("objek JSON tidak ditemukan pada respons LLM")
	}
	return s[start : end+1], nil
}

// VerifyReviewSafety memverifikasi ulang ulasan ambigu atau GAWAT dari ML #1.
func (c *OpenAICompatibleLLMClient) VerifyReviewSafety(ctx context.Context, text string, mlPred ReviewSafetyPrediction) (*LLMReviewVerification, error) {
	systemPrompt := `Kamu adalah verifier keamanan pangan SavePlate. Balas HANYA satu objek JSON valid tanpa teks tambahan:
{"verified_level":"AMAN|WARNING|GAWAT","reason":"alasan singkat bahasa Indonesia","action":"tindakan singkat untuk admin/UMKM"}
Aturan batas:
- GAWAT: bahaya pangan langsung (basi, busuk, berjamur/berlendir di makanan, kadaluarsa sudah lewat, hama di makanan, sakit perut/keracunan).
- WARNING: penurunan kualitas/kemasan/kebersihan area (dingin, keras, bocor, bau kurang sedap, hama di area warung, hampir kadaluarsa).
- AMAN: aman dikonsumsi, pujian, negasi positif ("tidak basi", "tidak bau"), atau info kadaluarsa masih lama.`

	userPrompt := fmt.Sprintf(
		"Ulasan: %q\nPrediksi awal ML #1: %s (confidence: %.2f, kata kunci: %v).",
		text, mlPred.Level, mlPred.Confidence, mlPred.TopTerms,
	)

	rawJSON, err := c.chatJSON(ctx, systemPrompt, userPrompt)
	if err != nil {
		return nil, err
	}

	var out struct {
		VerifiedLevel string `json:"verified_level"`
		Reason        string `json:"reason"`
		Action        string `json:"action"`
	}
	if err := json.Unmarshal([]byte(rawJSON), &out); err != nil {
		return nil, fmt.Errorf("format JSON verifikasi LLM tidak valid: %w", err)
	}

	level := strings.ToUpper(strings.TrimSpace(out.VerifiedLevel))
	switch level {
	case models.KeywordAman, models.KeywordWarning, models.KeywordGawat:
	default:
		return nil, fmt.Errorf("verified_level tidak valid: %q", out.VerifiedLevel)
	}

	reason := strings.TrimSpace(out.Reason)
	if reason == "" {
		reason = "Diverifikasi oleh LLM berdasarkan konteks kalimat."
	}
	action := strings.TrimSpace(out.Action)
	if action == "" {
		action = "Pantau ulasan sesuai level keamanan."
	}

	return &LLMReviewVerification{
		VerifiedLevel: level,
		Reason:        reason,
		Action:        action,
		Model:         c.cfg.Model,
	}, nil
}

// SummarizeUMKMInsight menghasilkan ringkasan & saran operasional dari metrik DB nyata.
func (c *OpenAICompatibleLLMClient) SummarizeUMKMInsight(ctx context.Context, input UMKMInsightSummaryInput) (*LLMInsightSummary, error) {
	systemPrompt := `Kamu adalah analis operasional UMKM kuliner SavePlate. Gunakan HANYA angka dan fakta dari input tanpa mengarang angka baru. Balas HANYA satu objek JSON valid:
{"summary":"ringkasan 1-2 kalimat bahasa Indonesia","recommendations":["saran 1","saran 2","saran 3"]}`

	inputJSON, err := json.Marshal(input)
	if err != nil {
		return nil, err
	}

	rawJSON, err := c.chatJSON(ctx, systemPrompt, "Data metrik terverifikasi UMKM:\n"+string(inputJSON))
	if err != nil {
		return nil, err
	}

	var out struct {
		Summary         string   `json:"summary"`
		Recommendations []string `json:"recommendations"`
	}
	if err := json.Unmarshal([]byte(rawJSON), &out); err != nil {
		return nil, fmt.Errorf("format JSON insight LLM tidak valid: %w", err)
	}

	summary := strings.TrimSpace(out.Summary)
	if summary == "" {
		return nil, errors.New("summary LLM kosong")
	}

	recs := make([]string, 0, len(out.Recommendations))
	for _, r := range out.Recommendations {
		if trimmed := strings.TrimSpace(r); trimmed != "" {
			recs = append(recs, trimmed)
		}
	}
	if len(recs) == 0 {
		recs = BuildDeterministicInsightSummary(input).Recommendations
	}

	return &LLMInsightSummary{
		Summary:         summary,
		Recommendations: recs,
		Model:           c.cfg.Model,
		Source:          "llm",
	}, nil
}

// BuildDeterministicInsightSummary menyusun ringkasan cadangan tanpa LLM agar UI selalu terisi.
func BuildDeterministicInsightSummary(input UMKMInsightSummaryInput) LLMInsightSummary {
	var summary string
	if input.ReviewCount == 0 && input.TotalUnits == 0 {
		summary = "Belum ada transaksi terselesaikan atau ulasan terverifikasi untuk UMKM ini."
	} else {
		summary = fmt.Sprintf(
			"Tercatat %d porsi terjual terverifikasi (pendapatan Rp%.0f) dengan rata-rata rating %.1f dari %d ulasan dan status keamanan %s.",
			input.TotalUnits, input.TotalRevenue, input.AvgRating, input.ReviewCount, input.SafetyBadge,
		)
	}

	recs := make([]string, 0, 3)
	switch strings.ToLower(strings.TrimSpace(input.SafetyBadge)) {
	case "gawat":
		recs = append(recs, "Prioritaskan audit kesegaran bahan dan kemasan sebelum mengaktifkan listing baru.")
	case "warning":
		recs = append(recs, "Perbaiki poin keluhan pelanggan pada suhu penyajian dan ketahanan kemasan pickup.")
	default:
		recs = append(recs, "Pertahankan standar penyimpanan dan konsistensi waktu pickup agar badge keamanan tetap Aman.")
	}

	if input.TotalUnits == 0 {
		recs = append(recs, "Aktifkan produk surplus dengan diskon dinamis mendekati jam tutup untuk menarik pesanan perdana.")
	} else {
		recs = append(recs, "Fokuskan stok surplus pada produk terlaris dan manfaatkan diskon dinamis saat masa layak tinggal < 40%.")
	}

	if input.ReviewCount < 3 {
		recs = append(recs, "Dorong pembeli yang sudah menyelesaikan pickup untuk mengisi ulasan agar badge keamanan toko tampil.")
	}

	return LLMInsightSummary{
		Summary:         summary,
		Recommendations: recs,
		Source:          "deterministic_fallback",
	}
}

func logLLMFallback(op string, err error) {
	log.Printf("⚠️ Hybrid LLM fallback (%s): %v", op, err)
}
