"use client";

import { useState, useEffect } from "react";
import { useRouter } from "next/navigation";
import Link from "next/link";
import { AreaChart, Area, XAxis, Tooltip, ResponsiveContainer, PieChart, Pie, Cell } from "recharts";
import { TrendingUp, ShoppingBag, Package, FileText, BarChart2, Plus, Users, MessageSquare, ShieldCheck, Award, Leaf } from "lucide-react";

import TopHeader from "@/components/organisms/TopHeader";
import SummaryCard from "@/components/molecules/SummaryCard";
import Badge from "@/components/atoms/Badge";
import { useUmkm } from '@/context/UmkmContext';
import { useAuthGuard } from '@/lib/useAuthGuard';
import { getUser } from '@/lib/auth';
import { apiGet } from '@/lib/api';
import { umkmLocationComplete } from '@/lib/umkmLocation';

import { fetchUmkmInsight } from "@/lib/analytics";
import { fetchUMKMProducts } from "@/lib/products";
import { fetchUMKMOrders } from "@/lib/orders";
import {
  dailyRevenue, salesTotals, trendPercent, categoryShare, onDay, inMonth,
  jakartaDayKey, jakartaMonthKey, previousMonthKey, formatJakartaDate, dayLabel,
} from "@/lib/umkmStats";

const COLORS = ['#10B981', '#34D399', '#6EE7B7', '#A7F3D0', '#D1D5DB'];
const ACTIVE_ORDER_STATUSES = ["Menunggu Pembayaran", "Diproses", "Siap Diambil"];
const LOW_STOCK = 5; // sama dengan kartu "Hampir Habis" di /produk
const RANGES = [7, 30, 90];

// Badge tren hanya bila persentase dihitung dari data nyata (pembanding > 0).
const trendProps = (pct, label) => (pct == null ? {} : { trend: `${pct > 0 ? '+' : ''}${pct}%`, trendLabel: label, trendUp: pct >= 0 });

const emptyText = { fontSize: '0.875rem', color: '#6B7280', textAlign: 'center', padding: '30px 10px' };

