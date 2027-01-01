package handlers

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/saveplate/backend/database"
	"github.com/saveplate/backend/models"
)

// Temuan F-06, diuji lewat HTTP. app.Test selalu memakai satu IP, jadi setiap tes memanggil freshLoginLimit.

const testPassword = "password-tes"

type authReply struct {
	status           int
	body, retryAfter string
	code, message    string
}

func authApp() *fiber.App {
	app := fiber.New()
	app.Post("/login", LoginHandler)
	app.Post("/register", RegisterHandler)
	return app
}

func postAuth(t *testing.T, app *fiber.App, path string, body map[string]string, forwardedFor ...string) authReply {
	t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest("POST", path, strings.NewReader(string(raw)))
	req.Header.Set("Content-Type", "application/json")
	for _, ip := range forwardedFor {
		req.Header.Set("X-Forwarded-For", ip)
	}
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Error(err)
		return authReply{}
	}
	b, _ := io.ReadAll(resp.Body)
	var got APIResponse
	json.Unmarshal(b, &got)
	if got.Error == nil {
		got.Error = &ErrorInfo{}
	}
	return authReply{resp.StatusCode, string(b), resp.Header.Get("Retry-After"), got.Error.Code, got.Error.Message}
}

func login(t *testing.T, app *fiber.App, email, password string, forwardedFor ...string) authReply {
	t.Helper()
	return postAuth(t, app, "/login", map[string]string{"email": email, "password": password}, forwardedFor...)
}

func wantStatus(t *testing.T, label string, got authReply, status int, code string) {
	t.Helper()
	if got.status != status || got.code != code {
		t.Errorf("%s: status=%d body=%s, want %d %q", label, got.status, got.body, status, code)
	}
}

func failLogins(t *testing.T, app *fiber.App, email string, n int) {
	t.Helper()
	for i := range n {
		wantStatus(t, fmt.Sprintf("password salah ke-%d", i+1), login(t, app, email, "salah"), 401, "UNAUTHORIZED")
	}
}

func uniqueEmail(name string) string {
	return fmt.Sprintf("%s_%d@test.com", name, time.Now().UnixNano())
}

func loginUser(t *testing.T, name, password, status string) models.User {
	t.Helper()
	u := models.User{Name: name, Email: uniqueEmail(name), Role: models.RoleCustomer, Status: status}
	if err := u.SetPassword(password); err != nil {
		t.Fatal(err)
	}
	if err := database.DB.Create(&u).Error; err != nil {
		t.Fatal(err)
	}
	cleanupUser(t, u.ID)
	return u
}

func TestLoginAccountLimitDB(t *testing.T) {
	requireTestDB(t)
	advance := freshLoginLimit(t)
	app, u := authApp(), loginUser(t, "f06_akun", testPassword, models.StatusActive)

	failLogins(t, app, u.Email, 5)
	for label, password := range map[string]string{"password salah": "salah", "password benar": testPassword} {
		got := login(t, app, u.Email, password)
		wantStatus(t, "percobaan keenam, "+label, got, 429, "TOO_MANY_ATTEMPTS")
		if got.retryAfter != "900" || got.message != "Terlalu banyak percobaan login. Coba lagi dalam 15 menit" {
			t.Errorf("Retry-After=%q pesan=%q", got.retryAfter, got.message)
		}
	}
	advance(15*time.Minute - time.Second)
	got := login(t, app, u.Email, testPassword)
	wantStatus(t, "sedetik sebelum waktunya", got, 429, "TOO_MANY_ATTEMPTS")
	if got.retryAfter != "1" || !strings.HasSuffix(got.message, "dalam 1 menit") {
		t.Errorf("Retry-After=%q pesan=%q", got.retryAfter, got.message)
	}
	advance(time.Second)
	wantStatus(t, "setelah waktunya lewat", login(t, app, u.Email, testPassword), 200, "")
}

func TestLoginLimitEmailVariantsDB(t *testing.T) {
	requireTestDB(t)
	freshLoginLimit(t)
	app, u := authApp(), loginUser(t, "f06_varian", testPassword, models.StatusActive)
	variants := []string{u.Email, strings.ToUpper(u.Email), " " + u.Email, u.Email + "  ", "\t" + strings.Title(u.Email) + "\n"}
	for _, email := range variants {
		wantStatus(t, fmt.Sprintf("%q", email), login(t, app, email, "salah"), 401, "UNAUTHORIZED")
	}
	for _, email := range variants {
		wantStatus(t, fmt.Sprintf("%q setelah lima kali", email), login(t, app, email, testPassword), 429, "TOO_MANY_ATTEMPTS")
	}
}

