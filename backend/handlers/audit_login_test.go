package handlers

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/saveplate/backend/database"
	"github.com/saveplate/backend/models"
)

// Temuan F-09: login dan registrasi, diuji lewat HTTP di tabel audit_logs asli (dengan foreign key actor_id).

// newAuditRows mengembalikan fungsi yang mengambil baris audit log baru sejak pemanggilan terakhir.
// Setiap baris juga digabung menjadi satu teks berisi semua kolom, untuk mencari data rahasia.
type loginAuditRow struct {
	ID                                        uint
	ActorID, TargetID                         *uint
	Action, TargetType, Result, IP, Note, Raw string
	CreatedAt                                 time.Time
}

func newAuditRows(t *testing.T) func() []loginAuditRow {
	t.Helper()
	var last uint
	database.DB.Raw("SELECT coalesce(max(id), 0) FROM audit_logs").Scan(&last)
	first := last
	t.Cleanup(func() { database.DB.Exec("DELETE FROM audit_logs WHERE id > ? AND actor_id IS NULL", first) })
	return func() (rows []loginAuditRow) {
		t.Helper()
		if err := database.DB.Raw(`SELECT id, actor_id, target_id, action, target_type, coalesce(result, '') AS result, coalesce(ip, '') AS ip,
			coalesce(note, '') AS note, created_at, a::text AS raw FROM audit_logs a WHERE id > ? ORDER BY id`, last).Scan(&rows).Error; err != nil {
			t.Fatal(err)
		}
		if len(rows) > 0 {
			last = rows[len(rows)-1].ID
		}
		return rows
	}
}

// oneRow memeriksa satu-satunya baris baru. userID 0 = akun tidak diketahui, jadi actor dan target kosong.
func oneRow(t *testing.T, label string, rows []loginAuditRow, start time.Time, userID uint, action, result, note string) {
	t.Helper()
	if len(rows) != 1 {
		t.Errorf("%s: %d baris audit log %+v, want 1", label, len(rows), rows)
		return
	}
	r := rows[0]
	for name, id := range map[string]*uint{"actor": r.ActorID, "target": r.TargetID} {
		if (userID == 0) != (id == nil) || (id != nil && *id != userID) {
			t.Errorf("%s: %s salah di %s, want akun %d", label, name, r.Raw, userID)
		}
	}
	if r.Action != action || r.TargetType != "USER" || r.Result != result || r.IP != "0.0.0.0" || r.Note != note {
		t.Errorf("%s: %s, want %s %s note %q", label, r.Raw, action, result, note)
	}
	if r.CreatedAt.Before(start.Add(-time.Second)) || r.CreatedAt.After(time.Now().Add(time.Second)) {
		t.Errorf("%s: waktu %v, want sekitar %v", label, r.CreatedAt, start)
	}
}

func TestAuditLoginDB(t *testing.T) {
	requireTestDB(t)
	freshLoginLimit(t)
	freshAuditLimit(t)
	app := authApp()
	active, suspended := loginUser(t, "audit_aktif", testPassword, models.StatusActive), loginUser(t, "budi_suspend", testPassword, models.StatusSuspended)
	unknown := uniqueEmail("citra_tidak_ada")
	rows := newAuditRows(t)
	check := func(label string, u models.User, email, password string, status int, result, note string) {
		t.Helper()
		start := time.Now()
		got := login(t, app, email, password)
		if got.status != status {
			t.Errorf("%s: status=%d body=%s, want %d", label, got.status, got.body, status)
		}
		found := rows()
		oneRow(t, label, found, start, u.ID, "LOGIN", result, note)
		for _, r := range found {
			for _, secret := range []string{testPassword, "salah-rahasia", email, strings.Split(email, "@")[0], "eyJ", "$2a$"} {
				if strings.Contains(r.Raw, secret) {
					t.Errorf("%s: audit log memuat %q: %s", label, secret, r.Raw)
				}
			}
		}
	}
	check("login benar", active, active.Email, testPassword, 200, "SUCCESS", "")
	check("email tidak terdaftar", models.User{}, unknown, "salah-rahasia", 401, "FAILED", "email tidak terdaftar, email c***@test.com")
	check("akun disuspend", suspended, suspended.Email, testPassword, 403, "DENIED", "akun disuspend, email b***@test.com")
	for i := range 5 {
		check(fmt.Sprintf("password salah ke-%d", i+1), active, active.Email, "salah-rahasia", 401, "FAILED", "password salah, email a***@test.com")
	}
	check("batas percobaan", active, active.Email, testPassword, 429, "DENIED", "batas percobaan tercapai, email a***@test.com")
	for range 4 {
		login(t, app, unknown, "salah-rahasia")
	}
	rows()
	check("batas percobaan, akun tidak ada", models.User{}, unknown, "salah-rahasia", 429, "DENIED", "batas percobaan tercapai, email c***@test.com")
	login(t, app, "", "")
	if got := rows(); len(got) != 0 {
		t.Errorf("isian kosong: %+v, want tidak dicatat", got)
	}
}

