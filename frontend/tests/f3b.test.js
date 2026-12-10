import { describe, it } from 'node:test';
import assert from 'node:assert';
import { readFileSync } from 'node:fs';
import { validatePickupDeadline, pickupAfterExpiryChange } from '../src/lib/dateValidation.js';
import { isInIndonesia, SUPPORTED_CITIES, PRODUCT_TAGS } from '../src/lib/constants.js';

describe('validatePickupDeadline', () => {
  const now = new Date('2026-12-10T10:00:00Z').getTime();
  const exp = '2026-12-10T18:00:00Z';
  it('wajib diisi', () => assert.ok(validatePickupDeadline('', exp, now)));
  it('harus > sekarang', () => assert.match(validatePickupDeadline('2026-12-10T10:00:00Z', exp, now), /sekarang/));
  it('tidak boleh lewat kedaluwarsa', () => assert.match(validatePickupDeadline('2026-12-10T18:01:00Z', exp, now), /kedaluwarsa/));
  it('sama dengan kedaluwarsa boleh', () => assert.strictEqual(validatePickupDeadline(exp, exp, now), null));
});

describe('pickupAfterExpiryChange', () => {
  it('default ikut kedaluwarsa', () => assert.strictEqual(pickupAfterExpiryChange('2026-12-10T18:00', '2026-12-10T18:00', '2026-12-10T20:00'), '2026-12-10T20:00'));
  it('kosong ikut kedaluwarsa', () => assert.strictEqual(pickupAfterExpiryChange('', '', '2026-12-10T20:00'), '2026-12-10T20:00'));
  it('nilai custom dipertahankan', () => assert.strictEqual(pickupAfterExpiryChange('2026-12-10T15:00', '2026-12-10T18:00', '2026-12-10T20:00'), '2026-12-10T15:00'));
  it('dipotong bila melewati kedaluwarsa baru', () => assert.strictEqual(pickupAfterExpiryChange('2026-12-10T15:00', '2026-12-10T18:00', '2026-12-10T14:00'), '2026-12-10T14:00'));
});

describe('constants', () => {
  it('bbox Indonesia', () => {
    assert.ok(isInIndonesia(-6.9175, 107.6191));
    assert.ok(!isInIndonesia(107.6191, -6.9175)); // lat/lon tertukar
    assert.ok(!isInIndonesia(NaN, 107));
  });
  // Baca literal slice Go langsung supaya konstanta frontend tidak bisa melenceng.
  const goSlice = (file, name) => {
    const src = readFileSync(new URL(`../../backend/models/${file}`, import.meta.url), 'utf8');
    const body = src.match(new RegExp(`${name}\\s*=\\s*\\[\\]string\\{([^}]*)\\}`))[1];
    return [...body.matchAll(/"([^"]*)"/g)].map((m) => m[1]);
  };
  it('sinkron dengan backend', () => {
    assert.deepStrictEqual(SUPPORTED_CITIES, goSlice('city.go', 'SupportedCities'));
    assert.deepStrictEqual(PRODUCT_TAGS, goSlice('tags.go', 'AllowedProductTags'));
  });
});