func TestLoginLimitUnknownEmailDB(t *testing.T) {
	requireTestDB(t)
	app, u := authApp(), loginUser(t, "f06_terdaftar", testPassword, models.StatusActive)
	replies := func(email string) (out []authReply) {
		freshLoginLimit(t)
		for range 7 {
			out = append(out, login(t, app, email, "salah"))
		}
		return out
	}
	known, unknown := replies(u.Email), replies(uniqueEmail("f06_tidak_ada"))
	for i := range known {
		if known[i] != unknown[i] {
			t.Errorf("percobaan %d berbeda: terdaftar=%+v tidak terdaftar=%+v", i+1, known[i], unknown[i])
		}
	}
	wantStatus(t, "email tidak terdaftar, percobaan keenam", unknown[5], 429, "TOO_MANY_ATTEMPTS")
}

func TestLoginOtherAccountSameIPDB(t *testing.T) {
	requireTestDB(t)
	freshLoginLimit(t)
	app := authApp()
	locked, other := loginUser(t, "f06_terkunci", testPassword, models.StatusActive), loginUser(t, "f06_lain", testPassword, models.StatusActive)
	failLogins(t, app, locked.Email, 5)
	wantStatus(t, "akun terkunci", login(t, app, locked.Email, testPassword), 429, "TOO_MANY_ATTEMPTS")
	wantStatus(t, "akun lain, password salah", login(t, app, other.Email, "salah"), 401, "UNAUTHORIZED")
	wantStatus(t, "akun lain, password benar", login(t, app, other.Email, testPassword), 200, "")
}

// Email berbeda-beda dan X-Forwarded-For yang diganti-ganti tetap dihitung sebagai satu IP.
func TestLoginIPLimitDB(t *testing.T) {
	requireTestDB(t)
	advance := freshLoginLimit(t)
	app, u := authApp(), loginUser(t, "f06_ip", testPassword, models.StatusActive)
	for i := range 20 {
		got := login(t, app, uniqueEmail("f06_acak"), "salah", fmt.Sprintf("203.0.113.%d", i))
		wantStatus(t, fmt.Sprintf("email ke-%d", i+1), got, 401, "UNAUTHORIZED")
	}
	got := login(t, app, uniqueEmail("f06_acak"), "salah", "203.0.113.200")
	wantStatus(t, "email ke-21", got, 429, "TOO_MANY_ATTEMPTS")
	if got.retryAfter != "900" {
		t.Errorf("Retry-After=%q, want 900", got.retryAfter)
	}
	wantStatus(t, "password benar dari IP yang ditolak", login(t, app, u.Email, testPassword, "203.0.113.201"), 429, "TOO_MANY_ATTEMPTS")
	advance(15 * time.Minute)
	wantStatus(t, "setelah waktunya lewat", login(t, app, u.Email, testPassword), 200, "")
}

func TestLoginSuccessCountsDB(t *testing.T) {
	requireTestDB(t)
	freshLoginLimit(t)
	app, u := authApp(), loginUser(t, "f06_berhasil", testPassword, models.StatusActive)
	for range 2 { // empat salah lalu berhasil, dua putaran: hitungan akun kembali ke nol
		failLogins(t, app, u.Email, 4)
		wantStatus(t, "password benar", login(t, app, u.Email, testPassword), 200, "")
	}
	for range 15 { // login berhasil tidak ikut menambah hitungan IP
		wantStatus(t, "password benar", login(t, app, u.Email, testPassword), 200, "")
	}
	for range 12 { // 8 kegagalan di atas tetap dihitung: 8 + 12 = 20
		wantStatus(t, "email lain", login(t, app, uniqueEmail("f06_acak"), "salah"), 401, "UNAUTHORIZED")
	}
	wantStatus(t, "setelah 20 kegagalan dari IP ini", login(t, app, u.Email, testPassword), 429, "TOO_MANY_ATTEMPTS")
}

