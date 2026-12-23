import {
  computeFoodScore,
  computeFoodScoreFromDates,
  initialFoodScore,
} from "./foodScore.js";
import { baseUrl } from './apiBase.js';
import { getToken } from './auth.js';
import { normalizeCategory } from './constants.js';
import { unitPrice } from './pricing.js';

const FALLBACK_IMAGE = "https://images.unsplash.com/photo-1504674900247-0877df9cc836?auto=format&fit=crop&w=1200&q=85";

const defaultMetadata = {
  vendor: null,
  distanceKm: null,
  food_trust_status: "Layak Dijual",
  trustScore: 82,
  timerMinutes: 120,
  photo_url: FALLBACK_IMAGE,
  description: null,
  pickup_address: null,
  productionTime: null,
  shelfLife: null,
  storage: null,
  packaging: null,
  reviews: [],
};

export function normalizeMarketplaceProduct(raw) {
  const base = raw || {};
  const originalPrice = Number(base.original_price) || 0;
  const rescuePrice = Number(base.rescue_price) || originalPrice;
  // Diskon terhadap harga coret (original_price) memakai harga tampil (harga dinamis F7 bila ada).
  const shownPrice = unitPrice({ ...base, rescue_price: rescuePrice });
  const fallbackDiscount = originalPrice > 0 ? Math.max(0, Math.round(((originalPrice - shownPrice) / originalPrice) * 100)) : 0;

  // Timestamp: terima ISO string atau epoch ms dari API. Fallback:
  // published_at ← created_at. Kalau keduanya kosong → undefined (jalur
  // timerMinutes lama dipakai di computeProductScore).
  const publishRaw = base.published_at || base.created_at;
  const expiresRaw = base.expires_at;
  let publishMs = publishRaw ? new Date(publishRaw).getTime() : undefined;
  let expiresMs = expiresRaw ? new Date(expiresRaw).getTime() : undefined;
  const pickupMs = base.pickup_deadline ? new Date(base.pickup_deadline).getTime() : NaN;
  const closingSoonMs = base.closing_soon_at ? new Date(base.closing_soon_at).getTime() : NaN;

  // FIX: Jika expires_at kosong tapi published_at ada, turunkan deadline absolut
  // dari published_at + timerMinutes agar timer konsisten lintas refresh.
  // Jalur "timerMinutes + elapsed" hanya untuk data demo murni tanpa timestamp.
  if (!expiresMs && publishMs) {
    const fallbackMinutes = Number(base.timerMinutes ?? defaultMetadata.timerMinutes);
    expiresMs = publishMs + fallbackMinutes * 60 * 1000;
  }

  // Skor awal dikunci dari status Food Trust Index (PRD 12.6).
  const baseScore = initialFoodScore(base.food_trust_status || defaultMetadata.food_trust_status);
  const rawSafety = String(base.safety_level || "").trim().toUpperCase();
  const safetyLevel = rawSafety === "AMAN" || rawSafety === "WARNING" || rawSafety === "GAWAT" ? rawSafety : null;

  return {
    ...defaultMetadata,
    ...base,
    id: String(base.id),
    umkm_id: base.umkm_id ?? null,
    name: base.name || "Rescue Deal SavePlate",
    category: base.category || "Lainnya",
    original_price: originalPrice,
    rescue_price: rescuePrice,
    stock: Number.isFinite(Number(base.stock)) ? Number(base.stock) : 0,
    vendor: base.vendor || base.umkm_name || null,
    distanceKm: base.distanceKm != null ? Number(base.distanceKm) : null,
    discountPercent: Number(base.discountPercent ?? fallbackDiscount),
    food_trust_status: base.food_trust_status || defaultMetadata.food_trust_status,
    trustScore: Number(base.trustScore ?? defaultMetadata.trustScore),
    timerMinutes: Number(base.timerMinutes ?? defaultMetadata.timerMinutes),
    photo_url: base.photo_url || defaultMetadata.photo_url,
    safety_level: safetyLevel,
    smart_score: base.smart_score != null && Number.isFinite(Number(base.smart_score)) ? Number(base.smart_score) : null,
    computed_food_score: base.computed_food_score != null && Number.isFinite(Number(base.computed_food_score)) ? Number(base.computed_food_score) : null,
    recommendation_reason: base.recommendation_reason || null,
    score_breakdown: base.score_breakdown && typeof base.score_breakdown === "object" ? base.score_breakdown : null,
    // Timestamp & skor awal terkunci untuk scoring berbasis waktu absolut.
    _publishMs: Number.isFinite(publishMs) ? publishMs : undefined,
    _expiresMs: Number.isFinite(expiresMs) ? expiresMs : undefined,
    _pickupMs: Number.isFinite(pickupMs) ? pickupMs : undefined,
    _closingSoonMs: Number.isFinite(closingSoonMs) ? closingSoonMs : undefined,
    _baseScore: baseScore,
    // Flag produk dengan timestamp asli vs fallback — timer hanya tampil jika true.
    hasRealTimer: Number.isFinite(pickupMs) || Number.isFinite(expiresMs),
  };
}

