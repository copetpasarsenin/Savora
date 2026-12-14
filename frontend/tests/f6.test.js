import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { PRODUCT_CATEGORIES, normalizeCategory } from "../src/lib/constants.js";
import { acmfrChipLabel, acmfrLabels, cardTimer, fetchMarketplaceProducts, fetchRecommendedProducts, filterMarketplaceProducts, normalizeMarketplaceProduct } from "../src/lib/marketplace.js";

test("kategori dan alias sama dengan backend/models/category.go", () => {
  const go = readFileSync(new URL("../../backend/models/category.go", import.meta.url), "utf8");
  const canonical = go.match(/CanonicalCategories = \[\]string\{([^}]*)\}/)[1].match(/"[^"]+"/g).map((s) => s.slice(1, -1));
  assert.deepEqual(PRODUCT_CATEGORIES, canonical);
  const lookup = go.match(/categoryLookup = map\[string\]string\{([^}]*)\}/)[1];
  const pairs = [...lookup.matchAll(/"([^"]+)":\s*"([^"]+)"/g)];
  assert.ok(pairs.length > 8);
  for (const [, alias, want] of pairs) assert.equal(normalizeCategory(alias), want, alias);
});

test("normalizeCategory: huruf/spasi bebas, tak dikenal -> null", () => {
  assert.equal(normalizeCategory("  bakery  &  ROTI "), "Bakery & Roti");
  assert.equal(normalizeCategory("UMKM"), null);
  assert.equal(normalizeCategory("constructor"), null);
});

test("chip kanonik cocok dengan produk yang masih memakai alias", () => {
  const now = Date.now();
  const product = { id: 1, category: "Bakery", stock: 1, _baseScore: 90, _publishMs: now - 1000, _expiresMs: now + 3600000 };
  assert.equal(filterMarketplaceProducts([product], { category: "Bakery & Roti" }).length, 1);
  assert.equal(filterMarketplaceProducts([product], { category: "Kue & Pastri" }).length, 0);
});

test("acmfrLabels: urgensi, jarak format Indonesia, UMKM baru", () => {
  const texts = (s) => acmfrLabels(s).map((l) => l.text);
  assert.deepEqual(
    texts({ urgency_level: "High Urgency", distance_km: 6.2834, review_flag: "INSUFFICIENT_REVIEW_DATA" }),
    ["Segera diselamatkan", "6,3 km", "UMKM baru"],
  );
  assert.deepEqual(texts({ urgency_level: "Moderate", distance_km: 2, review_flag: "SUFFICIENT" }), ["Mendesak", "2,0 km"]);
  assert.deepEqual(texts({ urgency_level: "Normal", distance_km: null, review_flag: "SELLER_FALLBACK" }), []);
  assert.deepEqual(texts(undefined), []);
});

test("fetchRecommendedProducts mengirim city/lat/lon/k dan meneruskan ranker + reason_code", async () => {
  const originalFetch = globalThis.fetch;
  let url;
  globalThis.fetch = async (u) => {
    url = new URL(u);
    return new Response(
      JSON.stringify({ ranker: "acmfr", reason_code: "EMPTY_ELIGIBLE_SET", block_codes: { OUT_OF_RADIUS: 2 }, mode: "cold_start", user_status: "USER_COLD_START_BASE", products: [] }),
      { headers: { "content-type": "application/json" } },
    );
  };
  try {
    const res = await fetchRecommendedProducts({ limit: 4, city: "Cimahi", lat: -6.88, lon: 107.54 });
    assert.deepEqual(Object.fromEntries(url.searchParams), { limit: "4", k: "4", city: "Cimahi", lat: "-6.88", lon: "107.54" });
    assert.equal(res.ranker, "acmfr");
    assert.equal(res.reasonCode, "EMPTY_ELIGIBLE_SET");
    assert.deepEqual(res.blockCodes, { OUT_OF_RADIUS: 2 });
    assert.equal(res.userStatus, "USER_COLD_START_BASE");
    assert.deepEqual(res.products, []);

    await fetchRecommendedProducts({ limit: 4 });
    assert.deepEqual([...url.searchParams.keys()], ["limit", "k"]);
  } finally {
    globalThis.fetch = originalFetch;
  }
});

