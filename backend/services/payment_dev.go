package services

import (
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/saveplate/backend/models"
	"gorm.io/gorm"
)

// DevPaymentService = pembayaran simulasi untuk run-local (PAYMENT_MODE=dev). Tidak pernah membuka
// koneksi jaringan: CreateInvoice hanya menulis ke DB, dan secretKey XenditService di dalamnya
// sengaja kosong sehingga CheckPaymentStatus warisan selalu no-op. HandleWebhook diwarisi apa
// adanya, jadi "sudah bayar" disimulasikan lewat POST /api/payments/xendit-webhook.
type DevPaymentService struct{ *XenditService }

func NewDevPaymentService() *DevPaymentService {
	return &DevPaymentService{&XenditService{callbackToken: os.Getenv("XENDIT_CALLBACK_TOKEN")}}
}

func (d *DevPaymentService) CreateInvoice(tx *gorm.DB, order models.Order) (*models.Payment, error) {
	expiredAt := time.Now().Add(time.Duration(paymentExpirySeconds()) * time.Second)
	payment := models.Payment{
		OrderID:          order.ID,
		Provider:         "dev",
		ProviderOrderID:  fmt.Sprintf("dev-%d", order.ID),
		Amount:           order.TotalPrice,
		ServiceFeeAmount: order.ServiceFee,
		PaymentStatus:    models.PaymentPending,
		PaymentURL:       fmt.Sprintf("%s/orders/%d/pay", strings.TrimRight(frontendBaseURL(), "/"), order.ID),
		ExpiredAt:        &expiredAt,
	}
	if err := tx.Create(&payment).Error; err != nil {
		return nil, err
	}
	return &payment, nil
}

// NewPaymentServiceFromEnv memilih payment service dari PAYMENT_MODE. Hanya nilai persis "dev"
// yang menyalakan mode dev, dan itu pun hanya bila DB-nya lokal; selain itu selalu Xendit.
func NewPaymentServiceFromEnv() (PaymentService, error) {
	if os.Getenv("XENDIT_CALLBACK_TOKEN") == "" {
		log.Println("⚠️ XENDIT_CALLBACK_TOKEN kosong: semua webhook pembayaran akan ditolak 401")
	}
	switch mode := os.Getenv("PAYMENT_MODE"); mode {
	case "dev":
		dsn, err := dsnFromEnv()
		if err == nil {
			err = CheckLocalDSN(dsn)
		}
		if err != nil {
			return nil, fmt.Errorf("PAYMENT_MODE=dev hanya boleh dengan database lokal: %v", err)
		}
		log.Println("⚠️ PAYMENT_MODE=dev: pembayaran DISIMULASIKAN, tidak ada panggilan Xendit. Jangan pakai di environment rilis.")
		if os.Getenv("XENDIT_SECRET_KEY") != "" {
			log.Println("⚠️ XENDIT_SECRET_KEY diabaikan karena PAYMENT_MODE=dev")
		}
		return NewDevPaymentService(), nil
	case "", "xendit":
	default:
		log.Printf("⚠️ PAYMENT_MODE=%q tidak dikenal, memakai Xendit", mode)
	}
	x := NewXenditService()
	if strings.TrimSpace(x.secretKey) == "" {
		log.Println("⚠️ XENDIT_SECRET_KEY kosong: pembuatan order akan gagal (502 PAYMENT_INIT_FAILED)")
	} else {
		log.Println("✅ Xendit service initialized")
	}
	return x, nil
}
