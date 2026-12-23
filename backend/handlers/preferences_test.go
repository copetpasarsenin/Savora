package handlers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/saveplate/backend/database"
	"github.com/saveplate/backend/models"
	"github.com/saveplate/backend/services"
)

type prefsResp struct {
	Success bool `json:"success"`
	Data    struct {
		FoodInterests []string `json:"food_interests"`
		Answered      bool     `json:"answered"`
	} `json:"data"`
	Error *ErrorInfo `json:"error"`
}

func prefsApp(userID uint) *fiber.App {
	app := fiber.New()
	app.Use(func(c *fiber.Ctx) error {
		c.Locals("user", &JWTClaims{UserID: userID, Role: models.RoleCustomer})
		return c.Next()
	})
	app.Get("/api/me/preferences", GetFoodPreferencesHandler)
	app.Put("/api/me/preferences", UpdateFoodPreferencesHandler)
	return app
}

func prefsCall(t *testing.T, app *fiber.App, method, body string) (int, prefsResp) {
	t.Helper()
	req := httptest.NewRequest(method, "/api/me/preferences", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatal(err)
	}
	var out prefsResp
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, out
}

func newPrefsCustomer(t *testing.T, withProfile bool) models.User {
	t.Helper()
	u := models.User{Name: "Pembeli Onboarding", Email: fmt.Sprintf("onb_%d@test.com", time.Now().UnixNano()),
		Role: models.RoleCustomer, Status: models.StatusActive}
	u.SetPassword("password123")
	if err := database.DB.Create(&u).Error; err != nil {
		t.Fatal(err)
	}
	cleanupUser(t, u.ID)
	cleanupSQL(t, "DELETE FROM customer_profiles WHERE user_id = ?", u.ID) // didaftarkan belakangan -> jalan lebih dulu
	if withProfile {
		if err := database.DB.Create(&models.CustomerProfile{UserID: u.ID, City: "Bandung"}).Error; err != nil {
			t.Fatal(err)
		}
	}
	return u
}

func TestFoodPreferencesEndpoints(t *testing.T) {
	requireTestDB(t)
	u := newPrefsCustomer(t, true)
	app := prefsApp(u.ID)

	// Belum menjawab: null, answered=false.
	if code, r := prefsCall(t, app, http.MethodGet, ""); code != 200 || r.Data.Answered || r.Data.FoodInterests != nil {
		t.Fatalf("GET awal: %d %+v", code, r)
	}

	// Validasi: field wajib array, nilai harus atribut x_i. Tidak ada yang tersimpan.
	for _, body := range []string{`{}`, `{"food_interests":null}`, `{"food_interests":"Halal"}`, `{"food_interests":["Sushi"]}`, `not json`} {
		if code, r := prefsCall(t, app, http.MethodPut, body); code != 400 || r.Error == nil || r.Error.Code != "VALIDATION_ERROR" {
			t.Errorf("PUT %s: %d %+v", body, code, r)
		}
	}
	if _, r := prefsCall(t, app, http.MethodGet, ""); r.Data.Answered {
		t.Fatalf("input tidak valid tidak boleh tersimpan: %+v", r)
	}

	// Simpan: dinormalkan (kanonik, tanpa duplikat, urutan x_i).
	code, r := prefsCall(t, app, http.MethodPut, `{"food_interests":["pedas","Bakery & Pastry","PEDAS"]}`)
	want := []string{"Bakery & Pastry", "Pedas"}
	if code != 200 || !r.Data.Answered || !slices.Equal(r.Data.FoodInterests, want) {
		t.Fatalf("PUT: %d %+v", code, r)
	}
	if _, r := prefsCall(t, app, http.MethodGet, ""); !r.Data.Answered || !slices.Equal(r.Data.FoodInterests, want) {
		t.Fatalf("GET sesudah PUT: %+v", r)
	}
	var cp models.CustomerProfile
	database.DB.Where("user_id = ?", u.ID).First(&cp)
	if cp.City != "Bandung" { // PUT preferensi tidak menimpa kolom profil lain
		t.Errorf("city berubah: %q", cp.City)
	}

	// Adapter membaca pilihan dari DB -> p_u^init biner di ruang x_i.
	cid := u.ID
	in, err := services.BuildACMFRInput(database.DB, services.ACMFRQuery{City: "Bandung", CustomerID: &cid}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if wantVec := []float64{0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0}; !slices.Equal(in.Ctx.PInitU, wantVec) {
		t.Errorf("PInitU = %v want %v", in.Ctx.PInitU, wantVec)
	}

	// Lewati / ubah lagi: [] tersimpan sebagai sudah menjawab, adapter tanpa p_init.
	if code, r := prefsCall(t, app, http.MethodPut, `{"food_interests":[]}`); code != 200 || !r.Data.Answered || r.Data.FoodInterests == nil || len(r.Data.FoodInterests) != 0 {
		t.Fatalf("PUT []: %d %+v", code, r)
	}
	if in, _ = services.BuildACMFRInput(database.DB, services.ACMFRQuery{City: "Bandung", CustomerID: &cid}, time.Now()); in.Ctx.PInitU != nil {
		t.Errorf("sesudah dilewati PInitU harus nil: %v", in.Ctx.PInitU)
	}
}

// Akun lama tanpa baris customer_profiles: PUT membuat barisnya.
func TestFoodPreferencesCreatesMissingProfile(t *testing.T) {
	requireTestDB(t)
	u := newPrefsCustomer(t, false)
	app := prefsApp(u.ID)
	if code, r := prefsCall(t, app, http.MethodGet, ""); code != 200 || r.Data.Answered {
		t.Fatalf("GET tanpa profil: %d %+v", code, r)
	}
	if code, r := prefsCall(t, app, http.MethodPut, `{"food_interests":["Vegan"]}`); code != 200 || !slices.Equal(r.Data.FoodInterests, []string{"Vegan"}) {
		t.Fatalf("PUT tanpa profil: %d %+v", code, r)
	}
	var n int64
	database.DB.Model(&models.CustomerProfile{}).Where("user_id = ?", u.ID).Count(&n)
	if n != 1 {
		t.Errorf("customer_profiles = %d baris, want 1", n)
	}
}
