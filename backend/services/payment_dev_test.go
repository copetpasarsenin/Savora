package services

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/saveplate/backend/models"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// blockNetwork mengganti http.DefaultTransport (dipakai semua http.Client tanpa Transport, termasuk
// milik XenditService) dengan transport yang menggagalkan tes bila ada request keluar.
func blockNetwork(t *testing.T) *int32 {
	t.Helper()
	var n int32
	orig := http.DefaultTransport
	http.DefaultTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		atomic.AddInt32(&n, 1)
		t.Errorf("request jaringan tak terduga: %s %s", r.Method, r.URL)
		return nil, errors.New("jaringan diblok di tes")
	})
	t.Cleanup(func() { http.DefaultTransport = orig })
	return &n
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// dryRunDB: gorm tanpa koneksi (DryRun, tanpa ping, tanpa transaksi default), cukup untuk tx.Create di CreateInvoice.
func dryRunDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(postgres.New(postgres.Config{DSN: "host=127.0.0.1 port=1 user=x dbname=x sslmode=disable"}),
		&gorm.Config{DryRun: true, DisableAutomaticPing: true, SkipDefaultTransaction: true})
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func TestXenditCreateInvoiceEmptyKeyNoHTTP(t *testing.T) {
	sent := blockNetwork(t)
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		t.Errorf("server Xendit palsu dipanggil: %s %s", r.Method, r.URL)
	}))
	defer srv.Close()

	for _, key := range []string{"", "   "} {
		svc := &XenditService{secretKey: key, apiBaseURL: srv.URL}
		p, err := svc.CreateInvoice(nil, models.Order{ID: 1, TotalPrice: 10500})
		if p != nil || err == nil || err.Error() != "xendit_secret_key_empty" {
			t.Fatalf("key %q: p=%v err=%v, want xendit_secret_key_empty", key, p, err)
		}
	}
	if *sent != 0 || hits != 0 {
		t.Fatalf("request keluar=%d, hit server=%d, want 0", *sent, hits)
	}
}

func TestDevPaymentServiceNoHTTP(t *testing.T) {
	sent := blockNetwork(t)
	t.Setenv("XENDIT_SECRET_KEY", "xnd_development_harus_diabaikan")
	t.Setenv("XENDIT_CALLBACK_TOKEN", "tok")
	t.Setenv("FRONTEND_BASE_URL", "http://localhost:3000/")
	t.Setenv("PAYMENT_EXPIRY_SECONDS", "")

	d := NewDevPaymentService()
	if d.secretKey != "" || d.callbackToken != "tok" {
		t.Fatalf("secretKey=%q callbackToken=%q", d.secretKey, d.callbackToken)
	}
	p, err := d.CreateInvoice(dryRunDB(t), models.Order{ID: 42, TotalPrice: 21000, ServiceFee: 1000})
	if err != nil {
		t.Fatal(err)
	}
	if p.Provider != "dev" || p.ProviderOrderID != "dev-42" || p.Amount != 21000 || p.ServiceFeeAmount != 1000 ||
		p.PaymentStatus != models.PaymentPending || p.PaymentURL != "http://localhost:3000/orders/42/pay" || p.ExpiredAt == nil {
		t.Fatalf("payment dev: %+v", p)
	}
	// Payment ID nyata pun tetap no-op: key kosong -> tidak ada GET ke Xendit, DB tidak disentuh.
	if err := d.CheckPaymentStatus(nil, 7); err != nil {
		t.Fatal(err)
	}
	if *sent != 0 {
		t.Fatalf("request keluar=%d, want 0", *sent)
	}
}

func TestCheckLocalDSN(t *testing.T) {
	for _, c := range []struct {
		dsn string
		ok  bool
	}{
		{"", false},
		{"postgres://postgres:p%40ss%3Aw0rd@127.0.0.1:5433/savora?sslmode=disable&application_name=x", true},
		{"postgres://u@localhost/x", true},
		{"postgresql://u:p@[::1]:5433/x?connect_timeout=5", true},
		{"host=127.0.0.1 port=5433 user=postgres password=rahasia dbname=savora sslmode=disable", true},
		{"host=::1 port=5432 user=u dbname=x", true},
		// bentuk yang dibangun dsnFromEnv dari DB_* (nilai kosong)
		{"host=localhost port=5432 user= password= dbname= sslmode=disable TimeZone=Asia/Jakarta", true},
		{"postgres://u:p@db.abcdefgh.supabase.co:5432/postgres", false},
		{"postgres://u:p@aws-0-ap-southeast-1.pooler.supabase.com:6543/postgres?sslmode=require", false},
		{"host=db.abcdefgh.supabase.co port=5432 user=u password=p dbname=postgres sslmode=require", false},
		{"postgres://u:p@localhost/x?host=db.invalid", false},
		{"postgres://u:p@localhost:5433,db.invalid:5432/x", false},
		{"host=127.0.0.1,db.invalid port=5433,5432 user=u dbname=x", false},
		{"postgres://u:p@127.0.0.1.nip.io/x", false},
		{"bukan dsn %%", false},
	} {
		if err := CheckLocalDSN(c.dsn); (err == nil) != c.ok {
			t.Errorf("CheckLocalDSN(%q) err=%v, want ok=%v", c.dsn, err, c.ok)
		}
	}
}

func TestNewPaymentServiceFromEnv(t *testing.T) {
	const local = "postgres://postgres:x@127.0.0.1:5433/savora?sslmode=disable"
	const remote = "postgres://u:p@db.abcdefgh.supabase.co:5432/postgres"
	for _, c := range []struct {
		name, mode, dbURL, dbHost string
		wantDev, wantErr          bool
	}{
		{"default xendit", "", local, "", false, false},
		{"xendit eksplisit", "xendit", remote, "", false, false},
		{"dev + DATABASE_URL lokal", "dev", local, "", true, false},
		{"dev + DB_HOST lokal", "dev", "", "127.0.0.1", true, false},
		{"dev + DATABASE_URL remote", "dev", remote, "", false, true},
		{"dev + DB_HOST remote", "dev", "", "db.abcdefgh.supabase.co", false, true},
		{"dev + DATABASE_URL lokal tapi ?host remote", "dev", local + "&host=db.invalid", "", false, true},
		{"dev tanpa konfigurasi DB", "dev", "", "", false, true},
		{"DEV bukan dev", "DEV", local, "", false, false},
		{"'dev ' bukan dev", "dev ", local, "", false, false},
		{"nilai lain", "sandbox", remote, "", false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("PAYMENT_MODE", c.mode)
			t.Setenv("DATABASE_URL", c.dbURL)
			t.Setenv("DB_HOST", c.dbHost)
			svc, err := NewPaymentServiceFromEnv()
			if (err != nil) != c.wantErr {
				t.Fatalf("err=%v, wantErr=%v", err, c.wantErr)
			}
			if c.wantErr {
				if !strings.Contains(err.Error(), "PAYMENT_MODE=dev hanya boleh dengan database lokal") ||
					strings.Contains(err.Error(), "p@") {
					t.Fatalf("pesan error: %v", err)
				}
				return
			}
			_, isDev := svc.(*DevPaymentService)
			_, isXendit := svc.(*XenditService)
			if isDev != c.wantDev || isXendit == c.wantDev {
				t.Fatalf("service %T, wantDev=%v", svc, c.wantDev)
			}
		})
	}
}
