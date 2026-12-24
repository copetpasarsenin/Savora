"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { useAuthGuard } from "@/lib/useAuthGuard";
import {
  Clock3,
  Leaf,
  Package,
  PiggyBank,
  ShieldAlert,
  ShieldCheck,
  Star,
  Weight,
  X,
} from "lucide-react";
import { computeImpactSummary } from "@/lib/impact";
import { useCart } from "@/lib/CartContext";
import { apiGet } from "@/lib/api";
import { getUser, logout } from "@/lib/auth";
import { REVIEW_KEYWORD_OPTIONS, orderReviewStatus, submitReview } from "@/lib/reviews";
import SavePlateNavbar from "@/components/navbar/SavePlateNavbar";

// ── Data demo lokal (fallback tanpa backend) ──────────────────────────────
// 3-4 order contoh: campuran Completed & Paid, termasuk service fee 5%.

const DEMO_ORDERS = [
  {
    id: "ORD-20260721-001",
    product_name: "Nasi Campur Bali Spesial",
    vendor: "Warung Bu Ratih",
    quantity: 2,
    weight_per_portion_snapshot: 350,
    original_price: 25000,
    rescue_price: 12000,
    subtotal: 24000,
    service_fee: 1200,
    total_price: 25200,
    status: "Completed",
    payment_status: "PAID",
    created_at: "2026-07-21T12:30:00+07:00",
    completed_at: "2026-07-21T13:15:00+07:00",
  },
  {
    id: "ORD-20260721-002",
    product_name: "Pastry Cokelat Almond",
    vendor: "Sweet Corner Patisserie",
    quantity: 1,
    weight_per_portion_snapshot: 250,
    original_price: 35000,
    rescue_price: 18000,
    subtotal: 18000,
    service_fee: 900,
    total_price: 18900,
    status: "Completed",
    payment_status: "PAID",
    created_at: "2026-07-20T15:00:00+07:00",
    completed_at: "2026-07-20T16:20:00+07:00",
  },
  {
    id: "ORD-20260722-003",
    product_name: "Paket Gorengan Campur",
    vendor: "Kios Mbak Sari",
    quantity: 3,
    weight_per_portion_snapshot: 300,
    original_price: 15000,
    rescue_price: 6000,
    subtotal: 18000,
    service_fee: 900,
    total_price: 18900,
    status: "Paid",
    payment_status: "PAID",
    created_at: "2026-07-22T09:45:00+07:00",
    completed_at: null,
  },
  {
    id: "ORD-20260719-004",
    product_name: "Roti Sourdough Artisan",
    vendor: "Roti Kayu Bakery",
    quantity: 1,
    weight_per_portion_snapshot: 450,
    original_price: 45000,
    rescue_price: 22000,
    subtotal: 22000,
    service_fee: 1100,
    total_price: 23100,
    status: "Completed",
    payment_status: "PAID",
    created_at: "2026-07-19T11:00:00+07:00",
    completed_at: "2026-07-19T12:40:00+07:00",
  },
];

// ── Fetch helper ──────────────────────────────────────────────────────────

async function fetchOrders() {
  try {
    const data = await apiGet('/orders');

    if (data === null) {
      return { orders: [], source: "api" };
    }

    if (!Array.isArray(data)) throw new Error("Respons orders tidak valid");

    // Normalisasi field dari backend ke format yang dipakai UI
    const normalized = data.map(order => ({
      id: order.id || "—",
      product_id: order.product?.id ?? order.product_id ?? null,
      product_name: order.product?.name || "—",
      vendor: "—", // UMKM name belum di-preload dari backend, fallback dulu
      umkm_name: "—",
      quantity: order.quantity ?? "—",
      weight_per_portion_snapshot: Number(order.weight_per_portion_snapshot ?? 0),
      original_price: order.product?.original_price || 0,
      rescue_price: order.unit_price ?? order.product?.rescue_price ?? 0, // harga dibayar (F7); order lama: harga produk
      subtotal: order.subtotal || 0,
      service_fee: order.service_fee || 0,
      total_price: order.total_price || 0,
      status: order.status || "—",
      payment_status: order.payment_status || "",
      pickup_code: order.pickup_code || null,
      created_at: order.created_at || null,
      completed_at: order.completed_at || null,
      review: order.review || null,
    }));

    return { orders: normalized, source: "api" };
  } catch {
    return { orders: DEMO_ORDERS, source: "fallback" };
  }
}

