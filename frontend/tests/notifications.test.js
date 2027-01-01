// Temuan F-05: notifikasi mengikuti akun yang login, dan kegagalan API tidak diganti notifikasi contoh.
import { test, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fetchNotifications, fetchUnreadCount, markAsRead, markAllAsRead } from '../src/lib/notifications.js';
import { removeToken, setToken, setUser } from '../src/lib/auth.js';

const session = () => import('../src/lib/session.js');
const originalFetch = globalThis.fetch;
let requests;

beforeEach(() => {
  const store = new Map();
  globalThis.localStorage = {
    getItem: (k) => store.get(k) ?? null,
    setItem: (k, v) => store.set(k, String(v)),
    removeItem: (k) => store.delete(k),
  };
  globalThis.window = new EventTarget();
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
    const { pathname, search } = new URL(url);
    requests.push(`${options.method || 'GET'} ${pathname}${search}`);
    return Response.json(body, { status });
  };
}

test('notifikasi diminta untuk ID akun di sesi login, tanpa parameter role', async () => {
  const { getSessionUserId } = await session();
  const userId = getSessionUserId();
  serve([{ id: 3 }]);
  assert.deepEqual(await fetchNotifications(userId), [{ id: 3 }]);
  serve({ count: 4 });
  assert.equal(await fetchUnreadCount(userId), 4);
  await markAsRead(3);
  await markAllAsRead(userId);
  assert.deepEqual(requests, [
    'GET /api/notifications/user/7',
    'GET /api/notifications/unread/7',
    'PUT /api/notifications/3/read',
    'PUT /api/notifications/read-all/7',
  ]);
});

test('ID sesi mengikuti ganti akun, logout, dan perubahan dari tab lain', async () => {
  const { getSessionUserId, subscribeSession } = await session();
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

test('API gagal: error dilempar, bukan notifikasi contoh atau tanda berhasil', async () => {
  serve({ success: false, error: { code: 'FORBIDDEN', message: 'Ditolak' } }, 403);
  for (const call of [() => fetchNotifications(7), () => fetchUnreadCount(7), () => markAsRead(3), () => markAllAsRead(7)]) {
    await assert.rejects(call, /Ditolak/);
  }
});

// Provider berisi JSX sehingga tidak bisa dimuat node --test; yang dijaga di sini sumber ID-nya.
test('NotificationProvider tidak lagi memakai ID pengguna tetap', () => {
  const read = (file) => readFileSync(new URL(`../src/${file}`, import.meta.url), 'utf8');
  assert.match(read('app/layout.js'), /<NotificationProvider>/);
  const provider = read('context/NotificationContext.js');
  assert.match(provider, /useSyncExternalStore\(subscribeSession, getSessionUserId/);
  assert.doesNotMatch(provider, /userId = 1/);
});
