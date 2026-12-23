package handlers

import (
	"fmt"
	"math"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/saveplate/backend/database"
	"github.com/saveplate/backend/models"
	"github.com/saveplate/backend/services"
)

// createNamedUMKM membuat akun UMKM dengan nama bisnis unik supaya mudah dicari di respons Admin.
func createNamedUMKM(t *testing.T) (models.User, string) {
	t.Helper()
	u := createApprovalUser(t, models.RoleUmkm, models.StatusActive)
	p := createApprovalProfile(t, u.ID, models.VerificationApproved, "")
	name := fmt.Sprintf("Dapur Uji %d", u.ID)
	if err := database.DB.Model(&p).Update("nama_bisnis", name).Error; err != nil {
		t.Fatal(err)
	}
	return u, name
}

func createProductWith(t *testing.T, umkmID uint, changes map[string]interface{}) models.Product {
	t.Helper()
	p := createNotifProduct(t, umkmID)
	if err := database.DB.Model(&p).Updates(changes).Error; err != nil {
		t.Fatal(err)
	}
	return p
}

func createAdminOrder(t *testing.T, productID, customerID uint, status, paymentStatus string, createdAt time.Time) {
	t.Helper()
	o := models.Order{ProductID: productID, CustomerID: customerID, Quantity: 2, Subtotal: 20000, ServiceFee: 1000,
		TotalPrice: 21000, PaymentStatus: paymentStatus, Status: status, ReservedUntil: createdAt, CreatedAt: createdAt,
		WeightPerPortionSnapshot: 250}
	if status == models.OrderCompleted {
		o.CompletedAt = &createdAt
	}
	if err := database.DB.Create(&o).Error; err != nil {
		t.Fatal(err)
	}
	cleanupSQL(t, "DELETE FROM orders WHERE id = ?", o.ID)
}

// adminGet memanggil handler Admin dan mengembalikan isi data.
func adminGet(t *testing.T, admin models.User, h fiber.Handler, query url.Values) map[string]interface{} {
	t.Helper()
	code, data, msg := callAs(t, admin, http.MethodGet, "/x", "/x?"+query.Encode(), h, nil)
	if code != http.StatusOK {
		t.Fatalf("status %d: %s", code, msg)
	}
	return data
}

// adminRows mengambil daftar dari data[key], dikunci dengan nilai field by.
func adminRows(t *testing.T, data map[string]interface{}, key, by string) map[interface{}]map[string]interface{} {
	t.Helper()
	list, ok := data[key].([]interface{})
	if !ok {
		t.Fatalf("%s bukan daftar: %v", key, data[key])
	}
	rows := make(map[interface{}]map[string]interface{}, len(list))
	for _, item := range list {
		row := item.(map[string]interface{})
		rows[row[by]] = row
	}
	return rows
}

func TestAdminSummaryTopUMKM(t *testing.T) {
	requireTestDB(t)
	admin := createApprovalUser(t, models.RoleAdmin, models.StatusActive)
	customer := createApprovalUser(t, models.RoleCustomer, models.StatusActive)
	now := time.Now()

	// Produk pertama (id terkecil) sengaja bukan kategori terbanyak.
	most, mostName := createNamedUMKM(t)
	first := createProductWith(t, most.ID, map[string]interface{}{"category": "Makanan Siap Saji"})
	for i := 0; i < 2; i++ {
		createProductWith(t, most.ID, map[string]interface{}{"category": "Kue & Pastri"})
	}
	for i := 0; i < 5; i++ {
		createAdminOrder(t, first.ID, customer.ID, models.OrderCompleted, models.PaymentPaid, now)
	}
	// Tidak dihitung: bulan lain dan belum selesai.
	createAdminOrder(t, first.ID, customer.ID, models.OrderCompleted, models.PaymentPaid, now.AddDate(0, -2, 0))
	createAdminOrder(t, first.ID, customer.ID, models.OrderPaid, models.PaymentPaid, now)

	// Jumlah kategori sama: dipilih yang lebih dulu menurut abjad.
	tie, tieName := createNamedUMKM(t)
	tieProduct := createProductWith(t, tie.ID, map[string]interface{}{"category": "Snack & Camilan"})
	createProductWith(t, tie.ID, map[string]interface{}{"category": "Bakery & Roti"})
	for i := 0; i < 4; i++ {
		createAdminOrder(t, tieProduct.ID, customer.ID, models.OrderCompleted, models.PaymentPaid, now)
	}

	summary := adminGet(t, admin, GetAdminSummaryHandler, nil)["summary"].(map[string]interface{})
	top := adminRows(t, summary, "top_umkm", "umkm_name")
	for name, want := range map[string]struct {
		category string
		orders   float64
	}{mostName: {"Kue & Pastri", 5}, tieName: {"Bakery & Roti", 4}} {
		row := top[name]
		if row == nil {
			t.Errorf("%s tidak ada di top_umkm: %v", name, summary["top_umkm"])
			continue
		}
		if row["category"] != want.category || row["orders_completed"] != want.orders || row["revenue_kotor"] != want.orders*20000 {
			t.Errorf("%s: %v, want kategori %q dan %v pesanan", name, row, want.category, want.orders)
		}
	}
}

