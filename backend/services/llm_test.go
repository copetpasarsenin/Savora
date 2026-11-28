package services

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/joho/godotenv"
	"github.com/saveplate/backend/models"
)

func TestOpenAICompatibleLLMClient_VerifyReviewSafety(t *testing.T) {
	t.Run("parses_fenced_json_response", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/chat/completions" {
				t.Fatalf("unexpected path: %s", r.URL.Path)
			}
			if r.Header.Get("Authorization") != "Bearer test-secret" {
				t.Fatalf("missing auth header")
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"choices": []map[string]any{
					{
						"message": map[string]string{
							"content": "```json\n{\"verified_level\":\"AMAN\",\"reason\":\"Negasi tidak basi dan kadaluarsa masih lama.\",\"action\":\"Tidak perlu moderasi.\"}\n```",
						},
					},
				},
			})
		}))
		defer srv.Close()

		client := NewOpenAICompatibleLLMClient(LLMConfig{
			BaseURL: srv.URL,
			APIKey:  "test-secret",
			Model:   "openai/gpt-oss-120b",
			Timeout: 5 * time.Second,
		})

		ver, err := client.VerifyReviewSafety(context.Background(), "makanan tidak basi, expired masih lama", ReviewSafetyPrediction{
			Level:      models.KeywordAman,
			Confidence: 0.46,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if ver.VerifiedLevel != models.KeywordAman {
			t.Fatalf("got level %q, want AMAN", ver.VerifiedLevel)
		}
		if ver.Model != "openai/gpt-oss-120b" {
			t.Fatalf("got model %q, want openai/gpt-oss-120b", ver.Model)
		}
	})

	t.Run("rejects_invalid_level", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"choices": []map[string]any{
					{"message": map[string]string{"content": `{"verified_level":"BAHAYA","reason":"x","action":"y"}`}},
				},
			})
		}))
		defer srv.Close()

		client := NewOpenAICompatibleLLMClient(LLMConfig{BaseURL: srv.URL, APIKey: "k", Model: "m"})
		if _, err := client.VerifyReviewSafety(context.Background(), "test", ReviewSafetyPrediction{}); err == nil {
			t.Fatal("expected error for invalid verified_level")
		}
	})

	t.Run("handles_http_429", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":"rate limit"}`))
		}))
		defer srv.Close()

		client := NewOpenAICompatibleLLMClient(LLMConfig{BaseURL: srv.URL, APIKey: "k", Model: "m"})
		if _, err := client.VerifyReviewSafety(context.Background(), "test", ReviewSafetyPrediction{}); err == nil {
			t.Fatal("expected error on HTTP 429")
		}
	})
}

