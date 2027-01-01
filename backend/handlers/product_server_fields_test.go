package handlers

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/saveplate/backend/database"
	"github.com/saveplate/backend/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Temuan F-07: kolom yang ditentukan server, aturan status, dan waktu produk.
// Kode error ditulis sebagai string supaya berkas ini juga bisa dijalankan pada kode sebelum perbaikan.

// fakeServerFields: kolom yang tidak boleh diambil dari body, dengan nilai yang menguntungkan penjual.
const fakeServerFields = `"id":987654321,"food_score":100,"food_trust_status":"Fresh","initial_stock":999,
	"created_at":"2001-01-01T00:00:00Z","updated_at":"2001-01-01T00:00:00Z"`

func jsonTime(at time.Time) string { return at.UTC().Format(time.RFC3339Nano) }

// timeFields: potongan body JSON production_time dan expires_at, relatif dari sekarang.
func timeFields(produced, expires time.Duration) string {
	now := time.Now()
	return fmt.Sprintf(`"production_time":%q,"expires_at":%q`, jsonTime(now.Add(produced)), jsonTime(now.Add(expires)))
}

// createFixture: POST produk sah + extra atas nama pemilik baru. Produk nil = tidak ada baris baru.
func createFixture(t *testing.T, extra string) (int, map[string]any, *models.Product) {
	t.Helper()
	owner, p := pricingFixture(t, 3*time.Hour, nil)
	cleanupSQL(t, "DELETE FROM products WHERE umkm_id = ?", owner.ID)
	cleanupSQL(t, "DELETE FROM waste_logs WHERE umkm_id = ?", owner.ID)
	cleanupSQL(t, "DELETE FROM notifications WHERE user_id = ?", owner.ID)
	code, resp := sendJSON(t, productApp(owner.ID), "POST", "/products",
		`{"name":"Nasi F07","category":"Makanan Siap Saji","original_price":50000,"rescue_price":20000,"min_price":12000,
		"stock":5,"weight_per_portion":200,"packaging_condition":"Standar","storage_method":"Sesuai",`+extra+`}`)
	var rows []models.Product
	if err := database.DB.Where("umkm_id = ? AND id <> ?", owner.ID, p.ID).Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) == 0 {
		return code, resp, nil
	}
	return code, resp, &rows[0]
}

