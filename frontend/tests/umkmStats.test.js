import test from "node:test";
import assert from "node:assert/strict";
import {
  jakartaDayKey, previousMonthKey, inMonth, formatJakartaDate, monthLabel, isVerifiedSale,
  dailyRevenue, salesTotals, trendPercent, productSales, categoryShare, customerStats,
  peakOrderHour, wasteLogKg, weeklyRescueVsWaste,
} from "../src/lib/umkmStats.js";

// Order terverifikasi (bentuk normalizeUMKMOrder).
const sale = (over = {}) => ({
  backend_status: "COMPLETED", payment_status: "PAID", completed_at: "2026-12-15T03:00:00Z",
  created_at: "2026-12-15T02:00:00Z", weight_per_portion_snapshot: 300, quantity: 2, subtotal: 20000,
  total: 21000, customer_id: 1, product_id: 10, category: "Makanan Siap Saji", items: [{ name: "Nasi Kotak" }],
  ...over,
});
const NOW = new Date("2026-12-15T10:00:00Z"); // 17:00 WIB

test("jakartaDayKey memakai zona Asia/Jakarta (UTC+7)", () => {
  assert.equal(jakartaDayKey("2026-12-14T17:30:00Z"), "2026-12-15"); // 00:30 WIB
  assert.equal(jakartaDayKey("2026-12-14T16:59:00Z"), "2026-12-14");
  assert.equal(previousMonthKey("2026-01"), "2025-12");
  assert.match(formatJakartaDate(NOW), /15 Desember 2026/);
  assert.equal(monthLabel("2026-11"), "November 2026");
});

test("isVerifiedSale mengikuti gerbang backend (COMPLETED, PAID, completed_at, berat & qty > 0)", () => {
  assert.equal(isVerifiedSale(sale()), true);
  assert.equal(isVerifiedSale(sale({ backend_status: "PAID" })), false);
  assert.equal(isVerifiedSale(sale({ payment_status: "PENDING" })), false);
  assert.equal(isVerifiedSale(sale({ completed_at: null })), false);
  assert.equal(isVerifiedSale(sale({ weight_per_portion_snapshot: 0 })), false);
});

test("pendapatan = Σ subtotal (bukan total_price), dikelompokkan per hari Jakarta", () => {
  const orders = [sale(), sale({ completed_at: "2026-12-14T18:00:00Z", subtotal: 5000 }), sale({ backend_status: "CANCELLED", subtotal: 99999 })];
  const days = dailyRevenue(orders, 7, NOW);
  assert.equal(days.length, 7);
  assert.equal(days.at(-1).date, "2026-12-15");
  assert.equal(days.at(-1).value, 25000); // 20000 + 5000 (01:00 WIB tgl 15)
  assert.equal(days.slice(0, -1).every((d) => d.value === 0), true);
  const t = salesTotals(orders, inMonth("2026-12"));
  assert.deepEqual(t, { revenue: 25000, orders: 2, units: 4, grams: 1200 });
  assert.deepEqual(salesTotals([], inMonth("2026-12")), { revenue: 0, orders: 0, units: 0, grams: 0 });
});

test("trendPercent null bila pembanding 0", () => {
  assert.equal(trendPercent(100, 0), null);
  assert.equal(trendPercent(0, 0), null);
  assert.equal(trendPercent(150, 100), 50);
  assert.equal(trendPercent(90, 120), -25);
});

test("productSales, categoryShare, customerStats dari order nyata", () => {
  const orders = [
    sale(),
    sale({ customer_id: 1, completed_at: "2026-11-20T03:00:00Z" }),
    sale({ customer_id: 2, product_id: 11, category: "Minuman", quantity: 1, items: [{ name: "Es Teh" }] }),
  ];
  const ps = productSales(orders);
  assert.equal(ps[0].name, "Nasi Kotak");
  assert.equal(ps[0].units, 4);
  assert.equal(ps[0].grams, 1200);
  assert.deepEqual(categoryShare(orders).map((c) => [c.name, c.pct]), [["Makanan Siap Saji", 80], ["Minuman", 20]]);
  assert.deepEqual(categoryShare([]), []);
  assert.deepEqual(customerStats(orders, inMonth("2026-12")), { total: 2, repeat: 1, active: 2, new: 1 });
});

test("peakOrderHour, wasteLogKg, weeklyRescueVsWaste", () => {
  assert.equal(peakOrderHour([]), null);
  assert.deepEqual(peakOrderHour([sale(), sale()]), { hour: 9, count: 2 }); // 02:00Z = 09 WIB
  const logs = [{ created_at: "2026-12-15T01:00:00Z", estimated_weight: 1.5 }, { created_at: "2026-10-01T01:00:00Z", estimated_weight: 9 }];
  assert.equal(wasteLogKg(logs, inMonth("2026-12")), 1.5);
  const weeks = weeklyRescueVsWaste([sale()], logs, 2, NOW);
  assert.equal(weeks.length, 2);
  assert.deepEqual(weeks[1], { name: "Mg 2", terselamatkan: 0.6, limbah: 1.5 });
  assert.deepEqual(weeks[0], { name: "Mg 1", terselamatkan: 0, limbah: 0 });
});
