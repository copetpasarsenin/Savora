// Sesi login di browser: siapa yang sedang masuk dan kapan sesi berubah.

import { USER_CHANGED_EVENT, getToken, getUser } from './auth.js';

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
