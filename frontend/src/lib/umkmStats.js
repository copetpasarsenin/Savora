// Statistik halaman UMKM dari data asli GET /api/orders (order milik UMKM login).
//
// Penjualan dihitung hanya dari order yang lolos gerbang verifikasi pickup, sama dengan
// backend handlers/analytics.go (COMPLETED, PAID, completed_at terisi, berat & qty > 0).
// Pendapatan UMKM = SUM(subtotal), bukan total_price (PRD v3.10). Tanggal dikelompokkan
// per hari/bulan kalender Asia/Jakarta berdasarkan completed_at.

const TZ = "Asia/Jakarta";
const DAY_MS = 86400000;
const dayFmt = new Intl.DateTimeFormat("en-CA", { timeZone: TZ, year: "numeric", month: "2-digit", day: "2-digit" });
const hourFmt = new Intl.DateTimeFormat("en-GB", { timeZone: TZ, hour: "2-digit", hourCycle: "h23" });

/** 'YYYY-MM-DD' kalender Jakarta. */
export const jakartaDayKey = (date) => dayFmt.format(new Date(date));
/** 'YYYY-MM' kalender Jakarta. */
export const jakartaMonthKey = (date) => jakartaDayKey(date).slice(0, 7);

export function previousMonthKey(monthKey) {
  const [y, m] = monthKey.split("-").map(Number);
  return m === 1 ? `${y - 1}-12` : `${y}-${String(m - 1).padStart(2, "0")}`;
}

export const inMonth = (monthKey) => (date) => jakartaMonthKey(date) === monthKey;
export const onDay = (dayKey) => (date) => jakartaDayKey(date) === dayKey;
export const anyTime = () => true;

/** "Selasa, 15 Desember 2026" — hari ini menurut zona Asia/Jakarta. */
export function formatJakartaDate(now = new Date()) {
  return new Date(now).toLocaleDateString("id-ID", { timeZone: TZ, weekday: "long", day: "numeric", month: "long", year: "numeric" });
}

/** "Desember 2026" dari 'YYYY-MM'. */
export function monthLabel(monthKey) {
  const [y, m] = monthKey.split("-").map(Number);
  return new Date(Date.UTC(y, m - 1, 15)).toLocaleDateString("id-ID", { timeZone: "UTC", month: "long", year: "numeric" });
}

/** Label sumbu grafik dari 'YYYY-MM-DD': hari singkat ("Sen") atau "15/12". */
export function dayLabel(dayKey, short = false) {
  const [y, m, d] = dayKey.split("-").map(Number);
  if (!short) return `${d}/${m}`;
  return new Date(Date.UTC(y, m - 1, d, 12)).toLocaleDateString("id-ID", { timeZone: "UTC", weekday: "short" });
}

export function isVerifiedSale(o) {
  return o?.backend_status === "COMPLETED" && o.payment_status === "PAID" && Boolean(o.completed_at)
    && Number(o.weight_per_portion_snapshot) > 0 && Number(o.quantity) > 0;
}

const verifiedSales = (orders) => (Array.isArray(orders) ? orders : []).filter(isVerifiedSale);

/** n hari kalender Jakarta berakhir hari ini (Jakarta tanpa DST, jadi geser 24 jam aman). */
export function lastNDays(n, now = new Date()) {
  const t = new Date(now).getTime();
  return Array.from({ length: n }, (_, i) => jakartaDayKey(t - (n - 1 - i) * DAY_MS));
}

/** Pendapatan harian n hari terakhir: [{ date, value }]. */
export function dailyRevenue(orders, n, now = new Date()) {
  const sums = new Map(lastNDays(n, now).map((k) => [k, 0]));
  for (const o of verifiedSales(orders)) {
    const k = jakartaDayKey(o.completed_at);
    if (sums.has(k)) sums.set(k, sums.get(k) + Number(o.subtotal || 0));
  }
  return [...sums].map(([date, value]) => ({ date, value }));
}

/** Total penjualan terverifikasi dalam periode: pendapatan (Σ subtotal), jumlah order, porsi, gram. */
export function salesTotals(orders, inPeriod = anyTime) {
  const t = { revenue: 0, orders: 0, units: 0, grams: 0 };
  for (const o of verifiedSales(orders)) {
    if (!inPeriod(o.completed_at)) continue;
    const q = Number(o.quantity);
    t.revenue += Number(o.subtotal || 0);
    t.orders += 1;
    t.units += q;
    t.grams += q * Number(o.weight_per_portion_snapshot);
  }
  return t;
}

