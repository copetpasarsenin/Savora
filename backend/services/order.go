package services

import (
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/saveplate/backend/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// CalculateServiceFee menghitung service fee 5% dengan pembulatan half-up
func CalculateServiceFee(subtotal float64) float64 {
	fee := subtotal * 0.05
	return math.Round(fee) // pembulatan ke rupiah terdekat
}

// CalculateOrderPrice menghitung breakdown harga order dari harga satuan yang dikunci (unit_price F7).
func CalculateOrderPrice(unitPrice float64, quantity int) (subtotal, serviceFee, total float64) {
	subtotal = unitPrice * float64(quantity)
	serviceFee = CalculateServiceFee(subtotal)
	total = subtotal + serviceFee
	return
}

// ValidateOrderTransition memvalidasi transisi status order
func ValidateOrderTransition(from, to string) error {
	validTransitions := map[string][]string{
		models.OrderCreated:        {models.OrderPaymentPending, models.OrderCancelled},
		models.OrderPaymentPending: {models.OrderPaid, models.OrderPaymentFailed, models.OrderExpired, models.OrderHelpRequested},
		models.OrderPaid:           {models.OrderReadyForPickup, models.OrderNoShow, models.OrderHelpRequested},
		models.OrderReadyForPickup: {models.OrderCompleted, models.OrderNoShow, models.OrderHelpRequested},
	}

	allowed, exists := validTransitions[from]
	if !exists {
		return fmt.Errorf("no valid transitions from status %s", from)
	}

	for _, validTo := range allowed {
		if to == validTo {
			return nil
		}
	}

	return fmt.Errorf("invalid transition from %s to %s", from, to)
}

// ErrOrderStatusChanged: status order sudah diubah proses lain sejak dibaca.
var ErrOrderStatusChanged = errors.New("Order sudah diproses atau status berubah")

// TransitionOrderStatus mengubah status order dengan validasi, hanya bila status yang dibaca masih berlaku.
func TransitionOrderStatus(db *gorm.DB, orderID uint, newStatus string) error {
	var order models.Order
	if err := db.First(&order, orderID).Error; err != nil {
		return err
	}

	if err := ValidateOrderTransition(order.Status, newStatus); err != nil {
		return err
	}

	res := db.Model(&order).Where("status = ?", order.Status).Update("status", newStatus)
	if res.Error == nil && res.RowsAffected == 0 {
		return ErrOrderStatusChanged
	}
	return res.Error
}

// CreateOrderRequest adalah payload request checkout
type CreateOrderRequest struct {
	ProductID    uint   `json:"product_id" binding:"required"`
	Quantity     int    `json:"quantity" binding:"required,min=1"`
	BillingName  string `json:"billing_name" binding:"required"`
	BillingEmail string `json:"billing_email" binding:"required,email"`
	BillingPhone string `json:"billing_phone" binding:"required"`
	CustomerNote string `json:"customer_note"`
	// Harga satuan yang dilihat pembeli. Kosong = rescue_price. Harga server lebih tinggi -> 409 PRICE_CHANGED.
	ExpectedUnitPrice *float64 `json:"expected_unit_price"`
}

// CreateOrderResponse adalah response setelah order dibuat
type CreateOrderResponse struct {
	OrderID       uint      `json:"order_id"`
	Status        string    `json:"status"`
	UnitPrice     float64   `json:"unit_price"`
	Subtotal      float64   `json:"subtotal"`
	ServiceFee    float64   `json:"service_fee"`
	TotalPrice    float64   `json:"total_price"`
	InvoiceURL    string    `json:"invoice_url"`
	ReservedUntil time.Time `json:"reserved_until"`
}

// Error CreateOrder yang diketahui; handler memetakan masing-masing ke status HTTP + code.
var (
	ErrProductNotFound      = errors.New("produk tidak ditemukan")
	ErrProductInactive      = errors.New("produk tidak aktif")
	ErrProductExpired       = errors.New("produk sudah kedaluwarsa")
	ErrPickupDeadlinePassed = errors.New("batas waktu pengambilan produk sudah lewat, produk tidak bisa dipesan lagi")
	ErrDeadlineUnreachable  = errors.New("batas waktu pengambilan produk sudah tidak terkejar, produk tidak bisa dipesan lagi")
	ErrInsufficientStock    = errors.New("stok tidak mencukupi")
	ErrProductWeightInvalid = errors.New("berat produk per porsi harus lebih dari 0 gram")
	ErrProductUnsafe        = errors.New("produk tidak memenuhi standar keamanan pangan")
	ErrPaymentInitFailed    = errors.New("payment_init_failed")
)

// PriceChangedError: harga satuan server naik di atas harga yang dilihat pembeli (409 PRICE_CHANGED).
type PriceChangedError struct {
	UnitPrice, ExpectedUnitPrice float64
}

func (e *PriceChangedError) Error() string {
	return fmt.Sprintf("harga berubah: Rp%.0f, sebelumnya Rp%.0f", e.UnitPrice, e.ExpectedUnitPrice)
}

// CreateOrder membuat order baru dengan reservasi stok dan integrasi payment
func CreateOrder(db *gorm.DB, customerID uint, req CreateOrderRequest, paymentService PaymentService) (*CreateOrderResponse, error) {
	var response CreateOrderResponse

	// Mulai transaksi database
	err := db.Transaction(func(tx *gorm.DB) error {
		// 1. Lock row produk dan validasi
		var product models.Product
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&product, req.ProductID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrProductNotFound
			}
			return err
		}

		// Validasi status produk
		if product.Status != models.ProductStatusAktif {
			return ErrProductInactive
		}

		now := time.Now()
		if product.ExpiresAt != nil && product.ExpiresAt.Before(now) {
			return ErrProductExpired
		}

		if product.PickupDeadline != nil && !product.PickupDeadline.After(now) {
			return ErrPickupDeadlinePassed
		}

		// Veto deadline Pers. (1) dengan t_travel = 0: sisa waktu < t_buf tidak terkejar oleh pembeli mana pun.
		if DeadlineUnreachable(product, now) {
			return ErrDeadlineUnreachable
		}

		// Veto GAWAT (Pers. (1)) juga berlaku di checkout: sumber safety_s sama dengan ranker.
		if gawat, err := SellerIsGawat(tx, product.UmkmID, now); err != nil {
			return err
		} else if gawat {
			return ErrProductSafetyBlocked
		}

		if product.Stock < req.Quantity {
			return ErrInsufficientStock
		}

		// Validasi berat satuan wajib > 0 (fail-closed verified-gram)
		if product.WeightPerPortion <= 0 {
			return ErrProductWeightInvalid
		}

		// Validasi food trust status (guardrail 13.3)
		if IsFTIBlocked(product.FoodTrustStatus) {
			return ErrProductUnsafe
		}

		// 2. Kunci harga server-side (F7) dari baris produk yang sudah dikunci; prior sama dengan list.
		// min_price tidak valid tidak menolak order: harga dinamis off, dijual di rescue_price (§8 #5).
		priors, err := LoadPricingPriors(tx)
		if err != nil {
			return err
		}
		price := PriceProduct(product, priors, now)
		expected := product.RescuePrice
		if req.ExpectedUnitPrice != nil {
			expected = *req.ExpectedUnitPrice
		}
		if price.UnitPrice > expected {
			return &PriceChangedError{UnitPrice: price.UnitPrice, ExpectedUnitPrice: expected}
		}
		subtotal, serviceFee, totalPrice := CalculateOrderPrice(price.UnitPrice, req.Quantity)

		// 3. Kurangi stok (reservasi)
		if err := tx.Model(&product).Update("stock", product.Stock-req.Quantity).Error; err != nil {
			return err
		}

		// 4. Buat order dengan status Created
		// Snapshot berat per porsi saat order dibuat (wi = wP(i)(t_order)).
		// Field ini tidak berubah meski UMKM mengubah weight_per_portion produk setelahnya.
		// Batas bayar dipotong batas ambil produk, dengan lantai minPayWindow.
		reservedUntil := now.Add(payWindow(reserveWindow, productDeadline(product.PickupDeadline, product.ExpiresAt), now))
		order := models.Order{
			ProductID:                req.ProductID,
			CustomerID:               customerID,
			Quantity:                 req.Quantity,
			WeightPerPortionSnapshot: product.WeightPerPortion,
			UnitPrice:                &price.UnitPrice,
			PriceTier:                &price.Tier,
			SUrg:                     &price.SUrg,
			Subtotal:                 subtotal,
			ServiceFee:               serviceFee,
			TotalPrice:               totalPrice,
			PaymentMethod:            models.PaymentMethodXenditSandbox,
			PaymentStatus:            models.PaymentUnpaid,
			Status:                   models.OrderCreated,
			ReservedUntil:            reservedUntil,
		}

		if err := tx.Create(&order).Error; err != nil {
			return err
		}

		// 5. Panggil payment service untuk buat invoice Xendit
		// Salinan dengan Product terisi (untuk invoiceExpiry); order sendiri tidak membawa asosiasi ke Updates.
		invoiceOrder := order
		invoiceOrder.Product = product
		payment, err := paymentService.CreateInvoice(tx, invoiceOrder)
		if err != nil {
			// Rollback akan otomatis handle pengembalian stok
			return fmt.Errorf("%w: %v", ErrPaymentInitFailed, err)
		}

		// 6. Transisi order ke Payment Pending (REVISI #29)
		if err := tx.Model(&order).Updates(map[string]interface{}{
			"status":         models.OrderPaymentPending,
			"payment_status": models.PaymentPending,
		}).Error; err != nil {
			return err
		}

		// Set response
		response = CreateOrderResponse{
			OrderID:       order.ID,
			Status:        order.Status,
			UnitPrice:     price.UnitPrice,
			Subtotal:      order.Subtotal,
			ServiceFee:    order.ServiceFee,
			TotalPrice:    order.TotalPrice,
			InvoiceURL:    payment.PaymentURL,
			ReservedUntil: order.ReservedUntil,
		}

		return nil
	})

	if err != nil {
		return nil, err
	}

	return &response, nil
}

// ReleaseReservedStock mengembalikan stok yang di-reserve
func ReleaseReservedStock(db *gorm.DB, orderID uint) error {
	var order models.Order
	if err := db.Preload("Product").First(&order, orderID).Error; err != nil {
		return err
	}

	// Kembalikan stok
	return db.Model(&models.Product{}).
		Where("id = ?", order.ProductID).
		UpdateColumn("stock", gorm.Expr("stock + ?", order.Quantity)).
		Error
}
