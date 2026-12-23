"use client";

import { useState, useEffect } from "react";
import { useAuthGuard } from "@/lib/useAuthGuard";
import { AreaChart, Area, XAxis, Tooltip, ResponsiveContainer, BarChart, Bar, Cell, YAxis, PieChart, Pie, Legend } from "recharts";
import {
  TrendingUp, Package, DollarSign, Calendar, Download, Leaf, Users, Star, ArrowUpRight,
  Clock, TrendingDown, AlertTriangle, Lightbulb, Zap,
} from "lucide-react";
import TopHeader from "@/components/organisms/TopHeader";
import SummaryCard from "@/components/molecules/SummaryCard";
import RecommendationCard from "@/components/molecules/RecommendationCard";
import Badge from "@/components/atoms/Badge";
import { fetchWasteLogs, createWasteLog, fetchUmkmInsight, fetchListingMetrics } from "@/lib/analytics";
import { getUser } from "@/lib/auth";
import { fetchUMKMOrders } from "@/lib/orders";
import { fetchUMKMProducts } from "@/lib/products";
import {
  jakartaMonthKey, previousMonthKey, monthLabel, inMonth, anyTime, salesTotals, trendPercent,
  productSales, categoryShare, customerStats, peakOrderHour, wasteLogKg, dailyRevenue, dayLabel,
  weeklyRescueVsWaste,
} from "@/lib/umkmStats";

// Sub-tab masing-masing section.
const ANALITIK_TABS = ["Penjualan", "Produk", "Food Waste", "Customer", "Sustainability", "Visualisasi"];
const INSIGHT_TABS = ["Evaluasi Stok", "Performa Listing", "Harga", "Produk", "Customer", "Sustainability"];

