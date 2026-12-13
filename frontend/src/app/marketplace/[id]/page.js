"use client";

import Image from "next/image";
import Link from "next/link";
import { useEffect, useCallback, useMemo, useState } from "react";
import { useParams, useRouter } from "next/navigation";
import {
  AlertTriangle,
  ArrowLeft,
  Check,
  ChefHat,
  ChevronDown,
  ChevronRight,
  Clock,
  Clock3,
  Flame,
  Gauge,
  Heart,
  Home,
  MapPin,
  MessageCircle,
  Minus,
  Plus,
  RefreshCw,
  Search,
  Share2,
  ShieldAlert,
  ShieldCheck,
  ShoppingBag,
  ShoppingCart,
  Star,
  Store,
  Sun,
} from "lucide-react";
import {
  cardTimer,
  closingSoon,
  computeProductScore,
  displayedRecommendations,
  fetchMarketplaceProduct,
  fetchRecommendedProducts,
} from "@/lib/marketplace";
import { ORDER_ERROR_MESSAGES } from "@/lib/orders";
import { foodScoreBand, rescueTimeColor, rescueTimeParts } from "@/lib/foodScore";
import {
  classifyReviewText,
  deriveRestaurantSafety,
  fetchProductReviews,
  fetchUmkmKeywordSafety,
  normalizeSafetyLevel,
} from "@/lib/reviews";
import { computeCheckoutPricing, unitPrice, isAutoDiscounted } from "@/lib/pricing";
import { useCart } from "@/lib/CartContext";
import SavePlateNavbar from "@/components/navbar/SavePlateNavbar";

function formatRupiah(value) {
  return new Intl.NumberFormat("id-ID", { style: "currency", currency: "IDR", maximumFractionDigits: 0 }).format(value);
}

function trustClass(status) {
  if (status === "Fresh") return "is-fresh";
  if (status === "Segera Dijual") return "is-urgent";
  return "is-eligible";
}

function safetyIcon(levelKey) {
  if (levelKey === "gawat") return <Flame size={13} color="#ef4444" aria-hidden="true" />;
  if (levelKey === "warning") return <ShieldAlert size={13} color="#f59e0b" aria-hidden="true" />;
  return <ShieldCheck size={13} color="#16a34a" aria-hidden="true" />;
}

// Timestamp Date.now() di-refresh tiap detik. Skor & sisa waktu dihitung dari
// timestamp absolut sehingga TIDAK reset saat halaman dimuat ulang.
function useNow() {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const interval = window.setInterval(() => setNow(Date.now()), 1000);
    return () => window.clearInterval(interval);
  }, []);
  return now;
}

function TimerDisplay({ seconds }) {
  const time = rescueTimeParts(seconds);
  // Color indicator sisa waktu ABSOLUT (PRD 5.1 & REVISI #31): paralel dengan
  // band skor, keduanya boleh berbeda.
  const timeColor = rescueTimeColor(seconds);
  return (
    <div className={`saveplate-rescue-timer ${timeColor.className}`}>
      <span><Clock3 size={14} color="#e17100" aria-hidden="true" /> Smart Rescue Timer</span>
      <div><b>{time.hours}</b><small>jam</small><b>{time.minutes}</b><small>menit</small><b>{time.seconds}</b><small>detik</small></div>
    </div>
  );
}

