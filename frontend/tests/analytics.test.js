import test from "node:test";
import assert from "node:assert/strict";
import {
  fallbackTopProducts,
  fetchListingMetrics,
  fetchSalesTrend,
  fetchUmkmInsight,
  fetchWasteLogs,
  normalizeInsight,
  normalizeProductSales,
} from "../src/lib/analytics.js";

test("normalizeProductSales coerces numeric fields and supplies defaults", () => {
  const row = normalizeProductSales({ product_id: 7, name: "Nasi Kotak", units_sold: "12", revenue: "240000" });
  assert.equal(row.product_id, 7);
  assert.equal(row.name, "Nasi Kotak");
  assert.equal(row.units_sold, 12);
  assert.equal(row.revenue, 240000);
  assert.equal(row.orders_count, 0);
});

test("normalizeProductSales handles empty input safely", () => {
  const row = normalizeProductSales(undefined);
  assert.equal(row.product_id, 0);
  assert.equal(row.name, "Produk");
  assert.equal(row.units_sold, 0);
});

test("normalizeInsight normalizes nested top_products", () => {
  const insight = normalizeInsight({
    umkm_id: 1,
    avg_rating: "4.5",
    review_count: "10",
    top_products: [{ product_id: 1, name: "A", units_sold: "5" }],
  });
  assert.equal(insight.avg_rating, 4.5);
  assert.equal(insight.review_count, 10);
  assert.equal(insight.top_products.length, 1);
  assert.equal(insight.top_products[0].units_sold, 5);
});

test("normalizeInsight tolerates missing top_products", () => {
  const insight = normalizeInsight({ avg_rating: 3 });
  assert.deepEqual(insight.top_products, []);
  assert.equal(insight.total_units, 0);
});

test("fallbackTopProducts are already valid shapes", () => {
  const normalized = fallbackTopProducts.map(normalizeProductSales);
  assert.ok(normalized.every((p) => p.units_sold > 0 && p.name.length > 0));
});

test("normalizeInsight preserves ai_insight and supplies safe defaults when absent", () => {
  const withAi = normalizeInsight({
    umkm_id: 2,
    ai_insight: {
      summary: "Ringkasan LLM",
      recommendations: ["Saran 1", "  ", "Saran 2"],
      model: "openai/gpt-oss-120b",
      source: "llm",
    },
  });
  assert.equal(withAi.ai_insight.summary, "Ringkasan LLM");
  assert.deepEqual(withAi.ai_insight.recommendations, ["Saran 1", "Saran 2"]);
  assert.equal(withAi.ai_insight.model, "openai/gpt-oss-120b");
  assert.equal(withAi.ai_insight.source, "llm");

  const withoutAi = normalizeInsight({});
  assert.equal(withoutAi.ai_insight.summary, "");
  assert.deepEqual(withoutAi.ai_insight.recommendations, []);
  assert.equal(withoutAi.ai_insight.source, "deterministic_fallback");
});

test("fetchUmkmInsight returns api source with ai_insight and falls back safely offline", async () => {
  const originalFetch = globalThis.fetch;
  globalThis.fetch = async () =>
    new Response(
      JSON.stringify({
        umkm_id: "3",
        avg_rating: 4.7,
        review_count: 12,
        total_revenue: 500000,
        total_units: 25,
        top_products: [],
        keyword_safety: { badge: "Aman", top_positive: [], top_negative: [] },
        ai_insight: {
          summary: "Penjualan stabil",
          recommendations: ["Pertahankan stok"],
          model: "openai/gpt-oss-120b",
          source: "llm",
        },
      }),
      { status: 200, headers: { "content-type": "application/json" } },
    );

  try {
    const apiRes = await fetchUmkmInsight(3);
    assert.equal(apiRes.source, "api");
    assert.equal(apiRes.total_units, 25);
    assert.equal(apiRes.ai_insight.source, "llm");
    assert.equal(apiRes.ai_insight.summary, "Penjualan stabil");

    globalThis.fetch = async () => {
      throw new Error("offline");
    };
    // Offline: tanpa angka demo (pendapatan/rating 0, ringkasan kosong) agar halaman UMKM tampil empty state.
    const fallbackRes = await fetchUmkmInsight(3);
    assert.equal(fallbackRes.source, "error");
    assert.equal(fallbackRes.total_revenue, 0);
    assert.equal(fallbackRes.review_count, 0);
    assert.equal(fallbackRes.ai_insight.summary, "");
  } finally {
    globalThis.fetch = originalFetch;
  }
});

// Temuan F-04: endpoint analitik dan waste log wajib login, jadi token sesi harus ikut terkirim.
test("analitik dan waste log mengirim Authorization hanya bila token ada", async (t) => {
  const originalFetch = globalThis.fetch;
  let token = "token-uji";
  globalThis.window = {};
  globalThis.localStorage = { getItem: (key) => (key === "saveplate_token" ? token : null) };
  t.after(() => {
    globalThis.fetch = originalFetch;
    delete globalThis.window;
    delete globalThis.localStorage;
  });
  let sent;
  globalThis.fetch = async (url, options) => {
    sent.push(new Headers(options.headers).get("authorization"));
    return Response.json([]);
  };
  const callAll = async () => {
    sent = [];
    for (const call of [fetchUmkmInsight, fetchListingMetrics, fetchSalesTrend, fetchWasteLogs]) await call(3);
    return sent;
  };

  assert.deepEqual(await callAll(), Array(4).fill("Bearer token-uji"));
  token = null;
  assert.deepEqual(await callAll(), Array(4).fill(null));
});
