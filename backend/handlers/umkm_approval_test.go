package handlers

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"
	"github.com/saveplate/backend/database"
	"github.com/saveplate/backend/models"
	"gorm.io/gorm"
)

// approvalUserSeq membuat email uji tetap unik walau UnixNano kembar (resolusi jam Windows kasar).
var approvalUserSeq atomic.Uint64

func createApprovalUser(t *testing.T, role, status string) models.User {
	t.Helper()
	u := models.User{Name: "Uji Approval", Email: fmt.Sprintf("approval_%d_%d@test.com", time.Now().UnixNano(), approvalUserSeq.Add(1)),
		Password: "x", Role: role, Status: status}
	if err := database.DB.Create(&u).Error; err != nil {
		t.Fatal(err)
	}
	cleanupUser(t, u.ID)
	return u
}

func createApprovalProfile(t *testing.T, userID uint, status, reason string) models.UMKMProfile {
	t.Helper()
	p := models.UMKMProfile{UserID: userID, NamaBisnis: "Warteg Uji", JenisBisnis: "restoran", AlamatOperasional: "Jl. Tes",
		KontakTelepon: "0800", EstimasiVolumeSampah: "1 kg", JamOperasional: "08-20", VerificationStatus: status, RejectionReason: reason}
	if err := database.DB.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	cleanupUMKMProfile(t, p.ID)
	return p
}