// ── Format helpers ────────────────────────────────────────────────────────

function formatRupiah(value) {
  return new Intl.NumberFormat("id-ID", {
    style: "currency",
    currency: "IDR",
    maximumFractionDigits: 0,
  }).format(value);
}

function formatDate(iso) {
  if (!iso) return "—";
  return new Intl.DateTimeFormat("id-ID", {
    day: "numeric",
    month: "short",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  }).format(new Date(iso));
}

const STATUS_STYLES = {
  completed: { label: "Selesai", className: "is-completed" },
  paid: { label: "Dibayar", className: "is-paid" },
  ready_for_pickup: { label: "Siap Diambil", className: "is-paid" },
  "payment pending": { label: "Menunggu Bayar", className: "is-pending" },
  payment_pending: { label: "Menunggu Bayar", className: "is-pending" },
  created: { label: "Menunggu Bayar", className: "is-pending" },
  payment_failed: { label: "Gagal Bayar", className: "is-cancelled" },
  cancelled: { label: "Dibatalkan", className: "is-cancelled" },
  expired: { label: "Kedaluwarsa", className: "is-expired" },
  "no show": { label: "No Show", className: "is-cancelled" },
  no_show: { label: "No Show", className: "is-cancelled" },
};

function statusBadge(status) {
  const key = String(status || "").trim().toLowerCase();
  return STATUS_STYLES[key] || { label: status || "—", className: "" };
}

// ── Komponen halaman ──────────────────────────────────────────────────────

function ImpactCards({ impact }) {
  return (
    <section className="beranda-akun-impact" aria-labelledby="impact-title">
      <div className="beranda-akun-impact-head">
        <Leaf size={18} aria-hidden="true" color="#16a34a" />
        <h2 id="impact-title">Dampak Personal Kamu</h2>
      </div>

      <div className="beranda-akun-cards">
        <div className="beranda-akun-card">
          <span className="beranda-akun-card-icon">
            <Package size={24} aria-hidden="true" />
          </span>
          <b className="beranda-akun-card-value">{impact.totalPortions}</b>
          <span className="beranda-akun-card-label">Porsi Diselamatkan</span>
        </div>

        <div className="beranda-akun-card">
          <span className="beranda-akun-card-icon">
            <PiggyBank size={24} aria-hidden="true" />
          </span>
          <b className="beranda-akun-card-value">
            {formatRupiah(impact.totalSaved)}
          </b>
          <span className="beranda-akun-card-label">Total Hemat</span>
        </div>

        <div className="beranda-akun-card">
          <span className="beranda-akun-card-icon">
            <Weight size={24} aria-hidden="true" />
          </span>
          <b className="beranda-akun-card-value">{impact.verifiedKg} kg</b>
          <span className="beranda-akun-card-label">
            Berat Terverifikasi ({impact.totalGrams} g)
          </span>
        </div>
      </div>

      <p className="beranda-akun-disclaimer">
        Dihitung dari snapshot berat pesanan yang telah terverifikasi pickup (verified-gram).
      </p>
    </section>
  );
}

