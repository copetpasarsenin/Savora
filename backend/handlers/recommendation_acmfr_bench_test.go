package handlers

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/saveplate/backend/database"
	"github.com/saveplate/backend/models"
	"github.com/saveplate/backend/services"
	"github.com/saveplate/backend/services/acmfr"
)

// BenchmarkACMFRAdapterRank: BuildACMFRInput + acmfr.Rank terhadap katalog sintetis (1 penjual per
// 10 produk, 90% Bandung, 1 order+review per 5 produk). Jalankan lewat scripts/test-local.sh:
//
//	scripts/test-local.sh -run '^$' -bench ACMFRAdapterRank -benchtime 50x
func BenchmarkACMFRAdapterRank(b *testing.B) {
	requireTestDB(b)
	db := database.DB
	pfx := fmt.Sprintf("acmfr_bench_%d_", time.Now().UnixNano())
	like := pfx + "%"
	// LIFO: review -> order -> produk -> profil -> user.
	cleanupSQL(b, "DELETE FROM users WHERE email LIKE ?", like)
	cleanupSQL(b, "DELETE FROM umkm_profiles WHERE user_id IN (SELECT id FROM users WHERE email LIKE ?)", like)
	cleanupSQL(b, "DELETE FROM products WHERE umkm_id IN (SELECT id FROM users WHERE email LIKE ?)", like)
	cleanupSQL(b, "DELETE FROM orders WHERE customer_id IN (SELECT id FROM users WHERE email LIKE ?)", like)
	cleanupSQL(b, "DELETE FROM reviews WHERE reviewer_id IN (SELECT id FROM users WHERE email LIKE ?)", like)

	exec := func(q string, args ...interface{}) {
		b.Helper()
		if err := db.Exec(q, args...).Error; err != nil {
			b.Fatalf("seed: %v\n%s", err, q)
		}
	}
	exec(`INSERT INTO users (name, email, password, role, status, created_at, updated_at)
		VALUES ('bench cust', ?, 'x', ?, ?, now(), now())`, pfx+"cust@test.com", models.RoleCustomer, models.StatusActive)

	seeded := 0
	for _, n := range []int{1000, 10000} {
		sellers := n / 10
		exec(`INSERT INTO users (name, email, password, role, status, created_at, updated_at)
			SELECT 'bench ' || g, ? || g || '@test.com', 'x', ?, ?, now(), now() FROM generate_series(?::int, ?::int) g`,
			pfx, models.RoleUmkm, models.StatusActive, seeded/10, sellers-1)
		exec(`INSERT INTO umkm_profiles (user_id, nama_bisnis, jenis_bisnis, alamat_operasional, kontak_telepon,
				estimasi_volume_sampah, jam_operasional, verification_status, city, latitude, longitude, created_at, updated_at)
			SELECT u.id, u.name, 'restoran', 'Jl. Bench', '0800', '1 kg', '08-20', ?,
			       CASE WHEN u.id % 10 = 0 THEN 'Cimahi' ELSE 'Bandung' END,
			       -6.9175 + ((u.id % 17) - 8) * 0.01, 107.6191 + ((u.id % 13) - 6) * 0.01, now(), now()
			FROM users u WHERE u.email LIKE ? AND u.role = ?
			  AND NOT EXISTS (SELECT 1 FROM umkm_profiles p WHERE p.user_id = u.id)`,
			models.VerificationApproved, like, models.RoleUmkm)
		exec(`INSERT INTO products (umkm_id, name, category, description, original_price, rescue_price, min_price, stock,
				initial_stock, food_trust_status, food_score, status, pickup_deadline, expires_at, tags, created_at, updated_at)
			SELECT s.id, 'Bench ' || g,
			       (ARRAY['Makanan Siap Saji','Makanan Sehat','Minuman & Bowl','Bakery & Roti','Snack & Camilan'])[g % 5 + 1],
			       'produk sintetis', 20000, 12000, 8000, g % 7 + 1, CASE WHEN g % 3 = 0 THEN 0 ELSE 10 END,
			       'Fresh', 90, ?, now() + (g % 24 + 1) * interval '1 hour', now() + (g % 24 + 2) * interval '1 hour',
			       '[]', now(), now()
			FROM generate_series(?::int, ?::int) g JOIN users s ON s.email = ? || (g % ?::int) || '@test.com'`,
			models.ProductStatusAktif, seeded, n-1, pfx, sellers)
		exec(`INSERT INTO orders (product_id, customer_id, quantity, status, payment_status, reserved_until, created_at)
			SELECT p.id, c.id, 1, ?, ?, now(), now() - interval '1 day'
			FROM products p JOIN users u ON u.id = p.umkm_id JOIN users c ON c.email = ?
			WHERE u.email LIKE ? AND p.id % 5 = 0 AND NOT EXISTS (SELECT 1 FROM orders o WHERE o.product_id = p.id)`,
			models.OrderCompleted, models.PaymentPaid, pfx+"cust@test.com", like)
		exec(`INSERT INTO reviews (order_id, reviewer_id, target_id, rating, created_at)
			SELECT o.id, o.customer_id, p.umkm_id, o.id % 5 + 1, now() - interval '1 day'
			FROM orders o JOIN products p ON p.id = o.product_id JOIN users c ON c.id = o.customer_id
			WHERE c.email = ? AND NOT EXISTS (SELECT 1 FROM reviews r WHERE r.order_id = o.id)`, pfx+"cust@test.com")
		seeded = n

		b.Run(fmt.Sprintf("products=%d", n), func(b *testing.B) {
			q := services.ACMFRQuery{City: "Bandung", Lat: fp(-6.9175), Lon: fp(107.6191)}
			cfg, opts := acmfr.DefaultConfig(), acmfr.DefaultOptions()
			opts.K = acmfrDefaultK
			var total, adapter, rank []time.Duration
			var audit acmfr.AuditCounts
			for i := 0; i < b.N; i++ {
				t0 := time.Now()
				in, err := services.BuildACMFRInput(db, q, t0)
				t1 := time.Now()
				if err != nil {
					b.Fatal(err)
				}
				var ranked []acmfr.RankedItem
				if ranked, audit, _, err = acmfr.Rank(in.Ctx, in.Products, in.Sellers, in.Priors, cfg, opts); err != nil || len(ranked) == 0 {
					b.Fatalf("rank: %v (%d item)", err, len(ranked))
				}
				t2 := time.Now()
				total, adapter, rank = append(total, t2.Sub(t0)), append(adapter, t1.Sub(t0)), append(rank, t2.Sub(t1))
			}
			if audit.TotalCatalog != n {
				b.Fatalf("katalog %d, want %d (DB scratch tidak kosong?)", audit.TotalCatalog, n)
			}
			for _, m := range []struct {
				name string
				d    []time.Duration
			}{{"total", total}, {"adapter", adapter}, {"rank", rank}} {
				slices.Sort(m.d)
				ms := func(p int) float64 { return float64(m.d[(len(m.d)-1)*p/100].Microseconds()) / 1000 }
				b.ReportMetric(ms(50), m.name+"-p50-ms")
				b.ReportMetric(ms(95), m.name+"-p95-ms")
			}
		})
	}
}
