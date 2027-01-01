package main

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/saveplate/backend/models"
	"github.com/saveplate/backend/services"
)

// seedProduct: satu produk sah milik testOwnerID.
func seedProduct(t *testing.T, status string) models.Product {
	t.Helper()
	now := time.Now().Truncate(time.Microsecond)
	produced, deadline := now.Add(-time.Hour), now.Add(4*time.Hour)
	p := models.Product{UmkmID: testOwnerID, Name: "Nasi F07", Category: "Makanan Siap Saji", OriginalPrice: 50000,
		RescuePrice: 20000, MinPrice: 12000, Stock: 5, InitialStock: 5, WeightPerPortion: 200, FoodTrustStatus: "Layak Dijual",
		PackagingCondition: "Standar", StorageMethod: "Sesuai", Status: status, ProductionTime: &produced,
		ExpiresAt: &deadline, PickupDeadline: &deadline, Tags: []string{}}
	if err := services.DB.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	return p
}

// productRow: seluruh kolom baris produk, untuk memastikan tidak ada satu pun yang berubah.
func productRow(t *testing.T, id uint) map[string]any {
	t.Helper()
	row := map[string]any{}
	if err := services.DB.Table("products").Where("id = ?", id).Take(&row).Error; err != nil {
		t.Fatalf("produk %d: %v", id, err)
	}
	return row
}

func errorCode(body string) string {
	var got struct {
		Code  string          `json:"code"`
		Error json.RawMessage `json:"error"`
	}
	json.Unmarshal([]byte(body), &got)
	if got.Code != "" {
		return got.Code
	}
	var info struct {
		Code string `json:"code"`
	}
	json.Unmarshal(got.Error, &info)
	return info.Code
}

