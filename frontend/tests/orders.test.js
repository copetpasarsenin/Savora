/**
 * Tests for orders.js
 * Testing API functions, status mapping, and state machine validation
 */

import { test } from 'node:test';
import assert from 'node:assert';
import { 
  normalizeUMKMOrder, 
  canTransition, 
  allowedUmkmTransitions,
  updateOrderStatus,
  validatePickupCode,
} from '../src/lib/orders.js';

// Mock data untuk testing
const mockBackendOrder = {
  id: 123,
  status: 'PAID',
  payment_status: 'PAID',
  weight_per_portion_snapshot: 350,
  quantity: 2,
  total_price: 50000,
  created_at: '2026-07-25T10:30:00Z',
  payment_method: 'XENDIT_SANDBOX',
  product: {
    id: 1,
    name: 'Nasi Goreng',
    rescue_price: 25000
  },
  customer: {
    name: 'John Doe',
    phone: '081234567890'
  }
};

// Test normalizeUMKMOrder
test('normalizeUMKMOrder should include original_id, backend_status, customer, and weight snapshot', () => {
  const normalized = normalizeUMKMOrder(mockBackendOrder);
  
  assert.strictEqual(normalized.original_id, 123, 'Should preserve original numeric ID');
  assert.strictEqual(normalized.backend_status, 'PAID', 'Should preserve backend status');
  assert.strictEqual(normalized.weight_per_portion_snapshot, 350, 'Should preserve weight snapshot');
  assert.strictEqual(normalized.customer, 'John Doe', 'Should read customer field from backend');
  assert.strictEqual(normalized.id, 'SVR-0123', 'Should format display ID');
  assert.strictEqual(normalized.status, 'Diproses', 'Should map status to Indonesian');
});

test('normalizeUMKMOrder should extract payment method correctly', () => {
  const order1 = { ...mockBackendOrder, payment_method: 'OVO' };
  const normalized1 = normalizeUMKMOrder(order1);
  assert.strictEqual(normalized1.payment, 'OVO', 'Should use payment_method field');
  
  const order2 = { ...mockBackendOrder, payment_method: null, payment: { method: 'DANA' } };
  const normalized2 = normalizeUMKMOrder(order2);
  assert.strictEqual(normalized2.payment, 'DANA', 'Should use payment.method field');
  
  const order3 = { ...mockBackendOrder, payment_method: null, payment: null };
  const normalized3 = normalizeUMKMOrder(order3);
  assert.strictEqual(normalized3.payment, 'Belum Tersedia', 'Should fallback to "Belum Tersedia"');
});

test('normalizeUMKMOrder should handle missing product gracefully', () => {
  const orderNoProduct = { ...mockBackendOrder, product: null };
  const normalized = normalizeUMKMOrder(orderNoProduct);
  
  assert.strictEqual(normalized.items[0].name, 'Produk Makanan', 'Should use fallback product name');
  assert.strictEqual(normalized.items[0].price, 0, 'Should use fallback price');
});

// Test State Machine
test('canTransition should allow PAID -> READY_FOR_PICKUP', () => {
  assert.strictEqual(canTransition('PAID', 'READY_FOR_PICKUP'), true);
});

test('canTransition should reject direct READY_FOR_PICKUP -> COMPLETED (must use validatePickupCode)', () => {
  assert.strictEqual(canTransition('READY_FOR_PICKUP', 'COMPLETED'), false);
});

test('canTransition should allow PAID/READY_FOR_PICKUP -> NO_SHOW', () => {
  assert.strictEqual(canTransition('PAID', 'NO_SHOW'), true);
  assert.strictEqual(canTransition('READY_FOR_PICKUP', 'NO_SHOW'), true);
});

test('updateOrderStatus should reject COMPLETED bypass client-side', async () => {
  const res = await updateOrderStatus(123, 'COMPLETED');
  assert.strictEqual(res.ok, false);
});

test('validatePickupCode should reject empty pickup code', async () => {
  const res = await validatePickupCode(123, '   ');
  assert.strictEqual(res.ok, false);
});

