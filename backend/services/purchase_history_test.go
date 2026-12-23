package services

import (
	"testing"
	"time"

	"github.com/saveplate/backend/models"
)

func TestPurchaseHistoryFromOrders_FilterDedupOrder(t *testing.T) {
	base := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	at := func(h int) *time.Time { v := base.Add(time.Duration(h) * time.Hour); return &v }
	prod := models.Product{ID: 1, Name: "Roti"}
	order := func(id uint, payment, status string, paidAt *time.Time, createdH int) models.Order {
		return models.Order{ID: id, PaymentStatus: payment, Status: status, PaidAt: paidAt, CreatedAt: base.Add(time.Duration(createdH) * time.Hour), Product: prod}
	}

	orders := []models.Order{
		order(1, models.PaymentPaid, models.OrderCompleted, at(5), 4),
		order(2, models.PaymentPaid, models.OrderPaid, nil, 9), // tanpa PaidAt -> t_e = CreatedAt
		order(3, models.PaymentUnpaid, models.OrderCancelled, nil, 20),
		order(4, models.PaymentExpired, models.OrderExpired, nil, 21),
		order(5, models.PaymentUnpaid, models.OrderPaymentPending, nil, 22),
		order(6, models.PaymentPaid, models.OrderCancelled, at(23), 22), // data tak konsisten: batal tetap tidak ikut
		order(7, models.PaymentPaid, models.OrderExpired, at(24), 22),
		order(8, models.PaymentPaid, models.OrderNoShow, at(7), 6),
		order(1, models.PaymentPaid, models.OrderCompleted, at(5), 4),                             // duplikat order 1
		{ID: 9, PaymentStatus: models.PaymentPaid, Status: models.OrderCompleted, PaidAt: at(30)}, // produk hilang
	}

	got := PurchaseHistoryFromOrders(orders)

	wantIDs := []uint{2, 8, 1}
	if len(got) != len(wantIDs) {
		t.Fatalf("got %d events %+v, want order IDs %v", len(got), got, wantIDs)
	}
	for i, id := range wantIDs {
		if got[i].OrderID != id {
			t.Fatalf("event[%d].OrderID = %d, want %d (urut t_e desc)", i, got[i].OrderID, id)
		}
	}
	if !got[0].TE.Equal(base.Add(9 * time.Hour)) {
		t.Fatalf("order 2 tanpa PaidAt: TE = %v, want CreatedAt %v", got[0].TE, base.Add(9*time.Hour))
	}
	if !got[2].TE.Equal(*at(5)) {
		t.Fatalf("order 1: TE = %v, want PaidAt %v", got[2].TE, *at(5))
	}
	if got[2].Product.ID != prod.ID {
		t.Fatalf("produk tidak ikut di event: %+v", got[2])
	}
}

func TestPurchaseHistoryFromOrders_Cap(t *testing.T) {
	base := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	orders := make([]models.Order, 0, purchaseHistoryCap+20)
	for i := 1; i <= purchaseHistoryCap+20; i++ {
		paid := base.Add(time.Duration(i) * time.Minute)
		orders = append(orders, models.Order{ID: uint(i), PaymentStatus: models.PaymentPaid, Status: models.OrderCompleted, PaidAt: &paid, Product: models.Product{ID: 1}})
	}
	got := PurchaseHistoryFromOrders(orders)
	if len(got) != purchaseHistoryCap {
		t.Fatalf("len = %d, want %d", len(got), purchaseHistoryCap)
	}
	if got[0].OrderID != uint(purchaseHistoryCap+20) {
		t.Fatalf("yang dipertahankan harus yang terbaru; got first OrderID %d", got[0].OrderID)
	}
}

func TestPurchaseHistoryFromOrders_Empty(t *testing.T) {
	if got := PurchaseHistoryFromOrders(nil); len(got) != 0 {
		t.Fatalf("got %v, want empty", got)
	}
}
