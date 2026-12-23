/**
 * API helpers untuk notifikasi in-app.
 *
 * Semua error dilempar ke pemanggil (NotificationContext) supaya bisa ditampilkan.
 * Lonceng dipasang di semua halaman, termasuk halaman publik, jadi token kedaluwarsa cukup
 * mengakhiri sesi tanpa pindah ke /login (redirectOn401: false).
 */

import { apiFetch } from './api.js';

const request = (path, method = 'GET') => apiFetch(`/notifications${path}`, { method, redirectOn401: false });

/**
 * Notifikasi terbaru milik user (maksimal 50). Backend menolak (403) selain pemilik token.
 * @param {number} userId
 * @returns {Promise<Array>}
 */
export async function fetchNotifications(userId) {
  return (await request(`/user/${userId}`)) || [];
}

/**
 * Jumlah notifikasi yang belum dibaca.
 * @param {number} userId
 * @returns {Promise<number>}
 */
export async function fetchUnreadCount(userId) {
  const data = await request(`/unread/${userId}`);
  return data?.count || 0;
}

/**
 * Tandai satu notifikasi sudah dibaca.
 * @param {number} notificationId
 */
export function markAsRead(notificationId) {
  return request(`/${notificationId}/read`, 'PUT');
}

/**
 * Tandai semua notifikasi milik user sudah dibaca.
 * @param {number} userId
 */
export function markAllAsRead(userId) {
  return request(`/read-all/${userId}`, 'PUT');
}
