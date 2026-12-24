package handlers

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/saveplate/backend/database"
	"github.com/saveplate/backend/models"
)

// listOrdersAs memanggil GET /orders sebagai u dan mengembalikan JSON mentah per id pesanan.
func listOrdersAs(t *testing.T, u models.User) map[uint]map[string]json.RawMessage {
	t.Helper()
	app := fiber.New()
	app.Get("/orders", func(c *fiber.Ctx) error {
		c.Locals("user", &JWTClaims{UserID: u.ID, Email: u.Email, Role: u.Role})
		return NewOrderHandler(nil).GetOrders(c)
	})
	resp, err := app.Test(httptest.NewRequest("GET", "/orders", nil), -1)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != fiber.StatusOK {
		t.Fatalf("GET /orders sebagai %s: status %d", u.Role, resp.StatusCode)
	}
	var list []map[string]json.RawMessage
	if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
		t.Fatalf("respons harus array: %v", err)
	}
	if list == nil {
		t.Fatal("respons null, want array")
	}
	out := map[uint]map[string]json.RawMessage{}
	for _, o := range list {
		var id uint
		if err := json.Unmarshal(o["id"], &id); err != nil {
			t.Fatal(err)
		}
		out[id] = o
	}
	return out
}

func TestGetOrdersReviewSummary(t *testing.T) {
	requireTestDB(t)
	create := func(v interface{}, table string, id func() uint) {
		t.Helper()
		if err := database.DB.Create(v).Error; err != nil {
			t.Fatalf("seed %s: %v", table, err)
		}
		cleanupSQL(t, "DELETE FROM "+table+" WHERE id = ?", id())
	}
	customer := createApprovalUser(t, models.RoleCustomer, "ACTIVE")
	other := createApprovalUser(t, models.RoleCustomer, "ACTIVE")
	seller := createApprovalUser(t, models.RoleUmkm, "ACTIVE")
	admin := createApprovalUser(t, models.RoleAdmin, "ACTIVE")
	p := &models.Product{UmkmID: seller.ID, Name: "Roti Ulasan", Category: "Bakery", Status: models.ProductStatusAktif,
		Stock: 5, InitialStock: 5, WeightPerPortion: 200, OriginalPrice: 30000, RescuePrice: 15000, Tags: []string{}}
	create(p, "products", func() uint { return p.ID })

	cases := []struct {
		name     string
		reviewed bool
		levels   []string
		want     string // "" = level null
	}{
		{"tanpa ulasan", false, nil, ""},
		{"ulasan tanpa keyword", true, nil, ""},
		{"aman", true, []string{models.KeywordAman}, models.KeywordAman},
		{"warning mengalahkan aman", true, []string{models.KeywordAman, models.KeywordWarning, models.KeywordAman}, models.KeywordWarning},
		{"gawat mengalahkan semua", true, []string{models.KeywordAman, models.KeywordGawat, models.KeywordWarning}, models.KeywordGawat},
	}
	orderIDs, reviewIDs := make([]uint, len(cases)), make([]uint, len(cases))
	for i, tc := range cases {
		code := fmt.Sprintf("R%d-%d", customer.ID, i)
		o := &models.Order{ProductID: p.ID, CustomerID: customer.ID, Quantity: 1, Status: models.OrderCompleted,
			PaymentStatus: models.PaymentPaid, PickupCode: &code}
		create(o, "orders", func() uint { return o.ID })
		orderIDs[i] = o.ID
		if !tc.reviewed {
			continue
		}
		r := &models.Review{OrderID: o.ID, ReviewerID: customer.ID, TargetID: seller.ID, Rating: i + 1}
		create(r, "reviews", func() uint { return r.ID })
		reviewIDs[i] = r.ID
		for _, lv := range tc.levels {
			k := &models.ReviewKeyword{ReviewID: r.ID, Keyword: "kw", Level: lv}
			create(k, "review_keywords", func() uint { return k.ID })
		}
	}

	got := listOrdersAs(t, customer)
	if len(got) != len(cases) {
		t.Fatalf("customer melihat %d pesanan, want %d", len(got), len(cases))
	}
	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			o := got[orderIDs[i]]
			raw, ok := o["review"]
			if !ok {
				t.Fatal("field review tidak ada")
			}
			for _, f := range []string{"product", "customer", "status", "total_price", "pickup_code"} {
				if _, ok := o[f]; !ok {
					t.Errorf("field lama %q hilang", f)
				}
			}
			if !tc.reviewed {
				if string(raw) != "null" {
					t.Fatalf("review = %s, want null", raw)
				}
				return
			}
			var r struct {
				ID     uint    `json:"id"`
				Rating int     `json:"rating"`
				Level  *string `json:"level"`
			}
			if err := json.Unmarshal(raw, &r); err != nil {
				t.Fatal(err)
			}
			if r.ID != reviewIDs[i] || r.Rating != i+1 {
				t.Errorf("review = %s, want id %d rating %d", raw, reviewIDs[i], i+1)
			}
			level := ""
			if r.Level != nil {
				level = *r.Level
			}
			if level != tc.want || (tc.want == "" && r.Level != nil) {
				t.Errorf("level = %s, want %q", raw, tc.want)
			}
		})
	}

	for _, u := range []models.User{seller, admin} {
		t.Run("tanpa data ulasan untuk "+u.Role, func(t *testing.T) {
			list := listOrdersAs(t, u)
			for _, id := range orderIDs {
				o, ok := list[id]
				if !ok {
					t.Fatalf("pesanan %d tidak ada", id)
				}
				if raw, ok := o["review"]; ok {
					t.Errorf("review ikut terkirim: %s", raw)
				}
			}
		})
	}
	t.Run("customer tanpa pesanan", func(t *testing.T) {
		if n := len(listOrdersAs(t, other)); n != 0 {
			t.Errorf("dapat %d pesanan, want 0", n)
		}
	})
}
