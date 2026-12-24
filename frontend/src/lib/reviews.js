// Ulasan Keyword — Richard Firmansyah (Batch 2, sisi customer)
//
// Alih-alih hanya mengandalkan moderasi & rating manual, SavePlate menandai
// tingkat kegawatan ulasan per restoran berdasarkan keyword. Mesin
// klasifikasi utama (rule-based / backend) adalah tanggung jawab modul
// Score (Ridwan) & Review (Nadi). Di sisi customer, modul ini:
//   1. Menghormati level yang sudah dihitung backend bila tersedia
//      (safety_level dari API = prioritas tertinggi).
//   2. Menyediakan fallback klasifikasi lokal yang MENIRU threshold
//      backend sesuai PRD 12.7 (REVISI #16), BUKAN worst-case.

import { baseUrl } from "./apiBase.js";
import { apiPost } from "./api.js";

export const REVIEW_KEYWORD_OPTIONS = [
  "enak",
  "segar",
  "hangat",
  "bersih",
  "kurang segar",
  "dingin",
  "kemasan rusak",
  "basi",
  "bau busuk",
];

// Tiga tingkat keamanan, dari paling gawat ke paling aman.
export const SAFETY_LEVELS = {
  gawat: { key: "gawat", label: "Gawat", rank: 3, className: "is-gawat" },
  warning: { key: "warning", label: "Warning", rank: 2, className: "is-warning" },
  aman: { key: "aman", label: "Aman", rank: 1, className: "is-aman" },
};

// Kamus keyword → level (PRD 12.7, sumber kebenaran tunggal).
// Disusun berbahasa Indonesia sesuai konteks kuliner. Sinonim lokal
// ditambahkan selama levelnya konsisten dengan PRD.
const KEYWORD_MAP = [
  {
    level: "gawat",
    words: [
      // PRD 12.7: basi, bau busuk, berjamur, berlendir, sakit perut, keracunan
      "basi", "bau busuk", "berjamur", "berlendir", "sakit perut", "keracunan",
      // Sinonim lokal konsisten level Gawat
      "jamur", "busuk", "beracun", "berulat", "kadaluarsa", "kadaluwarsa", "expired",
    ],
  },
  {
    level: "warning",
    words: [
      // PRD 12.7: kurang segar, dingin, keras, agak asam, bau kurang sedap,
      // kemasan rusak, porsi kurang
      "kurang segar", "dingin", "keras", "agak asam", "bau kurang sedap",
      "kemasan rusak", "porsi kurang",
      // Sinonim lokal konsisten level Warning
      "bau", "asam", "tengik", "apek", "lembek", "berair", "hampir basi",
      "aneh", "melempem",
    ],
  },
  {
    level: "aman",
    words: [
      // PRD 12.7: enak, segar, fresh, hangat, bersih, layak, sesuai deskripsi
      "enak", "segar", "fresh", "hangat", "bersih", "layak", "sesuai deskripsi",
      // Sinonim lokal konsisten level Aman
      "lezat", "mantap", "higienis", "wangi", "gurih", "recommended", "rekomendasi",
    ],
  },
];

/**
 * Normalisasi key level ke salah satu SAFETY_LEVELS.
 * @param {string} value
 * @returns {object} Safety level object atau null
 */
export function normalizeSafetyLevel(value) {
  if (!value) return null;
  const key = String(value).trim().toLowerCase();
  return SAFETY_LEVELS[key] || null;
}

/**
 * Klasifikasikan satu teks ulasan menjadi level keamanan + keyword yang cocok.
 * Level paling gawat menang bila beberapa keyword muncul sekaligus.
 *
 * Fungsi ini dipakai untuk dua tujuan:
 *   - Highlight keyword pada teks ulasan di halaman detail.
 *   - Input per-review untuk aggregasi threshold di deriveRestaurantSafety.
 *
 * @param {string} text isi ulasan.
 * @returns {{ level: object, matched: string[] }}
 */
export function classifyReviewText(text) {
  const haystack = String(text || "").toLowerCase();
  const matched = [];
  let best = SAFETY_LEVELS.aman;
  let bestRank = 0; // 0 = belum ada keyword yang cocok.

  for (const group of KEYWORD_MAP) {
    const level = SAFETY_LEVELS[group.level];
    for (const word of group.words) {
      if (haystack.includes(word)) {
        matched.push(word);
        if (level.rank > bestRank) {
          bestRank = level.rank;
          best = level;
        }
      }
    }
  }

  // Tanpa keyword sama sekali: anggap netral/aman agar tidak memberi alarm palsu.
  return { level: bestRank === 0 ? SAFETY_LEVELS.aman : best, matched };
}

