import test from "node:test";
import assert from "node:assert/strict";
import {
  classifyReviewText,
  deriveRestaurantSafety,
  fetchProductReviews,
  fetchUmkmKeywordSafety,
  normalizeBackendReview,
  normalizeSafetyLevel,
  orderReviewStatus,
  SAFETY_LEVELS,
  submitReview,
} from "../src/lib/reviews.js";

// ---------------------------------------------------------------------------
// classifyReviewText — per-review text classification (tidak berubah)
// ---------------------------------------------------------------------------

test("classifyReviewText flags severe keywords as Gawat", () => {
  const result = classifyReviewText("Makanannya basi dan ada jamur");
  assert.equal(result.level.key, "gawat");
  assert.ok(result.matched.includes("basi"));
});

test("classifyReviewText flags cautionary keywords as Warning", () => {
  assert.equal(classifyReviewText("baunya agak asam").level.key, "warning");
});

test("classifyReviewText treats positive keywords as Aman", () => {
  assert.equal(classifyReviewText("enak dan segar banget").level.key, "aman");
});

test("classifyReviewText escalates to the worst level when keywords mix", () => {
  // "enak" (aman) + "basi" (gawat) => harus menang yang paling gawat.
  assert.equal(classifyReviewText("rasanya enak tapi kok basi").level.key, "gawat");
});

test("classifyReviewText defaults to Aman when no keyword matches", () => {
  const result = classifyReviewText("pickup lancar dan cepat");
  assert.equal(result.level.key, "aman");
  assert.deepEqual(result.matched, []);
});

test("classifyReviewText uses PRD 12.7 keyword dictionary", () => {
  // Gawat: basi, bau busuk, berjamur, berlendir, sakit perut, keracunan
  assert.equal(classifyReviewText("bau busuk sekali").level.key, "gawat");
  assert.equal(classifyReviewText("berlendir dan keracunan").level.key, "gawat");
  // Warning: kurang segar, dingin, keras, agak asam, bau kurang sedap, kemasan rusak, porsi kurang
  assert.equal(classifyReviewText("kurang segar dan dingin").level.key, "warning");
  assert.equal(classifyReviewText("kemasan rusak, porsi kurang").level.key, "warning");
  // Aman: enak, segar, fresh, hangat, bersih, layak, sesuai deskripsi
  assert.equal(classifyReviewText("hangat dan layak, sesuai deskripsi").level.key, "aman");
});

// ---------------------------------------------------------------------------
// deriveRestaurantSafety — threshold rules (PRD 12.7, REVISI #16)
// ---------------------------------------------------------------------------

test("deriveRestaurantSafety: badge TIDAK tampil jika < 3 review", () => {
  // 1 review dengan keyword gawat → badge tetap Aman (threshold tidak tercapai).
  const reviews = [{ name: "Andi", comment: "basi dan berjamur" }];
  const safety = deriveRestaurantSafety(reviews);
  assert.equal(safety.level.key, "aman", "< 3 review → badge tidak tampil (Aman)");
});

test("deriveRestaurantSafety: Gawat requires >= 3 keyword from >= 2 reviewers", () => {
  // 3 keyword gawat dari 2 reviewer berbeda → Gawat.
  const reviews = [
    { name: "Andi", comment: "basi dan berjamur" }, // 2 keyword gawat
    { name: "Budi", comment: "bau busuk" },         // 1 keyword gawat
    { name: "Citra", comment: "enak sih" },         // 0 keyword gawat
  ];
  const safety = deriveRestaurantSafety(reviews);
  assert.equal(safety.level.key, "gawat", "3 keyword gawat dari 2 reviewer → Gawat");
});

test("deriveRestaurantSafety: 3 keyword gawat dari 1 reviewer TIDAK cukup", () => {
  // 3 keyword gawat tetapi dari 1 reviewer saja → tidak jadi Gawat.
  const reviews = [
    { name: "Andi", comment: "basi, berjamur, dan bau busuk" }, // 3 keyword, 1 reviewer
    { name: "Budi", comment: "enak kok" },
    { name: "Citra", comment: "segar" },
  ];
  const safety = deriveRestaurantSafety(reviews);
  assert.notEqual(safety.level.key, "gawat", "3 keyword dari 1 reviewer → tidak Gawat");
});

test("deriveRestaurantSafety: Warning if >= 3 keyword Warning", () => {
  const reviews = [
    { name: "Andi", comment: "kurang segar" },
    { name: "Budi", comment: "dingin dan keras" },   // 2 keyword warning
    { name: "Citra", comment: "agak asam" },
  ];
  const safety = deriveRestaurantSafety(reviews);
  assert.equal(safety.level.key, "warning", ">= 3 keyword Warning → Warning");
});