test("acmfrChipLabel: cold start = prioritas penyelamatan, warm/active = disesuaikan", () => {
  assert.equal(acmfrChipLabel("USER_COLD_START_BASE"), "Prioritas penyelamatan");
  assert.equal(acmfrChipLabel("USER_COLD_START_ONBOARDING"), "Prioritas penyelamatan");
  assert.equal(acmfrChipLabel("USER_WARM_UP"), "Disesuaikan untukmu");
  assert.equal(acmfrChipLabel("USER_ACTIVE"), "Disesuaikan untukmu");
  assert.equal(acmfrChipLabel(null), "Prioritas penyelamatan");
});

test("cardTimer: hitung ke pickup_deadline, fallback expires_at", () => {
  const now = Date.parse("2026-12-11T10:00:00Z");
  const withPickup = normalizeMarketplaceProduct({ id: 1, expires_at: "2026-12-11T14:00:00Z", pickup_deadline: "2026-12-11T12:00:00Z" });
  assert.deepEqual(cardTimer(withPickup, now), { seconds: 7200, label: "Batas ambil", ended: false });
  const noPickup = normalizeMarketplaceProduct({ id: 2, expires_at: "2026-12-11T14:00:00Z" });
  assert.deepEqual(cardTimer(noPickup, now), { seconds: 14400, label: "Kedaluwarsa", ended: false });
  const afterPickup = cardTimer(withPickup, Date.parse("2026-12-11T13:00:00Z"));
  assert.equal(afterPickup.seconds, 0);
  assert.equal(afterPickup.ended, true);
  assert.equal(cardTimer(normalizeMarketplaceProduct({ id: 3 }), now).ended, false);
});

test("API produk/rekomendasi mati: hasil kosong bertanda error, tanpa produk tiruan", async () => {
  const originalFetch = globalThis.fetch;
  globalThis.fetch = async () => {
    throw new Error("offline");
  };
  try {
    const list = await fetchMarketplaceProducts();
    assert.equal(list.source, "error");
    assert.deepEqual(list.products, []);
    const rec = await fetchRecommendedProducts({ limit: 4 });
    assert.equal(rec.source, "error");
    assert.deepEqual(rec.products, []);
  } finally {
    globalThis.fetch = originalFetch;
  }
});

test("closingSoon: ambang closing_soon_at dari backend, sisa tepat t_buf belum berlabel", async () => {
  const { closingSoon, urgencyLabel } = await import("../src/lib/marketplace.js");
  // Batas ambil 12:00, t_buf 15 menit -> closing_soon_at 11:45 (dihitung backend).
  const p = normalizeMarketplaceProduct({ id: 9, pickup_deadline: "2026-12-11T12:00:00Z", closing_soon_at: "2026-12-11T11:45:00Z", pricing: { tier: "High Urgency" } });
  const at = Date.parse("2026-12-11T11:45:00Z");
  assert.equal(closingSoon(p, at - 1000), false);
  assert.equal(closingSoon(p, at), false); // sisa tepat t_buf
  assert.equal(closingSoon(p, at + 1000), true);
  assert.equal(closingSoon(p, Date.parse("2026-12-11T12:00:00Z")), false); // batas lewat
  assert.equal(closingSoon(normalizeMarketplaceProduct({ id: 10 }), at + 1000), false); // tanpa batas
  // Tidak dobel: "Segera berakhir" menggantikan chip urgensi, bukan menambah.
  assert.deepEqual(urgencyLabel(p, at + 1000), { type: "high", text: "Segera berakhir" });
  assert.deepEqual(urgencyLabel(p, at - 1000), { type: "high", text: "Segera diselamatkan" });
  const labels = acmfrLabels({ urgency_level: "High Urgency", distance_km: 1 }, closingSoon(p, at + 1000)).map((l) => l.text);
  assert.deepEqual(labels, ["Segera berakhir", "1,0 km"]);
  assert.deepEqual(acmfrLabels({ urgency_level: "Moderate" }, false).map((l) => l.text), ["Mendesak"]);
});
