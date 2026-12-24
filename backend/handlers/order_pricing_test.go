package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/saveplate/backend/database"
	"github.com/saveplate/backend/models"
	"github.com/saveplate/backend/services"
	"gorm.io/gorm"
)

// fakePayment = PaymentService tanpa Xendit: menyimpan Payment di tx yang sama, atau gagal.
type fakePayment struct{ fail bool }

func (f fakePayment) CreateInvoice(tx *gorm.DB, o models.Order) (*models.Payment, error) {
	if f.fail {
		return nil, errors.New("gateway down")
	}
	p := &models.Payment{OrderID: o.ID, Provider: "fake", ProviderOrderID: fmt.Sprintf("fake-%d", o.ID),
		Amount: o.TotalPrice, ServiceFeeAmount: o.ServiceFee, PaymentStatus: models.PaymentPending, PaymentURL: "http://fake.local"}
	return p, tx.Create(p).Error
}
func (fakePayment) HandleWebhook(*gorm.DB, map[string]interface{}, string) error { return nil }
func (fakePayment) CheckPaymentStatus(*gorm.DB, uint) error                      { return nil }

// pricingFixture: satu pembeli + satu produk Makanan Siap Saji (H_cat 4 jam), rescue 20000, min 12000.
// Deadline 18 menit -> High Urgency (unit 12000); 30 menit -> Moderate (16000); 3 jam -> Normal (20000).
// Di bawah t_buf (15 menit) produk diveto DEADLINE_UNREACHABLE dan tidak bisa dipesan.
func pricingFixture(t *testing.T, deadline time.Duration, mod func(*models.Product)) (models.User, models.Product) {
	t.Helper()
	requireTestDB(t)
	t.Setenv("DYNAMIC_PRICING", "")
	buyer := models.User{Name: "Pembeli F7", Email: fmt.Sprintf("f7_%d@test.com", time.Now().UnixNano()), Role: models.RoleCustomer, Status: models.StatusActive}
	buyer.SetPassword("password123")
	if err := database.DB.Create(&buyer).Error; err != nil {
		t.Fatalf("buat user: %v", err)
	}
	cleanupUser(t, buyer.ID)

	// PostgreSQL menyimpan mikrodetik; tanpa ini waktu di struct berbeda dari yang dibaca ulang.
	now := time.Now().Truncate(time.Microsecond)
	past, dl, exp := now.Add(-time.Hour), now.Add(deadline), now.Add(deadline+time.Hour)
	p := models.Product{
		UmkmID: buyer.ID, Name: "Nasi F7", Category: "Makanan Siap Saji",
		OriginalPrice: 50000, RescuePrice: 20000, MinPrice: 12000, Stock: 10, InitialStock: 10,
		WeightPerPortion: 200, FoodTrustStatus: "Fresh", Status: models.ProductStatusAktif,
		ProductionTime: &past, ExpiresAt: &exp, PickupDeadline: &dl, Tags: []string{},
	}
	if mod != nil {
		mod(&p)
	}
	if err := database.DB.Create(&p).Error; err != nil {
		t.Fatalf("buat produk: %v", err)
	}
	cleanupSQL(t, "DELETE FROM products WHERE id = ?", p.ID)
	cleanupSQL(t, "DELETE FROM orders WHERE product_id = ?", p.ID)
	cleanupSQL(t, "DELETE FROM payments WHERE order_id IN (SELECT id FROM orders WHERE product_id = ?)", p.ID)
	return buyer, p
}

func orderReq(p models.Product, qty int, expected *float64) services.CreateOrderRequest {
	return services.CreateOrderRequest{ProductID: p.ID, Quantity: qty, BillingName: "Tes", BillingEmail: "tes@test.com",
		BillingPhone: "0812", ExpectedUnitPrice: expected}
}

func productStock(t *testing.T, id uint) int {
	t.Helper()
	var p models.Product
	if err := database.DB.First(&p, id).Error; err != nil {
		t.Fatal(err)
	}
	return p.Stock
}

func orderCount(t *testing.T, productID uint) int64 {
	t.Helper()
	var n int64
	database.DB.Model(&models.Order{}).Where("product_id = ?", productID).Count(&n)
	return n
}

