/**
 * API helpers untuk notifikasi in-app.
 * Error dilempar ke pemanggil (NotificationContext), tidak diganti data contoh.
 */

import { apiFetch } from './api.js';

/**
 * Notifikasi terbaru milik user. Backend menolak (403) selain pemilik token.
 * @param {number} userId
 * @returns {Promise<Array>} array of notifications
 */
export async function fetchNotifications(userId) {
  return (await apiFetch(`/notifications/user/${userId}`)) || [];
}

/**
 * Fetch jumlah notifikasi belum dibaca.
 * @param {number} userId
 * @returns {Promise<number>}
 */
export async function fetchUnreadCount(userId) {
  const data = await apiFetch(`/notifications/unread/${userId}`);
  return data.count || 0;
}

/**
 * Tandai satu notifikasi sudah dibaca.
 * @param {number} notificationId
 */
export function markAsRead(notificationId) {
  return apiFetch(`/notifications/${notificationId}/read`, { method: 'PUT' });
}

/**
 * Tandai semua notifikasi milik user sudah dibaca.
 * @param {number} userId
 */
export function markAllAsRead(userId) {
  return apiFetch(`/notifications/read-all/${userId}`, { method: 'PUT' });
}
