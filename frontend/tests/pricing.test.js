import test from "node:test";
import assert from "node:assert/strict";
import { computeCheckoutPricing, SERVICE_FEE_PERCENT } from "../src/lib/pricing.js";

test("computeCheckoutPricing calculates subtotal correctly", () => {
  const result = computeCheckoutPricing(12000, 2);
  assert.equal(result.subtotal, 24000, "subtotal = unitPrice × qty");
});

test("computeCheckoutPricing calculates service fee as 5% rounded", () => {
  // 5% dari 24000 = 1200
  const result = computeCheckoutPricing(12000, 2);
  assert.equal(result.serviceFee, 1200);
  assert.equal(SERVICE_FEE_PERCENT, 5);
});

test("computeCheckoutPricing calculates total = subtotal + serviceFee", () => {
  const result = computeCheckoutPricing(12000, 2);
  assert.equal(result.total, 25200, "24000 + 1200 = 25200");
});

test("computeCheckoutPricing rounds service fee to nearest rupiah", () => {
  // unitPrice 10001, qty 1 → subtotal 10001
  // 5% dari 10001 = 500.05 → dibulatkan ke 500
  const result = computeCheckoutPricing(10001, 1);
  assert.equal(result.serviceFee, 500, "500.05 rounded to 500");
  assert.equal(result.total, 10501);
});

test("computeCheckoutPricing handles single item", () => {
  const result = computeCheckoutPricing(15000, 1);
  assert.equal(result.subtotal, 15000);
  assert.equal(result.serviceFee, 750); // 5% dari 15000
  assert.equal(result.total, 15750);
});

test("computeCheckoutPricing clamps negative price to 0", () => {
  const result = computeCheckoutPricing(-1000, 2);
  assert.equal(result.subtotal, 0);
  assert.equal(result.serviceFee, 0);
  assert.equal(result.total, 0);
});

test("computeCheckoutPricing clamps quantity to minimum 1", () => {
  const result = computeCheckoutPricing(10000, 0);
  assert.equal(result.subtotal, 10000, "qty 0 → clamped to 1");
  assert.equal(result.total, 10500);
});

test("computeCheckoutPricing handles large quantities", () => {
  const result = computeCheckoutPricing(8000, 10);
  assert.equal(result.subtotal, 80000);
  assert.equal(result.serviceFee, 4000);
  assert.equal(result.total, 84000);
});

import { unitPrice, isAutoDiscounted, minPriceError, isMinPriceServerError } from "../src/lib/pricing.js";

test("unitPrice prefers pricing.unit_price, then stored unit_price, then rescue_price", () => {
  assert.equal(unitPrice({ rescue_price: 20000, pricing: { unit_price: 17500 } }), 17500);
  assert.equal(unitPrice({ rescue_price: 20000, unit_price: 18000 }), 18000);
  assert.equal(unitPrice({ rescue_price: 20000 }), 20000);
  assert.equal(unitPrice(null), 0);
});

test("isAutoDiscounted only when dynamic pricing active and price below p_orig", () => {
  assert.equal(isAutoDiscounted({ pricing: { dynamic_active: true, unit_price: 9000, p_orig: 10000 } }), true);
  assert.equal(isAutoDiscounted({ pricing: { dynamic_active: true, unit_price: 10000, p_orig: 10000 } }), false);
  assert.equal(isAutoDiscounted({ pricing: { dynamic_active: false, unit_price: 9000, p_orig: 10000 } }), false);
  assert.equal(isAutoDiscounted({ rescue_price: 10000 }), false);
});

test("minPriceError enforces 0 < min_price <= rescue_price", () => {
  assert.equal(minPriceError(5000, 10000), null);
  assert.equal(minPriceError(10000, 10000), null);
  assert.match(minPriceError(0, 10000), /lebih dari 0/);
  assert.match(minPriceError("", 10000), /lebih dari 0/);
  assert.match(minPriceError(12000, 10000), /melebihi harga rescue/);
  assert.match(minPriceError(-1, 10000), /negatif/);
});

test("minPriceError harga dinamis off: 0/kosong sah, min > rescue dan negatif tetap ditolak", () => {
  assert.equal(minPriceError(0, 10000, false), null);
  assert.equal(minPriceError("", 10000, false), null);
  assert.equal(minPriceError(null, 10000, false), null);
  assert.equal(minPriceError(10000, 10000, false), null);
  assert.match(minPriceError(12000, 10000, false), /melebihi harga rescue/);
  assert.match(minPriceError(-1, 10000, false), /negatif/);
});

test("isMinPriceServerError: hanya code PRODUCT_MIN_PRICE_INVALID -> field min_price, 422 lain error umum", () => {
  const err = (status, code) => Object.assign(new Error("x"), { status, code });
  assert.equal(isMinPriceServerError(err(422, "PRODUCT_MIN_PRICE_INVALID")), true);
  assert.equal(isMinPriceServerError(err(422, "INVALID_MIN_PRICE")), false); // reason runtime, bukan code 422
  assert.equal(isMinPriceServerError(err(422, "PRODUCT_WEIGHT_INVALID")), false);
  assert.equal(isMinPriceServerError(err(422, "PRODUCT_STOCK_NEGATIVE")), false);
  assert.equal(isMinPriceServerError(err(422, undefined)), false);
  assert.equal(isMinPriceServerError(null), false);
});

import { dynamicPricingFields } from "../src/lib/pricing.js";

test("dynamicPricingFields: form tambah selalu kirim flag sesuai toggle", () => {
  assert.deepEqual(dynamicPricingFields({ dynamic_pricing_enabled: true, min_price: "8000", rescue_price: "10000" }, null), { dynamic_pricing_enabled: true, min_price: 8000 });
  assert.deepEqual(dynamicPricingFields({ dynamic_pricing_enabled: false, min_price: "", rescue_price: "10000" }, null), { dynamic_pricing_enabled: false, min_price: 0 });
});

test("dynamicPricingFields: edit produk lama tanpa ubah harga/toggle tidak mengirim flag", () => {
  const original = { dynamic_pricing_enabled: true, min_price: 0, rescue_price: 10000 };
  assert.deepEqual(dynamicPricingFields({ dynamic_pricing_enabled: true, min_price: "", rescue_price: "10000" }, original), {});
});

test("dynamicPricingFields: edit memicu flag saat toggle, min_price, atau rescue_price (toggle aktif) diubah", () => {
  const original = { dynamic_pricing_enabled: true, min_price: 5000, rescue_price: 10000 };
  assert.deepEqual(dynamicPricingFields({ dynamic_pricing_enabled: false, min_price: 5000, rescue_price: 10000 }, original), { dynamic_pricing_enabled: false });
  assert.deepEqual(dynamicPricingFields({ dynamic_pricing_enabled: true, min_price: "6000", rescue_price: 10000 }, original), { min_price: 6000, dynamic_pricing_enabled: true });
  assert.deepEqual(dynamicPricingFields({ dynamic_pricing_enabled: true, min_price: 5000, rescue_price: "9000" }, original), { dynamic_pricing_enabled: true });
  const off = { dynamic_pricing_enabled: false, min_price: 5000, rescue_price: 10000 };
  assert.deepEqual(dynamicPricingFields({ dynamic_pricing_enabled: false, min_price: 5000, rescue_price: "9000" }, off), {}, "toggle mati + rescue diubah: tanpa flag");
});
