package services

import (
	"bytes"
	"fmt"
	"log"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/saveplate/backend/models"
)

func TestCleanAuditText(t *testing.T) {
	for in, want := range map[string]string{
		"biasa é 🍞":              "biasa é 🍞",
		"satu\r\ndua\ttiga\x00":  "satu dua tiga",
		"a\u2028b\u0085c\u202ed": "a b c d",
		"rusak \xff\xfe":         "rusak \ufffd",
	} {
		if got := cleanAuditText(in, 100); got != want {
			t.Errorf("cleanAuditText(%q)=%q, want %q", in, got, want)
		}
	}
	if got := cleanAuditText(strings.Repeat("é", 50), 10); got != strings.Repeat("é", 10) {
		t.Errorf("tidak dipotong per karakter: %q", got)
	}
}

// Hitungan per IP, mulai lagi di menit berikutnya, dan IP lama dibuang dari memori.
func TestAuditLimiter(t *testing.T) {
	now := time.Now()
	l := NewAuditLimiter(func() time.Time { return now })
	for i := range auditLimitPerMinute + 5 {
		if got := l.count("10.0.0.1"); got != i+1 {
			t.Fatalf("hitungan=%d, want %d", got, i+1)
		}
	}
	if got := l.count("10.0.0.2"); got != 1 {
		t.Errorf("IP lain: hitungan=%d, want 1", got)
	}
	now = now.Add(time.Minute - time.Nanosecond)
	if got := l.count("10.0.0.1"); got != auditLimitPerMinute+6 {
		t.Errorf("sebelum semenit: hitungan=%d, want %d", got, auditLimitPerMinute+6)
	}
	now = now.Add(time.Nanosecond)
	if got := l.count("10.0.0.1"); got != 1 {
		t.Errorf("menit berikutnya: hitungan=%d, want 1", got)
	}
	for i := range 1000 {
		l.count(fmt.Sprintf("10.1.%d.%d", i/250, i%250))
	}
	now = now.Add(time.Minute)
	l.count("10.0.0.1")
	if len(l.windows) != 1 {
		t.Errorf("IP tersimpan = %d, want 1", len(l.windows))
	}
}

func TestAuditLimiterConcurrent(t *testing.T) {
	l := NewAuditLimiter(time.Now)
	seen := make([]bool, 201)
	var mu sync.Mutex
	var wg sync.WaitGroup
	for range 200 {
		wg.Go(func() {
			n := l.count("10.0.0.1")
			mu.Lock()
			defer mu.Unlock()
			if seen[n] {
				t.Errorf("hitungan %d muncul dua kali", n)
			}
			seen[n] = true
		})
	}
	wg.Wait()
}

func TestWriteAuditLogWithoutDB(t *testing.T) {
	var out bytes.Buffer
	log.SetOutput(&out)
	defer log.SetOutput(os.Stderr)
	WriteAuditLog(nil, models.AuditLog{Action: "LOGIN", TargetType: "USER", TargetID: 7, Result: AuditFailed, Note: "catatan-rahasia"})
	if got := out.String(); strings.Count(got, "\n") != 1 || !strings.Contains(got, "AUDIT_LOG_GAGAL action=LOGIN target=USER/7 result=FAILED error=") || strings.Contains(got, "catatan-rahasia") {
		t.Errorf("log server: %q", got)
	}
}
