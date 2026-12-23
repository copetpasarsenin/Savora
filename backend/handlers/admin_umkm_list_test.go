package handlers

import (
	"net/url"
	"testing"
	"time"

	"github.com/saveplate/backend/models"
)

// Status verifikasi profil dan status akun disaring terpisah; "status" tetap berarti status verifikasi.
func TestAdminUMKMListFilters(t *testing.T) {
	requireTestDB(t)
	admin := createApprovalUser(t, models.RoleAdmin, models.StatusActive)
	ids := map[string]uint{}
	for _, p := range []struct{ name, role, account, verification string }{
		{"aktif", models.RoleUmkm, models.StatusActive, models.VerificationApproved},
		{"nonaktif", models.RoleUmkm, models.StatusSuspended, models.VerificationApproved},
		{"menunggu", models.RoleCustomer, models.StatusActive, models.VerificationPending},
		{"akun pending", models.RoleUmkm, models.StatusPending, models.VerificationApproved},
		{"ditolak", models.RoleCustomer, models.StatusSuspended, models.VerificationRejected},
	} {
		u := createApprovalUser(t, p.role, p.account)
		createApprovalProfile(t, u.ID, p.verification, "")
		ids[p.name] = u.ID
	}

	for _, c := range []struct {
		name  string
		query url.Values
		want  []string
	}{
		{"tanpa filter", url.Values{}, []string{"aktif", "nonaktif", "menunggu", "akun pending", "ditolak"}},
		{"akun aktif", url.Values{"account_status": {models.StatusActive}}, []string{"aktif", "menunggu"}},
		{"akun nonaktif", url.Values{"account_status": {models.StatusSuspended}}, []string{"nonaktif", "ditolak"}},
		{"akun pending", url.Values{"account_status": {models.StatusPending}}, []string{"akun pending"}},
		{"verifikasi pending", url.Values{"verification_status": {models.VerificationPending}}, []string{"menunggu"}},
		{"verifikasi ditolak", url.Values{"verification_status": {models.VerificationRejected}}, []string{"ditolak"}},
		{"nama lama status", url.Values{"status": {models.VerificationPending}}, []string{"menunggu"}},
		{"verification_status didahulukan", url.Values{"status": {models.VerificationPending}, "verification_status": {models.VerificationRejected}}, []string{"ditolak"}},
		{"kedua filter", url.Values{"account_status": {models.StatusSuspended}, "verification_status": {models.VerificationApproved}}, []string{"nonaktif"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			rows := adminRows(t, adminGet(t, admin, GetUMKMListHandler, c.query), "umkm_list", "user_id")
			want := map[string]bool{}
			for _, name := range c.want {
				want[name] = true
			}
			for name, id := range ids {
				if _, got := rows[float64(id)]; got != want[name] {
					t.Errorf("%s: tampil %v, want %v", name, got, want[name])
				}
			}
		})
	}
}

func TestAdminUMKMListCounts(t *testing.T) {
	requireTestDB(t)
	admin := createApprovalUser(t, models.RoleAdmin, models.StatusActive)
	buyer := createApprovalUser(t, models.RoleCustomer, models.StatusActive)
	seller, _ := createNamedUMKM(t)
	other, _ := createNamedUMKM(t)
	empty, _ := createNamedUMKM(t)

	// Dua produk dengan beberapa pesanan: join biasa akan menggandakan kedua angka.
	first := createNotifProduct(t, seller.ID)
	second := createProductWith(t, seller.ID, map[string]interface{}{"status": models.ProductStatusHabis})
	createProductWith(t, seller.ID, map[string]interface{}{"status": models.ProductStatusSuspended})
	otherProduct := createNotifProduct(t, other.ID)
	now := time.Now()
	for _, o := range []struct {
		product uint
		status  string
	}{
		{first.ID, models.OrderCompleted},
		{first.ID, models.OrderCompleted},
		{second.ID, models.OrderCompleted},
		{second.ID, models.OrderCancelled},
		{first.ID, models.OrderPaid},
		{otherProduct.ID, models.OrderCompleted},
	} {
		createAdminOrder(t, o.product, buyer.ID, o.status, models.PaymentPaid, now)
	}

	rows := adminRows(t, adminGet(t, admin, GetUMKMListHandler, url.Values{}), "umkm_list", "user_id")
	for _, c := range []struct {
		name                     string
		id                       uint
		total, active, completed float64
	}{
		{"penjual", seller.ID, 3, 1, 3},
		{"UMKM lain", other.ID, 1, 1, 1},
		{"tanpa produk", empty.ID, 0, 0, 0},
	} {
		row := rows[float64(c.id)]
		if row["total_products"] != c.total || row["active_products"] != c.active || row["orders_completed"] != c.completed {
			t.Errorf("%s: produk %v, aktif %v, selesai %v, want %v %v %v", c.name,
				row["total_products"], row["active_products"], row["orders_completed"], c.total, c.active, c.completed)
		}
	}
}
