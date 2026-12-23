/**
 * Unit tests for product date validation and API functions
 * Using Node.js native test runner
 */

import { describe, it, beforeEach, mock } from 'node:test';
import assert from 'node:assert';
import { validateProductDates, isoToDatetimeLocal, datetimeLocalToISO, detectExpiryExtension } from '../src/lib/dateValidation.js';
import { normalizeProduct, createProduct, updateProduct } from '../src/lib/products.js';

describe('Date Validation Helpers', () => {
  describe('validateProductDates', () => {
    it('should reject empty expires_at', () => {
      const result = validateProductDates(null, null);
      assert.strictEqual(result.valid, false);
      assert.ok(result.errors.some(e => e.includes('kedaluwarsa wajib diisi')));
    });

    it('should reject expires_at in the past', () => {
      const yesterday = new Date(Date.now() - 24 * 60 * 60 * 1000).toISOString();
      const result = validateProductDates(null, yesterday);
      assert.strictEqual(result.valid, false);
      assert.ok(result.errors.some(e => e.includes('harus di masa depan')));
    });

    it('should reject expires_at before production_time', () => {
      const tomorrow = new Date(Date.now() + 24 * 60 * 60 * 1000).toISOString();
      const dayAfter = new Date(Date.now() + 48 * 60 * 60 * 1000).toISOString();
      
      const result = validateProductDates(dayAfter, tomorrow);
      assert.strictEqual(result.valid, false);
      assert.ok(result.errors.some(e => e.includes('setelah waktu produksi')));
    });

    it('should accept valid future expires_at', () => {
      const tomorrow = new Date(Date.now() + 24 * 60 * 60 * 1000).toISOString();
      const result = validateProductDates(null, tomorrow);
      assert.strictEqual(result.valid, true);
      assert.strictEqual(result.errors.length, 0);
    });

    it('should accept expires_at after production_time', () => {
      const tomorrow = new Date(Date.now() + 24 * 60 * 60 * 1000).toISOString();
      const dayAfter = new Date(Date.now() + 48 * 60 * 60 * 1000).toISOString();
      
      const result = validateProductDates(tomorrow, dayAfter);
      assert.strictEqual(result.valid, true);
      assert.strictEqual(result.errors.length, 0);
    });
  });

  describe('isoToDatetimeLocal', () => {
    it('should convert ISO string to datetime-local format', () => {
      const iso = '2026-07-26T10:30:00.000Z';
      const result = isoToDatetimeLocal(iso);
      assert.match(result, /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$/);
    });

    it('should return empty string for null input', () => {
      assert.strictEqual(isoToDatetimeLocal(null), '');
      assert.strictEqual(isoToDatetimeLocal(''), '');
    });

    it('should return empty string for invalid ISO string', () => {
      assert.strictEqual(isoToDatetimeLocal('invalid-date'), '');
    });
  });

  describe('datetimeLocalToISO', () => {
    it('should convert datetime-local to ISO string', () => {
      const datetimeLocal = '2026-07-26T10:30';
      const result = datetimeLocalToISO(datetimeLocal);
      assert.match(result, /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}\.\d{3}Z$/);
    });

    it('should return null for empty input', () => {
      assert.strictEqual(datetimeLocalToISO(null), null);
      assert.strictEqual(datetimeLocalToISO(''), null);
    });
  });

  describe('detectExpiryExtension', () => {
    it('should detect when expires_at is extended', () => {
      const original = new Date(Date.now() + 24 * 60 * 60 * 1000).toISOString();
      const extended = new Date(Date.now() + 48 * 60 * 60 * 1000).toISOString();
      
      const result = detectExpiryExtension(original, extended);
      assert.strictEqual(result.extended, true);
    });

    it('should not detect extension when expires_at is shortened', () => {
      const original = new Date(Date.now() + 48 * 60 * 60 * 1000).toISOString();
      const shortened = new Date(Date.now() + 24 * 60 * 60 * 1000).toISOString();
      
      const result = detectExpiryExtension(original, shortened);
      assert.strictEqual(result.extended, false);
    });

    it('should handle null values', () => {
      const result = detectExpiryExtension(null, null);
      assert.strictEqual(result.extended, false);
    });
  });

  describe('normalizeProduct weight_per_portion', () => {
    it('should preserve numeric weight_per_portion from backend payload', () => {
      const normalized = normalizeProduct({ id: 7, name: 'Nasi Box', weight_per_portion: 350, stock: 5 });
      assert.strictEqual(normalized.weight_per_portion, 350);
    });

    it('should default missing weight_per_portion to 0 (fail-closed)', () => {
      const normalized = normalizeProduct({ id: 8, name: 'Roti' });
      assert.strictEqual(normalized.weight_per_portion, 0);
    });
  });
});

describe('normalizeProduct dynamic pricing fields', () => {
  it('keeps min_price and dynamic_pricing_enabled, default enabled when missing', () => {
    const on = normalizeProduct({ id: 1, min_price: 8000, dynamic_pricing_enabled: true });
    assert.strictEqual(on.min_price, 8000);
    assert.strictEqual(on.dynamic_pricing_enabled, true);
    const off = normalizeProduct({ id: 2, dynamic_pricing_enabled: false });
    assert.strictEqual(off.dynamic_pricing_enabled, false);
    assert.strictEqual(off.min_price, 0);
    assert.strictEqual(normalizeProduct({ id: 3 }).dynamic_pricing_enabled, true);
  });
});

describe('allergens', () => {
  it('normalizeProduct keeps allergens, defaults to [] for old products', () => {
    assert.deepStrictEqual(normalizeProduct({ id: 1, allergens: ['Telur', 'Susu'] }).allergens, ['Telur', 'Susu']);
    assert.deepStrictEqual(normalizeProduct({ id: 2 }).allergens, []);
    assert.deepStrictEqual(normalizeProduct({ id: 3, allergens: null }).allergens, []);
  });

  it('createProduct (POST) and updateProduct (PUT) send allergens in the JSON body', async (t) => {
    const originalFetch = globalThis.fetch;
    t.after(() => { globalThis.fetch = originalFetch; });
    const calls = [];
    globalThis.fetch = async (url, init) => {
      calls.push({ url: String(url), method: init.method, body: JSON.parse(init.body) });
      return { ok: true, status: 200, headers: new Headers({ 'content-type': 'application/json' }), json: async () => ({ id: 9, ...JSON.parse(init.body) }) };
    };

    const created = await createProduct({ name: 'Roti', weight_per_portion: 100, allergens: ['Telur', 'Kacang'] });
    const updated = await updateProduct(9, { weight_per_portion: 100, allergens: [] });

    assert.deepStrictEqual(calls.map((c) => [c.method, c.url.replace(/^.*\/api/, '/api')]), [['POST', '/api/products'], ['PUT', '/api/products/9']]);
    assert.deepStrictEqual(calls[0].body.allergens, ['Telur', 'Kacang']);
    assert.deepStrictEqual(calls[1].body.allergens, []);
    assert.deepStrictEqual(created.allergens, ['Telur', 'Kacang']);
    assert.deepStrictEqual(updated.allergens, []);
  });
});
