"use client";

import { useState, useEffect, useId, useRef, Suspense } from "react";
import { useSearchParams } from "next/navigation";
import Link from "next/link";
import Image from "next/image";
import {
  Search,
  MapPin,
  ChevronDown,
  Clock,
  Star,
  ChevronRight,
  SlidersHorizontal,
  ShoppingCart,
  RefreshCw,
} from "lucide-react";
import { fetchMarketplaceProducts, fetchRecommendedProducts, computeProductScore, filterMarketplaceProducts, selectRecommendedProducts, acmfrLabels, acmfrChipLabel, cardTimer, closingSoon, urgencyLabel } from "@/lib/marketplace";
import { unitPrice, isAutoDiscounted } from "@/lib/pricing";
import { PRODUCT_CATEGORIES, SUPPORTED_CITIES, normalizeCategory } from "@/lib/constants";
import { deriveRestaurantSafety, normalizeSafetyLevel } from "@/lib/reviews";
import { useCart } from "@/lib/CartContext";
import SavePlateNavbar from "@/components/navbar/SavePlateNavbar";
import BuyerLocationBar, { useBuyerLocation } from "@/components/molecules/BuyerLocationBar";

// Ikon dan warna per kategori, urutan sama dengan PRODUCT_CATEGORIES.
const CATEGORY_STYLES = [
  ["resto", "#fff7ed", "#ea580c"],
  ["bakery", "#ecfdf5", "#059669"],
  ["drinks", "#ecfeff", "#0891b2"],
  ["snacks", "#eff6ff", "#2563eb"],
  ["vegan", "#fef2f2", "#dc2626"],
  ["fruits", "#f0fdf4", "#16a34a"],
  ["cafe", "#fefce8", "#ca8a04"],
  ["dessert", "#fdf2f8", "#db2777"],
];
const categories = PRODUCT_CATEGORIES.map((name, i) => {
  const [icon, bgColor, iconColor] = CATEGORY_STYLES[i];
  return { name, icon: `/categories/${icon}.svg`, bgColor, iconColor };
});

// K8: WASPADA tidak menurunkan peringkat, tapi pembeli diberi tahu. Hover (desktop) atau ketuk.
function WaspadaBadge() {
  const [open, setOpen] = useState(false);
  const tipId = useId();
  return (
    <span className="acmfr-waspada">
      <button
        type="button"
        aria-expanded={open}
        aria-describedby={tipId}
        onClick={() => setOpen((prev) => !prev)}
        onBlur={() => setOpen(false)}
      >
        ⚠ WASPADA
      </button>
      <span id={tipId} role="tooltip" className={open ? "is-open" : ""}>
        Ada keluhan pembeli tentang penjual ini dalam 30 hari terakhir. Cek kondisi makanan saat mengambil.
      </span>
    </span>
  );
}

// API gagal: tampilkan error + coba lagi, bukan data tiruan.
function LoadError({ title, onRetry }) {
  return (
    <div role="alert" style={{
      textAlign: "center",
      padding: "32px 24px",
      backgroundColor: "#fef2f2",
      borderRadius: "15px",
      border: "1px solid #fecaca",
    }}>
      <p style={{ fontSize: "16px", fontWeight: 600, color: "#991b1b", marginBottom: "8px" }}>{title}</p>
      <p style={{ fontSize: "14px", color: "#7f1d1d", marginBottom: "16px" }}>
        Server tidak terjangkau. Periksa koneksi lalu coba lagi.
      </p>
      <button
        type="button"
        onClick={onRetry}
        style={{
          backgroundColor: "#16a34a",
          color: "#fff",
          fontSize: "14px",
          fontWeight: 700,
          padding: "8px 18px",
          borderRadius: "10px",
          border: "none",
          cursor: "pointer",
          display: "inline-flex",
          alignItems: "center",
          gap: "6px",
        }}
      >
        <RefreshCw size={14} aria-hidden="true" /> Coba Lagi
      </button>
    </div>
  );
}

