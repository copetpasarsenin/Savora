"use client";

import { useState, useEffect } from "react";
import { useAuthGuard } from "@/lib/useAuthGuard";
import { useParams, useRouter } from "next/navigation";
import Link from "next/link";
import Image from "next/image";
import {
  ArrowLeft,
  CheckCircle,
  Clock,
  CreditCard,
  ExternalLink,
  MapPin,
  RefreshCw,
  Store,
  XCircle,
  AlertTriangle,
} from "lucide-react";
import { getOrderDetail, normalizeOrder } from "@/lib/orders";
import { useCart } from "@/lib/CartContext";
import { nextCheckoutItem } from "@/lib/cart";

// Format currency
function formatRupiah(value) {
  if (!value && value !== 0) return "Rp 0";
  return new Intl.NumberFormat("id-ID", {
    style: "currency",
    currency: "IDR",
    maximumFractionDigits: 0,
  }).format(value);
}

// Format date/time
function formatDateTime(dateString) {
  if (!dateString) return "-";
  const date = new Date(dateString);
  return date.toLocaleString("id-ID", {
    day: "2-digit",
    month: "short",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
}

// Countdown timer for payment expiry
function PaymentTimer({ expiresAt, onExpired }) {
  const [timeLeft, setTimeLeft] = useState(null);

  useEffect(() => {
    if (!expiresAt) return;
    let active = true;

    const calculateTimeLeft = () => {
      const now = new Date();
      const target = new Date(expiresAt);
      const diff = target - now;

      if (diff <= 0) {
        if (onExpired) onExpired();
        return { expired: true };
      }

      const minutes = Math.floor(diff / (1000 * 60));
      const seconds = Math.floor((diff % (1000 * 60)) / 1000);
      return { minutes, seconds, expired: false };
    };

    queueMicrotask(() => {
      if (active) setTimeLeft(calculateTimeLeft());
    });

    const interval = setInterval(() => {
      setTimeLeft(calculateTimeLeft());
    }, 1000);

    return () => {
      active = false;
      clearInterval(interval);
    };
  }, [expiresAt, onExpired]);

  if (!timeLeft || timeLeft.expired) {
    return (
      <div className="saveplate-payment-timer expired">
        <Clock size={16} aria-hidden="true" />
        <span>Waktu pembayaran habis</span>
      </div>
    );
  }

  const isUrgent = timeLeft.minutes < 5;

  return (
    <div className={`saveplate-payment-timer ${isUrgent ? "urgent" : ""}`}>
      <Clock size={16} aria-hidden="true" />
      <span>
        Bayar dalam {timeLeft.minutes.toString().padStart(2, "0")}:
        {timeLeft.seconds.toString().padStart(2, "0")}
      </span>
    </div>
  );
}

// Loading skeleton
function PaymentSkeleton() {
  return (
    <div className="saveplate-payment-skeleton">
      <div className="saveplate-skeleton-header">
        <div className="saveplate-skeleton-line" style={{ width: "200px" }}></div>
      </div>
      <div className="saveplate-skeleton-content">
        <div className="saveplate-skeleton-line" style={{ width: "100%" }}></div>
        <div className="saveplate-skeleton-line" style={{ width: "80%" }}></div>
        <div className="saveplate-skeleton-line" style={{ width: "60%" }}></div>
      </div>
    </div>
  );
}

// Payment pending state
function PaymentPendingState({ order, onRefresh }) {
  return (
    <div className="saveplate-payment-state pending">
      <div className="saveplate-payment-icon">
        <Clock size={48} aria-hidden="true" />
      </div>
      <h2>Menunggu Pembayaran</h2>
      {order.paymentProvider === "dev" ? (
        // payment_url mode dev menunjuk ke halaman ini sendiri; jangan tampilkan tombol yang loop.
        <p role="status">
          <strong>Mode simulasi pembayaran (lokal).</strong> Tidak ada tagihan Xendit; status
          berubah saat pembayaran disimulasikan.
        </p>
      ) : (
        <p>Silakan selesaikan pembayaran melalui Xendit untuk melanjutkan.</p>
      )}

      {order.paymentUrl && order.paymentProvider !== "dev" && (
        <a
          href={order.paymentUrl}
          target="_blank"
          rel="noopener noreferrer"
          className="saveplate-payment-button primary"
        >
          <CreditCard size={20} aria-hidden="true" />
          Bayar Sekarang
          <ExternalLink size={16} aria-hidden="true" />
        </a>
      )}

      <button onClick={onRefresh} className="saveplate-payment-button secondary">
        <RefreshCw size={18} aria-hidden="true" />
        Refresh Status
      </button>

      <div className="saveplate-payment-breakdown">
        <h3>Detail Pembayaran</h3>
        <div className="saveplate-payment-line">
          <span>Order ID</span>
          <span>#{order.id}</span>
        </div>
        <div className="saveplate-payment-line">
          <span>Subtotal</span>
          <span>{formatRupiah(order.subtotal)}</span>
        </div>
        <div className="saveplate-payment-line">
          <span>Service Fee (5%)</span>
          <span>{formatRupiah(order.serviceFee)}</span>
        </div>
        <div className="saveplate-payment-line total">
          <span>Total Pembayaran</span>
          <span>{formatRupiah(order.totalPrice)}</span>
        </div>
      </div>

      {order.reservedUntil && (
        <PaymentTimer expiresAt={order.reservedUntil} />
      )}
    </div>
  );
}

// Payment success (paid) state
function PaymentSuccessState({ order }) {
  const { items } = useCart();

  return (
    <div className="saveplate-payment-state success">
      <div className="saveplate-payment-icon">
        <CheckCircle size={48} aria-hidden="true" />
      </div>
      <h2>Pembayaran Berhasil!</h2>
      <p>Pesanan Anda sudah dikonfirmasi. Silakan ambil pesanan sesuai jadwal.</p>

      {order.pickupCode && (
        <div className="saveplate-pickup-code">
          <h3>Kode Pickup</h3>
          <div className="saveplate-code-display">{order.pickupCode}</div>
          <p className="saveplate-code-instruction">
            Tunjukkan kode ini ke UMKM saat mengambil pesanan
          </p>
        </div>
      )}

      {order.product && (
        <div className="saveplate-payment-product">
          <h3>Detail Pesanan</h3>
          <div className="saveplate-product-summary">
            {order.product.photoUrl && (
              <Image
                src={order.product.photoUrl}
                alt={order.product.name}
                width={60}
                height={60}
                className="saveplate-product-thumb"
              />
            )}
            <div className="saveplate-product-info">
              <h4>{order.product.name}</h4>
              <p>
                <Store size={14} aria-hidden="true" /> UMKM
              </p>
              <p>
                <MapPin size={14} aria-hidden="true" />
                {order.product.pickupAddress}
              </p>
            </div>
          </div>
        </div>
      )}

      {order.pickupDeadline && (
        <div className="saveplate-pickup-deadline">
          <Clock size={16} aria-hidden="true" />
          <span>Ambil sebelum: {formatDateTime(order.pickupDeadline)}</span>
        </div>
      )}

      {nextCheckoutItem(items) && (
        <Link href="/cart" className="saveplate-payment-button primary">
          Lanjut checkout item berikutnya
        </Link>
      )}

      <Link href="/marketplace" className="saveplate-payment-button secondary">
        Kembali ke Marketplace
      </Link>
    </div>
  );
}

// Payment failed/expired state
function PaymentFailedState({ order, status }) {
  const isExpired = status === "EXPIRED";
  const title = isExpired ? "Pembayaran Kedaluwarsa" : "Pembayaran Gagal";
  const message = isExpired
    ? "Waktu pembayaran telah habis. Silakan buat pesanan baru."
    : "Pembayaran tidak dapat diproses. Silakan coba lagi.";

  return (
    <div className="saveplate-payment-state failed">
      <div className="saveplate-payment-icon">
        {isExpired ? (
          <AlertTriangle size={48} aria-hidden="true" />
        ) : (
          <XCircle size={48} aria-hidden="true" />
        )}
      </div>
      <h2>{title}</h2>
      <p>{message}</p>

      <div className="saveplate-payment-actions">
        <Link
          href={`/marketplace/${order.product?.id || ""}`}
          className="saveplate-payment-button primary"
        >
          Pesan Lagi
        </Link>
        <Link href="/marketplace" className="saveplate-payment-button secondary">
          Kembali ke Marketplace
        </Link>
      </div>
    </div>
  );
}

// Main payment page component
export default function PaymentPage() {
  const params = useParams();
  const router = useRouter();
  const { loading: authLoading } = useAuthGuard([]);
  const [order, setOrder] = useState(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState(null);

  const orderId = parseInt(params?.id);
  const polling = Boolean(order && !loading && order.paymentStatus === "PENDING");

  // Load order detail
  const loadOrder = async () => {
    try {
      const data = await getOrderDetail(orderId);
      const normalized = normalizeOrder(data);
      setOrder(normalized);
      setError(null);
      return normalized;
    } catch (err) {
      console.error("Failed to load order:", err);
      setError("Gagal memuat detail pesanan");
      throw err;
    }
  };

  // Initial load
  useEffect(() => {
    let active = true;

    const init = async () => {
      if (!orderId) {
        if (active) {
          setError("Order ID tidak valid");
          setLoading(false);
        }
        return;
      }

      try {
        setLoading(true);
        await loadOrder();
      } catch (err) {
        // Error already handled in loadOrder
      } finally {
        if (active) setLoading(false);
      }
    };

    init();
    return () => {
      active = false;
    };
  }, [orderId]);

  // Polling for payment status updates
  useEffect(() => {
    if (!order || loading) return;

    // Only poll if payment is pending
    if (order.paymentStatus !== "PENDING") {
      return;
    }

    // Poll every 3 seconds
    const pollInterval = setInterval(async () => {
      try {
        const updated = await loadOrder();
        // Stop polling if payment is no longer pending
        if (updated.paymentStatus !== "PENDING") {
          clearInterval(pollInterval);
        }
      } catch (err) {
        console.error("Polling error:", err);
        // Continue polling despite errors
      }
    }, 3000);

    return () => {
      clearInterval(pollInterval);
    };
  }, [order?.paymentStatus, loading]);

  if (authLoading) {
    return <div style={{ padding: '40px', color: '#6B7280' }}>Memuat...</div>;
  }

  // Manual refresh
  const handleRefresh = async () => {
    try {
      setLoading(true);
      await loadOrder();
    } catch (err) {
      // Error handled in loadOrder
    } finally {
      setLoading(false);
    }
  };

  // Loading state
  if (loading && !order) {
    return (
      <div className="saveplate-payment-page">
        <header className="saveplate-topbar">
          <Link href="/marketplace" className="saveplate-back-button">
            <ArrowLeft size={20} aria-hidden="true" /> Marketplace
          </Link>
        </header>
        <PaymentSkeleton />
      </div>
    );
  }

  // Error state
  if (error && !order) {
    return (
      <div className="saveplate-payment-page">
        <header className="saveplate-topbar">
          <Link href="/marketplace" className="saveplate-back-button">
            <ArrowLeft size={20} aria-hidden="true" /> Kembali
          </Link>
        </header>
        <div className="saveplate-error-container">
          <p>{error}</p>
          <Link href="/marketplace" className="saveplate-payment-button">
            Kembali ke Marketplace
          </Link>
        </div>
      </div>
    );
  }

  // Render based on payment status
  const renderContent = () => {
    if (!order) return null;

    const status = order.status || order.paymentStatus;

    if (status === "PAID" || status === "READY_FOR_PICKUP") {
      return <PaymentSuccessState order={order} />;
    }

    if (status === "EXPIRED" || status === "PAYMENT_FAILED") {
      return <PaymentFailedState order={order} status={status} />;
    }

    // Default: PAYMENT_PENDING
    return <PaymentPendingState order={order} onRefresh={handleRefresh} />;
  };

  return (
    <div className="saveplate-payment-page">
      <header className="saveplate-topbar">
        <Link href="/marketplace" className="saveplate-back-button">
          <ArrowLeft size={20} aria-hidden="true" /> Marketplace
        </Link>
        <h1>Status Pembayaran</h1>
        {polling && (
          <span className="saveplate-polling-indicator" title="Memperbarui status...">
            <RefreshCw size={16} className="spin" aria-hidden="true" />
          </span>
        )}
      </header>

      <main className="saveplate-payment-main">
        <div className="saveplate-payment-container">{renderContent()}</div>
      </main>
    </div>
  );
}