func countRows(t *testing.T, model any, where string, args ...any) int64 {
	t.Helper()
	var n int64
	if err := database.DB.Model(model).Where(where, args...).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

func TestCreateProductServerFieldsDB(t *testing.T) {
	recent := func(at time.Time) bool { return time.Since(at) < time.Minute }

	t.Run("nilai palsu diabaikan", func(t *testing.T) {
		code, resp, got := createFixture(t, timeFields(-time.Hour, time.Hour)+","+fakeServerFields)
		if code != 201 || got == nil {
			t.Fatalf("code=%d resp=%v", code, resp)
		}
		// Sisa masa layak 50% dan kemasan Standar = Layak Dijual, bukan Fresh dari body.
		if got.ID == 987654321 || got.FoodScore != 0 || got.FoodTrustStatus != "Layak Dijual" || got.InitialStock != 5 ||
			!recent(got.CreatedAt) || !recent(got.UpdatedAt) {
			t.Errorf("nilai dari body tersimpan: %+v", *got)
		}
		if resp["food_trust_status"] != "Layak Dijual" || resp["food_score"] != 0.0 {
			t.Errorf("respons memuat nilai dari body: %v", resp)
		}
	})
	t.Run("nilai palsu bertipe salah tidak membuat request gagal", func(t *testing.T) {
		code, resp, got := createFixture(t, timeFields(-time.Hour, time.Hour)+
			`,"id":"x","food_score":"x","food_trust_status":1,"initial_stock":"x","created_at":"x","updated_at":1`)
		if code != 201 || got == nil {
			t.Fatalf("code=%d resp=%v", code, resp)
		}
	})
	for _, status := range []string{models.ProductStatusSuspended, models.ProductStatusHabis, models.ProductStatusLimbah, "Ngawur"} {
		t.Run("status "+status+" diabaikan", func(t *testing.T) {
			code, resp, got := createFixture(t, timeFields(-time.Hour, time.Hour)+fmt.Sprintf(`,"status":%q`, status))
			if code != 201 || got == nil || got.Status != models.ProductStatusAktif {
				t.Fatalf("code=%d resp=%v, want 201 Aktif", code, resp)
			}
		})
	}
	t.Run("sudah kedaluwarsa menjadi Limbah dengan satu Waste Log", func(t *testing.T) {
		code, resp, got := createFixture(t, timeFields(-3*time.Hour, -time.Hour)+`,"status":"Aktif","food_trust_status":"Fresh"`)
		if code != 201 || got == nil || got.Status != models.ProductStatusLimbah || got.FoodTrustStatus != "Tidak Layak Konsumsi" {
			t.Fatalf("code=%d resp=%v, want 201 Limbah", code, resp)
		}
		if n := countRows(t, &models.WasteLog{}, "umkm_id = ?", got.UmkmID); n != 1 {
			t.Errorf("waste log = %d, want 1", n)
		}
	})
}

func TestUpdateProductServerFieldsDB(t *testing.T) {
	stored := func(p *models.Product) {
		p.FoodTrustStatus, p.FoodScore, p.PackagingCondition, p.StorageMethod = "Segera Dijual", 60, "Standar", "Sesuai"
	}
	unchanged := func(t *testing.T, before, got models.Product) {
		t.Helper()
		if got.ID != before.ID || got.FoodScore != before.FoodScore || got.InitialStock != before.InitialStock ||
			!got.CreatedAt.Equal(before.CreatedAt) || time.Since(got.UpdatedAt) > time.Minute {
			t.Errorf("kolom server berubah: before=%+v got=%+v", before, got)
		}
		if n := countRows(t, &models.Product{}, "umkm_id = ?", before.UmkmID); n != 1 {
			t.Errorf("produk pemilik = %d baris, want 1", n)
		}
	}

	t.Run("tanpa waktu: nilai tersimpan tetap", func(t *testing.T) {
		before, code, resp, got := putFixture(t, stored, `{"stock":4,`+fakeServerFields+`}`)
		if code != 200 || got.Stock != 4 || got.FoodTrustStatus != "Segera Dijual" {
			t.Fatalf("code=%d stock=%d fti=%q resp=%v", code, got.Stock, got.FoodTrustStatus, resp)
		}
		unchanged(t, before, got)
	})
	t.Run("nilai palsu bertipe salah tidak membuat request gagal", func(t *testing.T) {
		before, code, resp, got := putFixture(t, stored, `{"stock":4,"id":"x","food_score":"x","food_trust_status":1,"created_at":"x"}`)
		if code != 200 || got.Stock != 4 || got.FoodTrustStatus != "Segera Dijual" {
			t.Fatalf("code=%d resp=%v", code, resp)
		}
		unchanged(t, before, got)
	})
	t.Run("dengan waktu: dihitung server", func(t *testing.T) {
		before, code, resp, got := putFixture(t, stored, `{`+timeFields(-time.Hour, 4*time.Hour)+`,`+fakeServerFields+`}`)
		if code != 200 || got.FoodTrustStatus != "Layak Dijual" { // f = 0,8 tetapi kemasan tersimpan Standar
			t.Fatalf("code=%d fti=%q resp=%v", code, got.FoodTrustStatus, resp)
		}
		unchanged(t, before, got)
	})
	// Satu kolom saja dikirim: sisanya dari data tersimpan (waktu produksi 1 jam lalu, kedaluwarsa 4 jam lagi).
	for _, c := range []struct{ name, body, want string }{
		{"hanya packaging_condition Baik", `{"packaging_condition":"Baik"}`, "Fresh"},
		{"hanya storage_method Tidak Sesuai", `{"storage_method":"Tidak Sesuai"}`, "Tidak Disarankan Dijual"},
		{"hanya production_time", fmt.Sprintf(`{"production_time":%q}`, jsonTime(time.Now().Add(-9*time.Hour))), "Segera Dijual"},
		{"hanya expires_at", fmt.Sprintf(`{"expires_at":%q}`, jsonTime(time.Now().Add(6*time.Minute))), "Tidak Disarankan Dijual"},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, code, resp, got := putFixture(t, func(p *models.Product) {
				stored(p)
				p.FoodTrustStatus = "Layak Dijual"
			}, c.body)
			if code != 200 || got.FoodTrustStatus != c.want || got.Status != models.ProductStatusAktif {
				t.Errorf("code=%d fti=%q status=%q, want 200 %q Aktif; resp=%v", code, got.FoodTrustStatus, got.Status, c.want, resp)
			}
		})
	}
	t.Run("hanya packaging_condition Rusak: Limbah dan Waste Log", func(t *testing.T) {
		before, code, resp, got := putFixture(t, func(p *models.Product) {
			stored(p)
			cleanupSQL(t, "DELETE FROM waste_logs WHERE umkm_id = ?", p.UmkmID)
			cleanupSQL(t, "DELETE FROM notifications WHERE user_id = ?", p.UmkmID)
		}, `{"packaging_condition":"Rusak","food_trust_status":"Fresh","status":"Aktif"}`)
		if code != 200 || got.FoodTrustStatus != "Tidak Layak Konsumsi" || got.Status != models.ProductStatusLimbah {
			t.Fatalf("code=%d fti=%q status=%q resp=%v", code, got.FoodTrustStatus, got.Status, resp)
		}
		if n := countRows(t, &models.WasteLog{}, "umkm_id = ?", before.UmkmID); n != 1 {
			t.Errorf("waste log = %d, want 1", n)
		}
	})
}