test("deriveRestaurantSafety: Warning if 1-2 keyword Gawat", () => {
  // 1 keyword gawat → Warning (bukan Gawat).
  const reviews = [
    { name: "Andi", comment: "basi sedikit" },
    { name: "Budi", comment: "enak" },
    { name: "Citra", comment: "fresh" },
  ];
  const safety = deriveRestaurantSafety(reviews);
  assert.equal(safety.level.key, "warning", "1 keyword Gawat → Warning");

  // 2 keyword gawat dari 2 reviewer → Warning (belum 3 keyword).
  // Catatan: pakai keyword yang tidak match substring lain (basi, keracunan)
  // agar tidak double-count.
  const reviews2 = [
    { name: "Andi", comment: "basi" },
    { name: "Budi", comment: "keracunan" },
    { name: "Citra", comment: "segar" },
  ];
  const safety2 = deriveRestaurantSafety(reviews2);
  assert.equal(safety2.level.key, "warning", "2 keyword Gawat → Warning");
});

test("deriveRestaurantSafety: Aman if no threshold met", () => {
  const reviews = [
    { name: "Andi", comment: "enak dan segar" },
    { name: "Budi", comment: "bersih" },
    { name: "Citra", comment: "hangat" },
  ];
  const safety = deriveRestaurantSafety(reviews);
  assert.equal(safety.level.key, "aman");
});

test("deriveRestaurantSafety: backend level takes priority", () => {
  // Backend mengirim "Gawat" → badge jadi Gawat walau review lokal semua positif.
  const reviews = [
    { name: "Andi", comment: "enak semua" },
    { name: "Budi", comment: "segar" },
    { name: "Citra", comment: "fresh" },
  ];
  const safety = deriveRestaurantSafety(reviews, "Gawat");
  assert.equal(safety.level.key, "gawat", "backend level prioritas tertinggi");
});

test("deriveRestaurantSafety: safe with empty or invalid input", () => {
  const safety = deriveRestaurantSafety(null);
  assert.equal(safety.level.key, "aman");
  assert.deepEqual(safety.keywords, []);
});

test("deriveRestaurantSafety: counts reviewer uniqueness correctly", () => {
  // 4 keyword gawat, tetapi dari 1 reviewer (nama sama) → tidak Gawat.
  const reviews = [
    { name: "Andi", comment: "basi" },
    { name: "Andi", comment: "berjamur" },
    { name: "Andi", comment: "bau busuk" },
    { name: "Andi", comment: "berlendir" },
  ];
  const safety = deriveRestaurantSafety(reviews);
  assert.notEqual(safety.level.key, "gawat", "1 reviewer saja → tidak Gawat");
});

test("deriveRestaurantSafety: anonymous reviewers counted as unique by index", () => {
  // Review tanpa nama → gunakan indeks sebagai identitas unik.
  const reviews = [
    { comment: "basi" },           // __anon_0
    { comment: "berjamur" },       // __anon_1
    { comment: "bau busuk" },      // __anon_2
  ];
  const safety = deriveRestaurantSafety(reviews);
  assert.equal(safety.level.key, "gawat", "3 keyword dari 3 reviewer anonim → Gawat");
});

// ---------------------------------------------------------------------------
// normalizeSafetyLevel
// ---------------------------------------------------------------------------

test("normalizeSafetyLevel maps strings case-insensitively and rejects junk", () => {
  assert.equal(normalizeSafetyLevel("WARNING"), SAFETY_LEVELS.warning);
  assert.equal(normalizeSafetyLevel("Gawat"), SAFETY_LEVELS.gawat);
  assert.equal(normalizeSafetyLevel("aman"), SAFETY_LEVELS.aman);
  assert.equal(normalizeSafetyLevel("tidak-ada"), null);
  assert.equal(normalizeSafetyLevel(""), null);
});

// ---------------------------------------------------------------------------
// Backend API integration helpers (ML #1 + Hybrid LLM)
// ---------------------------------------------------------------------------

test("normalizeBackendReview maps review_keywords and reviewer fallback name", () => {
  const normalized = normalizeBackendReview({
    id: 10,
    order_id: 55,
    reviewer_id: 9,
    rating: "4",
    comment: "Masih hangat tapi agak dingin kuahnya",
    review_keywords: [{ id: 1, keyword: "dingin", level: "WARNING" }],
  });
  assert.equal(normalized.id, 10);
  assert.equal(normalized.name, "Pelanggan #9");
  assert.equal(normalized.rating, 4);
  assert.equal(normalized.review_keywords.length, 1);
});

