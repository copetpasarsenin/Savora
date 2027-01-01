package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"
	"github.com/saveplate/backend/models"
	"github.com/saveplate/backend/services"
	"gorm.io/gorm"
)

// Temuan F-08, diuji lewat route asli: token mengikuti keadaan akun di database.

const (
	sessionPassword = "password-tes"
	sessionEnded    = "Sesi sudah berakhir. Silakan login kembali"
)

func seedAccount(t *testing.T, role string) models.User {
	t.Helper()
	u := models.User{Name: "Akun F08", Email: fmt.Sprintf("f08_%d@test.com", time.Now().UnixNano()), Role: role}
	if err := u.SetPassword(sessionPassword); err != nil {
		t.Fatal(err)
	}
	if err := services.DB.Create(&u).Error; err != nil {
		t.Fatal(err)
	}
	return u
}

func loginToken(t *testing.T, app *fiber.App, u models.User) string {
	t.Helper()
	status, body := request(t, app, "POST", "/api/auth/login", "", fmt.Sprintf(`{"email":%q,"password":%q}`, u.Email, sessionPassword))
	var got struct{ Data struct{ Token string } }
	if err := json.Unmarshal([]byte(body), &got); err != nil || status != 200 || got.Data.Token == "" {
		t.Fatalf("login: status=%d body=%s", status, body)
	}
	return "Bearer " + got.Data.Token
}

// wantReply memeriksa status dan kode; message diperiksa bila diisi.
func wantReply(t *testing.T, app *fiber.App, label, method, path, auth, body string, status int, code string, message ...string) {
	t.Helper()
	got, resp := request(t, app, method, path, auth, body)
	if got != status || errorCode(resp) != code || !strings.Contains(resp, strings.Join(message, "")) {
		t.Errorf("%s: %s %s: status=%d body=%s, want %d %q %s", label, method, path, got, resp, status, code, message)
	}
}

// userRow: kolom users yang relevan untuk sesi.
func userRow(t *testing.T, id uint) (row struct {
	Name, Status string
	TokenVersion int
}) {
	t.Helper()
	if err := services.DB.Table("users").Where("id = ?", id).Take(&row).Error; err != nil {
		t.Fatal(err)
	}
	return row
}

