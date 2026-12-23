package handlers

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/saveplate/backend/database"
	"github.com/saveplate/backend/models"
	"github.com/saveplate/backend/services"
)

// UMKM lama (profil tanpa lokasi) melengkapi lokasi lewat PATCH /api/me -> produknya is_active di AC-MFR.
func TestUpdateProfileUMKMLocationActivatesACMFR(t *testing.T) {
	requireTestDB(t)
	db := database.DB
	now := time.Now().UTC().Truncate(time.Second)

	u := models.User{Name: "UMKM Lokasi", Email: fmt.Sprintf("umkm_loc_%d@test.com", now.UnixNano()), Role: models.RoleUmkm, Status: models.StatusActive}
	u.SetPassword("password123")
	if err := db.Create(&u).Error; err != nil {
		t.Fatal(err)
	}
	cleanupUser(t, u.ID)
	prof := models.UMKMProfile{UserID: u.ID, NamaBisnis: "Warung Lokasi", JenisBisnis: "restoran", AlamatOperasional: "Jl. Tes",
		KontakTelepon: "0800", EstimasiVolumeSampah: "1 kg", JamOperasional: "08-20", VerificationStatus: models.VerificationApproved}
	if err := db.Create(&prof).Error; err != nil {
		t.Fatal(err)
	}
	cleanupUMKMProfile(t, prof.ID)
	exp := now.Add(6 * time.Hour)
	prod := models.Product{UmkmID: u.ID, Name: "Roti Lokasi", Category: "Bakery", Status: models.ProductStatusAktif,
		Stock: 3, ExpiresAt: &exp, RescuePrice: 10000, MinPrice: 5000, Tags: []string{}}
	if err := db.Create(&prod).Error; err != nil {
		t.Fatal(err)
	}
	cleanupSQL(t, "DELETE FROM products WHERE id = ?", prod.ID)

	isActive := func() (int, int) {
		t.Helper()
		in, err := services.BuildACMFRInput(db, services.ACMFRQuery{City: "Bandung"}, now)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range in.Products {
			if p.ProductID == fmt.Sprintf("%010d", prod.ID) {
				return p.IsActive, in.Meta.BlockedNoSellerLocation
			}
		}
		t.Fatalf("produk %d tidak ada di input AC-MFR", prod.ID)
		return 0, 0
	}
	if active, blocked := isActive(); active != 0 || blocked < 1 {
		t.Fatalf("sebelum lokasi: is_active=%d blocked=%d, want 0 dan >=1", active, blocked)
	}

	app := fiber.New()
	app.Use(func(c *fiber.Ctx) error {
		c.Locals("user", &JWTClaims{UserID: u.ID, Email: u.Email, Role: u.Role})
		return c.Next()
	})
	app.Patch("/api/me", UpdateProfileHandler)
	patch := func(body string) int {
		t.Helper()
		req := httptest.NewRequest(http.MethodPatch, "/api/me", bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req, -1)
		if err != nil {
			t.Fatal(err)
		}
		return resp.StatusCode
	}

	for _, body := range []string{
		`{"latitude":-6.9,"longitude":107.6}`,                  // kota wajib bila lat/lng diisi
		`{"city":"Bandung","latitude":-6.9}`,                   // lat tanpa lng
		`{"city":"Bandung","latitude":91,"longitude":107.6}`,   // lat > 90
		`{"city":"Bandung","latitude":-6.9,"longitude":-181}`,  // lng < -180
		`{"city":"Jakarta","latitude":-6.9,"longitude":107.6}`, // kota di luar layanan
		`{"city":"Bandung"}`,                                   // kota tanpa titik
	} {
		if code := patch(body); code != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", body, code)
		}
	}
	var got models.UMKMProfile
	db.First(&got, prof.ID)
	if got.City != "" || got.Latitude != nil || got.Longitude != nil {
		t.Fatalf("request ditolak tidak boleh menulis: %+v", got)
	}

	if code := patch(`{"city":" kota bandung ","latitude":-6.9,"longitude":107.6}`); code != http.StatusOK {
		t.Fatalf("simpan lokasi: status %d", code)
	}
	db.First(&got, prof.ID)
	if got.City != "Bandung" || got.Latitude == nil || *got.Latitude != -6.9 || got.Longitude == nil || *got.Longitude != 107.6 {
		t.Fatalf("tersimpan: city=%q lat=%v lon=%v", got.City, got.Latitude, got.Longitude)
	}
	if active, _ := isActive(); active != 1 {
		t.Fatalf("setelah lokasi: is_active=%d, want 1", active)
	}
}
