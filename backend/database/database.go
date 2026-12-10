package database

import (
	"fmt"
	"log"
	"os"
	"testing"

	"github.com/saveplate/backend/models"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

var DB *gorm.DB

func ConnectDB() {
	// Env DATABASE_URL/DB_* bisa mengarah ke produksi; tes wajib lewat TEST_DATABASE_URL (handlers/testdb_test.go).
	if testing.Testing() {
		log.Fatal("database.ConnectDB dipanggil dari go test: ditolak, pakai TEST_DATABASE_URL lewat helper tes")
	}

	var db *gorm.DB
	var err error

	dbUrl := os.Getenv("DATABASE_URL")
	host := os.Getenv("DB_HOST")

	if dbUrl != "" {
		db, err = gorm.Open(postgres.Open(dbUrl), &gorm.Config{})
	} else if host != "" {
		// Use Postgres with individual variables
		port := os.Getenv("DB_PORT")
		if port == "" {
			port = "5432"
		}
		user := os.Getenv("DB_USER")
		password := os.Getenv("DB_PASSWORD")
		dbname := os.Getenv("DB_NAME")
		sslmode := os.Getenv("DB_SSLMODE")
		if sslmode == "" {
			if host == "localhost" || host == "127.0.0.1" {
				sslmode = "disable"
			} else {
				sslmode = "require"
			}
		}
		dsn := fmt.Sprintf("host=%s user=%s password=%s dbname=%s port=%s sslmode=%s TimeZone=Asia/Jakarta", host, user, password, dbname, port, sslmode)
		db, err = gorm.Open(postgres.Open(dsn), &gorm.Config{})
	} else {
		log.Fatal("Database configuration is missing. Please set DATABASE_URL or DB_HOST.")
	}

	if err != nil {
		log.Fatal("Failed to connect to database. \n", err)
	}

	log.Println("Connected to Database (Cloud/Postgres)")
	db.Logger = db.Logger.LogMode(1)

	if os.Getenv("AUTO_MIGRATE") == "true" {
		log.Println("Running Migrations")
		err = db.AutoMigrate(
			&models.User{},
			&models.CustomerProfile{},
			&models.UMKMProfile{},
			&models.MitraDonasiProfile{},         // Task 4: Mitra Donasi
			&models.MitraPengolahApplication{},   // Mitra Pengolah (ecosystem partner)
			&models.Product{},
			&models.Order{},
			&models.Payment{},            // P1 MVP - payment transactions
			&models.PaymentLog{},         // P1 MVP - payment audit log
			&models.Review{},
			&models.ReviewKeyword{},
			&models.KeywordScore{},
			&models.Advertisement{},      // Task 5: Iklan
			&models.AdMetrics{},          // Task 5: Iklan Metrics
			&models.PlatformRevenue{},    // Task 5 & 6: Revenue Platform
			&models.HelpTicket{},         // Task 7: Help Center
			&models.Notification{},       // P2 Should Have - in-app notifications
			&models.WasteLog{},           // P2 Should Have - waste tracking
			&models.DonationOffer{},      // Mitra Donasi: donation offers
			&models.DonationHistory{},    // Mitra Donasi: donation history
		)
		if err != nil {
			log.Fatal("Failed to migrate database:", err)
		}
	} else {
		log.Println("Skipping AutoMigrate (AUTO_MIGRATE != true)")
	}

	// Manual migration: drop old password_hash column (if exists)
	// Background: Old schema had "password_hash", new schema has "password"
	// AutoMigrate adds "password" but doesn't remove "password_hash", causing NOT NULL conflict
	log.Println("Checking schema alignment...")
	db.Exec(`
		DO $$
		BEGIN
			IF EXISTS (
				SELECT 1 FROM information_schema.columns
				WHERE table_name='users' AND column_name='password_hash'
			) THEN
				ALTER TABLE users DROP COLUMN password_hash;
				RAISE NOTICE 'Dropped old users.password_hash column';
			END IF;
		END $$;
	`)

	DB = db
}
