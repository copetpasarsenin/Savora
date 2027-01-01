package services

import (
	"log"
	"time"

	"github.com/saveplate/backend/models"
	"gorm.io/gorm"
)

// SchedulerService menangani cron jobs untuk payment expiry & no-show
type SchedulerService struct {
	db *gorm.DB
}

func NewSchedulerService(db *gorm.DB) *SchedulerService {
	return &SchedulerService{db: db}
}

// ExpireStalePayments menandai payment PENDING yang melewati expired_at
// Fallback bila webhook Xendit tidak sampai
func (s *SchedulerService) ExpireStalePayments() {
	now := time.Now()

	var payments []models.Payment
	err := s.db.Where("payment_status = ? AND expired_at < ?", models.PaymentPending, now).
		Find(&payments).Error

	if err != nil {
		log.Printf("❌ Scheduler: failed to fetch stale payments: %v", err)
		return
	}

	if len(payments) == 0 {
		return // tidak ada payment expired
	}

	log.Printf("⏰ Scheduler: found %d expired payments, processing...", len(payments))

	for _, payment := range payments {
		changed := false // status order benar-benar berubah di transaksi ini
		err := s.db.Transaction(func(tx *gorm.DB) error {
			// Update payment dengan Updates untuk hindari menulis semua field
			res := tx.Model(&models.Payment{}).
				Where("id = ? AND payment_status = ?", payment.ID, models.PaymentPending).
				Updates(map[string]interface{}{
					"payment_status": models.PaymentExpired,
				})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected == 0 {
				// Payment sudah diproses jalur lain (webhook) — skip
				return nil
			}

			// Update order dengan guard state machine (hanya jika masih PAYMENT_PENDING)
			res = tx.Model(&models.Order{}).
				Where("id = ? AND status = ?", payment.OrderID, models.OrderPaymentPending).
				Updates(map[string]interface{}{
					"status":         models.OrderExpired,
					"payment_status": models.PaymentExpired,
				})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected == 0 {
				// Order sudah expired dari webhook — JANGAN release stok lagi
				return nil
			}
			changed = true

			// Release stok hanya jika order update berhasil (tepat satu kali)
			return ReleaseReservedStock(tx, payment.OrderID)
		})

		if changed || err != nil {
			auditOrderStatus(s.db, payment.OrderID, models.OrderPaymentPending, models.OrderExpired, "scheduler", err)
		}
		if err != nil {
			log.Printf("❌ Scheduler: failed to expire payment %d: %v", payment.ID, err)
		} else {
			log.Printf("✅ Scheduler: expired payment %d, order %d", payment.ID, payment.OrderID)
		}
	}
}

// ProcessNoShow menandai order Paid/Ready yang melewati pickup_deadline
func (s *SchedulerService) ProcessNoShow() { s.ProcessNoShowAt(time.Now()) }

// ProcessNoShowAt = ProcessNoShow dengan jam yang disuntik (seam tes).
func (s *SchedulerService) ProcessNoShowAt(now time.Time) {
	var orders []models.Order
	err := s.db.Where("status IN (?, ?) AND pickup_deadline < ?",
		models.OrderPaid, models.OrderReadyForPickup, now).
		Find(&orders).Error

	if err != nil {
		log.Printf("❌ Scheduler: failed to fetch no-show orders: %v", err)
		return
	}

	if len(orders) == 0 {
		return
	}

	log.Printf("⏰ Scheduler: found %d no-show orders, processing...", len(orders))

	for _, order := range orders {
		// Guard atomik agar tidak menimpa order yang baru saja diverifikasi pickup
		res := s.db.Model(&models.Order{}).
			Where("id = ? AND status IN (?, ?)", order.ID, models.OrderPaid, models.OrderReadyForPickup).
			Update("status", models.OrderNoShow)
		if res.Error != nil || res.RowsAffected > 0 {
			auditOrderStatus(s.db, order.ID, order.Status, models.OrderNoShow, "scheduler", res.Error)
		}
		if res.Error != nil {
			log.Printf("❌ Scheduler: failed to mark no-show order %d: %v", order.ID, res.Error)
		} else if res.RowsAffected > 0 {
			log.Printf("✅ Scheduler: marked order %d as no-show", order.ID)
		}
	}
}

// RunScheduler menjalankan semua scheduler jobs setiap 1 menit
func (s *SchedulerService) RunScheduler() {
	ticker := time.NewTicker(1 * time.Minute)
	log.Println("🕐 Scheduler started (runs every 1 minute)")

	for range ticker.C {
		s.ExpireStalePayments()
		s.ProcessNoShow()
	}
}
