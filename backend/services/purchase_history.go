package services

import (
	"sort"
	"time"

	"github.com/saveplate/backend/models"
	"gorm.io/gorm"
)

// purchaseHistoryCap = batas pengaman jumlah order yang dibaca per pembeli.
const purchaseHistoryCap = 500

// PurchaseEvent adalah satu pembelian sah di riwayat pembeli (H_u, Pers. 10).
type PurchaseEvent struct {
	OrderID uint
	Product models.Product
	TE      time.Time // t_e = PaidAt, fallback CreatedAt
}

// LoadPurchaseHistory membaca riwayat pembelian sah customer: order lunas (PAID),
// terbaru dulu, satu entri per order, maksimal purchaseHistoryCap.
func LoadPurchaseHistory(db *gorm.DB, customerID uint) ([]PurchaseEvent, error) {
	var orders []models.Order
	err := db.Preload("Product").
		Where("customer_id = ? AND payment_status = ?", customerID, models.PaymentPaid).
		Order("COALESCE(paid_at, created_at) DESC, id DESC").
		Limit(purchaseHistoryCap).
		Find(&orders).Error
	if err != nil {
		return nil, err
	}
	return PurchaseHistoryFromOrders(orders), nil
}

// PurchaseHistoryFromOrders menyaring order mentah jadi riwayat sah: payment PAID, status bukan
// CANCELLED/EXPIRED, produk ada, unik per order, urut t_e desc, maksimal purchaseHistoryCap.
func PurchaseHistoryFromOrders(orders []models.Order) []PurchaseEvent {
	seen := make(map[uint]bool, len(orders))
	out := make([]PurchaseEvent, 0, len(orders))
	for _, o := range orders {
		if o.PaymentStatus != models.PaymentPaid ||
			o.Status == models.OrderCancelled || o.Status == models.OrderExpired ||
			o.Product.ID == 0 || seen[o.ID] {
			continue
		}
		seen[o.ID] = true
		te := o.CreatedAt
		if o.PaidAt != nil {
			te = *o.PaidAt
		}
		out = append(out, PurchaseEvent{OrderID: o.ID, Product: o.Product, TE: te})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].TE.Equal(out[j].TE) {
			return out[i].TE.After(out[j].TE)
		}
		return out[i].OrderID > out[j].OrderID
	})
	if len(out) > purchaseHistoryCap {
		out = out[:purchaseHistoryCap]
	}
	return out
}
