import { test } from 'node:test';
import assert from 'node:assert';
import { apiPost } from '../src/lib/api.js';

function mockJsonError(status, body) {
  return async () => ({
    ok: false,
    status,
    headers: new Headers({ 'content-type': 'application/json' }),
    json: async () => body,
  });
}

test('apiPost extracts message from structured error object instead of [object Object]', async (t) => {
  const originalFetch = globalThis.fetch;
  t.after(() => { globalThis.fetch = originalFetch; });

  globalThis.fetch = mockJsonError(401, {
    success: false,
    data: null,
    error: { code: 'UNAUTHORIZED', message: 'Kata sandi/email salah' },
  });

  await assert.rejects(
    () => apiPost('/auth/login', { email: 'a@b.com', password: 'wrong' }),
    { message: 'Kata sandi/email salah' }
  );
});

test('apiPost keeps string error and HTTP status fallback working', async (t) => {
  const originalFetch = globalThis.fetch;
  t.after(() => { globalThis.fetch = originalFetch; });

  globalThis.fetch = mockJsonError(400, { error: 'Permintaan tidak valid' });
  await assert.rejects(() => apiPost('/test', {}), { message: 'Permintaan tidak valid' });

  globalThis.fetch = mockJsonError(500, {});
  await assert.rejects(() => apiPost('/test', {}), { message: 'HTTP 500' });
});

test('apiFetch error carries status, code and body data without changing message', async (t) => {
  const originalFetch = globalThis.fetch;
  t.after(() => { globalThis.fetch = originalFetch; });

  globalThis.fetch = mockJsonError(409, {
    error: 'harga berubah: Rp9000, sebelumnya Rp8000',
    code: 'PRICE_CHANGED',
    unit_price: 9000,
    expected_unit_price: 8000,
  });
  await assert.rejects(() => apiPost('/orders', {}), (err) => {
    assert.equal(err.message, 'harga berubah: Rp9000, sebelumnya Rp8000');
    assert.equal(err.status, 409);
    assert.equal(err.code, 'PRICE_CHANGED');
    assert.equal(err.data.unit_price, 9000);
    return true;
  });

  globalThis.fetch = mockJsonError(422, { error: 'Harga minimum tidak sah' });
  await assert.rejects(() => apiPost('/products', {}), (err) => {
    assert.equal(err.status, 422);
    assert.equal(err.code, undefined);
    assert.deepEqual(err.data, { error: 'Harga minimum tidak sah' });
    return true;
  });
});
