package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/golang-jwt/jwt/v5"
	"github.com/saveplate/backend/handlers"
	"github.com/saveplate/backend/middleware"
	"github.com/saveplate/backend/models"
	"github.com/saveplate/backend/routes"
	"github.com/saveplate/backend/services"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Temuan F-09, diuji lewat route asli. Login dan registrasi diuji di handlers/audit_login_test.go.

const testIP = "0.0.0.0" // alamat yang selalu dipakai app.Test

// auditRow: satu baris audit_logs; kolom NULL terbaca 0 atau "".
type auditRow struct {
	Action, TargetType string
	Target, Actor      uint
	Result, IP, Note   string
}

// takeAudit mengambil semua baris audit log di schema tes, lalu mengosongkannya untuk langkah berikutnya.
func takeAudit(t *testing.T) (rows []auditRow) {
	t.Helper()
	var bad int64
	services.DB.Raw(`SELECT count(*) FROM audit_logs WHERE actor_id = 0 OR target_id = 0 OR ip = ''
		OR created_at IS NULL OR abs(extract(epoch FROM now() - created_at)) > 60`).Scan(&bad)
	if bad != 0 {
		t.Errorf("%d baris berisi 0 atau teks kosong (seharusnya NULL), atau waktunya salah", bad)
	}
	if err := services.DB.Raw(`SELECT action, target_type, coalesce(target_id, 0) AS target, coalesce(actor_id, 0) AS actor,
		coalesce(result, '') AS result, coalesce(ip, '') AS ip, coalesce(note, '') AS note FROM audit_logs ORDER BY id`).Scan(&rows).Error; err != nil {
		t.Fatal(err)
	}
	services.DB.Exec("DELETE FROM audit_logs")
	return rows
}

func wantAudit(t *testing.T, label string, want ...auditRow) {
	t.Helper()
	got := takeAudit(t)
	if len(got) != len(want) {
		t.Errorf("%s: %d baris %+v, want %d baris %+v", label, len(got), got, len(want), want)
		return
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%s: baris %d\n got %+v\nwant %+v", label, i+1, got[i], want[i])
		}
	}
}

// payApp = routeApp dengan pembayaran simulasi, tanpa jaringan.
func payApp(t *testing.T) *fiber.App {
	t.Helper()
	t.Setenv("JWT_SECRET", "test-secret")
	t.Setenv("XENDIT_CALLBACK_TOKEN", "token-webhook-rahasia")
	app := fiber.New()
	app.Use(recover.New())
	setupRoutes(app, services.NewDevPaymentService())
	routes.SetupRoutes(app)
	return app
}

// failWrites membuat op (INSERT, UPDATE, DELETE) ke table gagal sampai undo dipanggil.
func failWrites(t *testing.T, op, table string) (undo func()) {
	t.Helper()
	for _, sql := range []string{
		"CREATE OR REPLACE FUNCTION gagal_tes() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'gagal tes'; END $$",
		fmt.Sprintf("CREATE TRIGGER gagal_tes BEFORE %s ON %s FOR EACH ROW EXECUTE FUNCTION gagal_tes()", op, table),
	} {
		if err := services.DB.Exec(sql).Error; err != nil {
			t.Fatal(err)
		}
	}
	return func() { services.DB.Exec("DROP TRIGGER gagal_tes ON " + table) }
}

// captureLog menampung log server selama tes.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	return &buf
}

