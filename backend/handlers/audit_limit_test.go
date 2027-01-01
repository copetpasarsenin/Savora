package handlers

import (
	"testing"
	"time"

	"github.com/saveplate/backend/services"
)

// freshAuditLimit memasang hitungan audit log kosong khusus tes ini.
func freshAuditLimit(t *testing.T) {
	t.Helper()
	old := services.AuditLimit
	services.AuditLimit = services.NewAuditLimiter(time.Now)
	t.Cleanup(func() { services.AuditLimit = old })
}

func TestMaskEmail(t *testing.T) {
	const invalid = "format email tidak valid"
	for in, want := range map[string]string{
		"richard@domain.com":      "email r***@domain.com",
		"  budi@Mail.Domain.ID\n": "email b***@Mail.Domain.ID",
		"a+b@x-y.co.id":           "email a***@x-y.co.id",
		"P@ssw0rd":                invalid,
		"password":                invalid,
		"":                        invalid,
		"a b@c.com":               invalid,
		"a@b@c.com":               invalid,
		"a@b.c0m":                 invalid,
		"a@b..com":                invalid,
		"\xff@b.com":              invalid,
	} {
		if got := maskEmail(in); got != want {
			t.Errorf("maskEmail(%q)=%q, want %q", in, got, want)
		}
	}
}
