package models

import (
	"time"
)

// HelpTicketCategory enum values (PRD Section 14.7 - 7 kategori PERSIS wording)
const (
	CategoryProductNotAvailable    = "Produk tidak tersedia saat pickup"
	CategoryNotMatchDescription    = "Produk tidak sesuai deskripsi/foto"
	CategoryUMKMNotResponsive      = "UMKM tidak merespons"
	CategoryPickupIssue            = "Terjadi kendala saat pickup"
	CategoryOrderCancelled         = "Order dibatalkan sepihak"
	CategoryPaymentSuccessNoCode   = "Pembayaran Xendit sandbox berhasil tetapi pickup code tidak muncul"
	CategoryPaymentFailedOrExpired = "Pembayaran Xendit sandbox gagal/expired atau status tidak berubah"
)

// HelpTicketStatus enum values
const (
	TicketStatusOpen       = "OPEN"
	TicketStatusInProgress = "IN_PROGRESS"
	TicketStatusResolved   = "RESOLVED"
	TicketStatusClosed     = "CLOSED"
)

// HelpTicket represents customer help/support ticket (PRD Section 18)
type HelpTicket struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	OrderID     *uint     `gorm:"index" json:"order_id"`                 // FK opsional ke orders
	ReporterID  uint      `gorm:"not null;index" json:"reporter_id"`     // FK ke users (customer)
	Category    string    `gorm:"size:100;not null" json:"category"`     // Kategori kendala (gunakan enum constants)
	Description string    `gorm:"type:text;not null" json:"description"` // Detail kendala
	ProofURL    string    `gorm:"size:500" json:"proof_url"`             // URL foto bukti (opsional)
	Status      string    `gorm:"size:50;default:OPEN" json:"status"`    // OPEN, IN_PROGRESS, RESOLVED, CLOSED
	AdminNote   string    `gorm:"type:text" json:"admin_note"`           // Catatan/respons admin
	CreatedAt   time.Time `gorm:"index" json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`

	// Relations
	Reporter User   `gorm:"foreignKey:ReporterID" json:"reporter,omitempty"`
	Order    *Order `gorm:"foreignKey:OrderID" json:"order,omitempty"`
}

// AuditLog: jejak login, akses ditolak, perubahan data penting, dan aksi admin (PRD Section 18).
// Ditulis hanya lewat services.WriteAuditLog. default:null = nilai kosong (0 atau "") disimpan sebagai NULL.
type AuditLog struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	ActorID    uint      `gorm:"default:null;index" json:"actor_id"`  // FK ke users; kosong bila pelakunya tidak diketahui
	Action     string    `gorm:"size:100;not null" json:"action"`     // LOGIN, ACCESS_DENIED, SUSPEND_USER, dll
	TargetType string    `gorm:"size:50;not null" json:"target_type"` // USER, ORDER, PRODUCT, ROUTE, dll
	TargetID   uint      `gorm:"default:null;index" json:"target_id"` // kosong bila targetnya bukan baris data
	Note       string    `gorm:"type:text" json:"note"`               // Catatan tambahan/alasan
	Result     string    `gorm:"size:20;default:null" json:"result"`  // SUCCESS, FAILED, DENIED; kosong untuk baris lama
	IP         string    `gorm:"size:45;default:null" json:"ip"`      // kosong untuk webhook dan scheduler
	CreatedAt  time.Time `gorm:"index" json:"created_at"`

	// Relations
	Actor User `gorm:"foreignKey:ActorID" json:"actor,omitempty"`
}

// TableName specifies custom table name for HelpTicket
func (HelpTicket) TableName() string {
	return "help_tickets"
}

// TableName specifies custom table name for AuditLog
func (AuditLog) TableName() string {
	return "audit_logs"
}
