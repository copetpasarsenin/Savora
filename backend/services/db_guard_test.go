package services

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/joho/godotenv"
)

const (
	guardLocal  = "postgres://postgres:x@127.0.0.1:5433/savora?sslmode=disable"
	guardRemote = "postgres://u:p@aws-0-ap-southeast-1.pooler.supabase.com:6543/postgres?sslmode=require"
)

// Semua fungsi di sini murni (tanpa koneksi): host remote hanya di-parse, tidak pernah di-dial.
func TestCheckDBTarget(t *testing.T) {
	for _, c := range []struct {
		name, dsn, appEnv string
		ok                bool
	}{
		{"lokal tanpa APP_ENV", guardLocal, "", true},
		{"lokal + production", guardLocal, "production", true},
		{"container savora-local-db tanpa APP_ENV", "postgres://postgres:x@savora-local-db:5432/savora?sslmode=disable", "", true},
		{"mirip container tapi remote", "postgres://u:p@savora-local-db.example.com:5432/x", "", false},
		{"Supabase tanpa APP_ENV", guardRemote, "", false},
		{"Supabase + production", guardRemote, "production", true},
		{"Supabase + prod", guardRemote, "prod", false},
		{"Supabase + Production", guardRemote, "Production", false},
		{"Supabase + 'production '", guardRemote, "production ", false},
		{"fallback multi-host remote", "postgres://u:p@localhost:5433,db.invalid:5432/x", "", false},
		{"DSN kosong", "", "", false},
	} {
		err := CheckDBTarget(c.dsn, c.appEnv)
		if (err == nil) != c.ok {
			t.Errorf("%s: err=%v, want ok=%v", c.name, err, c.ok)
		}
		if err != nil && (!strings.Contains(err.Error(), dbTargetHint) || strings.Contains(err.Error(), "u:p@")) {
			t.Errorf("%s: pesan error: %v", c.name, err)
		}
	}
}

func TestCheckProdSeedTarget(t *testing.T) {
	for _, c := range []struct {
		name, dsn, appEnv, allow string
		ok                       bool
	}{
		{"lokal tanpa apa pun", guardLocal, "", "", true},
		{"Supabase tanpa apa pun", guardRemote, "", "", false},
		{"Supabase + production saja", guardRemote, "production", "", false},
		{"Supabase + ALLOW_PROD_SEED saja", guardRemote, "", "yes", false},
		{"Supabase + production + yes", guardRemote, "production", "yes", true},
		{"Supabase + production + YES", guardRemote, "production", "YES", false},
	} {
		if err := CheckProdSeedTarget(c.dsn, c.appEnv, c.allow); (err == nil) != c.ok {
			t.Errorf("%s: err=%v, want ok=%v", c.name, err, c.ok)
		}
	}
}

// setAppEnvAtStart mensimulasikan APP_ENV dari environment proses saat program mulai.
func setAppEnvAtStart(t *testing.T, v string) {
	t.Helper()
	orig := appEnvAtStart
	appEnvAtStart = v
	t.Cleanup(func() { appEnvAtStart = orig })
}

// unsetEnv: t.Setenv mendaftarkan pemulihan, lalu variabel dihapus supaya godotenv.Load mau mengisinya.
func unsetEnv(t *testing.T, keys ...string) {
	t.Helper()
	for _, k := range keys {
		t.Setenv(k, "")
		os.Unsetenv(k)
	}
}

func TestGuardDBFromEnvIgnoresDotenvAppEnv(t *testing.T) {
	setAppEnvAtStart(t, "")
	unsetEnv(t, "APP_ENV", "DATABASE_URL", "DB_HOST")
	f := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(f, []byte("APP_ENV=production\nDATABASE_URL="+guardRemote+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := godotenv.Load(f); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("APP_ENV") != "production" || os.Getenv("DATABASE_URL") != guardRemote {
		t.Fatal(".env tidak termuat")
	}
	if err := GuardDBFromEnv(); err == nil {
		t.Fatal("APP_ENV=production dari .env + DSN Supabase harus DITOLAK")
	}
	if err := GuardProdSeedFromEnv("yes"); err == nil {
		t.Fatal("seed: APP_ENV dari .env harus diabaikan")
	}

	setAppEnvAtStart(t, "production") // sama, tapi kali ini APP_ENV dari proses
	if err := GuardDBFromEnv(); err != nil {
		t.Fatalf("APP_ENV=production dari proses: %v", err)
	}
	if err := GuardLocalOnlyDBFromEnv(); err == nil {
		t.Fatal("cmd/seed: DSN Supabase harus ditolak walau APP_ENV=production")
	}
}

func TestPaymentDevRemoteFatalEvenInProduction(t *testing.T) {
	setAppEnvAtStart(t, "production")
	t.Setenv("APP_ENV", "production")
	t.Setenv("PAYMENT_MODE", "dev")
	t.Setenv("DATABASE_URL", guardRemote)
	if err := GuardDBFromEnv(); err != nil {
		t.Fatalf("guard APP_ENV harus lolos: %v", err)
	}
	if _, err := NewPaymentServiceFromEnv(); err == nil {
		t.Fatal("PAYMENT_MODE=dev + DB remote harus error walau APP_ENV=production")
	}
}