// callAs menjalankan satu handler dengan klaim JWT milik u (role di klaim boleh berbeda dari database).
func callAs(t *testing.T, u models.User, method, route, url string, h fiber.Handler, body interface{}) (int, map[string]interface{}, string) {
	t.Helper()
	app := fiber.New()
	app.Use(func(c *fiber.Ctx) error {
		c.Locals("user", &JWTClaims{UserID: u.ID, Email: u.Email, Role: u.Role})
		return c.Next()
	})
	app.Add(method, route, h)
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(method, url, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		Data  map[string]interface{} `json:"data"`
		Error *ErrorInfo             `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	message := ""
	if out.Error != nil {
		message = out.Error.Message
	}
	return resp.StatusCode, out.Data, message
}

func verifyUMKM(t *testing.T, admin models.User, profileID uint, status, note string) int {
	t.Helper()
	code, _, _ := callAs(t, admin, http.MethodPatch, "/umkm/:id/verification", fmt.Sprintf("/umkm/%d/verification", profileID),
		VerifyUMKMHandler, VerifyUMKMRequest{Status: status, Note: note})
	return code
}

// waitAudit menunggu audit log (ditulis asinkron) supaya barisnya sudah ada sebelum cleanup.
func waitAudit(t *testing.T, action string, profileID uint, want int64) {
	t.Helper()
	var n int64
	for i := 0; i < 60; i++ {
		database.DB.Table("audit_logs").Where("action = ? AND target_type = 'UMKM' AND target_id = ?", action, profileID).Count(&n)
		if n >= want {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if n != want {
		t.Errorf("audit log %s: %d, want %d", action, n, want)
	}
}

func reloadApproval(t *testing.T, userID, profileID uint) (models.User, models.UMKMProfile) {
	t.Helper()
	var u models.User
	var p models.UMKMProfile
	if err := database.DB.First(&u, userID).Error; err != nil {
		t.Fatal(err)
	}
	if err := database.DB.First(&p, profileID).Error; err != nil {
		t.Fatal(err)
	}
	return u, p
}

func TestApplyUMKMJenisBisnis(t *testing.T) {
	requireTestDB(t)
	apply := func(jenis string) (int, string, uint) {
		u := createApprovalUser(t, models.RoleCustomer, models.StatusActive)
		cleanupSQL(t, "DELETE FROM umkm_profiles WHERE user_id = ?", u.ID)
		lat, lon := -6.9, 107.6
		code, _, msg := callAs(t, u, http.MethodPost, "/umkm/register", "/umkm/register", ApplyUMKMHandler, ApplyUMKMRequest{
			NamaBisnis: "Warteg Uji", JenisBisnis: jenis, AlamatOperasional: "Jl. Tes", KontakTelepon: "0800",
			EstimasiVolumeSampah: "1 kg", JamOperasional: "08-20", City: "Bandung", Latitude: &lat, Longitude: &lon})
		return code, msg, u.ID
	}

	code, msg, userID := apply("warteg")
	if code != http.StatusCreated {
		t.Fatalf("warteg: status %d (%s), want 201", code, msg)
	}
	var p models.UMKMProfile
	if err := database.DB.Where("user_id = ?", userID).First(&p).Error; err != nil {
		t.Fatal(err)
	}
	if p.JenisBisnis != "warteg" || p.VerificationStatus != models.VerificationPending {
		t.Errorf("tersimpan jenis=%q status=%q", p.JenisBisnis, p.VerificationStatus)
	}

	code, msg, _ = apply("bengkel")
	if code != http.StatusBadRequest {
		t.Errorf("jenis asal: status %d, want 400", code)
	}
	for _, jenis := range models.ValidJenisBisnis {
		if !strings.Contains(msg, jenis) {
			t.Errorf("pesan error tidak menyebut %q: %s", jenis, msg)
		}
	}
}

func TestVerifyUMKMApprovedChangesRole(t *testing.T) {
	requireTestDB(t)
	admin := createApprovalUser(t, models.RoleAdmin, models.StatusActive)
	for _, c := range []struct{ name, profile, status, wantStatus string }{
		{"pending", models.VerificationPending, models.StatusActive, models.StatusActive},
		{"pernah ditolak", models.VerificationRejected, models.StatusActive, models.StatusActive},
		{"suspended tetap suspended", models.VerificationPending, models.StatusSuspended, models.StatusSuspended},
	} {
		t.Run(c.name, func(t *testing.T) {
			u := createApprovalUser(t, models.RoleCustomer, c.status)
			p := createApprovalProfile(t, u.ID, c.profile, "alasan lama")
			if code := verifyUMKM(t, admin, p.ID, "APPROVED", "lengkap"); code != http.StatusOK {
				t.Fatalf("status %d", code)
			}
			waitAudit(t, "VERIFY_UMKM_APPROVED", p.ID, 1)
			gotUser, gotProfile := reloadApproval(t, u.ID, p.ID)
			if gotUser.Role != models.RoleUmkm {
				t.Errorf("role %q, want UMKM", gotUser.Role)
			}
			if gotUser.Status != c.wantStatus {
				t.Errorf("status akun %q, want %q", gotUser.Status, c.wantStatus)
			}
			if gotProfile.VerificationStatus != models.VerificationApproved || gotProfile.VerifiedAt == nil || gotProfile.RejectionReason != "" {
				t.Errorf("profil: status=%q verified_at=%v reason=%q", gotProfile.VerificationStatus, gotProfile.VerifiedAt, gotProfile.RejectionReason)
			}
		})
	}
}

func TestVerifyUMKMRejectedKeepsRole(t *testing.T) {
	requireTestDB(t)
	admin := createApprovalUser(t, models.RoleAdmin, models.StatusActive)
	u := createApprovalUser(t, models.RoleCustomer, models.StatusActive)
	p := createApprovalProfile(t, u.ID, models.VerificationPending, "")
	if code := verifyUMKM(t, admin, p.ID, "REJECTED", "Dokumen buram"); code != http.StatusOK {
		t.Fatalf("status %d", code)
	}
	waitAudit(t, "VERIFY_UMKM_REJECTED", p.ID, 1)
	gotUser, gotProfile := reloadApproval(t, u.ID, p.ID)
	if gotUser.Role != models.RoleCustomer || gotUser.Status != models.StatusActive {
		t.Errorf("akun berubah: role=%q status=%q", gotUser.Role, gotUser.Status)
	}
	if gotProfile.VerificationStatus != models.VerificationRejected || gotProfile.RejectionReason != "Dokumen buram" || gotProfile.VerifiedAt != nil {
		t.Errorf("profil: status=%q reason=%q verified_at=%v", gotProfile.VerificationStatus, gotProfile.RejectionReason, gotProfile.VerifiedAt)
	}
}

// Akun ADMIN tidak boleh kehilangan role-nya karena profil UMKM-nya disetujui.
func TestVerifyUMKMApprovedRefusesOtherRoles(t *testing.T) {
	requireTestDB(t)
	admin := createApprovalUser(t, models.RoleAdmin, models.StatusActive)
	for _, role := range []string{models.RoleAdmin, models.RoleMitraDonasi} {
		u := createApprovalUser(t, role, models.StatusActive)
		p := createApprovalProfile(t, u.ID, models.VerificationPending, "")
		if code := verifyUMKM(t, admin, p.ID, "APPROVED", "lengkap"); code != http.StatusConflict {
			t.Errorf("%s: status %d, want 409", role, code)
		}
		gotUser, gotProfile := reloadApproval(t, u.ID, p.ID)
		if gotUser.Role != role || gotProfile.VerificationStatus != models.VerificationPending {
			t.Errorf("%s: role=%q profil=%q, want tidak berubah", role, gotUser.Role, gotProfile.VerificationStatus)
		}
	}
}

// Perubahan user gagal -> perubahan profil ikut batal dan tidak ada audit log.
func TestVerifyUMKMApprovedIsAtomic(t *testing.T) {
	requireTestDB(t)
	admin := createApprovalUser(t, models.RoleAdmin, models.StatusActive)
	u := createApprovalUser(t, models.RoleCustomer, models.StatusActive)
	p := createApprovalProfile(t, u.ID, models.VerificationPending, "")

	const hook = "test:fail_users_update"
	if err := database.DB.Callback().Update().Before("gorm:update").Register(hook, func(tx *gorm.DB) {
		if tx.Statement.Schema != nil && tx.Statement.Schema.Table == "users" {
			tx.AddError(errors.New("gagal disengaja"))
		}
	}); err != nil {
		t.Fatal(err)
	}
	code := verifyUMKM(t, admin, p.ID, "APPROVED", "lengkap")
	if err := database.DB.Callback().Update().Remove(hook); err != nil {
		t.Fatal(err)
	}

	if code != http.StatusInternalServerError {
		t.Errorf("status %d, want 500", code)
	}
	gotUser, gotProfile := reloadApproval(t, u.ID, p.ID)
	if gotUser.Role != models.RoleCustomer || gotProfile.VerificationStatus != models.VerificationPending || gotProfile.VerifiedAt != nil {
		t.Errorf("tidak batal: role=%q profil=%q verified_at=%v", gotUser.Role, gotProfile.VerificationStatus, gotProfile.VerifiedAt)
	}
	time.Sleep(200 * time.Millisecond) // audit log ditulis asinkron
	waitAudit(t, "VERIFY_UMKM_APPROVED", p.ID, 0)
}

func TestGetProfileRefreshesTokenOnRoleChange(t *testing.T) {
	requireTestDB(t)
	t.Setenv("JWT_SECRET", "test-secret")
	me := func(u models.User, claimRole string) map[string]interface{} {
		u.Role = claimRole
		code, data, msg := callAs(t, u, http.MethodGet, "/me", "/me", GetProfileHandler, nil)
		if code != http.StatusOK {
			t.Fatalf("/me status %d: %s", code, msg)
		}
		return data
	}

	u := createApprovalUser(t, models.RoleUmkm, models.StatusActive)
	createApprovalProfile(t, u.ID, models.VerificationApproved, "")

	data := me(u, models.RoleCustomer)
	raw, _ := data["token"].(string)
	claims := &JWTClaims{}
	if _, err := jwt.ParseWithClaims(raw, claims, func(*jwt.Token) (interface{}, error) { return []byte("test-secret"), nil }); err != nil {
		t.Fatalf("token baru tidak sah: %v", err)
	}
	if claims.Role != models.RoleUmkm || claims.UserID != u.ID {
		t.Errorf("klaim token baru: %+v", claims)
	}
	if data["verification_status"] != models.VerificationApproved {
		t.Errorf("verification_status %v, want APPROVED", data["verification_status"])
	}

	if _, ada := me(u, models.RoleUmkm)["token"]; ada {
		t.Error("role sama: tidak boleh ada token baru")
	}

	s := createApprovalUser(t, models.RoleUmkm, models.StatusSuspended)
	createApprovalProfile(t, s.ID, models.VerificationApproved, "")
	if _, ada := me(s, models.RoleCustomer)["token"]; ada {
		t.Error("akun SUSPENDED tidak boleh diberi token baru")
	}
}

func TestGetProfileSendsApplicationToCustomer(t *testing.T) {
	requireTestDB(t)
	get := func(u models.User) interface{} {
		code, data, _ := callAs(t, u, http.MethodGet, "/me", "/me", GetProfileHandler, nil)
		if code != http.StatusOK {
			t.Fatalf("status %d", code)
		}
		return data["umkm_profile"]
	}
	u := createApprovalUser(t, models.RoleCustomer, models.StatusActive)
	if got := get(u); got != nil {
		t.Errorf("belum mendaftar: umkm_profile=%v, want null", got)
	}
	createApprovalProfile(t, u.ID, models.VerificationRejected, "Dokumen buram")
	got, _ := get(u).(map[string]interface{})
	if got["verification_status"] != models.VerificationRejected || got["rejection_reason"] != "Dokumen buram" {
		t.Errorf("umkm_profile: %v", got)
	}
}

// Migrasi dijalankan dalam transaksi yang dibatalkan, jadi tidak meninggalkan perubahan di DB tes.
func TestUMKMRoleBackfillMigration(t *testing.T) {
	requireTestDB(t)
	raw, err := os.ReadFile("../migrations/umkm_role_backfill.sql")
	if err != nil {
		t.Fatal(err)
	}
	sql := strings.NewReplacer("BEGIN;", "", "COMMIT;", "").Replace(string(raw))

	want := map[uint]string{}
	add := func(role, status, verification, wantRole string) {
		u := createApprovalUser(t, role, status)
		createApprovalProfile(t, u.ID, verification, "")
		want[u.ID] = wantRole + "/" + status
	}
	add(models.RoleCustomer, models.StatusActive, models.VerificationApproved, models.RoleUmkm)
	add(models.RoleCustomer, models.StatusSuspended, models.VerificationApproved, models.RoleUmkm)
	add(models.RoleCustomer, models.StatusActive, models.VerificationPending, models.RoleCustomer)
	add(models.RoleCustomer, models.StatusActive, models.VerificationRejected, models.RoleCustomer)
	add(models.RoleAdmin, models.StatusActive, models.VerificationApproved, models.RoleAdmin)
	add(models.RoleMitraDonasi, models.StatusActive, models.VerificationApproved, models.RoleMitraDonasi)

	tx := database.DB.Begin()
	defer tx.Rollback()
	for run := 1; run <= 2; run++ {
		if err := tx.Exec(sql).Error; err != nil {
			t.Fatalf("jalan ke-%d: %v", run, err)
		}
		for id, w := range want {
			var u models.User
			if err := tx.First(&u, id).Error; err != nil {
				t.Fatal(err)
			}
			if got := u.Role + "/" + u.Status; got != w {
				t.Errorf("jalan ke-%d, user %d: %s, want %s", run, id, got, w)
			}
		}
	}
}
