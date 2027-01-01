package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/golang-jwt/jwt/v5"
	"github.com/saveplate/backend/database"
	"github.com/saveplate/backend/handlers"
	"github.com/saveplate/backend/models"
	"github.com/saveplate/backend/routes"
	"github.com/saveplate/backend/services"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const (
	testOwnerID = 101
	testOtherID = 102
	secretName  = "Rahasia UMKM F04"
)

// routeApp memasang semua route persis seperti main(). recover: panic tercatat sebagai 500, bukan mematikan tes.
func routeApp(t *testing.T) *fiber.App {
	t.Helper()
	t.Setenv("JWT_SECRET", "test-secret")
	app := fiber.New()
	app.Use(recover.New())
	setupRoutes(app, nil)
	routes.SetupRoutes(app)
	return app
}

// bearer memastikan akun userID ada di database tes dengan role itu, lalu membuat token yang sah untuknya.
func bearer(t *testing.T, userID uint, role string) string {
	t.Helper()
	var version int
	if err := services.DB.Raw(`INSERT INTO users (id, name, email, password, role, status) VALUES (?, 'Akun tes', ?, '!', ?, 'ACTIVE')
		ON CONFLICT (id) DO UPDATE SET role = EXCLUDED.role RETURNING token_version`,
		userID, fmt.Sprintf("akun%d@test.com", userID), role).Scan(&version).Error; err != nil {
		t.Fatal(err)
	}
	return signToken(t, jwt.MapClaims{"user_id": userID, "role": role, "token_version": version, "exp": time.Now().Add(time.Hour).Unix()})
}

func signToken(t *testing.T, claims jwt.MapClaims) string {
	t.Helper()
	s, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte("test-secret"))
	if err != nil {
		t.Fatal(err)
	}
	return "Bearer " + s
}

func setRole(t *testing.T, userID uint, role string) {
	t.Helper()
	if err := services.DB.Exec("UPDATE users SET role = ? WHERE id = ?", role, userID).Error; err != nil {
		t.Fatal(err)
	}
}

// ownerRole: role akun testOwnerID untuk satu kasus. Role dibaca dari database, jadi kasus Customer
// (ID sama dengan umkm_id, tetapi bukan UMKM) mengubahnya dulu.
func ownerRole(caseName string) string {
	if caseName == "Customer" {
		return models.RoleCustomer
	}
	return models.RoleUmkm
}

// request mengirim body JSON bila diisi.
func request(t *testing.T, app *fiber.App, method, path, auth string, body ...string) (int, string) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(strings.Join(body, "")))
	req.Header.Set("Content-Type", "application/json")
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

// queryCounter menghitung perintah SQL yang dijalankan GORM.
type queryCounter struct {
	logger.Interface
	n int
}

func (q *queryCounter) Trace(context.Context, time.Time, func() (string, int64), error) { q.n++ }

// routeDB menyalin struktur tabel ke schema sendiri. Tes paket handlers berjalan paralel di database yang
// sama dan menghitung seluruh isi tabel products, jadi data di sini tidak boleh terlihat dari sana.
func routeDB(t *testing.T) *queryCounter {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if err := services.CheckLocalDSN(dsn); err != nil {
		t.Skipf("tes DB dilewati: TEST_DATABASE_URL: %v", err)
	}
	counter := &queryCounter{Interface: logger.Discard}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: counter})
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
	schema := fmt.Sprintf("route_test_%d", time.Now().UnixNano())
	exec("CREATE SCHEMA " + schema)
	t.Cleanup(func() {
		if err := db.Exec("DROP SCHEMA " + schema + " CASCADE").Error; err != nil {
			t.Errorf("hapus schema tes: %v", err)
		}
	})
	var tables []string
	if err := db.Raw("SELECT tablename FROM pg_tables WHERE schemaname = 'public'").Scan(&tables).Error; err != nil {
		t.Fatal(err)
	}
	for _, name := range tables {
		exec(fmt.Sprintf("CREATE TABLE %s.%s (LIKE public.%s INCLUDING ALL)", schema, name, name))
	}
	exec("SET search_path TO " + schema)

	oldServices, oldDatabase := services.DB, database.DB
	services.DB, database.DB = db, db
	t.Cleanup(func() { services.DB, database.DB = oldServices, oldDatabase })
	return counter
}