/**
 * Timer kartu produk: hitung mundur ke pickup_deadline (batas ambil), fallback expires_at.
 * Skor FRS tetap memakai expires_at lewat computeProductScore.
 */
export function cardTimer(product, now) {
  const isPickup = product._pickupMs != null;
  const targetMs = isPickup ? product._pickupMs : product._expiresMs;
  return {
    seconds: Number.isFinite(targetMs) ? Math.max(0, Math.floor((targetMs - now) / 1000)) : 0,
    label: isPickup ? "Batas ambil" : "Kedaluwarsa",
    // Timer habis -> tombol beli nonaktif. Produk tanpa timestamp tidak pernah dianggap habis di sini.
    ended: Number.isFinite(targetMs) && targetMs <= now,
  };
}

/**
 * Label "Segera berakhir": backend mengirim closing_soon_at = batas ambil − t_buf AC-MFR (satu sumber ambang).
 * Tampil bila now > closing_soon_at dan batas belum lewat; sisa tepat t_buf belum berlabel (sama dengan L1).
 */
export function closingSoon(product, now) {
  const at = product?._closingSoonMs;
  return Number.isFinite(at) && now > at && !cardTimer(product, now).ended;
}

const CLOSING_LABEL = { type: "high", text: "Segera berakhir" };

// Chip seksi rekomendasi saat ranker AC-MFR: klaim "personal" hanya bila profil user sudah terbentuk.
export function acmfrChipLabel(userStatus) {
  return userStatus === "USER_WARM_UP" || userStatus === "USER_ACTIVE" ? "Disesuaikan untukmu" : "Prioritas penyelamatan";
}

// Pesan rekomendasi AC-MFR kosong dari block_codes (Table II EMPTY_ELIGIBLE_SET). CITY_MISMATCH = produk
// kota lain, jadi diabaikan bila ada kode lain; kode terbanyak menentukan pesan (seri: urutan di bawah).
const ACMFR_EMPTY_ORDER = ["OUT_OF_RADIUS", "DEADLINE_UNREACHABLE", "NO_STOCK"];
export function acmfrEmptyMessage(blockCodes, city) {
  const where = city ? `di ${city}` : "di kotamu";
  const counts = Object.entries(blockCodes || {}).filter(([code, n]) => code !== "CITY_MISMATCH" && n > 0);
  if (counts.length === 0) {
    return { title: `Belum ada makanan ${where} saat ini`, hint: "Coba lihat kota lain." };
  }
  const rank = (code) => (ACMFR_EMPTY_ORDER.includes(code) ? ACMFR_EMPTY_ORDER.indexOf(code) : ACMFR_EMPTY_ORDER.length);
  const [top] = counts.sort((a, b) => b[1] - a[1] || rank(a[0]) - rank(b[0]))[0];
  switch (top) {
    case "OUT_OF_RADIUS":
      return { title: "Belum ada makanan dalam jangkauan lokasimu", hint: "Coba matikan lokasi atau ganti kota." };
    case "DEADLINE_UNREACHABLE":
      return { title: "Belum ada makanan yang bisa diambil tepat waktu di sekitarmu", hint: "Coba ganti kota atau lokasimu." };
    case "NO_STOCK":
      return { title: `Stok makanan ${where} sedang habis`, hint: "Coba lagi nanti atau lihat kota lain." };
    default:
      return { title: `Belum ada makanan yang tersedia ${where} saat ini`, hint: "Coba lagi nanti atau lihat kota lain." };
  }
}

