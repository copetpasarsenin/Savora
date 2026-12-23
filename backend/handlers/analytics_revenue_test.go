package handlers

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/saveplate/backend/database"
	"github.com/saveplate/backend/models"
)

// Pendapatan UMKM = SUM(orders.subtotal), bukan total_price (fee 5% milik platform).
// Order pra-F7 (unit_price NULL) memakai subtotal tersimpan, tidak dihitung ulang dari harga produk.
func TestUmkmRevenue_UsesSubtotalNotTotalPrice(t *testing.T) {
	requireTestDB(t)

	u := models.User{Name: "UMKM Revenue Test", Email: fmt.Sprintf("rev_%d@test.com", time.Now().UnixNano()), Role: models.RoleUmkm, Status: models.StatusActive}
	u.SetPassword("password123")
	if err := database.DB.Create(&u).Error; err != nil {
		t.Fatalf("buat user: %v", err)
	}
	cleanupUser(t, u.ID)

	now := time.Now()
	future := now.Add(3 * time.Hour)
	// rescue_price sengaja beda dari harga order lama: bukti subtotal tidak dihitung ulang.
	p := models.Product{
		UmkmID: u.ID, Name: "Produk Revenue Test", Category: "Makanan Siap Saji",
		OriginalPrice: 99000, RescuePrice: 77000, MinPrice: 5000, Stock: 5, InitialStock: 10,
		WeightPerPortion: 200, FoodTrustStatus: "Fresh", Status: models.ProductStatusAktif,
		ProductionTime: &now, ExpiresAt: &future, Tags: []string{},
	}
	if err := database.DB.Create(&p).Error; err != nil {
		t.Fatalf("buat produk: %v", err)
	}
	cleanupSQL(t, "DELETE FROM products WHERE id = ?", p.ID)

	unit := 10000.0
	orders := []models.Order{
		// F7: unit_price 10.000 × 2 = 20.000, fee 1.000, total 21.000
		{UnitPrice: &unit, Quantity: 2, Subtotal: 20000, ServiceFee: 1000, TotalPrice: 21000},
		// pra-F7: unit_price NULL, subtotal tersimpan 15.000, fee 750, total 15.750
		{Quantity: 1, Subtotal: 15000, ServiceFee: 750, TotalPrice: 15750},
	}
	for i := range orders {
		o := &orders[i]
		o.ProductID, o.CustomerID = p.ID, u.ID
		o.WeightPerPortionSnapshot = 200
		o.Status, o.PaymentStatus = models.OrderCompleted, models.PaymentPaid
		o.PaymentMethod = models.PaymentMethodXenditSandbox
		o.ReservedUntil, o.CompletedAt = now, &now
		if err := database.DB.Create(o).Error; err != nil {
			t.Fatalf("buat order: %v", err)
		}
		cleanupSQL(t, "DELETE FROM orders WHERE id = ?", o.ID)
	}
	const want = 35000.0 // 20.000 + 15.000; total_price akan memberi 36.750

	app := fiber.New()
	app.Get("/insight/:umkm_id", GetUmkmInsight)
	app.Get("/listing/:umkm_id", GetListingMetrics)

	get := func(path string, out interface{}) {
		t.Helper()
		resp, err := app.Test(httptest.NewRequest("GET", path, nil), -1)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			t.Fatal(err)
		}
	}

	var insight struct {
		TotalRevenue float64 `json:"total_revenue"`
		TopProducts  []struct {
			ProductID uint    `json:"product_id"`
			Revenue   float64 `json:"revenue"`
		} `json:"top_products"`
	}
	get(fmt.Sprintf("/insight/%d", u.ID), &insight)
	if insight.TotalRevenue != want {
		t.Errorf("insight total_revenue = %v, want %v", insight.TotalRevenue, want)
	}
	if len(insight.TopProducts) != 1 || insight.TopProducts[0].Revenue != want {
		t.Errorf("insight top_products = %+v, want revenue %v", insight.TopProducts, want)
	}

	var listing []struct {
		ProductID uint    `json:"product_id"`
		Revenue   float64 `json:"revenue"`
	}
	get(fmt.Sprintf("/listing/%d", u.ID), &listing)
	if len(listing) != 1 || listing[0].Revenue != want {
		t.Errorf("listing-metrics = %+v, want revenue %v", listing, want)
	}
}
