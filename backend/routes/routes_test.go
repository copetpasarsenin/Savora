package routes

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"
	"github.com/saveplate/backend/database"
	"github.com/saveplate/backend/handlers"
	"github.com/saveplate/backend/models"
	"github.com/saveplate/backend/services"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// accountDB memasang tabel users kosong di schema sendiri, karena tes antar-package berjalan bersamaan
// di database yang sama, lalu mengisinya dengan akun yang diberikan.
func accountDB(t *testing.T, users ...models.User) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if err := services.CheckLocalDSN(dsn); err != nil {
		t.Skipf("tes DB dilewati: TEST_DATABASE_URL: %v", err)
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	conn.SetMaxOpenConns(1) // search_path berlaku per koneksi

	exec := func(sql string) {
		t.Helper()
		if err := db.Exec(sql).Error; err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	schema := fmt.Sprintf("routes_test_%d", time.Now().UnixNano())
	exec("CREATE SCHEMA " + schema)
	t.Cleanup(func() {
		if err := db.Exec("DROP SCHEMA " + schema + " CASCADE").Error; err != nil {
			t.Errorf("hapus schema tes: %v", err)
		}
	})
	exec(fmt.Sprintf("CREATE TABLE %s.users (LIKE public.users INCLUDING ALL)", schema))
	exec("SET search_path TO " + schema)
	if err := db.Create(&users).Error; err != nil {
		t.Fatal(err)
	}

	old := database.DB
	database.DB = db
	t.Cleanup(func() { database.DB = old })
}

// /api/me/preferences wajib JWT dan role CUSTOMER (ditolak sebelum handler menyentuh DB).
func TestFoodPreferencesRouteAuth(t *testing.T) {
	accountDB(t, models.User{ID: 1, Email: "umkm@test.com", Role: models.RoleUmkm}, models.User{ID: 2, Email: "admin@test.com", Role: models.RoleAdmin})
	t.Setenv("JWT_SECRET", "test-secret")
	app := fiber.New()
	SetupRoutes(app)

	token := func(userID uint, role string) string {
		s, err := jwt.NewWithClaims(jwt.SigningMethodHS256, handlers.JWTClaims{
			UserID: userID, Role: role, TokenVersion: 1,
			RegisteredClaims: jwt.RegisteredClaims{ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))},
		}).SignedString([]byte("test-secret"))
		if err != nil {
			t.Fatal(err)
		}
		return "Bearer " + s
	}
	cases := []struct {
		method, auth string
		want         int
	}{
		{http.MethodGet, "", 401},
		{http.MethodPut, "", 401},
		{http.MethodGet, "Bearer bukan-token", 401},
		{http.MethodGet, token(1, models.RoleUmkm), 403},
		{http.MethodPut, token(2, models.RoleAdmin), 403},
	}
	for _, c := range cases {
		req := httptest.NewRequest(c.method, "/api/me/preferences", nil)
		if c.auth != "" {
			req.Header.Set("Authorization", c.auth)
		}
		resp, err := app.Test(req, -1)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != c.want {
			t.Errorf("%s auth=%.20q: %d, want %d", c.method, c.auth, resp.StatusCode, c.want)
		}
	}
}