/** Persentase perubahan; null bila pembanding 0 (jangan tampilkan persen palsu). */
export function trendPercent(current, previous) {
  if (!(previous > 0)) return null;
  return Math.round(((current - previous) / previous) * 1000) / 10;
}

/** Penjualan per produk, urut porsi terbanyak: [{ product_id, name, category, units, grams, revenue }]. */
export function productSales(orders, inPeriod = anyTime) {
  const byProduct = new Map();
  for (const o of verifiedSales(orders)) {
    if (!inPeriod(o.completed_at)) continue;
    const name = o.items?.[0]?.name || "Produk";
    const key = o.product_id ?? name;
    const row = byProduct.get(key) || { product_id: o.product_id ?? null, name, category: o.category || "Lainnya", units: 0, grams: 0, revenue: 0 };
    const q = Number(o.quantity);
    row.units += q;
    row.grams += q * Number(o.weight_per_portion_snapshot);
    row.revenue += Number(o.subtotal || 0);
    byProduct.set(key, row);
  }
  return [...byProduct.values()].sort((a, b) => b.units - a.units);
}

/** Distribusi porsi terjual per kategori: [{ name, units, pct }], pct dibulatkan. */
export function categoryShare(orders, inPeriod = anyTime) {
  const byCat = new Map();
  for (const p of productSales(orders, inPeriod)) byCat.set(p.category, (byCat.get(p.category) || 0) + p.units);
  const total = [...byCat.values()].reduce((s, v) => s + v, 0);
  if (total === 0) return [];
  return [...byCat].map(([name, units]) => ({ name, units, pct: Math.round((units / total) * 100) }))
    .sort((a, b) => b.units - a.units);
}

/**
 * Pelanggan dari penjualan terverifikasi. total & repeat (≥2 order) sepanjang waktu;
 * active = beli dalam periode; baru = pembelian pertamanya jatuh dalam periode.
 */
export function customerStats(orders, inPeriod = anyTime) {
  const count = new Map();
  const first = new Map();
  const active = new Set();
  for (const o of verifiedSales(orders)) {
    const id = o.customer_id;
    if (!id) continue;
    count.set(id, (count.get(id) || 0) + 1);
    const t = new Date(o.completed_at).getTime();
    if (!first.has(id) || t < first.get(id)) first.set(id, t);
    if (inPeriod(o.completed_at)) active.add(id);
  }
  const repeat = [...count.values()].filter((c) => c >= 2).length;
  const fresh = [...active].filter((id) => inPeriod(first.get(id))).length;
  return { total: count.size, repeat, active: active.size, new: fresh };
}

/** Jam (0–23, Jakarta) dengan pesanan terverifikasi terbanyak menurut waktu order; null bila kosong. */
export function peakOrderHour(orders) {
  const counts = new Map();
  for (const o of verifiedSales(orders)) {
    if (!o.created_at) continue;
    const h = Number(hourFmt.format(new Date(o.created_at)));
    counts.set(h, (counts.get(h) || 0) + 1);
  }
  let best = null;
  for (const [hour, count] of counts) if (!best || count > best.count) best = { hour, count };
  return best;
}

/** Total berat Waste Log (kg) dalam periode, dari created_at log. */
export function wasteLogKg(logs, inPeriod = anyTime) {
  return (Array.isArray(logs) ? logs : [])
    .filter((l) => l?.created_at && inPeriod(l.created_at))
    .reduce((s, l) => s + (Number(l.estimated_weight) || 0), 0);
}

/** Per minggu (7 hari) untuk `weeks` minggu terakhir: kg terselamatkan (terverifikasi) vs kg Waste Log. */
export function weeklyRescueVsWaste(orders, logs, weeks, now = new Date()) {
  const days = lastNDays(weeks * 7, now);
  const index = new Map(days.map((k, i) => [k, Math.floor(i / 7)]));
  const rows = Array.from({ length: weeks }, (_, i) => ({ name: `Mg ${i + 1}`, terselamatkan: 0, limbah: 0 }));
  for (const o of verifiedSales(orders)) {
    const w = index.get(jakartaDayKey(o.completed_at));
    if (w !== undefined) rows[w].terselamatkan += (Number(o.quantity) * Number(o.weight_per_portion_snapshot)) / 1000;
  }
  for (const l of Array.isArray(logs) ? logs : []) {
    const w = l?.created_at ? index.get(jakartaDayKey(l.created_at)) : undefined;
    if (w !== undefined) rows[w].limbah += Number(l.estimated_weight) || 0;
  }
  return rows.map((r) => ({ ...r, terselamatkan: Math.round(r.terselamatkan * 100) / 100, limbah: Math.round(r.limbah * 100) / 100 }));
}