/**
 * Hitung Food Score & sisa detik untuk sebuah produk terhadap waktu `now`.
 *
 * Jalur utama: gunakan timestamp absolut (expires_at − published_at).
 * Jalur fallback (data demo tanpa timestamp): gunakan timerMinutes + elapsed
 * detik sejak mount, seperti perilaku lama.
 *
 * @param {object} product produk hasil normalizeMarketplaceProduct.
 * @param {number} now epoch ms waktu sekarang.
 * @param {number} [elapsedSeconds] detik berlalu sejak mount (fallback only).
 * @returns {{ score: number, remainingSeconds: number }}
 */
export function computeProductScore(product, now, elapsedSeconds = 0) {
  const baseScore = product._baseScore;
  // Status yang tidak dikenali → tidak tayang (skor null, disembunyikan).
  if (baseScore == null) return { score: 0, remainingSeconds: 0 };

  if (product._publishMs && product._expiresMs) {
    // Jalur utama: timestamp absolut (PRD 12.6).
    const score = computeFoodScoreFromDates(baseScore, product._publishMs, product._expiresMs, now);
    const remainingSeconds = Math.max(0, Math.floor((product._expiresMs - now) / 1000));
    return { score, remainingSeconds };
  }

  // Jalur fallback: timerMinutes + elapsed (data demo lama tanpa timestamp).
  const windowSeconds = Math.max(1, Math.round((Number(product.timerMinutes) || 0) * 60));
  const remainingSeconds = Math.max(0, windowSeconds - elapsedSeconds);
  const score = computeFoodScore(remainingSeconds, windowSeconds, baseScore);
  return { score, remainingSeconds };
}

// Bandingkan lewat kategori kanonik supaya data beralias ("Bakery", "Nasi") tetap cocok dengan chip.
function sameCategory(a, b) {
  const canon = (c) => normalizeCategory(c) ?? String(c || "").trim().toLowerCase();
  return canon(a) === canon(b);
}

const URGENCY_LABELS = { "High Urgency": "Segera diselamatkan", Moderate: "Mendesak" };

// Label kartu dari blok "acmfr" respons ranker (skor angka sengaja tidak ditampilkan).
// Chip urgensi untuk kartu yang tidak menampilkan acmfrLabels (mis. mode legacy):
// urgency_level ranker bila ada, selain itu tier harga F7. Mapping sama, jadi tidak dobel.
// Dengan `now`, "Segera berakhir" menggantikan chip urgensi (satu chip saja).
export function urgencyLabel(product, now) {
  if (closingSoon(product, now)) return CLOSING_LABEL;
  const level = product?.acmfr?.urgency_level ?? product?.pricing?.tier;
  if (!URGENCY_LABELS[level]) return null;
  return { type: level === "Moderate" ? "moderate" : "high", text: URGENCY_LABELS[level] };
}

// closing = closingSoon(produk, now): "Segera berakhir" menggantikan chip urgensi.
export function acmfrLabels(signals, closing = false) {
  const { urgency_level, distance_km, review_flag } = signals || {};
  const labels = [];
  if (closing) {
    labels.push(CLOSING_LABEL);
  } else if (URGENCY_LABELS[urgency_level]) {
    labels.push({ type: urgency_level === "Moderate" ? "moderate" : "high", text: URGENCY_LABELS[urgency_level] });
  }
  if (Number.isFinite(distance_km)) {
    labels.push({ type: "distance", text: `${distance_km.toLocaleString("id-ID", { minimumFractionDigits: 1, maximumFractionDigits: 1 })} km` });
  }
  if (review_flag === "INSUFFICIENT_REVIEW_DATA") labels.push({ type: "new", text: "UMKM baru" });
  return labels;
}