func TestUpdateProductStatusDB(t *testing.T) {
	status := func(s string) func(*models.Product) { return func(p *models.Product) { p.Status = s } }
	expired := func(p *models.Product) {
		produced, exp := time.Now().Add(-5*time.Hour), time.Now().Add(-time.Hour)
		p.Status, p.ProductionTime, p.ExpiresAt, p.PickupDeadline = models.ProductStatusKedaluwarsa, &produced, &exp, &exp
	}
	newExpiry := fmt.Sprintf(`"expires_at":%q`, jsonTime(time.Now().Add(4*time.Hour)))
	for _, c := range []struct {
		name string
		mod  func(*models.Product)
		body string
		want string
	}{
		{"Aktif ke Habis", nil, `{"status":"Habis"}`, models.ProductStatusHabis},
		{"Habis ke Aktif", status(models.ProductStatusHabis), `{"status":"Aktif"}`, models.ProductStatusAktif},
		{"Suspended diabaikan", nil, `{"status":"Suspended","stock":4}`, models.ProductStatusAktif},
		{"Limbah diabaikan", nil, `{"status":"Limbah","stock":4}`, models.ProductStatusAktif},
		{"Kedaluwarsa diabaikan", nil, `{"status":"Kedaluwarsa","stock":4}`, models.ProductStatusAktif},
		{"nilai bebas diabaikan", status(models.ProductStatusHabis), `{"status":"Ngawur","stock":4}`, models.ProductStatusHabis},
		{"Kedaluwarsa ke Aktif tanpa waktu baru", expired, `{"status":"Aktif"}`, models.ProductStatusKedaluwarsa},
		{"Kedaluwarsa ke Aktif dengan waktu baru", expired, `{"status":"Aktif",` + newExpiry + `}`, models.ProductStatusAktif},
		{"Limbah kemasan rusak ke Aktif", func(p *models.Product) {
			p.Status, p.PackagingCondition, p.FoodTrustStatus = models.ProductStatusLimbah, "Rusak", "Tidak Layak Konsumsi"
		}, `{"status":"Aktif"}`, models.ProductStatusLimbah},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, code, resp, got := putFixture(t, c.mod, c.body)
			if code != 200 || got.Status != c.want {
				t.Errorf("code=%d status=%q, want 200 %q; resp=%v", code, got.Status, c.want, resp)
			}
		})
	}
}