func TestAdminProductsNameAndFoodScore(t *testing.T) {
	requireTestDB(t)
	admin := createApprovalUser(t, models.RoleAdmin, models.StatusActive)
	owner, ownerName := createNamedUMKM(t)
	other, _ := createNamedUMKM(t)
	otherProduct := createNotifProduct(t, other.ID)

	now := time.Now()
	past := now.Add(-time.Hour)
	want := map[float64]interface{}{} // id produk -> food_score
	add := func(score interface{}, changes map[string]interface{}) {
		want[float64(createProductWith(t, owner.ID, changes).ID)] = score
	}
	// PRD 12.6: masa layak 8 jam, sisa 6 jam, skor awal 100 -> 83.
	fresh := func(extra map[string]interface{}) map[string]interface{} {
		m := map[string]interface{}{"production_time": now.Add(-2 * time.Hour), "expires_at": now.Add(6 * time.Hour)}
		for k, v := range extra {
			m[k] = v
		}
		return m
	}
	add(float64(83), fresh(nil))
	add(float64(100), map[string]interface{}{"food_trust_status": "Fresh"}) // tanpa production_time: skor awal
	add(nil, fresh(map[string]interface{}{"status": models.ProductStatusSuspended}))
	add(nil, fresh(map[string]interface{}{"stock": 0}))
	add(nil, fresh(map[string]interface{}{"expires_at": past}))
	add(nil, map[string]interface{}{"expires_at": past}) // kedaluwarsa tanpa production_time

	// Pencarian nama UMKM (tidak peka huruf besar) hanya mengembalikan produk miliknya.
	data := adminGet(t, admin, GetProductsHandler, url.Values{"search": {strings.ToUpper(ownerName)}})
	rows := adminRows(t, data, "products", "id")
	if len(rows) != len(want) || rows[float64(otherProduct.ID)] != nil {
		t.Fatalf("pencarian %q: %d produk, want %d", ownerName, len(rows), len(want))
	}
	for id, score := range want {
		row := rows[id]
		if row["umkm_name"] != ownerName {
			t.Errorf("produk %v: umkm_name %v, want %q", id, row["umkm_name"], ownerName)
		}
		if got, sent := row["food_score"]; !sent || got != score {
			t.Errorf("produk %v (%v, stok %v): food_score %v (dikirim=%v), want %v", id, row["status"], row["stock"], got, sent, score)
		}
	}
}

// Pembayaran pesanan dan iklan masuk ke kartu masing-masing, dan jumlahnya sama dengan total.
func TestRevenueSplitsOrdersAndAds(t *testing.T) {
	requireTestDB(t)
	admin := createApprovalUser(t, models.RoleAdmin, models.StatusActive)
	revenue := func() map[string]float64 {
		got := map[string]float64{}
		data := adminGet(t, admin, GetRevenueHandler, nil)
		for _, key := range []string{"from_orders", "from_ads", "total_service_fee", "order_count", "ad_count"} {
			got[key] = data[key].(float64)
		}
		return got
	}
	before := revenue()

	_, order, _ := devOrderPaid(t, 3*time.Hour)
	const adID, adPrice = 987654321, 100000
	cleanupSQL(t, "DELETE FROM platform_revenue WHERE source_id = ?", adID)
	if err := services.RecordAdRevenue(database.DB, adID, adPrice); err != nil {
		t.Fatal(err)
	}

	after := revenue()
	adFee := services.CalculateServiceFee(adPrice)
	if order.ServiceFee <= 0 || adFee <= 0 {
		t.Fatalf("biaya layanan: pesanan %v, iklan %v", order.ServiceFee, adFee)
	}
	for key, want := range map[string]float64{"from_orders": order.ServiceFee, "from_ads": adFee,
		"total_service_fee": order.ServiceFee + adFee, "order_count": 1, "ad_count": 1} {
		if got := after[key] - before[key]; math.Abs(got-want) > 0.001 {
			t.Errorf("%s bertambah %v, want %v", key, got, want)
		}
	}
	if math.Abs(after["from_orders"]+after["from_ads"]-after["total_service_fee"]) > 0.001 {
		t.Errorf("from_orders + from_ads != total_service_fee: %v", after)
	}
}

