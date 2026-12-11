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

var localDBHosts = map[string]bool{"localhost": true, "127.0.0.1": true, "::1": true}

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
			return fmt.Errorf("host %q bukan localhost/127.0.0.1/::1", h)
		}
	}
	return nil
}

func InitDB() error {
	// Env DATABASE_URL/DB_* bisa mengarah ke produksi; tes wajib lewat TEST_DATABASE_URL (handlers/testdb_test.go).
	if testing.Testing() {
		return fmt.Errorf("services.InitDB dipanggil dari go test: ditolak, pakai TEST_DATABASE_URL lewat helper tes")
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
