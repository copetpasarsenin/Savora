package services

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/saveplate/backend/models"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Hasil kejadian di audit_logs.result (temuan F-09).
const (
	AuditSuccess = "SUCCESS"
	AuditFailed  = "FAILED"
	AuditDenied  = "DENIED"
)

const (
	auditTimeout        = 2 * time.Second
	maxAuditNote        = 2000 // karakter
	auditLimitPerMinute = 60
)

// WriteAuditLog adalah satu-satunya penulis audit_logs. Panggil setelah transaksi data selesai, bukan di dalamnya.
// Kegagalan menulis hanya dicatat di log server, supaya request pengguna tetap dilayani.
func WriteAuditLog(db *gorm.DB, entry models.AuditLog) {
	entry.Note = cleanAuditText(entry.Note, maxAuditNote)
	err := errors.New("database belum terhubung")
	if db != nil {
		ctx, cancel := context.WithTimeout(context.Background(), auditTimeout)
		defer cancel()
		// Logger GORM dimatikan di sini karena mencetak isi note; kegagalannya ditulis di bawah.
		err = db.Session(&gorm.Session{NewDB: true, Context: ctx, SkipDefaultTransaction: true, Logger: logger.Discard}).Create(&entry).Error
	}
	if err != nil {
		target := entry.TargetType
		if entry.TargetID != 0 {
			target = fmt.Sprintf("%s/%d", target, entry.TargetID)
		}
		log.Printf("AUDIT_LOG_GAGAL action=%s target=%s result=%s error=%s", entry.Action, target, entry.Result, cleanAuditText(err.Error(), 500))
	}
}

// cleanAuditText mengganti setiap deret baris baru, karakter kontrol, dan pengatur arah teks dengan satu spasi,
// lalu memotong hasilnya. Byte yang bukan UTF-8 ikut diganti, karena PostgreSQL akan menolak barisnya.
func cleanAuditText(s string, maxChars int) string {
	var b strings.Builder
	n, replaced := 0, false
	for _, r := range strings.ToValidUTF8(s, "\ufffd") {
		if n == maxChars {
			break
		}
		if unicode.IsControl(r) || unicode.In(r, unicode.Zl, unicode.Zp, unicode.Bidi_Control) {
			if replaced {
				continue
			}
			r, replaced = ' ', true
		} else {
			replaced = false
		}
		b.WriteRune(r)
		n++
	}
	return strings.TrimSpace(b.String())
}

// AuditLimiter menghitung penolakan dan login gagal per IP per menit, supaya audit log tidak bisa dipakai
// untuk membanjiri database.
// shortcut: hitungan di memori proses, tidak dibagi antar-server; pindahkan ke penyimpanan bersama bila server lebih dari satu.
type AuditLimiter struct {
	mu        sync.Mutex
	now       func() time.Time
	windows   map[string]auditWindow
	lastSweep time.Time
}

type auditWindow struct {
	start time.Time
	n     int
}

func NewAuditLimiter(now func() time.Time) *AuditLimiter {
	return &AuditLimiter{now: now, windows: map[string]auditWindow{}, lastSweep: now()}
}

// AuditLimit dipakai bersama oleh login dan pencatat akses ditolak.
var AuditLimit = NewAuditLimiter(time.Now)

// count mencatat satu kejadian dan mengembalikan urutannya dalam menit berjalan untuk IP itu.
func (l *AuditLimiter) count(ip string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if now.Sub(l.lastSweep) >= time.Minute {
		l.lastSweep = now
		for key, w := range l.windows {
			if now.Sub(w.start) >= time.Minute {
				delete(l.windows, key)
			}
		}
	}
	w, ok := l.windows[ip]
	if !ok || now.Sub(w.start) >= time.Minute {
		w = auditWindow{start: now}
	}
	w.n++
	l.windows[ip] = w
	return w.n
}

// AllowDeniedAudit dipanggil sebelum menulis log penolakan atau login gagal; false berarti dilewati.
// Kejadian pertama yang dilewati ditandai dengan satu baris AUDIT_LIMIT.
func AllowDeniedAudit(db *gorm.DB, ip string) bool {
	n := AuditLimit.count(ip)
	if n == auditLimitPerMinute+1 {
		WriteAuditLog(db, models.AuditLog{Action: "AUDIT_LIMIT", TargetType: "IP", Result: AuditDenied, IP: ip,
			Note: fmt.Sprintf("sudah %d baris dalam semenit, penolakan dan login gagal berikutnya dilewati sampai menit berikutnya", auditLimitPerMinute)})
	}
	return n <= auditLimitPerMinute
}

// auditOrderStatus mencatat perubahan status order yang dipicu webhook atau scheduler, jadi tanpa actor dan IP.
func auditOrderStatus(db *gorm.DB, orderID uint, from, to, source string, err error) {
	result := AuditSuccess
	if err != nil {
		result = AuditFailed
	}
	WriteAuditLog(db, models.AuditLog{Action: "ORDER_" + to, TargetType: "ORDER", TargetID: orderID, Result: result,
		Note: fmt.Sprintf("%s -> %s, sumber %s", from, to, source)})
}