func TestCreateOrderLocksUnitPrice(t *testing.T) {
	buyer, p := pricingFixture(t, 18*time.Minute, nil)

	resp, err := services.CreateOrder(database.DB, buyer.ID, orderReq(p, 2, nil), fakePayment{})
	if err != nil {
		t.Fatal(err)
	}
	if resp.UnitPrice != 12000 || resp.Subtotal != 24000 || resp.ServiceFee != 1200 || resp.TotalPrice != 25200 {
		t.Fatalf("respons: %+v", resp)
	}
	var o models.Order
	if err := database.DB.Preload("Payment").First(&o, resp.OrderID).Error; err != nil {
		t.Fatal(err)
	}
	if o.UnitPrice == nil || *o.UnitPrice != 12000 || o.PriceTier == nil || *o.PriceTier != "High Urgency" ||
		o.SUrg == nil || *o.SUrg < 0.70 || o.Subtotal != 24000 || o.ServiceFee != 1200 || o.TotalPrice != 25200 {
		t.Fatalf("snapshot order: %+v unit=%v tier=%v s_urg=%v", o, o.UnitPrice, o.PriceTier, o.SUrg)
	}
	if o.Payment == nil || o.Payment.Amount != o.TotalPrice {
		t.Fatalf("Payment.Amount = %+v, want %v", o.Payment, o.TotalPrice)
	}
	if s := productStock(t, p.ID); s != 8 {
		t.Fatalf("stok %d, want 8", s)
	}

	// Harga produk berubah setelah order -> order lama tidak berubah.
	if err := database.DB.Model(&models.Product{}).Where("id = ?", p.ID).
		Updates(map[string]any{"rescue_price": 30000, "min_price": 25000}).Error; err != nil {
		t.Fatal(err)
	}
	var again models.Order
	database.DB.First(&again, o.ID)
	if *again.UnitPrice != 12000 || again.Subtotal != 24000 || again.TotalPrice != 25200 || *again.PriceTier != "High Urgency" {
		t.Fatalf("order lama berubah: %+v", again)
	}
}

func TestCreateOrderInvalidMinSellsAtRescue(t *testing.T) {
	buyer, p := pricingFixture(t, 18*time.Minute, func(p *models.Product) { p.MinPrice = 0 })
	resp, err := services.CreateOrder(database.DB, buyer.ID, orderReq(p, 1, nil), fakePayment{})
	if err != nil {
		t.Fatalf("min_price tidak valid harus tetap bisa order: %v", err)
	}
	if resp.UnitPrice != 20000 || resp.Subtotal != 20000 || resp.TotalPrice != 21000 {
		t.Fatalf("respons: %+v", resp)
	}
}

// expected_unit_price kosong = rescue_price; unit_price <= rescue_price, jadi tidak pernah 409.
func TestCreateOrderNoExpectedNever409(t *testing.T) {
	off := false
	for _, c := range []struct {
		name string
		dl   time.Duration
		mod  func(*models.Product)
		unit float64
	}{
		{"High Urgency", 18 * time.Minute, nil, 12000},
		{"Moderate", 30 * time.Minute, nil, 16000},
		{"Normal", 3 * time.Hour, nil, 20000},
		{"dimatikan produk", 18 * time.Minute, func(p *models.Product) { p.DynamicPricingEnabled = &off }, 20000},
	} {
		t.Run(c.name, func(t *testing.T) {
			buyer, p := pricingFixture(t, c.dl, c.mod)
			resp, err := services.CreateOrder(database.DB, buyer.ID, orderReq(p, 1, nil), fakePayment{})
			if err != nil || resp.UnitPrice != c.unit {
				t.Fatalf("err=%v resp=%+v, want unit %v", err, resp, c.unit)
			}
		})
	}
}

