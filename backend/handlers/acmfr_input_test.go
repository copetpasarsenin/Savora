package handlers

import (
	"testing"
	"time"

	"github.com/saveplate/backend/models"
)

func fp(v float64) *float64 { return &v }

func TestValidateCoordinates(t *testing.T) {
	cases := []struct {
		name     string
		lat, lon *float64
		ok       bool
	}{
		{"dua-duanya kosong", nil, nil, true},
		{"Bandung", fp(-6.9175), fp(107.6191), true},
		{"Cimahi", fp(-6.8722), fp(107.5425), true},
		{"tepi bbox", fp(-11), fp(142), true},
		{"tepi bbox lain", fp(6), fp(94), true},
		{"lat saja", fp(-6.9), nil, false},
		{"lon saja", nil, fp(107.6), false},
		{"lat-lon tertukar", fp(107.6), fp(-6.9), false},
		{"lat di luar", fp(-11.01), fp(107), false},
		{"lon di luar", fp(-6.9), fp(142.5), false},
		{"Jakarta (kota di luar layanan tetap lolos bbox)", fp(-6.2), fp(106.8), true},
		{"bbox kasar: Singapura ikut lolos", fp(1.35), fp(103.8), true},
		{"nol-nol (Teluk Guinea)", fp(0), fp(0), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := validateCoordinates(tc.lat, tc.lon); (err == nil) != tc.ok {
				t.Fatalf("err = %v, want ok=%v", err, tc.ok)
			}
		})
	}
}

func TestNormalizeSellerLocation(t *testing.T) {
	cases := []struct {
		name, city string
		lat, lon   *float64
		want       string
		ok         bool
	}{
		{"lengkap + alias kota", " kota bandung ", fp(-6.91), fp(107.61), "Bandung", true},
		{"kota kosong", "", fp(-6.91), fp(107.61), "", false},
		{"kota tak didukung", "Jakarta", fp(-6.2), fp(106.8), "", false},
		{"tanpa koordinat", "Cimahi", nil, nil, "", false},
		{"koordinat tak berpasangan", "Cimahi", fp(-6.87), nil, "", false},
		{"koordinat di luar Indonesia", "Cimahi", fp(48.85), fp(2.35), "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := normalizeSellerLocation(tc.city, tc.lat, tc.lon)
			if (err == nil) != tc.ok || got != tc.want {
				t.Fatalf("got (%q, %v), want (%q, ok=%v)", got, err, tc.want, tc.ok)
			}
		})
	}
	if sellerLocationSent("  ", nil, nil) {
		t.Fatal("tidak ada field lokasi -> profil lama boleh tetap kosong")
	}
	if !sellerLocationSent("", nil, fp(107)) {
		t.Fatal("lon saja tetap dihitung 'dikirim' supaya divalidasi lengkap")
	}
}

func TestNormalizeOptionalCity(t *testing.T) {
	cases := []struct {
		raw, want string
		ok        bool
	}{
		{"", "", true},
		{"  ", "", true},
		{"cimahi", "Cimahi", true},
		{"Kota Bandung", "Bandung", true},
		{"Surabaya", "", false},
	}
	for _, tc := range cases {
		got, err := normalizeOptionalCity(tc.raw)
		if (err == nil) != tc.ok || got != tc.want {
			t.Errorf("normalizeOptionalCity(%q) = (%q, %v), want (%q, ok=%v)", tc.raw, got, err, tc.want, tc.ok)
		}
	}
}

var (
	tNow = time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	at   = func(h int) *time.Time { v := tNow.Add(time.Duration(h) * time.Hour); return &v }
)

func sameTime(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Equal(*b)
}

