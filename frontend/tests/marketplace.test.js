import test from "node:test";
import assert from "node:assert/strict";
import {
  displayedRecommendations,
  fetchMarketplaceProduct,
  fetchRecommendedProducts,
  filterMarketplaceProducts,
  normalizeMarketplaceProduct,
  selectRecommendedProducts,
} from "../src/lib/marketplace.js";

const now = Date.now();
const products = [
  { id: 1, name: "Nasi Campur Bali", category: "Nasi", vendor: "Warung Bu Ratih", rescue_price: 12000, distanceKm: 0.8, food_trust_status: "Fresh", stock: 5, _baseScore: 100, _publishMs: now - 3600000, _expiresMs: now + 7200000 },
  { id: 2, name: "Roti Sourdough", category: "Bakery", vendor: "Roti Kayu", rescue_price: 22000, distanceKm: 1.2, food_trust_status: "Layak Dijual", stock: 3, _baseScore: 85, _publishMs: now - 3600000, _expiresMs: now + 7200000 },
  { id: 3, name: "Paket Gorengan", category: "Snack", vendor: "Kios Sari", rescue_price: 6000, distanceKm: 0.4, food_trust_status: "Segera Dijual", stock: 10, _baseScore: 70, _publishMs: now - 3600000, _expiresMs: now + 3600000 },
];

test("filterMarketplaceProducts matches names and UMKM names without case sensitivity", () => {
  assert.deepEqual(
    filterMarketplaceProducts(products, { search: "kayu" }).map((product) => product.id),
    [2],
  );
});

test("filterMarketplaceProducts applies a category and Food Trust Index together", () => {
  assert.deepEqual(
    filterMarketplaceProducts(products, { category: "Snack", trustStatus: "Segera Dijual" }).map((product) => product.id),
    [3],
  );
});

test("filterMarketplaceProducts sorts nearby rescue deals first", () => {
  assert.deepEqual(
    filterMarketplaceProducts(products, { sort: "nearest" }).map((product) => product.id),
    [3, 1, 2],
  );
});

test("normalizeMarketplaceProduct keeps API data and supplies display-safe defaults", () => {
  const product = normalizeMarketplaceProduct({ id: 9, name: "Nasi Hemat", rescue_price: 10000, original_price: 20000, stock: 2 });
  assert.equal(product.food_trust_status, "Layak Dijual");
  assert.equal(product.vendor, null);
  assert.equal(product.distanceKm, null);
  assert.equal(product.discountPercent, 50);
});

test("filterMarketplaceProducts hides products with stock <= 0", () => {
  const testProducts = [
    { id: 1, name: "Product A", category: "Nasi", vendor: "Vendor A", rescue_price: 10000, distanceKm: 1, food_trust_status: "Fresh", stock: 5, _baseScore: 100, _publishMs: Date.now() - 3600000, _expiresMs: Date.now() + 3600000 },
    { id: 2, name: "Product B", category: "Nasi", vendor: "Vendor B", rescue_price: 10000, distanceKm: 1, food_trust_status: "Fresh", stock: 0, _baseScore: 100, _publishMs: Date.now() - 3600000, _expiresMs: Date.now() + 3600000 },
  ];
  const result = filterMarketplaceProducts(testProducts, {});
  assert.equal(result.length, 1);
  assert.equal(result[0].id, 1);
});

test("filterMarketplaceProducts hides products with status Tidak Layak Konsumsi", () => {
  const testProducts = [
    { id: 1, name: "Product A", category: "Nasi", vendor: "Vendor A", rescue_price: 10000, distanceKm: 1, food_trust_status: "Fresh", stock: 5, _baseScore: 100, _publishMs: Date.now() - 3600000, _expiresMs: Date.now() + 3600000 },
    { id: 2, name: "Product B", category: "Nasi", vendor: "Vendor B", rescue_price: 10000, distanceKm: 1, food_trust_status: "Tidak Layak Konsumsi", stock: 5, _baseScore: 100, _publishMs: Date.now() - 3600000, _expiresMs: Date.now() + 3600000 },
  ];
  const result = filterMarketplaceProducts(testProducts, {});
  assert.equal(result.length, 1);
  assert.equal(result[0].id, 1);
});

