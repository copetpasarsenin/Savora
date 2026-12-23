package handlers

import (
	"fmt"
	"testing"
	"time"

	"github.com/saveplate/backend/database"
	"github.com/saveplate/backend/models"
	"github.com/saveplate/backend/services"
)

func near(t *testing.T, what string, got, want time.Time) {
	t.Helper()
	if d := got.Sub(want); d < -2*time.Second || d > 2*time.Second {
		t.Fatalf("%s = %v, want ≈ %v (selisih %v)", what, got, want, d)
	}
}

// devOrderPaid: order via DevPaymentService lalu webhook PAID dev, persis jalur run-local.
func devOrderPaid(t *testing.T, deadline time.Duration) (models.Product, models.Order, time.Time) {
	t.Helper()
	t.Setenv("XENDIT_CALLBACK_TOKEN", "tok-test")
	t.Setenv("PAYMENT_EXPIRY_SECONDS", "")
	buyer, p := pricingFixture(t, deadline, nil)
	cleanupSQL(t, "DELETE FROM platform_revenue WHERE source_type = ? AND source_id IN (SELECT id FROM orders WHERE product_id = ?)", models.RevenueSourceOrder, p.ID)
	cleanupSQL(t, "DELETE FROM payment_logs WHERE payment_id IN (SELECT id FROM payments WHERE order_id IN (SELECT id FROM orders WHERE product_id = ?))", p.ID)

	dev := services.NewDevPaymentService()
	created := time.Now()
	resp, err := services.CreateOrder(database.DB, buyer.ID, orderReq(p, 1, nil), dev)
	if err != nil {
		t.Fatal(err)
	}
	if err := dev.HandleWebhook(database.DB, map[string]interface{}{"id": fmt.Sprintf("dev-%d", resp.OrderID), "status": "PAID"}, "tok-test"); err != nil {
		t.Fatal(err)
	}
	var o models.Order
	if err := database.DB.Preload("Payment").First(&o, resp.OrderID).Error; err != nil {
		t.Fatal(err)
	}
	if err := database.DB.First(&p, p.ID).Error; err != nil {
		t.Fatal(err)
	}
	if o.Status != models.OrderPaid || o.PickupDeadline == nil || o.PaidAt == nil {
		t.Fatalf("order setelah PAID: status=%s pickup=%v paid=%v", o.Status, o.PickupDeadline, o.PaidAt)
	}
	return p, o, created
}

func TestDevWebhookPaidPickupFollowsProduct(t *testing.T) {
	p, o, created := devOrderPaid(t, 40*time.Minute)

	// Batas ambil order = batas ambil produk (bukan paid_at + 24 jam).
	near(t, "pickup_deadline order", *o.PickupDeadline, *p.PickupDeadline)
	// Batas produk 40 menit lagi -> batas bayar tetap aturan lama 15 menit.
	near(t, "reserved_until", o.ReservedUntil, created.Add(15*time.Minute))
	if o.Payment == nil || o.Payment.ExpiredAt == nil {
		t.Fatal("payment dev tanpa expired_at")
	}
	near(t, "payment.expired_at", *o.Payment.ExpiredAt, created.Add(15*time.Minute))

	// NO_SHOW terpicu dari nilai baru: belum sebelum batas produk, sudah sesudahnya.
	sched := services.NewSchedulerService(database.DB)
	sched.ProcessNoShowAt(p.PickupDeadline.Add(-time.Second))
	var got models.Order
	database.DB.First(&got, o.ID)
	if got.Status != models.OrderPaid {
		t.Fatalf("sebelum batas: status %s, want PAID", got.Status)
	}
	sched.ProcessNoShowAt(p.PickupDeadline.Add(time.Second))
	database.DB.First(&got, o.ID)
	if got.Status != models.OrderNoShow {
		t.Fatalf("sesudah batas produk: status %s, want NO_SHOW", got.Status)
	}
}

func TestDevOrderNearDeadlinePayWindowAndFloor(t *testing.T) {
	// Produk paling mepet yang masih bisa dipesan: sisa sedikit di atas t_buf (di bawahnya DEADLINE_UNREACHABLE).
	p, o, created := devOrderPaid(t, 16*time.Minute)

	near(t, "reserved_until", o.ReservedUntil, created.Add(15*time.Minute))
	if o.Payment == nil || o.Payment.ExpiredAt == nil {
		t.Fatal("payment dev tanpa expired_at")
	}
	near(t, "payment.expired_at", *o.Payment.ExpiredAt, created.Add(15*time.Minute))
	near(t, "pickup_deadline order", *o.PickupDeadline, *p.PickupDeadline)
	// Lantai t_buf: pembayaran yang baru lunas sesudah batas produk tetap dapat batas ambil paid_at + t_buf.
	late := p.PickupDeadline.Add(time.Minute)
	near(t, "pickup_deadline lunas terlambat", services.OrderPickupDeadline(late, p), late.Add(15*time.Minute))
}