/**
 * Turunkan status keamanan restoran dari kumpulan ulasan.
 *
 * Prioritas sumber:
 *   1. `apiLevel` — level yang sudah dihitung backend (paling dipercaya).
 *   2. Agregasi keyword lokal dengan THRESHOLD sesuai PRD 12.7 (REVISI #16).
 *      BUKAN worst-case (1 keyword Gawat langsung badge Gawat) — itu dilarang.
 *
 * Threshold badge (PRD 12.7):
 *   - Badge hanya tampil jika ada >= 3 review.
 *   - Gawat: >= 3 keyword Gawat dari >= 2 reviewer (customer) berbeda.
 *   - Warning: >= 3 keyword Warning ATAU 1-2 keyword Gawat.
 *   - Selain itu: Aman.
 *
 * Catatan: rolling window 30 hari dan verifikasi admin ada di backend;
 * fallback lokal hanya menerapkan threshold di atas.
 *
 * @param {Array<{comment?: string, text?: string, name?: string}>} reviews daftar ulasan.
 * @param {string} [apiLevel] level keamanan dari backend, bila ada.
 * @returns {{ level: object, counts: {gawat:number,warning:number,aman:number}, keywords: string[] }}
 */
export function deriveRestaurantSafety(reviews, apiLevel) {
  const allKeywords = new Set();

  // Hitung keyword per level dan lacak reviewer unik yang menyebut keyword gawat.
  let totalGawatKeywords = 0;
  let totalWarningKeywords = 0;
  const gawatReviewers = new Set();
  const reviewList = Array.isArray(reviews) ? reviews : [];

  // counts: berapa review yang mengandung keyword level X (untuk backward compat).
  const counts = { gawat: 0, warning: 0, aman: 0 };

  for (const review of reviewList) {
    const { level, matched } = classifyReviewText(review?.comment ?? review?.text);
    if (matched.length > 0) {
      counts[level.key] += 1;
      matched.forEach((word) => allKeywords.add(word));
    }

    // Hitung keyword gawat & warning dari review ini secara terpisah.
    const reviewText = String(review?.comment ?? review?.text ?? "").toLowerCase();
    let reviewGawatCount = 0;
    let reviewWarningCount = 0;

    for (const group of KEYWORD_MAP) {
      for (const word of group.words) {
        if (reviewText.includes(word)) {
          if (group.level === "gawat") reviewGawatCount++;
          else if (group.level === "warning") reviewWarningCount++;
        }
      }
    }

    if (reviewGawatCount > 0) {
      totalGawatKeywords += reviewGawatCount;
      // Gunakan nama reviewer sebagai identitas unik; fallback ke indeks.
      const reviewerKey = review?.name || review?.customer || `__anon_${reviewList.indexOf(review)}`;
      gawatReviewers.add(reviewerKey);
    }
    totalWarningKeywords += reviewWarningCount;
  }

  // Backend level = prioritas tertinggi.
  const fromApi = normalizeSafetyLevel(apiLevel);
  if (fromApi) {
    return { level: fromApi, counts, keywords: [...allKeywords] };
  }

  // Fallback lokal: terapkan threshold PRD 12.7.
  // Badge hanya tampil jika ada >= 3 review.
  if (reviewList.length < 3) {
    return { level: SAFETY_LEVELS.aman, counts, keywords: [...allKeywords] };
  }

  // Gawat: >= 3 keyword Gawat dari >= 2 customer berbeda.
  if (totalGawatKeywords >= 3 && gawatReviewers.size >= 2) {
    return { level: SAFETY_LEVELS.gawat, counts, keywords: [...allKeywords] };
  }

  // Warning: >= 3 keyword Warning ATAU 1-2 keyword Gawat.
  if (totalWarningKeywords >= 3 || (totalGawatKeywords >= 1 && totalGawatKeywords <= 2)) {
    return { level: SAFETY_LEVELS.warning, counts, keywords: [...allKeywords] };
  }

  // Selain itu: Aman.
  return { level: SAFETY_LEVELS.aman, counts, keywords: [...allKeywords] };
}