test("fetchProductReviews and fetchUmkmKeywordSafety parse API payloads and fallback safely", async () => {
  const originalFetch = globalThis.fetch;
  globalThis.fetch = async (url) => {
    const target = String(url);
    if (target.includes("/api/reviews/product/7")) {
      return new Response(
        JSON.stringify({
          reviews: [{ id: 1, reviewer_id: 3, rating: 5, comment: "Segar dan enak", review_keywords: [] }],
        }),
        { status: 200, headers: { "content-type": "application/json" } },
      );
    }
    if (target.includes("/api/reviews/keywords/5")) {
      return new Response(
        JSON.stringify({ umkm_id: 5, total_aman: 4, total_warning: 1, total_gawat: 0, safety_level: "AMAN" }),
        { status: 200, headers: { "content-type": "application/json" } },
      );
    }
    throw new Error("network error");
  };

  try {
    const revApi = await fetchProductReviews(7);
    assert.equal(revApi.source, "api");
    assert.equal(revApi.reviews.length, 1);
    assert.equal(revApi.reviews[0].name, "Pelanggan #3");

    const slugSkip = await fetchProductReviews("nasi-campur-bali");
    assert.equal(slugSkip.source, "fallback");
    assert.equal(slugSkip.reviews, null);

    const kwApi = await fetchUmkmKeywordSafety(5);
    assert.equal(kwApi.source, "api");
    assert.equal(kwApi.safety_level, "AMAN");
    assert.equal(kwApi.total_aman, 4);

    const kwErr = await fetchUmkmKeywordSafety(999);
    assert.equal(kwErr.source, "fallback");
    assert.equal(kwErr.safety_level, null);
  } finally {
    globalThis.fetch = originalFetch;
  }
});

test("submitReview validates inputs and returns ML #1 + Hybrid LLM prediction on success", async () => {
  const originalFetch = globalThis.fetch;
  let called = false;
  let capturedMethod = "";
  let capturedUrl = "";

  globalThis.fetch = async (url, init) => {
    called = true;
    capturedUrl = String(url);
    capturedMethod = init?.method || "GET";
    return new Response(
      JSON.stringify({
        message: "Review berhasil disimpan",
        prediction: {
          level: "GAWAT",
          confidence: 0.91,
          top_terms: ["basi"],
          needs_llm_check: true,
          llm_verification: {
            verified_level: "GAWAT",
            reason: "Terindikasi makanan basi.",
            action: "Periksa batch produksi segera.",
            model: "openai/gpt-oss-120b",
          },
        },
      }),
      { status: 200, headers: { "content-type": "application/json" } },
    );
  };

  try {
    const invalidOrder = await submitReview({ orderId: "ORD-DEMO", rating: 5, comment: "ok" });
    assert.equal(invalidOrder.ok, false);
    assert.equal(called, false);

    const invalidRating = await submitReview({ orderId: 12, rating: 6, comment: "ok" });
    assert.equal(invalidRating.ok, false);
    assert.equal(called, false);

    const okRes = await submitReview({ orderId: 12, rating: 1, comment: "Sudah basi", keywords: ["basi"] });
    assert.equal(called, true);
    assert.ok(capturedUrl.endsWith("/api/reviews"));
    assert.equal(capturedMethod, "POST");
    assert.equal(okRes.ok, true);
    assert.equal(okRes.prediction.level, "GAWAT");
    assert.equal(okRes.prediction.llm_verification.verified_level, "GAWAT");
  } finally {
    globalThis.fetch = originalFetch;
  }
});

// ---------------------------------------------------------------------------
// orderReviewStatus — status ulasan di riwayat order
// ---------------------------------------------------------------------------

test("orderReviewStatus: tanpa ulasan tetap belum diulas", () => {
  assert.equal(orderReviewStatus({ id: 1, review: null }), null);
  assert.equal(orderReviewStatus({ id: 1 }), null);
});

test("orderReviewStatus: ulasan dari server terbaca tanpa hasil kirim di halaman", () => {
  for (const level of ["AMAN", "WARNING", "GAWAT"]) {
    assert.deepEqual(orderReviewStatus({ id: 1, review: { id: 9, rating: 4, level } }), { level });
  }
});

test("orderReviewStatus: level null tidak ditebak AMAN", () => {
  assert.deepEqual(orderReviewStatus({ id: 1, review: { id: 9, rating: 4, level: null } }), { level: null });
});

test("orderReviewStatus: baru dikirim langsung sudah diulas, level menunggu data server", () => {
  assert.deepEqual(orderReviewStatus({ id: 1, review: null }, true), { level: null });
  assert.deepEqual(orderReviewStatus({ id: 1, review: { id: 9, rating: 2, level: "WARNING" } }, true), { level: "WARNING" });
});
