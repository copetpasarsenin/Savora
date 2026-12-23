// Veto GAWAT di luar ranker: backend menyembunyikan produk penjual GAWAT dari list,
// detail membalas 409 PRODUCT_SAFETY_BLOCKED, dan create order menolak dengan code yang sama.
import test from "node:test";
import assert from "node:assert/strict";
import { fetchMarketplaceProduct } from "../src/lib/marketplace.js";
import { ORDER_ERROR_MESSAGES, ORDER_UNAVAILABLE_CODES, orderErrorMessage } from "../src/lib/orders.js";
import { nextCheckoutItem, syncCartPrices, computeSubtotal } from "../src/lib/cart.js";

async function withFetch(impl, fn) {
  const original = globalThis.fetch;
  const calls = [];
  globalThis.fetch = async (url, opts) => {
    calls.push(String(url));
    return impl(url, opts);
  };
  try {
    return { result: await fn(), calls };
  } finally {
    globalThis.fetch = original;
  }
}

const json = (status, body) => new Response(JSON.stringify(body), { status, headers: { "content-type": "application/json" } });

test("fetchMarketplaceProduct memakai endpoint detail dan menormalkan produk", async () => {
  const { result, calls } = await withFetch(
    () => json(200, { id: 7, umkm_id: 3, name: "Roti", stock: 2, rescue_price: 10000, original_price: 20000, food_trust_status: "Fresh" }),
    () => fetchMarketplaceProduct("7"),
  );
  assert.ok(calls[0].endsWith("/api/products/marketplace/7"));
  assert.equal(result.source, "api");
  assert.equal(result.product.id, "7");
  assert.equal(result.unavailableCode, undefined);
});

test("fetchMarketplaceProduct: 409 PRODUCT_SAFETY_BLOCKED -> tidak tersedia, bukan error", async () => {
  const { result } = await withFetch(
    () => json(409, { code: "PRODUCT_SAFETY_BLOCKED", error: "produk sedang tidak tersedia" }),
    () => fetchMarketplaceProduct(9),
  );
  assert.deepEqual(result, { product: undefined, source: "api", unavailableCode: "PRODUCT_SAFETY_BLOCKED" });
});

test("fetchMarketplaceProduct: 404 -> tidak ditemukan; 500/jaringan -> source error", async () => {
  const notFound = await withFetch(() => json(404, { code: "PRODUCT_NOT_FOUND" }), () => fetchMarketplaceProduct(1));
  assert.deepEqual(notFound.result, { product: undefined, source: "api" });
  const server = await withFetch(() => json(500, { error: "x" }), () => fetchMarketplaceProduct(1));
  assert.equal(server.result.source, "error");
  const offline = await withFetch(() => { throw new TypeError("fetch failed"); }, () => fetchMarketplaceProduct(1));
  assert.equal(offline.result.source, "error");
  const conflictOther = await withFetch(() => json(409, { code: "LAIN" }), () => fetchMarketplaceProduct(1));
  assert.equal(conflictOther.result.source, "error");
});

test("PRODUCT_SAFETY_BLOCKED punya pesan sendiri dan dianggap produk tidak tersedia di checkout", () => {
  assert.ok(ORDER_UNAVAILABLE_CODES.includes("PRODUCT_SAFETY_BLOCKED"));
  assert.match(ORDER_ERROR_MESSAGES.PRODUCT_SAFETY_BLOCKED, /keamanan pangan/);
  assert.equal(orderErrorMessage({ code: "PRODUCT_SAFETY_BLOCKED", message: "x" }), ORDER_ERROR_MESSAGES.PRODUCT_SAFETY_BLOCKED);
});

test("keranjang: produk GAWAT (hilang dari list marketplace) jadi unavailable dan dilewati checkout", () => {
  const cart = [
    { id: "9", name: "Roti GAWAT", unit_price: 10000, rescue_price: 10000, stock: 3, qty: 1 },
    { id: "4", name: "Kue aman", unit_price: 8000, rescue_price: 8000, stock: 3, qty: 2 },
  ];
  // Backend tidak lagi mengembalikan produk 9 di GET /api/products/marketplace.
  const synced = syncCartPrices(cart, [{ id: 4, stock: 3, rescue_price: 8000 }]);
  assert.equal(synced[0].unavailable, true);
  assert.equal(synced[1].unavailable, false);
  assert.equal(nextCheckoutItem(synced).id, "4");
  assert.equal(computeSubtotal(synced), 16000);
  assert.equal(nextCheckoutItem([synced[0]]), null);
});
