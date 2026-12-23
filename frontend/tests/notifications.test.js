import { test, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { fetchNotifications, fetchUnreadCount, markAsRead, markAllAsRead } from '../src/lib/notifications.js';
import { getSessionUserId, subscribeSession } from '../src/lib/session.js';
import { getToken, removeToken, setToken, setUser } from '../src/lib/auth.js';

const originalFetch = globalThis.fetch;
let requests;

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
  requests = [];
  setToken('token-uji');
  setUser({ id: 7, role: 'UMKM' });
});
afterEach(() => {
  globalThis.fetch = originalFetch;
  delete globalThis.window;
  delete globalThis.localStorage;
});

function serve(body, status = 200) {
  globalThis.fetch = async (url, options) => {
    requests.push(`${options.method} ${new URL(url).pathname}${new URL(url).search}`);
    return {
      ok: status < 400, status,
      headers: new Headers({ 'content-type': 'application/json' }),
      json: async () => body,
    };
  };
}
const actions = () => [fetchNotifications(7), fetchUnreadCount(7), markAsRead(3), markAllAsRead(7)];

test('meminta notifikasi akun sendiri tanpa menyaring role', async () => {
  serve([{ id: 3 }]);
  assert.deepEqual(await fetchNotifications(7), [{ id: 3 }]);
  serve({ count: 4 });
  assert.equal(await fetchUnreadCount(7), 4);
  await markAsRead(3);
  await markAllAsRead(7);
  assert.deepEqual(requests, [
    'GET /api/notifications/user/7', 'GET /api/notifications/unread/7',
    'PUT /api/notifications/3/read', 'PUT /api/notifications/read-all/7',
  ]);
});

test('API gagal: error dilempar, tidak ada notifikasi contoh', async () => {
  serve({ success: false, error: { code: 'INTERNAL_ERROR', message: 'Gagal memuat notifikasi' } }, 500);
  for (const p of actions()) await assert.rejects(p, /Gagal memuat notifikasi/);
  globalThis.fetch = async () => { throw new TypeError('Failed to fetch'); };
  await assert.rejects(fetchNotifications(7), /Tidak dapat terhubung/);
});

test('token kedaluwarsa: sesi berakhir tanpa pindah ke /login', async () => {
  serve({ success: false, error: { code: 'UNAUTHORIZED', message: 'Token kadaluarsa' } }, 401);
  await Promise.allSettled(actions());
  assert.equal(window.location.href, '/');
  assert.equal(getToken(), null);
  assert.equal(getSessionUserId(), null);
});

test('id akun mengikuti sesi: ganti akun, logout, tab lain', () => {
  const seen = [];
  const stop = subscribeSession(() => seen.push(getSessionUserId()));
  setUser({ id: 9, role: 'CUSTOMER' });
  removeToken();
  const storage = (key) => window.dispatchEvent(Object.assign(new Event('storage'), { key }));
  localStorage.setItem('saveplate_token', 'tab-lain');
  localStorage.setItem('saveplate_user', JSON.stringify({ id: 11 }));
  storage('saveplate_cart');
  storage('saveplate_user');
  stop();
  removeToken();
  assert.deepEqual(seen, [9, null, 11]);
});

test('token tanpa data user dianggap tamu', () => {
  localStorage.removeItem('saveplate_user');
  assert.equal(getSessionUserId(), null);
});