func TestCreateProductTimeDB(t *testing.T) {
	now := time.Now()
	produced := fmt.Sprintf(`"production_time":%q`, jsonTime(now.Add(-time.Hour)))
	expires := fmt.Sprintf(`"expires_at":%q`, jsonTime(now.Add(4*time.Hour)))
	for _, c := range []struct{ name, extra, code string }{
		{"tanpa production_time", expires, "PRODUCT_TIME_REQUIRED"},
		{"production_time null", expires + `,"production_time":null`, "PRODUCT_TIME_REQUIRED"},
		{"tanpa expires_at", produced, "PRODUCT_TIME_REQUIRED"},
		{"tanpa keduanya, food_trust_status Fresh", `"food_trust_status":"Fresh"`, "PRODUCT_TIME_REQUIRED"},
		{"expires_at sebelum production_time", timeFields(-time.Hour, -2*time.Hour), "PRODUCT_TIME_INVALID"},
		{"expires_at sama dengan production_time", fmt.Sprintf(`"production_time":%q,"expires_at":%q`,
			jsonTime(now.Add(time.Minute)), jsonTime(now.Add(time.Minute))), "PRODUCT_TIME_INVALID"},
		{"production_time 6 menit di depan", timeFields(6*time.Minute, 4*time.Hour), "PRODUCT_TIME_INVALID"},
	} {
		t.Run(c.name, func(t *testing.T) {
			code, resp, got := createFixture(t, c.extra)
			if code != 422 || resp["code"] != c.code {
				t.Errorf("code=%d resp=%v, want 422 %s", code, resp, c.code)
			}
			if got != nil {
				t.Errorf("ada baris produk baru: %+v", *got)
			}
		})
	}
	t.Run("production_time 4 menit di depan masih diterima", func(t *testing.T) {
		if code, resp, got := createFixture(t, timeFields(4*time.Minute, 4*time.Hour)); code != 201 || got == nil {
			t.Errorf("code=%d resp=%v, want 201", code, resp)
		}
	})
}

func TestUpdateProductTimeDB(t *testing.T) {
	now := time.Now()
	produced := fmt.Sprintf(`"production_time":%q`, jsonTime(now.Add(-time.Hour)))
	noProduced := func(p *models.Product) { p.ProductionTime = nil }
	noExpires := func(p *models.Product) { p.ExpiresAt, p.PickupDeadline = nil, nil }
	reversed := func(p *models.Product) {
		late := now.Add(5 * time.Hour)
		p.ProductionTime = &late // data lama: produksi setelah kedaluwarsa
	}
	for _, c := range []struct {
		name string
		mod  func(*models.Product)
		body string
		code string // kosong = 200
	}{
		{"produk lama tanpa production_time", noProduced, `{"stock":4}`, "PRODUCT_TIME_REQUIRED"},
		{"produk lama tanpa expires_at", noExpires, `{"stock":4,"food_trust_status":"Fresh"}`, "PRODUCT_TIME_REQUIRED"},
		{"produk lama dilengkapi production_time", noProduced, `{"stock":4,` + produced + `}`, ""},
		{"expires_at sebelum production_time tersimpan", nil, fmt.Sprintf(`{"stock":4,"expires_at":%q}`, jsonTime(now.Add(-2*time.Hour))), "PRODUCT_TIME_INVALID"},
		{"production_time di masa depan", nil, fmt.Sprintf(`{"stock":4,"production_time":%q}`, jsonTime(now.Add(time.Hour))), "PRODUCT_TIME_INVALID"},
		{"data lama terbalik, waktu tidak dikirim", reversed, `{"stock":4}`, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			before, code, resp, got := putFixture(t, c.mod, c.body)
			if c.code == "" {
				if code != 200 || got.Stock != 4 {
					t.Errorf("code=%d stock=%d resp=%v, want 200", code, got.Stock, resp)
				}
				return
			}
			if code != 422 || resp["code"] != c.code {
				t.Errorf("code=%d resp=%v, want 422 %s", code, resp, c.code)
			}
			if got.Stock != before.Stock || got.FoodTrustStatus != before.FoodTrustStatus || !got.UpdatedAt.Equal(before.UpdatedAt) {
				t.Errorf("422 tapi produk berubah: %+v", got)
			}
		})
	}
}