func TestHybridReviewClassifier_GatingAndFallback(t *testing.T) {
	ml, err := NewMLReviewClassifier()
	if err != nil {
		t.Fatalf("NewMLReviewClassifier failed: %v", err)
	}

	t.Run("skips_llm_for_high_confidence_aman", func(t *testing.T) {
		var calls atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			calls.Add(1)
			w.WriteHeader(http.StatusOK)
		}))
		defer srv.Close()

		llm := NewOpenAICompatibleLLMClient(LLMConfig{BaseURL: srv.URL, APIKey: "k", Model: "m"})
		hybrid := NewHybridReviewClassifier(ml, llm)

		pred := hybrid.PredictText("produk mantap segar enak banget recommended")
		if pred.Level != models.KeywordAman {
			t.Fatalf("got %s, want AMAN", pred.Level)
		}
		if calls.Load() != 0 {
			t.Fatalf("expected 0 LLM calls for high-confidence AMAN, got %d", calls.Load())
		}
	})

	t.Run("calls_llm_once_for_ambiguous_review", func(t *testing.T) {
		var calls atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			calls.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"choices": []map[string]any{
					{"message": map[string]string{"content": `{"verified_level":"AMAN","reason":"Makanan tidak basi dan kadaluarsa lama.","action":"Aman ditampilkan."}`}},
				},
			})
		}))
		defer srv.Close()

		llm := NewOpenAICompatibleLLMClient(LLMConfig{BaseURL: srv.URL, APIKey: "k", Model: "m"})
		hybrid := NewHybridReviewClassifier(ml, llm)

		pred := hybrid.PredictText("makanan tidak basi, expired masih lama dan hangat")
		if calls.Load() != 1 {
			t.Fatalf("expected 1 LLM call, got %d", calls.Load())
		}
		if pred.LLMVerification == nil || pred.Level != models.KeywordAman {
			t.Fatalf("expected LLM verification AMAN, got level=%s ver=%v", pred.Level, pred.LLMVerification)
		}
	})

	t.Run("falls_back_gracefully_when_llm_errors", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer srv.Close()

		llm := NewOpenAICompatibleLLMClient(LLMConfig{BaseURL: srv.URL, APIKey: "k", Model: "m"})
		hybrid := NewHybridReviewClassifier(ml, llm)

		pred := hybrid.PredictText("telor busuk semua bau tidak enak dan berlendir")
		if pred.Level != models.KeywordGawat {
			t.Fatalf("expected fallback GAWAT, got %s", pred.Level)
		}
		if pred.LLMVerification != nil {
			t.Fatalf("expected nil LLMVerification on fallback, got %+v", pred.LLMVerification)
		}
	})
}

func TestOpenAICompatibleLLMClient_SummarizeUMKMInsight(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]string{"content": `{"summary":"Penjualan stabil dengan status keamanan Aman.","recommendations":["Pertahankan suhu penyajian.","Pantau stok harian."]}`}},
			},
		})
	}))
	defer srv.Close()

	client := NewOpenAICompatibleLLMClient(LLMConfig{BaseURL: srv.URL, APIKey: "k", Model: "openai/gpt-oss-120b"})
	res, err := client.SummarizeUMKMInsight(context.Background(), UMKMInsightSummaryInput{
		UMKMID:       "1",
		TotalRevenue: 150000,
		TotalUnits:   10,
		AvgRating:    4.7,
		ReviewCount:  5,
		SafetyBadge:  "Aman",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Source != "llm" || len(res.Recommendations) != 2 {
		t.Fatalf("unexpected insight result: %+v", res)
	}

	fallback := BuildDeterministicInsightSummary(UMKMInsightSummaryInput{
		UMKMID:      "1",
		SafetyBadge: "Warning",
		ReviewCount: 2,
	})
	if fallback.Source != "deterministic_fallback" || len(fallback.Recommendations) < 2 {
		t.Fatalf("unexpected fallback insight: %+v", fallback)
	}
}

func TestLiveLLM_EnvSmoke(t *testing.T) {
	if os.Getenv("RUN_LIVE_LLM_SMOKE") != "1" {
		t.Skip("set RUN_LIVE_LLM_SMOKE=1 to run live LLM check against .env")
	}
	_ = godotenv.Load("../.env")
	cfg := LoadLLMConfigFromEnv()
	if cfg.APIKey == "" {
		t.Skip("LLM_API_KEY empty in .env")
	}
	client := NewOpenAICompatibleLLMClient(cfg)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	ver, err := client.VerifyReviewSafety(ctx, "makanan tidak basi, expired masih lama dan hangat", ReviewSafetyPrediction{
		Level:      models.KeywordAman,
		Confidence: 0.46,
		TopTerms:   []string{"neg_basi", "expired"},
	})
	if err != nil {
		t.Fatalf("live LLM verify failed (base_url=%s model=%s): %v", cfg.BaseURL, cfg.Model, err)
	}
	t.Logf("LIVE LLM OK model=%s verified_level=%s reason=%q action=%q", ver.Model, ver.VerifiedLevel, ver.Reason, ver.Action)
}