test("filterMarketplaceProducts hides products with status Tidak Disarankan Dijual", () => {
  const testProducts = [
    { id: 1, name: "Product A", category: "Nasi", vendor: "Vendor A", rescue_price: 10000, distanceKm: 1, food_trust_status: "Layak Dijual", stock: 5, _baseScore: 85, _publishMs: Date.now() - 3600000, _expiresMs: Date.now() + 3600000 },
    { id: 2, name: "Product B", category: "Nasi", vendor: "Vendor B", rescue_price: 10000, distanceKm: 1, food_trust_status: "Tidak Disarankan Dijual", stock: 5, _baseScore: 85, _publishMs: Date.now() - 3600000, _expiresMs: Date.now() + 3600000 },
  ];
  const result = filterMarketplaceProducts(testProducts, {});
  assert.equal(result.length, 1);
  assert.equal(result[0].id, 1);
});

test("filterMarketplaceProducts hides expired products", () => {
  const now = Date.now();
  const testProducts = [
    { id: 1, name: "Product A", category: "Nasi", vendor: "Vendor A", rescue_price: 10000, distanceKm: 1, food_trust_status: "Fresh", stock: 5, _baseScore: 100, _publishMs: now - 7200000, _expiresMs: now + 3600000 },
    { id: 2, name: "Product B", category: "Nasi", vendor: "Vendor B", rescue_price: 10000, distanceKm: 1, food_trust_status: "Fresh", stock: 5, _baseScore: 100, _publishMs: now - 7200000, _expiresMs: now - 1000 },
  ];
  const result = filterMarketplaceProducts(testProducts, {});
  assert.equal(result.length, 1);
  assert.equal(result[0].id, 1);
});

test("filterMarketplaceProducts treats null/undefined stock as available", () => {
  const testProducts = [
    { id: 1, name: "Product A", category: "Nasi", vendor: "Vendor A", rescue_price: 10000, distanceKm: 1, food_trust_status: "Fresh", stock: null, _baseScore: 100, _publishMs: Date.now() - 3600000, _expiresMs: Date.now() + 3600000 },
    { id: 2, name: "Product B", category: "Nasi", vendor: "Vendor B", rescue_price: 10000, distanceKm: 1, food_trust_status: "Fresh", stock: undefined, _baseScore: 100, _publishMs: Date.now() - 3600000, _expiresMs: Date.now() + 3600000 },
  ];
  const result = filterMarketplaceProducts(testProducts, {});
  assert.equal(result.length, 2);
});

test("selectRecommendedProducts returns slice(12, 16) when products > 12", () => {
  const now = Date.now();
  const largeProductSet = Array.from({ length: 20 }, (_, i) => ({
    id: i + 1,
    name: `Product ${i + 1}`,
    category: "Nasi",
    vendor: "Vendor",
    rescue_price: 10000,
    distanceKm: 1,
    food_trust_status: "Fresh",
    stock: 5,
    _baseScore: 100,
    _publishMs: now - 3600000,
    _expiresMs: now + 3600000,
  }));
  const result = selectRecommendedProducts(largeProductSet, { now });
  assert.equal(result.length, 4);
  assert.equal(result[0].id, 13);
  assert.equal(result[3].id, 16);
});

test("selectRecommendedProducts returns top 4 by score when products <= 12", () => {
  const now = Date.now();
  const smallProductSet = [
    { id: 1, name: "Low Score", rescue_price: 10000, distanceKm: 1, food_trust_status: "Segera Dijual", _baseScore: 70, _publishMs: now - 3600000, _expiresMs: now + 1800000 },
    { id: 2, name: "High Score", rescue_price: 10000, distanceKm: 1, food_trust_status: "Fresh", _baseScore: 100, _publishMs: now - 3600000, _expiresMs: now + 7200000 },
    { id: 3, name: "Medium Score", rescue_price: 10000, distanceKm: 1, food_trust_status: "Layak Dijual", _baseScore: 85, _publishMs: now - 3600000, _expiresMs: now + 3600000 },
  ];
  const result = selectRecommendedProducts(smallProductSet, { now });
  assert.equal(result.length, 3);
  assert.equal(result[0].id, 2);
  assert.equal(result[1].id, 3);
  assert.equal(result[2].id, 1);
});

