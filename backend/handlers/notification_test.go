package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/saveplate/backend/database"
	"github.com/saveplate/backend/models"
	"gorm.io/gorm"
)

func notificationsOf(t *testing.T, userID uint) []models.Notification {
	t.Helper()
	var list []models.Notification
	if err := database.DB.Where("user_id = ?", userID).Order("id").Find(&list).Error; err != nil {
		t.Fatal(err)
	}
	return list
}

// waitAuditBy menunggu audit log (ditulis asinkron) milik admin mencapai want baris.
func waitAuditBy(t *testing.T, adminID uint, want int64) {
	t.Helper()
	var n int64
	for i := 0; i < 60; i++ {
		database.DB.Table("audit_logs").Where("actor_id = ?", adminID).Count(&n)
		if n >= want {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if n != want {
		t.Errorf("audit log: %d, want %d", n, want)
	}
}

func createNotifProduct(t *testing.T, umkmID uint) models.Product {
	t.Helper()
	expires := time.Now().Add(5 * time.Hour)
	p := models.Product{UmkmID: umkmID, Name: "Nasi Notifikasi", Category: "Makanan Siap Saji", OriginalPrice: 20000,
		RescuePrice: 10000, Stock: 5, InitialStock: 5, WeightPerPortion: 200, FoodTrustStatus: "Fresh",
		Status: models.ProductStatusAktif, ExpiresAt: &expires, Tags: []string{}}
	if err := database.DB.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	cleanupSQL(t, "DELETE FROM products WHERE id = ?", p.ID)
	return p
}

func createNotifTicket(t *testing.T, productID, customerID uint) models.HelpTicket {
	t.Helper()
	o := models.Order{ProductID: productID, CustomerID: customerID, Quantity: 1, Subtotal: 10000, ServiceFee: 500,
		TotalPrice: 10500, PaymentStatus: "PAID", Status: "HELP_REQUESTED", ReservedUntil: time.Now()}
	if err := database.DB.Create(&o).Error; err != nil {
		t.Fatal(err)
	}
	cleanupSQL(t, "DELETE FROM orders WHERE id = ?", o.ID)
	ticket := models.HelpTicket{OrderID: &o.ID, ReporterID: customerID, Category: models.CategoryUMKMNotResponsive,
		Description: "uji", Status: models.TicketStatusOpen}
	if err := database.DB.Create(&ticket).Error; err != nil {
		t.Fatal(err)
	}
	cleanupHelpTicket(t, ticket.ID)
	return ticket
}

func moderateProduct(t *testing.T, admin models.User, id uint, status, note string) int {
	t.Helper()
	code, _, _ := callAs(t, admin, http.MethodPatch, "/p/:id/status", fmt.Sprintf("/p/%d/status", id),
		ModerateProductHandler, ModerateProductRequest{Status: status, Note: note})
	return code
}

func moderateUser(t *testing.T, admin models.User, id uint, action, note string) int {
	t.Helper()
	code, _, _ := callAs(t, admin, http.MethodPatch, "/u/:id", fmt.Sprintf("/u/%d", id),
		ModerateUserHandler, ModerateUserRequest{Action: action, Note: note})
	return code
}

// Setiap tindakan Admin menghasilkan tepat satu notifikasi, hanya untuk pemilik (users.id), berisi catatannya.
func TestAdminActionNotifiesOwner(t *testing.T) {
	requireTestDB(t)
	const note = "Catatan uji 7f3a"
	type actors struct{ admin, owner, customer models.User }
	for _, c := range []struct {
		name      string
		ownerRole string
		act       func(t *testing.T, a actors) int
		wantRole  string // kosong = tidak ada notifikasi
		wantText  string
	}{
		{"produk Warning", models.RoleUmkm, func(t *testing.T, a actors) int {
			return moderateProduct(t, a.admin, createNotifProduct(t, a.owner.ID).ID, "Warning", note)
		}, models.RoleUmkm, "Nasi Notifikasi"},
		{"produk Suspended", models.RoleUmkm, func(t *testing.T, a actors) int {
			return moderateProduct(t, a.admin, createNotifProduct(t, a.owner.ID).ID, "Suspended", note)
		}, models.RoleUmkm, "ditangguhkan"},
		{"produk Active", models.RoleUmkm, func(t *testing.T, a actors) int {
			return moderateProduct(t, a.admin, createNotifProduct(t, a.owner.ID).ID, "Active", note)
		}, models.RoleUmkm, "diaktifkan"},
		{"verifikasi disetujui", models.RoleCustomer, func(t *testing.T, a actors) int {
			p := createApprovalProfile(t, a.owner.ID, models.VerificationPending, "")
			return verifyUMKM(t, a.admin, p.ID, "APPROVED", note)
		}, models.RoleUmkm, "disetujui"},
		{"verifikasi ditolak", models.RoleCustomer, func(t *testing.T, a actors) int {
			p := createApprovalProfile(t, a.owner.ID, models.VerificationPending, "")
			return verifyUMKM(t, a.admin, p.ID, "REJECTED", note)
		}, models.RoleCustomer, "ditolak"},
		{"verifikasi UMKM dicabut", models.RoleUmkm, func(t *testing.T, a actors) int {
			p := createApprovalProfile(t, a.owner.ID, models.VerificationApproved, "")
			return verifyUMKM(t, a.admin, p.ID, "REJECTED", note)
		}, models.RoleUmkm, "ditolak"},
		{"tiket WARN_UMKM", models.RoleUmkm, func(t *testing.T, a actors) int {
			ticket := createNotifTicket(t, createNotifProduct(t, a.owner.ID).ID, a.customer.ID)
			code, _, _ := callAs(t, a.admin, http.MethodPatch, "/t/:id", fmt.Sprintf("/t/%d", ticket.ID),
				UpdateTicketStatusHandler, UpdateTicketStatusRequest{Action: "WARN_UMKM", AdminNote: note})
			return code
		}, models.RoleUmkm, "Nasi Notifikasi"},
		{"user warning", models.RoleCustomer, func(t *testing.T, a actors) int {
			return moderateUser(t, a.admin, a.owner.ID, "warning", note)
		}, models.RoleCustomer, "peringatan"},
		{"user suspend tanpa notifikasi", models.RoleUmkm, func(t *testing.T, a actors) int {
			return moderateUser(t, a.admin, a.owner.ID, "suspend", note)
		}, "", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			a := actors{
				admin:    createApprovalUser(t, models.RoleAdmin, models.StatusActive),
				owner:    createApprovalUser(t, c.ownerRole, models.StatusActive),
				customer: createApprovalUser(t, models.RoleCustomer, models.StatusActive),
			}
			var before, after int64
			database.DB.Model(&models.Notification{}).Count(&before)
			if code := c.act(t, a); code != http.StatusOK {
				t.Fatalf("status %d", code)
			}
			waitAuditBy(t, a.admin.ID, 1)
			database.DB.Model(&models.Notification{}).Count(&after)

			got := notificationsOf(t, a.owner.ID)
			if c.wantRole == "" {
				if len(got) != 0 || after != before {
					t.Fatalf("tidak boleh ada notifikasi: %+v", got)
				}
				return
			}
			if len(got) != 1 || after != before+1 {
				t.Fatalf("pemilik menerima %d, total bertambah %d, want 1 dan 1", len(got), after-before)
			}
			n := got[0]
			if n.UserRole != c.wantRole || n.IsRead || !strings.Contains(n.Message, note) || !strings.Contains(n.Message, c.wantText) {
				t.Errorf("notifikasi: %+v", n)
			}
		})
	}
}

// Notifikasi gagal disimpan: tindakan Admin tetap berhasil dan audit log tetap ditulis.
func TestAdminActionSurvivesNotificationFailure(t *testing.T) {
	requireTestDB(t)
	admin := createApprovalUser(t, models.RoleAdmin, models.StatusActive)
	owner := createApprovalUser(t, models.RoleCustomer, models.StatusActive)
	profile := createApprovalProfile(t, owner.ID, models.VerificationPending, "")
	product := createNotifProduct(t, owner.ID)

	const hook = "test:fail_notifications_insert"
	if err := database.DB.Callback().Create().Before("gorm:create").Register(hook, func(tx *gorm.DB) {
		if tx.Statement.Schema != nil && tx.Statement.Schema.Table == "notifications" {
			tx.AddError(errors.New("gagal disengaja"))
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.DB.Callback().Create().Remove(hook) })

	if code := verifyUMKM(t, admin, profile.ID, "APPROVED", "lengkap"); code != http.StatusOK {
		t.Errorf("verifikasi: status %d", code)
	}
	if code := moderateProduct(t, admin, product.ID, "Suspended", "foto palsu"); code != http.StatusOK {
		t.Errorf("moderasi: status %d", code)
	}
	waitAuditBy(t, admin.ID, 2)
	gotUser, gotProfile := reloadApproval(t, owner.ID, profile.ID)
	var gotProduct models.Product
	database.DB.First(&gotProduct, product.ID)
	if gotUser.Role != models.RoleUmkm || gotProfile.VerificationStatus != models.VerificationApproved || gotProduct.Status != models.ProductStatusSuspended {
		t.Errorf("tindakan batal: role=%s profil=%s produk=%s", gotUser.Role, gotProfile.VerificationStatus, gotProduct.Status)
	}
	if n := len(notificationsOf(t, owner.ID)); n != 0 {
		t.Errorf("notifikasi %d, want 0", n)
	}
}

// Produk yang dialihkan sistem ke Waste Log memberi tahu pemiliknya, saat dibuat dan saat diubah.
func TestWasteProductNotifiesOwner(t *testing.T) {
	requireTestDB(t)
	u := createApprovalUser(t, models.RoleUmkm, models.StatusActive)
	cleanupSQL(t, "DELETE FROM waste_logs WHERE umkm_id = ?", u.ID)
	cleanupSQL(t, "DELETE FROM products WHERE umkm_id = ?", u.ID)

	p := createNotifProduct(t, u.ID)
	past := time.Now().Add(-time.Hour)
	body, _ := json.Marshal(map[string]any{"name": p.Name, "category": p.Category, "original_price": 20000, "rescue_price": 10000,
		"stock": 5, "weight_per_portion": 200, "production_time": past.Add(-48 * time.Hour), "expires_at": past, "dynamic_pricing_enabled": false})
	code, resp := sendJSON(t, productApp(u.ID), "PUT", fmt.Sprintf("/products/%d", p.ID), string(body))
	if code != http.StatusOK || resp["status"] != models.ProductStatusLimbah {
		t.Fatalf("PUT: %d %v", code, resp)
	}
	got := notificationsOf(t, u.ID)
	if len(got) != 1 || got[0].UserRole != models.RoleUmkm || got[0].Title != "Produk Menjadi Limbah" {
		t.Fatalf("notifikasi: %+v", got)
	}
}

func TestNotificationAccessOnlyForOwner(t *testing.T) {
	requireTestDB(t)
	owner := createApprovalUser(t, models.RoleUmkm, models.StatusActive)
	other := createApprovalUser(t, models.RoleUmkm, models.StatusActive)
	admin := createApprovalUser(t, models.RoleAdmin, models.StatusActive)
	// Dikirim saat pemilik masih CUSTOMER; harus tetap terbaca setelah role-nya UMKM.
	for _, role := range []string{models.RoleCustomer, models.RoleUmkm} {
		n := models.Notification{UserID: owner.ID, UserRole: role, Title: "Uji", Message: role}
		if err := database.DB.Create(&n).Error; err != nil {
			t.Fatal(err)
		}
	}
	first := notificationsOf(t, owner.ID)[0]

	request := func(u *models.User, method, url string) (int, []byte) {
		app := fiber.New()
		app.Use(func(c *fiber.Ctx) error {
			if u != nil {
				c.Locals("user", &JWTClaims{UserID: u.ID, Role: u.Role})
			}
			return c.Next()
		})
		app.Get("/user/:user_id", GetNotificationsByUser)
		app.Get("/unread/:user_id", GetUnreadCount)
		app.Put("/:id/read", MarkAsRead)
		app.Put("/read-all/:user_id", MarkAllAsRead)
		resp, err := app.Test(httptest.NewRequest(method, url, nil), -1)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var raw json.RawMessage
		if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
			t.Fatal(err)
		}
		return resp.StatusCode, raw
	}
	unread := func() int {
		n := 0
		for _, x := range notificationsOf(t, owner.ID) {
			if !x.IsRead {
				n++
			}
		}
		return n
	}

	list, count := fmt.Sprintf("/user/%d", owner.ID), fmt.Sprintf("/unread/%d", owner.ID)
	read, readAll := fmt.Sprintf("/%d/read", first.ID), fmt.Sprintf("/read-all/%d", owner.ID)
	for name, u := range map[string]*models.User{"UMKM lain": &other, "Admin": &admin, "tanpa klaim": nil} {
		want := http.StatusForbidden
		if u == nil {
			want = http.StatusUnauthorized
		}
		for _, r := range [][2]string{{"GET", list}, {"GET", count}, {"PUT", read}, {"PUT", readAll}} {
			if code, raw := request(u, r[0], r[1]); code != want {
				t.Errorf("%s %s %s: %d %s, want %d", name, r[0], r[1], code, raw, want)
			}
		}
	}
	if n := unread(); n != 2 {
		t.Fatalf("akun lain mengubah notifikasi: belum dibaca %d, want 2", n)
	}

	code, raw := request(&owner, "GET", list)
	var got []models.Notification
	if err := json.Unmarshal(raw, &got); err != nil || code != http.StatusOK || len(got) != 2 {
		t.Fatalf("daftar pemilik: %d %s", code, raw)
	}
	if code, raw := request(&owner, "GET", count); code != http.StatusOK || string(raw) != `{"count":2}` {
		t.Errorf("jumlah: %d %s", code, raw)
	}
	if code, _ := request(&owner, "PUT", read); code != http.StatusOK || unread() != 1 {
		t.Errorf("tandai satu: %d, belum dibaca %d", code, unread())
	}
	if code, _ := request(&owner, "PUT", readAll); code != http.StatusOK || unread() != 0 {
		t.Errorf("tandai semua: %d, belum dibaca %d", code, unread())
	}
	if code, _ := request(&owner, "PUT", "/4294967295/read"); code != http.StatusNotFound {
		t.Errorf("id tidak ada: %d, want 404", code)
	}
	if code, _ := request(&owner, "PUT", "/abc/read"); code != http.StatusBadRequest {
		t.Errorf("id bukan angka: %d, want 400", code)
	}
}

// Migrasi dijalankan dalam transaksi yang dibatalkan, jadi skema DB tes tidak berubah.
func TestNotificationsUmkmIDMigration(t *testing.T) {
	requireTestDB(t)
	load := func(step string) string {
		raw, err := os.ReadFile("../migrations/notifications_umkm_id_nullable_" + step + ".sql")
		if err != nil {
			t.Fatal(err)
		}
		return strings.NewReplacer("BEGIN;", "", "COMMIT;", "").Replace(string(raw))
	}
	sql := map[string]string{"up": load("up"), "down": load("down")}

	tx := database.DB.Begin()
	defer tx.Rollback()
	exec := func(q string) {
		t.Helper()
		if err := tx.Exec(q).Error; err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	exec("ALTER TABLE notifications ADD COLUMN IF NOT EXISTS umkm_id bigint")
	exec("UPDATE notifications SET umkm_id = user_id WHERE umkm_id IS NULL")
	exec("ALTER TABLE notifications ALTER COLUMN umkm_id SET NOT NULL")

	insert := func() error {
		tx.SavePoint("sebelum_insert")
		err := tx.Create(&models.Notification{UserID: 987654321, UserRole: models.RoleUmkm, Title: "Uji", Message: "Uji"}).Error
		if err != nil {
			tx.RollbackTo("sebelum_insert")
		}
		return err
	}
	if insert() == nil {
		t.Fatal("skema lama seharusnya menolak INSERT")
	}
	rows := int64(0)
	for i, step := range []string{"up", "up", "down", "down", "up"} {
		exec(sql[step])
		err := insert()
		if (err == nil) != (step == "up") {
			t.Fatalf("langkah %d (%s): INSERT err=%v", i+1, step, err)
		}
		if err == nil {
			rows++
		}
		var n int64
		tx.Model(&models.Notification{}).Where("user_id = 987654321").Count(&n)
		if n != rows {
			t.Fatalf("langkah %d (%s): %d baris, want %d", i+1, step, n, rows)
		}
	}

	// Database dari AutoMigrate tidak punya kolom umkm_id.
	exec("ALTER TABLE notifications DROP COLUMN umkm_id")
	exec(sql["up"])
	exec(sql["down"])
	if err := insert(); err != nil {
		t.Errorf("tanpa kolom umkm_id: %v", err)
	}
}