test('canTransition should reject PAID -> COMPLETED (illegal transition)', () => {
  assert.strictEqual(canTransition('PAID', 'COMPLETED'), false);
});

test('canTransition should reject CREATED -> PAID (not UMKM responsibility)', () => {
  assert.strictEqual(canTransition('CREATED', 'PAID'), false);
});

test('canTransition should reject PAYMENT_PENDING -> PAID', () => {
  assert.strictEqual(canTransition('PAYMENT_PENDING', 'PAID'), false);
});

test('canTransition should return false for unknown statuses', () => {
  assert.strictEqual(canTransition('UNKNOWN', 'PAID'), false);
  assert.strictEqual(canTransition('PAID', 'UNKNOWN'), false);
});

// Test allowedUmkmTransitions structure
test('allowedUmkmTransitions should only contain UMKM-allowed transitions', () => {
  const allowedStatuses = Object.keys(allowedUmkmTransitions);
  assert.deepStrictEqual(allowedStatuses, ['PAID', 'READY_FOR_PICKUP'], 'Only PAID and READY_FOR_PICKUP should have transitions');
  
  assert.deepStrictEqual(allowedUmkmTransitions.PAID, ['READY_FOR_PICKUP', 'NO_SHOW']);
  assert.deepStrictEqual(allowedUmkmTransitions.READY_FOR_PICKUP, ['NO_SHOW']);
});

// Test status mapping completeness
test('normalizeUMKMOrder should map all backend statuses correctly', () => {
  const statuses = {
    'CREATED': 'Menunggu Pembayaran',
    'PAYMENT_PENDING': 'Menunggu Pembayaran',
    'PAID': 'Diproses',
    'PAYMENT_FAILED': 'Gagal Bayar',
    'READY_FOR_PICKUP': 'Siap Diambil',
    'COMPLETED': 'Selesai',
    'NO_SHOW': 'Tidak Diambil',
    'CANCELLED': 'Dibatalkan',
    'EXPIRED': 'Kedaluwarsa',
    'HELP_REQUESTED': 'Butuh Bantuan',
    'DONATED': 'Didonasikan'
  };
  
  for (const [backendStatus, expectedUIStatus] of Object.entries(statuses)) {
    const order = { ...mockBackendOrder, status: backendStatus };
    const normalized = normalizeUMKMOrder(order);
    assert.strictEqual(
      normalized.status, 
      expectedUIStatus, 
      `Status ${backendStatus} should map to ${expectedUIStatus}`
    );
  }
});

console.log('✅ All orders tests passed!');

import { createOrder, normalizeOrder, orderErrorMessage, ORDER_UNAVAILABLE_CODES } from '../src/lib/orders.js';

test('createOrder sends expected_unit_price when given, omits it otherwise', async (t) => {
  const originalFetch = globalThis.fetch;
  t.after(() => { globalThis.fetch = originalFetch; });
  const bodies = [];
  globalThis.fetch = async (_url, config) => {
    bodies.push(JSON.parse(config.body));
    return { ok: true, status: 201, headers: new Headers({ 'content-type': 'application/json' }), json: async () => ({ order_id: 1 }) };
  };
  const base = { productId: '5', quantity: 2, billingName: 'A', billingEmail: 'a@b.c', billingPhone: '08' };
  await createOrder({ ...base, expectedUnitPrice: 8500 });
  await createOrder(base);
  assert.strictEqual(bodies[0].expected_unit_price, 8500);
  assert.strictEqual(bodies[0].product_id, 5);
  assert.ok(!('expected_unit_price' in bodies[1]));
});

test('orderErrorMessage maps known codes to Indonesian and falls back to err.message', () => {
  assert.match(orderErrorMessage({ code: 'PICKUP_DEADLINE_PASSED', message: 'x' }), /Batas waktu pengambilan/);
  assert.match(orderErrorMessage({ code: 'PAYMENT_INIT_FAILED', message: 'payment_init_failed' }), /tagihan pembayaran/);
  assert.strictEqual(orderErrorMessage({ message: 'Nama pemesan wajib diisi' }), 'Nama pemesan wajib diisi');
  assert.strictEqual(orderErrorMessage({ code: 'UNKNOWN', message: 'boom' }), 'boom');
  assert.ok(ORDER_UNAVAILABLE_CODES.includes('PRODUCT_NOT_FOUND'));
  assert.ok(!ORDER_UNAVAILABLE_CODES.includes('INSUFFICIENT_STOCK'));
});