func TestResolveCreatePickupDeadline(t *testing.T) {
	cases := []struct {
		name            string
		pickup, expires *time.Time
		want            *time.Time
		ok              bool
	}{
		{"kosong -> = expires_at", nil, at(6), at(6), true},
		{"kosong, expires juga kosong", nil, nil, nil, true},
		{"sebelum expires", at(2), at(6), at(2), true},
		{"sama dengan expires", at(6), at(6), at(6), true},
		{"melewati expires", at(7), at(6), nil, false},
		{"sudah lewat", at(-1), at(6), nil, false},
		{"tepat sekarang ditolak (harus > now)", at(0), at(6), nil, false},
		{"diisi tanpa expires", at(2), nil, nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := resolveCreatePickupDeadline(tc.pickup, tc.expires, tNow)
			if (err == nil) != tc.ok {
				t.Fatalf("err = %v, want ok=%v", err, tc.ok)
			}
			if tc.ok && !sameTime(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestPickupDeadlineForUpdate(t *testing.T) {
	cases := []struct {
		name                                             string
		sentPickup, sentExpires, storedPickup, storedExp *time.Time
		want                                             *time.Time // nil = kolom tidak diubah
		ok                                               bool
	}{
		{"tidak ada yang dikirim", nil, nil, at(4), at(6), nil, true},
		{"pickup dikirim, cek vs expires tersimpan", at(5), nil, at(4), at(6), at(5), true},
		{"pickup dikirim melewati expires tersimpan", at(7), nil, at(4), at(6), nil, false},
		{"pickup dikirim, cek vs expires baru", at(8), at(10), at(4), at(6), at(8), true},
		{"pickup dikirim sudah lewat", at(-2), nil, at(4), at(6), nil, false},
		{"expires diperpanjang, pickup lama = default -> ikut", nil, at(10), at(6), at(6), at(10), true},
		{"expires diperpanjang, pickup lama custom -> tetap", nil, at(10), at(4), at(6), nil, true},
		{"expires dimajukan melewati pickup -> dipotong", nil, at(3), at(4), at(6), at(3), true},
		{"expires baru, pickup lama kosong -> ikut", nil, at(10), nil, nil, at(10), true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := pickupDeadlineForUpdate(tc.sentPickup, tc.sentExpires, tc.storedPickup, tc.storedExp, tNow)
			if (err == nil) != tc.ok {
				t.Fatalf("err = %v, want ok=%v", err, tc.ok)
			}
			if tc.ok && !sameTime(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

// Create: InitialStock = Stock (payload diabaikan) ada di CreateProduct. Order hanya menulis
// kolom stock (services/order.go: Update/UpdateColumn "stock"), jadi q_0 tidak tersentuh;
// di sini dicek bahwa penurunan stok (order / koreksi) tidak mengubah InitialStock.
func TestInitialStockAfterUpdate(t *testing.T) {
	cases := []struct {
		name                           string
		initial, stock, newStock, want int
	}{
		{"restock melebihi q_0", 10, 2, 15, 15},
		{"stok tidak dikirim (0)", 10, 4, 0, 10},
		{"stok turun (setelah order / koreksi)", 10, 6, 3, 10},
		{"stok naik tapi masih <= q_0", 10, 3, 8, 10},
		{"stok naik tepat = q_0", 10, 3, 10, 10},
		{"edit lain, stok dikirim sama", 10, 4, 4, 10},
		{"produk lama q_0=0, edit tanpa ubah stok -> fallback tetap", 0, 5, 5, 0},
		{"produk lama q_0=0, stok diturunkan -> fallback tetap", 0, 5, 3, 0},
		{"produk lama q_0=0, restock", 0, 5, 9, 9},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := initialStockAfterUpdate(tc.initial, tc.stock, tc.newStock); got != tc.want {
				t.Fatalf("got %d, want %d", got, tc.want)
			}
		})
	}
}

func TestAdminTargetUMKMError(t *testing.T) {
	umkm := &models.User{ID: 3, Role: models.RoleUmkm}
	approved := &models.UMKMProfile{UserID: 3, VerificationStatus: models.VerificationApproved}
	cases := []struct {
		name    string
		id      uint
		user    *models.User
		profile *models.UMKMProfile
		ok      bool
	}{
		{"UMKM APPROVED", 3, umkm, approved, true},
		{"role huruf kecil tetap UMKM", 3, &models.User{ID: 3, Role: "umkm"}, approved, true},
		{"umkm_id kosong", 0, nil, nil, false},
		{"user tidak ada", 3, nil, nil, false},
		{"user milik ADMIN", 1, &models.User{ID: 1, Role: models.RoleAdmin}, nil, false},
		{"CUSTOMER walau profil APPROVED", 6, &models.User{ID: 6, Role: models.RoleCustomer}, &models.UMKMProfile{UserID: 6, VerificationStatus: models.VerificationApproved}, false},
		{"UMKM tanpa profil", 3, umkm, nil, false},
		{"profil PENDING", 3, umkm, &models.UMKMProfile{UserID: 3, VerificationStatus: models.VerificationPending}, false},
		{"profil REJECTED", 3, umkm, &models.UMKMProfile{UserID: 3, VerificationStatus: "REJECTED"}, false},
		{"profil milik user lain", 3, umkm, &models.UMKMProfile{UserID: 4, VerificationStatus: models.VerificationApproved}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := adminTargetUMKMError(tc.id, tc.user, tc.profile); (err == nil) != tc.ok {
				t.Fatalf("err = %v, want ok=%v", err, tc.ok)
			}
		})
	}
}