export function filterMarketplaceProducts(products, { search = "", category = "Semua", trustStatus = "Semua", sort = "default", promo = false, minRating = null, maxDistanceKm = null, openNow = false } = {}) {
  const term = search.trim().toLowerCase();
  const now = Date.now();

  const filtered = products.filter((product) => {
    // Sembunyikan produk yang tidak boleh tayang (PRD 12.6, guardrail 13.3)
    // 1. Stok habis (null/undefined = tersedia)
    if (Number.isFinite(product.stock) && product.stock <= 0) return false;

    // 2. Status Food Trust tidak layak
    const status = product.food_trust_status;
    if (status === "Tidak Layak Konsumsi" || status === "Tidak Disarankan Dijual") return false;

    // 3. Sudah expired (skor <= 0 atau sisa waktu <= 0)
    const { score, remainingSeconds } = computeProductScore(product, now, 0);
    if (score <= 0 || remainingSeconds <= 0) return false;

    // Filter search, kategori, dan status
    const searchTarget = `${product.name} ${product.vendor} ${product.category}`.toLowerCase();
    if (term && !searchTarget.includes(term)) return false;
    if (category !== "Semua" && !sameCategory(product.category, category)) return false;
    if (trustStatus !== "Semua" && product.food_trust_status !== trustStatus) return false;

    // Filter promo: diskon >= 40%
    if (promo) {
      const originalPrice = Number(product.original_price) || 0;
      const price = unitPrice(product) || originalPrice;
      const discountPercent = originalPrice > 0 ? Math.round(((originalPrice - price) / originalPrice) * 100) : 0;
      if (discountPercent < 40) return false;
    }

    // Filter rating: rating >= minRating (pakai fallback rating seperti di render kartu)
    if (minRating !== null) {
      const rating = product.rating ?? (4.5 + ((product.id?.length ?? 0) % 5) * 0.1);
      if (rating < minRating) return false;
    }

    // Filter distance: distanceKm < maxDistanceKm
    if (maxDistanceKm !== null) {
      const distance = Number(product.distanceKm ?? 999);
      if (distance >= maxDistanceKm) return false;
    }

    // Filter openNow: remainingSeconds > 0 (produk belum expired)
    if (openNow) {
      if (remainingSeconds <= 0) return false;
    }

    return true;
  });

  if (sort === "nearest") return [...filtered].sort((first, second) => first.distanceKm - second.distanceKm);
  if (sort === "lowest-price") return [...filtered].sort((first, second) => unitPrice(first) - unitPrice(second));
  return filtered;
}

/**
 * Fetch produk marketplace dari API backend. Tidak ada data demo: kalau gagal,
 * hasilnya kosong dengan source "error" dan UI menampilkan state error + coba lagi.
 *
 * Mengembalikan objek `{ products, source }`:
 *   - `products` — array produk yang sudah dinormalisasi.
 *   - `source`  — `"api"` jika data dari backend, `"error"` jika gagal.
 *
 * Backward compatibility: hasil juga bertindak sebagai array (memiliki
 * `.map`, `.filter`, dll.) via spread, sehingga pemanggil lama yang
 * langsung memanggil `result.map(...)` tetap berfungsi.
 */
export async function fetchMarketplaceProducts() {
  const makeResult = (products, source) => {
    const result = [...products];
    result.products = products;
    result.source = source;
    return result;
  };
  try {
    const response = await fetch(`${baseUrl()}/api/products/marketplace`, {
      signal: AbortSignal.timeout(10000),
    });
    const contentType = response.headers.get("content-type") || "";
    if (!response.ok || !contentType.includes("application/json")) throw new Error("Marketplace API tidak tersedia");
    const data = await response.json();
    if (!Array.isArray(data)) throw new Error("Respons marketplace tidak valid");
    return makeResult(data.map(normalizeMarketplaceProduct), "api");
  } catch {
    return makeResult([], "error");
  }
}

/**
 * Pilih produk rekomendasi untuk section "Makanan Rekomendasi".
 *
 * @param {Array} products - array produk yang sudah difilter/sorted
 * @param {object} [options] - opsi untuk pemilihan (now, elapsedSeconds)
 * @returns {Array} max 4 produk untuk section rekomendasi
 */
export function selectRecommendedProducts(products, options = {}) {
  const { now = Date.now(), elapsedSeconds = 0 } = options;

  // Jika catalog besar (> 12 produk), gunakan produk ke-13 s.d. ke-16
  if (products.length > 12) {
    return products.slice(12, 16);
  }

  // Jika tidak ada produk sama sekali
  if (products.length === 0) {
    return [];
  }

  // Jika catalog kecil (<= 12 produk), pilih subset berdasarkan Food Score tertinggi
  const scored = products.map(product => {
    const { score } = computeProductScore(product, now, elapsedSeconds);
    return { product, score };
  });

  scored.sort((a, b) => b.score - a.score);

  return scored.slice(0, 4).map(item => item.product);
}

/**
 * Daftar rekomendasi yang ditampilkan dari hasil fetchRecommendedProducts.
 * AC-MFR: isi dan urutan persis keluaran ranker (Top-K milik jurnal), tanpa saringan Food Score.
 * Legacy: buang Food Score 0 / kedaluwarsa; kosong -> selector lokal bila `fallbackProducts` diberikan.
 */
