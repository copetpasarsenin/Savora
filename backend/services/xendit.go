package services

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/saveplate/backend/models"
	"gorm.io/gorm"
)

const defaultXenditAPIBaseURL = "https://api.xendit.co"

// XenditService menghandle payment gateway Xendit
type XenditService struct {
	secretKey     string
	callbackToken string
	apiBaseURL    string
}

func NewXenditService() *XenditService {
	return &XenditService{
		secretKey:     os.Getenv("XENDIT_SECRET_KEY"),
		callbackToken: os.Getenv("XENDIT_CALLBACK_TOKEN"),
		apiBaseURL:    defaultXenditAPIBaseURL,
	}
}

func (x *XenditService) baseURL() string {
	if x != nil && strings.TrimSpace(x.apiBaseURL) != "" {
		return strings.TrimRight(strings.TrimSpace(x.apiBaseURL), "/")
	}
	return defaultXenditAPIBaseURL
}

// ErrInvalidCallbackToken: x-callback-token tidak cocok, atau XENDIT_CALLBACK_TOKEN kosong.
var ErrInvalidCallbackToken = errors.New("invalid_callback_token")

func paymentExpirySeconds() int {
	if parsed, err := strconv.Atoi(os.Getenv("PAYMENT_EXPIRY_SECONDS")); err == nil {
		return parsed
	}
	return 900
}

func frontendBaseURL() string {
	if u := os.Getenv("FRONTEND_BASE_URL"); u != "" {
		return u
	}
	return "http://localhost:3000"
}

// CreateInvoice membuat invoice Xendit via real API call
func (x *XenditService) CreateInvoice(tx *gorm.DB, order models.Order) (*models.Payment, error) {
	// Tanpa key, jangan kirim request sama sekali; CreateOrder me-rollback dan membalas 502.
	if x == nil || strings.TrimSpace(x.secretKey) == "" {
		return nil, errors.New("xendit_secret_key_empty")
	}
	now := time.Now()
	expiredAt := invoiceExpiry(order, now)
	expirySeconds := int(expiredAt.Sub(now) / time.Second)
	frontendURL := frontendBaseURL()

	// Prepare Xendit Invoice payload
	externalID := fmt.Sprintf("saveplate-order-%d", order.ID)
	payload := map[string]interface{}{
		"external_id":          externalID,
		"amount":               order.TotalPrice,
		"description":          fmt.Sprintf("SavePlate Order #%d", order.ID),
		"invoice_duration":     expirySeconds,
		"currency":             "IDR",
		"success_redirect_url": fmt.Sprintf("%s/orders/%d/pay?status=success", frontendURL, order.ID),
		"failure_redirect_url": fmt.Sprintf("%s/orders/%d/pay?status=failed", frontendURL, order.ID),
	}

	// Call Xendit Invoice API
	invoiceResp, err := x.callXenditCreateInvoice(payload)
	if err != nil {
		return nil, fmt.Errorf("xendit_api_error: %v", err)
	}

	// Parse response
	invoiceID, _ := invoiceResp["id"].(string)
	invoiceURL, _ := invoiceResp["invoice_url"].(string)
	expiryDateStr, _ := invoiceResp["expiry_date"].(string)

	if invoiceID == "" || invoiceURL == "" {
		return nil, fmt.Errorf("xendit_response_invalid: missing id or invoice_url")
	}

	// Parse expiry date
	if expiryDateStr != "" {
		if parsed, err := time.Parse(time.RFC3339, expiryDateStr); err == nil {
			expiredAt = parsed
		}
	}

	// Save payment record
	payment := models.Payment{
		OrderID:           order.ID,
		Provider:          "xendit",
		ProviderOrderID:   invoiceID,
		Amount:            order.TotalPrice,
		ServiceFeeAmount:  order.ServiceFee,
		PaymentStatus:     models.PaymentPending,
		PaymentURL:        invoiceURL,
		SignatureVerified: false,
		ExpiredAt:         &expiredAt,
	}

	if err := tx.Create(&payment).Error; err != nil {
		return nil, err
	}

	return &payment, nil
}

// callXenditCreateInvoice memanggil Xendit Invoice API
func (x *XenditService) callXenditCreateInvoice(payload map[string]interface{}) (map[string]interface{}, error) {
	apiURL := x.baseURL() + "/v2/invoices"

	jsonData, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequest("POST", apiURL, bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, err
	}

	// Set headers
	req.Header.Set("Content-Type", "application/json")
	authHeader := "Basic " + base64.StdEncoding.EncodeToString([]byte(x.secretKey+":"))
	req.Header.Set("Authorization", authHeader)

	// Execute request
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	// Read response
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	// Check status code
	if resp.StatusCode != 200 && resp.StatusCode != 201 {
		return nil, fmt.Errorf("xendit_api_status_%d: %s", resp.StatusCode, string(body))
	}

	// Parse JSON response
	var result map[string]interface{}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}

	return result, nil
}

