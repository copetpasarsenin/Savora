package main

import (
	"fmt"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/saveplate/backend/models"
	"github.com/saveplate/backend/services"
	"gorm.io/gorm"
)

// Temuan F-19: UMKM atau Admin bisa menandai order lunas lewat PATCH /api/orders/:id/status. Diuji lewat route asli.

const statusBuyerID = 104

// statusApp menyiapkan aplikasi, token pemilik, Admin, dan pembeli, serta pembuat order dengan status tertentu.
func statusApp(t *testing.T) (app *fiber.App, auth map[string]string, newOrder func(t *testing.T, status string) uint) {
	t.Helper()
	routeDB(t)
	freshAuditLimit(t)
	app = payApp(t)
	auth = map[string]string{
		"UMKM pemilik": bearer(t, testOwnerID, models.RoleUmkm),
		"Admin":        bearer(t, 1, models.RoleAdmin),
		"UMKM lain":    bearer(t, testOtherID, models.RoleUmkm),
		"Customer":     bearer(t, statusBuyerID, models.RoleCustomer),
	}
	p := seedProduct(t, models.ProductStatusAktif)
	if err := services.DB.Exec("UPDATE products SET stock = 100 WHERE id = ?", p.ID).Error; err != nil {
		t.Fatal(err)
	}
	return app, auth, func(t *testing.T, status string) uint {
		t.Helper()
		id := createOrder(t, app, auth["Customer"], p.ID)
		setOrder(t, id, status)
		if status != models.OrderPaymentPending {
			services.DB.Exec("UPDATE orders SET payment_status = 'PAID' WHERE id = ?", id)
		}
		services.DB.Exec("DELETE FROM audit_logs")
		return id
	}
}

// orderState: seluruh baris order beserta stok produknya, sebagai teks.
func orderState(t *testing.T, id uint) (state string) {
	t.Helper()
	if err := services.DB.Raw("SELECT to_jsonb(o)::text || ' stok=' || p.stock FROM orders o JOIN products p ON p.id = o.product_id WHERE o.id = ?", id).Scan(&state).Error; err != nil || state == "" {
		t.Fatalf("order %d: %q %v", id, state, err)
	}
	return state
}

func orderStatus(t *testing.T, id uint) (status string) {
	t.Helper()
	if err := services.DB.Raw("SELECT status FROM orders WHERE id = ?", id).Scan(&status).Error; err != nil {
		t.Fatal(err)
	}
	return status
}

func patchStatus(t *testing.T, app *fiber.App, auth string, id uint, status string, want int, code, message string) {
	t.Helper()
	wantReply(t, app, status, "PATCH", fmt.Sprintf("/api/orders/%d/status", id), auth, fmt.Sprintf(`{"status":%q}`, status), want, code, message)
}

func TestOrderStatusManualRejectedDB(t *testing.T) {
	app, auth, newOrder := statusApp(t)
	cases := map[string][]string{
		models.OrderPaymentPending: {models.OrderPaid, models.OrderPaymentFailed, models.OrderExpired, models.OrderCancelled,
			models.OrderHelpRequested, models.OrderCreated, "TIDAK_DIKENAL", "paid", ""},
		models.OrderPaid:           {models.OrderHelpRequested, models.OrderCancelled},
		models.OrderReadyForPickup: {models.OrderHelpRequested, models.OrderPaid},
	}
	for _, role := range []string{"UMKM pemilik", "Admin"} {
		for from, targets := range cases {
			for _, to := range targets {
				t.Run(fmt.Sprintf("%s %s ke %q", role, from, to), func(t *testing.T) {
					id := newOrder(t, from)
					before := orderState(t, id)
					patchStatus(t, app, auth[role], id, to, 400, "ORDER_STATUS_NOT_ALLOWED", "Status ini tidak bisa diubah manual")
					if after := orderState(t, id); after != before {
						t.Errorf("order berubah:\nsebelum %s\nsesudah %s", before, after)
					}
					wantAudit(t, "penolakan")
				})
			}
		}
		t.Run(role+" COMPLETED", func(t *testing.T) {
			id := newOrder(t, models.OrderReadyForPickup)
			before := orderState(t, id)
			patchStatus(t, app, auth[role], id, models.OrderCompleted, 400, "", "Gunakan verifikasi kode pickup untuk menyelesaikan pesanan")
			if after := orderState(t, id); after != before {
				t.Errorf("order berubah:\nsebelum %s\nsesudah %s", before, after)
			}
		})
	}
}

func TestOrderStatusNotOwnerDB(t *testing.T) {
	app, auth, newOrder := statusApp(t)
	for _, role := range []string{"UMKM lain", "Customer"} {
		for _, to := range []string{models.OrderPaid, models.OrderReadyForPickup, models.OrderNoShow, "TIDAK_DIKENAL"} {
			t.Run(role+" "+to, func(t *testing.T) {
				id := newOrder(t, models.OrderPaymentPending)
				before := orderState(t, id)
				patchStatus(t, app, auth[role], id, to, 403, "", "Forbidden")
				if after := orderState(t, id); after != before {
					t.Errorf("order berubah:\nsebelum %s\nsesudah %s", before, after)
				}
			})
		}
	}
}