export function displayedRecommendations(rec, { now, elapsedSeconds = 0, fallbackProducts = null } = {}) {
  if (rec?.source === "error") return [];
  const products = rec?.products || [];
  if (rec?.ranker === "acmfr") return products;
  const active = rec?.source === "api"
    ? products.filter((p) => {
        const { score, remainingSeconds } = computeProductScore(p, now, elapsedSeconds);
        return score > 0 && remainingSeconds > 0;
      })
    : [];
  if (active.length > 0 || !fallbackProducts) return active;
  return selectRecommendedProducts(fallbackProducts, { now, elapsedSeconds });
}

/**
 * Fetch produk rekomendasi ML #2 dari GET /api/products/recommended.
 * Gagal → `{ products: [], source: "error" }` (tanpa data tiruan). ID produk non-numerik
 * tidak dikirim ke API dan menghasilkan daftar kosong.
 * city/lat/lon dan `ranker`/`reasonCode` hanya dipakai ranker AC-MFR.
 */
export async function fetchRecommendedProducts({
  q = "",
  category = "",
  productId = null,
  limit = 4,
  city = "",
  lat = null,
  lon = null,
} = {}) {
  let numericProductId = 0;
  if (productId != null && String(productId).trim() !== "") {
    numericProductId = Number(productId);
    if (!Number.isInteger(numericProductId) || numericProductId <= 0) {
      return { products: [], mode: "similar_product", source: "skipped" };
    }
  }

  try {
    const params = new URLSearchParams();
    params.set("limit", String(limit));
    params.set("k", String(limit)); // AC-MFR membaca k, bukan limit
    if (city) params.set("city", city);
    if (lat != null && lon != null) {
      params.set("lat", String(lat));
      params.set("lon", String(lon));
    }
    if (String(q || "").trim()) params.set("q", String(q).trim());
    if (String(category || "").trim() && category !== "Semua") params.set("category", String(category).trim());
    if (numericProductId > 0) params.set("product_id", String(numericProductId));

    const headers = {};
    const token = getToken();
    if (token) {
      headers.Authorization = `Bearer ${token}`;
    }

    const response = await fetch(`${baseUrl()}/api/products/recommended?${params.toString()}`, {
      headers,
      signal: AbortSignal.timeout(10000),
    });
    const contentType = response.headers.get("content-type") || "";
    if (!response.ok || !contentType.includes("application/json")) {
      throw new Error("Recommended API tidak tersedia");
    }
    const data = await response.json();
    if (!Array.isArray(data?.products)) {
      throw new Error("Respons recommended tidak valid");
    }

    return {
      products: data.products.map(normalizeMarketplaceProduct),
      mode: data.mode || "cold_start",
      source: "api",
      ranker: data.ranker || "legacy",
      reasonCode: data.reason_code || null,
      blockCodes: data.block_codes || null,
      userStatus: data.user_status || null,
    };
  } catch {
    return { products: [], mode: numericProductId > 0 ? "similar_product" : "cold_start", source: "error" };
  }
}

/**
 * Detail produk untuk pembeli: GET /api/products/marketplace/:id.
 * 404 -> { product: undefined, source: "api" }; 409 PRODUCT_UNSAFE (label FTI terblokir) / PRODUCT_SAFETY_BLOCKED
 * (veto GAWAT) / DEADLINE_UNREACHABLE -> { product: undefined, source: "api", unavailableCode };
 * gagal jaringan/5xx -> source "error".
 */
export async function fetchMarketplaceProduct(id) {
  try {
    const response = await fetch(`${baseUrl()}/api/products/marketplace/${encodeURIComponent(String(id))}`, {
      signal: AbortSignal.timeout(10000),
    });
    const contentType = response.headers.get("content-type") || "";
    const data = contentType.includes("application/json") ? await response.json() : null;
    if (response.ok && data && typeof data === "object") {
      return { product: normalizeMarketplaceProduct(data), source: "api" };
    }
    if (response.status === 404) return { product: undefined, source: "api" };
    if (response.status === 409 && ["PRODUCT_UNSAFE", "PRODUCT_SAFETY_BLOCKED", "DEADLINE_UNREACHABLE"].includes(data?.code)) {
      return { product: undefined, source: "api", unavailableCode: data.code };
    }
    throw new Error("Detail produk tidak tersedia");
  } catch {
    return { product: undefined, source: "error" };
  }
}
