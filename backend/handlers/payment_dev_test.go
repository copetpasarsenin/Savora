package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/saveplate/backend/database"
	"github.com/saveplate/backend/models"
	"github.com/saveplate/backend/services"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// blockNetwork: tes gagal bila ada request HTTP keluar lewat http.DefaultTransport.
func blockNetwork(t *testing.T) *int32 {
	t.Helper()
	var n int32
	orig := http.DefaultTransport
	http.DefaultTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		atomic.AddInt32(&n, 1)
		t.Errorf("request jaringan tak terduga: %s %s", r.Method, r.URL)
		return nil, errors.New("jaringan diblok di tes")
	})
	t.Cleanup(func() { http.DefaultTransport = orig })
	return &n
}

// devPayApp: produk 3 jam (Normal, unit 20000) + app dengan POST /orders dan POST /webhook
// memakai payment service yang sama, persis seperti main.go.
func devPayApp(t *testing.T, svc services.PaymentService) (*fiber.App, models.Product) {
	t.Helper()
	buyer, p := pricingFixture(t, 3*time.Hour, nil)
	// Terdaftar sesudah fixture -> jalan lebih dulu dari hapus payments/orders.
	cleanupSQL(t, `DELETE FROM payment_logs WHERE payment_id IN (SELECT y.id FROM payments y JOIN orders o ON o.id = y.order_id WHERE o.product_id = ?)`, p.ID)
	cleanupSQL(t, "DELETE FROM platform_revenue WHERE source_id IN (SELECT id FROM orders WHERE product_id = ?)", p.ID)
	app := fiber.New()
	app.Post("/orders", func(c *fiber.Ctx) error {
		c.Locals("user", &JWTClaims{UserID: buyer.ID, Role: models.RoleCustomer})
		return NewOrderHandler(svc).CreateOrder(c)
	})
	app.Post("/webhook", NewPaymentHandler(svc).XenditWebhook)
	return app, p
}

func postJSON(t *testing.T, app *fiber.App, path, body string, header map[string]string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest("POST", path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for k, v := range header {
		req.Header.Set(k, v)
	}
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&got)
	return resp.StatusCode, got
}

func createDevOrder(t *testing.T, app *fiber.App, p models.Product) (models.Order, string) {
	t.Helper()
	code, got := postJSON(t, app, "/orders",
		fmt.Sprintf(`{"product_id":%d,"quantity":2,"billing_name":"Tes","billing_phone":"0812"}`, p.ID), nil)
	if code != fiber.StatusCreated {
		t.Fatalf("buat order: %d %v", code, got)
	}
	var o models.Order
	if err := database.DB.Preload("Payment").First(&o, uint(got["order_id"].(float64))).Error; err != nil {
		t.Fatal(err)
	}
	url, _ := got["invoice_url"].(string)
	return o, url
}

func reloadOrder(t *testing.T, id uint) models.Order {
	t.Helper()
	var o models.Order
	if err := database.DB.Preload("Payment").First(&o, id).Error; err != nil {
		t.Fatal(err)
	}
	return o
}

func webhook(t *testing.T, app *fiber.App, providerID, status string, token *string) int {
	t.Helper()
	h := map[string]string{}
	if token != nil {
		h["x-callback-token"] = *token
	}
	code, _ := postJSON(t, app, "/webhook", fmt.Sprintf(`{"id":%q,"status":%q}`, providerID, status), h)
	return code
}

func strp(s string) *string { return &s }

