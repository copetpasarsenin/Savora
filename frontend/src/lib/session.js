// Menyegarkan sesi login (token + user di localStorage) dari GET /api/me.
// Role ikut tersimpan di token, jadi perubahan role di database (mis. pendaftaran UMKM disetujui)
// baru terasa di browser sesudah token diganti. Backend mengirim token baru hanya saat role berubah.

import { USER_CHANGED_EVENT, getToken, getUser, setToken, setUser } from './auth.js';
import { apiFetch } from './api.js';

const AUTO_REFRESH_MS = 60_000;

let inFlight = null; // { token, promise }
let lastAuto = { token: null, at: 0 };

async function fetchAndStore(token) {
  // Navbar tampil di halaman publik: token kedaluwarsa cukup menjadi tamu, tidak dilempar ke /login.
  const res = await apiFetch('/me', { method: 'GET', redirectOn401: false });
  const data = res?.data;
  if (!data?.user) throw new Error('Gagal memuat data akun');

  // Logout atau ganti akun selama request berjalan: jangan timpa sesi yang baru.
  if (getToken() !== token) return data;
  // Akun SUSPENDED tidak mendapat token baru. Role yang tersimpan dibiarkan cocok dengan tokennya.
  if (data.user.status === 'SUSPENDED') return data;

  const current = getUser();
  const next = { ...current, ...data.user, verification_status: data.verification_status };
  if (data.token) {
    setToken(data.token);
    // Dicatat sebelum event di bawah, supaya token baru tidak dianggap belum pernah disegarkan.
    if (lastAuto.token === token) lastAuto.token = data.token;
  }
  // Hanya tulis kalau berubah, karena setUser memicu USER_CHANGED_EVENT.
  if (JSON.stringify(next) !== JSON.stringify(current)) setUser(next);
  return data;
}

/**
 * Segarkan sesi sekarang juga. Panggilan bersamaan untuk token yang sama berbagi satu request.
 * @returns {Promise<object|null>} data /me, atau null kalau belum login
 */
export function refreshSession() {
  const token = getToken();
  if (!token) return Promise.resolve(null);
  if (inFlight?.token === token) return inFlight.promise;

  const request = { token };
  request.promise = fetchAndStore(token).finally(() => {
    if (inFlight === request) inFlight = null;
  });
  inFlight = request;
  return request.promise;
}

/**
 * Versi untuk komponen yang sering dipasang ulang (navbar): paling sering sekali per menit per token,
 * dan kegagalan tidak dilempar.
 * @returns {Promise<object|null>}
 */
export async function refreshSessionIfStale(now = Date.now()) {
  const token = getToken();
  if (!token || (lastAuto.token === token && now - lastAuto.at < AUTO_REFRESH_MS)) return null;
  lastAuto = { token, at: now };
  try {
    return await refreshSession();
  } catch (err) {
    console.warn('Sesi belum bisa disegarkan:', err.message);
    return null;
  }
}

/**
 * Tampilan /gabung-umkm dari data /me.
 * @returns {'form'|'pending'|'rejected'|'approved'|'suspended'}
 */
export function umkmApplicationView(data) {
  const status = data?.umkm_profile?.verification_status;
  if (status === 'PENDING') return 'pending';
  if (status === 'REJECTED') return 'rejected';
  if (status === 'APPROVED' || data?.user?.role === 'UMKM') {
    return data.user?.status === 'SUSPENDED' ? 'suspended' : 'approved';
  }
  return 'form';
}

/**
 * Id akun yang sedang login, atau null untuk tamu.
 * @returns {number|null}
 */
export function getSessionUserId() {
  return getToken() ? getUser()?.id ?? null : null;
}

/**
 * Panggil callback setiap sesi berubah: login, logout, atau 401 di tab ini, dan perubahan dari tab lain.
 * @param {() => void} callback
 * @returns {() => void} berhenti mengikuti
 */
export function subscribeSession(callback) {
  const onStorage = (e) => {
    if (e.key === null || e.key === 'saveplate_user') callback();
  };
  window.addEventListener(USER_CHANGED_EVENT, callback);
  window.addEventListener('storage', onStorage);
  return () => {
    window.removeEventListener(USER_CHANGED_EVENT, callback);
    window.removeEventListener('storage', onStorage);
  };
}
