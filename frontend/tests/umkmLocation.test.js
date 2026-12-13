import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { saveUmkmLocation, umkmLocationComplete } from '../src/lib/umkmLocation.js';

test('saveUmkmLocation mengirim city + latitude + longitude ke PATCH /api/me', async (t) => {
  const originalFetch = globalThis.fetch;
  t.after(() => { globalThis.fetch = originalFetch; });
  const calls = [];
  globalThis.fetch = async (url, config) => {
    calls.push({ url, config });
    return { ok: true, status: 200, headers: new Headers({ 'content-type': 'application/json' }), json: async () => ({ success: true }) };
  };

  await saveUmkmLocation('Bandung', { lat: -6.9, lon: 107.6 });

  assert.equal(calls.length, 1);
  assert.match(calls[0].url, /\/api\/me$/);
  assert.equal(calls[0].config.method, 'PATCH');
  assert.deepEqual(JSON.parse(calls[0].config.body), { city: 'Bandung', latitude: -6.9, longitude: 107.6 });
});

test('umkmLocationComplete = gate acmfrIsActive (kota + lat + lon)', () => {
  assert.ok(umkmLocationComplete({ city: 'Bandung', latitude: -6.9, longitude: 107.6 }));
  assert.ok(umkmLocationComplete({ city: 'Bandung', latitude: 0, longitude: 0 })); // 0 bukan kosong
  assert.ok(!umkmLocationComplete({ city: '', latitude: -6.9, longitude: 107.6 }));
  assert.ok(!umkmLocationComplete({ city: 'Bandung', latitude: null, longitude: 107.6 }));
  assert.ok(!umkmLocationComplete({ city: 'Bandung' }));
  assert.ok(!umkmLocationComplete(null));
});

test('profil & dashboard memakai helper lokasi, banner menaut ke tab lokasi', () => {
  const src = (f) => readFileSync(new URL(`../src/app/${f}`, import.meta.url), 'utf8');
  assert.match(src('profil/page.js'), /saveUmkmLocation\(city, location\)/);
  const dash = src('dashboard/page.js');
  assert.match(dash, /umkmLocationComplete\(p\)/);
  assert.match(dash, /Lengkapi lokasi toko agar produkmu muncul di rekomendasi/);
  assert.match(dash, /href="\/profil\?tab=informasi"/);
});