// Temuan F-07: produk Suspended dikunci dari pemiliknya dan hanya dilepas lewat endpoint moderasi.
func TestSuspendedProductDB(t *testing.T) {
	routeDB(t)
	app := routeApp(t)
	owner, other := bearer(t, testOwnerID, models.RoleUmkm), bearer(t, testOtherID, models.RoleUmkm)
	admin := bearer(t, 1, models.RoleAdmin)
	const own = "milik testOwnerID" // path diganti ke produk baru di tiap kasus

	for _, c := range []struct {
		name, method, path, auth, body string
		status                         int
		code                           string
	}{
		{"UMKM mengirim status Aktif", "PUT", own, owner, `{"status":"Aktif"}`, 403, "PRODUCT_SUSPENDED"},
		{"UMKM mengubah stok", "PUT", own, owner, `{"stock":9}`, 403, "PRODUCT_SUSPENDED"},
		{"UMKM mengirim body rusak", "PUT", own, owner, `{`, 403, "PRODUCT_SUSPENDED"},
		{"UMKM menghapus produk", "DELETE", own, owner, "", 403, "PRODUCT_SUSPENDED"},
		{"UMKM lain mengubah", "PUT", own, other, `{"stock":9}`, 403, ""},
		{"UMKM lain menghapus", "DELETE", own, other, "", 403, ""},
		{"tanpa token mengubah", "PUT", own, "", `{"stock":9}`, 401, "UNAUTHORIZED"},
		{"tanpa token menghapus", "DELETE", own, "", "", 401, "UNAUTHORIZED"},
		{"ID tidak valid", "PUT", "/api/products/abc", owner, `{"stock":9}`, 400, ""},
		{"produk tidak ada", "PUT", "/api/products/999999999", owner, `{"stock":9}`, 404, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := seedProduct(t, models.ProductStatusSuspended)
			before, path := productRow(t, p.ID), c.path
			if path == own {
				path = fmt.Sprintf("/api/products/%d", p.ID)
			}
			status, body := request(t, app, c.method, path, c.auth, c.body)
			if status != c.status || errorCode(body) != c.code {
				t.Errorf("status=%d body=%s, want %d %q", status, body, c.status, c.code)
			}
			if after := productRow(t, p.ID); !reflect.DeepEqual(before, after) {
				t.Errorf("baris produk berubah:\n%v\n%v", before, after)
			}
		})
	}
	t.Run("pesan untuk UMKM", func(t *testing.T) {
		p := seedProduct(t, models.ProductStatusSuspended)
		_, body := request(t, app, "PUT", fmt.Sprintf("/api/products/%d", p.ID), owner, `{"stock":9}`)
		want := `{"code":"PRODUCT_SUSPENDED","error":"Produk sedang disuspend Admin, jadi tidak bisa diubah atau dihapus"}`
		if body != want {
			t.Errorf("body=%s, want %s", body, want)
		}
	})

	// Admin boleh mengubah data, tetapi tidak melepas Suspended lewat jalur ini, termasuk lewat Limbah otomatis.
	for _, body := range []string{`{"status":"Aktif","stock":7}`, `{"status":"Habis","stock":7}`, `{"packaging_condition":"Rusak","stock":7}`, `{"packaging_condition":"Standar","stock":7}`} {
		t.Run("Admin "+body, func(t *testing.T) {
			p := seedProduct(t, models.ProductStatusSuspended)
			status, resp := request(t, app, "PUT", fmt.Sprintf("/api/products/%d", p.ID), admin, body)
			row := productRow(t, p.ID)
			if status != 200 || row["status"] != models.ProductStatusSuspended || fmt.Sprint(row["stock"]) != "7" {
				t.Errorf("status=%d produk=%v stok=%v body=%s, want 200 Suspended 7", status, row["status"], row["stock"], resp)
			}
		})
	}
	t.Run("setelah diaktifkan Admin", func(t *testing.T) {
		p := seedProduct(t, models.ProductStatusSuspended)
		path := fmt.Sprintf("/api/products/%d", p.ID)
		status, body := request(t, app, "PATCH", fmt.Sprintf("/api/admin/products/%d/status", p.ID), admin, `{"status":"Active","note":"Sudah diperiksa"}`)
		if row := productRow(t, p.ID); status != 200 || row["status"] != models.ProductStatusAktif {
			t.Fatalf("moderasi: status=%d produk=%v body=%s", status, row["status"], body)
		}
		var logs int64
		for range 100 { // audit log ditulis di goroutine
			services.DB.Table("audit_logs").Where("action = ? AND target_id = ?", "MODERATE_PRODUCT_ACTIVE", p.ID).Count(&logs)
			if logs > 0 {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		if logs != 1 {
			t.Errorf("audit log = %d, want 1", logs)
		}
		if status, body := request(t, app, "PUT", path, owner, `{"stock":3}`); status != 200 || fmt.Sprint(productRow(t, p.ID)["stock"]) != "3" {
			t.Errorf("UMKM mengubah produk: status=%d body=%s", status, body)
		}
		if status, body := request(t, app, "DELETE", path, owner); status != 200 {
			t.Errorf("UMKM menghapus produk: status=%d body=%s", status, body)
		}
	})
}

// Temuan F-07: POST /api/orders hanya untuk Customer, diuji lewat route asli.
func TestCreateOrderRoleDB(t *testing.T) {
	routeDB(t)
	t.Setenv("JWT_SECRET", "test-secret")
	app := fiber.New()
	setupRoutes(app, services.NewDevPaymentService()) // pembayaran simulasi, tanpa jaringan
	p := seedProduct(t, models.ProductStatusAktif)
	body := fmt.Sprintf(`{"product_id":%d,"quantity":2,"billing_name":"Tes","billing_email":"tes@test.com","billing_phone":"0812"}`, p.ID)

	for _, c := range []struct {
		name, auth string
		status     int
		code       string
		stock      int
		orders     int64
	}{
		{"tanpa token", "", 401, "UNAUTHORIZED", 5, 0},
		{"UMKM pemilik produk", bearer(t, testOwnerID, models.RoleUmkm), 403, "FORBIDDEN", 5, 0},
		{"UMKM lain", bearer(t, testOtherID, models.RoleUmkm), 403, "FORBIDDEN", 5, 0},
		{"Admin", bearer(t, 1, models.RoleAdmin), 403, "FORBIDDEN", 5, 0},
		{"Mitra Donasi", bearer(t, 103, models.RoleMitraDonasi), 403, "FORBIDDEN", 5, 0},
		{"Customer", bearer(t, 104, models.RoleCustomer), 201, "", 3, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			var orders int64
			// Setiap kasus mulai dari stok 5 tanpa order, supaya kegagalan satu kasus tidak merambat.
			services.DB.Exec("DELETE FROM orders")
			services.DB.Exec("UPDATE products SET stock = 5 WHERE id = ?", p.ID)
			status, resp := request(t, app, "POST", "/api/orders", c.auth, body)
			if status != c.status || errorCode(resp) != c.code {
				t.Errorf("status=%d body=%s, want %d %q", status, resp, c.status, c.code)
			}
			if err := services.DB.Model(&models.Order{}).Count(&orders).Error; err != nil {
				t.Fatal(err)
			}
			if stock := fmt.Sprint(productRow(t, p.ID)["stock"]); stock != fmt.Sprint(c.stock) || orders != c.orders {
				t.Errorf("stok=%s order=%d, want %d dan %d", stock, orders, c.stock, c.orders)
			}
		})
	}
}