func seedUmkmData(t *testing.T) {
	t.Helper()
	now := time.Now()
	deadline := now.Add(3 * time.Hour)
	product := func(name string, minPrice float64) models.Product {
		return models.Product{UmkmID: testOwnerID, Name: name, Category: "Makanan Siap Saji", OriginalPrice: 50000,
			RescuePrice: 20000, MinPrice: minPrice, Stock: 5, InitialStock: 5, WeightPerPortion: 200, FoodTrustStatus: "Fresh",
			Status: models.ProductStatusAktif, ExpiresAt: &deadline, PickupDeadline: &deadline, Tags: []string{}}
	}
	p, zero := product(secretName, 12000), product("Tanpa harga minimum", 0)
	order := models.Order{CustomerID: testOtherID, Quantity: 2, Subtotal: 24000, TotalPrice: 25200, WeightPerPortionSnapshot: 200,
		Status: models.OrderCompleted, PaymentStatus: models.PaymentPaid, CompletedAt: &now}
	for _, row := range []any{&p, &zero, &order, &models.WasteLog{UmkmID: testOwnerID, FoodName: secretName, EstimatedWeight: 1.5}} {
		if row == any(&order) {
			order.ProductID = p.ID
		}
		if err := services.DB.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
}

// Temuan F-04: data bisnis UMKM hanya untuk pemiliknya atau Admin, diuji lewat route asli.
func TestUmkmDataAccessDB(t *testing.T) {
	queries := routeDB(t)
	seedUmkmData(t)
	llmCalls := 0
	llm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		llmCalls++
		w.WriteHeader(http.StatusInternalServerError) // insight memakai ringkasan deterministik
	}))
	t.Cleanup(llm.Close)
	t.Setenv("LLM_BASE_URL", llm.URL)
	t.Setenv("LLM_API_KEY", "kunci-tes")
	app := routeApp(t)

	owner, admin := bearer(t, testOwnerID, models.RoleUmkm), bearer(t, 1, models.RoleAdmin)
	other := bearer(t, testOtherID, models.RoleUmkm)
	customer := bearer(t, testOwnerID, models.RoleCustomer) // ID sama dengan umkm_id, tetapi role bukan UMKM
	id := fmt.Sprint(testOwnerID)
	rejected := []struct {
		name, auth, id string
		status         int
		code, message  string
	}{
		{"tanpa token", "", id, 401, "UNAUTHORIZED", ""},
		{"token rusak", "Bearer bukan-token", id, 401, "UNAUTHORIZED", ""},
		{"tanpa token, ID tidak valid", "", "abc", 401, "UNAUTHORIZED", ""},
		{"Customer", customer, id, 403, "FORBIDDEN", ""},
		{"UMKM lain", other, id, 403, "FORBIDDEN", ""},
		{"ID abc", owner, "abc", 400, "VALIDATION_ERROR", "ID tidak valid"},
		{"ID 0", owner, "0", 400, "VALIDATION_ERROR", "ID tidak valid"},
		{"ID 1=1", owner, "1=1", 400, "VALIDATION_ERROR", "ID tidak valid"},
		{"Admin, ID 1=1", admin, "1=1", 400, "VALIDATION_ERROR", "ID tidak valid"},
		{"UMKM lain, ID abc", other, "abc", 400, "VALIDATION_ERROR", "ID tidak valid"},
	}
	endpoints := []struct{ path, want string }{ // want = potongan respons berhasil
		{"/api/waste-logs/umkm/", secretName},
		{"/api/analytics/insight/", `"umkm_id":"101"`}, // tetap string
		{"/api/analytics/listing-metrics/", `"revenue":24000`},
		{"/api/analytics/trend/", "Sales trend"},
	}
	for _, e := range endpoints {
		for _, c := range rejected {
			t.Run(e.path+" "+c.name, func(t *testing.T) {
				setRole(t, testOwnerID, ownerRole(c.name))
				accountChecks := 1 // query akun di AuthMiddleware, hanya untuk token yang sah
				if c.status == 401 {
					accountChecks = 0
				}
				queries.n, llmCalls = 0, 0
				status, body := request(t, app, "GET", e.path+c.id, c.auth)
				var got handlers.APIResponse
				if err := json.Unmarshal([]byte(body), &got); err != nil || got.Error == nil {
					t.Fatalf("status=%d, want %d %s; body=%s", status, c.status, c.code, body)
				}
				if status != c.status || got.Error.Code != c.code || (c.message != "" && got.Error.Message != c.message) {
					t.Errorf("status=%d body=%s, want %d %s %s", status, body, c.status, c.code, c.message)
				}
				if got.Data != nil || strings.Contains(body, secretName) {
					t.Errorf("respons ditolak memuat data: %s", body)
				}
				if queries.n != accountChecks || llmCalls != 0 {
					t.Errorf("ditolak setelah %d query dan %d panggilan LLM", queries.n, llmCalls)
				}
			})
		}
		for name, auth := range map[string]string{"UMKM pemilik": owner, "Admin": admin} {
			t.Run(e.path+" "+name, func(t *testing.T) {
				queries.n, llmCalls = 0, 0
				status, body := request(t, app, "GET", e.path+id, auth)
				if status != 200 || !strings.Contains(body, e.want) {
					t.Errorf("status=%d body=%s, want 200 berisi %s", status, body, e.want)
				}
				// Penghitung di atas hanya berarti kalau memang bergerak saat permintaan diterima.
				if insight := strings.Contains(e.path, "insight"); insight && (queries.n <= 1 || llmCalls != 1) {
					t.Errorf("insight: %d query, %d panggilan LLM", queries.n, llmCalls)
				}
			})
		}
	}
}

