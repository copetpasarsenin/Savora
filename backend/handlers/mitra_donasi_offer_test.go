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
)

// Accept/reject lewat DB.Save(&offer) menulis SEMUA kolom model (title, weight_kg, ...).
// Tes ini memakai skema hasil migrasi, dan fixture offer lewat SQL mentah karena model
// belum memuat kolom NOT NULL lama (donor_type, food_name, contact_phone).

func seedDonationOffer(t *testing.T, donorID uint) uint {
	t.Helper()
	var id uint
	err := database.DB.Raw(`
		INSERT INTO donation_offers (donor_id, donor_type, category, food_name, quantity, pickup_address,
			contact_phone, available_from, available_until, status, food_type)
		VALUES (?, 'UMKM', 'donasi', 'Nasi kotak', 10, 'Jl. Tes 1', '081200000000', ?, ?, 'PENDING', 'leftover')
		RETURNING id`, donorID, time.Now().Add(-time.Hour), time.Now().Add(24*time.Hour)).Scan(&id).Error
	if err != nil {
		t.Fatalf("fixture donation_offers gagal: %v", err)
	}
	cleanupSQL(t, "DELETE FROM donation_offers WHERE id = ?", id)
	return id
}

func donationTestApp(t *testing.T) (app *fiber.App, offerID uint) {
	t.Helper()
	setupTestDB(t)
	sfx := time.Now().Format("150405.000000")

	mk := func(name, role, status string) models.User {
		u := models.User{Name: name, Email: fmt.Sprintf("%s_%s@test.com", name, sfx), Role: role, Status: status}
		u.SetPassword("password123")
		if err := database.DB.Create(&u).Error; err != nil {
			t.Fatalf("buat user %s: %v", name, err)
		}
		cleanupUser(t, u.ID)
		return u
	}
	donor := mk("donor_off", models.RoleUmkm, models.StatusActive)
	mitra := mk("mitra_off", models.RoleMitraDonasi, models.StatusActive)

	profile := models.MitraDonasiProfile{
		UserID: mitra.ID, OrgName: "Yayasan Tes", Phone: "081", Address: "x",
		Category: "donasi", VerificationStatus: models.VerificationApproved,
	}
	if err := database.DB.Create(&profile).Error; err != nil {
		t.Fatalf("buat profil mitra: %v", err)
	}
	cleanupMitraProfile(t, profile.ID)

	offerID = seedDonationOffer(t, donor.ID)

	app = fiber.New()
	app.Use(func(c *fiber.Ctx) error {
		c.Locals("user", &JWTClaims{UserID: mitra.ID, Email: mitra.Email, Role: mitra.Role})
		return c.Next()
	})
	app.Post("/api/mitra-donasi/penawaran/:id/accept", AcceptDonationOfferHandler)
	app.Post("/api/mitra-donasi/penawaran/:id/reject", RejectDonationOfferHandler)
	app.Get("/api/mitra-donasi/penawaran", GetMitraDonationOffersHandler)
	return app, offerID
}

func donationPost(t *testing.T, app *fiber.App, path, body string) int {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	return resp.StatusCode
}

func TestDonationOffer_Accept(t *testing.T) {
	app, id := donationTestApp(t)
	if code := donationPost(t, app, fmt.Sprintf("/api/mitra-donasi/penawaran/%d/accept", id), `{"notes":"siap diambil"}`); code != http.StatusOK {
		t.Fatalf("accept: status %d, want 200", code)
	}
	var status, notes string
	row := database.DB.Raw("SELECT status, notes FROM donation_offers WHERE id = ?", id).Row()
	if err := row.Scan(&status, &notes); err != nil {
		t.Fatalf("baca offer: %v", err)
	}
	if status != "ACCEPTED" || notes != "siap diambil" {
		t.Errorf("status=%q notes=%q, want ACCEPTED/siap diambil", status, notes)
	}
}

func TestDonationOffer_Reject(t *testing.T) {
	app, id := donationTestApp(t)
	if code := donationPost(t, app, fmt.Sprintf("/api/mitra-donasi/penawaran/%d/reject", id), `{"reason":"kapasitas penuh"}`); code != http.StatusOK {
		t.Fatalf("reject: status %d, want 200", code)
	}
	var status, reason string
	row := database.DB.Raw("SELECT status, rejection_reason FROM donation_offers WHERE id = ?", id).Row()
	if err := row.Scan(&status, &reason); err != nil {
		t.Fatalf("baca offer: %v", err)
	}
	if status != "REJECTED" || reason != "kapasitas penuh" {
		t.Errorf("status=%q reason=%q, want REJECTED/kapasitas penuh", status, reason)
	}
}