func TestOrderStatusManualAllowedDB(t *testing.T) {
	app, auth, newOrder := statusApp(t)
	for _, role := range []string{"UMKM pemilik", "Admin"} {
		for _, step := range [][2]string{
			{models.OrderPaid, models.OrderReadyForPickup},
			{models.OrderPaid, models.OrderNoShow},
			{models.OrderReadyForPickup, models.OrderNoShow},
		} {
			t.Run(fmt.Sprintf("%s %s ke %s", role, step[0], step[1]), func(t *testing.T) {
				id := newOrder(t, step[0])
				patchStatus(t, app, auth[role], id, step[1], 200, "", "")
				if got := orderStatus(t, id); got != step[1] {
					t.Errorf("status = %s, want %s", got, step[1])
				}
			})
		}
		for _, to := range []string{models.OrderReadyForPickup, models.OrderNoShow} {
			t.Run(fmt.Sprintf("%s belum lunas ke %s", role, to), func(t *testing.T) {
				id := newOrder(t, models.OrderPaymentPending)
				patchStatus(t, app, auth[role], id, to, 400, "", "")
				if got := orderStatus(t, id); got != models.OrderPaymentPending {
					t.Errorf("status = %s, want tetap PAYMENT_PENDING", got)
				}
			})
		}
	}
}

// Percobaan melunasi secara manual ditolak, lalu webhook pembayaran tetap memproses order secara utuh.
func TestOrderStatusWebhookStillPaysDB(t *testing.T) {
	app, auth, newOrder := statusApp(t)
	id := newOrder(t, models.OrderPaymentPending)
	patchStatus(t, app, auth["UMKM pemilik"], id, models.OrderPaid, 400, "ORDER_STATUS_NOT_ALLOWED", "")
	if got := postWebhook(t, app, id, "PAID", "token-webhook-rahasia"); got != 200 {
		t.Fatalf("webhook: %d, want 200", got)
	}
	var got struct {
		Status, PaymentStatus string
		HasCode               bool
		Revenue               int
	}
	if err := services.DB.Raw(`SELECT status, payment_status, pickup_code IS NOT NULL AS has_code,
		(SELECT count(*) FROM platform_revenue WHERE source_type = 'order' AND source_id = orders.id) AS revenue
		FROM orders WHERE id = ?`, id).Scan(&got).Error; err != nil {
		t.Fatal(err)
	}
	if got.Status != models.OrderPaid || got.PaymentStatus != models.PaymentPaid || !got.HasCode || got.Revenue != 1 {
		t.Errorf("setelah webhook: %+v, want PAID, PAID, ada kode pickup, 1 pendapatan", got)
	}
}

// changeBeforeUpdate mengubah status order tepat sebelum UPDATE berikutnya ke tabel orders,
// seperti webhook, scheduler, atau pickup yang selesai di antara pembacaan dan penyimpanan.
func changeBeforeUpdate(t *testing.T, id uint, status string) {
	t.Helper()
	done := false
	if err := services.DB.Callback().Update().Before("gorm:begin_transaction").Register("tes:bersamaan", func(tx *gorm.DB) {
		if done || tx.Statement.Table != "orders" {
			return
		}
		done = true
		if err := tx.Session(&gorm.Session{NewDB: true}).Exec("UPDATE orders SET status = ? WHERE id = ?", status, id).Error; err != nil {
			t.Error(err)
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		services.DB.Callback().Update().Remove("tes:bersamaan")
		if !done {
			t.Error("perubahan bersamaan tidak pernah terjadi")
		}
	})
}

func TestOrderStatusConcurrentChangeDB(t *testing.T) {
	app, auth, newOrder := statusApp(t)
	const changed = "Order sudah diproses atau status berubah"

	for _, to := range []string{models.OrderReadyForPickup, models.OrderNoShow} {
		t.Run("endpoint "+to, func(t *testing.T) {
			id := newOrder(t, models.OrderPaid)
			changeBeforeUpdate(t, id, models.OrderHelpRequested)
			patchStatus(t, app, auth["UMKM pemilik"], id, to, 400, "", changed)
			if got := orderStatus(t, id); got != models.OrderHelpRequested {
				t.Errorf("status = %s, want tetap HELP_REQUESTED", got)
			}
			wantAudit(t, "kalah cepat")
		})
	}
	t.Run("layanan: order lunas tidak menjadi EXPIRED", func(t *testing.T) {
		id := newOrder(t, models.OrderPaymentPending)
		changeBeforeUpdate(t, id, models.OrderPaid)
		if err := services.TransitionOrderStatus(services.DB, id, models.OrderExpired); err == nil || err.Error() != changed {
			t.Errorf("error = %v, want %q", err, changed)
		}
		if got := orderStatus(t, id); got != models.OrderPaid {
			t.Errorf("status = %s, want tetap PAID", got)
		}
	})
}