// Migrasi dijalankan dalam transaksi yang dibatalkan, jadi isi DB tes tidak berubah.
func TestPlatformRevenueSourceTypeMigration(t *testing.T) {
	requireTestDB(t)
	raw, err := os.ReadFile("../migrations/platform_revenue_source_type.sql")
	if err != nil {
		t.Fatal(err)
	}
	sql := strings.NewReplacer("BEGIN;", "", "COMMIT;", "").Replace(string(raw))

	tx := database.DB.Begin()
	defer tx.Rollback()
	const base = 987654000
	for i, source := range []string{"order", "ad", models.RevenueSourceOrder, models.RevenueSourceAdvertisement} {
		r := models.PlatformRevenue{SourceType: source, SourceID: uint(base + i), Amount: 100, ServiceFeeAmount: 5}
		if err := tx.Create(&r).Error; err != nil {
			t.Fatal(err)
		}
	}
	// ctid berubah setiap kali baris di-UPDATE, jadi ctid yang sama berarti jalan kedua tidak menyentuh baris.
	type row struct {
		SourceType string
		Amount     float64
		Fee        float64
		Ctid       string
	}
	migrate := func() []row {
		t.Helper()
		if err := tx.Exec(sql).Error; err != nil {
			t.Fatal(err)
		}
		var rows []row
		if err := tx.Raw(`SELECT source_type, amount, service_fee_amount AS fee, ctid::text AS ctid FROM platform_revenue
			WHERE source_id BETWEEN ? AND ? ORDER BY source_id`, base, base+3).Scan(&rows).Error; err != nil {
			t.Fatal(err)
		}
		return rows
	}
	first := migrate()
	want := []string{models.RevenueSourceOrder, models.RevenueSourceAdvertisement, models.RevenueSourceOrder, models.RevenueSourceAdvertisement}
	if len(first) != len(want) {
		t.Fatalf("%d baris, want %d", len(first), len(want))
	}
	for i, r := range first {
		if r.SourceType != want[i] || r.Amount != 100 || r.Fee != 5 {
			t.Errorf("baris %d: %+v, want %s 100 5", i, r, want[i])
		}
	}
	for i, r := range migrate() {
		if r != first[i] {
			t.Errorf("jalan kedua mengubah baris %d: %+v -> %+v", i, first[i], r)
		}
	}
}

func TestAdminUsersOrderStats(t *testing.T) {
	requireTestDB(t)
	admin := createApprovalUser(t, models.RoleAdmin, models.StatusActive)
	owner := createApprovalUser(t, models.RoleUmkm, models.StatusActive)
	buyer := createApprovalUser(t, models.RoleCustomer, models.StatusActive)
	idle := createApprovalUser(t, models.RoleCustomer, models.StatusActive)
	product := createNotifProduct(t, owner.ID)

	// Semua status dihitung; pesanan terbaru sengaja bukan yang dibuat terakhir di database.
	latest := time.Now().Add(-time.Hour).Truncate(time.Microsecond)
	createAdminOrder(t, product.ID, buyer.ID, models.OrderExpired, models.PaymentExpired, latest)
	createAdminOrder(t, product.ID, buyer.ID, models.OrderCompleted, models.PaymentPaid, latest.Add(-48*time.Hour))
	createAdminOrder(t, product.ID, buyer.ID, models.OrderCancelled, models.PaymentFailed, latest.Add(-24*time.Hour))

	data := adminGet(t, admin, GetUsersHandler, url.Values{"role": {models.RoleCustomer}, "status": {models.StatusActive}, "search": {"approval_"}})
	rows := adminRows(t, data, "users", "id")

	got := rows[float64(buyer.ID)]
	if got["total_orders"] != float64(3) {
		t.Errorf("total_orders %v, want 3", got["total_orders"])
	}
	raw, _ := got["last_order_at"].(string)
	if at, err := time.Parse(time.RFC3339Nano, raw); err != nil || !at.Equal(latest) {
		t.Errorf("last_order_at %q (%v), want %v", raw, err, latest)
	}
	if got["email"] != buyer.Email {
		t.Errorf("email %v, want %s", got["email"], buyer.Email)
	}

	none := rows[float64(idle.ID)]
	if last, sent := none["last_order_at"]; none["total_orders"] != float64(0) || !sent || last != nil {
		t.Errorf("tanpa pesanan: %v, want total 0 dan last_order_at null", none)
	}
}