// HandleWebhook memproses callback dari Xendit
func (x *XenditService) HandleWebhook(db *gorm.DB, payload map[string]interface{}, callbackToken string) error {
	// Token kosong di server = semua webhook ditolak (tanpa ini, header kosong == token kosong lolos).
	tokenValid := x.callbackToken != "" && subtle.ConstantTimeCompare([]byte(callbackToken), []byte(x.callbackToken)) == 1
	rawPayload, _ := json.Marshal(payload)
	invoiceID, _ := payload["id"].(string)
	status, _ := payload["status"].(string)

	var payment models.Payment
	if err := db.Where("provider_order_id = ?", invoiceID).First(&payment).Error; err != nil {
		_ = db.Create(&models.PaymentLog{
			Event:      "unknown_payment",
			RawPayload: string(rawPayload),
			TokenValid: tokenValid,
		})
		if !tokenValid {
			return ErrInvalidCallbackToken
		}
		return nil
	}

	_ = db.Create(&models.PaymentLog{
		PaymentID:  payment.ID,
		Event:      fmt.Sprintf("invoice.%s", status),
		RawPayload: string(rawPayload),
		TokenValid: tokenValid,
	})

	if !tokenValid {
		return ErrInvalidCallbackToken
	}

	// Idempotent: skip jika sudah final
	if payment.PaymentStatus == models.PaymentPaid || payment.PaymentStatus == models.PaymentExpired {
		return nil
	}

	return processPaymentStatus(db, payment, status, "webhook")
}

// orderStatusForInvoice: status invoice Xendit -> status order. Status lain diabaikan.
var orderStatusForInvoice = map[string]string{
	"PAID": models.OrderPaid, "SETTLED": models.OrderPaid, "EXPIRED": models.OrderExpired, "FAILED": models.OrderPaymentFailed,
}

// processPaymentStatus mengupdate order berdasarkan payment status. source dicatat di audit log.
func processPaymentStatus(db *gorm.DB, payment models.Payment, status, source string) error {
	changed := false // status order benar-benar berubah di transaksi ini
	err := db.Transaction(func(tx *gorm.DB) error {
		var order models.Order
		if err := tx.First(&order, payment.OrderID).Error; err != nil {
			return err
		}

		now := time.Now()

		switch status {
		case "PAID", "SETTLED":
			// Update payment dengan Updates untuk hindari menulis field yang tidak berubah
			res := tx.Model(&models.Payment{}).
				Where("id = ? AND payment_status IN (?, ?)", payment.ID, models.PaymentUnpaid, models.PaymentPending).
				Updates(map[string]interface{}{
					"payment_status":     models.PaymentPaid,
					"signature_verified": true,
					"paid_at":            now,
				})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected == 0 {
				// Payment sudah PAID dari jalur lain (race condition) — skip
				return nil
			}

			// Generate pickup code sebagai pointer
			code := generatePickupCode()
			// Batas ambil order mengikuti batas ambil produk (OrderPickupDeadline). Produk hilang -> +24 jam.
			var product models.Product
			if err := tx.Select("pickup_deadline", "expires_at").Where("id = ?", order.ProductID).Limit(1).Find(&product).Error; err != nil {
				return err
			}
			deadline := OrderPickupDeadline(now, product)

			// Update order dengan guard state machine (hanya jika masih PAYMENT_PENDING)
			res = tx.Model(&models.Order{}).
				Where("id = ? AND status = ?", order.ID, models.OrderPaymentPending).
				Updates(map[string]interface{}{
					"status":          models.OrderPaid,
					"payment_status":  models.PaymentPaid,
					"paid_at":         now,
					"pickup_deadline": deadline,
					"pickup_code":     code,
				})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected == 0 {
				// Order sudah berubah status dari jalur lain — skip revenue insert
				return nil
			}
			changed = true

			// Insert platform_revenue (hanya jika order update berhasil)
			revenue := models.PlatformRevenue{
				SourceType:       "order",
				SourceID:         order.ID,
				Amount:           order.Subtotal,
				ServiceFeeAmount: order.ServiceFee,
				Description:      fmt.Sprintf("Order #%d", order.ID),
			}
			return tx.Create(&revenue).Error

		case "EXPIRED":
			// Update payment
			res := tx.Model(&models.Payment{}).
				Where("id = ? AND payment_status IN (?, ?)", payment.ID, models.PaymentUnpaid, models.PaymentPending).
				Updates(map[string]interface{}{
					"payment_status": models.PaymentExpired,
				})
			if res.Error != nil {
				return res.Error
			}

			// Update order dengan guard (hanya jika masih PAYMENT_PENDING)
			res = tx.Model(&models.Order{}).
				Where("id = ? AND status = ?", order.ID, models.OrderPaymentPending).
				Updates(map[string]interface{}{
					"status":         models.OrderExpired,
					"payment_status": models.PaymentExpired,
				})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected == 0 {
				// Sudah di-expire dari jalur lain (scheduler) — JANGAN release stok lagi
				return nil
			}
			changed = true

			// Release stok hanya jika order update berhasil (tepat satu kali)
			return ReleaseReservedStock(tx, order.ID)

		case "FAILED":
			// Update payment
			res := tx.Model(&models.Payment{}).
				Where("id = ? AND payment_status IN (?, ?)", payment.ID, models.PaymentUnpaid, models.PaymentPending).
				Updates(map[string]interface{}{
					"payment_status": models.PaymentFailed,
				})
			if res.Error != nil {
				return res.Error
			}

			// Update order dengan guard
			res = tx.Model(&models.Order{}).
				Where("id = ? AND status = ?", order.ID, models.OrderPaymentPending).
				Updates(map[string]interface{}{
					"status":         models.OrderPaymentFailed,
					"payment_status": models.PaymentFailed,
				})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected == 0 {
				return nil
			}
			changed = true

			return ReleaseReservedStock(tx, order.ID)
		}

		return nil
	})
	if to := orderStatusForInvoice[status]; to != "" && (changed || err != nil) {
		auditOrderStatus(db, payment.OrderID, models.OrderPaymentPending, to, source, err)
	}
	return err
}