export function normalizeBackendReview(raw) {
  const base = raw && typeof raw === "object" ? raw : {};
  const reviewerId = base.reviewer_id ?? null;
  return {
    id: base.id ?? null,
    order_id: base.order_id ?? null,
    reviewer_id: reviewerId,
    target_id: base.target_id ?? null,
    name: base.reviewer_name || base.name || (reviewerId ? `Pelanggan #${reviewerId}` : "Pelanggan"),
    rating: Number(base.rating) || 0,
    comment: base.comment || "",
    keywords: base.keywords || "",
    created_at: base.created_at || null,
    review_keywords: Array.isArray(base.review_keywords) ? base.review_keywords : [],
  };
}

export async function fetchProductReviews(productId) {
  const numId = Number(productId);
  if (!Number.isInteger(numId) || numId <= 0) {
    return { reviews: null, source: "fallback" };
  }
  try {
    const response = await fetch(`${baseUrl()}/api/reviews/product/${numId}`, {
      signal: AbortSignal.timeout(3000),
    });
    const contentType = response.headers.get("content-type") || "";
    if (!response.ok || !contentType.includes("application/json")) {
      throw new Error("Reviews API tidak tersedia");
    }
    const data = await response.json();
    if (!Array.isArray(data?.reviews)) {
      throw new Error("Format respons ulasan tidak valid");
    }
    return {
      reviews: data.reviews.map(normalizeBackendReview),
      source: "api",
    };
  } catch {
    return { reviews: null, source: "fallback" };
  }
}

export async function fetchUmkmKeywordSafety(umkmId) {
  const numId = Number(umkmId);
  if (!Number.isInteger(numId) || numId <= 0) {
    return { safety_level: null, total_aman: 0, total_warning: 0, total_gawat: 0, source: "fallback" };
  }
  try {
    const response = await fetch(`${baseUrl()}/api/reviews/keywords/${numId}`, {
      signal: AbortSignal.timeout(3000),
    });
    const contentType = response.headers.get("content-type") || "";
    if (!response.ok || !contentType.includes("application/json")) {
      throw new Error("Keyword safety API tidak tersedia");
    }
    const data = await response.json();
    return {
      safety_level: data?.safety_level || null,
      total_aman: Number(data?.total_aman || 0),
      total_warning: Number(data?.total_warning || 0),
      total_gawat: Number(data?.total_gawat || 0),
      source: "api",
    };
  } catch {
    return { safety_level: null, total_aman: 0, total_warning: 0, total_gawat: 0, source: "fallback" };
  }
}

/**
 * Status ulasan satu pesanan di riwayat order.
 * Level hanya dari data pesanan (review_keywords di backend), karena prediksi ML saat kirim bisa berbeda.
 *
 * @param {{ review?: { level?: string | null } | null }} order pesanan dari GET /orders.
 * @param {boolean} [justReviewed] ulasan sudah tersimpan, tetapi data pesanan belum dimuat ulang.
 * @returns {{ level: string | null } | null} null = belum diulas; level null = level tidak diketahui.
 */
export function orderReviewStatus(order, justReviewed = false) {
  if (order?.review) return { level: order.review.level || null };
  return justReviewed ? { level: null } : null;
}

export async function submitReview({ orderId, rating, comment = "", keywords = [] } = {}) {
  const oid = Number(orderId);
  if (!Number.isInteger(oid) || oid <= 0) {
    return { ok: false, error: "ID order tidak valid untuk ulasan" };
  }
  const r = Number(rating);
  if (!Number.isInteger(r) || r < 1 || r > 5) {
    return { ok: false, error: "Rating harus antara 1 sampai 5 bintang" };
  }
  const cleanedKeywords = Array.isArray(keywords)
    ? keywords.map((kw) => String(kw || "").trim()).filter(Boolean)
    : [];

  try {
    const res = await apiPost("/reviews", {
      order_id: oid,
      rating: r,
      comment: String(comment || "").trim(),
      keywords: cleanedKeywords,
    });
    return {
      ok: true,
      message: res?.message || "Review berhasil disimpan",
      prediction: res?.prediction || null,
    };
  } catch (err) {
    return {
      ok: false,
      error: err?.message || "Gagal mengirim ulasan",
    };
  }
}