test("selectRecommendedProducts returns empty array when products is empty", () => {
  const result = selectRecommendedProducts([], { now: Date.now() });
  assert.equal(result.length, 0);
});

test("selectRecommendedProducts returns all products when < 4 products available", () => {
  const now = Date.now();
  const twoProducts = [
    { id: 1, name: "Product A", rescue_price: 10000, distanceKm: 1, food_trust_status: "Fresh", _baseScore: 100, _publishMs: now - 3600000, _expiresMs: now + 3600000 },
    { id: 2, name: "Product B", rescue_price: 10000, distanceKm: 1, food_trust_status: "Layak Dijual", _baseScore: 85, _publishMs: now - 3600000, _expiresMs: now + 3600000 },
  ];
  const result = selectRecommendedProducts(twoProducts, { now });
  assert.equal(result.length, 2);
});

test("filterMarketplaceProducts filters by promo (discount >= 40%)", () => {
  const now = Date.now();
  const testProducts = [
    { id: 1, name: "High Discount", category: "Nasi", vendor: "Vendor A", original_price: 20000, rescue_price: 10000, distanceKm: 1, food_trust_status: "Fresh", stock: 5, _baseScore: 100, _publishMs: now - 3600000, _expiresMs: now + 3600000 },
    { id: 2, name: "Low Discount", category: "Nasi", vendor: "Vendor B", original_price: 20000, rescue_price: 15000, distanceKm: 1, food_trust_status: "Fresh", stock: 5, _baseScore: 100, _publishMs: now - 3600000, _expiresMs: now + 3600000 },
  ];
  const result = filterMarketplaceProducts(testProducts, { promo: true });
  assert.equal(result.length, 1);
  assert.equal(result[0].id, 1);
});

test("filterMarketplaceProducts filters by rating >= 4.5", () => {
  const now = Date.now();
  const testProducts = [
    { id: 1, name: "High Rating", category: "Nasi", vendor: "Vendor A", rescue_price: 10000, distanceKm: 1, food_trust_status: "Fresh", stock: 5, rating: 4.8, _baseScore: 100, _publishMs: now - 3600000, _expiresMs: now + 3600000 },
    { id: 2, name: "Low Rating", category: "Nasi", vendor: "Vendor B", rescue_price: 10000, distanceKm: 1, food_trust_status: "Fresh", stock: 5, rating: 3.9, _baseScore: 100, _publishMs: now - 3600000, _expiresMs: now + 3600000 },
  ];
  const result = filterMarketplaceProducts(testProducts, { minRating: 4.5 });
  assert.equal(result.length, 1);
  assert.equal(result[0].id, 1);
});

test("filterMarketplaceProducts filters by distance < 1 km", () => {
  const now = Date.now();
  const testProducts = [
    { id: 1, name: "Near", category: "Nasi", vendor: "Vendor A", rescue_price: 10000, distanceKm: 0.5, food_trust_status: "Fresh", stock: 5, _baseScore: 100, _publishMs: now - 3600000, _expiresMs: now + 3600000 },
    { id: 2, name: "Far", category: "Nasi", vendor: "Vendor B", rescue_price: 10000, distanceKm: 2.0, food_trust_status: "Fresh", stock: 5, _baseScore: 100, _publishMs: now - 3600000, _expiresMs: now + 3600000 },
  ];
  const result = filterMarketplaceProducts(testProducts, { maxDistanceKm: 1 });
  assert.equal(result.length, 1);
  assert.equal(result[0].id, 1);
});

test("filterMarketplaceProducts filters by openNow (not expired)", () => {
  const now = Date.now();
  const testProducts = [
    { id: 1, name: "Open", category: "Nasi", vendor: "Vendor A", rescue_price: 10000, distanceKm: 1, food_trust_status: "Fresh", stock: 5, _baseScore: 100, _publishMs: now - 3600000, _expiresMs: now + 3600000 },
    { id: 2, name: "Expired", category: "Nasi", vendor: "Vendor B", rescue_price: 10000, distanceKm: 1, food_trust_status: "Fresh", stock: 5, _baseScore: 100, _publishMs: now - 7200000, _expiresMs: now - 1000 },
  ];
  const result = filterMarketplaceProducts(testProducts, { openNow: true });
  assert.equal(result.length, 1);
  assert.equal(result[0].id, 1);
});

