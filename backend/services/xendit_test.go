package services

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCallXenditCreateInvoiceSuccessAndUnauthorized(t *testing.T) {
	expectedAuth := "Basic " + base64.StdEncoding.EncodeToString([]byte("xnd_development_test:"))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v2/invoices" {
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("Authorization") != expectedAuth {
			t.Fatalf("unexpected Authorization header: %s", r.Header.Get("Authorization"))
		}
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"id":          "inv_created_01",
			"invoice_url": "https://checkout-staging.xendit.co/web/inv_created_01",
		})
	}))
	defer srv.Close()

	svc := &XenditService{
		secretKey:  "xnd_development_test",
		apiBaseURL: srv.URL,
	}
	res, err := svc.callXenditCreateInvoice(map[string]interface{}{"external_id": "saveplate-order-1"})
	if err != nil {
		t.Fatalf("expected create invoice success, got err: %v", err)
	}
	if res["id"] != "inv_created_01" || res["invoice_url"] == "" {
		t.Fatalf("unexpected invoice response: %+v", res)
	}

	unauthSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error_code":"INVALID_API_KEY"}`))
	}))
	defer unauthSrv.Close()

	badSvc := &XenditService{
		secretKey:  "bad_key",
		apiBaseURL: unauthSrv.URL,
	}
	_, err = badSvc.callXenditCreateInvoice(map[string]interface{}{"external_id": "saveplate-order-2"})
	if err == nil || !strings.Contains(err.Error(), "xendit_api_status_401") {
		t.Fatalf("expected xendit_api_status_401 error, got %v", err)
	}
}

func TestCallXenditGetInvoiceSuccessAndErrors(t *testing.T) {
	expectedAuth := "Basic " + base64.StdEncoding.EncodeToString([]byte("xnd_development_test:"))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Fatalf("unexpected method %s", r.Method)
		}
		if r.Header.Get("Authorization") != expectedAuth {
			t.Fatalf("unexpected Authorization header: %s", r.Header.Get("Authorization"))
		}
		if r.URL.Path == "/v2/invoices/inv_123" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"inv_123","status":"PAID"}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error_code":"INVOICE_NOT_FOUND"}`))
	}))
	defer srv.Close()

	svc := &XenditService{
		secretKey:  "xnd_development_test",
		apiBaseURL: srv.URL,
	}
	parsed, raw, err := svc.callXenditGetInvoice(context.Background(), "inv_123")
	if err != nil {
		t.Fatalf("expected get invoice success, got %v", err)
	}
	if parsed["status"] != "PAID" {
		t.Fatalf("expected status PAID, got %v", parsed["status"])
	}
	if !strings.Contains(string(raw), `"inv_123"`) {
		t.Fatalf("expected raw body to contain inv_123, got %s", string(raw))
	}

	_, _, err = svc.callXenditGetInvoice(context.Background(), "inv_missing")
	if err == nil || !strings.Contains(err.Error(), "xendit_get_status_404") {
		t.Fatalf("expected xendit_get_status_404 error, got %v", err)
	}
}

func TestCheckPaymentStatusNoOpGuards(t *testing.T) {
	var nilSvc *XenditService
	if err := nilSvc.CheckPaymentStatus(nil, 1); err != nil {
		t.Fatalf("expected nil on nil receiver, got %v", err)
	}

	emptyKeySvc := &XenditService{secretKey: "   "}
	if err := emptyKeySvc.CheckPaymentStatus(nil, 1); err != nil {
		t.Fatalf("expected nil on empty secretKey, got %v", err)
	}

	validSvc := &XenditService{secretKey: "xnd_development_test"}
	if err := validSvc.CheckPaymentStatus(nil, 0); err != nil {
		t.Fatalf("expected nil on zero paymentID, got %v", err)
	}
}