function MarketplaceContent() {
  const searchParams = useSearchParams();
  const { count } = useCart();
  const [allProducts, setAllProducts] = useState([]);
  const [dataSource, setDataSource] = useState("api");
  const [rec, setRec] = useState({ products: [], mode: "cold_start", source: "loading" });
  const [reloadTick, setReloadTick] = useState(0);
  const location = useBuyerLocation();
  const { city, coords } = location;
  const [searchTerm, setSearchTerm] = useState("");
  const [selectedCategory, setSelectedCategory] = useState("Semua");
  const [sortMode, setSortMode] = useState("default");
  const [sortDropdownOpen, setSortDropdownOpen] = useState(false);
  const [promoActive, setPromoActive] = useState(false);
  const [ratingActive, setRatingActive] = useState(false);
  const [distanceActive, setDistanceActive] = useState(false);
  const [openNowActive, setOpenNowActive] = useState(false);
  const [elapsed, setElapsed] = useState(0);
  const [now, setNow] = useState(() => Date.now());
  const sortDropdownRef = useRef(null);

  // Fetch products
  useEffect(() => {
    fetchMarketplaceProducts().then((result) => {
      setAllProducts(result.products || []);
      setDataSource(result.source || "api");
    });
  }, []);

  // Fetch ML #2 recommendations (debounced on search/category)
  useEffect(() => {
    let active = true;
    const timer = setTimeout(() => {
      fetchRecommendedProducts({
        q: searchTerm,
        category: selectedCategory,
        limit: 4,
        city,
        lat: coords?.lat,
        lon: coords?.lon,
      }).then((res) => {
        if (active) setRec(res);
      });
    }, 250);
    return () => {
      active = false;
      clearTimeout(timer);
    };
  }, [searchTerm, selectedCategory, city, coords, reloadTick]);

  // Read category & search from query params on mount
  useEffect(() => {
    let active = true;
    const categoryParam = searchParams.get("category");
    const searchParam = searchParams.get("search");
    if ((categoryParam && categoryParam !== "Semua") || searchParam) {
      queueMicrotask(() => {
        if (!active) return;
        // Link lama memakai alias ("Bakery"); alias tak dikenal ("UMKM") = tanpa filter.
        if (categoryParam && categoryParam !== "Semua") setSelectedCategory(normalizeCategory(categoryParam) ?? "Semua");
        if (searchParam) setSearchTerm(searchParam);
      });
    }
    return () => {
      active = false;
    };
  }, [searchParams]);

  useEffect(() => {
    const timer = setInterval(() => {
      setElapsed((e) => e + 1);
      setNow(Date.now());
    }, 1000);
    return () => clearInterval(timer);
  }, []);

  // Close dropdown on click outside
  useEffect(() => {
    const handleClickOutside = (event) => {
      if (sortDropdownRef.current && !sortDropdownRef.current.contains(event.target)) {
        setSortDropdownOpen(false);
      }
    };
    if (sortDropdownOpen) {
      document.addEventListener("mousedown", handleClickOutside);
    }
    return () => {
      document.removeEventListener("mousedown", handleClickOutside);
    };
  }, [sortDropdownOpen]);

  // Close dropdown on Escape key
  useEffect(() => {
    const handleEscape = (event) => {
      if (event.key === "Escape") {
        setSortDropdownOpen(false);
      }
    };
    if (sortDropdownOpen) {
      document.addEventListener("keydown", handleEscape);
    }
    return () => {
      document.removeEventListener("keydown", handleEscape);
    };
  }, [sortDropdownOpen]);

  // Data API belum membawa jarak: tanpa data, filter jarak selalu kosong, jadi disembunyikan.
  const hasDistance = allProducts.some((p) => p.distanceKm != null);

  // Apply filtering
  const effectiveSort = sortMode === "nearest" && !hasDistance ? "default" : sortMode;
  const products = filterMarketplaceProducts(allProducts, {
    search: searchTerm,
    category: selectedCategory,
    sort: effectiveSort,
    promo: promoActive,
    minRating: ratingActive ? 4.5 : null,
    maxDistanceKm: distanceActive && hasDistance ? 1 : null,
    openNow: openNowActive,
  });

  // Handlers
  const handleSearch = () => {
    // Filtering is reactive, no action needed
  };

  const handleSearchKeyDown = (e) => {
    if (e.key === "Enter") {
      handleSearch();
    }
  };

  const handleSortClick = () => {
    setSortDropdownOpen((prev) => !prev);
  };

  const handleSortSelect = (mode) => {
    setSortMode(mode);
    setSortDropdownOpen(false);
  };

  const handleCategoryClick = (categoryName) => {
    setSelectedCategory((prev) => (prev === categoryName ? "Semua" : categoryName));
  };

  const handlePromoToggle = () => {
    setPromoActive((prev) => !prev);
  };

  const handleRatingToggle = () => {
    setRatingActive((prev) => !prev);
  };

  const handleDistanceToggle = () => {
    setDistanceActive((prev) => !prev);
  };

  const handleOpenNowToggle = () => {
    setOpenNowActive((prev) => !prev);
  };

  const handleResetAllFilters = () => {
    setSearchTerm("");
    setSelectedCategory("Semua");
    setSortMode("default");
    setPromoActive(false);
    setRatingActive(false);
    setDistanceActive(false);
    setOpenNowActive(false);
  };

  const handleRetry = () => {
    fetchMarketplaceProducts().then((result) => {
      setAllProducts(result.products || []);
      setDataSource(result.source || "api");
    });
    setReloadTick((tick) => tick + 1);
  };

  const sortLabel = effectiveSort === "nearest" ? "Terdekat" : effectiveSort === "lowest-price" ? "Termurah" : "Terpopuler";

  const formatTimer = (seconds) => {
    const h = Math.floor(seconds / 3600);
    const m = Math.floor((seconds % 3600) / 60);
    const s = seconds % 60;
    return `${String(h).padStart(2, "0")}:${String(m).padStart(2, "0")}:${String(s).padStart(2, "0")}`;
  };

  const getFoodScoreBadge = (score) => {
    if (score >= 80) return { text: "Sangat Layak", color: "#10b981" };
    if (score >= 60) return { text: "Layak", color: "#3b82f6" };
    if (score >= 35) return { text: "Segera Ambil", color: "#f59e0b" };
    return { text: "Kritis", color: "#ef4444" };
  };

  const nearbyProducts = products.slice(0, 12);
  // Gunakan rekomendasi ML #2 dari backend bila tersedia, fallback ke selector lokal.
  const isAcmfr = rec.ranker === "acmfr";
  const recError = rec.source === "error";
  const activeApiRecommended = rec.source === "api"
    ? rec.products.filter((p) => {
        const { score, remainingSeconds } = computeProductScore(p, now, elapsed);
        return score > 0 && remainingSeconds > 0;
      })
    : [];
  // AC-MFR kosong berarti memang tidak ada yang layak: jangan diisi selector lokal.
  const recommendedProducts = recError
    ? []
    : isAcmfr || activeApiRecommended.length > 0
    ? activeApiRecommended
    : selectRecommendedProducts(products, { now, elapsedSeconds: elapsed });
  const needsCity = isAcmfr && Boolean(rec.reasonCode) && !city;
  const recModeLabel = isAcmfr
    ? acmfrChipLabel(rec.userStatus)
    : rec.mode === "personalized"
    ? "Dipersonalisasi AI"
    : rec.mode === "query"
      ? "Relevan Pencarian"
      : "Smart Ranking AI";

  return (
    <div className="beranda-page">
      <SavePlateNavbar />

      <section className="beranda-section">
        <div className="beranda-container">
          <div style={{ marginBottom: "8px" }}>
            <div style={{
              position: "relative",
              width: "100%",
              height: "54px",
              backgroundColor: "#fff",
              borderRadius: "22px",
              display: "flex",
              alignItems: "center",
              paddingLeft: "20px",
              paddingRight: "8px",
              border: "1px solid #e8e8e8",
            }}>
              <Search size={18} color="#6b7280" />
              <input
                type="text"
                placeholder="Cari makanan atau resto terdekat..."
                value={searchTerm}
                onChange={(e) => setSearchTerm(e.target.value)}
                onKeyDown={handleSearchKeyDown}
                style={{
                  flex: 1,
                  border: "none",
                  outline: "none",
                  fontSize: "15px",
                  color: "#151c27",
                  marginLeft: "12px",
                  backgroundColor: "transparent",
                }}
              />
              <button
                onClick={handleSearch}
                style={{
                  backgroundColor: "#16a34a",
                  color: "#fff",
                  fontSize: "15px",
                  fontWeight: 700,
                  padding: "10px 24px",
                  borderRadius: "15px",
                  border: "none",
                  cursor: "pointer",
                }}
              >
                Cari
              </button>
            </div>
          </div>

          <BuyerLocationBar location={location} />

          <div style={{
            display: "flex",
            alignItems: "center",
            gap: "12px",
            flexWrap: "wrap",
          }}>
            <div ref={sortDropdownRef} style={{ position: "relative" }}>
              <button
                onClick={handleSortClick}
                style={{
                  backgroundColor: "#f5f3f3",
                  color: "#3e4941",
                  fontSize: "12px",
                  fontWeight: 700,
                  padding: "8px 16px",
                  borderRadius: "999px",
                  border: "none",
                  cursor: "pointer",
                  display: "flex",
                  alignItems: "center",
                  gap: "6px",
                }}
              >
                Urutkan: {sortLabel}
                <ChevronDown size={14} />
              </button>

              {sortDropdownOpen && (
                <div className="beranda-sort-dropdown">
                  <button
                    onClick={() => handleSortSelect("default")}
                    className={`beranda-sort-option ${effectiveSort === "default" ? "is-active" : ""}`}
                  >
                    Terpopuler
                  </button>
                  {hasDistance && (
                    <button
                      onClick={() => handleSortSelect("nearest")}
                      className={`beranda-sort-option ${effectiveSort === "nearest" ? "is-active" : ""}`}
                    >
                      Terdekat
                    </button>
                  )}
                  <button
                    onClick={() => handleSortSelect("lowest-price")}
                    className={`beranda-sort-option ${effectiveSort === "lowest-price" ? "is-active" : ""}`}
                  >
                    Termurah
                  </button>
                </div>
              )}
            </div>

            <div style={{
              width: "1px",
              height: "24px",
              backgroundColor: "#bdcabe",
            }}></div>

            <button
              onClick={handlePromoToggle}
              style={{
                backgroundColor: promoActive ? "rgba(6,134,81,0.10)" : "#fff",
                color: promoActive ? "#006a3f" : "#3e4941",
                fontSize: "12px",
                fontWeight: 700,
                padding: "8px 16px",
                borderRadius: "999px",
                border: promoActive ? "none" : "1px solid #e8e8e8",
                cursor: "pointer",
                transition: "all 0.2s",
              }}
            >
              Promo
            </button>

            <button
              onClick={handleRatingToggle}
              style={{
                backgroundColor: ratingActive ? "rgba(6,134,81,0.10)" : "#fff",
                color: ratingActive ? "#006a3f" : "#3e4941",
                fontSize: "12px",
                fontWeight: 700,
                padding: "8px 16px",
                borderRadius: "999px",
                border: ratingActive ? "none" : "1px solid #e8e8e8",
                cursor: "pointer",
                transition: "all 0.2s",
              }}
            >
              Rating 4.5+
            </button>

            {hasDistance && (
              <button
                onClick={handleDistanceToggle}
                style={{
                  backgroundColor: distanceActive ? "rgba(6,134,81,0.10)" : "#fff",
                  color: distanceActive ? "#006a3f" : "#3e4941",
                  fontSize: "12px",
                  fontWeight: 700,
                  padding: "8px 16px",
                  borderRadius: "999px",
                  border: distanceActive ? "none" : "1px solid #e8e8e8",
                  cursor: "pointer",
                  transition: "all 0.2s",
                }}
              >
                Di bawah 1 km
              </button>
            )}

            <button
              onClick={handleOpenNowToggle}
              style={{
                backgroundColor: openNowActive ? "rgba(6,134,81,0.10)" : "#fff",
                color: openNowActive ? "#006a3f" : "#3e4941",
                fontSize: "12px",
                fontWeight: 700,
                padding: "8px 16px",
                borderRadius: "999px",
                border: openNowActive ? "none" : "1px solid #e8e8e8",
                cursor: "pointer",
                transition: "all 0.2s",
              }}
            >
              Buka Sekarang
            </button>

            <button
              onClick={handleResetAllFilters}
              style={{
                backgroundColor: "#fff",
                color: "#3e4941",
                fontSize: "12px",
                fontWeight: 700,
                padding: "8px 16px",
                borderRadius: "999px",
                border: "1px solid #e8e8e8",
                cursor: "pointer",
                display: "flex",
                alignItems: "center",
                gap: "6px",
                marginLeft: "auto",
                transition: "all 0.2s",
              }}
            >
              <SlidersHorizontal size={14} />
              Semua Filter
            </button>
          </div>
        </div>
      </section>

      <section className="beranda-section">
        <div className="beranda-container">
          <div className="beranda-section-header">
            <h2>Jelajahi Kategori</h2>
            <Link href="/marketplace" className="beranda-link">
              Lihat Semua <ChevronRight size={16} />
            </Link>
          </div>
          <div className="beranda-categories beranda-categories-8">
            {categories.map((cat) => (
              <button
                key={cat.name}
                onClick={() => handleCategoryClick(cat.name)}
                className="beranda-category"
                style={{
                  opacity: selectedCategory === cat.name ? 1 : selectedCategory === "Semua" ? 1 : 0.5,
                  transform: selectedCategory === cat.name ? "scale(1.05)" : "scale(1)",
                  transition: "all 0.2s ease",
                }}
              >
                <div
                  className="beranda-category-circle"
                  style={{ backgroundColor: cat.bgColor }}
                >
                  <span
                    className="beranda-category-icon"
                    style={{
                      backgroundColor: cat.iconColor,
                      maskImage: `url(${cat.icon})`,
                      WebkitMaskImage: `url(${cat.icon})`,
                    }}
                  />
                </div>
                <span className="beranda-category-name">{cat.name}</span>
              </button>
            ))}
          </div>
        </div>
      </section>

      <section className="beranda-section">
        <div className="beranda-container">
          <div className="beranda-section-header">
            <h2>Semua Makanan</h2>
            <Link href="/marketplace" className="beranda-link">
              Lihat Semua <ChevronRight size={16} />
            </Link>
          </div>
          {dataSource === "error" ? (
            <LoadError title="Gagal memuat daftar makanan" onRetry={handleRetry} />
          ) : products.length === 0 ? (
            <div style={{
              textAlign: "center",
              padding: "48px 24px",
              backgroundColor: "#f9fafb",
              borderRadius: "15px",
              border: "1px solid #e5e7eb",
            }}>
              <p style={{ fontSize: "16px", fontWeight: 600, color: "#1f2937", marginBottom: "8px" }}>
                Tidak ada produk ditemukan
              </p>
              <p style={{ fontSize: "14px", color: "#6b7280" }}>
                Coba ubah pencarian atau filter kategori
              </p>
            </div>
          ) : null}
          <div className="beranda-products-grid">
            {nearbyProducts.map((product) => {
              const { score } = computeProductScore(product, now, elapsed);
              const badge = getFoodScoreBadge(score);
              const timer = cardTimer(product, now);
              const timerColor = timer.seconds < 3600 ? "#ba1a1a" : timer.seconds < 10800 ? "#f59e0b" : "#16a34a";
              const hasReviews = product.reviews && product.reviews.length > 0;
              const rating = hasReviews ? product.rating : null;
              const discountPercent = product.discountPercent;
              const urgency = urgencyLabel(product, now);

              // Safety badge (PRD 12.7)
              const showSafetyBadge = Boolean(normalizeSafetyLevel(product.safety_level)) || (product.reviews && product.reviews.length >= 3);
              const safetyData = showSafetyBadge ? deriveRestaurantSafety(product.reviews || [], product.safety_level) : null;
              const safetyColor = safetyData?.level.key === "aman" ? "#16a34a" : safetyData?.level.key === "warning" ? "#f59e0b" : "#ef4444";

              return (
                <div key={product.id} className="beranda-product-card">
                  <Link href={`/marketplace/${product.id}`} className="beranda-product-link">
                    <div className="beranda-product-image">
                      <img src={product.photo_url} alt={product.name} />
                      {product.hasRealTimer && (
                        <div className="beranda-product-badges">
                          <span
                            className="beranda-badge-timer"
                            style={{ backgroundColor: timerColor, color: "#fff" }}
                            title={`${timer.label} ${formatTimer(timer.seconds)}`}
                          >
                            <Clock size={12} aria-hidden="true" /> {timer.label} {formatTimer(timer.seconds)}
                          </span>
                          {safetyData && (
                            <span
                              className="beranda-badge-timer"
                              style={{ backgroundColor: safetyColor, color: "#fff", marginLeft: "4px" }}
                            >
                              {safetyData.level.label}
                            </span>
                          )}
                        </div>
                      )}
                      {!product.hasRealTimer && safetyData && (
                        <div className="beranda-product-badges">
                          <span
                            className="beranda-badge-timer"
                            style={{ backgroundColor: safetyColor, color: "#fff" }}
                          >
                            {safetyData.level.label}
                          </span>
                        </div>
                      )}
                      {score !== undefined && (
                        <span
                          className="beranda-badge-foodscore"
                          style={{ backgroundColor: score >= 70 ? "#16a34a" : "#f0d944" }}
                        >
                          <span className="beranda-badge-foodscore-icon">●</span>
                          FRS {Math.round(score)}%
                        </span>
                      )}
                    </div>
                    <div className="beranda-product-info">
                      <div className="beranda-product-title-row">
                        <h3>{product.name}</h3>
                        {rating != null && (
                          <div className="beranda-product-rating">
                            <Star size={9} fill="#16a34a" color="#16a34a" />
                            <span>{rating.toFixed(1)}</span>
                          </div>
                        )}
                      </div>
                      {(product.vendor || product.distanceKm != null) && (
                        <p className="beranda-product-vendor">
                          <MapPin size={9} />
                          {product.vendor && <span> {product.vendor}</span>}
                          {product.vendor && product.distanceKm != null && <span> •</span>}
                          {product.distanceKm != null && <span> {product.distanceKm} km</span>}
                        </p>
                      )}
                      {Number.isFinite(product.stock) && (
                        <span className={`beranda-product-stock${product.stock <= 3 ? ' is-low' : ''}`}>
                          Sisa {product.stock} porsi
                        </span>
                      )}
                      {urgency && (
                        <div className="acmfr-labels">
                          <span className={`acmfr-label is-${urgency.type}`}>{urgency.text}</span>
                        </div>
                      )}
                      {(product.recommendation_reason || product.smart_score != null) && (
                        <p style={{ fontSize: "11px", color: "#006a3f", fontWeight: 600, margin: "4px 0 6px 0", lineHeight: 1.3 }}>
                          {product.smart_score != null ? `Smart Score ${Math.round(product.smart_score)}` : ""}
                          {product.smart_score != null && product.recommendation_reason ? " · " : ""}
                          {product.recommendation_reason || ""}
                        </p>
                      )}
                      <div className="beranda-product-footer">
                        <div className="beranda-product-price">
                          <div className="beranda-price-old-row">
                            <span className="beranda-price-original">
                              Rp {product.original_price?.toLocaleString("id-ID") || "30.000"}
                            </span>
                            <span className="beranda-price-discount">-{discountPercent}%</span>
                          </div>
                          <span className="beranda-price-rescue">
                            Rp {unitPrice(product).toLocaleString("id-ID")}
                          </span>
                          {isAutoDiscounted(product) && (
                            <span style={{ display: "block", fontSize: "10px", fontWeight: 600, color: "#0b7a3b" }}>Harga turun otomatis</span>
                          )}
                        </div>
                      </div>
                    </div>
                  </Link>
                  <button
                    className="beranda-product-cart"
                    disabled={timer.ended}
                    onClick={(e) => {
                      e.preventDefault();
                      window.location.href = `/marketplace/${product.id}`;
                    }}
                    aria-label="Tambah ke keranjang"
                  >
                    <ShoppingCart size={17} />
                  </button>
                </div>
              );
            })}
          </div>
        </div>
      </section>

      <section className="beranda-section">
        <div className="beranda-container">
          <div className="beranda-section-header">
            <div style={{ display: "flex", alignItems: "center", gap: "10px", flexWrap: "wrap" }}>
              <h2>Makanan Rekomendasi</h2>
              {rec.source === "api" && (
                <span style={{
                  fontSize: "11px",
                  fontWeight: 700,
                  color: "#006a3f",
                  backgroundColor: "rgba(6,134,81,0.10)",
                  padding: "4px 10px",
                  borderRadius: "999px",
                }}>
                  {recModeLabel}
                </span>
              )}
            </div>
            <Link href="/marketplace" className="beranda-link">
              Lihat Semua <ChevronRight size={16} />
            </Link>
          </div>
          {recError ? (
            <LoadError title="Gagal memuat rekomendasi" onRetry={handleRetry} />
          ) : recommendedProducts.length === 0 ? (
            <div style={{
              textAlign: "center",
              padding: "32px 24px",
              backgroundColor: "#f9fafb",
              borderRadius: "12px",
              border: "1px solid #e5e7eb",
            }}>
              {!isAcmfr ? (
                <p style={{ fontSize: "14px", color: "#6b7280" }}>
                  Tidak ada rekomendasi tersedia saat ini
                </p>
              ) : (
                <>
                  <p style={{ fontSize: "16px", fontWeight: 600, color: "#1f2937", marginBottom: "8px" }}>
                    {needsCity ? "Pilih kotamu dulu" : "Belum ada makanan yang bisa diambil tepat waktu di sekitarmu"}
                  </p>
                  <p style={{ fontSize: "14px", color: "#6b7280" }}>
                    {needsCity
                      ? "Rekomendasi hanya menampilkan makanan yang bisa diambil di kotamu."
                      : "Coba ganti kota atau lokasimu."}
                  </p>
                  <div className="buyer-location" style={{ justifyContent: "center", marginTop: "12px", marginBottom: 0 }}>
                    {SUPPORTED_CITIES.filter((c) => c !== city).map((c) => (
                      <button key={c} type="button" onClick={() => location.setCity(c)}>
                        {needsCity ? c : `Lihat di ${c}`}
                      </button>
                    ))}
                    {!needsCity && coords && (
                      <button type="button" onClick={location.clearCoords}>Matikan lokasi saya</button>
                    )}
                  </div>
                </>
              )}
            </div>
          ) : (
            <div className="beranda-products-grid">
            {recommendedProducts.map((item) => {
              // Render regular product card (same as nearbyProducts)
              const product = item;
              const { score } = computeProductScore(product, now, elapsed);
              const badge = getFoodScoreBadge(score);
              const timer = cardTimer(product, now);
              const timerColor = timer.seconds < 3600 ? "#ba1a1a" : timer.seconds < 10800 ? "#f59e0b" : "#16a34a";
              const hasReviews = product.reviews && product.reviews.length > 0;
              const rating = hasReviews ? product.rating : null;
              const discountPercent = product.discountPercent;
              // Mode AC-MFR sudah menampilkan chip urgensi lewat acmfrLabels.
              const urgency = isAcmfr ? null : urgencyLabel(product, now);

              // Safety badge (PRD 12.7)
              const showSafetyBadge = Boolean(normalizeSafetyLevel(product.safety_level)) || (product.reviews && product.reviews.length >= 3);
              const isWaspada = isAcmfr && product.acmfr?.safety === "WASPADA";
              // Badge WASPADA menggantikan badge "Warning" lama.
              const safetyData = showSafetyBadge && !isWaspada ? deriveRestaurantSafety(product.reviews || [], product.safety_level) : null;
              const safetyColor = safetyData?.level.key === "aman" ? "#16a34a" : safetyData?.level.key === "warning" ? "#f59e0b" : "#ef4444";

              return (
                <div key={product.id} className="beranda-product-card">
                  <Link href={`/marketplace/${product.id}`} className="beranda-product-link">
                    <div className="beranda-product-image">
                      <img src={product.photo_url} alt={product.name} />
                      {product.hasRealTimer && (
                        <div className="beranda-product-badges">
                          <span
                            className="beranda-badge-timer"
                            style={{ backgroundColor: timerColor, color: "#fff" }}
                            title={`${timer.label} ${formatTimer(timer.seconds)}`}
                          >
                            <Clock size={12} aria-hidden="true" /> {timer.label} {formatTimer(timer.seconds)}
                          </span>
                          {safetyData && (
                            <span
                              className="beranda-badge-timer"
                              style={{ backgroundColor: safetyColor, color: "#fff", marginLeft: "4px" }}
                            >
                              {safetyData.level.label}
                            </span>
                          )}
                        </div>
                      )}
                      {!product.hasRealTimer && safetyData && (
                        <div className="beranda-product-badges">
                          <span
                            className="beranda-badge-timer"
                            style={{ backgroundColor: safetyColor, color: "#fff" }}
                          >
                            {safetyData.level.label}
                          </span>
                        </div>
                      )}
                      {score !== undefined && (
                        <span
                          className="beranda-badge-foodscore"
                          style={{ backgroundColor: score >= 70 ? "#16a34a" : "#f0d944" }}
                        >
                          <span className="beranda-badge-foodscore-icon">●</span>
                          FRS {Math.round(score)}%
                        </span>
                      )}
                    </div>
                    <div className="beranda-product-info">
                      <div className="beranda-product-title-row">
                        <h3>{product.name}</h3>
                        {rating != null && (
                          <div className="beranda-product-rating">
                            <Star size={9} fill="#16a34a" color="#16a34a" />
                            <span>{rating.toFixed(1)}</span>
                          </div>
                        )}
                      </div>
                      {(product.vendor || product.distanceKm != null) && (
                        <p className="beranda-product-vendor">
                          <MapPin size={9} />
                          {product.vendor && <span> {product.vendor}</span>}
                          {product.vendor && product.distanceKm != null && <span> •</span>}
                          {product.distanceKm != null && <span> {product.distanceKm} km</span>}
                        </p>
                      )}
                      {Number.isFinite(product.stock) && (
                        <span className={`beranda-product-stock${product.stock <= 3 ? ' is-low' : ''}`}>
                          Sisa {product.stock} porsi
                        </span>
                      )}
                      {urgency && (
                        <div className="acmfr-labels">
                          <span className={`acmfr-label is-${urgency.type}`}>{urgency.text}</span>
                        </div>
                      )}
                      {isAcmfr ? (
                        <div className="acmfr-labels">
                          {acmfrLabels(product.acmfr, closingSoon(product, now)).map((label) => (
                            <span key={label.type} className={`acmfr-label is-${label.type}`}>{label.text}</span>
                          ))}
                        </div>
                      ) : (product.recommendation_reason || product.smart_score != null) && (
                        <p style={{ fontSize: "11px", color: "#006a3f", fontWeight: 600, margin: "4px 0 6px 0", lineHeight: 1.3 }}>
                          {product.smart_score != null ? `Smart Score ${Math.round(product.smart_score)}` : ""}
                          {product.smart_score != null && product.recommendation_reason ? " · " : ""}
                          {product.recommendation_reason || ""}
                        </p>
                      )}
                      <div className="beranda-product-footer">
                        <div className="beranda-product-price">
                          <div className="beranda-price-old-row">
                            <span className="beranda-price-original">
                              Rp {product.original_price?.toLocaleString("id-ID") || "30.000"}
                            </span>
                            <span className="beranda-price-discount">-{discountPercent}%</span>
                          </div>
                          <span className="beranda-price-rescue">
                            Rp {unitPrice(product).toLocaleString("id-ID")}
                          </span>
                          {isAutoDiscounted(product) && (
                            <span style={{ display: "block", fontSize: "10px", fontWeight: 600, color: "#0b7a3b" }}>Harga turun otomatis</span>
                          )}
                        </div>
                      </div>
                    </div>
                  </Link>
                  {isWaspada && <WaspadaBadge />}
                  <button
                    className="beranda-product-cart"
                    disabled={timer.ended}
                    onClick={(e) => {
                      e.preventDefault();
                      window.location.href = `/marketplace/${product.id}`;
                    }}
                    aria-label="Tambah ke keranjang"
                  >
                    <ShoppingCart size={17} />
                  </button>
                </div>
              );
            })}
          </div>
          )}
        </div>
      </section>

      <section className="beranda-section">
        <div className="beranda-container">
          <div className="beranda-section-header">
            <h3>Restoran Pilihan</h3>
            <Link href="/marketplace" className="beranda-link">
              Lihat Semua
            </Link>
          </div>
          <div className="beranda-shops">
            <Link href="/marketplace" className="beranda-shop-card">
              <Image
                src="/shops/martabak.png"
                alt="Martabak"
                width={144}
                height={144}
                loading="eager"
              />
              <h4>Martabak</h4>
              <p>Sweet Treats</p>
              <div className="beranda-shop-rating">
                <Star size={11} fill="#eab308" color="#eab308" />
                <span>4.9</span>
              </div>
            </Link>
            <Link href="/marketplace" className="beranda-shop-card">
              <Image
                src="/shops/bakso-soto.png"
                alt="Bakso & Soto"
                width={144}
                height={144}
                loading="eager"
              />
              <h4>Bakso & Soto</h4>
              <p>Comfort Food</p>
              <div className="beranda-shop-rating">
                <Star size={11} fill="#eab308" color="#eab308" />
                <span>4.8</span>
              </div>
            </Link>
            <Link href="/marketplace" className="beranda-shop-card">
              <Image
                src="/shops/bakery.png"
                alt="Bakery"
                width={144}
                height={144}
                loading="eager"
              />
              <h4>Bakery</h4>
              <p>Fresh Bread</p>
              <div className="beranda-shop-rating">
                <Star size={11} fill="#eab308" color="#eab308" />
                <span>4.9</span>
              </div>
            </Link>
            <Link href="/marketplace" className="beranda-shop-card">
              <Image
                src="/shops/chinese.png"
                alt="Chinese"
                width={144}
                height={144}
                loading="eager"
              />
              <h4>Chinese</h4>
              <p>Asian Cuisine</p>
              <div className="beranda-shop-rating">
                <Star size={11} fill="#eab308" color="#eab308" />
                <span>4.7</span>
              </div>
            </Link>
            <Link href="/marketplace" className="beranda-shop-card">
              <Image
                src="/shops/martabak.png"
                alt="Martabak"
                width={144}
                height={144}
                loading="eager"
              />
              <h4>Martabak</h4>
              <p>Sweet Treats</p>
              <div className="beranda-shop-rating">
                <Star size={11} fill="#eab308" color="#eab308" />
                <span>4.9</span>
              </div>
            </Link>
          </div>
        </div>
      </section>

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
    </div>
  );
}

export default function MarketplacePage() {
  return (
    <Suspense fallback={
      <div style={{
        minHeight: '100vh',
        display: 'flex',
        alignItems: 'center',
        justifyContent: 'center',
        backgroundColor: '#f9fafb'
      }}>
        <div style={{ textAlign: 'center' }}>
          <div style={{
            width: '48px',
            height: '48px',
            border: '4px solid #e5e7eb',
            borderTopColor: '#16a34a',
            borderRadius: '50%',
            animation: 'spin 1s linear infinite',
            margin: '0 auto 16px'
          }}></div>
          <p style={{ color: '#6b7280', fontSize: '14px' }}>Memuat marketplace...</p>
        </div>
      </div>
    }>
      <MarketplaceContent />
    </Suspense>
  );
}