// waitAudit menunggu audit log yang ditulis di goroutine, supaya tidak tertinggal setelah schema tes dihapus.
func waitAudit(t *testing.T, want int64) {
	t.Helper()
	var n int64
	for range 100 {
		services.DB.Table("audit_logs").Count(&n)
		if n >= want {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Errorf("audit log = %d, want %d", n, want)
}

func TestLogoutRevokesTokensDB(t *testing.T) {
	routeDB(t)
	app := routeApp(t)
	u, other := seedAccount(t, models.RoleCustomer), seedAccount(t, models.RoleCustomer)
	first, second, otherToken := loginToken(t, app, u), loginToken(t, app, u), loginToken(t, app, other)
	protected := []string{"/api/me", "/api/orders"}

	for _, path := range protected {
		wantReply(t, app, "setelah login", "GET", path, first, "", 200, "")
	}
	wantReply(t, app, "tanpa token", "POST", "/api/auth/logout", "", "", 401, "UNAUTHORIZED")
	wantReply(t, app, "logout", "POST", "/api/auth/logout", first, "", 200, "")
	if v := userRow(t, u.ID).TokenVersion; v != 2 {
		t.Errorf("token_version=%d, want 2", v)
	}
	for _, path := range protected {
		wantReply(t, app, "setelah logout", "GET", path, first, "", 401, "UNAUTHORIZED", sessionEnded)
		wantReply(t, app, "perangkat lain setelah logout", "GET", path, second, "", 401, "UNAUTHORIZED", sessionEnded)
		wantReply(t, app, "akun lain", "GET", path, otherToken, "", 200, "")
	}
	wantReply(t, app, "logout kedua", "POST", "/api/auth/logout", first, "", 401, "UNAUTHORIZED")
	again := loginToken(t, app, u)
	for _, path := range protected {
		wantReply(t, app, "login lagi", "GET", path, again, "", 200, "")
		wantReply(t, app, "token lama setelah login lagi", "GET", path, first, "", 401, "UNAUTHORIZED")
	}
}

func TestStaleTokensDB(t *testing.T) {
	routeDB(t)
	app := routeApp(t)
	u, deleted, pending := seedAccount(t, models.RoleCustomer), seedAccount(t, models.RoleCustomer), seedAccount(t, models.RoleCustomer)
	exp := time.Now().Add(time.Hour).Unix()
	noVersion := signToken(t, jwt.MapClaims{"user_id": u.ID, "email": u.Email, "role": u.Role, "exp": exp})
	deletedToken, pendingToken := loginToken(t, app, deleted), loginToken(t, app, pending)
	services.DB.Exec("DELETE FROM users WHERE id = ?", deleted.ID)
	services.DB.Exec("UPDATE users SET status = 'PENDING' WHERE id = ?", pending.ID)
	for _, path := range []string{"/api/me", "/api/orders"} {
		wantReply(t, app, "tanpa versi", "GET", path, noVersion, "", 401, "UNAUTHORIZED", sessionEnded)
		wantReply(t, app, "akun dihapus", "GET", path, deletedToken, "", 401, "UNAUTHORIZED", sessionEnded)
		wantReply(t, app, "akun PENDING", "GET", path, pendingToken, "", 200, "")
	}
}

func TestTokenLifetimeDB(t *testing.T) {
	routeDB(t)
	app := routeApp(t)
	email := fmt.Sprintf("f08_%d@test.com", time.Now().UnixNano())
	_, body := request(t, app, "POST", "/api/auth/register", "", fmt.Sprintf(`{"name":"Tes","email":%q,"password":%q}`, email, sessionPassword))
	var registered struct{ Data struct{ Token string } }
	json.Unmarshal([]byte(body), &registered)
	for name, token := range map[string]string{"login": loginToken(t, app, models.User{Email: email}), "registrasi": "Bearer " + registered.Data.Token} {
		wantReply(t, app, name, "GET", "/api/me", token, "", 200, "")
		claims := jwt.MapClaims{}
		if _, _, err := jwt.NewParser().ParseUnverified(strings.TrimPrefix(token, "Bearer "), claims); err != nil {
			t.Fatal(err)
		}
		exp, _ := claims.GetExpirationTime()
		iat, _ := claims.GetIssuedAt()
		if got := exp.Sub(iat.Time); got != 8*time.Hour {
			t.Errorf("%s: masa berlaku %v, want 8 jam", name, got)
		}
	}
}

func TestSuspendRevokesTokensDB(t *testing.T) {
	routeDB(t)
	app := routeApp(t)
	target, other := seedAccount(t, models.RoleCustomer), seedAccount(t, models.RoleCustomer)
	token, otherToken := loginToken(t, app, target), loginToken(t, app, other)
	admin := loginToken(t, app, seedAccount(t, models.RoleAdmin))
	moderate := func(action string) {
		t.Helper()
		wantReply(t, app, action, "PATCH", fmt.Sprintf("/api/admin/users/%d/suspend", target.ID), admin, fmt.Sprintf(`{"action":%q,"note":"Tes"}`, action), 200, "")
	}

	moderate("suspend")
	if row := userRow(t, target.ID); row.Status != models.StatusSuspended || row.TokenVersion != 2 {
		t.Errorf("setelah suspend: %+v, want SUSPENDED versi 2", row)
	}
	for _, path := range []string{"/api/me", "/api/orders"} {
		wantReply(t, app, "disuspend", "GET", path, token, "", 401, "ACCOUNT_SUSPENDED", "Akun Anda telah disuspend. Hubungi admin untuk informasi lebih lanjut")
	}
	moderate("approve")
	if row := userRow(t, target.ID); row.Status != models.StatusActive || row.TokenVersion != 2 {
		t.Errorf("setelah diaktifkan: %+v, want ACTIVE versi 2", row)
	}
	wantReply(t, app, "token lama setelah diaktifkan", "GET", "/api/me", token, "", 401, "UNAUTHORIZED", sessionEnded)
	wantReply(t, app, "login lagi", "GET", "/api/me", loginToken(t, app, target), "", 200, "")
	wantReply(t, app, "akun lain", "GET", "/api/me", otherToken, "", 200, "")
	waitAudit(t, 2)
}

func TestRoleFromDatabaseDB(t *testing.T) {
	routeDB(t)
	app := routeApp(t)
	demoted, promoted := seedAccount(t, models.RoleAdmin), seedAccount(t, models.RoleCustomer)
	oldAdmin, oldCustomer := loginToken(t, app, demoted), loginToken(t, app, promoted)
	wantReply(t, app, "masih Admin", "GET", "/api/admin/users", oldAdmin, "", 200, "")
	wantReply(t, app, "masih Customer", "GET", "/api/admin/users", oldCustomer, "", 403, "FORBIDDEN")
	setRole(t, demoted.ID, models.RoleCustomer)
	setRole(t, promoted.ID, models.RoleAdmin)
	wantReply(t, app, "token Admin, akun Customer", "GET", "/api/admin/users", oldAdmin, "", 403, "FORBIDDEN")
	wantReply(t, app, "token Customer, akun Admin", "GET", "/api/admin/users", oldCustomer, "", 200, "")
}

func TestOptionalAuthRevokedTokenDB(t *testing.T) {
	routeDB(t)
	app := routeApp(t)
	owner := seedAccount(t, models.RoleUmkm)
	p := seedProduct(t, models.ProductStatusAktif)
	services.DB.Exec("UPDATE products SET umkm_id = ? WHERE id = ?", owner.ID, p.ID)
	path := fmt.Sprintf("/api/products/umkm/%d", owner.ID)
	minPriceSent := func(label, token string, want bool) {
		t.Helper()
		status, body := request(t, app, "GET", path, token)
		if status != 200 || !strings.Contains(body, p.Name) || strings.Contains(body, `"min_price"`) != want {
			t.Errorf("%s: status=%d body=%s, want 200 dengan min_price=%v", label, status, body, want)
		}
	}

	token := loginToken(t, app, owner)
	minPriceSent("token berlaku", token, true)
	request(t, app, "POST", "/api/auth/logout", token)
	minPriceSent("token dicabut", token, false)
	token = loginToken(t, app, owner)
	services.DB.Exec("UPDATE users SET status = 'SUSPENDED' WHERE id = ?", owner.ID)
	minPriceSent("akun disuspend", token, false)
}

func TestAuthDatabaseErrorDB(t *testing.T) {
	routeDB(t)
	app := routeApp(t)
	token := loginToken(t, app, seedAccount(t, models.RoleCustomer))
	services.DB.Exec("ALTER TABLE users RENAME TO users_hilang")
	status, body := request(t, app, "GET", "/api/orders", token)
	if status != 500 || errorCode(body) != "INTERNAL_ERROR" || strings.Contains(body, "relation") || strings.Contains(body, "SQL") {
		t.Errorf("status=%d body=%s, want 500 INTERNAL_ERROR tanpa detail", status, body)
	}
}

// afterUserRead menjalankan change satu kali, tepat setelah handler membaca baris users secara utuh.
// Pengecekan akun di middleware memilih kolom tertentu, jadi tidak ikut memicunya.
func afterUserRead(t *testing.T, change string, id uint) (fired *bool) {
	t.Helper()
	fired = new(bool)
	err := services.DB.Callback().Query().After("gorm:query").Register("tes:perubahan_bersamaan", func(tx *gorm.DB) {
		if *fired || tx.Statement.Table != "users" || len(tx.Statement.Selects) > 0 {
			return
		}
		*fired = true
		if err := tx.Session(&gorm.Session{NewDB: true}).Exec(change, id).Error; err != nil {
			t.Error(err)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { services.DB.Callback().Query().Remove("tes:perubahan_bersamaan") })
	return fired
}

func TestProfileUpdateKeepsSessionColumnsDB(t *testing.T) {
	routeDB(t)
	app := routeApp(t)
	u := seedAccount(t, models.RoleCustomer)
	token := loginToken(t, app, u)
	wantReply(t, app, "ubah nama", "PATCH", "/api/me", token, `{"name":"Nama Baru"}`, 200, "", `"name":"Nama Baru"`)
	if row := userRow(t, u.ID); row.Name != "Nama Baru" || row.Status != models.StatusActive || row.TokenVersion != 1 {
		t.Errorf("baris user: %+v, want Nama Baru ACTIVE versi 1", row)
	}
	wantReply(t, app, "token tetap berlaku", "GET", "/api/me", token, "", 200, "")

	// Suspend oleh Admin terjadi saat permintaan ubah profil sedang diproses.
	fired := afterUserRead(t, "UPDATE users SET status = 'SUSPENDED', token_version = token_version + 1 WHERE id = ?", u.ID)
	wantReply(t, app, "ubah nama saat disuspend", "PATCH", "/api/me", token, `{"name":"Nama Kedua"}`, 200, "")
	if row := userRow(t, u.ID); !*fired || row.Name != "Nama Kedua" || row.Status != models.StatusSuspended || row.TokenVersion != 2 {
		t.Errorf("baris user: %+v fired=%v, want Nama Kedua SUSPENDED versi 2", row, *fired)
	}
}

// Pengguna logout saat Admin memoderasi akunnya: token_version yang baru naik tidak boleh kembali.
func TestModerationKeepsTokenVersionDB(t *testing.T) {
	const bump = "UPDATE users SET token_version = token_version + 1 WHERE id = ?"
	for _, c := range []struct {
		name, body, status string
		raised             int // kenaikan dari moderasi sendiri
	}{
		{"approve", `{"action":"approve","note":"Tes"}`, models.StatusActive, 0},
		{"reject", `{"action":"reject","note":"Tes"}`, models.StatusPending, 0},
		{"suspend", `{"action":"suspend","note":"Tes"}`, models.StatusSuspended, 1},
		{"verifikasi UMKM", `{"status":"APPROVED","note":"Tes"}`, models.StatusActive, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			routeDB(t)
			app := routeApp(t)
			u := seedAccount(t, models.RoleUmkm)
			admin := loginToken(t, app, seedAccount(t, models.RoleAdmin))
			path := fmt.Sprintf("/api/admin/users/%d/suspend", u.ID)
			if c.name == "verifikasi UMKM" {
				profile := models.UMKMProfile{UserID: u.ID, NamaBisnis: "Warung", JenisBisnis: "restoran", AlamatOperasional: "Jl. Tes",
					KontakTelepon: "0800", EstimasiVolumeSampah: "1 kg", JamOperasional: "08-20", VerificationStatus: "PENDING"}
				if err := services.DB.Create(&profile).Error; err != nil {
					t.Fatal(err)
				}
				services.DB.Exec("UPDATE users SET status = 'PENDING' WHERE id = ?", u.ID)
				path = fmt.Sprintf("/api/admin/umkm/%d/verification", profile.ID)
			}
			fired := afterUserRead(t, bump, u.ID)
			wantReply(t, app, c.name, "PATCH", path, admin, c.body, 200, "")
			want := 1 + c.raised
			if *fired {
				want++
			}
			if row := userRow(t, u.ID); row.Status != c.status || row.TokenVersion != want || row.Name != u.Name {
				t.Errorf("baris user: %+v fired=%v, want %s versi %d", row, *fired, c.status, want)
			}
			waitAudit(t, 1)
		})
	}
}

// Kolom versi tidak ikut terkirim ke klien mana pun.
func TestTokenVersionNotInJSON(t *testing.T) {
	b, err := json.Marshal(models.User{})
	if err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc([]string{"token_version", "TokenVersion"}, func(key string) bool { return strings.Contains(string(b), key) }) {
		t.Errorf("token_version ada di JSON: %s", b)
	}
}