func TestCreateOrderPriceChanged409(t *testing.T) {
	buyer, p := pricingFixture(t, 30*time.Minute, nil) // Moderate: unit 16000
	app := fiber.New()
	app.Post("/orders", func(c *fiber.Ctx) error {
		c.Locals("user", &JWTClaims{UserID: buyer.ID, Role: models.RoleCustomer})
		return NewOrderHandler(nil).CreateOrder(c)
	})
	body := fmt.Sprintf(`{"product_id":%d,"quantity":2,"billing_name":"Tes","billing_phone":"0812","expected_unit_price":15000}`, p.ID)
	req := httptest.NewRequest("POST", "/orders", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	json.NewDecoder(resp.Body).Decode(&got)
	if resp.StatusCode != fiber.StatusConflict || got["code"] != "PRICE_CHANGED" || got["unit_price"] != 16000.0 || got["expected_unit_price"] != 15000.0 {
		t.Fatalf("status %d body %v", resp.StatusCode, got)
	}
	if s := productStock(t, p.ID); s != 10 {
		t.Fatalf("stok berkurang jadi %d", s)
	}
	if n := orderCount(t, p.ID); n != 0 {
		t.Fatalf("order dibuat (%d) walau 409", n)
	}

	// expected = harga server -> lanjut dengan harga server.
	exp := 16000.0
	ok, err := services.CreateOrder(database.DB, buyer.ID, orderReq(p, 1, &exp), fakePayment{})
	if err != nil || ok.UnitPrice != 16000 {
		t.Fatalf("expected = harga server: err=%v resp=%+v", err, ok)
	}
}

// K8: gateway gagal -> ErrPaymentInitFailed (502 di handler), stok kembali, order tidak tersimpan.
func TestCreateOrderPaymentFailRollsBack(t *testing.T) {
	buyer, p := pricingFixture(t, 18*time.Minute, nil)
	_, err := services.CreateOrder(database.DB, buyer.ID, orderReq(p, 3, nil), fakePayment{fail: true})
	if !errors.Is(err, services.ErrPaymentInitFailed) {
		t.Fatalf("err = %v, want ErrPaymentInitFailed", err)
	}
	if code, body := mapOrderError(t, err); code != fiber.StatusBadGateway || body["code"] != "PAYMENT_INIT_FAILED" {
		t.Fatalf("mapping: %d %v", code, body)
	}
	if s := productStock(t, p.ID); s != 10 {
		t.Fatalf("stok %d, want 10 (rollback)", s)
	}
	if n := orderCount(t, p.ID); n != 0 {
		t.Fatalf("order tersimpan (%d) walau payment gagal", n)
	}
}

// Error CreateOrder dari DB nyata lewat handler (gagal sebelum payment, jadi xendit nil aman).
func TestCreateOrderErrorCodesDB(t *testing.T) {
	buyer, p := pricingFixture(t, 18*time.Minute, nil)
	_, inactive := pricingFixture(t, 18*time.Minute, func(p *models.Product) { p.Status = models.ProductStatusHabis })
	app := fiber.New()
	app.Post("/orders", func(c *fiber.Ctx) error {
		c.Locals("user", &JWTClaims{UserID: buyer.ID, Role: models.RoleCustomer})
		return NewOrderHandler(nil).CreateOrder(c)
	})
	for _, c := range []struct {
		id     uint
		qty    int
		status int
		code   string
	}{
		{4_000_000_000, 1, fiber.StatusNotFound, "PRODUCT_NOT_FOUND"},
		{inactive.ID, 1, fiber.StatusConflict, "PRODUCT_INACTIVE"},
		{p.ID, 11, fiber.StatusConflict, "INSUFFICIENT_STOCK"},
	} {
		body := fmt.Sprintf(`{"product_id":%d,"quantity":%d,"billing_name":"Tes","billing_phone":"0812"}`, c.id, c.qty)
		req := httptest.NewRequest("POST", "/orders", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req, -1)
		if err != nil {
			t.Fatal(err)
		}
		var got map[string]any
		json.NewDecoder(resp.Body).Decode(&got)
		if resp.StatusCode != c.status || got["code"] != c.code {
			t.Errorf("produk %d qty %d: %d %v, want %d %s", c.id, c.qty, resp.StatusCode, got, c.status, c.code)
		}
	}
}

func mapOrderError(t *testing.T, err error) (int, map[string]any) {
	t.Helper()
	app := fiber.New()
	app.Get("/", func(c *fiber.Ctx) error { return createOrderError(c, err) })
	resp, e := app.Test(httptest.NewRequest("GET", "/", nil), -1)
	if e != nil {
		t.Fatal(e)
	}
	var body map[string]any
	json.NewDecoder(resp.Body).Decode(&body)
	return resp.StatusCode, body
}

func TestCreateOrderErrorMapping(t *testing.T) {
	for _, c := range []struct {
		err    error
		status int
		code   any
	}{
		{services.ErrProductNotFound, 404, "PRODUCT_NOT_FOUND"},
		{services.ErrProductInactive, 409, "PRODUCT_INACTIVE"},
		{services.ErrProductExpired, 409, "PRODUCT_EXPIRED"},
		{services.ErrPickupDeadlinePassed, 409, "PICKUP_DEADLINE_PASSED"},
		{services.ErrInsufficientStock, 409, "INSUFFICIENT_STOCK"},
		{services.ErrProductWeightInvalid, 409, "PRODUCT_WEIGHT_INVALID"},
		{services.ErrProductUnsafe, 409, "PRODUCT_UNSAFE"},
		{fmt.Errorf("%w: timeout", services.ErrPaymentInitFailed), 502, "PAYMENT_INIT_FAILED"},
		{&services.PriceChangedError{UnitPrice: 16000, ExpectedUnitPrice: 15000}, 409, "PRICE_CHANGED"},
		{errors.New("koneksi DB putus"), 500, nil},
	} {
		status, body := mapOrderError(t, c.err)
		if status != c.status || body["code"] != c.code || body["error"] == nil {
			t.Errorf("%v: %d %v, want %d %v", c.err, status, body, c.status, c.code)
		}
	}
}