export default function AnalitikPage() {
  const { loading: authLoading } = useAuthGuard(['UMKM'], { checkVerification: true });
  // View level: gabungan Analitik + Insight jadi satu menu.
  const [view, setView] = useState("Analitik");
  const [activeTab, setActiveTab] = useState("Penjualan");
  const [insightTab, setInsightTab] = useState("Evaluasi Stok");
  const [now] = useState(() => new Date());
  const [period, setPeriod] = useState(() => jakartaMonthKey(new Date()));
  const [showDateDropdown, setShowDateDropdown] = useState(false);
  const [showExportDropdown, setShowExportDropdown] = useState(false);
  const [wasteLogs, setWasteLogs] = useState([]);
  const [showWasteForm, setShowWasteForm] = useState(false);
  const [wasteForm, setWasteForm] = useState({ food_name: "", category: "Bahan Baku", estimated_weight: "", reason: "" });
  const [wasteLoading, setWasteLoading] = useState(false);
  const [insightData, setInsightData] = useState(null);
  const [listingMetrics, setListingMetrics] = useState([]);
  const [orders, setOrders] = useState([]);
  const [products, setProducts] = useState([]);
  const [loadedAt, setLoadedAt] = useState(null);

  useEffect(() => {
    let active = true;
    const umkmId = getUser()?.id || 1;
    fetchWasteLogs(umkmId).then((data) => {
      if (active) setWasteLogs(data);
    });
    fetchUmkmInsight(umkmId).then((data) => {
      if (active) setInsightData(data);
    });
    fetchListingMetrics(umkmId).then((data) => {
      if (active) setListingMetrics(data);
    });
    Promise.all([fetchUMKMOrders().catch(() => []), fetchUMKMProducts(umkmId).catch(() => [])]).then(([o, p]) => {
      if (!active) return;
      setOrders(o);
      setProducts(p);
      setLoadedAt(new Date());
    });
    return () => {
      active = false;
    };
  }, []);

  // Hormati ?section=insight (mis. dari redirect rute lama /insight).
  useEffect(() => {
    if (typeof window === "undefined") return;
    const section = new URLSearchParams(window.location.search).get("section");
    if (section && section.toLowerCase() === "insight") {
      queueMicrotask(() => setView("Insight"));
    }
  }, []);

  if (authLoading) {
    return <div style={{ padding: '40px', color: '#6B7280' }}>Memuat...</div>;
  }

  const formatRupiah = (number) => {
    if (number >= 1000000) {
      return `Rp ${(number / 1000000).toFixed(2).replace('.', ',')}jt`;
    }
    return new Intl.NumberFormat("id-ID", {
      style: "currency",
      currency: "IDR",
      minimumFractionDigits: 0,
    }).format(number);
  };

  // Periode: bulan ini, bulan lalu, atau semua waktu (kalender Asia/Jakarta, dari completed_at).
  const thisMonth = jakartaMonthKey(now);
  const periodOptions = [
    { key: thisMonth, label: monthLabel(thisMonth) },
    { key: previousMonthKey(thisMonth), label: monthLabel(previousMonthKey(thisMonth)) },
    { key: "all", label: "Semua Waktu" },
  ];
  const periodLabel = periodOptions.find((o) => o.key === period)?.label || "Semua Waktu";
  const inPeriod = period === "all" ? anyTime : inMonth(period);
  const prevPeriod = period === "all" ? null : inMonth(previousMonthKey(period));

  // Semua angka dari pesanan terverifikasi UMKM login; pendapatan = Σ subtotal.
  const totals = salesTotals(orders, inPeriod);
  const prevTotals = prevPeriod ? salesTotals(orders, prevPeriod) : null;
  const trendOf = (field) => (prevTotals ? trendPercent(totals[field], prevTotals[field]) : null);
  const avgTicket = totals.orders > 0 ? totals.revenue / totals.orders : null;
  const prevAvgTicket = prevTotals && prevTotals.orders > 0 ? prevTotals.revenue / prevTotals.orders : 0;
  const avgTicketTrend = avgTicket != null ? trendPercent(avgTicket, prevAvgTicket) : null;
  const revenueGrowth = trendOf("revenue");
  const trendProps = (pct) => (pct == null ? {} : { trend: `${pct > 0 ? "+" : ""}${pct}%`, trendLabel: "vs bulan lalu", trendUp: pct >= 0 });

  const soldInPeriod = productSales(orders, inPeriod);
  const activeProducts = products.filter((p) => p.status === "Aktif");
  const inStockCount = activeProducts.filter((p) => p.stock > 0).length;
  const stockAvailability = activeProducts.length > 0 ? Math.round((inStockCount / activeProducts.length) * 100) : null;
  const unitsByProduct = new Map(soldInPeriod.map((p) => [p.product_id, p.units]));
  const slowProducts = activeProducts
    .map((p) => ({ ...p, units: unitsByProduct.get(p.id) || 0 }))
    .sort((a, b) => a.units - b.units)
    .slice(0, 3);

  const rescuedKg = totals.grams / 1000;
  const wasteKg = wasteLogKg(wasteLogs, inPeriod);
  const totalKg = rescuedKg + wasteKg;
  const wastePct = totalKg > 0 ? (wasteKg / totalKg) * 100 : null;
  const fmtKg = (kg) => `${(Math.round(kg * 100) / 100).toLocaleString("id-ID")} kg`;
  const fmtPct = (v) => `${(Math.round(v * 100) / 100).toLocaleString("id-ID")}%`;

  const customers = customerStats(orders, inPeriod);
  const customerData = customers.total > 0
    ? [{ name: "Repeat Customer", value: customers.repeat }, { name: "Sekali Beli", value: customers.total - customers.repeat }]
    : [];

  const salesChart = dailyRevenue(orders, 30, now).map((d) => ({ name: dayLabel(d.date), value: d.value }));
  const hasSalesChart = salesChart.some((d) => d.value > 0);
  const wasteChart = weeklyRescueVsWaste(orders, wasteLogs, 6, now);
  const hasWasteChart = wasteChart.some((w) => w.terselamatkan > 0 || w.limbah > 0);
  const emptyText = { fontSize: '0.875rem', color: '#6B7280' };
  const naCard = (title, note = "Belum ada data") => (
    <div className="card">
      <h3 style={{ fontSize: '0.875rem', color: '#6B7280', marginBottom: '10px' }}>{title}</h3>
      <div style={{ fontSize: '1.75rem', fontWeight: 700, color: '#9CA3AF' }}>—</div>
      <div style={{ fontSize: '0.75rem', color: '#6B7280', marginTop: '5px' }}>{note}</div>
    </div>
  );

  const COLORS = ['#10B981', '#FCD34D'];

  const renderAnalitikContent = () => {
    switch(activeTab) {
      case "Penjualan":
        return (
          <div className="grid-3">
            <SummaryCard title="Total Penjualan" value={`${totals.units.toLocaleString('id-ID')} porsi`} icon={<DollarSign size={20} color="#10B981" />} {...trendProps(trendOf("units"))} />
            <SummaryCard title="Total Pendapatan" value={formatRupiah(totals.revenue)} icon={<TrendingUp size={20} color="#10B981" />} {...trendProps(trendOf("revenue"))} />
            <SummaryCard title="Jumlah Pesanan" value={totals.orders.toLocaleString('id-ID')} icon={<Package size={20} color="#10B981" />} {...trendProps(trendOf("orders"))} />
            <div className="card">
              <h3 style={{ fontSize: '0.875rem', color: '#6B7280', marginBottom: '10px' }}>Rata-rata Nilai Transaksi</h3>
              <div style={{ fontSize: '1.75rem', fontWeight: 700, marginBottom: '5px' }}>{avgTicket != null ? formatRupiah(Math.round(avgTicket)) : "—"}</div>
              {avgTicketTrend != null && (
                <div style={{ display: 'flex', alignItems: 'center', gap: '5px', fontSize: '0.75rem', color: avgTicketTrend >= 0 ? '#10B981' : '#EF4444' }}><ArrowUpRight size={14} /> {avgTicketTrend > 0 ? '+' : ''}{avgTicketTrend}% vs bulan lalu</div>
              )}
            </div>
            <div className="card">
              <h3 style={{ fontSize: '0.875rem', color: '#6B7280', marginBottom: '10px' }}>Pertumbuhan Pendapatan</h3>
              <div style={{ fontSize: '1.75rem', fontWeight: 700, marginBottom: '5px' }}>{revenueGrowth != null ? `${revenueGrowth > 0 ? '+' : ''}${revenueGrowth}%` : "—"}</div>
              <div style={{ fontSize: '0.75rem', color: '#6B7280' }}>
                {period === "all" ? "Pilih periode bulanan untuk melihat pertumbuhan" : revenueGrowth != null ? "Dibanding bulan sebelumnya" : "Belum ada pendapatan bulan sebelumnya sebagai pembanding"}
              </div>
            </div>
          </div>
        );

      case "Produk":
        return (
          <div className="grid-2">
            <div className="card">
              <h3 style={{ marginBottom: '15px' }}>Produk Terlaris</h3>
              <div style={{ display: 'flex', flexDirection: 'column', gap: '15px' }}>
                {soldInPeriod.length > 0 ? soldInPeriod.slice(0, 5).map((product, index) => (
                  <div key={product.product_id ?? product.name} style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                    <div>
                      <div style={{ fontWeight: 600 }}>{product.name}</div>
                      <div style={{ fontSize: '0.75rem', color: '#6B7280' }}>{product.units} terjual</div>
                    </div>
                    <Badge type="success">Peringkat {index + 1}</Badge>
                  </div>
                )) : (
                  <div style={emptyText}>Belum ada produk terjual terverifikasi.</div>
                )}
              </div>
            </div>
            <div className="card">
              <h3 style={{ marginBottom: '15px' }}>Produk Kurang Laku</h3>
              <div style={{ display: 'flex', flexDirection: 'column', gap: '15px' }}>
                {slowProducts.length > 0 ? slowProducts.map((p) => (
                  <div key={p.id} style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                    <div><div style={{ fontWeight: 600 }}>{p.name}</div><div style={{ fontSize: '0.75rem', color: '#6B7280' }}>{p.units} terjual ({periodLabel})</div></div>
                    {p.units === 0 && <Badge type="critical">Belum Terjual</Badge>}
                  </div>
                )) : (
                  <div style={emptyText}>Belum ada produk aktif.</div>
                )}
              </div>
            </div>
            <div className="card">
              <h3 style={{ fontSize: '0.875rem', color: '#6B7280', marginBottom: '10px' }}>Produk Aktif</h3>
              <div style={{ fontSize: '1.75rem', fontWeight: 700 }}>{activeProducts.length} Produk</div>
              <div style={{ fontSize: '0.75rem', color: '#6B7280', marginTop: '5px' }}>{inStockCount} masih ada stok</div>
            </div>
            <div className="card">
              <h3 style={{ fontSize: '0.875rem', color: '#6B7280', marginBottom: '10px' }}>Tingkat Ketersediaan Stok</h3>
              <div style={{ fontSize: '1.75rem', fontWeight: 700 }}>{stockAvailability != null ? `${stockAvailability}%` : "—"}</div>
              <div style={{ width: '100%', height: '6px', backgroundColor: '#F3F4F6', borderRadius: '3px', marginTop: '10px' }}>
                <div style={{ width: `${stockAvailability ?? 0}%`, height: '100%', backgroundColor: '#10B981', borderRadius: '3px' }}></div>
              </div>
              <div style={{ fontSize: '0.75rem', color: '#6B7280', marginTop: '5px' }}>Produk aktif yang stoknya {'>'} 0</div>
            </div>
          </div>
        );

      case "Food Waste":
        return (
          <div style={{ display: 'flex', flexDirection: 'column', gap: '20px' }}>
            <div className="grid-3">
              <div className="card">
                <h3 style={{ fontSize: '0.875rem', color: '#6B7280', marginBottom: '10px' }}>Total Makanan Terjual</h3>
                <div style={{ fontSize: '1.75rem', fontWeight: 700, color: '#10B981' }}>{totals.units.toLocaleString('id-ID')} porsi</div>
                <div style={{ fontSize: '0.75rem', color: '#6B7280', marginTop: '5px' }}>{fmtKg(rescuedKg)} terverifikasi pickup</div>
              </div>
              {naCard("Total Makanan Didonasikan", "Belum ada data donasi yang tercatat untuk toko ini")}
              <div className="card">
                <h3 style={{ fontSize: '0.875rem', color: '#6B7280', marginBottom: '10px' }}>Total Makanan Menjadi Limbah</h3>
                <div style={{ fontSize: '1.75rem', fontWeight: 700, color: '#EF4444' }}>{fmtKg(wasteKg)}</div>
                <div style={{ fontSize: '0.75rem', color: '#6B7280', marginTop: '5px' }}>Dari catatan Waste Log</div>
              </div>
              {wastePct == null ? naCard("Persentase Food Waste") : (
                <div className="card">
                  <h3 style={{ fontSize: '0.875rem', color: '#6B7280', marginBottom: '10px' }}>Persentase Food Waste</h3>
                  <div style={{ fontSize: '1.75rem', fontWeight: 700, color: '#EF4444' }}>{fmtPct(wastePct)}</div>
                  <div style={{ fontSize: '0.75rem', color: '#6B7280', marginTop: '5px' }}>Limbah ÷ (terselamatkan + limbah), dalam kg</div>
                </div>
              )}
              {wastePct == null ? naCard("Food Rescue Rate") : (
                <div className="card">
                  <h3 style={{ fontSize: '0.875rem', color: '#6B7280', marginBottom: '10px' }}>Food Rescue Rate</h3>
                  <div style={{ fontSize: '1.75rem', fontWeight: 700, color: '#10B981' }}>{fmtPct(100 - wastePct)}</div>
                  <div style={{ fontSize: '0.75rem', color: '#6B7280', marginTop: '5px' }}>Terselamatkan ÷ (terselamatkan + limbah), dalam kg</div>
                </div>
              )}
            </div>

            <div className="card">
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '20px' }}>
                <h3 style={{ margin: 0 }}>Catatan Waste Log</h3>
                <button 
                  onClick={() => setShowWasteForm(true)}
                  style={{
                    padding: '8px 16px', backgroundColor: '#10B981', color: '#FFF',
                    border: 'none', borderRadius: '8px', cursor: 'pointer', fontWeight: 600, fontSize: '0.875rem'
                  }}>
                  + Catat Limbah Dapur
                </button>
              </div>

              {showWasteForm && (
                <div style={{ 
                  position: 'fixed', top: 0, left: 0, right: 0, bottom: 0, 
                  backgroundColor: 'rgba(0, 0, 0, 0.5)', zIndex: 9999, 
                  display: 'flex', justifyContent: 'center', alignItems: 'center' 
                }}>
                  <div style={{ 
                    backgroundColor: '#FFF', padding: '24px', borderRadius: '12px', 
                    width: '90%', maxWidth: '500px', boxShadow: '0 10px 15px -3px rgba(0, 0, 0, 0.1)' 
                  }}>
                    <h4 style={{ marginBottom: '8px', fontSize: '1.25rem', fontWeight: 600 }}>Catat Limbah Dapur / Bahan Baku</h4>
                    <p style={{ fontSize: '0.875rem', color: '#6B7280', marginBottom: '20px' }}>Gunakan form ini khusus untuk mencatat limbah yang bukan berasal dari produk etalase (misal: telur pecah, adonan tumpah).</p>
                    <div style={{ display: 'flex', flexDirection: 'column', gap: '16px', marginBottom: '24px' }}>
                      <div>
                        <label style={{ display: 'block', fontSize: '0.875rem', marginBottom: '6px', fontWeight: 500, color: '#374151' }}>Nama Barang/Bahan</label>
                        <input 
                          type="text" 
                          value={wasteForm.food_name}
                          onChange={(e) => setWasteForm({...wasteForm, food_name: e.target.value})}
                          style={{ width: '100%', padding: '10px', borderRadius: '8px', border: '1px solid #D1D5DB', fontSize: '0.95rem' }}
                          placeholder="Cth: Telur Ayam, Adonan Roti"
                        />
                      </div>
                      <div>
                        <label style={{ display: 'block', fontSize: '0.875rem', marginBottom: '6px', fontWeight: 500, color: '#374151' }}>Kategori</label>
                        <select 
                          value={wasteForm.category}
                          onChange={(e) => setWasteForm({...wasteForm, category: e.target.value})}
                          style={{ width: '100%', padding: '10px', borderRadius: '8px', border: '1px solid #D1D5DB', fontSize: '0.95rem' }}
                        >
                          <option value="Bahan Baku">Bahan Baku</option>
                          <option value="Makanan Siap Saji">Makanan Siap Saji</option>
                          <option value="Kue & Jajanan">Kue & Jajanan</option>
                          <option value="Roti & Pastry">Roti & Pastry</option>
                          <option value="Sayur & Buah">Sayur & Buah</option>
                        </select>
                      </div>
                      <div>
                        <label style={{ display: 'block', fontSize: '0.875rem', marginBottom: '6px', fontWeight: 500, color: '#374151' }}>Estimasi Berat (kg)</label>
                        <input 
                          type="number" 
                          step="0.1"
                          value={wasteForm.estimated_weight}
                          onChange={(e) => setWasteForm({...wasteForm, estimated_weight: e.target.value})}
                          style={{ width: '100%', padding: '10px', borderRadius: '8px', border: '1px solid #D1D5DB', fontSize: '0.95rem' }}
                          placeholder="Cth: 0.5"
                        />
                      </div>
                      <div>
                        <label style={{ display: 'block', fontSize: '0.875rem', marginBottom: '6px', fontWeight: 500, color: '#374151' }}>Alasan</label>
                        <textarea 
                          value={wasteForm.reason}
                          onChange={(e) => setWasteForm({...wasteForm, reason: e.target.value})}
                          style={{ width: '100%', padding: '10px', borderRadius: '8px', border: '1px solid #D1D5DB', fontSize: '0.95rem', minHeight: '80px', resize: 'vertical' }}
                          placeholder="Cth: Jatuh tersenggol, salah takaran air"
                        />
                      </div>
                    </div>
                    <div style={{ display: 'flex', gap: '12px', justifyContent: 'flex-end' }}>
                      <button 
                        onClick={() => setShowWasteForm(false)}
                        style={{ padding: '10px 18px', backgroundColor: '#F3F4F6', color: '#374151', border: '1px solid #D1D5DB', borderRadius: '8px', cursor: 'pointer', fontWeight: 600, fontSize: '0.9rem' }}>
                        Batal
                      </button>
                      <button 
                        onClick={async () => {
                          setWasteLoading(true);
                          try {
                            await createWasteLog({
                              umkm_id: getUser()?.id || 1,
                              food_name: wasteForm.food_name,
                              category: wasteForm.category,
                              estimated_weight: parseFloat(wasteForm.estimated_weight) || 0,
                              reason: "Manual: " + wasteForm.reason,
                            });
                            const data = await fetchWasteLogs(getUser()?.id || 1);
                            setWasteLogs(data);
                            setShowWasteForm(false);
                            setWasteForm({ food_name: "", category: "Bahan Baku", estimated_weight: "", reason: "" });
                          } catch (e) {
                            alert(e.message);
                          } finally {
                            setWasteLoading(false);
                          }
                        }}
                        disabled={wasteLoading}
                        style={{ padding: '10px 18px', backgroundColor: '#10B981', color: '#FFF', border: 'none', borderRadius: '8px', cursor: 'pointer', fontWeight: 600, fontSize: '0.9rem', opacity: wasteLoading ? 0.7 : 1 }}>
                        {wasteLoading ? "Menyimpan..." : "Simpan Catatan"}
                      </button>
                    </div>
                  </div>
                </div>
              )}

              <div style={{ overflowX: 'auto' }}>
                <table style={{ width: '100%', borderCollapse: 'collapse', textAlign: 'left' }}>
                  <thead>
                    <tr style={{ borderBottom: '2px solid #E5E7EB', color: '#6B7280', fontSize: '0.875rem' }}>
                      <th style={{ padding: '12px 16px' }}>Tanggal</th>
                      <th style={{ padding: '12px 16px' }}>Makanan</th>
                      <th style={{ padding: '12px 16px' }}>Kategori</th>
                      <th style={{ padding: '12px 16px' }}>Berat (kg)</th>
                      <th style={{ padding: '12px 16px' }}>Alasan</th>
                    </tr>
                  </thead>
                  <tbody>
                    {wasteLogs.length > 0 ? (
                      wasteLogs.map((log) => (
                        <tr key={log.id} style={{ borderBottom: '1px solid #E5E7EB' }}>
                          <td style={{ padding: '12px 16px', fontSize: '0.875rem' }}>{new Date(log.created_at).toLocaleDateString('id-ID')}</td>
                          <td style={{ padding: '12px 16px', fontWeight: 500, fontSize: '0.875rem' }}>{log.food_name}</td>
                          <td style={{ padding: '12px 16px', fontSize: '0.875rem', color: '#6B7280' }}>{log.category}</td>
                          <td style={{ padding: '12px 16px', fontSize: '0.875rem' }}>{log.estimated_weight}</td>
                          <td style={{ padding: '12px 16px', fontSize: '0.875rem', color: '#EF4444' }}>{log.reason}</td>
                        </tr>
                      ))
                    ) : (
                      <tr>
                        <td colSpan="5" style={{ padding: '20px', textAlign: 'center', color: '#6B7280', fontSize: '0.875rem' }}>
                          Belum ada catatan Waste Log.
                        </td>
                      </tr>
                    )}
                  </tbody>
                </table>
              </div>
            </div>
          </div>
        );

      case "Customer":
        return (
          <div className="grid-2">
            <div className="grid-2">
              <div className="card"><h3 style={{ fontSize: '0.75rem', color: '#6B7280' }}>Jumlah Customer</h3><div style={{ fontSize: '1.5rem', fontWeight: 700 }}>{customers.total}</div><div style={{ fontSize: '0.7rem', color: '#9CA3AF' }}>Semua waktu</div></div>
              <div className="card"><h3 style={{ fontSize: '0.75rem', color: '#6B7280' }}>Customer Baru</h3><div style={{ fontSize: '1.5rem', fontWeight: 700, color: '#10B981' }}>{customers.new}</div><div style={{ fontSize: '0.7rem', color: '#9CA3AF' }}>Pembelian pertama · {periodLabel}</div></div>
              <div className="card"><h3 style={{ fontSize: '0.75rem', color: '#6B7280' }}>Customer Aktif</h3><div style={{ fontSize: '1.5rem', fontWeight: 700 }}>{customers.active}</div><div style={{ fontSize: '0.7rem', color: '#9CA3AF' }}>Membeli · {periodLabel}</div></div>
              <div className="card"><h3 style={{ fontSize: '0.75rem', color: '#6B7280' }}>Repeat Customer</h3><div style={{ fontSize: '1.5rem', fontWeight: 700, color: '#3B82F6' }}>{customers.repeat}</div><div style={{ fontSize: '0.7rem', color: '#9CA3AF' }}>≥ 2 pesanan, semua waktu</div></div>
              <div className="card"><h3 style={{ fontSize: '0.75rem', color: '#6B7280' }}>Rating Rata-rata</h3><div style={{ fontSize: '1.5rem', fontWeight: 700, display: 'flex', alignItems: 'center', gap: '5px' }}>{insightData ? (insightData.review_count > 0 ? insightData.avg_rating.toFixed(1) : '—') : '—'} <Star size={16} color="#F59E0B" fill="#F59E0B" /></div></div>
              <div className="card"><h3 style={{ fontSize: '0.75rem', color: '#6B7280' }}>Jumlah Ulasan</h3><div style={{ fontSize: '1.5rem', fontWeight: 700 }}>{insightData ? insightData.review_count.toLocaleString('id-ID') : '0'}</div></div>
            </div>
            <div className="card">
              <h3 style={{ marginBottom: '10px' }}>Rasio Repeat Customer vs Sekali Beli</h3>
              {customerData.length === 0 ? (
                <div style={{ ...emptyText, textAlign: 'center', padding: '80px 0' }}>Belum ada customer dengan pesanan terverifikasi.</div>
              ) : (
                <div style={{ height: '200px' }}>
                  <ResponsiveContainer width="100%" height="100%">
                    <PieChart>
                      <Pie data={customerData} cx="50%" cy="50%" innerRadius={60} outerRadius={80} paddingAngle={5} dataKey="value">
                        {customerData.map((entry, index) => <Cell key={`cell-${index}`} fill={COLORS[index % COLORS.length]} />)}
                      </Pie>
                      <Tooltip />
                      <Legend />
                    </PieChart>
                  </ResponsiveContainer>
                </div>
              )}
            </div>
          </div>
        );

      case "Sustainability":
        return (
          <div className="grid-2">
            <div className="card" style={{ display: 'flex', alignItems: 'center', gap: '20px' }}>
              <div style={{ width: '60px', height: '60px', backgroundColor: '#ECFDF5', color: '#10B981', borderRadius: '50%', display: 'flex', alignItems: 'center', justifyContent: 'center' }}><Package size={30} /></div>
              <div>
                <h3 style={{ fontSize: '0.875rem', color: '#6B7280', marginBottom: '5px' }}>Total Makanan Terselamatkan</h3>
                <div style={{ fontSize: '2rem', fontWeight: 700 }}>{totals.units.toLocaleString('id-ID')} porsi</div>
                <div style={{ fontSize: '0.75rem', color: '#6B7280' }}>{fmtKg(rescuedKg)} terverifikasi · {periodLabel}</div>
              </div>
            </div>
            <div className="card" style={{ display: 'flex', alignItems: 'center', gap: '20px' }}>
              <div style={{ width: '60px', height: '60px', backgroundColor: '#F3F4F6', color: '#9CA3AF', borderRadius: '50%', display: 'flex', alignItems: 'center', justifyContent: 'center' }}><Leaf size={30} /></div>
              <div>
                <h3 style={{ fontSize: '0.875rem', color: '#6B7280', marginBottom: '5px' }}>Estimasi Pengurangan Emisi Karbon</h3>
                <div style={{ fontSize: '2rem', fontWeight: 700, color: '#9CA3AF' }}>—</div>
                <div style={{ fontSize: '0.75rem', color: '#6B7280' }}>Belum ada data: faktor emisi belum ditetapkan</div>
              </div>
            </div>
            <div className="card" style={{ gridColumn: '1 / -1' }}>
              <h3 style={{ marginBottom: '15px' }}>Sustainability Score</h3>
              <p style={{ fontSize: '0.875rem', color: '#6B7280', margin: 0 }}>Belum ada data. Rumus skor keberlanjutan belum ditetapkan, jadi skor belum ditampilkan.</p>
            </div>
          </div>
        );

      case "Visualisasi":
        return (
          <div style={{ display: 'flex', flexDirection: 'column', gap: '20px' }}>
            <div className="card">
              <h3 style={{ marginBottom: '15px' }}>Grafik Pendapatan Harian (30 Hari Terakhir)</h3>
              <div style={{ height: '250px' }}>
                {hasSalesChart ? (
                  <ResponsiveContainer width="100%" height="100%">
                    <AreaChart data={salesChart} margin={{ top: 10, right: 0, left: -20, bottom: 0 }}>
                      <defs>
                        <linearGradient id="colorSales" x1="0" y1="0" x2="0" y2="1">
                          <stop offset="5%" stopColor="#10B981" stopOpacity={0.3}/>
                          <stop offset="95%" stopColor="#10B981" stopOpacity={0}/>
                        </linearGradient>
                      </defs>
                      <XAxis dataKey="name" axisLine={false} tickLine={false} tick={{fontSize: 10, fill: '#6B7280'}} />
                      <YAxis axisLine={false} tickLine={false} tick={{fontSize: 10, fill: '#6B7280'}} />
                      <Tooltip formatter={(value) => formatRupiah(value)} />
                      <Area type="monotone" dataKey="value" stroke="#10B981" strokeWidth={3} fillOpacity={1} fill="url(#colorSales)" />
                    </AreaChart>
                  </ResponsiveContainer>
                ) : (
                  <div style={{ ...emptyText, textAlign: 'center', paddingTop: '100px' }}>Belum ada penjualan terverifikasi dalam 30 hari terakhir.</div>
                )}
              </div>
            </div>

            <div className="card">
              <h3 style={{ marginBottom: '15px' }}>Grafik Makanan Terselamatkan vs Food Waste (kg, 6 Minggu Terakhir)</h3>
              <div style={{ height: '250px' }}>
                {hasWasteChart ? (
                  <ResponsiveContainer width="100%" height="100%">
                    <BarChart data={wasteChart} margin={{ top: 10, right: 0, left: -25, bottom: 0 }}>
                      <XAxis dataKey="name" axisLine={false} tickLine={false} tick={{fontSize: 10, fill: '#6B7280'}} />
                      <YAxis axisLine={false} tickLine={false} tick={{fontSize: 10, fill: '#6B7280'}} />
                      <Tooltip cursor={{fill: '#F3F4F6'}} formatter={(value) => `${value} kg`} />
                      <Legend />
                      <Bar dataKey="terselamatkan" name="Terselamatkan (Terjual)" fill="#10B981" radius={[4, 4, 0, 0]} barSize={20} />
                      <Bar dataKey="limbah" name="Food Waste (Waste Log)" fill="#EF4444" radius={[4, 4, 0, 0]} barSize={20} />
                    </BarChart>
                  </ResponsiveContainer>
                ) : (
                  <div style={{ ...emptyText, textAlign: 'center', paddingTop: '100px' }}>Belum ada data terselamatkan maupun Waste Log dalam 6 minggu terakhir.</div>
                )}
              </div>
            </div>
          </div>
        );

      default:
        return null;
    }
  };

  // Insight diturunkan dari Waste Log, produk, dan pesanan nyata (tanpa angka karangan).
  const wasteByCategory = new Map();
  const wasteByFood = new Map();
  for (const l of wasteLogs) {
    const kg = Number(l.estimated_weight) || 0;
    wasteByCategory.set(l.category || "Lainnya", (wasteByCategory.get(l.category || "Lainnya") || 0) + kg);
    wasteByFood.set(l.food_name || "-", (wasteByFood.get(l.food_name || "-") || 0) + kg);
  }
  const wasteTotalKg = wasteLogKg(wasteLogs);
  const topOf = (m) => [...m].sort((a, b) => b[1] - a[1])[0] || null;
  const topWasteCategory = topOf(wasteByCategory);
  const topWasteFood = topOf(wasteByFood);
  const urgentProducts = activeProducts.filter((p) => p.stock > 0 && p.score > 0 && p.score < 30).sort((a, b) => a.score - b.score).slice(0, 3);
  const topCategory = categoryShare(orders)[0] || null;
  const peak = peakOrderHour(orders);
  const allCustomers = customerStats(orders);
  const repeatShare = allCustomers.total > 0 ? Math.round((allCustomers.repeat / allCustomers.total) * 100) : null;
  const pad2 = (n) => String(n).padStart(2, "0");

  const renderInsightContent = () => {
    switch(insightTab) {
      case "Evaluasi Stok":
        return (
          <div className="grid-2">
            <div className="card">
              <h3 style={{ marginBottom: '20px' }}>Evaluasi Stok (Berdasarkan Waste Log)</h3>
              {topWasteFood ? (
                <RecommendationCard type="warning" icon={<TrendingDown size={20} />} title={`Limbah terbanyak: ${topWasteFood[0]}`} description={`${fmtKg(topWasteFood[1])} dari total ${fmtKg(wasteTotalKg)} yang tercatat di Waste Log. Evaluasi jumlah produksinya.`} actionText="Lihat Riwayat Log" onClick={() => { setView("Analitik"); setActiveTab("Food Waste"); }} />
              ) : (
                <div style={emptyText}>Belum ada catatan Waste Log untuk dievaluasi.</div>
              )}
            </div>
            <div className="card">
              <h3 style={{ marginBottom: '20px' }}>Evaluasi Kategori</h3>
              {topWasteCategory && wasteTotalKg > 0 ? (
                <RecommendationCard type="critical" icon={<AlertTriangle size={20} />} title={`Kategori ${topWasteCategory[0]}`} description={`Menyumbang ${Math.round((topWasteCategory[1] / wasteTotalKg) * 100)}% berat Waste Log Anda (${fmtKg(topWasteCategory[1])}).`} />
              ) : (
                <div style={emptyText}>Belum ada catatan Waste Log untuk dievaluasi.</div>
              )}
            </div>
          </div>
        );

      case "Performa Listing":
        return (
          <div className="card">
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '20px' }}>
              <h3 style={{ margin: 0 }}>Analitik Pelacakan & Konversi</h3>
              <Badge type="info">Semua Waktu</Badge>
            </div>
            <div style={{ overflowX: 'auto' }}>
              <table style={{ width: '100%', borderCollapse: 'collapse', textAlign: 'left' }}>
                <thead>
                  <tr style={{ borderBottom: '2px solid #E5E7EB', color: '#6B7280', fontSize: '0.875rem' }}>
                    <th style={{ padding: '12px 16px' }}>Produk</th>
                    <th style={{ padding: '12px 16px' }}>Views</th>
                    <th style={{ padding: '12px 16px' }}>CTR</th>
                    <th style={{ padding: '12px 16px' }}>Conv. Rate</th>
                    <th style={{ padding: '12px 16px' }}>Terjual</th>
                    <th style={{ padding: '12px 16px' }}>Sisa Stok</th>
                    <th style={{ padding: '12px 16px' }}>Sell Through</th>
                  </tr>
                </thead>
                <tbody>
                  {listingMetrics.length > 0 ? (
                    listingMetrics.map((item) => (
                      <tr key={item.product_id} style={{ borderBottom: '1px solid #E5E7EB' }}>
                        <td style={{ padding: '12px 16px', fontWeight: 500, fontSize: '0.875rem' }}>{item.name}</td>
                        <td style={{ padding: '12px 16px', fontSize: '0.875rem', color: '#9CA3AF' }}>—</td>
                        <td style={{ padding: '12px 16px', fontSize: '0.875rem', color: '#9CA3AF' }}>—</td>
                        <td style={{ padding: '12px 16px', fontSize: '0.875rem', color: '#9CA3AF' }}>—</td>
                        <td style={{ padding: '12px 16px', fontSize: '0.875rem' }}>{item.units_sold}</td>
                        <td style={{ padding: '12px 16px', fontSize: '0.875rem', color: '#EF4444' }}>{item.stock_left}</td>
                        <td style={{ padding: '12px 16px', fontSize: '0.875rem', fontWeight: 600 }}>{(item.sell_through * 100).toFixed(0)}%</td>
                      </tr>
                    ))
                  ) : (
                    <tr><td colSpan="7" style={{ padding: '20px', textAlign: 'center', color: '#6B7280' }}>Data belum tersedia</td></tr>
                  )}
                </tbody>
              </table>
            </div>
            <p style={{ fontSize: '0.75rem', color: '#6B7280', margin: '12px 0 0 0' }}>Views, CTR, dan Conv. Rate belum dilacak sistem, jadi ditampilkan &quot;—&quot;. Terjual & Sell Through dari pesanan terverifikasi.</p>
          </div>
        );

      case "Harga":
        return (
          <div className="card">
            <h3 style={{ marginBottom: '10px' }}>Rekomendasi Dynamic Pricing</h3>
            <p style={{ fontSize: '0.875rem', color: '#6B7280', margin: 0 }}>Belum ada rekomendasi harga manual. Harga produk dengan harga dinamis aktif sudah turun otomatis sesuai urgensi (bisa diatur per produk di Kelola Produk).</p>
          </div>
        );

      case "Produk":
        return (
          <div className="grid-2">
            <div className="card">
              <h3 style={{ marginBottom: '20px' }}>Peringatan Food Waste</h3>
              {urgentProducts.length > 0 ? urgentProducts.map((p) => (
                <RecommendationCard key={p.id} type="critical" icon={<AlertTriangle size={20} />} title={`${p.name} segera habis masa layaknya`} description={`Rescue Score ${p.score}%, sisa ${p.timer}, stok ${p.stock} porsi.`} />
              )) : (
                <div style={emptyText}>Tidak ada produk aktif dengan Rescue Score di bawah 30%.</div>
              )}
            </div>
            <div className="card">
              <h3 style={{ marginBottom: '20px' }}>Rekomendasi Kategori</h3>
              {topCategory ? (
                <RecommendationCard type="success" icon={<Package size={20} />} title={`Performa Terbaik: ${topCategory.name}`} description={`Kategori ini menyumbang ${topCategory.pct}% porsi terjual terverifikasi (${topCategory.units} porsi).`} />
              ) : (
                <div style={emptyText}>Belum ada penjualan terverifikasi.</div>
              )}
            </div>
          </div>
        );

      case "Customer": {
        const badgeColors = {
          "Aman": { bg: "#ECFDF5", text: "#10B981" },
          "Warning": { bg: "#FEF3C7", text: "#F59E0B" },
          "Gawat": { bg: "#FEE2E2", text: "#EF4444" },
          "Belum Cukup Data": { bg: "#F3F4F6", text: "#6B7280" }
        };
        const ks = insightData?.keyword_safety || { badge: "Belum Cukup Data", top_positive: [], top_negative: [] };
        const bStyle = badgeColors[ks.badge] || badgeColors["Belum Cukup Data"];

        return (
          <div className="grid-2">
            <div className="card">
              <h3 style={{ marginBottom: '20px' }}>Insight Perilaku & Loyalitas</h3>
              {peak ? (
                <RecommendationCard type="info" icon={<Clock size={20} />} title={`Jam Pemesanan Terbanyak: ${pad2(peak.hour)}.00 - ${pad2((peak.hour + 1) % 24)}.00`} description={`${peak.count} pesanan terverifikasi dibuat pada jam ini (WIB).`} />
              ) : (
                <div style={emptyText}>Belum ada pesanan terverifikasi untuk dianalisis.</div>
              )}
              {repeatShare != null && (
                <RecommendationCard type="success" icon={<Users size={20} />} title="Repeat Customer" description={`${repeatShare}% pembeli (${allCustomers.repeat} dari ${allCustomers.total}) memesan lebih dari sekali.`} />
              )}
            </div>
            <div className="card">
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '20px' }}>
                <h3 style={{ margin: 0 }}>Review Keyword Safety</h3>
                <div style={{ padding: '4px 12px', borderRadius: '12px', backgroundColor: bStyle.bg, color: bStyle.text, fontSize: '0.75rem', fontWeight: 600 }}>
                  Status: {ks.badge}
                </div>
              </div>
              <p style={{ fontSize: '0.875rem', color: '#6B7280', marginBottom: '15px' }}>
                Deteksi AI dari ulasan pelanggan dalam 30 hari terakhir.
              </p>
              
              <div style={{ marginBottom: '15px' }}>
                <h4 style={{ fontSize: '0.875rem', fontWeight: 600, color: '#10B981', marginBottom: '10px' }}>Keyword Positif Terbanyak</h4>
                <div style={{ display: 'flex', flexWrap: 'wrap', gap: '8px' }}>
                  {ks.top_positive.length > 0 ? ks.top_positive.map((kw, i) => (
                    <span key={i} style={{ padding: '4px 10px', backgroundColor: '#ECFDF5', color: '#10B981', borderRadius: '12px', fontSize: '0.75rem' }}>
                      {kw.keyword} ({kw.count})
                    </span>
                  )) : <span style={{ fontSize: '0.875rem', color: '#9CA3AF' }}>Belum ada data</span>}
                </div>
              </div>

              <div>
                <h4 style={{ fontSize: '0.875rem', fontWeight: 600, color: '#EF4444', marginBottom: '10px' }}>Peringatan Keyword (Gawat/Warning)</h4>
                <div style={{ display: 'flex', flexWrap: 'wrap', gap: '8px' }}>
                  {ks.top_negative.length > 0 ? ks.top_negative.map((kw, i) => (
                    <span key={i} style={{ padding: '4px 10px', backgroundColor: '#FEE2E2', color: '#EF4444', borderRadius: '12px', fontSize: '0.75rem' }}>
                      {kw.keyword} ({kw.count})
                    </span>
                  )) : <span style={{ fontSize: '0.875rem', color: '#9CA3AF' }}>Tidak ada masalah berat terdeteksi</span>}
                </div>
                {ks.badge === "Gawat" && (
                  <div style={{ marginTop: '15px', padding: '10px', backgroundColor: '#FEE2E2', borderRadius: '8px', borderLeft: '4px solid #EF4444', fontSize: '0.875rem', color: '#991B1B' }}>
                    <strong>Peringatan!</strong> Ditemukan banyak laporan &quot;Basi / Bau&quot; dari beberapa pelanggan. Segera periksa kualitas bahan dan kurangi porsi harian!
                  </div>
                )}
              </div>
            </div>
          </div>
        );
      }



      case "Sustainability":
        return (
          <div className="grid-sidebar-left">
            <div className="card">
              <h3 style={{ marginBottom: '20px' }}>Target Bulanan</h3>
              <p style={{ fontSize: '0.875rem', color: '#6B7280', margin: 0 }}>Belum ada target. Fitur pengaturan target bulanan belum tersedia, jadi progres target belum bisa dihitung.</p>
            </div>
            <div className="card">
              <h3 style={{ marginBottom: '20px' }}>Rekomendasi Keberlanjutan (Eco-Insight)</h3>
              <RecommendationCard type="success" icon={<Leaf size={20} />} title="Strategi Mengurangi Food Waste" description="Gunakan sistem First In First Out (FIFO) dengan ketat di kulkas penyimpanan Anda." />
              <RecommendationCard type="info" icon={<Zap size={20} />} title="Percepat Penyelamatan Surplus Sore Hari" description="Aktifkan diskon dinamis pada produk dengan masa layak di bawah 40% agar stok cepat terserap pelanggan sebelum tutup." actionText="Kelola Produk Surplus" onClick={() => setActiveTab("Produk")} />
            </div>
          </div>
        );

      default:
        return null;
    }
  };

  const segmentBtn = (label, active, onClick) => (
    <button
      key={label}
      onClick={onClick}
      style={{
        padding: '8px 22px',
        cursor: 'pointer',
        border: 'none',
        borderRadius: '9999px',
        fontSize: '0.875rem',
        fontWeight: active ? 700 : 500,
        backgroundColor: active ? '#10B981' : 'transparent',
        color: active ? '#FFFFFF' : '#6B7280',
        transition: 'all 0.2s ease',
        whiteSpace: 'nowrap',
      }}
    >
      {label}
    </button>
  );

  const subTabs = view === "Analitik" ? ANALITIK_TABS : INSIGHT_TABS;
  const currentSubTab = view === "Analitik" ? activeTab : insightTab;
  const setCurrentSubTab = view === "Analitik" ? setActiveTab : setInsightTab;

  return (
    <>
      <TopHeader
        title="Analitik & Insight"
        subtitle="Pusat data performa bisnis dan rekomendasi cerdas berbasis AI dalam satu tempat."
      >
        {view === "Analitik" ? (
          <div style={{ display: 'flex', gap: '10px' }}>
            <div style={{ position: 'relative' }}>
              <button onClick={() => { setShowDateDropdown(!showDateDropdown); setShowExportDropdown(false); }} style={{ display: 'flex', alignItems: 'center', gap: '5px', padding: '8px 15px', borderRadius: '20px', border: '1px solid #D1D5DB', background: 'white', cursor: 'pointer', fontSize: '0.875rem' }}>
                <Calendar size={16} /> {periodLabel}
              </button>
              {showDateDropdown && (
                <div style={{ position: 'absolute', top: '100%', right: 0, marginTop: '5px', background: 'white', border: '1px solid #D1D5DB', borderRadius: '8px', padding: '10px', zIndex: 10, minWidth: '150px', boxShadow: '0 4px 6px rgba(0,0,0,0.1)' }}>
                  {periodOptions.map(o => (
                    <div key={o.key} style={{ padding: '5px', cursor: 'pointer', color: period === o.key ? '#10B981' : 'inherit' }} onClick={() => { setPeriod(o.key); setShowDateDropdown(false); }}>{o.label}</div>
                  ))}
                </div>
              )}
            </div>
            <div style={{ position: 'relative' }}>
              <button onClick={() => { setShowExportDropdown(!showExportDropdown); setShowDateDropdown(false); }} style={{ display: 'flex', alignItems: 'center', gap: '5px', padding: '8px 15px', borderRadius: '20px', border: '1px solid #D1D5DB', background: 'white', cursor: 'pointer', fontSize: '0.875rem' }}>
                <Download size={16} /> Export Data
              </button>
              {showExportDropdown && (
                <div style={{ position: 'absolute', top: '100%', right: 0, marginTop: '5px', background: 'white', border: '1px solid #D1D5DB', borderRadius: '8px', padding: '10px', zIndex: 10, minWidth: '150px', boxShadow: '0 4px 6px rgba(0,0,0,0.1)' }}>
                  <div style={{ padding: '5px', cursor: 'pointer' }} onClick={() => { alert('Mengunduh Laporan PDF...'); setShowExportDropdown(false); }}>Export as PDF</div>
                  <div style={{ padding: '5px', cursor: 'pointer' }} onClick={() => { alert('Mengunduh Laporan CSV...'); setShowExportDropdown(false); }}>Export as CSV</div>
                  <div style={{ padding: '5px', cursor: 'pointer' }} onClick={() => { alert('Mengunduh Laporan Excel...'); setShowExportDropdown(false); }}>Export as Excel</div>
                </div>
              )}
            </div>
          </div>
        ) : (
          <div style={{ display: 'flex', gap: '10px' }}>
            <Badge type="info" customStyle={{ padding: '8px 12px', fontSize: '0.875rem' }}><Lightbulb size={16} style={{marginRight: '5px'}}/> {loadedAt ? `Dimuat: ${loadedAt.toLocaleTimeString('id-ID', { hour: '2-digit', minute: '2-digit' })}` : 'Memuat data...'}</Badge>
          </div>
        )}
      </TopHeader>

      <div className="content-area">
        {/* Section switch: Analitik vs Insight (gabungan satu menu) */}
        <div style={{ display: 'inline-flex', backgroundColor: '#F3F4F6', borderRadius: '9999px', padding: '4px', gap: '4px', marginBottom: '20px' }}>
          {segmentBtn("Analitik", view === "Analitik", () => setView("Analitik"))}
          {segmentBtn("Insight", view === "Insight", () => setView("Insight"))}
        </div>

        {/* Sub-tab navigation untuk section aktif */}
        <div style={{ overflowX: 'auto', marginBottom: '25px', paddingBottom: '5px' }}>
          <div style={{
            display: 'inline-flex',
            backgroundColor: '#FFFFFF',
            border: '1px solid #E5E7EB',
            borderRadius: '9999px',
            padding: '4px',
            gap: '4px'
          }}>
            {subTabs.map(tab => (
              <div
                key={tab}
                onClick={() => setCurrentSubTab(tab)}
                style={{
                  padding: '8px 25px',
                  cursor: 'pointer',
                  borderRadius: '9999px',
                  fontSize: '0.875rem',
                  fontWeight: currentSubTab === tab ? 600 : 500,
                  backgroundColor: currentSubTab === tab ? '#ECFDF5' : 'transparent',
                  color: currentSubTab === tab ? '#10B981' : '#6B7280',
                  transition: 'all 0.2s ease',
                  whiteSpace: 'nowrap'
                }}
              >
                {tab}
              </div>
            ))}
          </div>
        </div>

        {/* AI Insight Operasional (tampil di atas sub-tab Insight) */}
        {view === "Insight" && insightData?.ai_insight?.summary && (
          <div className="card" style={{ marginBottom: '20px' }}>
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '12px', flexWrap: 'wrap', gap: '10px' }}>
              <div>
                <h3 style={{ margin: 0 }}>AI Insight Operasional</h3>
                <div style={{ fontSize: '0.75rem', color: '#6B7280', marginTop: '4px' }}>
                  Ringkasan cerdas dari data order terverifikasi, rating, dan keamanan ulasan ML #1.
                </div>
              </div>
              <Badge type={insightData.ai_insight.source === 'llm' ? 'success' : 'info'}>
                {insightData.ai_insight.source === 'llm'
                  ? `Hybrid LLM (${insightData.ai_insight.model || 'Groq'})`
                  : insightData.source === 'api'
                    ? 'Fallback Deterministik'
                    : 'Data Demo'}
              </Badge>
            </div>

            <div style={{ display: 'flex', flexWrap: 'wrap', gap: '8px', marginBottom: '14px' }}>
              <span style={{ fontSize: '0.75rem', fontWeight: 600, padding: '4px 10px', borderRadius: '9999px', backgroundColor: '#F3F4F6', color: '#374151' }}>
                Pendapatan: {formatRupiah(insightData.total_revenue)}
              </span>
              <span style={{ fontSize: '0.75rem', fontWeight: 600, padding: '4px 10px', borderRadius: '9999px', backgroundColor: '#F3F4F6', color: '#374151' }}>
                Porsi Terjual: {insightData.total_units}
              </span>
              <span style={{ fontSize: '0.75rem', fontWeight: 600, padding: '4px 10px', borderRadius: '9999px', backgroundColor: '#F3F4F6', color: '#374151' }}>
                Rating: {insightData.review_count > 0 ? insightData.avg_rating.toFixed(1) : '—'} ({insightData.review_count} ulasan)
              </span>
              <span style={{ fontSize: '0.75rem', fontWeight: 600, padding: '4px 10px', borderRadius: '9999px', backgroundColor: '#ECFDF5', color: '#047857' }}>
                Keamanan ML #1: {insightData.keyword_safety?.badge || 'Belum Cukup Data'}
              </span>
            </div>

            <p style={{ fontSize: '0.9rem', color: '#1F2937', lineHeight: 1.55, margin: '0 0 12px 0' }}>
              {insightData.ai_insight.summary}
            </p>
            {Array.isArray(insightData.ai_insight.recommendations) && insightData.ai_insight.recommendations.length > 0 && (
              <ul style={{ margin: 0, paddingLeft: '18px', display: 'flex', flexDirection: 'column', gap: '6px', fontSize: '0.85rem', color: '#374151' }}>
                {insightData.ai_insight.recommendations.map((rec, idx) => (
                  <li key={idx}>{rec}</li>
                ))}
              </ul>
            )}
          </div>
        )}

        {/* Dynamic Content */}
        {view === "Analitik" ? renderAnalitikContent() : renderInsightContent()}
      </div>
    </>
  );
}
