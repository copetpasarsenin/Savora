// Veto deadline di luar ranker (DEADLINE_UNREACHABLE, t_travel = 0): backend menyembunyikan produk dari list,
// detail membalas 409 DEADLINE_UNREACHABLE, dan create order menolak dengan code yang sama.
import test from "node:test";
import assert from "node:assert/strict";
import { fetchMarketplaceProduct } from "../src/lib/marketplace.js";
import { ORDER_ERROR_MESSAGES, ORDER_UNAVAILABLE_CODES, orderErrorMessage } from "../src/lib/orders.js";
import { nextCheckoutItem, syncCartPrices } from "../src/lib/cart.js";

test("fetchMarketplaceProduct: 409 DEADLINE_UNREACHABLE -> tidak tersedia, bukan error", async () => {
  const original = globalThis.fetch;
  globalThis.fetch = async () =>
    new Response(JSON.stringify({ code: "DEADLINE_UNREACHABLE", error: "x" }), { status: 409, headers: { "content-type": "application/json" } });
  try {
    assert.deepEqual(await fetchMarketplaceProduct(5), { product: undefined, source: "api", unavailableCode: "DEADLINE_UNREACHABLE" });
  } finally {
    globalThis.fetch = original;
  }
});

test("DEADLINE_UNREACHABLE punya pesan sendiri dan dianggap tidak tersedia di checkout", () => {
  assert.ok(ORDER_UNAVAILABLE_CODES.includes("DEADLINE_UNREACHABLE"));
  assert.match(ORDER_ERROR_MESSAGES.DEADLINE_UNREACHABLE, /waktu pengambilan/);
  assert.equal(orderErrorMessage({ code: "DEADLINE_UNREACHABLE", message: "x" }), ORDER_ERROR_MESSAGES.DEADLINE_UNREACHABLE);
});

test("keranjang: produk yang deadline-nya tak terkejar (hilang dari list) jadi unavailable", () => {
  const cart = [
    { id: "5", name: "Roti mepet", unit_price: 10000, rescue_price: 10000, stock: 3, qty: 1 },
    { id: "6", name: "Kue", unit_price: 8000, rescue_price: 8000, stock: 3, qty: 1 },
  ];
  const synced = syncCartPrices(cart, [{ id: 6, stock: 3, rescue_price: 8000 }]);
  assert.equal(synced[0].unavailable, true);
  assert.equal(nextCheckoutItem(synced).id, "6");
});