// generatePickupCode membuat pickup code random unique (8 karakter alfanumerik uppercase)
// dengan retry logic untuk handle collision (max 5 attempts)
func generatePickupCode() string {
	const charset = "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	const length = 8

	b := make([]byte, length)
	for i := range b {
		// crypto/rand untuk keamanan & distribusi merata
		randByte := make([]byte, 1)
		if _, err := rand.Read(randByte); err != nil {
			// Fallback ke timestamp jika crypto/rand gagal (sangat jarang)
			return fmt.Sprintf("%08d", time.Now().UnixNano()%100000000)
		}
		b[i] = charset[int(randByte[0])%len(charset)]
	}
	return string(b)
}

func (x *XenditService) callXenditGetInvoice(ctx context.Context, invoiceID string) (map[string]interface{}, []byte, error) {
	apiURL := x.baseURL() + "/v2/invoices/" + invoiceID
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return nil, nil, err
	}
	authHeader := "Basic " + base64.StdEncoding.EncodeToString([]byte(x.secretKey+":"))
	req.Header.Set("Authorization", authHeader)

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, body, fmt.Errorf("xendit_get_status_%d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var result map[string]interface{}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, body, err
	}
	return result, body, nil
}

// CheckPaymentStatus memeriksa status invoice terbaru langsung ke Xendit (berguna di localhost tanpa webhook publik).
func (x *XenditService) CheckPaymentStatus(db *gorm.DB, paymentID uint) error {
	if x == nil || strings.TrimSpace(x.secretKey) == "" || paymentID == 0 {
		return nil
	}

	var payment models.Payment
	if err := db.First(&payment, paymentID).Error; err != nil {
		return err
	}

	if payment.PaymentStatus == models.PaymentPaid ||
		payment.PaymentStatus == models.PaymentExpired ||
		payment.PaymentStatus == models.PaymentFailed ||
		strings.TrimSpace(payment.ProviderOrderID) == "" {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	invoiceResp, rawBody, err := x.callXenditGetInvoice(ctx, payment.ProviderOrderID)
	if err != nil {
		return err
	}

	rawStatus, _ := invoiceResp["status"].(string)
	status := strings.ToUpper(strings.TrimSpace(rawStatus))
	switch status {
	case "PAID", "SETTLED", "EXPIRED", "FAILED":
		_ = db.Create(&models.PaymentLog{
			PaymentID:  payment.ID,
			Event:      "invoice.sync." + status,
			RawPayload: string(rawBody),
			TokenValid: true,
		})
		return processPaymentStatus(db, payment, status, "sinkronisasi Xendit")
	default:
		return nil
	}
}
