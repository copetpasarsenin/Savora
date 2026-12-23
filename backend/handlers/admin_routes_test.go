package handlers_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"
	"github.com/saveplate/backend/database"
	"github.com/saveplate/backend/handlers"
	"github.com/saveplate/backend/models"
	"github.com/saveplate/backend/routes"
)

const routeTestSecret = "test-secret"

func routeApp(t *testing.T) *fiber.App {
	t.Helper()
	t.Setenv("JWT_SECRET", routeTestSecret)
	app := fiber.New()
	routes.SetupRoutes(app)
	return app
}

func bearerFor(t *testing.T, u models.User) string {
	t.Helper()
	s, err := jwt.NewWithClaims(jwt.SigningMethodHS256, handlers.JWTClaims{
		UserID: u.ID, Email: u.Email, Role: u.Role,
		RegisteredClaims: jwt.RegisteredClaims{ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))},
	}).SignedString([]byte(routeTestSecret))
	if err != nil {
		t.Fatal(err)
	}
	return "Bearer " + s
}

// patchUserStatus memanggil PATCH /api/admin/users/:id/status lewat rute dan middleware yang sebenarnya.
func patchUserStatus(t *testing.T, app *fiber.App, auth string, id uint, body string) int {
	t.Helper()
	req := httptest.NewRequest(http.MethodPatch, fmt.Sprintf("/api/admin/users/%d/status", id), strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	return resp.StatusCode
}

func userStatus(t *testing.T, id uint) string {
	t.Helper()
	var u models.User
	if err := database.DB.First(&u, id).Error; err != nil {
		t.Fatal(err)
	}
	return u.Status
}

// Tombol di Kelola Customer dan Kelola UMKM: suspend lalu approve, masing-masing tercatat di audit log.
func TestAdminUserStatusRoute(t *testing.T) {
	handlers.RequireTestDB(t)
	app := routeApp(t)
	for _, role := range []string{models.RoleCustomer, models.RoleUmkm} {
		t.Run(role, func(t *testing.T) {
			admin := handlers.CreateApprovalUser(t, models.RoleAdmin, models.StatusActive)
			target := handlers.CreateApprovalUser(t, role, models.StatusActive)
			auth := bearerFor(t, admin)

			for i, step := range []struct{ action, wantStatus, wantAudit string }{
				{"suspend", models.StatusSuspended, "SUSPEND_USER"},
				{"approve", models.StatusActive, "APPROVE_USER"},
			} {
				note := fmt.Sprintf("Catatan %s %d", step.action, target.ID)
				if code := patchUserStatus(t, app, auth, target.ID, fmt.Sprintf(`{"action":%q,"note":%q}`, step.action, note)); code != http.StatusOK {
					t.Fatalf("%s: status %d, want 200", step.action, code)
				}
				if got := userStatus(t, target.ID); got != step.wantStatus {
					t.Errorf("%s: status akun %s, want %s", step.action, got, step.wantStatus)
				}
				handlers.WaitAuditBy(t, admin.ID, int64(i+1))
				var n int64
				database.DB.Table("audit_logs").Where("actor_id = ? AND action = ? AND target_type = 'USER' AND target_id = ? AND note = ?",
					admin.ID, step.wantAudit, target.ID, note).Count(&n)
				if n != 1 {
					t.Errorf("%s: %d audit log %s, want 1", step.action, n, step.wantAudit)
				}
			}
		})
	}
}

// Selain Admin ditolak, dan permintaan tidak sah tidak mengubah akun maupun menulis audit log.
func TestAdminUserStatusRouteRejects(t *testing.T) {
	handlers.RequireTestDB(t)
	app := routeApp(t)
	admin := handlers.CreateApprovalUser(t, models.RoleAdmin, models.StatusActive)
	target := handlers.CreateApprovalUser(t, models.RoleCustomer, models.StatusActive)
	const suspend = `{"action":"suspend","note":"uji"}`

	auths := map[string]string{models.RoleAdmin: bearerFor(t, admin), "tanpa login": ""}
	for _, role := range []string{models.RoleCustomer, models.RoleUmkm, models.RoleMitraDonasi} {
		auths[role] = bearerFor(t, handlers.CreateApprovalUser(t, role, models.StatusActive))
	}
	for _, c := range []struct {
		name, as, body string
		want           int
	}{
		{"tanpa login", "tanpa login", suspend, http.StatusUnauthorized},
		{"customer", models.RoleCustomer, suspend, http.StatusForbidden},
		{"umkm", models.RoleUmkm, suspend, http.StatusForbidden},
		{"mitra donasi", models.RoleMitraDonasi, suspend, http.StatusForbidden},
		{"tanpa catatan", models.RoleAdmin, `{"action":"suspend","note":""}`, http.StatusBadRequest},
		{"action activate tidak dikenal", models.RoleAdmin, `{"action":"activate","note":"uji"}`, http.StatusBadRequest},
	} {
		if code := patchUserStatus(t, app, auths[c.as], target.ID, c.body); code != c.want {
			t.Errorf("%s: status %d, want %d", c.name, code, c.want)
		}
		if got := userStatus(t, target.ID); got != models.StatusActive {
			t.Fatalf("%s: status akun berubah menjadi %s", c.name, got)
		}
	}
	// Audit log ditulis asinkron; beri waktu supaya baris yang keliru sempat terlihat.
	time.Sleep(200 * time.Millisecond)
	var n int64
	database.DB.Table("audit_logs").Where("target_type = 'USER' AND target_id = ?", target.ID).Count(&n)
	if n != 0 {
		t.Errorf("%d audit log untuk permintaan yang ditolak, want 0", n)
	}
}
