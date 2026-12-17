"use client";

import { useState, useEffect } from "react";
import { useAuthGuard } from "@/lib/useAuthGuard";
import { Search, Filter, Calendar, MapPin, Phone, MessageSquare, AlertTriangle, CheckCircle2, ChevronRight, Download, Package } from "lucide-react";
import TopHeader from "@/components/organisms/TopHeader";
import Badge from "@/components/atoms/Badge";
import { fetchUMKMOrders, updateOrderStatus, validatePickupCode } from "@/lib/orders";
import { jakartaDayKey, lastNDays } from "@/lib/umkmStats";

export default function PesananPage() {
  const { loading: authLoading } = useAuthGuard(['UMKM'], { checkVerification: true });
  const [orders, setOrders] = useState([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState(null);
  const [pickupCodeInput, setPickupCodeInput] = useState("");
  const [pickupError, setPickupError] = useState("");
  const [verifyingPickup, setVerifyingPickup] = useState(false);

  useEffect(() => {
    loadOrders();
  }, []);

  async function loadOrders() {
    try {
      setLoading(true);
      setError(null);
      const data = await fetchUMKMOrders();
      setOrders(data);
    } catch (err) {
      setError(err.message || "Gagal memuat pesanan");
      setOrders([]);
    } finally {
      setLoading(false);
    }
  }

  const [activeTab, setActiveTab] = useState("Pesanan Aktif");
  const [selectedOrder, setSelectedOrder] = useState(null);
  const [isModalOpen, setIsModalOpen] = useState(false);
  const [isEmergencyModalOpen, setIsEmergencyModalOpen] = useState(false);

  const [searchQuery, setSearchQuery] = useState("");
  const [filterStatus, setFilterStatus] = useState("");
  const [dateFilter, setDateFilter] = useState("Semua Waktu");
  const [now] = useState(() => new Date());
  const [showFilterDropdown, setShowFilterDropdown] = useState(false);
  const [showDateDropdown, setShowDateDropdown] = useState(false);

  // Map backend/display status ke kategori tampilan konsisten
  const mapOrderStatus = (orderOrStatus) => {
    const raw = typeof orderOrStatus === "object" && orderOrStatus
      ? (orderOrStatus.backend_status || orderOrStatus.status)
      : orderOrStatus;
    const statusMap = {
      'CREATED': 'Menunggu',
      'PAYMENT_PENDING': 'Menunggu',
      'Menunggu Pembayaran': 'Menunggu',
      'PAID': 'Diproses',
      'READY_FOR_PICKUP': 'Siap Diambil',
      'COMPLETED': 'Selesai',
      'NO_SHOW': 'No-Show',
      'Tidak Diambil': 'No-Show',
      'CANCELLED': 'Dibatalkan',
      'EXPIRED': 'Kedaluwarsa',
    };
    return statusMap[raw] || raw;
  };

  if (authLoading) {
    return <div style={{ padding: '40px', color: '#6B7280' }}>Memuat...</div>;
  }

  const formatRupiah = (number) => {
    return new Intl.NumberFormat("id-ID", {
      style: "currency",
      currency: "IDR",
      minimumFractionDigits: 0,
    }).format(number);
  };

  const openOrderDetails = (order) => {
    setSelectedOrder(order);
    setPickupCodeInput("");
    setPickupError("");
    setIsModalOpen(true);
  };

  const handleUpdateStatus = async (newBackendStatus) => {
    if (!selectedOrder) return;
    
    if (!selectedOrder.original_id) {
      alert("ID pesanan tidak valid");
      return;
    }
    
    const res = await updateOrderStatus(selectedOrder.original_id, newBackendStatus);
    
    if (res.ok) {
      await loadOrders();
      setIsModalOpen(false);
      setIsEmergencyModalOpen(false);
    } else {
      alert(res.error || "Gagal mengubah status pesanan");
    }
  };

  const handleVerifyPickup = async () => {
    if (!selectedOrder?.original_id) return;
    setPickupError("");
    setVerifyingPickup(true);
    const res = await validatePickupCode(selectedOrder.original_id, pickupCodeInput);
    setVerifyingPickup(false);

    if (res.ok) {
      const grams = res.data?.verified_weight_grams ??
        ((selectedOrder.weight_per_portion_snapshot || 0) * (selectedOrder.quantity || 1));
      alert(`Pickup terverifikasi! Berat tercatat: ${grams} g`);
      setPickupCodeInput("");
      setIsModalOpen(false);
      await loadOrders();
    } else {
      setPickupError(res.error || "Kode pickup tidak valid");
    }
  };

  // Calculate tab counts dynamically based on mapped status
  const tabCounts = {
    'Semua': orders.length,
    'Pesanan Aktif': orders.filter(o => ['Menunggu', 'Diproses', 'Siap Diambil'].includes(mapOrderStatus(o))).length,
    'Riwayat Penjualan': orders.filter(o => mapOrderStatus(o) === 'Selesai').length,
    'Riwayat Donasi': orders.filter(o => mapOrderStatus(o) === 'Didonasikan').length,
    'Dibatalkan': orders.filter(o => ['Dibatalkan', 'No-Show', 'Kedaluwarsa'].includes(mapOrderStatus(o))).length,
  };

  // Filter tanggal dari created_at pesanan, kalender Asia/Jakarta.
  const today = jakartaDayKey(now);
  const last7 = lastNDays(7, now);

  const filteredOrders = orders.filter(o => {
    const mappedStatus = mapOrderStatus(o);
    let matchesTab = true;
    if (activeTab === "Pesanan Aktif") matchesTab = ["Menunggu", "Diproses", "Siap Diambil"].includes(mappedStatus);
    if (activeTab === "Riwayat Penjualan") matchesTab = mappedStatus === "Selesai";
    if (activeTab === "Riwayat Donasi") matchesTab = mappedStatus === "Didonasikan";
    if (activeTab === "Dibatalkan") matchesTab = ["Dibatalkan", "No-Show", "Kedaluwarsa"].includes(mappedStatus);

    const matchesSearch = o.id.toLowerCase().includes(searchQuery.toLowerCase()) || o.customer.toLowerCase().includes(searchQuery.toLowerCase());
    const matchesFilter = filterStatus ? o.status === filterStatus : true;
    const day = o.created_at ? jakartaDayKey(o.created_at) : null;
    const matchesDate = dateFilter === "Hari Ini" ? day === today
      : dateFilter === "7 Hari Terakhir" ? last7.includes(day)
      : dateFilter === "Bulan Ini" ? day?.slice(0, 7) === today.slice(0, 7)
      : true;

    return matchesTab && matchesSearch && matchesFilter && matchesDate;
  });

  const statuses = [...new Set(orders.map(o => o.status))];

  return (
    <>
      <TopHeader title="Pesanan Masuk" subtitle="Kelola pesanan dari pelanggan, update status pengambilan.">
        <div style={{ display: 'flex', gap: '15px' }}>
          <div style={{ position: 'relative' }}>
            <Search size={18} style={{ position: 'absolute', left: '12px', top: '50%', transform: 'translateY(-50%)', color: '#9CA3AF' }} />
            <input type="text" placeholder="Cari ID Pesanan, Nama..." value={searchQuery} onChange={(e) => setSearchQuery(e.target.value)} style={{ padding: '8px 12px 8px 35px', borderRadius: '20px', border: '1px solid #D1D5DB', width: '250px', fontSize: '0.875rem' }} />
          </div>
          <div style={{ position: 'relative' }}>
            <button onClick={() => { setShowFilterDropdown(!showFilterDropdown); setShowDateDropdown(false); }} style={{ display: 'flex', alignItems: 'center', gap: '5px', padding: '8px 15px', borderRadius: '20px', border: '1px solid #D1D5DB', background: filterStatus ? '#ECFDF5' : 'white', color: filterStatus ? '#10B981' : 'inherit', cursor: 'pointer', fontSize: '0.875rem' }}>
              <Filter size={16} /> {filterStatus || "Filter"}
            </button>
            {showFilterDropdown && (
              <div style={{ position: 'absolute', top: '100%', right: 0, marginTop: '5px', background: 'white', border: '1px solid #D1D5DB', borderRadius: '8px', padding: '10px', zIndex: 10, minWidth: '150px', boxShadow: '0 4px 6px rgba(0,0,0,0.1)' }}>
                <div style={{ padding: '5px', cursor: 'pointer', color: !filterStatus ? '#10B981' : 'inherit' }} onClick={() => { setFilterStatus(""); setShowFilterDropdown(false); }}>Semua Status</div>
                {statuses.map(st => (
                  <div key={st} style={{ padding: '5px', cursor: 'pointer', color: filterStatus === st ? '#10B981' : 'inherit' }} onClick={() => { setFilterStatus(st); setShowFilterDropdown(false); }}>{st}</div>
                ))}
              </div>
            )}
          </div>
          <div style={{ position: 'relative' }}>
            <button onClick={() => { setShowDateDropdown(!showDateDropdown); setShowFilterDropdown(false); }} style={{ display: 'flex', alignItems: 'center', gap: '5px', padding: '8px 15px', borderRadius: '20px', border: '1px solid #D1D5DB', background: dateFilter !== "Semua Waktu" ? '#ECFDF5' : 'white', color: dateFilter !== "Semua Waktu" ? '#10B981' : 'inherit', cursor: 'pointer', fontSize: '0.875rem' }}>
              <Calendar size={16} /> {dateFilter}
            </button>
            {showDateDropdown && (
              <div style={{ position: 'absolute', top: '100%', right: 0, marginTop: '5px', background: 'white', border: '1px solid #D1D5DB', borderRadius: '8px', padding: '10px', zIndex: 10, minWidth: '150px', boxShadow: '0 4px 6px rgba(0,0,0,0.1)' }}>
                <div style={{ padding: '5px', cursor: 'pointer', color: dateFilter === 'Hari Ini' ? '#10B981' : 'inherit' }} onClick={() => { setDateFilter("Hari Ini"); setShowDateDropdown(false); }}>Hari Ini</div>
                <div style={{ padding: '5px', cursor: 'pointer', color: dateFilter === '7 Hari Terakhir' ? '#10B981' : 'inherit' }} onClick={() => { setDateFilter("7 Hari Terakhir"); setShowDateDropdown(false); }}>7 Hari Terakhir</div>
                <div style={{ padding: '5px', cursor: 'pointer', color: dateFilter === 'Bulan Ini' ? '#10B981' : 'inherit' }} onClick={() => { setDateFilter("Bulan Ini"); setShowDateDropdown(false); }}>Bulan Ini</div>
                <div style={{ padding: '5px', cursor: 'pointer', color: dateFilter === 'Semua Waktu' ? '#10B981' : 'inherit' }} onClick={() => { setDateFilter("Semua Waktu"); setShowDateDropdown(false); }}>Semua Waktu</div>
              </div>
            )}
          </div>
        </div>
      </TopHeader>

      <div className="content-area">
        
        {/* Loading State */}
        {loading && (
          <div className="card" style={{ padding: '40px', textAlign: 'center' }}>
            <div style={{ fontSize: '1rem', color: '#6B7280' }}>Memuat pesanan...</div>
          </div>
        )}

        {/* Error State */}
        {!loading && error && (
          <div className="card" style={{ padding: '40px', textAlign: 'center' }}>
            <div style={{ width: '60px', height: '60px', backgroundColor: '#FEF2F2', color: '#EF4444', borderRadius: '50%', display: 'flex', alignItems: 'center', justifyContent: 'center', margin: '0 auto 20px auto' }}>
              <AlertTriangle size={30} />
            </div>
            <h3 style={{ margin: '0 0 10px 0' }}>Tidak dapat terhubung ke server</h3>
            <p style={{ color: '#6B7280', fontSize: '0.875rem', marginBottom: '25px' }}>{error}</p>
            <button className="btn-primary" onClick={loadOrders} style={{ padding: '10px 20px' }}>Coba Lagi</button>
          </div>
        )}

        {/* Empty State */}
        {!loading && !error && orders.length === 0 && (
          <div className="card" style={{ padding: '40px', textAlign: 'center' }}>
            <div style={{ width: '60px', height: '60px', backgroundColor: '#F3F4F6', color: '#9CA3AF', borderRadius: '50%', display: 'flex', alignItems: 'center', justifyContent: 'center', margin: '0 auto 20px auto' }}>
              <Package size={30} />
            </div>
            <h3 style={{ margin: '0 0 10px 0' }}>Belum ada pesanan masuk</h3>
            <p style={{ color: '#6B7280', fontSize: '0.875rem' }}>Pesanan dari pelanggan akan muncul di sini</p>
          </div>
        )}
        
        {/* Orders Table */}
        {!loading && !error && orders.length > 0 && (
        <div className="card" style={{ padding: '0', overflow: 'hidden' }}>
          <div style={{ padding: '15px 20px', borderBottom: '1px solid #E5E7EB', display: 'flex', gap: '25px', backgroundColor: '#F9FAFB' }}>
            {['Semua', 'Pesanan Aktif', 'Riwayat Penjualan', 'Riwayat Donasi', 'Dibatalkan'].map(tab => (
              <div key={tab} onClick={() => setActiveTab(tab)} style={{ 
                cursor: 'pointer', 
                fontWeight: activeTab === tab ? 600 : 500, 
                color: activeTab === tab ? '#10B981' : '#6B7280',
                borderBottom: activeTab === tab ? '2px solid #10B981' : 'none',
                paddingBottom: '15px',
                marginBottom: '-16px',
                display: 'flex',
                alignItems: 'center',
                gap: '8px'
              }}>
                {tab}
                <span style={{ fontSize: '0.75rem', backgroundColor: activeTab === tab ? '#ECFDF5' : '#E5E7EB', color: activeTab === tab ? '#10B981' : '#4B5563', padding: '2px 8px', borderRadius: '12px' }}>
                  {tabCounts[tab] || 0}
                </span>
              </div>
            ))}
          </div>

          <div style={{ overflowX: 'auto', width: '100%' }}>
            <table className="table" style={{ fontSize: '0.875rem' }}>
            <thead>
              <tr>
                <th style={{ paddingLeft: '20px' }}>ID PESANAN</th>
                <th>PELANGGAN</th>
                <th>PRODUK</th>
                <th>STATUS</th>
                <th>WAKTU PICKUP</th>
                <th>TOTAL BAYAR</th>
                <th>AKSI</th>
              </tr>
            </thead>
            <tbody>
              {filteredOrders.map(order => (
                <tr key={order.id} style={{ cursor: 'pointer' }} onClick={() => openOrderDetails(order)}>
                  <td style={{ paddingLeft: '20px', fontWeight: 600, color: '#10B981' }}>#{order.id}</td>
                  <td>
                    <div style={{ fontWeight: 600 }}>{order.customer}</div>
                  </td>
                  <td style={{ color: '#4B5563' }}>
                    {order.items.length > 1 ? `${order.items[0].name} +${order.items.length - 1} lainnya` : order.items[0].name}
                  </td>
                  <td><Badge status={order.status} /></td>
                  <td>
                    {order.pickupLabel ? (
                      <>
                        <div style={{ fontWeight: 500 }}>{order.pickupLabel.time}</div>
                        <div style={{ fontSize: '0.75rem', color: '#9CA3AF' }}>{order.pickupLabel.date}</div>
                      </>
                    ) : "-"}
                  </td>
                  <td style={{ fontWeight: 600 }}>{formatRupiah(order.total)}</td>
                  <td>
                    <button className="btn-secondary" style={{ padding: '6px 12px', fontSize: '0.75rem', display: 'flex', alignItems: 'center', gap: '5px' }} onClick={(e) => { e.stopPropagation(); openOrderDetails(order); }}>
                      Detail <ChevronRight size={14} />
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
            </table>
          </div>
        </div>
        )}

      </div>

      {/* Modal Detail Pesanan */}
      {isModalOpen && selectedOrder && (
        <div style={{ position: 'fixed', top: 0, left: 0, right: 0, bottom: 0, backgroundColor: 'rgba(0,0,0,0.5)', zIndex: 100, display: 'flex', alignItems: 'center', justifyItems: 'center', justifyContent: 'center' }}>
          <div className="card" style={{ width: '100%', maxWidth: '600px', maxHeight: '90vh', overflowY: 'auto', padding: 0 }}>
            
            <div style={{ padding: '20px', borderBottom: '1px solid #E5E7EB', display: 'flex', justifyContent: 'space-between', alignItems: 'center', backgroundColor: '#F9FAFB' }}>
              <div>
                <h3 style={{ margin: '0 0 5px 0' }}>Detail Pesanan #{selectedOrder.id}</h3>
                <div style={{ fontSize: '0.875rem', color: '#6B7280' }}>{selectedOrder.date} • {selectedOrder.time}</div>
              </div>
              <button onClick={() => setIsModalOpen(false)} style={{ background: 'none', border: 'none', fontSize: '1.5rem', cursor: 'pointer', color: '#6B7280' }}>&times;</button>
            </div>

            <div style={{ padding: '20px' }}>
              {/* Progress Flow */}
              <div style={{ display: 'flex', justifyContent: 'space-between', marginBottom: '30px', position: 'relative' }}>
                <div style={{ position: 'absolute', top: '15px', left: '30px', right: '30px', height: '2px', backgroundColor: '#E5E7EB', zIndex: 0 }}></div>
                
                {['Menunggu', 'Diproses', 'Siap Diambil', 'Selesai'].map((step, idx) => {
                  const steps = ['Menunggu', 'Diproses', 'Siap Diambil', 'Selesai'];
                  const currentIndex = steps.indexOf(selectedOrder.status);
                  const isCompleted = idx <= currentIndex;
                  const isActive = idx === currentIndex;
                  
                  return (
                    <div key={step} style={{ display: 'flex', flexDirection: 'column', alignItems: 'center', zIndex: 1, gap: '8px' }}>
                      <div style={{ width: '32px', height: '32px', borderRadius: '50%', backgroundColor: isCompleted ? '#10B981' : 'white', border: isCompleted ? 'none' : '2px solid #D1D5DB', color: 'white', display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
                        {isCompleted && <CheckCircle2 size={20} />}
                      </div>
                      <span style={{ fontSize: '0.75rem', fontWeight: isActive ? 700 : 500, color: isCompleted ? '#111827' : '#9CA3AF' }}>{step}</span>
                    </div>
                  );
                })}
              </div>

              <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '20px', marginBottom: '20px' }}>
                <div style={{ padding: '15px', border: '1px solid #E5E7EB', borderRadius: '8px' }}>
                  <h4 style={{ margin: '0 0 10px 0', fontSize: '0.875rem', color: '#6B7280' }}>Informasi Pelanggan</h4>
                  <div style={{ fontWeight: 600, fontSize: '1rem', marginBottom: '5px' }}>{selectedOrder.customer}</div>
                  <div style={{ display: 'flex', alignItems: 'center', gap: '5px', fontSize: '0.875rem', color: '#4B5563', marginBottom: '10px' }}><Phone size={14} /> {selectedOrder.phone}</div>
                  <div style={{ display: 'flex', gap: '10px' }}>
                    <button style={{ flex: 1, padding: '6px', border: '1px solid #10B981', color: '#10B981', backgroundColor: '#ECFDF5', borderRadius: '6px', fontSize: '0.75rem', fontWeight: 600, display: 'flex', justifyContent: 'center', alignItems: 'center', gap: '5px', cursor: 'pointer' }}><MessageSquare size={14} /> Chat</button>
                    <button style={{ flex: 1, padding: '6px', border: '1px solid #3B82F6', color: '#3B82F6', backgroundColor: '#EFF6FF', borderRadius: '6px', fontSize: '0.75rem', fontWeight: 600, display: 'flex', justifyContent: 'center', alignItems: 'center', gap: '5px', cursor: 'pointer' }}><Phone size={14} /> Hubungi</button>
                  </div>
                </div>

                <div style={{ padding: '15px', border: '1px solid #E5E7EB', borderRadius: '8px' }}>
                  <h4 style={{ margin: '0 0 10px 0', fontSize: '0.875rem', color: '#6B7280' }}>Informasi Pengambilan</h4>
                  <div style={{ display: 'flex', alignItems: 'center', gap: '10px', marginBottom: '10px' }}>
                    <div style={{ width: '32px', height: '32px', borderRadius: '50%', backgroundColor: '#FEF3C7', color: '#D97706', display: 'flex', alignItems: 'center', justifyItems: 'center', justifyContent: 'center' }}><MapPin size={16} /></div>
                    <div>
                      <div style={{ fontSize: '0.75rem', color: '#6B7280' }}>Metode</div>
                      <div style={{ fontWeight: 600, fontSize: '0.875rem' }}>Self-Pickup (Ambil Sendiri)</div>
                    </div>
                  </div>
                  <div style={{ display: 'flex', alignItems: 'center', gap: '10px' }}>
                    <div style={{ width: '32px', height: '32px', borderRadius: '50%', backgroundColor: '#E0F2FE', color: '#0284C7', display: 'flex', alignItems: 'center', justifyItems: 'center', justifyContent: 'center' }}><Package size={16} /></div>
                    <div>
                      <div style={{ fontSize: '0.75rem', color: '#6B7280' }}>Waktu Estimasi</div>
                      <div style={{ fontWeight: 600, fontSize: '0.875rem' }}>{selectedOrder.time}</div>
                    </div>
                  </div>
                </div>
              </div>

              <div style={{ padding: '15px', border: '1px solid #E5E7EB', borderRadius: '8px', marginBottom: '20px' }}>
                <h4 style={{ margin: '0 0 15px 0', fontSize: '0.875rem', color: '#6B7280' }}>Rincian Pesanan</h4>
                {selectedOrder.items.map((item, idx) => (
                  <div key={idx} style={{ display: 'flex', justifyContent: 'space-between', marginBottom: '10px', paddingBottom: '10px', borderBottom: idx !== selectedOrder.items.length - 1 ? '1px dashed #E5E7EB' : 'none' }}>
                    <div style={{ display: 'flex', gap: '10px' }}>
                      <div style={{ fontWeight: 600 }}>{item.qty}x</div>
                      <div>
                        <div style={{ fontWeight: 600 }}>{item.name}</div>
                        <div style={{ fontSize: '0.75rem', color: '#6B7280' }}>{formatRupiah(item.price)} / item</div>
                      </div>
                    </div>
                    <div style={{ fontWeight: 600 }}>{formatRupiah(item.price * item.qty)}</div>
                  </div>
                ))}
                
                <div style={{ borderTop: '1px solid #E5E7EB', paddingTop: '15px', marginTop: '5px' }}>
                  <div style={{ display: 'flex', justifyContent: 'space-between', marginBottom: '5px', fontSize: '0.875rem', color: '#4B5563' }}>
                    <span>Subtotal</span>
                    <span>{formatRupiah(selectedOrder.subtotal)}</span>
                  </div>
                  <div style={{ display: 'flex', justifyContent: 'space-between', marginBottom: '5px', fontSize: '0.875rem', color: '#4B5563' }}>
                    <span>Biaya Platform</span>
                    <span>{formatRupiah(selectedOrder.service_fee)}</span>
                  </div>
                  <div style={{ display: 'flex', justifyContent: 'space-between', marginBottom: '5px', fontSize: '0.875rem', color: '#4B5563' }}>
                    <span>Snapshot Berat Redistribusi</span>
                    <span style={{ fontWeight: 600 }}>
                      {selectedOrder.weight_per_portion_snapshot > 0
                        ? `${selectedOrder.weight_per_portion_snapshot} g × ${selectedOrder.quantity || 1} = ${selectedOrder.weight_per_portion_snapshot * (selectedOrder.quantity || 1)} g`
                        : '—'}
                    </span>
                  </div>
                  <div style={{ display: 'flex', justifyContent: 'space-between', marginTop: '10px', paddingTop: '10px', borderTop: '1px dashed #E5E7EB' }}>
                    <span style={{ fontWeight: 600, fontSize: '1rem' }}>Total Pembayaran</span>
                    <span style={{ fontWeight: 700, fontSize: '1.25rem', color: '#10B981' }}>{formatRupiah(selectedOrder.total)}</span>
                  </div>
                  <div style={{ textAlign: 'right', fontSize: '0.75rem', color: '#6B7280', marginTop: '5px' }}>
                    Dibayar dengan <strong style={{ color: '#374151' }}>{selectedOrder.payment}</strong>
                  </div>
                </div>
              </div>

              {/* Verifikasi Kode Pickup (wajib untuk READY_FOR_PICKUP -> COMPLETED) */}
              {selectedOrder.backend_status === "READY_FOR_PICKUP" && (
                <div style={{ padding: '15px', border: '1px solid #A7F3D0', backgroundColor: '#ECFDF5', borderRadius: '8px', marginBottom: '15px' }}>
                  <div style={{ fontWeight: 600, fontSize: '0.875rem', color: '#065F46', marginBottom: '6px' }}>
                    Verifikasi Kode Pickup Pelanggan
                  </div>
                  <p style={{ fontSize: '0.75rem', color: '#047857', margin: '0 0 10px 0' }}>
                    Minta 8 karakter kode pickup dari pelanggan saat serah-terima fisik agar berat redistribusi tercatat sebagai verified-gram.
                  </p>
                  <div style={{ display: 'flex', gap: '10px' }}>
                    <input
                      type="text"
                      value={pickupCodeInput}
                      onChange={(e) => { setPickupCodeInput(e.target.value.toUpperCase()); setPickupError(""); }}
                      placeholder="Masukkan kode pickup (cth: ABC12345)"
                      style={{ flex: 1, padding: '10px 12px', borderRadius: '8px', border: '1px solid #10B981', fontFamily: 'monospace', fontWeight: 600, letterSpacing: '1px', textTransform: 'uppercase' }}
                    />
                    <button
                      className="btn-primary"
                      disabled={verifyingPickup}
                      onClick={handleVerifyPickup}
                      style={{ padding: '10px 18px', whiteSpace: 'nowrap' }}
                    >
                      {verifyingPickup ? "Memverifikasi..." : "Verifikasi & Selesai"}
                    </button>
                  </div>
                  {pickupError && (
                    <div style={{ color: '#DC2626', fontSize: '0.75rem', marginTop: '8px', fontWeight: 500 }}>
                      {pickupError}
                    </div>
                  )}
                </div>
              )}

              {/* Action Buttons */}
              {selectedOrder.status !== "Selesai" && selectedOrder.status !== "Dibatalkan" && (
                <div style={{ display: 'flex', gap: '15px' }}>
                  {selectedOrder.backend_status === "PAID" && (
                    <button className="btn-primary" onClick={() => handleUpdateStatus("READY_FOR_PICKUP")} style={{ flex: 1, padding: '12px' }}>
                      Siapkan Pesanan
                    </button>
                  )}
                  
                  {/* Tombol emergency hanya untuk status aktif */}
                  {["PAID", "READY_FOR_PICKUP"].includes(selectedOrder.backend_status) && (
                    <button onClick={() => setIsEmergencyModalOpen(true)} style={{ padding: '12px 20px', border: '1px solid #EF4444', color: '#EF4444', backgroundColor: 'white', borderRadius: '8px', fontWeight: 600, cursor: 'pointer', display: 'flex', alignItems: 'center', gap: '5px' }}>
                      <AlertTriangle size={18} /> Tandai No-Show
                    </button>
                  )}
                </div>
              )}
              {selectedOrder.status === "Selesai" && (
                <button className="btn-secondary" style={{ width: '100%', padding: '12px', display: 'flex', justifyContent: 'center', alignItems: 'center', gap: '8px' }}>
                  <Download size={18} /> Download Invoice
                </button>
              )}
            </div>
          </div>
        </div>
      )}

      {/* Emergency Modal (No-Show) */}
      {isEmergencyModalOpen && (
        <div style={{ position: 'fixed', top: 0, left: 0, right: 0, bottom: 0, backgroundColor: 'rgba(0,0,0,0.6)', zIndex: 110, display: 'flex', alignItems: 'center', justifyItems: 'center', justifyContent: 'center' }}>
          <div className="card" style={{ width: '100%', maxWidth: '450px', textAlign: 'center', padding: '30px' }}>
            <div style={{ width: '60px', height: '60px', backgroundColor: '#FEF2F2', color: '#EF4444', borderRadius: '50%', display: 'flex', alignItems: 'center', justifyItems: 'center', justifyContent: 'center', margin: '0 auto 20px auto' }}>
              <AlertTriangle size={30} />
            </div>
            <h3 style={{ margin: '0 0 10px 0' }}>Pelanggan Tidak Datang (No-Show)?</h3>
            <p style={{ color: '#4B5563', fontSize: '0.875rem', marginBottom: '25px', lineHeight: '1.5' }}>
              Pesanan yang ditandai <strong>NO_SHOW</strong> tidak akan dihitung sebagai berat redistribusi terverifikasi (mencegah <em>phantom rescue</em>).
            </p>
            
            <div style={{ display: 'flex', flexDirection: 'column', gap: '10px' }}>
              <button className="btn-primary" onClick={() => handleUpdateStatus("NO_SHOW")} style={{ padding: '12px', width: '100%', backgroundColor: '#EF4444', borderColor: '#EF4444' }}>
                Konfirmasi No-Show
              </button>
              <button onClick={() => setIsEmergencyModalOpen(false)} style={{ padding: '12px', width: '100%', background: 'none', border: 'none', color: '#6B7280', fontWeight: 600, cursor: 'pointer', marginTop: '10px' }}>
                Tutup
              </button>
            </div>
          </div>
        </div>
      )}
    </>
  );
}