export default function DashboardPage() {
  const router = useRouter();
  const { umkmData } = useUmkm();
  const { loading: authLoading } = useAuthGuard(['UMKM'], { checkVerification: true });
  const [now] = useState(() => new Date());
  const [orders, setOrders] = useState([]);
  const [products, setProducts] = useState([]);
  const [range, setRange] = useState(7);
  const [redistReport, setRedistReport] = useState(null);
  const [insight, setInsight] = useState(null);
  const [missingLocation, setMissingLocation] = useState(false);

  useEffect(() => {
    async function loadDashboardData() {
      try {
        const umkmId = getUser()?.id || 1;
        const [insightRes, productList, orderList, reportRes] = await Promise.all([
          fetchUmkmInsight(umkmId),
          fetchUMKMProducts(umkmId).catch(() => []),
          fetchUMKMOrders().catch(() => []),
          apiGet('/redistribution/report').catch(() => null),
        ]);

        // Profil tanpa kota/titik tidak lolos gate kota rekomendasi AC-MFR.
        apiGet('/me').then((res) => {
          const p = res?.data?.umkm_profile;
          setMissingLocation(Boolean(p) && !umkmLocationComplete(p));
        }).catch(() => {});

        setInsight(insightRes);
        setOrders(orderList);
        setProducts(productList);

        if (reportRes?.success && reportRes?.data) {
          setRedistReport(reportRes.data);
        }
      } catch (err) {
        console.error("Dashboard data load error:", err);
      }
    }
    loadDashboardData();
  }, []);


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

  if (authLoading) return null;

  // Semua angka dari order & produk asli UMKM login (penjualan terverifikasi, pendapatan = Σ subtotal).
  const today = jakartaDayKey(now);
  const yesterday = jakartaDayKey(now.getTime() - 86400000);
  const month = jakartaMonthKey(now);
  const salesToday = salesTotals(orders, onDay(today)).revenue;
  const salesYesterday = salesTotals(orders, onDay(yesterday)).revenue;
  const monthRevenue = salesTotals(orders, inMonth(month)).revenue;
  const lastMonthRevenue = salesTotals(orders, inMonth(previousMonthKey(month))).revenue;
  const activeOrders = orders.filter((o) => ACTIVE_ORDER_STATUSES.includes(o.status));
  const activeProducts = products.filter((p) => p.status === "Aktif");
  const lowStock = activeProducts.filter((p) => p.stock > 0 && p.stock < LOW_STOCK).sort((a, b) => a.stock - b.stock);
  const spark7 = dailyRevenue(orders, 7, now);
  const chartData = dailyRevenue(orders, range, now).map((d) => ({ name: dayLabel(d.date, range === 7), value: d.value }));
  const hasSalesInRange = chartData.some((d) => d.value > 0);
  const categoryData = categoryShare(orders);

  return (
    <>
      <TopHeader title={`Halo, ${umkmData?.umkm_profiles?.business_name} 👋`} subtitle={formatJakartaDate(now)} />

      <div className="content-area">
        {missingLocation && (
          <div role="status" style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: '12px', padding: '14px 18px', marginBottom: '20px', borderRadius: '12px', background: '#FFFBEB', border: '1px solid #F59E0B', color: '#92400E', fontSize: '14px' }}>
            <span>Lengkapi lokasi toko agar produkmu muncul di rekomendasi</span>
            <Link href="/profil?tab=informasi" style={{ fontWeight: 700, color: '#92400E', whiteSpace: 'nowrap' }}>Lengkapi lokasi →</Link>
          </div>
        )}
        {/* KPI Cards */}
        <div className="grid-4" style={{ marginBottom: '25px' }}>
          <SummaryCard 
            title="Total Penjualan Hari Ini" 
            value={formatRupiah(salesToday)} 
            icon={<TrendingUp size={20} color="#046C4E" />} 
            {...trendProps(trendPercent(salesToday, salesYesterday), "vs kemarin")}
            chartData={spark7}
          />
          <SummaryCard 
            title="Pesanan Aktif" 
            value={`${activeOrders.length} pesanan`} 
            icon={<ShoppingBag size={20} color="#1E429F" />} 
          />
          <SummaryCard 
            title="Produk Aktif" 
            value={`${activeProducts.length} produk`} 
            icon={<Package size={20} color="#B43403" />} 
          />
          <SummaryCard 
            title="Pendapatan Bulan Ini" 
            value={formatRupiah(monthRevenue)} 
            icon={<TrendingUp size={20} color="#6366F1" />} 
            {...trendProps(trendPercent(monthRevenue, lastMonthRevenue), "vs bulan lalu")}
          />
        </div>

        {/* Charts & Categories */}
        <div className="grid-sidebar-right" style={{ marginBottom: '25px' }}>
          <div className="card">
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '20px' }}>
              <div>
                <h3 style={{ marginBottom: '5px' }}>Grafik Penjualan</h3>
                <p style={{ color: '#6B7280', fontSize: '0.875rem' }}>Pendapatan harian (pesanan selesai terverifikasi) {umkmData?.umkm_profiles?.business_name}</p>
              </div>
              <div style={{ display: 'flex', gap: '10px' }}>
                {RANGES.map((r) => (
                  <button key={r} type="button" aria-pressed={range === r} onClick={() => setRange(r)} style={{ background: 'none', border: 'none', padding: 0, cursor: 'pointer' }}>
                    <Badge status={range === r ? "Aktif" : "Draft"} customStyle={{ borderRadius: '20px' }}>{r} Hari</Badge>
                  </button>
                ))}
              </div>
            </div>
            <div style={{ height: '250px' }}>
              {hasSalesInRange ? (
                <ResponsiveContainer width="100%" height="100%">
                  <AreaChart data={chartData} margin={{ top: 10, right: 10, left: -20, bottom: 0 }}>
                    <defs>
                      <linearGradient id="colorValue" x1="0" y1="0" x2="0" y2="1">
                        <stop offset="5%" stopColor="#10B981" stopOpacity={0.3}/>
                        <stop offset="95%" stopColor="#10B981" stopOpacity={0}/>
                      </linearGradient>
                    </defs>
                    <XAxis dataKey="name" axisLine={false} tickLine={false} tick={{fontSize: 12, fill: '#6B7280'}} />
                    <Tooltip formatter={(value) => formatRupiah(value)} />
                    <Area type="monotone" dataKey="value" stroke="#10B981" strokeWidth={3} fillOpacity={1} fill="url(#colorValue)" />
                  </AreaChart>
                </ResponsiveContainer>
              ) : (
                <div style={{ ...emptyText, paddingTop: '100px' }}>Belum ada penjualan terverifikasi dalam {range} hari terakhir.</div>
              )}
            </div>
          </div>

          <div className="card">
            <h3 style={{ marginBottom: '5px' }}>Kategori Terlaris</h3>
            <p style={{ color: '#6B7280', fontSize: '0.875rem', marginBottom: '20px' }}>Distribusi porsi terjual per kategori produk</p>
            {categoryData.length === 0 ? (
              <div style={emptyText}>Belum ada penjualan terverifikasi.</div>
            ) : (
              <>
                <div style={{ height: '150px' }}>
                  <ResponsiveContainer width="100%" height="100%">
                    <PieChart>
                      <Pie
                        data={categoryData}
                        innerRadius={50}
                        outerRadius={70}
                        paddingAngle={5}
                        dataKey="units"
                      >
                        {categoryData.map((entry, index) => (
                          <Cell key={`cell-${index}`} fill={COLORS[index % COLORS.length]} />
                        ))}
                      </Pie>
                      <Tooltip formatter={(value) => `${value} porsi`} />
                    </PieChart>
                  </ResponsiveContainer>
                </div>
                <ul style={{ listStyle: 'none', padding: 0, margin: '15px 0 0 0', fontSize: '0.875rem' }}>
                  {categoryData.map((item, index) => (
                    <li key={item.name} style={{ display: 'flex', justifyContent: 'space-between', marginBottom: '8px' }}>
                      <span style={{ display: 'flex', alignItems: 'center' }}>
                        <span style={{ width: '8px', height: '8px', borderRadius: '50%', backgroundColor: COLORS[index % COLORS.length], marginRight: '8px' }}></span>
                        {item.name}
                      </span>
                      <span style={{ fontWeight: 600 }}>{item.pct}%</span>
                    </li>
                  ))}
                </ul>
              </>
            )}
          </div>
        </div>

        {/* Pesanan Aktif & Inventori Hampir Habis */}
        <div className="grid-sidebar-right">
          <div className="card">
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '20px' }}>
              <h3 style={{ margin: 0 }}>Pesanan Aktif</h3>
              <button className="btn-secondary" onClick={() => router.push('/pesanan')} style={{ padding: '6px 12px', fontSize: '0.875rem', cursor: 'pointer' }}>Lihat Semua →</button>
            </div>
            <table className="table" style={{ fontSize: '0.875rem' }}>
              <thead>
                <tr>
                  <th>No. Pesanan</th>
                  <th>Pelanggan</th>
                  <th>Status</th>
                  <th>Jam Pickup</th>
                  <th>Aksi</th>
                </tr>
              </thead>
              <tbody>
                {activeOrders.slice(0, 5).map((o) => (
                  <tr key={o.id}>
                    <td style={{ fontWeight: 600, color: '#10B981' }}>#{o.id}</td>
                    <td>{o.customer}</td>
                    <td><Badge status={o.status} /></td>
                    <td>{o.pickupLabel?.time || '-'}</td>
                    <td><button className="btn-secondary" onClick={() => router.push('/pesanan')} style={{ padding: '4px 8px', fontSize: '0.75rem' }}>Detail</button></td>
                  </tr>
                ))}
                {activeOrders.length === 0 && (
                  <tr><td colSpan={5} style={emptyText}>Tidak ada pesanan aktif.</td></tr>
                )}
              </tbody>
            </table>
          </div>

          <div className="card">
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '20px' }}>
              <h3 style={{ margin: 0 }}>Inventori — Hampir Habis</h3>
              <button className="btn-primary" onClick={() => router.push('/produk')} style={{ padding: '6px 12px', fontSize: '0.875rem', display: 'flex', alignItems: 'center', gap: '5px', cursor: 'pointer' }}><Plus size={16}/> Tambah Produk</button>
            </div>
            
            <div style={{ display: 'flex', flexDirection: 'column', gap: '15px' }}>
              {lowStock.length === 0 && (
                <div style={emptyText}>Tidak ada produk aktif dengan stok di bawah {LOW_STOCK} porsi.</div>
              )}
              {lowStock.slice(0, 3).map((item, idx, shown) => {
                const critical = item.stock <= 2;
                return (
                  <div key={item.id} style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', paddingBottom: '15px', borderBottom: idx !== shown.length - 1 ? '1px solid #E5E7EB' : 'none' }}>
                    <div style={{ display: 'flex', alignItems: 'center', gap: '10px' }}>
                      <div style={{ width: '40px', height: '40px', backgroundColor: '#F3F4F6', borderRadius: '8px' }}></div>
                      <div>
                        <div style={{ fontWeight: 600, fontSize: '0.875rem' }}>{item.name}</div>
                        <div style={{ fontSize: '0.75rem', color: '#6B7280' }}>Sisa stok: {item.stock} porsi</div>
                      </div>
                    </div>
                    <div style={{ textAlign: 'right', display: 'flex', alignItems: 'center', gap: '15px' }}>
                      <div>
                        <div style={{ fontWeight: 600, fontSize: '0.875rem', color: critical ? '#EF4444' : '#F59E0B' }}>{item.timer}</div>
                        <div style={{ fontSize: '0.65rem', color: '#6B7280' }}>Rescue Timer</div>
                      </div>
                      <Badge type={critical ? 'critical' : 'warning'}>{critical ? 'Kritis' : 'Hampir Habis'}</Badge>
                    </div>
                  </div>
                );
              })}
            </div>
          </div>
        </div>

        {/* Laporan Redistribusi Verified-Gram (Algoritma 1: C1–C7) */}
        <div className="card" style={{ marginTop: '20px' }}>
          <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '20px', flexWrap: 'wrap', gap: '10px' }}>
            <div>
              <h3 style={{ margin: 0 }}>Laporan Redistribusi Verified-Gram</h3>
              <div style={{ fontSize: '0.75rem', color: '#6B7280', marginTop: '4px' }}>
                Hanya pesanan berbayar yang telah melalui verifikasi kode pickup (C1–C7) yang dihitung ke berat terverifikasi.
              </div>
            </div>
            <Badge type="success">Evidence-Gated (L3)</Badge>
          </div>
          <div className="grid-4">
            <div style={{ padding: '15px', backgroundColor: '#F0FDF4', borderRadius: '10px', border: '1px solid #DCFCE7' }}>
              <div style={{ width: '32px', height: '32px', borderRadius: '8px', backgroundColor: '#DCFCE7', display: 'flex', alignItems: 'center', justifyContent: 'center', color: '#16A34A', marginBottom: '10px' }}>
                <Package size={18} />
              </div>
              <div style={{ fontSize: '1.25rem', fontWeight: 700, color: '#111827' }}>
                {(redistReport?.verified_weight_grams ?? 0).toLocaleString('id-ID')} g
              </div>
              <div style={{ fontSize: '0.75rem', color: '#4B5563', marginBottom: '5px' }}>Berat Terverifikasi (Wd)</div>
              <div style={{ fontSize: '0.75rem', color: '#16A34A', fontWeight: 600 }}>
                {((redistReport?.verified_weight_kg ?? 0)).toFixed(2)} kg terdistribusi
              </div>
            </div>
            
            <div style={{ padding: '15px', backgroundColor: '#FFFBEB', borderRadius: '10px', border: '1px solid #FEF3C7' }}>
              <div style={{ width: '32px', height: '32px', borderRadius: '8px', backgroundColor: '#FEF3C7', display: 'flex', alignItems: 'center', justifyContent: 'center', color: '#D97706', marginBottom: '10px' }}>
                <Leaf size={18} />
              </div>
              <div style={{ fontSize: '1.25rem', fontWeight: 700, color: '#111827' }}>
                {(redistReport?.phantom_rescue_grams ?? 0).toLocaleString('id-ID')} g
              </div>
              <div style={{ fontSize: '0.75rem', color: '#4B5563', marginBottom: '5px' }}>Belum Terverifikasi (Wc − Wd)</div>
              <div style={{ fontSize: '0.75rem', color: '#D97706', fontWeight: 600 }}>
                {redistReport?.obr_percent != null ? `OBR +${redistReport.obr_percent.toFixed(2)}%` : 'OBR —'}
              </div>
            </div>

            <div style={{ padding: '15px', backgroundColor: '#EFF6FF', borderRadius: '10px', border: '1px solid #DBEAFE' }}>
              <div style={{ width: '32px', height: '32px', borderRadius: '8px', backgroundColor: '#DBEAFE', display: 'flex', alignItems: 'center', justifyContent: 'center', color: '#2563EB', marginBottom: '10px' }}>
                <ShieldCheck size={18} />
              </div>
              <div style={{ fontSize: '1.25rem', fontWeight: 700, color: '#111827' }}>
                {redistReport?.eligible_count ?? 0} / {redistReport?.claimed_count ?? 0}
              </div>
              <div style={{ fontSize: '0.75rem', color: '#4B5563', marginBottom: '5px' }}>Cakupan Bukti (EC = |E|/|C|)</div>
              <div style={{ fontSize: '0.75rem', color: '#2563EB', fontWeight: 600 }}>
                {redistReport?.ec != null ? `${(redistReport.ec * 100).toFixed(1)}% terverifikasi` : 'Belum ada pesanan berbayar'}
              </div>
            </div>

            <div style={{ padding: '15px', backgroundColor: '#F5F3FF', borderRadius: '10px', border: '1px solid #EDE9FE' }}>
              <div style={{ width: '32px', height: '32px', borderRadius: '8px', backgroundColor: '#EDE9FE', display: 'flex', alignItems: 'center', justifyContent: 'center', color: '#7C3AED', marginBottom: '10px' }}>
                <Users size={18} />
              </div>
              <div style={{ fontSize: '1.25rem', fontWeight: 700, color: '#111827' }}>
                {redistReport?.eligible_portions ?? 0} porsi
              </div>
              <div style={{ fontSize: '0.75rem', color: '#4B5563', marginBottom: '5px' }}>Porsi Terverifikasi</div>
              <div style={{ fontSize: '0.75rem', color: '#7C3AED', fontWeight: 600 }}>
                Dari {redistReport?.total_count ?? 0} total pesanan
              </div>
            </div>
          </div>
          
          {/* Audit Trail Ringkas per Pesanan */}
          <div style={{ marginTop: '20px', border: '1px solid #E5E7EB', borderRadius: '10px', overflowX: 'auto' }}>
            <table style={{ width: '100%', borderCollapse: 'collapse', fontSize: '0.8rem' }}>
              <thead>
                <tr style={{ backgroundColor: '#F9FAFB', textAlign: 'left', color: '#4B5563' }}>
                  <th style={{ padding: '10px 12px' }}>Order</th>
                  <th style={{ padding: '10px 12px' }}>Produk</th>
                  <th style={{ padding: '10px 12px' }}>Snapshot × Qty</th>
                  <th style={{ padding: '10px 12px' }}>Status</th>
                  <th style={{ padding: '10px 12px' }}>Kelayakan (C1–C7)</th>
                  <th style={{ padding: '10px 12px', textAlign: 'right' }}>Kontribusi</th>
                </tr>
              </thead>
              <tbody>
                {(redistReport?.items || []).slice(0, 8).map((item) => (
                  <tr key={item.order_id} style={{ borderTop: '1px solid #F3F4F6' }}>
                    <td style={{ padding: '10px 12px', fontWeight: 600 }}>#{item.order_id}</td>
                    <td style={{ padding: '10px 12px' }}>{item.product_name || `Produk #${item.product_id}`}</td>
                    <td style={{ padding: '10px 12px' }}>{item.weight_per_portion_snapshot} g × {item.quantity}</td>
                    <td style={{ padding: '10px 12px' }}>{item.status} ({item.payment_status})</td>
                    <td style={{ padding: '10px 12px' }}>
                      {item.eligible ? (
                        <span style={{ color: '#16A34A', fontWeight: 600 }}>ELIGIBLE</span>
                      ) : (
                        <span style={{ color: '#DC2626' }}>{(item.failed_conditions || []).join(', ') || 'Ditolak'}</span>
                      )}
                    </td>
                    <td style={{ padding: '10px 12px', textAlign: 'right', fontWeight: 600 }}>
                      {item.weight_contribution_grams.toLocaleString('id-ID')} g
                    </td>
                  </tr>
                ))}
                {(!redistReport?.items || redistReport.items.length === 0) && (
                  <tr>
                    <td colSpan={6} style={{ padding: '16px', textAlign: 'center', color: '#6B7280' }}>
                      Belum ada rekaman pesanan untuk diaudit.
                    </td>
                  </tr>
                )}
              </tbody>
            </table>
          </div>
        </div>

        {/* AI Insight Operasional (Hybrid LLM + Metrik DB Terverifikasi) */}
        {insight?.ai_insight?.summary && (
          <div className="card" style={{ marginTop: '20px' }}>
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '12px', flexWrap: 'wrap', gap: '10px' }}>
              <div>
                <h3 style={{ margin: 0 }}>AI Insight Operasional</h3>
                <div style={{ fontSize: '0.75rem', color: '#6B7280', marginTop: '4px' }}>
                  Ringkasan performa berbasis metrik DB terverifikasi & keamanan ulasan ML #1.
                </div>
              </div>
              <Badge type={insight.ai_insight.source === 'llm' ? 'success' : 'info'}>
                {insight.ai_insight.source === 'llm'
                  ? `Hybrid LLM (${insight.ai_insight.model || 'Groq'})`
                  : insight.source === 'api'
                    ? 'Analisis Deterministik'
                    : 'Data Demo'}
              </Badge>
            </div>
            <p style={{ fontSize: '0.9rem', color: '#1F2937', lineHeight: 1.55, margin: '0 0 12px 0' }}>
              {insight.ai_insight.summary}
            </p>
            {Array.isArray(insight.ai_insight.recommendations) && insight.ai_insight.recommendations.length > 0 && (
              <ul style={{ margin: 0, paddingLeft: '18px', display: 'flex', flexDirection: 'column', gap: '6px', fontSize: '0.85rem', color: '#374151' }}>
                {insight.ai_insight.recommendations.map((rec, idx) => (
                  <li key={idx}>{rec}</li>
                ))}
              </ul>
            )}
          </div>
        )}

        {/* Reputasi & Aksi Cepat */}
        <div className="grid-sidebar-right" style={{ marginTop: '20px' }}>
          <div className="card">
            <h3 style={{ marginBottom: '20px' }}>Reputasi Toko</h3>
            <div className="grid-3" style={{ marginBottom: '20px' }}>
              <div>
                <div style={{ fontSize: '1.5rem', fontWeight: 700, color: '#6B7280' }}>—</div>
                <div style={{ fontSize: '0.875rem', fontWeight: 600 }}>Food Rescue Score</div>
                <div style={{ fontSize: '0.75rem', color: '#6B7280' }}>Belum ada data</div>
                <div style={{ width: '100%', height: '4px', backgroundColor: '#E5E7EB', borderRadius: '2px', marginTop: '8px' }}></div>
              </div>
              <div>
                {(() => {
                  const ksBadge = insight?.keyword_safety?.badge || 'Belum Cukup Data';
                  const ksColor = ksBadge === 'Gawat' ? '#EF4444' : ksBadge === 'Warning' ? '#F59E0B' : ksBadge === 'Aman' ? '#10B981' : '#6B7280';
                  return (
                    <>
                      <div style={{ fontSize: '1.25rem', fontWeight: 700, color: ksColor }}>{ksBadge}</div>
                      <div style={{ fontSize: '0.875rem', fontWeight: 600 }}>Keamanan Ulasan (ML #1)</div>
                      <div style={{ fontSize: '0.75rem', color: '#6B7280' }}>Rolling 30 hari</div>
                      <div style={{ width: '100%', height: '4px', backgroundColor: '#E5E7EB', borderRadius: '2px', marginTop: '8px' }}>
                        <div style={{ width: ksBadge === 'Gawat' ? '30%' : ksBadge === 'Warning' ? '65%' : '96%', height: '100%', backgroundColor: ksColor }}></div>
                      </div>
                    </>
                  );
                })()}
              </div>
              <div>
                <div style={{ fontSize: '1.5rem', fontWeight: 700, color: '#10B981' }}>
                  {insight && insight.review_count > 0 ? insight.avg_rating.toFixed(1) : '—'}
                </div>
                <div style={{ fontSize: '0.875rem', fontWeight: 600 }}>Rating Pelanggan</div>
                <div style={{ fontSize: '0.75rem', color: '#6B7280' }}>
                  {insight ? `Dari ${insight.review_count} ulasan` : 'Memuat...'}
                </div>
                <div style={{ width: '100%', height: '4px', backgroundColor: '#E5E7EB', borderRadius: '2px', marginTop: '8px' }}>
                  <div style={{ width: `${Math.min(100, Math.round(((insight?.avg_rating || 0) / 5) * 100))}%`, height: '100%', backgroundColor: '#10B981' }}></div>
                </div>
              </div>
            </div>
            
            <div style={{ padding: '15px', backgroundColor: '#F9FAFB', border: '1px solid #E5E7EB', borderRadius: '10px', display: 'flex', alignItems: 'center', gap: '15px' }}>
              <div style={{ width: '40px', height: '40px', backgroundColor: '#E5E7EB', borderRadius: '50%', display: 'flex', alignItems: 'center', justifyContent: 'center', color: '#6B7280' }}>
                <Award size={24} />
              </div>
              <div>
                <div style={{ fontWeight: 700 }}>Badge UMKM belum tersedia</div>
                <div style={{ fontSize: '0.75rem', color: '#4B5563' }}>Program badge & level mitra belum aktif, jadi belum ada badge yang diberikan.</div>
              </div>
            </div>
          </div>

          <div className="card">
            <h3 style={{ marginBottom: '20px' }}>Aksi Cepat</h3>
            <div style={{ display: 'grid', gridTemplateColumns: 'repeat(3, 1fr)', gap: '15px' }}>
              <button onClick={() => router.push('/produk')} style={{ display: 'flex', flexDirection: 'column', alignItems: 'center', gap: '8px', background: 'none', border: '1px solid #E5E7EB', borderRadius: '10px', padding: '15px 10px', cursor: 'pointer' }}>
                <div style={{ width: '40px', height: '40px', backgroundColor: '#ECFDF5', color: '#10B981', borderRadius: '50%', display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
                  <Plus size={20} />
                </div>
                <span style={{ fontSize: '0.75rem', fontWeight: 600, color: '#374151' }}>Tambah<br/>Produk</span>
              </button>
              
              <button onClick={() => router.push('/produk')} style={{ display: 'flex', flexDirection: 'column', alignItems: 'center', gap: '8px', background: 'none', border: '1px solid #E5E7EB', borderRadius: '10px', padding: '15px 10px', cursor: 'pointer' }}>
                <div style={{ width: '40px', height: '40px', backgroundColor: '#EFF6FF', color: '#3B82F6', borderRadius: '50%', display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
                  <Package size={20} />
                </div>
                <span style={{ fontSize: '0.75rem', fontWeight: 600, color: '#374151' }}>Kelola<br/>Produk</span>
              </button>
              
              <button onClick={() => router.push('/pesanan')} style={{ display: 'flex', flexDirection: 'column', alignItems: 'center', gap: '8px', background: 'none', border: '1px solid #E5E7EB', borderRadius: '10px', padding: '15px 10px', cursor: 'pointer' }}>
                <div style={{ width: '40px', height: '40px', backgroundColor: '#FEF3C7', color: '#D97706', borderRadius: '50%', display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
                  <ShoppingBag size={20} />
                </div>
                <span style={{ fontSize: '0.75rem', fontWeight: 600, color: '#374151' }}>Daftar<br/>Pesanan</span>
              </button>
              
              <button onClick={() => router.push('/analitik')} style={{ display: 'flex', flexDirection: 'column', alignItems: 'center', gap: '8px', background: 'none', border: '1px solid #E5E7EB', borderRadius: '10px', padding: '15px 10px', cursor: 'pointer' }}>
                <div style={{ width: '40px', height: '40px', backgroundColor: '#F3E8FF', color: '#9333EA', borderRadius: '50%', display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
                  <BarChart2 size={20} />
                </div>
                <span style={{ fontSize: '0.75rem', fontWeight: 600, color: '#374151' }}>Analitik</span>
              </button>

              <button style={{ display: 'flex', flexDirection: 'column', alignItems: 'center', gap: '8px', background: 'none', border: '1px solid #E5E7EB', borderRadius: '10px', padding: '15px 10px', cursor: 'pointer' }}>
                <div style={{ width: '40px', height: '40px', backgroundColor: '#E0F2FE', color: '#0284C7', borderRadius: '50%', display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
                  <MessageSquare size={20} />
                </div>
                <span style={{ fontSize: '0.75rem', fontWeight: 600, color: '#374151' }}>Chat<br/>Pelanggan</span>
              </button>

              <button style={{ display: 'flex', flexDirection: 'column', alignItems: 'center', gap: '8px', background: 'none', border: '1px solid #E5E7EB', borderRadius: '10px', padding: '15px 10px', cursor: 'pointer' }}>
                <div style={{ width: '40px', height: '40px', backgroundColor: '#FFE4E6', color: '#E11D48', borderRadius: '50%', display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
                  <FileText size={20} />
                </div>
                <span style={{ fontSize: '0.75rem', fontWeight: 600, color: '#374151' }}>Laporan</span>
              </button>
            </div>
          </div>
        </div>
        
        {/* Target & Pencapaian */}
        <div className="card" style={{ marginTop: '20px' }}>
          <h3 style={{ marginBottom: '20px' }}>Target Bulan Ini</h3>
          <div style={emptyText}>Target bulanan belum diatur. Fitur pengaturan target belum tersedia, jadi progres target belum bisa dihitung.</div>
        </div>

      </div>
    </>
  );
}