func TestDevPaymentOrderToPaid(t *testing.T) {
	sent := blockNetwork(t)
	t.Setenv("XENDIT_CALLBACK_TOKEN", "tok-benar")
	t.Setenv("FRONTEND_BASE_URL", "http://localhost:3000")
	app, p := devPayApp(t, services.NewDevPaymentService())

	o, invoiceURL := createDevOrder(t, app, p)
	wantURL := fmt.Sprintf("http://localhost:3000/orders/%d/pay", o.ID)
	pay := o.Payment
	if invoiceURL != wantURL || pay == nil || pay.Provider != "dev" || pay.ProviderOrderID != fmt.Sprintf("dev-%d", o.ID) ||
		pay.Amount != o.TotalPrice || o.TotalPrice != 42000 || pay.PaymentURL != wantURL || pay.PaymentStatus != models.PaymentPending {
		t.Fatalf("order=%+v payment=%+v invoice_url=%q", o, pay, invoiceURL)
	}
	if o.Status != models.OrderPaymentPending || productStock(t, p.ID) != 8 {
		t.Fatalf("status=%s stok=%d", o.Status, productStock(t, p.ID))
	}

	// Token salah / tanpa header -> 401, status tidak berubah.
	for _, tok := range []*string{strp("tok-salah"), strp(""), nil} {
		if code := webhook(t, app, pay.ProviderOrderID, "PAID", tok); code != fiber.StatusUnauthorized {
			t.Fatalf("token %v: %d, want 401", tok, code)
		}
	}
	if got := reloadOrder(t, o.ID); got.Status != models.OrderPaymentPending || got.Payment.PaymentStatus != models.PaymentPending || got.PickupCode != nil {
		t.Fatalf("berubah walau token salah: %+v", got)
	}

	// Token benar -> PAID + efek samping yang sudah ada.
	if code := webhook(t, app, pay.ProviderOrderID, "PAID", strp("tok-benar")); code != fiber.StatusOK {
		t.Fatalf("webhook PAID: %d", code)
	}
	got := reloadOrder(t, o.ID)
	if got.Status != models.OrderPaid || got.PaymentStatus != models.PaymentPaid || got.PaidAt == nil ||
		got.PickupCode == nil || len(*got.PickupCode) != 8 || got.PickupDeadline == nil ||
		got.Payment.PaymentStatus != models.PaymentPaid || got.Payment.PaidAt == nil || !got.Payment.SignatureVerified {
		t.Fatalf("setelah PAID: %+v payment=%+v", got, got.Payment)
	}

	// Ulangi PAID -> idempoten (satu baris revenue saja).
	if code := webhook(t, app, pay.ProviderOrderID, "PAID", strp("tok-benar")); code != fiber.StatusOK {
		t.Fatalf("webhook PAID ulang: %d", code)
	}
	var rev int64
	database.DB.Model(&models.PlatformRevenue{}).Where("source_id = ?", o.ID).Count(&rev)
	var valid, invalid int64
	database.DB.Model(&models.PaymentLog{}).Where("payment_id = ? AND token_valid", pay.ID).Count(&valid)
	database.DB.Model(&models.PaymentLog{}).Where("payment_id = ? AND NOT token_valid", pay.ID).Count(&invalid)
	if rev != 1 || valid != 2 || invalid != 3 {
		t.Fatalf("revenue=%d log valid=%d invalid=%d, want 1/2/3", rev, valid, invalid)
	}
	if *sent != 0 {
		t.Fatalf("request keluar=%d", *sent)
	}
}

func TestDevPaymentExpiredFailed(t *testing.T) {
	sent := blockNetwork(t)
	t.Setenv("XENDIT_CALLBACK_TOKEN", "tok-benar")
	for _, c := range []struct{ status, order, payment string }{
		{"EXPIRED", models.OrderExpired, models.PaymentExpired},
		{"FAILED", models.OrderPaymentFailed, models.PaymentFailed},
	} {
		t.Run(c.status, func(t *testing.T) {
			app, p := devPayApp(t, services.NewDevPaymentService())
			o, _ := createDevOrder(t, app, p)
			if code := webhook(t, app, o.Payment.ProviderOrderID, c.status, strp("tok-benar")); code != fiber.StatusOK {
				t.Fatalf("webhook: %d", code)
			}
			got := reloadOrder(t, o.ID)
			if got.Status != c.order || got.PaymentStatus != c.payment || got.Payment.PaymentStatus != c.payment || got.PickupCode != nil {
				t.Fatalf("order=%+v payment=%+v", got, got.Payment)
			}
			if s := productStock(t, p.ID); s != 10 {
				t.Fatalf("stok %d, want 10 (dikembalikan)", s)
			}
		})
	}
	if *sent != 0 {
		t.Fatalf("request keluar=%d", *sent)
	}
}

// XENDIT_CALLBACK_TOKEN kosong -> semua webhook 401, di mode dev maupun Xendit.
func TestWebhookEmptyServerToken401(t *testing.T) {
	sent := blockNetwork(t)
	t.Setenv("XENDIT_CALLBACK_TOKEN", "")
	t.Setenv("XENDIT_SECRET_KEY", "")
	dev := services.NewDevPaymentService()
	app, p := devPayApp(t, dev)
	o, _ := createDevOrder(t, app, p)

	for name, svc := range map[string]services.PaymentService{"dev": dev, "xendit": services.NewXenditService()} {
		hook := fiber.New()
		hook.Post("/webhook", NewPaymentHandler(svc).XenditWebhook)
		for _, tok := range []*string{nil, strp(""), strp("apa-saja")} {
			if code := webhook(t, hook, o.Payment.ProviderOrderID, "PAID", tok); code != fiber.StatusUnauthorized {
				t.Fatalf("%s token %v: %d, want 401", name, tok, code)
			}
		}
	}
	if got := reloadOrder(t, o.ID); got.Status != models.OrderPaymentPending || got.Payment.PaymentStatus != models.PaymentPending {
		t.Fatalf("status berubah: %+v", got)
	}
	if *sent != 0 {
		t.Fatalf("request keluar=%d", *sent)
	}
}