test('order price uses unit_price (paid) with rescue_price fallback for old orders', () => {
  assert.strictEqual(normalizeOrder({ id: 1, unit_price: 9000, product: { rescue_price: 12000 } }).unitPrice, 9000);
  assert.strictEqual(normalizeOrder({ id: 1, product: { rescue_price: 12000 } }).unitPrice, 12000);
  assert.strictEqual(normalizeUMKMOrder({ ...mockBackendOrder, unit_price: 21000 }).items[0].price, 21000);
  assert.strictEqual(normalizeUMKMOrder(mockBackendOrder).items[0].price, 25000);
});

test("normalizeUMKMOrder: pickupLabel dari pickup_deadline, tanpa fallback ke created_at", () => {
  const paid = normalizeUMKMOrder({ id: 1, created_at: "2026-07-01T01:00:00Z", pickup_deadline: "2026-07-02T08:30:00Z" });
  assert.ok(paid.pickupLabel);
  assert.strictEqual(paid.pickupLabel.date, new Date("2026-07-02T08:30:00Z").toLocaleDateString("id-ID", { day: "numeric", month: "short", year: "numeric" }));
  assert.strictEqual(normalizeUMKMOrder({ id: 2, created_at: "2026-07-01T01:00:00Z" }).pickupLabel, null);
});

test("PICKUP_MIN_MINUTES sama dengan t_buf backend", async () => {
  const { PICKUP_MIN_MINUTES } = await import("../src/lib/constants.js");
  const { readFileSync } = await import("node:fs");
  const go = readFileSync(new URL("../../backend/services/acmfr/config.go", import.meta.url), "utf8");
  assert.strictEqual(PICKUP_MIN_MINUTES, Number(go.match(/TBuf:\s*([\d.]+)/)[1]) * 60);
});

test('normalizeUMKMOrder exposes stored subtotal (UMKM revenue) apart from service_fee and total', () => {
  const n = normalizeUMKMOrder({ ...mockBackendOrder, subtotal: 50000, service_fee: 2500, total_price: 52500, unit_price: null });
  assert.strictEqual(n.subtotal, 50000, 'pendapatan UMKM = subtotal tersimpan, juga untuk order pra-F7');
  assert.strictEqual(n.service_fee, 2500);
  assert.strictEqual(n.total, 52500, 'total = yang dibayar pembeli');
});

test("normalizeOrder: paymentProvider dari payment.provider (dev vs xendit)", () => {
  assert.strictEqual(normalizeOrder({ id: 1, payment: { provider: "dev", payment_url: "x" } }).paymentProvider, "dev");
  assert.strictEqual(normalizeOrder({ id: 1, payment: { provider: "xendit" } }).paymentProvider, "xendit");
  assert.strictEqual(normalizeOrder({ id: 1 }).paymentProvider, "");
});

// Temuan F-07: POST /orders hanya untuk Customer; role lain dibalas 403 FORBIDDEN dengan error berbentuk { code, message }.
test('createOrder: 403 FORBIDDEN menjadi pesan khusus Customer di checkout', async (t) => {
  const originalFetch = globalThis.fetch;
  t.after(() => { globalThis.fetch = originalFetch; });
  globalThis.fetch = async () => new Response(
    JSON.stringify({ success: false, data: null, error: { code: 'FORBIDDEN', message: 'Akses ditolak' } }),
    { status: 403, headers: { 'content-type': 'application/json' } },
  );
  const err = await createOrder({ productId: 1, quantity: 1 }).catch((e) => e);
  assert.strictEqual(err.code, 'FORBIDDEN');
  assert.strictEqual(orderErrorMessage(err), 'Pesanan hanya bisa dibuat dengan akun Customer.');
});