function OrderTable({ orders, reviewedMap, onOpenReview }) {
  if (orders.length === 0) {
    return (
      <div className="beranda-akun-empty">
        <b>Belum ada riwayat order.</b>
        <span>Mulai selamatkan makanan dari marketplace!</span>
      </div>
    );
  }

  return (
    <div className="beranda-akun-table-wrap">
      <table className="beranda-akun-table">
        <thead>
          <tr>
            <th>Order</th>
            <th>Produk</th>
            <th>UMKM</th>
            <th>Qty</th>
            <th>Total</th>
            <th>Status</th>
            <th>Waktu</th>
            <th>Aksi</th>
          </tr>
        </thead>
        <tbody>
          {orders.map((order) => {
            const badge = statusBadge(order.status);
            const statusKey = String(order.status || "").trim().toLowerCase();
            const isCompleted = statusKey === "completed";
            const isPaidOrReady = statusKey === "paid" || statusKey === "ready_for_pickup";
            const isPendingPay = statusKey === "payment_pending" || statusKey === "payment pending" || statusKey === "created";
            const hasNumericId = Number.isInteger(Number(order.id));
            const reviewResult = orderReviewStatus(order, reviewedMap?.[order.id]);
            return (
              <tr key={order.id}>
                <td className="beranda-akun-order-id">{order.id}</td>
                <td>{order.product_name || "—"}</td>
                <td>{order.vendor || order.umkm_name || "—"}</td>
                <td>{order.quantity ?? "—"}</td>
                <td className="beranda-akun-price">
                  {formatRupiah(order.total_price || 0)}
                </td>
                <td>
                  <span className={`beranda-akun-status ${badge.className}`}>
                    {badge.label}
                  </span>
                </td>
                <td className="beranda-akun-date">
                  {formatDate(order.completed_at || order.created_at)}
                </td>
                <td>
                  {isCompleted ? (
                    reviewResult ? (
                      <div style={{ display: "inline-flex", alignItems: "center", gap: "6px", flexWrap: "wrap" }}>
                        <span style={{ fontSize: "11px", fontWeight: 600, color: "#15803d", background: "#dcfce7", padding: "3px 8px", borderRadius: "999px" }}>
                          Sudah Diulas
                        </span>
                        {reviewResult.level && (
                          <span style={{ fontSize: "10px", fontWeight: 700, color: reviewResult.level === "GAWAT" ? "#dc2626" : reviewResult.level === "WARNING" ? "#d97706" : "#15803d", background: reviewResult.level === "GAWAT" ? "#fee2e2" : reviewResult.level === "WARNING" ? "#fef3c7" : "#f0fdf4", padding: "2px 7px", borderRadius: "999px" }}>
                            {reviewResult.level}
                          </span>
                        )}
                      </div>
                    ) : (
                      <button
                        type="button"
                        onClick={() => onOpenReview(order)}
                        style={{
                          padding: "6px 12px",
                          fontSize: "12px",
                          fontWeight: 600,
                          borderRadius: "8px",
                          border: "1px solid #16a34a",
                          background: "#f0fdf4",
                          color: "#15803d",
                          cursor: "pointer",
                          whiteSpace: "nowrap",
                        }}
                      >
                        Beri Ulasan
                      </button>
                    )
                  ) : isPaidOrReady ? (
                    <div style={{ display: "inline-flex", alignItems: "center", gap: "6px", flexWrap: "wrap" }}>
                      {order.pickup_code && (
                        <span
                          title="Kode Pickup"
                          style={{
                            fontFamily: "monospace",
                            fontSize: "12px",
                            fontWeight: 700,
                            padding: "4px 8px",
                            borderRadius: "6px",
                            background: "#f0fdf4",
                            color: "#15803d",
                            border: "1px solid #bbf7d0",
                            letterSpacing: "0.5px",
                          }}
                        >
                          {order.pickup_code}
                        </span>
                      )}
                      {hasNumericId && (
                        <Link
                          href={`/orders/${order.id}/pay`}
                          style={{
                            padding: "5px 10px",
                            fontSize: "12px",
                            fontWeight: 600,
                            borderRadius: "8px",
                            border: "1px solid #d1d5db",
                            background: "#ffffff",
                            color: "#374151",
                            textDecoration: "none",
                            whiteSpace: "nowrap",
                          }}
                        >
                          Detail
                        </Link>
                      )}
                    </div>
                  ) : isPendingPay && hasNumericId ? (
                    <Link
                      href={`/orders/${order.id}/pay`}
                      style={{
                        display: "inline-block",
                        padding: "6px 12px",
                        fontSize: "12px",
                        fontWeight: 600,
                        borderRadius: "8px",
                        border: "1px solid #d97706",
                        background: "#fffbeb",
                        color: "#b45309",
                        textDecoration: "none",
                        whiteSpace: "nowrap",
                      }}
                    >
                      Bayar
                    </Link>
                  ) : (
                    <span style={{ color: "#9ca3af" }}>—</span>
                  )}
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}

function ReviewModal({
  order,
  dataSource,
  onClose,
  onSuccess,
}) {
  const [rating, setRating] = useState(5);
  const [comment, setComment] = useState("");
  const [selectedKeywords, setSelectedKeywords] = useState([]);
  const [submitting, setSubmitting] = useState(false);
  const [errorMsg, setErrorMsg] = useState("");
  const [prediction, setPrediction] = useState(null);

  const isDemoOrder = dataSource === "fallback" || !Number.isInteger(Number(order?.id));

  const toggleKeyword = (kw) => {
    setSelectedKeywords((prev) =>
      prev.includes(kw) ? prev.filter((item) => item !== kw) : [...prev, kw],
    );
  };

  const handleSubmit = async (e) => {
    e.preventDefault();
    if (isDemoOrder) return;
    setErrorMsg("");
    setSubmitting(true);
    const res = await submitReview({
      orderId: order.id,
      rating,
      comment,
      keywords: selectedKeywords,
    });
    setSubmitting(false);

    if (!res.ok) {
      setErrorMsg(res.error || "Gagal menyimpan ulasan");
      if (String(res.error || "").toLowerCase().includes("sudah direview")) {
        onSuccess(order.id, false);
      }
      return;
    }

    setPrediction(res.prediction || { level: null });
    onSuccess(order.id, true);
  };

  const levelBadgeColor = (level) => {
    const key = String(level || "").toUpperCase();
    if (key === "GAWAT") return { bg: "#fee2e2", text: "#dc2626" };
    if (key === "WARNING") return { bg: "#fef3c7", text: "#d97706" };
    return { bg: "#dcfce7", text: "#15803d" };
  };

  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-labelledby="review-modal-title"
      style={{
        position: "fixed",
        inset: 0,
        backgroundColor: "rgba(0,0,0,0.5)",
        zIndex: 1000,
        display: "flex",
        alignItems: "center",
        justifyContent: "center",
        padding: "16px",
      }}
    >
      <div style={{ background: "#ffffff", borderRadius: "16px", width: "100%", maxWidth: "520px", maxHeight: "90vh", overflowY: "auto", padding: "24px", boxShadow: "0 20px 25px -5px rgba(0,0,0,0.1)" }}>
        <div style={{ display: "flex", justifyContent: "space-between", alignItems: "flex-start", marginBottom: "16px" }}>
          <div>
            <h3 id="review-modal-title" style={{ margin: "0 0 4px 0", fontSize: "18px", fontWeight: 700, color: "#111827" }}>
              Beri Ulasan Pesanan #{order.id}
            </h3>
            <p style={{ margin: 0, fontSize: "13px", color: "#6b7280" }}>
              {order.product_name}
            </p>
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label="Tutup modal ulasan"
            style={{ background: "none", border: "none", cursor: "pointer", color: "#6b7280", padding: "4px" }}
          >
            <X size={20} />
          </button>
        </div>

        {prediction ? (
          <div style={{ display: "flex", flexDirection: "column", gap: "14px" }}>
            <div style={{ padding: "14px", borderRadius: "12px", background: "#f0fdf4", border: "1px solid #bbf7d0" }}>
              <div style={{ display: "flex", alignItems: "center", gap: "8px", fontWeight: 700, color: "#15803d", fontSize: "14px", marginBottom: "6px" }}>
                <ShieldCheck size={18} /> {prediction.level ? "Ulasan tersimpan & dianalisis ML #1" : "Ulasan tersimpan"}
              </div>
              {prediction.level && (
                <div style={{ display: "flex", alignItems: "center", gap: "8px", flexWrap: "wrap", fontSize: "13px" }}>
                  <span>Status Keamanan:</span>
                  <span style={{
                    padding: "2px 10px",
                    borderRadius: "999px",
                    fontWeight: 700,
                    fontSize: "12px",
                    background: levelBadgeColor(prediction.level).bg,
                    color: levelBadgeColor(prediction.level).text,
                  }}>
                    {prediction.level}
                  </span>
                  {typeof prediction.confidence === "number" && (
                    <span style={{ color: "#4b5563" }}>
                      (Confidence {Math.round(prediction.confidence * 100)}%)
                    </span>
                  )}
                </div>
              )}
              {Array.isArray(prediction.top_terms) && prediction.top_terms.length > 0 && (
                <div style={{ marginTop: "8px", fontSize: "12px", color: "#374151" }}>
                  Sinyal kata terdeteksi: <strong>{prediction.top_terms.join(", ")}</strong>
                </div>
              )}
            </div>

            {prediction.llm_verification && (
              <div style={{ padding: "14px", borderRadius: "12px", background: "#fffbeb", border: "1px solid #fde68a" }}>
                <div style={{ display: "flex", alignItems: "center", gap: "8px", fontWeight: 700, color: "#92400e", fontSize: "13px", marginBottom: "6px" }}>
                  <ShieldAlert size={16} /> Verifikasi Hybrid LLM ({prediction.llm_verification.model || "Groq"})
                </div>
                <div style={{ fontSize: "12px", color: "#374151", lineHeight: 1.5 }}>
                  <div><strong>Level Terverifikasi:</strong> {prediction.llm_verification.verified_level}</div>
                  <div><strong>Alasan:</strong> {prediction.llm_verification.reason}</div>
                  <div><strong>Tindak Lanjut:</strong> {prediction.llm_verification.action}</div>
                </div>
              </div>
            )}

            <button
              type="button"
              onClick={onClose}
              style={{ width: "100%", padding: "10px 16px", borderRadius: "10px", border: "none", background: "#16a34a", color: "#ffffff", fontWeight: 600, cursor: "pointer" }}
            >
              Selesai
            </button>
          </div>
        ) : (
          <form onSubmit={handleSubmit} style={{ display: "flex", flexDirection: "column", gap: "16px" }}>
            {isDemoOrder && (
              <div style={{ padding: "10px 12px", borderRadius: "10px", background: "#fffbeb", border: "1px solid #fcd34d", fontSize: "12px", color: "#92400e" }}>
                Order demo offline tidak dapat dikirim ke backend. Nyalakan server backend dan login untuk mengirim ulasan nyata.
              </div>
            )}

            <div>
              <label style={{ display: "block", fontSize: "13px", fontWeight: 600, color: "#374151", marginBottom: "8px" }}>
                Rating Kualitas Makanan
              </label>
              <div style={{ display: "flex", gap: "8px" }}>
                {[1, 2, 3, 4, 5].map((star) => (
                  <button
                    key={star}
                    type="button"
                    onClick={() => setRating(star)}
                    aria-label={`${star} bintang`}
                    style={{
                      background: star <= rating ? "#fef3c7" : "#f9fafb",
                      border: star <= rating ? "1px solid #f59e0b" : "1px solid #e5e7eb",
                      borderRadius: "10px",
                      padding: "8px 10px",
                      cursor: "pointer",
                      display: "flex",
                      alignItems: "center",
                    }}
                  >
                    <Star size={18} fill={star <= rating ? "#f59e0b" : "none"} stroke="#f59e0b" />
                  </button>
                ))}
              </div>
            </div>

            <div>
              <label style={{ display: "block", fontSize: "13px", fontWeight: 600, color: "#374151", marginBottom: "8px" }}>
                Kata Kunci Cepat (Opsional)
              </label>
              <div style={{ display: "flex", flexWrap: "wrap", gap: "6px" }}>
                {REVIEW_KEYWORD_OPTIONS.map((kw) => {
                  const active = selectedKeywords.includes(kw);
                  return (
                    <button
                      key={kw}
                      type="button"
                      onClick={() => toggleKeyword(kw)}
                      style={{
                        padding: "5px 10px",
                        borderRadius: "999px",
                        fontSize: "12px",
                        fontWeight: active ? 600 : 500,
                        border: active ? "1px solid #16a34a" : "1px solid #d1d5db",
                        background: active ? "#dcfce7" : "#ffffff",
                        color: active ? "#15803d" : "#4b5563",
                        cursor: "pointer",
                      }}
                    >
                      {kw}
                    </button>
                  );
                })}
              </div>
            </div>

            <div>
              <label htmlFor="review-comment-input" style={{ display: "block", fontSize: "13px", fontWeight: 600, color: "#374151", marginBottom: "8px" }}>
                Komentar Ulasan
              </label>
              <textarea
                id="review-comment-input"
                value={comment}
                onChange={(e) => setComment(e.target.value)}
                rows={3}
                placeholder="Ceritakan kesegaran, rasa, atau kemasan makanan (dianalisis otomatis oleh ML #1 + Hybrid LLM)..."
                style={{
                  width: "100%",
                  padding: "10px 12px",
                  borderRadius: "10px",
                  border: "1px solid #d1d5db",
                  fontSize: "13px",
                  resize: "vertical",
                  boxSizing: "border-box",
                }}
              />
            </div>

            {errorMsg && (
              <div style={{ padding: "10px 12px", borderRadius: "10px", background: "#fef2f2", border: "1px solid #fecaca", fontSize: "12px", color: "#dc2626" }}>
                {errorMsg}
              </div>
            )}

            <div style={{ display: "flex", gap: "10px", justifyContent: "flex-end" }}>
              <button
                type="button"
                onClick={onClose}
                style={{ padding: "10px 16px", borderRadius: "10px", border: "1px solid #d1d5db", background: "#ffffff", color: "#374151", fontWeight: 600, cursor: "pointer" }}
              >
                Batal
              </button>
              <button
                type="submit"
                disabled={submitting || isDemoOrder}
                style={{
                  padding: "10px 18px",
                  borderRadius: "10px",
                  border: "none",
                  background: (submitting || isDemoOrder) ? "#9ca3af" : "#16a34a",
                  color: "#ffffff",
                  fontWeight: 600,
                  cursor: (submitting || isDemoOrder) ? "not-allowed" : "pointer",
                }}
              >
                {submitting ? "Mengirim..." : "Kirim Ulasan"}
              </button>
            </div>
          </form>
        )}
      </div>
    </div>
  );
}

// ── Default export ────────────────────────────────────────────────────────

export default function AkunPage() {
  const { loading: authLoading } = useAuthGuard([]);
  const { count } = useCart();
  const [orders, setOrders] = useState([]);
  const [dataSource, setDataSource] = useState("fallback");
  const [isLoading, setIsLoading] = useState(true);
  const [reviewOrder, setReviewOrder] = useState(null);
  const [reviewedMap, setReviewedMap] = useState({});

  useEffect(() => {
    fetchOrders().then(({ orders: data, source }) => {
      setOrders(data);
      setDataSource(source);
      setIsLoading(false);
    });
  }, []);

  const handleReviewSaved = (orderId, keepOpen) => {
    setReviewedMap((prev) => ({ ...prev, [orderId]: true }));
    if (!keepOpen) {
      setReviewOrder(null);
    }
    // Ambil level dari server. Kalau gagal, riwayat yang tampil jangan diganti data demo.
    fetchOrders().then(({ orders: data, source }) => {
      if (source === "api" && data.length > 0) setOrders(data);
    });
  };

  if (authLoading) {
    return <div style={{ padding: '40px', color: '#6B7280' }}>Memuat...</div>;
  }

  const impact = computeImpactSummary(orders);

  return (
    <div style={{ background: "#ffffff", fontFamily: '"Plus Jakarta Sans", sans-serif', minHeight: "100vh" }}>
      <SavePlateNavbar />

      <main className="beranda-akun-main">
        <h1 className="beranda-akun-title">Riwayat &amp; Impact</h1>
        <p className="beranda-akun-subtitle">
          Pantau kontribusimu dalam menyelamatkan makanan surplus dari UMKM lokal.
        </p>
        <p style={{ margin: "-8px 0 24px", fontSize: 14 }}>
          <Link href="/akun/preferensi" style={{ color: "#16a34a", fontWeight: 600 }}>Ubah minat makanan</Link>
        </p>

        {!isLoading && <ImpactCards impact={impact} />}

        <section aria-labelledby="order-history-title">
          <h2 id="order-history-title" className="beranda-akun-section-title">
            <Clock3 size={18} aria-hidden="true" color="#16a34a" /> Riwayat Order
          </h2>

          {dataSource === "fallback" && !isLoading && (
            <div className="beranda-akun-fallback" role="status">
              <span>Menampilkan data demo — server tidak terjangkau</span>
            </div>
          )}

          {isLoading ? (
            <div className="beranda-akun-loading">Memuat riwayat…</div>
          ) : (
            <OrderTable
              orders={orders}
              reviewedMap={reviewedMap}
              onOpenReview={(order) => setReviewOrder(order)}
            />
          )}
        </section>
      </main>

      {reviewOrder && (
        <ReviewModal
          order={reviewOrder}
          dataSource={dataSource}
          onClose={() => setReviewOrder(null)}
          onSuccess={handleReviewSaved}
        />
      )}

      <footer className="beranda-footer">
        <div className="beranda-footer-container">
          <div className="beranda-footer-column-brand">
            <div className="beranda-footer-wordmark">SavePlate</div>
            <p className="beranda-footer-mission">
              Misi kami sederhana: Tidak boleh ada makanan enak yang terbuang sia-sia.
              Bergabunglah dengan ribuan penyelamat makanan lainnya di seluruh Indonesia.
            </p>
          </div>
          <div className="beranda-footer-column">
            <h4>Layanan Kami</h4>
            <Link href="/marketplace">Daftar Marketplace</Link>
          </div>
          <div className="beranda-footer-column">
            <h4>Informasi</h4>
            <Link href="/marketplace">Tentang Kami</Link>
          </div>
        </div>
        <div className="beranda-footer-bottom">
          <span>© 2026 SavePlate Platform. Proudly Made In Indonesia for the Earth.</span>
        </div>
      </footer>
    </div>
  );
}