test("filterMarketplaceProducts combines multiple filters with AND logic", () => {
  const now = Date.now();
  const testProducts = [
    { id: 1, name: "Match All", category: "Nasi", vendor: "Vendor A", original_price: 20000, rescue_price: 10000, distanceKm: 0.5, food_trust_status: "Fresh", stock: 5, rating: 4.8, _baseScore: 100, _publishMs: now - 3600000, _expiresMs: now + 3600000 },
    { id: 2, name: "No Promo", category: "Nasi", vendor: "Vendor B", original_price: 20000, rescue_price: 15000, distanceKm: 0.5, food_trust_status: "Fresh", stock: 5, rating: 4.8, _baseScore: 100, _publishMs: now - 3600000, _expiresMs: now + 3600000 },
    { id: 3, name: "Far", category: "Nasi", vendor: "Vendor C", original_price: 20000, rescue_price: 10000, distanceKm: 2.0, food_trust_status: "Fresh", stock: 5, rating: 4.8, _baseScore: 100, _publishMs: now - 3600000, _expiresMs: now + 3600000 },
  ];
  const result = filterMarketplaceProducts(testProducts, { promo: true, minRating: 4.5, maxDistanceKm: 1 });
  assert.equal(result.length, 1);
  assert.equal(result[0].id, 1);
});

test("filterMarketplaceProducts sorts by lowest-price", () => {
  const now = Date.now();
  const testProducts = [
    { id: 1, name: "Expensive", category: "Nasi", vendor: "Vendor A", rescue_price: 20000, distanceKm: 1, food_trust_status: "Fresh", stock: 5, _baseScore: 100, _publishMs: now - 3600000, _expiresMs: now + 3600000 },
    { id: 2, name: "Cheap", category: "Nasi", vendor: "Vendor B", rescue_price: 8000, distanceKm: 1, food_trust_status: "Fresh", stock: 5, _baseScore: 100, _publishMs: now - 3600000, _expiresMs: now + 3600000 },
    { id: 3, name: "Medium", category: "Nasi", vendor: "Vendor C", rescue_price: 15000, distanceKm: 1, food_trust_status: "Fresh", stock: 5, _baseScore: 100, _publishMs: now - 3600000, _expiresMs: now + 3600000 },
  ];
  const result = filterMarketplaceProducts(testProducts, { sort: "lowest-price" });
  assert.deepEqual(result.map(p => p.id), [2, 3, 1]);
});

// Test countdown timer fix - produk tanpa expires_at harus punya _expiresMs deterministik
test("normalizeMarketplaceProduct: produk tanpa expires_at tapi punya created_at menghasilkan _expiresMs deterministik", () => {
  const createdAt = new Date("2026-07-25T10:00:00Z");
  const product = normalizeMarketplaceProduct({
    id: 999,
    name: "Test Product",
    created_at: createdAt.toISOString(),
    expires_at: null, // NULL seperti data lama di database
    timerMinutes: 120
  });
  
  const expectedExpiresMs = createdAt.getTime() + 120 * 60 * 1000;
  assert.strictEqual(product._expiresMs, expectedExpiresMs, "Should derive _expiresMs from created_at + timerMinutes");
  assert.ok(Number.isFinite(product._expiresMs), "_expiresMs should be a valid timestamp");
});

test("normalizeMarketplaceProduct: multiple normalisasi menghasilkan _expiresMs yang sama (tidak bergantung waktu mount)", () => {
  const rawProduct = {
    id: 888,
    name: "Test Product 2",
    published_at: "2026-07-25T08:30:00Z",
    expires_at: null,
    timerMinutes: 180
  };
  
  const normalized1 = normalizeMarketplaceProduct(rawProduct);
  // Simulasi "refresh halaman" dengan normalisasi ulang
  const normalized2 = normalizeMarketplaceProduct(rawProduct);
  
  assert.strictEqual(normalized1._expiresMs, normalized2._expiresMs, "Timer harus konsisten lintas refresh");
});