// Orang kadang mengetik password di kolom email: nilainya tidak boleh ikut tercatat, sebagian pun.
func TestAuditLoginPasswordInEmailFieldDB(t *testing.T) {
	requireTestDB(t)
	freshLoginLimit(t)
	freshAuditLimit(t)
	app := authApp()
	rows := newAuditRows(t)
	for _, typed := range []string{"RahasiaSekali123", "P@ssw0rd", "ra@hasia@sekali.com", "rahasia sekali@contoh.com", "rahasia@sekali.c0m", "@rahasia.com", "rahasia@", "Nama <rahasia@sekali.com>", "rahasia\nsekali@contoh.com"} {
		start := time.Now()
		login(t, app, typed, "salah-rahasia")
		found := rows()
		oneRow(t, typed, found, start, 0, "LOGIN", "FAILED", "email tidak terdaftar, format email tidak valid")
		for _, r := range found {
			for _, part := range strings.FieldsFunc(typed, func(c rune) bool { return strings.ContainsRune("@ .<>\n", c) }) {
				if len(part) > 3 && strings.Contains(r.Raw, part) {
					t.Errorf("%q: audit log memuat %q: %s", typed, part, r.Raw)
				}
			}
		}
	}
}

func TestAuditRegisterDB(t *testing.T) {
	requireTestDB(t)
	freshAuditLimit(t)
	app := authApp()
	rows := newAuditRows(t)
	email := uniqueEmail("dewi_daftar")
	body := map[string]string{"name": strings.Repeat("n", 300), "email": email, "password": testPassword} // nama melebihi kolom: gagal disimpan
	start := time.Now()
	wantStatus(t, "gagal disimpan", postAuth(t, app, "/register", body), 500, "INTERNAL_ERROR")
	oneRow(t, "gagal disimpan", rows(), start, 0, "REGISTER", "FAILED", "akun gagal disimpan, email d***@test.com")

	body["name"] = "Dewi"
	start = time.Now()
	wantStatus(t, "registrasi", postAuth(t, app, "/register", body), 201, "")
	var u models.User
	if err := database.DB.Where("email = ?", email).First(&u).Error; err != nil {
		t.Fatal(err)
	}
	cleanupUser(t, u.ID)
	cleanupSQL(t, "DELETE FROM customer_profiles WHERE user_id = ?", u.ID)
	found := rows()
	oneRow(t, "registrasi", found, start, u.ID, "REGISTER", "SUCCESS", "")
	for _, r := range found {
		if strings.Contains(r.Raw, testPassword) || strings.Contains(r.Raw, email) || strings.Contains(r.Raw, "$2a$") {
			t.Errorf("audit log memuat data rahasia: %s", r.Raw)
		}
	}
	wantStatus(t, "email sudah ada", postAuth(t, app, "/register", body), 409, "EMAIL_EXISTS")
	if got := rows(); len(got) != 0 {
		t.Errorf("email sudah ada: %+v, want tidak dicatat", got)
	}
}
