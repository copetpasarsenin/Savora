package services

import (
	"fmt"
	"log"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/saveplate/backend/models"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

var DB *gorm.DB

// dsnFromEnv: DATABASE_URL, atau DSN key=value dari DB_* (urutan sama seperti sebelumnya).
func dsnFromEnv() (string, error) {
	if dbUrl := os.Getenv("DATABASE_URL"); dbUrl != "" {
		return dbUrl, nil
	}
	host := os.Getenv("DB_HOST")
	if host == "" {
		return "", fmt.Errorf("database configuration missing: please create backend/.env with DATABASE_URL or DB_HOST")
	}
	port := os.Getenv("DB_PORT")
	if port == "" {
		port = "5432"
	}
	sslmode := os.Getenv("DB_SSLMODE")
	if sslmode == "" {
		if host == "localhost" || host == "127.0.0.1" {
			sslmode = "disable"
		} else {
			sslmode = "require"
		}
	}
	return fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=%s TimeZone=Asia/Jakarta",
		host, port, os.Getenv("DB_USER"), os.Getenv("DB_PASSWORD"), os.Getenv("DB_NAME"), sslmode), nil
}

// savora-local-db: nama container Postgres lokal (hanya resolve di jaringan Docker yang sama).
var localDBHosts = map[string]bool{"localhost": true, "127.0.0.1": true, "::1": true, "savora-local-db": true}

// CheckLocalDSN mengembalikan error kalau dsn kosong/tidak valid atau ada host (termasuk fallback
// multi-host / ?host=) yang bukan lokal. Parsing sama dengan driver pgx yang dipakai gorm.
func CheckLocalDSN(dsn string) error {
	if dsn == "" {
		return fmt.Errorf("DSN kosong")
	}
	cfg, err := pgconn.ParseConfig(dsn)
	if err != nil {
		return fmt.Errorf("DSN tidak valid")
	}
	hosts := []string{cfg.Host}
	for _, fb := range cfg.Fallbacks {
		hosts = append(hosts, fb.Host)
	}
	for _, h := range hosts {
		if !localDBHosts[h] {
			return fmt.Errorf("host %q bukan localhost/127.0.0.1/::1/savora-local-db", h)
		}
	}
	return nil
}

// appEnvAtStart diambil saat inisialisasi paket, sebelum main() memuat .env: APP_ENV di .env tidak berlaku.
var appEnvAtStart = os.Getenv("APP_ENV")

const dbTargetHint = "Untuk kerja lokal pakai backend/scripts/dev/run-local.sh. Untuk produksi set APP_ENV=production."

// CheckDBTarget: DB non-lokal hanya boleh bila appEnv persis "production".
func CheckDBTarget(dsn, appEnv string) error {
	if appEnv == "production" {
		return nil
	}
	if err := CheckLocalDSN(dsn); err != nil {
		return fmt.Errorf("database bukan lokal (%v) dan APP_ENV=production tidak diset di environment proses. %s", err, dbTargetHint)
	}
	return nil
}

// CheckProdSeedTarget: seeder ke DB non-lokal butuh APP_ENV=production DAN ALLOW_PROD_SEED=yes.
func CheckProdSeedTarget(dsn, appEnv, allowProdSeed string) error {
	if err := CheckDBTarget(dsn, appEnv); err != nil {
		return err
	}
	if CheckLocalDSN(dsn) != nil && allowProdSeed != "yes" {
		return fmt.Errorf("seed ke database non-lokal butuh APP_ENV=production DAN ALLOW_PROD_SEED=yes di environment proses (bukan .env). %s", dbTargetHint)
	}
	return nil
}

// dbTargetFromEnv: DSN dari env (boleh dari .env) + APP_ENV dari proses.
func dbTargetFromEnv() (dsn, appEnv string, err error) {
	if v := os.Getenv("APP_ENV"); v != appEnvAtStart {
		log.Printf("⚠️ APP_ENV=%q dari .env DIABAIKAN; yang berlaku hanya APP_ENV dari environment proses (%q)", v, appEnvAtStart)
	}
	dsn, err = dsnFromEnv()
	return dsn, appEnvAtStart, err
}

// GuardDBFromEnv dipanggil sebelum konek DB: tolak DB non-lokal tanpa APP_ENV=production dari proses.
func GuardDBFromEnv() error {
	dsn, appEnv, err := dbTargetFromEnv()
	if err != nil {
		return err
	}
	return CheckDBTarget(dsn, appEnv)
}

// GuardProdSeedFromEnv: seperti GuardDBFromEnv plus ALLOW_PROD_SEED=yes (nilai dari proses, diteruskan pemanggil).
func GuardProdSeedFromEnv(allowProdSeedAtStart string) error {
	dsn, appEnv, err := dbTargetFromEnv()
	if err != nil {
		return err
	}
	return CheckProdSeedTarget(dsn, appEnv, allowProdSeedAtStart)
}

// GuardLocalOnlyDBFromEnv: hanya DB lokal, APP_ENV diabaikan (untuk seeder destruktif).
func GuardLocalOnlyDBFromEnv() error {
	dsn, err := dsnFromEnv()
	if err == nil {
		err = CheckLocalDSN(dsn)
	}
	return err
}

func InitDB() error {
	// Env DATABASE_URL/DB_* bisa mengarah ke produksi; tes wajib lewat TEST_DATABASE_URL (handlers/testdb_test.go).
	if testing.Testing() {
		return fmt.Errorf("services.InitDB dipanggil dari go test: ditolak, pakai TEST_DATABASE_URL lewat helper tes")
	}
	if err := GuardDBFromEnv(); err != nil {
		return err
	}

	dsn, err := dsnFromEnv()
	if err != nil {
		return err
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		return fmt.Errorf("failed to connect to database: %w", err)
	}

	DB = db
	log.Println("✅ Database connection established")

	// Auto-migrate semua model (Inti MVP + Perluasan)
	if os.Getenv("AUTO_MIGRATE") == "true" {
		err = DB.AutoMigrate(
			// Core auth & profiles
			&models.User{},
			&models.CustomerProfile{},
			&models.UMKMProfile{},
			&models.MitraDonasiProfile{},
			&models.MitraPengolahApplication{},

			// Core products & orders
			&models.Product{},
			&models.Order{},
			&models.Payment{},
			&models.PaymentLog{},

			// Reviews & keywords
			&models.Review{},
			&models.ReviewKeyword{},
			&models.KeywordScore{},

			// Platform revenue
			&models.PlatformRevenue{},

			// Perluasan: ads, help, waste, notifications
			&models.Advertisement{},
			&models.AdMetrics{},
			&models.WasteLog{},
			&models.HelpTicket{},
			&models.Notification{},

			// Mitra Donasi: donation offers & history (REVISI #40)
			&models.DonationOffer{},
			&models.DonationHistory{},
		)

		if err != nil {
			log.Fatalf("Failed to auto-migrate models: %v", err)
			return err
		}

		log.Println("✅ Database migrations completed")
	} else {
		log.Println("⏩ Skipping Database migrations (AUTO_MIGRATE != true)")
	}

	return nil
}

func GetDB() *gorm.DB {
	return DB
}
