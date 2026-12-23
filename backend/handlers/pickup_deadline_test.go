package handlers

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/saveplate/backend/database"
	"github.com/saveplate/backend/models"
)

// Produk yang pickup_deadline-nya lewat (expires_at belum) tidak tampil di marketplace dan POST /orders ditolak 409.
func TestPickupDeadlinePassed_HiddenAndNotOrderable(t *testing.T) {
	requireTestDB(t)

	buyer := models.User{Name: "Pembeli Pickup Test", Email: fmt.Sprintf("pickup_%d@test.com", time.Now().UnixNano()), Role: models.RoleCustomer, Status: models.StatusActive}
	buyer.SetPassword("password123")
	if err := database.DB.Create(&buyer).Error; err != nil {
		t.Fatalf("buat user: %v", err)
	}
	cleanupUser(t, buyer.ID)

	now := time.Now()
	past, future := now.Add(-time.Hour), now.Add(3*time.Hour)
	p := models.Product{
		UmkmID: buyer.ID, Name: "Pickup Lewat Test", Category: "Makanan Siap Saji",
		OriginalPrice: 20000, RescuePrice: 10000, MinPrice: 5000, Stock: 3, InitialStock: 3,
		WeightPerPortion: 200, FoodTrustStatus: "Fresh", Status: models.ProductStatusAktif,
		ProductionTime: &past, ExpiresAt: &future, PickupDeadline: &past, Tags: []string{},
	}
	if err := database.DB.Create(&p).Error; err != nil {
		t.Fatalf("buat produk: %v", err)
	}
	cleanupSQL(t, "DELETE FROM products WHERE id = ?", p.ID)

	app := fiber.New()
	app.Get("/marketplace", GetActiveMarketplaceProducts)
	app.Post("/orders", func(c *fiber.Ctx) error {
		c.Locals("user", &JWTClaims{UserID: buyer.ID, Role: models.RoleCustomer})
		return NewOrderHandler(nil).CreateOrder(c)
	})

	resp, err := app.Test(httptest.NewRequest("GET", "/marketplace", nil), -1)
	if err != nil {
		t.Fatal(err)
	}
	var listed []struct {
		ID uint `json:"id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&listed); err != nil {
		t.Fatal(err)
	}
	for _, l := range listed {
		if l.ID == p.ID {
			t.Fatalf("produk %d (pickup_deadline lewat) masih tampil di marketplace", p.ID)
		}
	}

	body := fmt.Sprintf(`{"product_id":%d,"quantity":1,"billing_name":"Tes","billing_phone":"0812"}`, p.ID)
	req := httptest.NewRequest("POST", "/orders", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err = app.Test(req, -1)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != fiber.StatusConflict {
		t.Fatalf("status = %d, want 409", resp.StatusCode)
	}

	var after models.Product
	database.DB.First(&after, p.ID)
	if after.Stock != 3 {
		t.Fatalf("stok berubah jadi %d, seharusnya tetap 3", after.Stock)
	}
}