test("normalizeMarketplaceProduct: produk dengan expires_at eksplisit tidak terpengaruh fix", () => {
  const expiresAt = new Date("2026-07-25T20:00:00Z");
  const product = normalizeMarketplaceProduct({
    id: 777,
    name: "Test Product 3",
    created_at: "2026-07-25T10:00:00Z",
    expires_at: expiresAt.toISOString(),
    timerMinutes: 600 // Ini akan diabaikan karena expires_at ada
  });
  
  assert.strictEqual(product._expiresMs, expiresAt.getTime(), "Should use explicit expires_at");
});
test("normalizeMarketplaceProduct: produk API tanpa expires_at dan tanpa timerMinutes menggunakan default", () => {
  const createdAt = new Date("2026-07-25T10:00:00Z");
  const product = normalizeMarketplaceProduct({
    id: 666,
    name: "Real API Product",
    created_at: createdAt.toISOString(),
    expires_at: null,
    // NO timerMinutes field - mimics real API response
  });
  
  // Should use defaultMetadata.timerMinutes (120 minutes)
  const expectedExpiresMs = createdAt.getTime() + 120 * 60 * 1000;
  assert.strictEqual(product._expiresMs, expectedExpiresMs, "Should derive _expiresMs from created_at + default timerMinutes");
  assert.ok(Number.isFinite(product._expiresMs), "_expiresMs should be a valid timestamp");
});

test("normalizeMarketplaceProduct preserves ML #2 fields and suppresses BELUM_CUKUP_DATA safety_level", () => {
  const neutral = normalizeMarketplaceProduct({
    id: 12,
    umkm_id: 5,
    name: "Nasi Padang",
    original_price: 24000,
    rescue_price: 12000,
    stock: 4,
    safety_level: "BELUM_CUKUP_DATA",
    smart_score: 78.45,
    computed_food_score: 88,
    recommendation_reason: "Segera diselamatkan sebelum kedaluwarsa",
    score_breakdown: { content_similarity: 0.5, urgency_score: 0.8, discount_score: 1, safety_score: 0.85 },
  });
  assert.equal(neutral.umkm_id, 5);
  assert.equal(neutral.safety_level, null);
  assert.equal(neutral.smart_score, 78.45);
  assert.equal(neutral.computed_food_score, 88);
  assert.equal(neutral.recommendation_reason, "Segera diselamatkan sebelum kedaluwarsa");
  assert.equal(neutral.score_breakdown.urgency_score, 0.8);

  const warned = normalizeMarketplaceProduct({ id: 13, safety_level: "warning" });
  assert.equal(warned.safety_level, "WARNING");
});

test("fetchRecommendedProducts calls /api/products/recommended with query params and normalizes ML #2 payload", async () => {
  const originalFetch = globalThis.fetch;
  let capturedUrl = "";
  globalThis.fetch = async (url) => {
    capturedUrl = String(url);
    return new Response(
      JSON.stringify({
        mode: "query",
        total: 1,
        products: [
          {
            id: 42,
            umkm_id: 7,
            name: "Roti Gandum Surplus",
            category: "Bakery",
            original_price: 30000,
            rescue_price: 15000,
            stock: 3,
            food_trust_status: "Fresh",
            smart_score: 84.2,
            computed_food_score: 91,
            safety_level: "AMAN",
            recommendation_reason: "Relevan dengan minat pencarian Anda",
          },
        ],
      }),
      { status: 200, headers: { "content-type": "application/json" } },
    );
  };

  try {
    const res = await fetchRecommendedProducts({ q: "roti", category: "Bakery", limit: 4 });
    assert.ok(capturedUrl.includes("/api/products/recommended?"));
    assert.ok(capturedUrl.includes("q=roti"));
    assert.ok(capturedUrl.includes("category=Bakery"));
    assert.ok(capturedUrl.includes("limit=4"));
    assert.equal(res.source, "api");
    assert.equal(res.mode, "query");
    assert.equal(res.products.length, 1);
    assert.equal(res.products[0].smart_score, 84.2);
    assert.equal(res.products[0].safety_level, "AMAN");
  } finally {
    globalThis.fetch = originalFetch;
  }
});