// Suspend yang sedang berjalan di transaksi lain tidak boleh tertimpa: PUT dan DELETE menunggu kunci baris,
// lalu membaca status terbaru.
func TestSuspendDuringUpdateDB(t *testing.T) {
	for _, c := range []struct{ method, body string }{
		{"PUT", `{"status":"Aktif","stock":4}`},
		{"DELETE", ""},
	} {
		t.Run(c.method, func(t *testing.T) {
			owner, p := pricingFixture(t, 3*time.Hour, nil)
			app := urlIDApp(&JWTClaims{UserID: owner.ID, Role: models.RoleUmkm})
			type result struct {
				code int
				resp map[string]any
			}
			done := make(chan result, 1)
			err := database.DB.Transaction(func(tx *gorm.DB) error {
				var locked models.Product
				if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&locked, p.ID).Error; err != nil {
					return err
				}
				if err := tx.Model(&locked).Update("status", models.ProductStatusSuspended).Error; err != nil {
					return err
				}
				go func() {
					code, resp := sendJSON(t, app, c.method, fmt.Sprintf("/products/%d", p.ID), c.body)
					done <- result{code, resp}
				}()
				// Commit setelah request benar-benar menunggu kunci baris ini.
				for range 100 {
					var waiting int64
					if err := database.DB.Raw(`SELECT count(*) FROM pg_stat_activity
						WHERE wait_event_type = 'Lock' AND query ILIKE '%products%'`).Scan(&waiting).Error; err != nil {
						return err
					}
					if waiting > 0 {
						return nil
					}
					time.Sleep(20 * time.Millisecond)
				}
				return fmt.Errorf("request tidak menunggu kunci baris produk")
			})
			got := <-done
			if err != nil {
				t.Fatal(err)
			}
			if got.code != 403 || got.resp["code"] != "PRODUCT_SUSPENDED" {
				t.Errorf("code=%d resp=%v, want 403 PRODUCT_SUSPENDED", got.code, got.resp)
			}
			var after models.Product
			if err := database.DB.First(&after, p.ID).Error; err != nil {
				t.Fatalf("produk Suspended hilang: %v", err)
			}
			if after.Status != models.ProductStatusSuspended || after.Stock != p.Stock {
				t.Errorf("suspend tertimpa: status=%q stock=%d", after.Status, after.Stock)
			}
		})
	}
}

// Pesan error baru berbahasa Indonesia dan tidak kosong.
func TestProductTimeMessagesDB(t *testing.T) {
	for _, c := range []struct{ extra, want string }{
		{fmt.Sprintf(`"expires_at":%q`, jsonTime(time.Now().Add(time.Hour))), "wajib diisi"},
		{timeFields(-time.Hour, -2*time.Hour), "setelah waktu produksi"},
		{timeFields(time.Hour, 4*time.Hour), "masa depan"},
	} {
		_, resp, _ := createFixture(t, c.extra)
		if msg, _ := resp["error"].(string); !strings.Contains(msg, c.want) {
			t.Errorf("pesan %q, want memuat %q", msg, c.want)
		}
	}
}

// Hapus produk memakai transaksi sendiri: produk yang sudah punya order tetap dibalas 409 dan tidak hilang.
func TestDeleteProductWithOrderDB(t *testing.T) {
	owner, p := pricingFixture(t, 3*time.Hour, nil)
	createURLIDOrder(t, p)
	code, resp := sendJSON(t, urlIDApp(&JWTClaims{UserID: owner.ID, Role: models.RoleUmkm}), "DELETE", fmt.Sprintf("/products/%d", p.ID), "")
	if n := countRows(t, &models.Product{}, "id = ?", p.ID); code != 409 || n != 1 {
		t.Errorf("code=%d baris=%d resp=%v, want 409 dan produk tetap ada", code, n, resp)
	}
}
