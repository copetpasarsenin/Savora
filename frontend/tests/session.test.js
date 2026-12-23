import { test, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { refreshSession, refreshSessionIfStale, umkmApplicationView } from '../src/lib/session.js';
import { USER_CHANGED_EVENT, getToken, getUser, getRedirectAfterLogin } from '../src/lib/auth.js';

const originalFetch = globalThis.fetch;
let calls, userChanged, seq = 0, startToken;

// Token unik per tes karena session.js mengingat token terakhir yang disegarkan.
beforeEach(() => {
  const store = new Map();
  globalThis.localStorage = {
    getItem: (k) => (store.has(k) ? store.get(k) : null),
    setItem: (k, v) => store.set(k, String(v)),
    removeItem: (k) => store.delete(k),
  };
  globalThis.window = new EventTarget();
  window.localStorage = localStorage;
  window.location = { pathname: '/', href: '/' };
  calls = 0;
  userChanged = 0;
  window.addEventListener(USER_CHANGED_EVENT, () => { userChanged += 1; });
  startToken = `lama-${++seq}`;
  localStorage.setItem('saveplate_token', startToken);
  localStorage.setItem('saveplate_user', JSON.stringify({ id: 7, role: 'CUSTOMER', status: 'ACTIVE' }));
});
afterEach(() => {
  globalThis.fetch = originalFetch;
  delete globalThis.window;
  delete globalThis.localStorage;
});

function serve(data, { status = 200, before } = {}) {
  globalThis.fetch = async () => {
    calls += 1;
    before?.();
    return {
      ok: status < 400, status,
      headers: new Headers({ 'content-type': 'application/json' }),
      json: async () => (status < 400 ? { success: true, data } : { error: { code: 'UNAUTHORIZED', message: 'Token tidak valid' } }),
    };
  };
}
const approved = (token) => ({
  user: { id: 7, role: 'UMKM', status: 'ACTIVE' },
  umkm_profile: { verification_status: 'APPROVED' }, verification_status: 'APPROVED', token,
});

test('role berubah: token dan user diganti, tujuan menjadi /dashboard', async () => {
  serve(approved('baru-a'));
  await refreshSession();
  assert.equal(getToken(), 'baru-a');
  assert.equal(getUser().role, 'UMKM');
  assert.equal(getRedirectAfterLogin(getUser().role, getUser().verification_status), '/dashboard');
  assert.equal(userChanged, 1);
});

test('data sama: tidak menulis ulang dan tidak memicu event', async () => {
  serve({ user: { id: 7, role: 'CUSTOMER', status: 'ACTIVE' }, umkm_profile: null });
  await refreshSession();
  assert.equal(getToken(), startToken);
  assert.equal(userChanged, 0);
});

test('panggilan bersamaan berbagi satu request', async () => {
  serve(approved('baru-b'));
  await Promise.all([refreshSession(), refreshSession(), refreshSessionIfStale()]);
  assert.equal(calls, 1);
});

test('navbar: listener event yang menyegarkan lagi tidak membuat request berulang', async () => {
  serve(approved('baru-c'));
  window.addEventListener(USER_CHANGED_EVENT, () => { refreshSessionIfStale(1000); });
  await refreshSessionIfStale(1000);
  await refreshSessionIfStale(30_000);
  assert.equal(calls, 1);
  await refreshSessionIfStale(1000 + 60_000);
  assert.equal(calls, 2);
});

test('akun SUSPENDED: sesi yang tersimpan tidak diubah', async () => {
  serve({ ...approved(undefined), user: { id: 7, role: 'UMKM', status: 'SUSPENDED' } });
  await refreshSession();
  assert.equal(getToken(), startToken);
  assert.equal(getUser().role, 'CUSTOMER');
  assert.equal(userChanged, 0);
});

test('logout selama request: sesi tidak hidup lagi', async () => {
  serve(approved('baru-d'), { before: () => { localStorage.removeItem('saveplate_token'); localStorage.removeItem('saveplate_user'); } });
  await refreshSession();
  assert.equal(getToken(), null);
  assert.equal(getUser(), null);
});

test('token kedaluwarsa di halaman publik: menjadi tamu tanpa pindah ke /login', async () => {
  serve(null, { status: 401 });
  assert.equal(await refreshSessionIfStale(), null);
  assert.equal(getToken(), null);
  assert.equal(window.location.href, '/');
});

test('belum login: tidak ada request', async () => {
  localStorage.removeItem('saveplate_token');
  serve(approved('x'));
  assert.equal(await refreshSession(), null);
  assert.equal(calls, 0);
});

test('umkmApplicationView: formulir hanya untuk yang belum mendaftar', () => {
  const view = (role, verification, status = 'ACTIVE') =>
    umkmApplicationView({ user: { role, status }, umkm_profile: verification && { verification_status: verification } });
  assert.equal(view('CUSTOMER', null), 'form');
  assert.equal(view('CUSTOMER', 'PENDING'), 'pending');
  assert.equal(view('CUSTOMER', 'REJECTED'), 'rejected');
  assert.equal(view('UMKM', 'APPROVED'), 'approved');
  assert.equal(view('UMKM', null), 'approved');
  assert.equal(view('UMKM', 'APPROVED', 'SUSPENDED'), 'suspended');
});