test("fetchRecommendedProducts skips network for non-numeric slug and returns error (no mock) on fetch failure", async () => {
  const originalFetch = globalThis.fetch;
  let fetchCalled = false;
  globalThis.fetch = async () => {
    fetchCalled = true;
    throw new Error("offline");
  };

  try {
    const slugRes = await fetchRecommendedProducts({ productId: "nasi-campur-bali", limit: 4 });
    assert.equal(fetchCalled, false);
    assert.equal(slugRes.source, "skipped");
    assert.equal(slugRes.mode, "similar_product");
    assert.deepEqual(slugRes.products, []);

    const offlineRes = await fetchRecommendedProducts({ productId: 99, limit: 4 });
    assert.equal(fetchCalled, true);
    assert.equal(offlineRes.source, "error");
    assert.deepEqual(offlineRes.products, []);
  } finally {
    globalThis.fetch = originalFetch;
  }
});

import { urgencyLabel } from "../src/lib/marketplace.js";

test("filterMarketplaceProducts lowest-price sorts by dynamic unit price, not rescue_price", () => {
  const now = Date.now();
  const base = { category: "Nasi", vendor: "V", distanceKm: 1, food_trust_status: "Fresh", stock: 5, _baseScore: 100, _publishMs: now - 3600000, _expiresMs: now + 3600000 };
  const testProducts = [
    { ...base, id: 1, name: "A", rescue_price: 10000, pricing: { unit_price: 6000 } },
    { ...base, id: 2, name: "B", rescue_price: 8000, pricing: { unit_price: 8000 } },
  ];
  assert.deepEqual(filterMarketplaceProducts(testProducts, { sort: "lowest-price" }).map(p => p.id), [1, 2]);
});

test("normalizeMarketplaceProduct discountPercent uses unit price against original_price and keeps pricing", () => {
  const p = normalizeMarketplaceProduct({ id: 9, original_price: 20000, rescue_price: 12000, pricing: { unit_price: 10000, tier: "Moderate" } });
  assert.equal(p.discountPercent, 50);
  assert.equal(p.rescue_price, 12000);
  assert.equal(p.pricing.unit_price, 10000);
});

test("urgencyLabel maps tier to Indonesian labels, acmfr urgency first, Normal -> null", () => {
  assert.deepEqual(urgencyLabel({ pricing: { tier: "High Urgency" } }), { type: "high", text: "Segera diselamatkan" });
  assert.deepEqual(urgencyLabel({ pricing: { tier: "Moderate" } }), { type: "moderate", text: "Mendesak" });
  assert.equal(urgencyLabel({ pricing: { tier: "Normal" } }), null);
  assert.equal(urgencyLabel({}), null);
  assert.equal(urgencyLabel({ acmfr: { urgency_level: "Moderate" }, pricing: { tier: "High Urgency" } }).text, "Mendesak");
});

// Urutan backend sengaja tidak urut Food Score; 5 dan 3 akan dibuang saringan Food Score legacy.
function recPayload(ranker) {
  const t = Date.now();
  const iso = (ms) => new Date(t + ms).toISOString();
  const item = (id, status, expiresMs) => ({
    id, umkm_id: 1, name: `P${id}`, category: "Bakery", original_price: 20000, rescue_price: 10000, stock: 2,
    food_trust_status: status, created_at: iso(-3600000), expires_at: iso(expiresMs),
  });
  return {
    mode: "cold_start",
    ranker,
    products: [item(9, "Segera Dijual", 3600000), item(5, "Status Tak Dikenal", 7200000), item(7, "Fresh", 7200000), item(3, "Fresh", -60000)],
  };
}

async function fetchWith(payload) {
  const originalFetch = globalThis.fetch;
  globalThis.fetch = async () => new Response(JSON.stringify(payload), { status: 200, headers: { "content-type": "application/json" } });
  try {
    return await fetchRecommendedProducts({ limit: 4, city: "Bandung" });
  } finally {
    globalThis.fetch = originalFetch;
  }
}

