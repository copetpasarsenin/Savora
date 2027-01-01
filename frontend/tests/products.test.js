/**
 * Unit tests for product date validation and API functions
 * Using Node.js native test runner
 */

import { describe, it, beforeEach, mock } from 'node:test';
import assert from 'node:assert';
import { readFileSync } from 'node:fs';
import * as dateValidation from '../src/lib/dateValidation.js';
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

    it('should reject empty production_time', () => {
      const tomorrow = new Date(Date.now() + 24 * 60 * 60 * 1000).toISOString();
      for (const empty of [null, '']) {
        assert.deepStrictEqual(validateProductDates(empty, tomorrow), { valid: false, errors: ['Waktu produksi wajib diisi'] });
      }
    });

    it('should reject production_time in the future', () => {
      const tomorrow = new Date(Date.now() + 24 * 60 * 60 * 1000).toISOString();
      const dayAfter = new Date(Date.now() + 48 * 60 * 60 * 1000).toISOString();
      
      assert.deepStrictEqual(validateProductDates(tomorrow, dayAfter), { valid: false, errors: ['Waktu produksi tidak boleh di masa depan'] });
    });

    it('should accept past or current production_time with future expires_at (toleransi 5 menit, sama dengan server)', () => {
      const tomorrow = new Date(Date.now() + 24 * 60 * 60 * 1000).toISOString();
      for (const minutes of [-60, 0, 4]) {
        const produced = new Date(Date.now() + minutes * 60 * 1000).toISOString();
        assert.deepStrictEqual(validateProductDates(produced, tomorrow), { valid: true, errors: [] });
      }
      const sixMinutes = new Date(Date.now() + 6 * 60 * 1000).toISOString();
      assert.strictEqual(validateProductDates(sixMinutes, tomorrow).valid, false);
    });
  });

  describe('productionTimeToISO', () => {
    const now = new Date(2026, 6, 26, 10, 30).getTime();
    it('memakai hari ini, atau kemarin bila jamnya belum lewat', () => {
      assert.strictEqual(dateValidation.productionTimeToISO('08:15', now), new Date(2026, 6, 26, 8, 15).toISOString());
      assert.strictEqual(dateValidation.productionTimeToISO('23:45', now), new Date(2026, 6, 25, 23, 45).toISOString());
    });
    it('kosong tetap kosong', () => {
      assert.strictEqual(dateValidation.productionTimeToISO('', now), null);
    });
  });

  // Halaman tidak dirender di sini; alurnya diperiksa di browser.
  describe('form produk memakai validasi waktu', () => {
    const page = (path) => readFileSync(new URL(`../src/app/produk/${path}`, import.meta.url), 'utf8');
    it('form tambah memeriksa waktu sebelum langkah 2 dan saat publish', () => {
      assert.strictEqual(page('tambah/page.js').match(/validateProductDates\(/g)?.length, 2);
    });
    it('form edit membuka waktu produksi untuk produk lama yang belum memilikinya', () => {
      assert.match(page('page.js'), /setIsProductionTimeEditable\(!p\.production_time\)/);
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
