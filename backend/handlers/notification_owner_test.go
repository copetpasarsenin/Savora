package handlers

import (
	"fmt"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/saveplate/backend/database"
	"github.com/saveplate/backend/models"
)

func notificationApp(claims *JWTClaims) *fiber.App {
	app := fiber.New()
	app.Use(recover.New(), func(c *fiber.Ctx) error {
		if claims != nil {
			c.Locals("user", claims)
		}
		return c.Next()
	})
	app.Get("/user/:user_id", GetNotificationsByUser)
	app.Get("/unread/:user_id", GetUnreadCount)
	app.Put("/:id/read", MarkAsRead)
	app.Put("/read-all/:user_id", MarkAllAsRead)
	return app
}

// Temuan F-05: notifikasi hanya bisa dibaca dan ditandai oleh pemiliknya, Admin pun tidak.
func TestNotificationOwnerDB(t *testing.T) {
	owner, _ := pricingFixture(t, 3*time.Hour, nil)
	other, _ := pricingFixture(t, 3*time.Hour, nil)
	cleanupSQL(t, "DELETE FROM notifications WHERE user_id IN (?, ?)", owner.ID, other.ID)
	const secret = "Notifikasi rahasia F05"
	// SQL langsung: kolom umkm_id wajib diisi di database tetapi tidak ada di model.
	insert := func(userID uint, role string) (id uint) {
		t.Helper()
		if err := database.DB.Raw(`INSERT INTO notifications (umkm_id, user_id, user_role, title, message, is_read, created_at)
			VALUES (?, ?, ?, ?, 'isi', false, now()) RETURNING id`, userID, userID, role, secret).Scan(&id).Error; err != nil {
			t.Fatal(err)
		}
		return id
	}
	ownID := insert(owner.ID, "umkm")
	insert(owner.ID, "UMKM") // penulisan role di database tidak seragam
	insert(owner.ID, "CUSTOMER")
	insert(other.ID, "umkm")
	unread := func(userID uint) (n int64) {
		t.Helper()
		if err := database.DB.Model(&models.Notification{}).Where("user_id = ? AND is_read = false", userID).Count(&n).Error; err != nil {
			t.Fatal(err)
		}
		return n
	}

	callers := []struct {
		name   string
		claims *JWTClaims
		status int
		code   string
	}{
		{"pemilik", &JWTClaims{UserID: owner.ID, Role: models.RoleUmkm}, 200, ""},
		{"pengguna lain", &JWTClaims{UserID: other.ID, Role: models.RoleUmkm}, 403, "FORBIDDEN"},
		{"Admin", &JWTClaims{UserID: other.ID, Role: models.RoleAdmin}, 403, "FORBIDDEN"},
		{"tanpa token", nil, 401, "UNAUTHORIZED"},
	}
	// ?role=umkm dikirim frontend lama; sekarang diabaikan.
	endpoints := []struct {
		name, method, path string
		id                 uint
		ownerUnread        int64 // sisa belum dibaca milik owner setelah pemilik memanggil
		want               string
	}{
		{"daftar", "GET", "/user/%v?role=umkm", owner.ID, 3, secret},
		{"jumlah belum dibaca", "GET", "/unread/%v?role=umkm", owner.ID, 3, `{"count":3}`},
		{"tandai satu", "PUT", "/%v/read", ownID, 2, `{"message":"Notification marked as read"}`},
		{"tandai semua", "PUT", "/read-all/%v?role=umkm", owner.ID, 0, `{"message":"All notifications marked as read"}`},
	}
	send := func(t *testing.T, claims *JWTClaims, method, url string) (int, string, string) {
		t.Helper()
		if err := database.DB.Exec("UPDATE notifications SET is_read = false WHERE user_id IN (?, ?)", owner.ID, other.ID).Error; err != nil {
			t.Fatal(err)
		}
		code, body := sendRaw(t, notificationApp(claims), method, url)
		var errCode string
		if strings.HasPrefix(body, "{") {
			info, _ := decodeJSON(t, body)["error"].(map[string]any)
			errCode, _ = info["code"].(string)
		}
		return code, errCode, body
	}
	for _, e := range endpoints {
		for _, c := range callers {
			t.Run(e.name+" "+c.name, func(t *testing.T) {
				status, code, body := send(t, c.claims, e.method, fmt.Sprintf(e.path, e.id))
				if status != c.status || code != c.code {
					t.Errorf("status=%d code=%q, want %d %q; body=%s", status, code, c.status, c.code, body)
				}
				wantUnread := int64(3)
				if c.status == 200 {
					wantUnread = e.ownerUnread
					if !strings.Contains(body, e.want) {
						t.Errorf("body=%s, want berisi %s", body, e.want)
					}
					if strings.HasPrefix(e.path, "/user/") && strings.Count(body, secret) != 3 {
						t.Errorf("body=%s, want 3 notifikasi milik sendiri", body)
					}
				} else if strings.Contains(body, secret) || strings.Contains(body, `"count"`) {
					t.Errorf("isi notifikasi terkirim: %s", body)
				}
				if n := unread(owner.ID); n != wantUnread {
					t.Errorf("belum dibaca milik owner=%d, want %d", n, wantUnread)
				}
				if n := unread(other.ID); n != 1 {
					t.Errorf("belum dibaca milik pengguna lain=%d, want 1", n)
				}
			})
		}
		for _, id := range []string{"abc", "0", "1=1"} {
			t.Run(e.name+" ID "+id, func(t *testing.T) {
				if status, code, body := send(t, callers[0].claims, e.method, fmt.Sprintf(e.path, id)); status != 400 || code != "VALIDATION_ERROR" {
					t.Errorf("status=%d body=%s, want 400 VALIDATION_ERROR", status, body)
				}
				if status, _, body := send(t, nil, e.method, fmt.Sprintf(e.path, id)); status != 401 {
					t.Errorf("belum login: status=%d body=%s, want 401", status, body)
				}
			})
		}
	}
	t.Run("notifikasi tidak ada", func(t *testing.T) {
		if status, code, body := send(t, callers[0].claims, "PUT", "/999999999/read"); status != 404 || code != "NOTIFICATION_NOT_FOUND" {
			t.Errorf("status=%d body=%s, want 404 NOTIFICATION_NOT_FOUND", status, body)
		}
	})
}

// sendRaw seperti getRec, untuk method selain GET.
func sendRaw(t *testing.T, app *fiber.App, method, url string) (int, string) {
	t.Helper()
	resp, err := app.Test(httptest.NewRequest(method, url, nil), -1)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}
