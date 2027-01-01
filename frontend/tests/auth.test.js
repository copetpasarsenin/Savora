// Temuan F-06 dan F-08 di frontend: panjang password, pesan batas login, dan logout yang mencabut token.
import { test, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import * as auth from '../src/lib/auth.js';
import { apiPost } from '../src/lib/api.js';

const read = (file) => readFileSync(new URL(`../${file}`, import.meta.url), 'utf8');
const originalFetch = globalThis.fetch;
const originalTimeout = AbortSignal.timeout;
let requests;

beforeEach(() => {
  const store = new Map();
  globalThis.localStorage = {
    getItem: (k) => store.get(k) ?? null,
    setItem: (k, v) => store.set(k, String(v)),
    removeItem: (k) => store.delete(k),
  };
  globalThis.window = new EventTarget();
  window.location = { pathname: '/akun', href: '/akun' };
  requests = [];
  auth.setToken('token-uji');
  auth.setUser({ id: 7, role: 'CUSTOMER' });
});
afterEach(() => {
  globalThis.fetch = originalFetch;
  AbortSignal.timeout = originalTimeout;
  delete globalThis.window;
  delete globalThis.localStorage;
});

// Token harus masih ada saat endpoint dipanggil, lalu hilang setelahnya.
function serve(reply) {
  globalThis.fetch = async (url, options = {}) => {
    requests.push({
      call: `${options.method} ${new URL(url).pathname}`,
      authorization: options.headers?.Authorization,
      tokenStored: auth.getToken(),
    });
    return reply(options);
  };
}

function assertLoggedOut(href) {
  assert.equal(auth.getToken(), null);
  assert.equal(auth.getUser(), null);
  assert.equal(window.location.href, href);
}

test('F-08: logout memanggil endpoint dengan token, lalu menghapus token dan pindah halaman', async () => {
  serve(() => Response.json({ success: true }));
  await auth.logout();
  assert.deepEqual(requests, [{ call: 'POST /api/auth/logout', authorization: 'Bearer token-uji', tokenStored: 'token-uji' }]);
  assertLoggedOut('/');
});

test('F-08: logout tetap jalan saat server mati atau membalas error', async () => {
  for (const reply of [() => { throw new TypeError('Failed to fetch'); }, () => Response.json({}, { status: 500 }), () => Response.json({}, { status: 401 })]) {
    auth.setToken('token-uji');
    serve(reply);
    await auth.logout();
    assertLoggedOut('/');
  }
  assert.equal(requests.length, 3);
});

test('F-08: logout berhenti menunggu server setelah 3 detik', async () => {
  let limit;
  AbortSignal.timeout = (ms) => {
    limit = ms;
    return originalTimeout.call(AbortSignal, 10);
  };
  const keepAlive = setTimeout(() => {}, 1000); // timer AbortSignal tidak menahan proses Node
  serve(({ signal }) => new Promise((_, reject) => signal.addEventListener('abort', () => reject(signal.reason))));
  await auth.logout();
  clearTimeout(keepAlive);
  assert.equal(limit, 3000);
  assertLoggedOut('/');
});

test('F-08: removeToken dan logout tanpa token tidak memanggil endpoint', async () => {
  serve(() => Response.json({}));
  auth.removeToken();
  await auth.logout();
  assert.equal(requests.length, 0);
});

test('F-08: 401 ACCOUNT_SUSPENDED mengakhiri sesi tanpa memanggil logout', async () => {
  serve(() => Response.json({ error: { code: 'ACCOUNT_SUSPENDED', message: 'Akun Anda telah disuspend' } }, { status: 401 }));
  await assert.rejects(apiPost('/orders', {}), { code: 'ACCOUNT_SUSPENDED' });
  assert.deepEqual(requests.map((r) => r.call), ['POST /api/orders']);
  assertLoggedOut('/login');
});

test('F-08: sidebar Admin memakai logout(), bukan menghapus token sendiri', () => {
  const src = read('src/components/organisms/AdminSidebar.js');
  assert.match(src, /logout\('\/login'\)/);
  assert.doesNotMatch(src, /removeItem\(/);
});

test('F-06: password registrasi minimal 8 karakter, sama dengan backend', () => {
  for (const password of ['', 'abcdef7', 'é'.repeat(7), '😀'.repeat(7)]) {
    assert.equal(auth.validateNewPassword(password), 'Password minimal 8 karakter', password);
  }
  for (const password of ['abcdefg8', '😀'.repeat(8)]) assert.equal(auth.validateNewPassword(password), null, password);
  const backend = readFileSync(new URL('../../backend/handlers/auth.go', import.meta.url), 'utf8');
  assert.equal(auth.PASSWORD_MIN_LENGTH, Number(backend.match(/minPasswordChars = (\d+)/)[1]));
});

// Halaman berisi JSX sehingga tidak bisa dimuat node --test; yang dijaga pemakaian validasinya sebelum mengirim.
test('F-06: form register memeriksa password sebelum memanggil API', () => {
  const src = read('src/app/(auth)/register/page.js');
  assert.match(src, /validateNewPassword\(formData\.password\)[\s\S]*setError\(passwordError\)[\s\S]*return;[\s\S]*apiPost\('\/auth\/register'/);
  assert.doesNotMatch(src, /6 karakter/);
});

test('F-06: halaman login menampilkan pesan server saat 429', async () => {
  const message = 'Terlalu banyak percobaan login. Coba lagi dalam 15 menit';
  serve(() => Response.json({ success: false, error: { code: 'TOO_MANY_ATTEMPTS', message } }, { status: 429 }));
  await assert.rejects(apiPost('/auth/login', {}), { message, status: 429, code: 'TOO_MANY_ATTEMPTS' });
  assert.match(read('src/app/(auth)/login/page.js'), /catch \(err\) \{\s*setError\(err\.message/);
});