func TestLoginNotCountedDB(t *testing.T) {
	requireTestDB(t)
	freshLoginLimit(t)
	app := authApp()
	suspended, active := loginUser(t, "f06_suspend", testPassword, models.StatusSuspended), loginUser(t, "f06_lengkap", testPassword, models.StatusActive)
	for range 25 {
		got := login(t, app, suspended.Email, testPassword)
		wantStatus(t, "akun suspend, password benar", got, 403, "ACCOUNT_SUSPENDED")
		wantStatus(t, "tanpa password", login(t, app, active.Email, ""), 400, "VALIDATION_ERROR")
	}
	wantStatus(t, "akun aktif", login(t, app, active.Email, testPassword), 200, "")
	failLogins(t, app, suspended.Email, 5)
	wantStatus(t, "akun suspend setelah lima kali salah", login(t, app, suspended.Email, testPassword), 429, "TOO_MANY_ATTEMPTS")
}

func TestLoginConcurrentDB(t *testing.T) {
	requireTestDB(t)
	freshLoginLimit(t)
	app, u := authApp(), loginUser(t, "f06_bersamaan", testPassword, models.StatusActive)
	statuses := make([]int, 40)
	var wg sync.WaitGroup
	for i := range statuses {
		wg.Go(func() { statuses[i] = login(t, app, u.Email, "salah").status })
	}
	wg.Wait()
	count := map[int]int{}
	for _, s := range statuses {
		count[s]++
	}
	if count[401] != 5 || count[429] != 35 {
		t.Errorf("status=%v, want 5 kali 401 dan 35 kali 429", count)
	}
}

func TestRegisterPasswordLengthDB(t *testing.T) {
	requireTestDB(t)
	app := authApp()
	for _, c := range []struct {
		name, password string
		status         int
		message        string
	}{
		{"7 karakter", "abcdef7", 400, "Password minimal 8 karakter"},
		{"7 karakter, 14 byte", strings.Repeat("é", 7), 400, "Password minimal 8 karakter"},
		{"8 karakter", "abcdefg8", 201, ""},
		{"8 karakter, 16 byte", strings.Repeat("é", 8), 201, ""},
		{"72 byte", strings.Repeat("a", 72), 201, ""},
		{"73 byte", strings.Repeat("a", 73), 400, "Password terlalu panjang, maksimal 72 byte"},
		{"25 karakter, 75 byte", strings.Repeat("€", 25), 400, "Password terlalu panjang, maksimal 72 byte"},
	} {
		t.Run(c.name, func(t *testing.T) {
			email := uniqueEmail("f06_daftar")
			cleanupSQL(t, "DELETE FROM users WHERE email = ?", email)
			cleanupSQL(t, "DELETE FROM audit_logs WHERE actor_id IN (SELECT id FROM users WHERE email = ?)", email)
			cleanupSQL(t, "DELETE FROM customer_profiles WHERE user_id IN (SELECT id FROM users WHERE email = ?)", email)
			code, accounts := "", int64(1)
			if c.status == 400 {
				code, accounts = "VALIDATION_ERROR", 0
			}
			got := postAuth(t, app, "/register", map[string]string{"name": "Tes", "email": email, "password": c.password})
			wantStatus(t, "registrasi", got, c.status, code)
			if got.message != c.message {
				t.Errorf("pesan=%q, want %q", got.message, c.message)
			}
			var n int64
			database.DB.Model(&models.User{}).Where("email = ?", email).Count(&n)
			if n != accounts {
				t.Errorf("akun di database = %d, want %d", n, accounts)
			}
		})
	}
	t.Run("email terdaftar, password pendek", func(t *testing.T) {
		u := loginUser(t, "f06_ada", testPassword, models.StatusActive)
		got := postAuth(t, app, "/register", map[string]string{"name": "Tes", "email": u.Email, "password": "pendek"})
		wantStatus(t, "registrasi", got, 400, "VALIDATION_ERROR")
	})
}

func TestLoginOldShortPasswordDB(t *testing.T) {
	requireTestDB(t)
	freshLoginLimit(t)
	u := loginUser(t, "f06_lama", "abc12", models.StatusActive)
	wantStatus(t, "akun lama, password 5 karakter", login(t, authApp(), u.Email, "abc12"), 200, "")
}