func postWebhook(t *testing.T, app *fiber.App, orderID uint, status, token string) int {
	t.Helper()
	req := httptest.NewRequest("POST", "/api/payments/xendit-webhook", strings.NewReader(fmt.Sprintf(`{"id":"dev-%d","status":%q}`, orderID, status)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-callback-token", token)
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode
}

// createOrder membuat order lewat API, lalu mengosongkan audit log-nya.
func createOrder(t *testing.T, app *fiber.App, auth string, productID uint) uint {
	t.Helper()
	status, body := request(t, app, "POST", "/api/orders", auth,
		fmt.Sprintf(`{"product_id":%d,"quantity":1,"billing_name":"Tes","billing_email":"tes@test.com","billing_phone":"0812"}`, productID))
	var got struct {
		OrderID uint `json:"order_id"`
	}
	if json.Unmarshal([]byte(body), &got); status != 201 || got.OrderID == 0 {
		t.Fatalf("buat order: status=%d body=%s", status, body)
	}
	return got.OrderID
}

func setOrder(t *testing.T, id uint, status string) {
	t.Helper()
	if err := services.DB.Exec("UPDATE orders SET status = ? WHERE id = ?", status, id).Error; err != nil {
		t.Fatal(err)
	}
}

func TestAuditAccessDeniedDB(t *testing.T) {
	routeDB(t)
	freshAuditLimit(t)
	app := payApp(t)
	customer, suspended, loggedOut, deleted := seedAccount(t, models.RoleCustomer), seedAccount(t, models.RoleCustomer), seedAccount(t, models.RoleCustomer), seedAccount(t, models.RoleCustomer)
	customerToken, suspendedToken := loginToken(t, app, customer), loginToken(t, app, suspended)
	loggedOutToken, deletedToken := loginToken(t, app, loggedOut), loginToken(t, app, deleted)
	wantReply(t, app, "logout", "POST", "/api/auth/logout", loggedOutToken, "", 200, "")
	services.DB.Exec("UPDATE users SET status = 'SUSPENDED' WHERE id = ?", suspended.ID)
	services.DB.Exec("DELETE FROM users WHERE id = ?", deleted.ID)
	owner := bearer(t, testOwnerID, models.RoleUmkm)
	p := seedProduct(t, models.ProductStatusAktif)
	services.DB.Exec("UPDATE products SET umkm_id = ? WHERE id = ?", testOtherID, p.ID)
	productPath := fmt.Sprintf("/api/products/%d", p.ID)
	expired := signToken(t, jwt.MapClaims{"user_id": customer.ID, "role": customer.Role, "token_version": 1, "exp": time.Now().Add(-time.Hour).Unix()})
	services.DB.Exec("DELETE FROM audit_logs")

	for _, c := range []struct {
		name, method, path, auth string
		status                   int
		actor                    uint
		note                     string
	}{
		{"tanpa token", "GET", "/api/me?token=rahasia-query", "", 401, 0, "status 401, kode UNAUTHORIZED, GET /api/me"},
		{"token palsu", "GET", "/api/orders", "Bearer token.palsu.rahasia", 401, 0, "status 401, kode UNAUTHORIZED, GET /api/orders"},
		{"token kedaluwarsa", "GET", "/api/me", expired, 401, 0, "status 401, kode UNAUTHORIZED, GET /api/me"},
		{"akun tidak ada", "GET", "/api/me", deletedToken, 401, 0, "status 401, kode UNAUTHORIZED, GET /api/me"},
		{"token sudah logout", "GET", "/api/me", loggedOutToken, 401, loggedOut.ID, "status 401, kode UNAUTHORIZED, GET /api/me"},
		{"akun disuspend", "GET", "/api/me", suspendedToken, 401, suspended.ID, "status 401, kode ACCOUNT_SUSPENDED, GET /api/me"},
		{"role salah, route di routes.go", "GET", "/api/admin/users?search=rahasia-query", customerToken, 403, customer.ID, "status 403, kode FORBIDDEN, GET /api/admin/users"},
		{"role salah, route di main.go", "GET", "/api/help-tickets", customerToken, 403, customer.ID, "status 403, kode FORBIDDEN, GET /api/help-tickets"},
		{"bukan pemilik, tanpa kode", "DELETE", productPath, owner, 403, testOwnerID, "status 403, DELETE " + productPath},
		{"bukan pemilik, dengan kode", "GET", fmt.Sprintf("/api/waste-logs/umkm/%d", testOtherID), owner, 403, testOwnerID, fmt.Sprintf("status 403, kode FORBIDDEN, GET /api/waste-logs/umkm/%d", testOtherID)},
	} {
		t.Run(c.name, func(t *testing.T) {
			if status, body := request(t, app, c.method, c.path, c.auth); status != c.status {
				t.Errorf("status=%d body=%s, want %d", status, body, c.status)
			}
			wantAudit(t, c.name, auditRow{"ACCESS_DENIED", "ROUTE", 0, c.actor, "DENIED", testIP, c.note})
		})
	}

	// Yang tidak ditolak tidak dicatat, termasuk token ditolak di route yang login-nya opsional.
	wantReply(t, app, "berhasil", "GET", "/api/me", customerToken, "", 200, "")
	wantReply(t, app, "ID tidak valid", "GET", "/api/orders/abc", customerToken, "", 400, "")
	wantReply(t, app, "route tidak ada", "GET", "/api/tidak-ada", customerToken, "", 404, "")
	wantReply(t, app, "login opsional", "GET", fmt.Sprintf("/api/products/umkm/%d", testOwnerID), suspendedToken, "", 200, "")
	wantAudit(t, "tidak ditolak")

	// Login ditolak hanya dicatat sebagai LOGIN, juga bila path-nya ditulis berbeda.
	for _, path := range []string{"/api/auth/login", "/API/Auth/Login/"} {
		wantReply(t, app, path, "POST", path, "", fmt.Sprintf(`{"email":%q,"password":"salah"}`, customer.Email), 401, "UNAUTHORIZED")
		if rows := takeAudit(t); len(rows) != 1 || rows[0].Action != "LOGIN" || rows[0].Result != "FAILED" {
			t.Errorf("%s: %+v, want satu baris LOGIN FAILED", path, rows)
		}
	}
}

func TestAuditLogoutDB(t *testing.T) {
	routeDB(t)
	freshAuditLimit(t)
	app := routeApp(t)
	u := seedAccount(t, models.RoleCustomer)
	token := loginToken(t, app, u)
	services.DB.Exec("DELETE FROM audit_logs")
	undo := failWrites(t, "UPDATE", "users")
	wantReply(t, app, "logout gagal", "POST", "/api/auth/logout", token, "", 500, "INTERNAL_ERROR")
	wantAudit(t, "logout gagal", auditRow{"LOGOUT", "USER", u.ID, u.ID, "FAILED", testIP, ""})
	undo()
	wantReply(t, app, "logout", "POST", "/api/auth/logout", token, "", 200, "")
	wantAudit(t, "logout", auditRow{"LOGOUT", "USER", u.ID, u.ID, "SUCCESS", testIP, ""})
}

func TestAuditOrderDB(t *testing.T) {
	routeDB(t)
	freshAuditLimit(t)
	app := payApp(t)
	const buyerID = 104
	buyer, owner, admin := bearer(t, buyerID, models.RoleCustomer), bearer(t, testOwnerID, models.RoleUmkm), bearer(t, 1, models.RoleAdmin)
	p := seedProduct(t, models.ProductStatusAktif)
	services.DB.Exec("UPDATE products SET stock = 50 WHERE id = ?", p.ID)
	row := func(action string, id, actor uint, result, note string) auditRow {
		ip := testIP
		if actor == 0 {
			ip = "" // webhook dan scheduler
		}
		return auditRow{action, "ORDER", id, actor, result, ip, note}
	}
	path := func(id uint, suffix string) string { return fmt.Sprintf("/api/orders/%d/%s", id, suffix) }
	newOrder := func(status string) uint {
		id := createOrder(t, app, buyer, p.ID)
		setOrder(t, id, status)
		services.DB.Exec("DELETE FROM audit_logs")
		return id
	}

	id := createOrder(t, app, buyer, p.ID)
	wantAudit(t, "buat order", row("CREATE_ORDER", id, buyerID, "SUCCESS", "status PAYMENT_PENDING"))

	t.Run("webhook", func(t *testing.T) {
		if got := postWebhook(t, app, id, "PAID", "salah-rahasia"); got != 401 {
			t.Errorf("token salah: %d, want 401", got)
		}
		wantAudit(t, "token salah", auditRow{"ACCESS_DENIED", "ROUTE", 0, 0, "DENIED", testIP, "status 401, POST /api/payments/xendit-webhook"})
		for i, want := range [][]auditRow{{row("ORDER_PAID", id, 0, "SUCCESS", "PAYMENT_PENDING -> PAID, sumber webhook")}, nil} {
			if got := postWebhook(t, app, id, "PAID", "token-webhook-rahasia"); got != 200 {
				t.Errorf("webhook ke-%d: %d, want 200", i+1, got)
			}
			wantAudit(t, fmt.Sprintf("webhook PAID ke-%d", i+1), want...)
		}
		for status, to := range map[string]string{"EXPIRED": "EXPIRED", "FAILED": "PAYMENT_FAILED"} {
			other := newOrder(models.OrderPaymentPending)
			undo := failWrites(t, "UPDATE", "orders")
			if got := postWebhook(t, app, other, status, "token-webhook-rahasia"); got != 500 {
				t.Errorf("%s gagal: %d, want 500", status, got)
			}
			wantAudit(t, status+" gagal disimpan", row("ORDER_"+to, other, 0, "FAILED", "PAYMENT_PENDING -> "+to+", sumber webhook"))
			undo()
			for range 2 {
				postWebhook(t, app, other, status, "token-webhook-rahasia")
			}
			wantAudit(t, status+" dua kali", row("ORDER_"+to, other, 0, "SUCCESS", "PAYMENT_PENDING -> "+to+", sumber webhook"))
		}
	})

	t.Run("status dan pickup", func(t *testing.T) {
		undo := failWrites(t, "UPDATE", "orders")
		wantReply(t, app, "siap diambil gagal", "PATCH", path(id, "status"), owner, `{"status":"READY_FOR_PICKUP"}`, 500, "")
		wantAudit(t, "siap diambil gagal", row("UPDATE_ORDER_STATUS", id, testOwnerID, "FAILED", "PAID -> READY_FOR_PICKUP"))
		wantReply(t, app, "no show gagal", "PATCH", path(id, "status"), admin, `{"status":"NO_SHOW"}`, 400, "") // status lama endpoint ini
		wantAudit(t, "no show gagal", row("UPDATE_ORDER_STATUS", id, 1, "FAILED", "PAID -> NO_SHOW"))
		undo()
		wantReply(t, app, "transisi tidak sah", "PATCH", path(id, "status"), owner, `{"status":"COMPLETED"}`, 400, "")
		wantReply(t, app, "transisi tidak sah", "PATCH", path(id, "status"), owner, `{"status":"EXPIRED"}`, 400, "ORDER_STATUS_NOT_ALLOWED")
		wantReply(t, app, "order tidak ada", "PATCH", path(999999999, "status"), owner, `{"status":"NO_SHOW"}`, 404, "")
		wantAudit(t, "penolakan validasi")
		wantReply(t, app, "siap diambil", "PATCH", path(id, "status"), owner, `{"status":"READY_FOR_PICKUP"}`, 200, "")
		wantAudit(t, "siap diambil", row("UPDATE_ORDER_STATUS", id, testOwnerID, "SUCCESS", "PAID -> READY_FOR_PICKUP"))

		var code string
		services.DB.Raw("SELECT pickup_code FROM orders WHERE id = ?", id).Scan(&code)
		wantReply(t, app, "kode salah", "POST", path(id, "validate-pickup"), owner, `{"pickup_code":"SALAH"}`, 400, "")
		wantAudit(t, "kode salah")
		body := fmt.Sprintf(`{"pickup_code":%q}`, code)
		undo = failWrites(t, "UPDATE", "orders")
		wantReply(t, app, "pickup gagal", "POST", path(id, "validate-pickup"), owner, body, 500, "")
		wantAudit(t, "pickup gagal", row("VALIDATE_PICKUP", id, testOwnerID, "FAILED", "READY_FOR_PICKUP -> COMPLETED"))
		undo()
		wantReply(t, app, "pickup", "POST", path(id, "validate-pickup"), owner, body, 200, "")
		wantAudit(t, "pickup", row("VALIDATE_PICKUP", id, testOwnerID, "SUCCESS", "READY_FOR_PICKUP -> COMPLETED"))

		other := newOrder(models.OrderPaid)
		wantReply(t, app, "no show", "PATCH", path(other, "status"), admin, `{"status":"NO_SHOW"}`, 200, "")
		wantAudit(t, "no show", row("UPDATE_ORDER_STATUS", other, 1, "SUCCESS", "PAID -> NO_SHOW"))
	})

	t.Run("buat order gagal", func(t *testing.T) {
		body := fmt.Sprintf(`{"product_id":%d,"quantity":1,"billing_name":"Tes","billing_phone":"0812"}`, p.ID)
		want := auditRow{"CREATE_ORDER", "ORDER", 0, buyerID, "FAILED", testIP, fmt.Sprintf("produk %d, order tidak tersimpan", p.ID)}
		undo := failWrites(t, "INSERT", "payments")
		wantReply(t, app, "invoice gagal", "POST", "/api/orders", buyer, body, 502, "PAYMENT_INIT_FAILED")
		wantAudit(t, "invoice gagal", want)
		undo()
		undo = failWrites(t, "INSERT", "orders")
		wantReply(t, app, "simpan gagal", "POST", "/api/orders", buyer, body, 500, "")
		wantAudit(t, "simpan gagal", want)
		undo()
		wantReply(t, app, "stok kurang", "POST", "/api/orders", buyer, strings.Replace(body, `"quantity":1`, `"quantity":999`, 1), 409, "INSUFFICIENT_STOCK")
		wantAudit(t, "stok kurang")
	})

	t.Run("tiket bantuan", func(t *testing.T) {
		ticketOrder := newOrder(models.OrderPaid)
		body := fmt.Sprintf(`{"order_id":%d,"category":"UMKM tidak merespons","description":"Tes"}`, ticketOrder)
		undo := failWrites(t, "INSERT", "help_tickets")
		wantReply(t, app, "tiket gagal", "POST", "/api/help-tickets", buyer, body, 500, "INTERNAL_ERROR")
		wantAudit(t, "tiket gagal", row("ORDER_HELP_REQUESTED", ticketOrder, buyerID, "FAILED", "PAID -> HELP_REQUESTED"))
		undo()
		wantReply(t, app, "tiket", "POST", "/api/help-tickets", buyer, body, 201, "")
		wantAudit(t, "tiket", row("ORDER_HELP_REQUESTED", ticketOrder, buyerID, "SUCCESS", "PAID -> HELP_REQUESTED"))
		wantReply(t, app, "tiket kedua, status tetap", "POST", "/api/help-tickets", buyer, body, 201, "")
		wantReply(t, app, "tiket tanpa order", "POST", "/api/help-tickets", buyer, `{"category":"UMKM tidak merespons","description":"Tes"}`, 201, "")
		wantAudit(t, "status order tidak berubah")
	})

	t.Run("scheduler", func(t *testing.T) {
		stale, late, lateReady := newOrder(models.OrderPaymentPending), newOrder(models.OrderPaid), newOrder(models.OrderReadyForPickup)
		services.DB.Exec("UPDATE payments SET expired_at = now() - interval '1 hour' WHERE order_id = ?", stale)
		services.DB.Exec("UPDATE orders SET pickup_deadline = now() - interval '1 hour' WHERE id IN (?, ?)", late, lateReady)
		run := func() {
			s := services.NewSchedulerService(services.DB)
			s.ExpireStalePayments()
			s.ProcessNoShow()
		}
		undo := failWrites(t, "UPDATE", "orders")
		run()
		undo()
		want := func(result string) []auditRow {
			return []auditRow{
				row("ORDER_EXPIRED", stale, 0, result, "PAYMENT_PENDING -> EXPIRED, sumber scheduler"),
				row("ORDER_NO_SHOW", late, 0, result, "PAID -> NO_SHOW, sumber scheduler"),
				row("ORDER_NO_SHOW", lateReady, 0, result, "READY_FOR_PICKUP -> NO_SHOW, sumber scheduler"),
			}
		}
		wantAudit(t, "scheduler gagal", want("FAILED")...)
		run()
		wantAudit(t, "scheduler", want("SUCCESS")...)
		run()
		wantAudit(t, "scheduler kedua, status tetap")
	})
}

func TestAuditProductDB(t *testing.T) {
	routeDB(t)
	freshAuditLimit(t)
	app := routeApp(t)
	owner, admin := bearer(t, testOwnerID, models.RoleUmkm), bearer(t, 1, models.RoleAdmin)
	now := time.Now().UTC()
	body := fmt.Sprintf(`{"name":"Nasi rahasia","category":"Makanan Siap Saji","original_price":50000,"rescue_price":20000,"min_price":12000,"stock":5,
		"weight_per_portion":200,"packaging_condition":"Baik","storage_method":"Sesuai","production_time":%q,"expires_at":%q}`,
		now.Add(-time.Hour).Format(time.RFC3339), now.Add(5*time.Hour).Format(time.RFC3339))
	row := func(action string, id, actor uint, result, note string) auditRow {
		return auditRow{action, "PRODUCT", id, actor, result, testIP, note}
	}

	undo := failWrites(t, "INSERT", "products")
	wantReply(t, app, "buat gagal", "POST", "/api/products", owner, body, 500, "")
	wantAudit(t, "buat gagal", row("CREATE_PRODUCT", 0, testOwnerID, "FAILED", ""))
	undo()
	wantReply(t, app, "buat tidak valid", "POST", "/api/products", owner, `{"name":""}`, 422, "PRODUCT_NAME_REQUIRED")
	wantAudit(t, "buat tidak valid")
	status, resp := request(t, app, "POST", "/api/products", owner, body)
	var created models.Product
	if json.Unmarshal([]byte(resp), &created); status != 201 || created.ID == 0 {
		t.Fatalf("buat produk: status=%d body=%s", status, resp)
	}
	wantAudit(t, "buat", row("CREATE_PRODUCT", created.ID, testOwnerID, "SUCCESS", ""))

	path := fmt.Sprintf("/api/products/%d", created.ID)
	// Key yang bukan kolom produk tidak ikut, supaya isinya tidak bisa dititipkan ke audit log.
	update := `{"stock":3,"Description":"isi-rahasia","kunci-rahasia":"x","weight_per_portion":210}`
	const columns = "kolom: description, stock, weight_per_portion"
	for _, op := range []string{"UPDATE", "DELETE"} {
		undo := failWrites(t, op, "products")
		if op == "UPDATE" {
			wantReply(t, app, "ubah gagal", "PUT", path, owner, update, 500, "")
			wantAudit(t, "ubah gagal", row("UPDATE_PRODUCT", created.ID, testOwnerID, "FAILED", columns))
		} else {
			wantReply(t, app, "hapus gagal", "DELETE", path, owner, "", 500, "")
			wantAudit(t, "hapus gagal", row("DELETE_PRODUCT", created.ID, testOwnerID, "FAILED", ""))
		}
		undo()
	}
	wantReply(t, app, "ubah tidak valid", "PUT", path, owner, `{"stock":-1}`, 422, "PRODUCT_STOCK_NEGATIVE")
	wantReply(t, app, "produk tidak ada", "DELETE", "/api/products/999999999", owner, "", 404, "")
	wantAudit(t, "penolakan validasi")
	wantReply(t, app, "ubah", "PUT", path, owner, update, 200, "")
	wantAudit(t, "ubah", row("UPDATE_PRODUCT", created.ID, testOwnerID, "SUCCESS", columns))
	wantReply(t, app, "hapus oleh Admin", "DELETE", path, admin, "", 200, "")
	wantAudit(t, "hapus oleh Admin", row("DELETE_PRODUCT", created.ID, 1, "SUCCESS", ""))
}

// Semua tindakan Admin: satu baris SUCCESS setelah tersimpan, satu baris FAILED bila penyimpanan gagal.
func TestAuditAdminActionsDB(t *testing.T) {
	routeDB(t)
	freshAuditLimit(t)
	app := payApp(t)
	// Handler ini belum punya route di aplikasi, jadi dipasang khusus untuk tes.
	app.Patch("/tes/mitra-donasi/:id", middleware.AuthMiddleware, handlers.VerifyMitraDonasiHandler)
	app.Patch("/tes/mitra-pengolah/:id", middleware.AuthMiddleware, handlers.VerifyMitraPengolahHandler)
	app.Patch("/tes/iklan/:id", middleware.AuthMiddleware, handlers.ApproveRejectAdHandler)
	admin, buyer := bearer(t, 1, models.RoleAdmin), bearer(t, 104, models.RoleCustomer)
	create := func(row any) {
		t.Helper()
		if err := services.DB.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	user := seedAccount(t, models.RoleUmkm)
	umkm := models.UMKMProfile{UserID: user.ID, NamaBisnis: "Warung", JenisBisnis: "restoran", AlamatOperasional: "Jl. Tes",
		KontakTelepon: "0800", EstimasiVolumeSampah: "1 kg", JamOperasional: "08-20", VerificationStatus: "PENDING"}
	create(&umkm)
	donasi := models.MitraDonasiProfile{UserID: user.ID, OrgName: "Yayasan", Phone: "0800", Address: "Jl. Tes", VerificationStatus: "PENDING"}
	create(&donasi)
	pengolah := models.MitraPengolahApplication{UserID: user.ID, VerificationStatus: "PENDING"}
	create(&pengolah)
	p := seedProduct(t, models.ProductStatusAktif)
	services.DB.Exec("UPDATE products SET stock = 50 WHERE id = ?", p.ID)
	newAd := func() uint {
		ad := models.Advertisement{AdvertiserID: user.ID, Title: "Iklan", DurationDays: 7, Price: 1000, Status: models.AdStatusPending}
		create(&ad)
		return ad.ID
	}
	newTicket := func(withOrder bool) (ticketID, orderID uint) {
		ticket := models.HelpTicket{ReporterID: 104, Category: models.CategoryUMKMNotResponsive, Description: "Tes", Status: models.TicketStatusOpen}
		if withOrder {
			orderID = createOrder(t, app, buyer, p.ID)
			setOrder(t, orderID, models.OrderHelpRequested)
			ticket.OrderID = &orderID
		}
		create(&ticket)
		return ticket.ID, orderID
	}

	type action struct {
		method, path, body, table string
		want                      auditRow
	}
	row := func(action, targetType string, target uint, note string) auditRow {
		return auditRow{action, targetType, target, 1, "SUCCESS", testIP, note}
	}
	var actions []action
	for _, s := range []string{"APPROVED", "REJECTED"} {
		body := fmt.Sprintf(`{"status":%q,"note":"Catatan"}`, s)
		actions = append(actions,
			action{"PATCH", fmt.Sprintf("/api/admin/umkm/%d/verification", umkm.ID), body, "umkm_profiles", row("VERIFY_UMKM_"+s, "UMKM", umkm.ID, "Catatan")},
			action{"PATCH", fmt.Sprintf("/tes/mitra-donasi/%d", donasi.ID), body, "mitra_donasi_profiles", row("VERIFY_MITRA_DONASI_"+s, "MITRA_DONASI", donasi.ID, "Catatan")},
			action{"PATCH", fmt.Sprintf("/tes/mitra-pengolah/%d", pengolah.ID), strings.Replace(body, "}", `,"rejection_reason":"Tes"}`, 1), "mitra_pengolah_applications", row("VERIFY_MITRA_PENGOLAH_"+s, "MITRA_PENGOLAH", pengolah.ID, "Catatan")})
	}
	for req, name := range map[string]string{"APPROVED": "APPROVE_ADVERTISEMENT", "REJECTED": "REJECT_ADVERTISEMENT"} {
		id := newAd()
		actions = append(actions, action{"PATCH", fmt.Sprintf("/tes/iklan/%d", id), fmt.Sprintf(`{"status":%q,"note":"Catatan"}`, req), "advertisements", row(name, "ADVERTISEMENT", id, "Catatan")})
	}
	for req, name := range map[string]string{"approve": "APPROVE_USER", "reject": "REJECT_USER", "suspend": "SUSPEND_USER", "warning": "WARNING_USER"} {
		a := action{"PATCH", fmt.Sprintf("/api/admin/users/%d/suspend", user.ID), fmt.Sprintf(`{"action":%q,"note":"Catatan"}`, req), "users", row(name, "USER", user.ID, "Catatan")}
		if req == "warning" {
			a.table = "" // hanya dicatat, tidak ada yang disimpan
		}
		actions = append(actions, a)
	}
	for req, name := range map[string]string{"Active": "MODERATE_PRODUCT_ACTIVE", "Suspended": "MODERATE_PRODUCT_SUSPENDED", "Warning": "MODERATE_PRODUCT_WARNING"} {
		a := action{"PATCH", fmt.Sprintf("/api/admin/products/%d/status", p.ID), fmt.Sprintf(`{"status":%q,"note":"Catatan"}`, req), "products", row(name, "PRODUCT", p.ID, "Catatan")}
		if req == "Warning" {
			a.table = ""
		}
		actions = append(actions, a)
	}
	ticketBody := func(action string) string {
		return fmt.Sprintf(`{"status":"IN_PROGRESS","action":%q,"admin_note":"Catatan"}`, action)
	}
	for i, c := range []struct {
		action, name string
		withOrder    bool
	}{{"", "UPDATE_HELP_TICKET_STATUS", true}, {"CLOSE_INVALID", "CLOSE_INVALID_TICKET", true}, {"WARN_UMKM", "UPDATE_HELP_TICKET_STATUS", false}, {"WARN_UMKM", "WARN_UMKM", true}} {
		id, _ := newTicket(c.withOrder)
		want := row(c.name, "HELP_TICKET", id, "Catatan")
		if c.name == "WARN_UMKM" {
			want = row("WARN_UMKM", "UMKM", testOwnerID, "Catatan")
		}
		route := "/api/admin/help-tickets/%d/status"
		if i%2 == 1 {
			route = "/api/help-tickets/%d/status"
		}
		actions = append(actions, action{"PATCH", fmt.Sprintf(route, id), ticketBody(c.action), "help_tickets", want})
	}
	services.DB.Exec("DELETE FROM audit_logs")

	for _, a := range actions {
		t.Run(a.want.Action+" "+a.want.TargetType, func(t *testing.T) {
			if a.table != "" {
				undo := failWrites(t, "UPDATE", a.table)
				status, body := request(t, app, a.method, a.path, admin, a.body)
				undo()
				if status != 500 {
					t.Errorf("gagal simpan: status=%d body=%s, want 500", status, body)
				}
				failed := a.want
				failed.Result = "FAILED"
				wantAudit(t, "gagal simpan", failed)
			}
			if status, body := request(t, app, a.method, a.path, admin, a.body); status != 200 {
				t.Errorf("status=%d body=%s, want 200", status, body)
			}
			wantAudit(t, "berhasil", a.want)
		})
	}

	// Respons tetap 200 seperti sebelumnya walau akunnya gagal diaktifkan, tetapi kegagalannya tercatat.
	t.Run("aktivasi akun gagal", func(t *testing.T) {
		for _, a := range actions {
			if !strings.HasPrefix(a.want.Action, "VERIFY_") || !strings.HasSuffix(a.want.Action, "_APPROVED") {
				continue
			}
			undo := failWrites(t, "UPDATE", "users")
			status, _ := request(t, app, a.method, a.path, admin, a.body)
			undo()
			if status != 200 {
				t.Errorf("%s: status=%d, want 200", a.path, status)
			}
			wantAudit(t, a.want.Action, auditRow{a.want.Action, "USER", user.ID, 1, "FAILED", testIP, "akun gagal diaktifkan"}, a.want)
		}
	})
	t.Run("pendapatan iklan gagal", func(t *testing.T) {
		id := newAd()
		undo := failWrites(t, "INSERT", "platform_revenue")
		status, _ := request(t, app, "PATCH", fmt.Sprintf("/tes/iklan/%d", id), admin, `{"status":"APPROVED","note":"Catatan"}`)
		undo()
		if status != 200 {
			t.Errorf("status=%d, want 200", status)
		}
		wantAudit(t, "iklan", auditRow{"APPROVE_ADVERTISEMENT", "ADVERTISEMENT", id, 1, "FAILED", testIP, "pendapatan iklan gagal dicatat"},
			row("APPROVE_ADVERTISEMENT", "ADVERTISEMENT", id, "Catatan"))
	})
	t.Run("CANCEL_ORDER", func(t *testing.T) {
		const note = "HELP_REQUESTED -> CANCELLED. Catatan"
		services.DB.Exec("UPDATE products SET status = ? WHERE id = ?", models.ProductStatusAktif, p.ID)
		ticketID, orderID := newTicket(true)
		path := fmt.Sprintf("/api/admin/help-tickets/%d/status", ticketID)
		services.DB.Exec("DELETE FROM audit_logs")

		undo := failWrites(t, "UPDATE", "orders")
		wantReply(t, app, "order gagal dibatalkan", "PATCH", path, admin, ticketBody("CANCEL_ORDER"), 200, "")
		failed := row("CANCEL_ORDER", "ORDER", orderID, note)
		failed.Result = "FAILED"
		wantAudit(t, "order gagal dibatalkan", failed)
		undo()
		undo = failWrites(t, "UPDATE", "help_tickets")
		wantReply(t, app, "tiket gagal disimpan", "PATCH", path, admin, ticketBody("CANCEL_ORDER"), 500, "INTERNAL_ERROR")
		ticketFailed := row("UPDATE_HELP_TICKET_STATUS", "HELP_TICKET", ticketID, "Catatan")
		ticketFailed.Result = "FAILED"
		wantAudit(t, "tiket gagal disimpan", row("CANCEL_ORDER", "ORDER", orderID, note), ticketFailed)
		undo()
		setOrder(t, orderID, models.OrderHelpRequested)
		wantReply(t, app, "dibatalkan", "PATCH", path, admin, ticketBody("CANCEL_ORDER"), 200, "")
		wantAudit(t, "dibatalkan", row("CANCEL_ORDER", "ORDER", orderID, note))
	})
}

// Catatan Admin di profil Mitra Donasi dibaca dari audit_logs: baris FAILED tidak boleh menggantikannya.
func TestAuditMitraNoteInProfileDB(t *testing.T) {
	routeDB(t)
	freshAuditLimit(t)
	app := payApp(t)
	app.Patch("/tes/mitra-donasi/:id", middleware.AuthMiddleware, handlers.VerifyMitraDonasiHandler)
	u := seedAccount(t, models.RoleMitraDonasi)
	profile := models.MitraDonasiProfile{UserID: u.ID, OrgName: "Yayasan", Phone: "0800", Address: "Jl. Tes", VerificationStatus: "PENDING"}
	if err := services.DB.Create(&profile).Error; err != nil {
		t.Fatal(err)
	}
	token, admin := loginToken(t, app, u), bearer(t, 1, models.RoleAdmin)
	path := fmt.Sprintf("/tes/mitra-donasi/%d", profile.ID)
	wantNote := func(label, note string) {
		t.Helper()
		wantReply(t, app, label, "GET", "/api/me", token, "", 200, "", fmt.Sprintf(`"admin_note":%q`, note))
	}
	services.DB.Exec(`INSERT INTO audit_logs (action, target_type, target_id, note, created_at)
		VALUES ('VERIFY_MITRA_DONASI_REJECTED', 'MITRA_DONASI', ?, 'Catatan lama', now() - interval '1 day')`, profile.ID)
	wantNote("baris lama tanpa hasil", "Catatan lama")
	long := "Dokumen kurang lengkap: " + strings.Repeat("lampirkan akta & NPWP, ", 40) + "terima kasih"
	wantReply(t, app, "verifikasi", "PATCH", path, admin, fmt.Sprintf(`{"status":"APPROVED","note":%q}`, long), 200, "")
	time.Sleep(50 * time.Millisecond) // kode lama menulis lewat goroutine
	wantReply(t, app, "catatan baru", "GET", "/api/me", token, "", 200, "", strings.ReplaceAll(long, "&", `\u0026`))
	undo := failWrites(t, "UPDATE", "mitra_donasi_profiles")
	wantReply(t, app, "verifikasi gagal", "PATCH", path, admin, `{"status":"REJECTED","note":"Tidak tersimpan"}`, 500, "INTERNAL_ERROR")
	undo()
	wantReply(t, app, "setelah gagal", "GET", "/api/me", token, "", 200, "", strings.ReplaceAll(long, "&", `\u0026`))
}

// Audit log gagal ditulis: respons tidak berubah, kegagalannya terlihat di log server tanpa data rahasia.
func TestAuditWriteFailureDB(t *testing.T) {
	routeDB(t)
	freshAuditLimit(t)
	app := payApp(t)
	u := seedAccount(t, models.RoleCustomer)
	token := loginToken(t, app, u)
	admin, buyer := bearer(t, 1, models.RoleAdmin), bearer(t, 104, models.RoleCustomer)
	p := seedProduct(t, models.ProductStatusAktif)
	if err := services.DB.Exec("ALTER TABLE audit_logs RENAME TO audit_logs_hilang").Error; err != nil {
		t.Fatal(err)
	}
	out := captureLog(t)
	wantLine := func(label, want string) {
		t.Helper()
		var lines []string
		for _, line := range strings.Split(out.String(), "\n") {
			if strings.Contains(line, "AUDIT_LOG_GAGAL") {
				lines = append(lines, line)
			}
		}
		if len(lines) != 1 || !strings.Contains(lines[0], want) || !strings.Contains(lines[0], "audit_logs") {
			t.Errorf("%s: log %q, want satu baris berisi %q dan errornya", label, lines, want)
		}
		for _, secret := range []string{sessionPassword, "salah-rahasia", u.Email, strings.TrimPrefix(token, "Bearer "), "catatan-rahasia", "rahasia-query"} {
			if strings.Contains(out.String(), secret) {
				t.Errorf("%s: log server memuat %q", label, secret)
			}
		}
		out.Reset()
	}
	loginToken(t, app, u)
	wantLine("login benar", fmt.Sprintf("AUDIT_LOG_GAGAL action=LOGIN target=USER/%d result=SUCCESS", u.ID))
	wantReply(t, app, "login salah", "POST", "/api/auth/login", "", fmt.Sprintf(`{"email":%q,"password":"salah-rahasia"}`, u.Email), 401, "UNAUTHORIZED")
	wantLine("login salah", fmt.Sprintf("action=LOGIN target=USER/%d result=FAILED", u.ID))
	wantReply(t, app, "ditolak", "GET", "/api/admin/users?q=rahasia-query", token, "", 403, "FORBIDDEN")
	wantLine("ditolak", "action=ACCESS_DENIED target=ROUTE result=DENIED")
	id := createOrder(t, app, buyer, p.ID)
	wantLine("buat order", fmt.Sprintf("action=CREATE_ORDER target=ORDER/%d result=SUCCESS", id))
	if status := postWebhook(t, app, id, "PAID", "token-webhook-rahasia"); status != 200 {
		t.Errorf("webhook: status=%d, want 200", status)
	}
	wantLine("webhook", fmt.Sprintf("action=ORDER_PAID target=ORDER/%d result=SUCCESS", id))
	wantReply(t, app, "moderasi", "PATCH", fmt.Sprintf("/api/admin/products/%d/status", p.ID), admin, `{"status":"Suspended","note":"catatan-rahasia"}`, 200, "")
	wantLine("moderasi", fmt.Sprintf("action=MODERATE_PRODUCT_SUSPENDED target=PRODUCT/%d result=SUCCESS", p.ID))
}

// Tabel audit_logs terkunci: request menunggu paling lama sekitar 2 detik, lalu tetap dilayani.
func TestAuditWriteTimeoutDB(t *testing.T) {
	routeDB(t)
	freshAuditLimit(t)
	app := routeApp(t)
	u := seedAccount(t, models.RoleCustomer)
	var schema string
	services.DB.Raw("SELECT current_schema()").Scan(&schema)
	other, err := gorm.Open(postgres.Open(os.Getenv("TEST_DATABASE_URL")), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	conn, _ := other.DB()
	defer conn.Close()
	tx := other.Begin()
	defer tx.Rollback()
	if err := tx.Exec("LOCK TABLE " + schema + ".audit_logs IN ACCESS EXCLUSIVE MODE").Error; err != nil {
		t.Fatal(err)
	}
	out := captureLog(t)
	start := time.Now()
	loginToken(t, app, u)
	if d := time.Since(start); d < 1500*time.Millisecond || d > 4*time.Second || strings.Count(out.String(), "AUDIT_LOG_GAGAL") != 1 {
		t.Errorf("login selesai dalam %v, log %q, want sekitar 2 detik dan satu AUDIT_LOG_GAGAL", d, out.String())
	}
}

// Batas 60 baris penolakan dan login gagal per IP per menit, juga untuk request bersamaan.
func TestAuditLimitDB(t *testing.T) {
	routeDB(t)
	advance := freshAuditLimit(t)
	app := routeApp(t)
	u := seedAccount(t, models.RoleCustomer)
	owner := bearer(t, testOwnerID, models.RoleUmkm)
	p := seedProduct(t, models.ProductStatusAktif)
	flood := func(n int) {
		var wg sync.WaitGroup
		for range n {
			wg.Go(func() {
				if resp, err := app.Test(httptest.NewRequest("GET", "/api/me", nil), -1); err != nil || resp.StatusCode != 401 {
					t.Errorf("respons %v, error %v, want 401", resp, err)
				}
			})
		}
		wg.Wait()
	}
	count := func() map[string]int {
		n := map[string]int{}
		for _, r := range takeAudit(t) {
			n[r.Action+" "+r.Result]++
			if r.Action == "AUDIT_LIMIT" && (r.TargetType != "IP" || r.IP != testIP || r.Actor != 0) {
				t.Errorf("baris AUDIT_LIMIT: %+v", r)
			}
		}
		return n
	}
	want := func(label string, want map[string]int) {
		t.Helper()
		if got := count(); fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("%s: %v, want %v", label, got, want)
		}
	}
	flood(60)
	want("tepat 60", map[string]int{"ACCESS_DENIED DENIED": 60})
	flood(100)
	want("lewat 60", map[string]int{"AUDIT_LIMIT DENIED": 1})
	wantReply(t, app, "login salah", "POST", "/api/auth/login", "", fmt.Sprintf(`{"email":%q,"password":"salah"}`, u.Email), 401, "UNAUTHORIZED")
	want("login salah ikut dibatasi", map[string]int{})
	loginToken(t, app, u)
	wantReply(t, app, "ubah produk", "PUT", fmt.Sprintf("/api/products/%d", p.ID), owner, `{"stock":4}`, 200, "")
	want("login berhasil dan perubahan data tidak dibatasi", map[string]int{"LOGIN SUCCESS": 1, "UPDATE_PRODUCT SUCCESS": 1})
	advance(time.Minute)
	flood(150)
	want("menit berikutnya", map[string]int{"ACCESS_DENIED DENIED": 60, "AUDIT_LIMIT DENIED": 1})
}

// Baris baru dan karakter kontrol dari pengguna tidak boleh membuat isi log tampak seperti beberapa baris.
func TestAuditLogInjectionDB(t *testing.T) {
	routeDB(t)
	freshAuditLimit(t)
	app := routeApp(t)
	admin := bearer(t, 1, models.RoleAdmin)
	p := seedProduct(t, models.ProductStatusAktif)
	body, _ := json.Marshal(map[string]string{"status": "Suspended", "note": "Basi\r\n2027-01-01 LOGIN SUCCESS admin\x1b[31m\u2028akhir\u202e " + strings.Repeat("é", 5000)})
	if status, resp := request(t, app, "PATCH", fmt.Sprintf("/api/admin/products/%d/status", p.ID), admin, string(body)); status != 200 {
		t.Fatalf("status=%d body=%s", status, resp)
	}
	for _, path := range []string{"/api/admin/x%0d%0aLOGIN%20SUCCESS", "/api/admin/" + strings.Repeat("a", 3000), "/api/admin/%ff%00"} {
		if status, _ := request(t, app, "GET", path, ""); status != 401 {
			t.Errorf("%.40s: status=%d, want 401", path, status)
		}
	}
	// Byte mentah yang tidak lolos lewat klien HTTP biasa.
	raw := httptest.NewRequest("GET", "/api/admin/x", nil)
	raw.URL.Opaque = "/api/admin/\xff\x01\tx LOGIN"
	if resp, err := app.Test(raw, -1); err != nil || resp.StatusCode != 401 {
		t.Errorf("path mentah: %v %v", resp, err)
	}
	rows := takeAudit(t)
	if len(rows) != 5 {
		t.Fatalf("%d baris, want 5: %.500v", len(rows), rows)
	}
	for _, r := range rows {
		if strings.ContainsAny(r.Note, "\r\n\t\x00\x01\x1b\u2028\u202e") || len([]rune(r.Note)) > 2000 {
			t.Errorf("note tidak dibersihkan: %.200q (%d karakter)", r.Note, len([]rune(r.Note)))
		}
	}
	if !strings.HasPrefix(rows[0].Note, "Basi 2027-01-01 LOGIN SUCCESS admin") {
		t.Errorf("isi catatan berubah: %.80q", rows[0].Note)
	}
	if n := len(rows[2].Note); n > 300 {
		t.Errorf("path panjang: note %d byte", n)
	}
}
