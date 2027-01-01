package handlers

import (
	"fmt"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/saveplate/backend/database"
	"github.com/saveplate/backend/models"
)

// Temuan F-02: tiket hanya boleh mengubah status order milik pelapor.
func TestCreateTicketOrderOwnerDB(t *testing.T) {
	owner, p := pricingFixture(t, 3*time.Hour, nil)
	other := models.User{Name: "Customer Lain", Email: fmt.Sprintf("f02_%d@test.com", time.Now().UnixNano()), Role: models.RoleCustomer, Status: models.StatusActive}
	other.SetPassword("password123")
	if err := database.DB.Create(&other).Error; err != nil {
		t.Fatal(err)
	}
	cleanupUser(t, other.ID)
	cleanupSQL(t, "DELETE FROM help_tickets WHERE reporter_id IN (?, ?)", owner.ID, other.ID)

	const keluhan = "Kode pickup ditolak"
	cases := []struct {
		name        string
		reporter    uint
		orderID     string // "order" = order milik owner, "" = tidak dikirim
		description string
		wantCode    int
		wantError   string
		wantStatus  string
		wantTickets int64
	}{
		{"pemilik", owner.ID, "order", keluhan, 201, "", "HELP_REQUESTED", 1},
		{"customer lain", other.ID, "order", keluhan, 403, "FORBIDDEN", models.OrderPaid, 0},
		{"order tidak ada", owner.ID, "999999999", keluhan, 404, "ORDER_NOT_FOUND", models.OrderPaid, 0},
		{"tanpa order_id", owner.ID, "", keluhan, 201, "", models.OrderPaid, 1},
		// Postgres menolak byte NUL di kolom text: insert tiket gagal, perubahan status harus ikut batal.
		{"tiket gagal disimpan", owner.ID, "order", `\u0000`, 500, "INTERNAL_ERROR", models.OrderPaid, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			order := models.Order{ProductID: p.ID, CustomerID: owner.ID, Quantity: 1, TotalPrice: 21000,
				Status: models.OrderPaid, PaymentStatus: models.PaymentPaid}
			if err := database.DB.Create(&order).Error; err != nil {
				t.Fatal(err)
			}
			countTickets := func() (n int64) {
				if err := database.DB.Model(&models.HelpTicket{}).Where("reporter_id IN (?, ?)", owner.ID, other.ID).Count(&n).Error; err != nil {
					t.Fatal(err)
				}
				return n
			}
			before := countTickets()

			app := fiber.New()
			app.Post("/help-tickets", func(c *fiber.Ctx) error {
				c.Locals("user", &JWTClaims{UserID: tc.reporter, Role: models.RoleCustomer})
				return c.Next()
			}, CreateTicketHandler)
			orderField := ""
			switch tc.orderID {
			case "":
			case "order":
				orderField = fmt.Sprintf(`"order_id":%d,`, order.ID)
			default:
				orderField = fmt.Sprintf(`"order_id":%s,`, tc.orderID)
			}
			code, resp := sendJSON(t, app, "POST", "/help-tickets",
				fmt.Sprintf(`{%s"category":%q,"description":"%s"}`, orderField, models.CategoryPickupIssue, tc.description))

			errInfo, _ := resp["error"].(map[string]any)
			gotError, _ := errInfo["code"].(string)
			if code != tc.wantCode || gotError != tc.wantError {
				t.Errorf("code=%d error=%q, want %d %q", code, gotError, tc.wantCode, tc.wantError)
			}
			var got models.Order
			if err := database.DB.First(&got, order.ID).Error; err != nil {
				t.Fatal(err)
			}
			if got.Status != tc.wantStatus {
				t.Errorf("status order=%s, want %s", got.Status, tc.wantStatus)
			}
			if n := countTickets() - before; n != tc.wantTickets {
				t.Errorf("tiket bertambah %d, want %d", n, tc.wantTickets)
			}
		})
	}
}
