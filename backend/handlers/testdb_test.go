package handlers

import (
	"fmt"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/saveplate/backend/database"
	"github.com/saveplate/backend/services"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Satu-satunya pintu tes ke DB. Hanya TEST_DATABASE_URL yang dibaca: tidak memuat .env,
// tidak fallback ke DATABASE_URL / DB_HOST (itu bisa mengarah ke Supabase produksi).

var testDB *gorm.DB

var localDBHosts = map[string]bool{"localhost": true, "127.0.0.1": true, "::1": true}

// localTestDSN mengembalikan error kalau dsn kosong atau ada host (termasuk fallback
// multi-host / ?host=) yang bukan lokal. Parsing sama dengan driver pgx yang dipakai gorm.
func localTestDSN(dsn string) error {
	if dsn == "" {
		return fmt.Errorf("TEST_DATABASE_URL kosong")
	}
	cfg, err := pgconn.ParseConfig(dsn)
	if err != nil {
		return fmt.Errorf("TEST_DATABASE_URL tidak valid")
	}
	hosts := []string{cfg.Host}
	for _, fb := range cfg.Fallbacks {
		hosts = append(hosts, fb.Host)
	}
	for _, h := range hosts {
		if !localDBHosts[h] {
			return fmt.Errorf("host %q di TEST_DATABASE_URL bukan localhost/127.0.0.1/::1", h)
		}
	}
	return nil
}

// requireTestDB menghubungkan database.DB & services.DB ke TEST_DATABASE_URL, atau t.Skip
// tanpa mencoba konek kalau variabel kosong / host bukan lokal.
func requireTestDB(t testing.TB) {
	t.Helper()
	if testing.Short() {
		t.Skip("skipping DB integration test in -short mode")
	}
	dsn := os.Getenv("TEST_DATABASE_URL")
	if err := localTestDSN(dsn); err != nil {
		t.Skipf("tes DB dilewati: %v (jalankan scripts/test-local.sh)", err)
	}
	if testDB == nil {
		db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
		if err != nil {
			t.Fatalf("gagal konek ke TEST_DATABASE_URL lokal: %v", err)
		}
		testDB = db
	}
	database.DB = testDB
	services.DB = testDB
}

// cleanupSQL menjadwalkan query hapus saat tes selesai (LIFO seperti defer, tetap jalan
// setelah t.Fatal). Error tidak ditelan: cleanup gagal = tes gagal.
func cleanupSQL(t testing.TB, query string, args ...interface{}) {
	t.Helper()
	t.Cleanup(func() {
		if err := database.DB.Exec(query, args...).Error; err != nil {
			t.Errorf("cleanup gagal: %s %v: %v", query, args, err)
		}
	})
}

// cleanupUser menghapus user beserta audit_logs yang menunjuknya (FK actor_id, atau target USER).
// Panggil tepat setelah user dibuat, sebelum baris turunan lain.
func cleanupUser(t testing.TB, id uint) {
	t.Helper()
	cleanupSQL(t, "DELETE FROM users WHERE id = ?", id)
	// didaftarkan belakangan → jalan lebih dulu
	cleanupSQL(t, "DELETE FROM audit_logs WHERE actor_id = ? OR (target_type = 'USER' AND target_id = ?)", id, id)
}

func TestLocalTestDSN(t *testing.T) {
	cases := []struct {
		dsn string
		ok  bool
	}{
		{"", false},
		{"postgres://u:p@localhost:5433/x?sslmode=disable", true},
		{"postgres://u:p@127.0.0.1:5433/x", true},
		{"postgres://u:p@[::1]:5433/x", true},
		{"host=127.0.0.1 port=5433 user=u dbname=x", true},
		{"postgres://u:p@db.abcdefgh.supabase.co:5432/postgres", false},
		{"postgres://u:p@aws-0-ap-southeast-1.pooler.supabase.com:6543/postgres", false},
		{"postgres://x:y@db.invalid:5432/x", false},
		{"host=db.invalid user=u dbname=x", false},
		{"postgres://u:p@localhost/x?host=db.invalid", false},
		{"postgres://u:p@localhost:5433,db.invalid:5432/x", false},
		{"postgres://u:p@127.0.0.1.nip.io/x", false},
	}
	for _, c := range cases {
		if err := localTestDSN(c.dsn); (err == nil) != c.ok {
			t.Errorf("localTestDSN(%q) err=%v, want ok=%v", c.dsn, err, c.ok)
		}
	}
}