// Temuan F-04: daftar produk UMKM tetap publik, min_price hanya untuk pemilik atau Admin (termasuk nilai 0).
func TestUmkmProductsMinPriceDB(t *testing.T) {
	routeDB(t)
	seedUmkmData(t)
	app := routeApp(t)
	for _, c := range []struct {
		name, auth string
		visible    bool
	}{
		{"UMKM pemilik", bearer(t, testOwnerID, models.RoleUmkm), true},
		{"Admin", bearer(t, 1, models.RoleAdmin), true},
		{"tanpa token", "", false},
		{"token rusak", "Bearer bukan-token", false},
		{"UMKM lain", bearer(t, testOtherID, models.RoleUmkm), false},
		{"Customer", bearer(t, testOwnerID, models.RoleCustomer), false},
	} {
		t.Run(c.name, func(t *testing.T) {
			setRole(t, testOwnerID, ownerRole(c.name))
			status, body := request(t, app, "GET", fmt.Sprintf("/api/products/umkm/%d", testOwnerID), c.auth)
			var products []map[string]any
			if err := json.Unmarshal([]byte(body), &products); err != nil || status != 200 || len(products) != 2 {
				t.Fatalf("status=%d body=%s", status, body)
			}
			for _, p := range products {
				got, sent := p["min_price"]
				want := 0.0
				if p["name"] == secretName {
					want = 12000
				}
				if sent != c.visible || (sent && got != want) {
					t.Errorf("%v: min_price=%v terkirim=%v, want %v terkirim=%v", p["name"], got, sent, want, c.visible)
				}
				if p["rescue_price"] != 20000.0 || p["safety_level"] != "AMAN" || p["safety_blocked"] != false {
					t.Errorf("field lain berubah: %v", p)
				}
			}
		})
	}
}