// Sorot keyword pada teks ulasan sesuai level (gawat/warning/aman).
function ReviewComment({ comment }) {
  const text = String(comment || "");
  const { matched } = classifyReviewText(text);
  if (!matched.length) return <i>{text}</i>;
  const unique = [...new Set(matched)].sort((a, b) => b.length - a.length);
  const escaped = unique.map((word) => word.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"));
  const regex = new RegExp(`(${escaped.join("|")})`, "gi");
  return (
    <i>
      {text.split(regex).map((part, index) => {
        if (!part) return null;
        if (unique.includes(part.toLowerCase())) {
          const className = classifyReviewText(part).level.className;
          return <mark key={index} className={`saveplate-kw ${className}`}>{part}</mark>;
        }
        return <span key={index}>{part}</span>;
      })}
    </i>
  );
}

export default function ProductDetailPage() {
  const params = useParams();
  const router = useRouter();
  const id = String(params.id || "");
  const { items, count, addItem } = useCart();
  const [product, setProduct] = useState(null);
  const [quantity, setQuantity] = useState(1);
  const [notice, setNotice] = useState("");
  const [dataSource, setDataSource] = useState("api");
  const [unavailableCode, setUnavailableCode] = useState(null);
  const [isLoading, setIsLoading] = useState(true);
  const [isRefetching, setIsRefetching] = useState(false);
  const [relatedProducts, setRelatedProducts] = useState([]);
  const [apiReviews, setApiReviews] = useState(null);
  const [apiKeywordSafety, setApiKeywordSafety] = useState(null);
  const [showAllReviews, setShowAllReviews] = useState(false);

  const loadProduct = useCallback(async () => {
    try {
      const result = await fetchMarketplaceProduct(id);
      setProduct(result.product);
      setDataSource(result.source);
      setUnavailableCode(result.unavailableCode || null);
    } finally {
      setIsLoading(false);
      setIsRefetching(false);
    }
  }, [id]);

  useEffect(() => {
    loadProduct();
  }, [loadProduct]);

  // Fetch ML #2 similar/related products
  useEffect(() => {
    let active = true;
    async function loadRelated() {
      try {
        const res = await fetchRecommendedProducts({ productId: id, limit: 4 });
        // AC-MFR tidak disaring Food Score; produk yang sedang dibuka tetap tidak ditampilkan.
        const filtered = displayedRecommendations(res, { now: Date.now() })
          .filter((p) => String(p.id) !== id)
          .slice(0, 4);
        if (active) setRelatedProducts(filtered);
      } catch {
        if (active) setRelatedProducts([]);
      }
    }
    if (product) {
      loadRelated();
    }
    return () => {
      active = false;
    };
  }, [product, id]);

  // Fetch ML #1 reviews & keyword safety badge per UMKM
  useEffect(() => {
    let active = true;
    if (!product) return () => { active = false; };
    Promise.all([
      fetchProductReviews(product.id),
      product.umkm_id
        ? fetchUmkmKeywordSafety(product.umkm_id)
        : Promise.resolve({ safety_level: null, total_aman: 0, total_warning: 0, total_gawat: 0, source: "fallback" }),
    ]).then(([revRes, kwRes]) => {
      if (!active) return;
      setApiReviews(revRes.source === "api" ? revRes.reviews : null);
      setApiKeywordSafety(kwRes.source === "api" ? kwRes : null);
    });
    return () => {
      active = false;
    };
  }, [product]);

  const handleRetry = () => {
    setIsRefetching(true);
    loadProduct();
  };

  const now = useNow();
  const displayReviews = useMemo(
    () => (apiReviews !== null ? apiReviews : (product?.reviews || [])),
    [apiReviews, product],
  );
  const hasKeywordData = Boolean(
    apiKeywordSafety?.source === "api" &&
    (apiKeywordSafety.total_aman + apiKeywordSafety.total_warning + apiKeywordSafety.total_gawat > 0),
  );
  const effectiveApiSafety = (displayReviews.length >= 3 || hasKeywordData)
    ? apiKeywordSafety?.safety_level
    : product?.safety_level;

  const safety = useMemo(
    () => deriveRestaurantSafety(displayReviews, effectiveApiSafety),
    [displayReviews, effectiveApiSafety],
  );

  // Loading state: tampilkan skeleton
  if (isLoading) {
    return (
      <div style={{ background: '#ffffff', minHeight: '100vh' }}>
        <SavePlateNavbar />
        <main style={{ maxWidth: '1151px', margin: '0 auto', padding: '24px 32px' }}>
          <div className="saveplate-skeleton-line" style={{ width: "120px", height: "20px", marginBottom: "25px", background: '#e5e7eb' }} />
          <div style={{ display: 'flex', gap: '40px' }}>
            <div style={{ width: '639px' }}>
              <div className="saveplate-skeleton-pulse" style={{ width: "100%", height: "479px", borderRadius: "18px", background: '#f3f4f6' }} />
            </div>
            <div style={{ width: '408px' }}>
              <div className="saveplate-skeleton-line" style={{ width: "70%", height: "32px", marginBottom: "12px", background: '#e5e7eb' }} />
              <div className="saveplate-skeleton-line" style={{ width: "90%", height: "16px", marginBottom: "8px", background: '#e5e7eb' }} />
              <div className="saveplate-skeleton-line" style={{ width: "60%", height: "24px", background: '#e5e7eb' }} />
            </div>
          </div>
        </main>
      </div>
    );
  }

  if (!product && dataSource === "error") {
    return (
      <div style={{ background: '#ffffff', minHeight: '100vh', fontFamily: '"Plus Jakarta Sans", sans-serif' }}>
        <SavePlateNavbar />
        <main role="alert" style={{ maxWidth: '600px', margin: '0 auto', padding: '80px 32px', textAlign: 'center' }}>
          <h1 style={{ fontSize: '28px', fontWeight: '700', color: '#1d1d1d', marginBottom: '16px' }}>Gagal memuat produk</h1>
          <p style={{ fontSize: '15px', color: '#6b7280', marginBottom: '32px', lineHeight: '1.6' }}>Server tidak terjangkau. Periksa koneksi lalu coba lagi.</p>
          <button type="button" onClick={handleRetry} disabled={isRefetching} style={{ display: 'inline-flex', alignItems: 'center', gap: '8px', padding: '12px 24px', background: '#16a34a', color: 'white', border: 'none', borderRadius: '24px', fontSize: '14px', fontWeight: '600', cursor: isRefetching ? 'wait' : 'pointer' }}>
            <RefreshCw size={16} aria-hidden="true" /> {isRefetching ? 'Memuat...' : 'Coba Lagi'}
          </button>
        </main>
      </div>
    );
  }

  if (!product && unavailableCode === "PRODUCT_SAFETY_BLOCKED") {
    return (
      <div style={{ background: '#ffffff', minHeight: '100vh', fontFamily: '"Plus Jakarta Sans", sans-serif' }}>
        <SavePlateNavbar />
        <main role="status" style={{ maxWidth: '600px', margin: '0 auto', padding: '80px 32px', textAlign: 'center' }}>
          <h1 style={{ fontSize: '28px', fontWeight: '700', color: '#1d1d1d', marginBottom: '16px' }}>Produk tidak tersedia</h1>
          <p style={{ fontSize: '15px', color: '#6b7280', marginBottom: '32px', lineHeight: '1.6' }}>{ORDER_ERROR_MESSAGES.PRODUCT_SAFETY_BLOCKED}</p>
          <Link href="/marketplace" style={{ display: 'inline-flex', alignItems: 'center', gap: '8px', padding: '12px 24px', background: '#16a34a', color: 'white', borderRadius: '24px', fontSize: '14px', fontWeight: '600', textDecoration: 'none' }}>
            <ArrowLeft size={16} /> Kembali ke Marketplace
          </Link>
        </main>
      </div>
    );
  }

  if (!product) {
    return (
      <div style={{ background: '#ffffff', minHeight: '100vh', fontFamily: '"Plus Jakarta Sans", sans-serif' }}>
        <SavePlateNavbar />
        <main style={{ maxWidth: '600px', margin: '0 auto', padding: '80px 32px', textAlign: 'center' }}>
          <h1 style={{ fontSize: '28px', fontWeight: '700', color: '#1d1d1d', marginBottom: '16px' }}>Produk tidak ditemukan</h1>
          <p style={{ fontSize: '15px', color: '#6b7280', marginBottom: '32px', lineHeight: '1.6' }}>Rescue deal ini mungkin sudah habis atau tidak aktif.</p>
          <Link href="/marketplace" style={{ display: 'inline-flex', alignItems: 'center', gap: '8px', padding: '12px 24px', background: '#16a34a', color: 'white', borderRadius: '24px', fontSize: '14px', fontWeight: '600', textDecoration: 'none' }}>
            <ArrowLeft size={16} /> Kembali ke Marketplace
          </Link>
        </main>
      </div>
    );
  }

  const { score, remainingSeconds } = computeProductScore(product, now);
  const band = foodScoreBand(score);
  const expired = score <= 0 || remainingSeconds <= 0;
  const showSafety = safety.level.key !== "aman" || safety.keywords.length > 0;

  // Produk expired: tampilkan state "deal berakhir" (PRD 12.6).
  if (expired) {
    return (
      <div style={{ background: '#ffffff', minHeight: '100vh', fontFamily: '"Plus Jakarta Sans", sans-serif' }}>
        <SavePlateNavbar />
        <main style={{ maxWidth: '600px', margin: '0 auto', padding: '80px 32px', textAlign: 'center' }}>
          <h1 style={{ fontSize: '28px', fontWeight: '700', color: '#1d1d1d', marginBottom: '16px' }}>Rescue deal telah berakhir</h1>
          <p style={{ fontSize: '15px', color: '#6b7280', marginBottom: '8px', lineHeight: '1.6' }}>
            Food Score untuk <strong style={{ color: '#1d1d1d' }}>{product.name}</strong>
            {product.vendor && <span> dari {product.vendor}</span>} telah mencapai 0.
          </p>
          <p style={{ fontSize: '15px', color: '#6b7280', marginBottom: '32px', lineHeight: '1.6' }}>Deal ini sudah kedaluwarsa dan tidak lagi tersedia.</p>
          <Link href="/marketplace" style={{ display: 'inline-flex', alignItems: 'center', gap: '8px', padding: '12px 24px', background: '#16a34a', color: 'white', borderRadius: '24px', fontSize: '14px', fontWeight: '600', textDecoration: 'none' }}>
            <ArrowLeft size={16} /> Kembali ke Marketplace
          </Link>
        </main>
      </div>
    );
  }

  const price = unitPrice(product);
  const savings = product.original_price - price;
  const reviewAverage = displayReviews.length ? (displayReviews.reduce((sum, review) => sum + review.rating, 0) / displayReviews.length).toFixed(1) : null;
  const hasSafetyBadge = displayReviews.length >= 1 || hasKeywordData || Boolean(normalizeSafetyLevel(product?.safety_level));
  const safetyBadgeStyle = safety.level.key === "gawat"
    ? { bg: "#fee2e2", color: "#dc2626" }
    : safety.level.key === "warning"
      ? { bg: "#fef3c7", color: "#d97706" }
      : { bg: "#eaf8ec", color: "#0b7a3b" };

  // Timer Rescue Cerdas & "Ambil sebelum": sama dengan kartu grid (pickup_deadline, fallback expires_at).
  // Skor FRS & status expired tetap dari expires_at (remainingSeconds).
  const pickupTimer = cardTimer(product, now);
  const buyClosed = expired || pickupTimer.ended;
  const time = rescueTimeParts(pickupTimer.seconds);
  const countdownHours = String(time.hours).padStart(2, '0');
  const countdownMinutes = String(time.minutes).padStart(2, '0');
  const countdownSeconds = String(time.seconds).padStart(2, '0');
  // Progress bar menunjukkan proporsi waktu tersisa (asumsi window 4 jam untuk produk fresh)
  const progressPercent = Math.min(100, Math.max(0, (pickupTimer.seconds / 14400) * 100));
  const deadlineTime = new Date(now + pickupTimer.seconds * 1000);
  const deadlineHour = String(deadlineTime.getHours()).padStart(2, '0');
  const deadlineMinute = String(deadlineTime.getMinutes()).padStart(2, '0');
  const totalPrice = computeCheckoutPricing(price, quantity).total;

  // Cek qty produk ini yang sudah ada di cart
  const itemInCart = items.find(item => item.id === product.id);
  const qtyInCart = itemInCart ? itemInCart.qty : 0;
  const canAddMore = qtyInCart < product.stock;

  function updateQuantity(delta) { setQuantity((current) => Math.min(product.stock, Math.max(1, current + delta))); }
  function reserveProduct() {
    // Redirect ke checkout page dengan query params product_id dan qty
    router.push(`/marketplace/checkout?product_id=${product.id}&qty=${quantity}`);
  }
  function handleAddToCart() {
    if (!canAddMore) return;
    const qtyToAdd = Math.min(quantity, product.stock - qtyInCart);
    addItem(product, qtyToAdd);
    setNotice(`${qtyToAdd} porsi ${product.name} ditambahkan ke keranjang.`);
    setQuantity(1);
  }

  return (
    <div className="saveplate-marketplace saveplate-detail-page" style={{ background: '#ffffff', fontFamily: '"Plus Jakarta Sans", sans-serif' }}>
      <SavePlateNavbar />

      <main style={{ maxWidth: '1151px', margin: '0 auto', padding: '24px 32px' }}>
        {/* Breadcrumb */}
        <div style={{ display: 'flex', alignItems: 'center', gap: '8px', marginBottom: '24px', fontSize: '16px', fontWeight: '500', color: '#999999' }}>
          <Home size={16} />
          <ChevronRight size={14} />
          <span>Marketplace</span>
          <ChevronRight size={14} />
          <span>Produk</span>
        </div>

        {/* 2-column layout */}
        <div style={{ display: 'flex', gap: '40px' }}>
          {/* Left column - 639px */}
          <div style={{ width: '639px' }}>
            {/* Main image with badges and buttons */}
            <div style={{ position: 'relative', height: '479px', background: '#eaf8ec', borderRadius: '18px', overflow: 'hidden' }}>
              <img src={product.photo_url && product.photo_url.trim() ? product.photo_url : "/detail/main.png"} alt={product.name} style={{ width: '100%', height: '100%', objectFit: 'cover' }} />
              {/* Badge diskon top-left - hanya tampil jika discountPercent > 0 */}
              {product.discountPercent > 0 && (
                <div style={{ position: 'absolute', top: '16px', left: '16px', background: '#0b7a3b', color: 'white', padding: '6px 12px', borderRadius: '9999px', fontSize: '11px', fontWeight: '700' }}>
                  {product.discountPercent}% OFF
                </div>
              )}
              {/* Icon buttons top-right */}
              <div style={{ position: 'absolute', top: '16px', right: '16px', display: 'flex', flexDirection: 'column', gap: '8px' }}>
                <button style={{ width: '36px', height: '36px', borderRadius: '50%', background: 'rgba(255,255,255,0.9)', border: 'none', display: 'flex', alignItems: 'center', justifyContent: 'center', cursor: 'pointer' }} aria-label="Wishlist">
                  <Heart size={15} color="#1d1d1d" />
                </button>
                <button style={{ width: '36px', height: '36px', borderRadius: '50%', background: 'rgba(255,255,255,0.9)', border: 'none', display: 'flex', alignItems: 'center', justifyContent: 'center', cursor: 'pointer' }} aria-label="Share">
                  <Share2 size={15} color="#1d1d1d" />
                </button>
              </div>
            </div>
            {/* Thumbnails - hanya tampil jika produk punya lebih dari 1 foto (saat ini hanya photo_url) */}
          </div>

          {/* Right column - 408px */}
          <div style={{ width: '408px', display: 'flex', flexDirection: 'column', gap: '18px', paddingTop: '4px' }}>
            {/* Restaurant header */}
            {product.vendor && (
              <div>
                <div style={{ display: 'flex', alignItems: 'center', gap: '12px', marginBottom: '4px' }}>
                  <div style={{ width: '36px', height: '36px', borderRadius: '50%', background: '#eaf8ec', display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
                    <ChefHat size={16} color="#0b7a3b" />
                  </div>
                  <div style={{ display: 'flex', alignItems: 'center', gap: '8px' }}>
                    <span style={{ fontSize: '13px', fontWeight: '600', color: '#1d1d1d' }}>{product.vendor}</span>
                    <div style={{ display: 'flex', alignItems: 'center', gap: '2px', background: '#eaf8ec', padding: '2px 8px', borderRadius: '9999px' }}>
                      <Check size={9} style={{ color: '#0b7a3b' }} />
                      <span style={{ fontSize: '10px', fontWeight: '600', color: '#0b7a3b' }}>Terverifikasi</span>
                    </div>
                  </div>
                </div>
                <div style={{ fontSize: '11px', color: '#999999', paddingLeft: '48px' }}>
                  {product.pickup_address || ''}
                </div>
              </div>
            )}

            {/* Product title */}
            <h1 style={{ fontSize: '26px', fontWeight: '600', color: '#1d1d1d', margin: '0', lineHeight: '1.3' }}>
              {product.name}
            </h1>

            {/* Rating */}
            {reviewAverage ? (
              <div style={{ display: 'flex', alignItems: 'center', gap: '8px' }}>
                <div style={{ display: 'flex', gap: '2px' }}>
                  {[...Array(5)].map((_, i) => {
                    const rating = parseFloat(reviewAverage);
                    const filled = i < Math.floor(rating);
                    return <Star key={i} size={13} fill={filled ? "#ffb900" : "none"} stroke="#ffb900" />;
                  })}
                </div>
                <span style={{ fontSize: '13px', fontWeight: '600', color: '#1d1d1d' }}>{reviewAverage}</span>
                <span style={{ fontSize: '13px', color: '#999999' }}>
                  ({displayReviews.length} ulasan)
                </span>
              </div>
            ) : (
              <div style={{ fontSize: '13px', color: '#999999' }}>Belum ada ulasan</div>
            )}

            {/* Meta info */}
            <div style={{ display: 'flex', alignItems: 'center', gap: '16px', fontSize: '14px', color: '#666666' }}>
              {product.distanceKm != null && (
                <div style={{ display: 'flex', alignItems: 'center', gap: '6px' }}>
                  <MapPin size={14} color="#666666" />
                  <span>{product.distanceKm.toFixed(1)} km dari sini</span>
                </div>
              )}
              <div style={{ display: 'flex', alignItems: 'center', gap: '6px' }}>
                <Clock size={14} color="#666666" />
                <span>Ambil sebelum {deadlineHour}:{deadlineMinute}</span>
              </div>
              {closingSoon(product, now) && <span className="acmfr-label is-high">Segera berakhir</span>}
            </div>

            {/* Stock pill */}
            <div style={{ display: 'inline-flex', alignItems: 'center', gap: '6px', background: '#fffbeb', padding: '6px 12px', borderRadius: '9999px', fontSize: '11px', fontWeight: '600', color: '#bb4d00', width: 'fit-content' }}>
              <Flame size={14} color="#bb4d00" />
              <span>Hanya tersisa {product.stock} porsi</span>
            </div>

            {/* Pricing */}
            <div style={{ display: 'flex', flexDirection: 'column', gap: '8px' }}>
              <div style={{ display: 'flex', alignItems: 'baseline', gap: '12px' }}>
                <span style={{ fontSize: '40px', fontWeight: '700', color: '#0b7a3b' }}>
                  {formatRupiah(price)}
                </span>
                {product.original_price > price && (
                  <span style={{ fontSize: '16px', color: '#999999', textDecoration: 'line-through' }}>
                    {formatRupiah(product.original_price)}
                  </span>
                )}
              </div>
              {savings > 0 && (
                <div style={{ display: 'inline-flex', alignItems: 'center', background: '#eaf8ec', padding: '4px 10px', borderRadius: '9999px', fontSize: '10px', fontWeight: '600', color: '#0b7a3b', width: 'fit-content' }}>
                  Hemat {formatRupiah(savings)}
                </div>
              )}
              {isAutoDiscounted(product) && (
                <span style={{ fontSize: '11px', fontWeight: '600', color: '#0b7a3b' }}>Harga turun otomatis mendekati batas ambil</span>
              )}
            </div>

            {/* Timer Rescue Cerdas card - hanya tampil jika produk punya timestamp asli */}
            {product.hasRealTimer && (
              <div style={{ background: 'white', border: '1px solid #e8e8e8', borderRadius: '16px', padding: '16px' }}>
                <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '12px' }}>
                  <div style={{ display: 'flex', alignItems: 'center', gap: '10px' }}>
                    <div style={{ width: '24px', height: '24px', borderRadius: '50%', background: '#fef3c6', display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
                      <Clock size={14} color="#e17100" />
                    </div>
                    <span style={{ fontSize: '15px', fontWeight: '600', color: '#1d1d1d' }}>Timer Rescue Cerdas</span>
                  </div>
                  <div style={{ fontSize: '18px', fontWeight: '700', color: '#e17100' }}>
                    {countdownHours}:{countdownMinutes}:{countdownSeconds}
                  </div>
                </div>
                <div style={{ height: '6px', background: '#e8e8e8', borderRadius: '9999px', overflow: 'hidden', marginBottom: '8px' }}>
                  <div style={{ height: '100%', background: '#e17100', width: `${progressPercent}%`, transition: 'width 1s linear' }} />
                </div>
                <div style={{ fontSize: '11px', color: '#999999' }}>
                  Jendela reservasi ditutup pukul {deadlineHour}:{deadlineMinute} hari ini
                </div>
              </div>
            )}

            {/* Quantity stepper */}
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
              <span style={{ fontSize: '16px', fontWeight: '500', color: '#1d1d1d' }}>Jumlah</span>
              <div style={{ display: 'flex', alignItems: 'center', gap: '16px', border: '1px solid #e8e8e8', borderRadius: '12px', padding: '8px 16px' }}>
                <button onClick={() => updateQuantity(-1)} disabled={quantity <= 1} style={{ width: '32px', height: '32px', borderRadius: '9px', border: 'none', background: quantity <= 1 ? '#f5f5f5' : '#fff', cursor: quantity <= 1 ? 'not-allowed' : 'pointer', display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
                  <Minus size={15} color={quantity <= 1 ? '#999999' : '#1d1d1d'} />
                </button>
                <span style={{ fontSize: '13px', fontWeight: '600', color: '#1d1d1d', minWidth: '24px', textAlign: 'center' }}>{quantity}</span>
                <button onClick={() => updateQuantity(1)} disabled={quantity >= product.stock} style={{ width: '32px', height: '32px', borderRadius: '9px', border: 'none', background: quantity >= product.stock ? '#f5f5f5' : '#fff', cursor: quantity >= product.stock ? 'not-allowed' : 'pointer', display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
                  <Plus size={15} color={quantity >= product.stock ? '#999999' : '#1d1d1d'} />
                </button>
              </div>
            </div>

            {/* Primary CTA - nonaktif jika expired atau batas ambil lewat */}
            <button onClick={reserveProduct} disabled={buyClosed} style={{ width: '100%', height: '48px', background: buyClosed ? '#e8e8e8' : '#0b7a3b', color: buyClosed ? '#999999' : 'white', border: 'none', borderRadius: '16px', fontSize: '13px', fontWeight: '600', cursor: buyClosed ? 'not-allowed' : 'pointer', display: 'flex', alignItems: 'center', justifyContent: 'center', gap: '8px' }}>
              {buyClosed ? 'Rescue Berakhir' : `Selamatkan Sekarang · ${formatRupiah(totalPrice)}`}
            </button>

            {/* Secondary CTA */}
            <button
              onClick={handleAddToCart}
              disabled={!canAddMore || buyClosed}
              style={{ width: '100%', height: '48px', background: (!canAddMore || buyClosed) ? '#e8e8e8' : '#eaf8ec', color: (!canAddMore || buyClosed) ? '#999999' : '#0b7a3b', border: 'none', borderRadius: '16px', fontSize: '13px', fontWeight: '600', cursor: (!canAddMore || buyClosed) ? 'not-allowed' : 'pointer', display: 'flex', alignItems: 'center', justifyContent: 'center', gap: '8px' }}
            >
              <ShoppingCart size={16} color={(!canAddMore || buyClosed) ? '#999999' : '#0b7a3b'} />
              {!canAddMore ? `Stok di Keranjang (${qtyInCart}/${product.stock})` : 'Tambah ke Keranjang'}
            </button>
          </div>
        </div>

        {/* Section 1: Detail Produk (2 columns) */}
        <div style={{ display: 'flex', gap: '40px', marginTop: '60px' }}>
          {/* Left column - Detail Produk */}
          <div style={{ width: '652px' }}>
            <h2 style={{ fontSize: '20px', fontWeight: '600', color: '#1d1d1d', margin: '0 0 24px 0' }}>Detail Produk</h2>
            {(() => {
              const details = [];

              // Deskripsi
              if (product.description) {
                details.push({ label: 'Deskripsi', text: product.description });
              }

              // Alergen: kosong = tidak ditampilkan
              if (Array.isArray(product.allergens) && product.allergens.length > 0) {
                details.push({ label: 'Alergen', text: `Mengandung: ${product.allergens.join(', ')}` });
              }

              // Kemasan
              if (product.packaging || product.packaging_condition) {
                details.push({
                  label: 'Kemasan',
                  text: product.packaging_condition ? `Kondisi kemasan: ${product.packaging_condition}` : product.packaging
                });
              }

              // Penyimpanan & Kedaluwarsa
              if (product.storage || product.expires_at) {
                let storageText = '';
                if (product.storage) storageText += product.storage;
                if (product.expires_at) {
                  const expiresDate = new Date(product.expires_at);
                  const formattedExpires = expiresDate.toLocaleString('id-ID', {
                    day: 'numeric',
                    month: 'long',
                    year: 'numeric',
                    hour: '2-digit',
                    minute: '2-digit'
                  });
                  if (storageText) storageText += '. ';
                  storageText += `Kedaluwarsa: ${formattedExpires}`;
                }
                if (storageText) {
                  details.push({ label: 'Penyimpanan & Kedaluwarsa', text: storageText });
                }
              }

              // Instruksi Pengambilan
              if (product.pickup_address) {
                details.push({
                  label: 'Instruksi Pengambilan',
                  text: `Tunjukkan konfirmasi pesanan SavePlate Anda. Lokasi pengambilan: ${product.pickup_address}`
                });
              }

              return details.map((item, idx, arr) => (
                <div key={idx} style={{ borderBottom: idx < arr.length - 1 ? '1px solid #eeeeee' : 'none', padding: '18px 0' }}>
                  <h3 style={{ fontSize: '16px', fontWeight: '600', color: '#0b7a3b', margin: '0 0 8px 0' }}>{item.label}</h3>
                  <p style={{ fontSize: '14px', color: '#555555', margin: 0, lineHeight: '1.5' }}>{item.text}</p>
                </div>
              ));
            })()}
          </div>

          {/* Right column - Food Trust Score */}
          <div style={{ width: '286px', display: 'flex', flexDirection: 'column', gap: '14px' }}>
            {/* Food Trust Score Card */}
            <div style={{ background: '#ffffff', border: '1px solid #e8e8e8', borderRadius: '25px', padding: '30px' }}>
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'flex-start', marginBottom: '25px' }}>
                <div>
                  <h3 style={{ fontSize: '16.5px', fontWeight: '600', color: '#1d1d1d', margin: '0 0 4px 0' }}>Food Trust Score</h3>
                  <p style={{ fontSize: '14px', color: '#999999', margin: 0 }}>Dihitung dari Food Trust Index</p>
                </div>
                <div style={{ position: 'relative', width: '52px', height: '52px' }}>
                  <svg width="52" height="52" style={{ transform: 'rotate(-90deg)' }}>
                    <circle cx="26" cy="26" r="22" fill="none" stroke="#e8e8e8" strokeWidth="4" />
                    <circle cx="26" cy="26" r="22" fill="none" stroke="#0b7a3b" strokeWidth="4" strokeDasharray={`${2 * Math.PI * 22 * (score / 100)} ${2 * Math.PI * 22}`} strokeLinecap="round" />
                  </svg>
                  <span style={{ position: 'absolute', top: '50%', left: '50%', transform: 'translate(-50%, -50%)', fontSize: '16.5px', fontWeight: '700', color: '#0b7a3b' }}>{score}</span>
                </div>
              </div>
              <div style={{ display: 'flex', flexDirection: 'column', gap: '15px' }}>
                {(() => {
                  const statusRows = [];

                  // Status
                  if (product.food_trust_status) {
                    statusRows.push({ label: 'Status', value: product.food_trust_status });
                  }

                  // Produksi
                  if (product.production_time || product.productionTime) {
                    const rawProd = product.production_time || product.productionTime;
                    const parsedProd = new Date(rawProd);
                    const prodTime = Number.isNaN(parsedProd.getTime())
                      ? rawProd
                      : parsedProd.toLocaleString('id-ID', {
                          day: 'numeric',
                          month: 'short',
                          year: 'numeric',
                          hour: '2-digit',
                          minute: '2-digit',
                        });
                    statusRows.push({ label: 'Produksi', value: prodTime });
                  }

                  // Kemasan
                  if (product.packaging_condition || product.packaging) {
                    const packagingValue = product.packaging_condition || product.packaging;
                    statusRows.push({ label: 'Kemasan', value: packagingValue });
                  }

                  statusRows.push({
                    label: 'Keamanan Ulasan (ML)',
                    value: hasSafetyBadge ? safety.level.label : 'Belum Cukup Data',
                  });

                  return statusRows.map((item, idx) => (
                    <div key={idx} style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                      <span style={{ fontSize: '14px', color: '#999999' }}>{item.label}</span>
                      <span style={{ fontSize: '14px', fontWeight: '600', color: '#0b7a3b', textAlign: 'right' }}>{item.value}</span>
                    </div>
                  ));
                })()}
              </div>
            </div>
          </div>
        </div>

        {/* Section 2: Restaurant Card - hanya tampil jika vendor ada */}
        {product.vendor && (
          <div style={{ marginTop: '60px', background: '#ffffff', borderRadius: '18px', overflow: 'hidden' }}>
            <img src="/detail/store-banner.png" alt={product.vendor} style={{ width: '100%', height: '129px', objectFit: 'cover', display: 'block' }} />
            <div style={{ padding: '28px', display: 'flex', justifyContent: 'space-between' }}>
              <div style={{ display: 'flex', gap: '18px' }}>
                <div style={{ width: '57px', height: '57px', background: '#ffffff', borderRadius: '14px', display: 'flex', alignItems: 'center', justifyContent: 'center', boxShadow: '0 2px 8px rgba(0,0,0,0.08)', flexShrink: 0 }}>
                  <div style={{ width: '43px', height: '43px', background: '#eaf8ec', borderRadius: '14px', display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
                    <Store size={28} style={{ color: '#0b7a3b' }} />
                  </div>
                </div>
                <div>
                  <div style={{ display: 'flex', alignItems: 'center', gap: '8px', marginBottom: '6px', flexWrap: 'wrap' }}>
                    <h3 style={{ fontSize: '20px', fontWeight: '600', color: '#1d1d1d', margin: 0 }}>{product.vendor}</h3>
                    <div style={{ background: '#eaf8ec', padding: '2px 8px', borderRadius: '9999px', display: 'flex', alignItems: 'center', gap: '4px' }}>
                      <Check size={9} style={{ color: '#0b7a3b' }} />
                      <span style={{ fontSize: '9px', fontWeight: '600', color: '#0b7a3b' }}>Restoran Terverifikasi</span>
                    </div>
                    <div style={{ background: hasSafetyBadge ? safetyBadgeStyle.bg : '#f3f4f6', padding: '2px 10px', borderRadius: '9999px', display: 'flex', alignItems: 'center', gap: '4px' }}>
                      {hasSafetyBadge && safetyIcon(safety.level.key)}
                      <span style={{ fontSize: '10px', fontWeight: '600', color: hasSafetyBadge ? safetyBadgeStyle.color : '#6b7280' }}>
                        {hasSafetyBadge ? `Keamanan Ulasan (ML): ${safety.level.label}` : 'Keamanan Ulasan: Belum Cukup Data'}
                      </span>
                    </div>
                  </div>
                  {product.pickup_address && (
                    <div style={{ display: 'flex', alignItems: 'center', gap: '4px', fontSize: '10.7px', color: '#666666', marginBottom: '12px' }}>
                      <MapPin size={10} color="#666666" />
                      <span>{product.pickup_address}</span>
                    </div>
                  )}
                </div>
              </div>
              <div style={{ display: 'flex', gap: '9px', paddingTop: '4px' }}>
                <button style={{ height: '36px', padding: '0 14px', borderRadius: '11px', border: '1px solid #e8e8e8', background: '#ffffff', color: '#1d1d1d', fontSize: '14px', fontWeight: '500', cursor: 'pointer', display: 'flex', alignItems: 'center', gap: '6px' }}>
                  <MessageCircle size={17} color="#1d1d1d" />
                  Chat Resto
                </button>
                <button style={{ height: '36px', padding: '0 14px', borderRadius: '11px', border: 'none', background: '#0b7a3b', color: 'white', fontSize: '14px', fontWeight: '500', cursor: 'pointer', display: 'flex', alignItems: 'center', gap: '6px' }}>
                  <Store size={17} color="white" />
                  Lihat
                </button>
              </div>
            </div>
          </div>
        )}

        {/* Section 3: Reviews */}
        <div style={{ marginTop: '60px' }}>
          <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'flex-end', marginBottom: '28px', gap: '12px', flexWrap: 'wrap' }}>
            <div>
              <p style={{ fontSize: '14px', fontWeight: '600', color: '#0b7a3b', margin: '0 0 8px 0' }}>Apa kata pelanggan</p>
              <div style={{ display: 'flex', alignItems: 'center', gap: '10px', flexWrap: 'wrap' }}>
                <h2 style={{ fontSize: '20px', fontWeight: '600', color: '#1d1d1d', margin: 0 }}>Ulasan Pelanggan</h2>
                <span style={{ display: 'inline-flex', alignItems: 'center', gap: '5px', padding: '4px 10px', borderRadius: '9999px', fontSize: '11px', fontWeight: '600', background: hasSafetyBadge ? safetyBadgeStyle.bg : '#f3f4f6', color: hasSafetyBadge ? safetyBadgeStyle.color : '#6b7280' }}>
                  {hasSafetyBadge && safetyIcon(safety.level.key)}
                  {hasSafetyBadge ? `Keamanan Ulasan (ML): ${safety.level.label}` : 'Keamanan Ulasan: Belum Cukup Data'}
                </span>
              </div>
            </div>
            {displayReviews.length > 2 && (
              <button
                onClick={() => setShowAllReviews((prev) => !prev)}
                style={{ display: 'flex', alignItems: 'center', gap: '4px', background: 'none', border: 'none', color: '#0b7a3b', fontSize: '11.6px', fontWeight: '500', cursor: 'pointer' }}
              >
                {showAllReviews ? 'Tampilkan lebih sedikit' : `Lihat semua ${displayReviews.length} ulasan`}
                <ChevronRight size={11} />
              </button>
            )}
          </div>
          {displayReviews.length > 0 ? (
            <div style={{ display: 'flex', gap: '28px' }}>
              {/* Review Summary */}
              <div style={{ width: '229px', background: '#ffffff', borderRadius: '18px', padding: '21px' }}>
                <div style={{ fontSize: '43px', fontWeight: '700', color: '#1d1d1d', lineHeight: 1 }}>{reviewAverage}</div>
                <div style={{ display: 'flex', gap: '2px', margin: '8px 0' }}>
                  {[...Array(5)].map((_, i) => {
                    const rating = parseFloat(reviewAverage);
                    const filled = i < Math.floor(rating);
                    return <Star key={i} size={13} fill={filled ? "#ffb900" : "none"} stroke="#ffb900" />;
                  })}
                </div>
                <p style={{ fontSize: '10px', color: '#999999', margin: '8px 0 18px 0' }}>{displayReviews.length} ulasan terverifikasi</p>
                <div style={{ display: 'flex', flexDirection: 'column', gap: '7px' }}>
                  {(() => {
                    const distribution = [5, 4, 3, 2, 1].map(stars => {
                      const count = displayReviews.filter(r => r.rating === stars).length;
                      const width = displayReviews.length > 0 ? Math.round((count / displayReviews.length) * 100) : 0;
                      return { stars, count, width };
                    });
                    return distribution.map(item => (
                      <div key={item.stars} style={{ display: 'flex', alignItems: 'center', gap: '7px' }}>
                        <span style={{ fontSize: '10px', color: '#999999', width: '8px' }}>{item.stars}</span>
                        <Star size={9} fill="#ffb900" stroke="#ffb900" />
                        <div style={{ flex: 1, height: '5px', background: '#e8e8e8', borderRadius: '9999px', overflow: 'hidden' }}>
                          <div style={{ height: '100%', background: '#ffb900', width: `${item.width}%`, borderRadius: '9999px' }} />
                        </div>
                        <span style={{ fontSize: '10px', color: '#999999', width: '25px', textAlign: 'right' }}>{item.count}</span>
                      </div>
                    ));
                  })()}
                </div>
              </div>

              {/* Review Cards */}
              <div style={{ flex: 1, display: 'flex', flexDirection: 'column', gap: '14px' }}>
                {(showAllReviews ? displayReviews : displayReviews.slice(0, 2)).map((review, idx) => (
                  <div key={review.id || idx} style={{ background: '#ffffff', borderRadius: '18px', padding: '21px' }}>
                    <div style={{ display: 'flex', gap: '11px', marginBottom: '12px' }}>
                      <div style={{ width: '32px', height: '32px', borderRadius: '50%', background: '#0b7a3b', display: 'flex', alignItems: 'center', justifyContent: 'center', color: 'white', fontSize: '10.7px', fontWeight: '600' }}>
                        {(review.name || 'A').substring(0, 2).toUpperCase()}
                      </div>
                      <div style={{ flex: 1 }}>
                        <div style={{ fontSize: '11.6px', fontWeight: '600', color: '#1d1d1d' }}>{review.name || 'Anonim'}</div>
                        <div style={{ display: 'flex', gap: '2px', marginTop: '2px' }}>
                          {[...Array(5)].map((_, i) => (
                            <Star key={i} size={10} fill={i < review.rating ? "#ffb900" : "none"} stroke="#ffb900" />
                          ))}
                        </div>
                      </div>
                      <span style={{ fontSize: '10px', color: '#999999' }}>
                        {review.created_at
                          ? new Date(review.created_at).toLocaleDateString('id-ID', { day: 'numeric', month: 'short', year: 'numeric' })
                          : 'Baru-baru ini'}
                      </span>
                    </div>
                    <p style={{ fontSize: '11.6px', color: '#555555', lineHeight: '1.5', margin: 0 }}>
                      <ReviewComment comment={review.comment} />
                    </p>
                    {Array.isArray(review.review_keywords) && review.review_keywords.length > 0 && (
                      <div style={{ display: 'flex', flexWrap: 'wrap', gap: '6px', marginTop: '10px' }}>
                        {review.review_keywords.map((kw, kwIdx) => {
                          const lvl = String(kw.level || '').toUpperCase();
                          const chipStyle = lvl === 'GAWAT'
                            ? { bg: '#fee2e2', text: '#dc2626' }
                            : lvl === 'WARNING'
                              ? { bg: '#fef3c7', text: '#d97706' }
                              : { bg: '#eaf8ec', text: '#0b7a3b' };
                          return (
                            <span key={kw.id || kwIdx} style={{ fontSize: '10px', fontWeight: '600', padding: '2px 8px', borderRadius: '9999px', background: chipStyle.bg, color: chipStyle.text }}>
                              {kw.keyword} · {lvl || 'AMAN'}
                            </span>
                          );
                        })}
                      </div>
                    )}
                  </div>
                ))}
              </div>
            </div>
          ) : (
            <div style={{ background: '#ffffff', borderRadius: '18px', padding: '40px', textAlign: 'center' }}>
              <p style={{ fontSize: '14px', color: '#999999', margin: 0 }}>Belum ada ulasan untuk produk ini</p>
            </div>
          )}
        </div>

        {/* Section 4: Related Products - hanya tampil jika ada produk terkait */}
        {relatedProducts.length > 0 && (
          <div style={{ marginTop: '60px' }}>
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'flex-end', marginBottom: '28px' }}>
              <div>
                <p style={{ fontSize: '14px', fontWeight: '600', color: '#0b7a3b', margin: '0 0 8px 0' }}>Rescue lainnya di sekitar</p>
                <h2 style={{ fontSize: '20px', fontWeight: '600', color: '#1d1d1d', margin: 0 }}>Produk Terkait</h2>
              </div>
              <Link href="/marketplace" style={{ display: 'flex', alignItems: 'center', gap: '4px', background: 'none', border: 'none', color: '#0b7a3b', fontSize: '11.6px', fontWeight: '500', textDecoration: 'none' }}>
                Lihat semua
                <ChevronRight size={11} />
              </Link>
            </div>
            <div style={{ display: 'grid', gridTemplateColumns: 'repeat(4, 234px)', gap: '20px' }}>
              {relatedProducts.map((item) => {
                const timer = cardTimer(item, now);
                const time = rescueTimeParts(timer.seconds);
                const timerDisplay = `${String(time.hours).padStart(2, '0')}:${String(time.minutes).padStart(2, '0')}`;

                return (
                  <Link href={`/marketplace/${item.id}`} key={item.id} style={{ textDecoration: 'none' }}>
                    <div style={{ background: '#ffffff', borderRadius: '18px', overflow: 'hidden' }}>
                      <div style={{ position: 'relative', height: '174px', background: '#eaf8ec' }}>
                        <img src={item.photo_url || "/detail/related-1.png"} alt={item.name} style={{ width: '100%', height: '100%', objectFit: 'cover' }} />
                        {item.hasRealTimer && (
                          <div title={`${timer.label} ${timerDisplay}`} style={{ position: 'absolute', top: '12px', left: '12px', background: 'rgba(225, 113, 0, 0.9)', color: 'white', padding: '4px 7px', borderRadius: '9999px', fontSize: '9px', fontWeight: '700', display: 'flex', alignItems: 'center', gap: '3px' }}>
                            ⏱ {timer.label} {timerDisplay}
                          </div>
                        )}
                        {item.discountPercent > 0 && (
                          <div style={{ position: 'absolute', top: '12px', right: '12px', background: 'rgba(11, 122, 59, 0.9)', color: 'white', padding: '4px 7px', borderRadius: '9999px', fontSize: '9px', fontWeight: '700' }}>
                            {item.discountPercent}% OFF
                          </div>
                        )}
                        <button style={{ position: 'absolute', bottom: '12px', right: '12px', width: '25px', height: '25px', borderRadius: '50%', background: 'rgba(255, 255, 255, 0.9)', border: 'none', display: 'flex', alignItems: 'center', justifyContent: 'center', cursor: 'pointer' }}>
                          <Heart size={12} color="#1d1d1d" />
                        </button>
                      </div>
                      <div style={{ padding: '14px' }}>
                        <h3 style={{ fontSize: '11.6px', fontWeight: '600', color: '#1d1d1d', margin: '0 0 4px 0' }}>{item.name}</h3>
                        {item.vendor && (
                          <p style={{ fontSize: '9.9px', color: '#999999', margin: '0 0 8px 0' }}>{item.vendor}</p>
                        )}
                        {item.distanceKm != null && (
                          <div style={{ display: 'flex', alignItems: 'center', gap: '6px', marginBottom: '8px', fontSize: '9.9px', color: '#999999' }}>
                            <span>{item.distanceKm.toFixed(1)} km</span>
                          </div>
                        )}
                        <div style={{ display: 'flex', alignItems: 'baseline', gap: '6px' }}>
                          <span style={{ fontSize: '11.6px', fontWeight: '700', color: '#0b7a3b' }}>{formatRupiah(unitPrice(item))}</span>
                          {item.original_price > unitPrice(item) && (
                            <span style={{ fontSize: '9.9px', color: '#bbbbbb', textDecoration: 'line-through' }}>{formatRupiah(item.original_price)}</span>
                          )}
                        </div>
                        {item.recommendation_reason && (
                          <p style={{ fontSize: '9.9px', color: '#0b7a3b', fontWeight: '500', margin: '6px 0 0 0' }}>
                            {item.recommendation_reason}
                          </p>
                        )}
                      </div>
                    </div>
                  </Link>
                );
              })}
            </div>
          </div>
        )}
      </main>

      {/* Footer from beranda */}
      <footer className="beranda-footer">
        <div className="beranda-footer-container">
          <div className="beranda-footer-column-brand">
            <div className="beranda-footer-wordmark">SavePlate</div>
            <p className="beranda-footer-mission">
              Misi kami sederhana: Tidak boleh ada makanan enak yang terbuang sia-sia.
              Bergabunglah dengan ribuan penyelamat makanan lainnya di seluruh Indonesia.
            </p>
            <div className="beranda-footer-social">
              <button className="beranda-footer-social-btn" aria-label="Website">
                <svg width="16" height="16" viewBox="0 0 16 16" fill="none">
                  <path d="M8 0C3.58 0 0 3.58 0 8s3.58 8 8 8 8-3.58 8-8-3.58-8-8-8zm5.8 5h-1.9c-.2-1-.5-2-1-2.8 1.5.6 2.6 1.8 2.9 3.3zM8 2c.6 1 1.1 2.2 1.3 3.5H6.7C6.9 4.2 7.4 3 8 2zM2.3 9.5c-.2-.5-.3-1-.3-1.5s.1-1 .3-1.5h2.2c-.1.5-.1 1-.1 1.5s0 1 .1 1.5H2.3zm.9 2h1.9c.2 1 .5 2 1 2.8-1.5-.6-2.6-1.8-2.9-3.3zM5.1 5H3.2c.3-1.5 1.4-2.7 2.9-3.3-.5.8-.8 1.8-1 2.8zm2.9 9c-.6-1-1.1-2.2-1.3-3.5h2.6c-.2 1.3-.7 2.5-1.3 3.5zm1.5-5.5H5.5c-.1-.5-.1-1-.1-1.5s0-1 .1-1.5h4.8c.1.5.1 1 .1 1.5s0 1-.1 1.5zm.6 4.8c.5-.8.8-1.8 1-2.8h1.9c-.3 1.5-1.4 2.7-2.9 3.3zm1.4-4.8c.1-.5.1-1 .1-1.5s0-1-.1-1.5h2.2c.2.5.3 1 .3 1.5s-.1 1-.3 1.5h-2.2z" fill="#006a3f"/>
                </svg>
              </button>
              <button className="beranda-footer-social-btn" aria-label="Share">
                <svg width="16" height="16" viewBox="0 0 16 16" fill="none">
                  <path d="M13 10c-.8 0-1.5.3-2 .8L6.5 8.3c.1-.3.1-.5.1-.8s0-.5-.1-.8L11 4.2c.5.5 1.2.8 2 .8 1.7 0 3-1.3 3-3s-1.3-3-3-3-3 1.3-3 3c0 .3 0 .5.1.8L5 5.3C4.5 4.8 3.8 4.5 3 4.5c-1.7 0-3 1.3-3 3s1.3 3 3 3c.8 0 1.5-.3 2-.8l4.5 2.5c-.1.3-.1.5-.1.8 0 1.7 1.3 3 3 3s3-1.3 3-3-1.3-3-3-3z" fill="#006a3f"/>
                </svg>
              </button>
              <button className="beranda-footer-social-btn" aria-label="Chat">
                <svg width="16" height="16" viewBox="0 0 16 16" fill="none">
                  <path d="M14 1H2C1.4 1 1 1.4 1 2v9c0 .6.4 1 1 1h3v3l3-3h6c.6 0 1-.4 1-1V2c0-.6-.4-1-1-1zM5 8H4V7h1v1zm3 0H7V7h1v1zm3 0h-1V7h1v1z" fill="#006a3f"/>
                </svg>
              </button>
            </div>
          </div>

          <div className="beranda-footer-column">
            <h4>Layanan Kami</h4>
            <Link href="/marketplace">Daftar Marketplace</Link>
            <Link href="/marketplace">Daftar Sebagai Mitra Donasi</Link>
            <Link href="/marketplace">Voucher & Promo</Link>
            <Link href="/marketplace">Catering Sisa</Link>
          </div>

          <div className="beranda-footer-column">
            <h4>Informasi</h4>
            <Link href="/marketplace">Tentang Kami</Link>
            <Link href="/help-center">Bantuan & FAQ</Link>
            <Link href="/marketplace">Syarat & Ketentuan</Link>
            <Link href="/marketplace">Kebijakan Privasi</Link>
          </div>

          <div className="beranda-footer-column">
            <h4>Dapatkan Informasi terbaru</h4>
            <p className="beranda-footer-newsletter-desc">
              Dapatkan info flash deal dan update promo penyelamatan makanan langsung di emailmu.
            </p>
            <div className="beranda-footer-newsletter">
              <input
                type="email"
                placeholder="Email kamu"
                className="beranda-footer-newsletter-input"
              />
              <button className="beranda-footer-newsletter-btn" aria-label="Subscribe">
                <svg width="16" height="16" viewBox="0 0 16 16" fill="none">
                  <path d="M15.8 0.2c-.2-.2-.5-.3-.8-.2L0.4 5.6c-.3.1-.5.4-.5.7 0 .3.2.6.5.7l4.8 2.1L7.3 14c.1.3.4.5.7.5.3 0 .6-.2.7-.5L15.8 1c.1-.3.1-.6 0-.8z" fill="white"/>
                </svg>
              </button>
            </div>
            <div className="beranda-footer-badges">
              <img src="/footer/badge-1.png" alt="App Store" className="beranda-footer-badge" />
              <img src="/footer/badge-2.png" alt="Google Play" className="beranda-footer-badge" />
            </div>
          </div>
        </div>

        <div className="beranda-footer-bottom">
          <span>© 2026 SavePlate Platform. Proudly Made In Indonesia for the Earth.</span>
          <div className="beranda-footer-bottom-links">
            <span>SECURITY</span>
            <span>SITEMAP</span>
            <span>COOKIES</span>
          </div>
        </div>
      </footer>

      {notice && <div className="saveplate-toast" role="status">✓ {notice}</div>}
    </div>
  );
}