test("displayedRecommendations shows AC-MFR results in exact backend order and content", async () => {
  const rec = await fetchWith(recPayload("acmfr"));
  assert.equal(rec.ranker, "acmfr");
  const shown = displayedRecommendations(rec, { now: Date.now(), fallbackProducts: products });
  assert.deepEqual(shown.map((p) => String(p.id)), ["9", "5", "7", "3"]);
  assert.deepEqual(shown, rec.products);
});

test("displayedRecommendations keeps legacy Food Score filter and local fallback", async () => {
  const rec = await fetchWith(recPayload("legacy"));
  const shown = displayedRecommendations(rec, { now: Date.now(), fallbackProducts: products });
  assert.deepEqual(shown.map((p) => String(p.id)), ["9", "7"]);
  const empty = displayedRecommendations({ ...rec, products: [] }, { now, fallbackProducts: products });
  assert.deepEqual(empty, selectRecommendedProducts(products, { now }));
  assert.deepEqual(displayedRecommendations({ source: "error", products: [] }, { now, fallbackProducts: products }), []);
  assert.deepEqual(displayedRecommendations({ source: "api", ranker: "acmfr", products: [] }, { now, fallbackProducts: products }), []);
});

import { acmfrEmptyMessage } from "../src/lib/marketplace.js";

test("acmfrEmptyMessage memilih pesan dari block_codes (Table II EMPTY_ELIGIBLE_SET)", () => {
  // Hanya produk kota lain / tanpa blokir -> belum ada produk di kota ini.
  assert.match(acmfrEmptyMessage({ CITY_MISMATCH: 5 }, "Bandung").title, /di Bandung/);
  assert.match(acmfrEmptyMessage(null, "").title, /di kotamu/);
  assert.match(acmfrEmptyMessage({}, "Bandung").title, /Belum ada makanan di Bandung/);
  // Kode terbanyak (selain CITY_MISMATCH) menentukan pesan.
  assert.match(acmfrEmptyMessage({ CITY_MISMATCH: 9, OUT_OF_RADIUS: 3, NO_STOCK: 1 }, "Bandung").title, /jangkauan lokasimu/);
  assert.match(acmfrEmptyMessage({ DEADLINE_UNREACHABLE: 2, NO_STOCK: 1 }, "Bandung").title, /tepat waktu/);
  assert.match(acmfrEmptyMessage({ NO_STOCK: 4 }, "Bandung").title, /Stok makanan di Bandung/);
  // Seri: urutan tetap (radius sebelum deadline).
  assert.match(acmfrEmptyMessage({ DEADLINE_UNREACHABLE: 2, OUT_OF_RADIUS: 2 }, "Bandung").title, /jangkauan/);
  // GAWAT / INACTIVE / quality floor -> pesan umum, tanpa menyebut alasan keamanan.
  const g = acmfrEmptyMessage({ GAWAT: 3, LOW_QUALITY_BLOCKED: 1 }, "Bandung");
  assert.match(g.title, /tersedia di Bandung/);
  assert.doesNotMatch(g.title + g.hint, /GAWAT|keamanan/i);
});

import { ORDER_ERROR_MESSAGES, ORDER_UNAVAILABLE_CODES } from "../src/lib/orders.js";

test("fetchMarketplaceProduct: 409 PRODUCT_UNSAFE (label FTI) -> tidak tersedia dengan pesan keamanan pangan", async () => {
  const original = globalThis.fetch;
  globalThis.fetch = async () => new Response(JSON.stringify({ code: "PRODUCT_UNSAFE", error: "produk tidak memenuhi standar keamanan pangan" }), { status: 409, headers: { "content-type": "application/json" } });
  try {
    assert.deepEqual(await fetchMarketplaceProduct(4), { product: undefined, source: "api", unavailableCode: "PRODUCT_UNSAFE" });
  } finally {
    globalThis.fetch = original;
  }
  assert.match(ORDER_ERROR_MESSAGES.PRODUCT_UNSAFE, /keamanan pangan/);
  assert.ok(ORDER_UNAVAILABLE_CODES.includes("PRODUCT_UNSAFE"));
});
