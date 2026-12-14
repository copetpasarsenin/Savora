import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  FOOD_INTEREST_CLUSTERS,
  FOOD_INTEREST_TAGS,
  ONBOARDING_PATH,
  pathAfterLogin,
  saveFoodPreferences,
  toggleInterest,
} from '../src/lib/preferences.js';

function mockFetch(t, handler) {
  const originalFetch = globalThis.fetch;
  t.after(() => { globalThis.fetch = originalFetch; });
  const calls = [];
  globalThis.fetch = async (url, config) => {
    calls.push({ url, config });
    const { status = 200, body } = handler(url, config);
    return {
      ok: status < 400,
      status,
      headers: new Headers({ 'content-type': 'application/json' }),
      json: async () => body,
    };
  };
  return calls;
}

test('opsi minat = 11 atribut x_i backend (5 klaster + 6 tag), urutan tetap', () => {
  assert.deepEqual(FOOD_INTEREST_CLUSTERS.map((c) => c.value), [
    'Main Course / Staples', 'Healthy Food & Salad', 'Beverage', 'Bakery & Pastry', 'Dessert & Snack',
  ]);
  assert.deepEqual(FOOD_INTEREST_TAGS.map((t) => t.value), ['Halal', 'Vegetarian', 'Gluten Free', 'Pedas', 'Vegan', 'Organik']);
});

test('saveFoodPreferences mengirim PUT /api/me/preferences; [] = lewati', async (t) => {
  const calls = mockFetch(t, (_, config) => ({
    body: { success: true, data: { food_interests: JSON.parse(config.body).food_interests, answered: true } },
  }));

  const saved = await saveFoodPreferences(['Bakery & Pastry', 'Pedas']);
  assert.deepEqual(saved, { food_interests: ['Bakery & Pastry', 'Pedas'], answered: true });
  await saveFoodPreferences([]);

  assert.equal(calls.length, 2);
  assert.match(calls[0].url, /\/api\/me\/preferences$/);
  assert.equal(calls[0].config.method, 'PUT');
  assert.deepEqual(JSON.parse(calls[1].config.body), { food_interests: [] });
});

test('pathAfterLogin: customer belum menjawab -> onboarding; sudah menjawab/role lain/error -> tujuan biasa', async (t) => {
  let answered = false;
  let fail = false;
  const calls = mockFetch(t, () => (fail
    ? { status: 500, body: { success: false, error: { code: 'INTERNAL_ERROR', message: 'x' } } }
    : { body: { success: true, data: { food_interests: answered ? [] : null, answered } } }));

  assert.equal(await pathAfterLogin('CUSTOMER', '/'), ONBOARDING_PATH);
  answered = true;
  assert.equal(await pathAfterLogin('customer', '/'), '/');
  fail = true;
  assert.equal(await pathAfterLogin('CUSTOMER', '/'), '/');

  const before = calls.length;
  assert.equal(await pathAfterLogin('UMKM', '/dashboard'), '/dashboard');
  assert.equal(calls.length, before, 'role selain customer tidak memanggil endpoint');
});

test('toggleInterest menambah/menghapus tanpa mutasi', () => {
  const a = ['Halal'];
  assert.deepEqual(toggleInterest(a, 'Vegan'), ['Halal', 'Vegan']);
  assert.deepEqual(toggleInterest(a, 'Halal'), []);
  assert.deepEqual(a, ['Halal']);
});
