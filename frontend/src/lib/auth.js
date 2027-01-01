// frontend/src/lib/auth.js
// Auth helper functions untuk manage JWT token dan user session

import { baseUrl } from './apiBase.js';

// Sama dengan minPasswordChars di backend/handlers/auth.go.
export const PASSWORD_MIN_LENGTH = 8;

/**
 * Cek password baru di form registrasi, dihitung per karakter seperti di backend.
 * @param {string} password
 * @returns {string|null} Pesan error, atau null bila sah
 */
export function validateNewPassword(password) {
  return [...password].length < PASSWORD_MIN_LENGTH ? `Password minimal ${PASSWORD_MIN_LENGTH} karakter` : null;
}

// Dipicu sinkron di tab ini setiap saveplate_user berubah (login/logout/401); tab lain lewat event "storage".
export const USER_CHANGED_EVENT = 'saveplate:user-changed';
const notifyUserChanged = () => window.dispatchEvent(new Event(USER_CHANGED_EVENT));

/**
 * Get JWT token from localStorage
 * @returns {string|null} JWT token or null if not found
 */
export function getToken() {
  if (typeof window === 'undefined') return null;
  return localStorage.getItem('saveplate_token');
}

/**
 * Save JWT token to localStorage
 * @param {string} token - JWT token to save
 */
export function setToken(token) {
  if (typeof window === 'undefined') return;
  localStorage.setItem('saveplate_token', token);
}

/**
 * Remove JWT token from localStorage
 */
export function removeToken() {
  if (typeof window === 'undefined') return;
  localStorage.removeItem('saveplate_token');
  localStorage.removeItem('saveplate_user');
  notifyUserChanged();
}

/**
 * Get user data from localStorage
 * @returns {Object|null} User object or null
 */
export function getUser() {
  if (typeof window === 'undefined') return null;
  const userStr = localStorage.getItem('saveplate_user');
  if (!userStr) return null;

  try {
    return JSON.parse(userStr);
  } catch (e) {
    return null;
  }
}

/**
 * Save user data to localStorage
 * @param {Object} user - User object to save
 */
export function setUser(user) {
  if (typeof window === 'undefined') return;
  localStorage.setItem('saveplate_user', JSON.stringify(user));
  notifyUserChanged();
}

/**
 * Check if user is authenticated
 * @returns {boolean} True if user has valid token
 */
export function isAuthenticated() {
  return !!getToken();
}

/**
 * Logout user: cabut token di server, lalu hapus token dan data user di browser.
 * fetch langsung, bukan apiFetch: api.js mengimpor file ini.
 * @param {string} [redirectTo] - Halaman tujuan, default home (F3a: bukan /login)
 */
export async function logout(redirectTo = '/') {
  const token = getToken();
  if (token) {
    try {
      await fetch(`${baseUrl()}/api/auth/logout`, {
        method: 'POST',
        headers: { Authorization: `Bearer ${token}` },
        signal: AbortSignal.timeout(3000),
      });
    } catch {
      // Server mati atau lambat: logout di browser tetap jalan.
    }
  }
  removeToken();
  if (typeof window !== 'undefined') {
    window.location.href = redirectTo;
  }
}

/**
 * F3b: Logout dengan konfirmasi dialog
 */
export function confirmLogout() {
  if (typeof window !== 'undefined') {
    const confirmed = window.confirm('Yakin ingin keluar?');
    if (confirmed) {
      logout();
    }
  }
}

/**
 * Get redirect URL based on user role after login
 * @param {string|Object} roleOrData - User role string (old signature) or login response data (new signature)
 * @param {string} [verificationStatus] - Optional verification status (for old signature with UMKM/MITRA)
 * @returns {string} Redirect URL
 *
 * Supports both signatures for backward compatibility:
 * - getRedirectAfterLogin('CUSTOMER') // old way
 * - getRedirectAfterLogin(responseData) // new way with verification_status from login
 */
export function getRedirectAfterLogin(roleOrData, verificationStatus = null) {
  let role, status;

  // Handle both old signature (role string) and new signature (data object)
  if (typeof roleOrData === 'string') {
    role = roleOrData;
    status = verificationStatus;
  } else {
    // New signature: extract role and verification_status from login response data
    role = roleOrData.user?.role || roleOrData.role;
    status = roleOrData.verification_status;
  }

  // Normalisasi case defensif: lowercase untuk role, uppercase untuk status
  const normalizedRole = String(role || '').toLowerCase();
  const normalizedStatus = String(status || '').toUpperCase();

  switch (normalizedRole) {
    case 'admin':
      return '/admin/dashboard';
    case 'umkm':
      // Cek verification_status untuk UMKM (K3: PENDING/APPROVED/REJECTED)
      if (normalizedStatus === 'APPROVED') {
        return '/dashboard'; // UMKM dashboard existing
      }
      return '/verifikasi-umkm'; // PENDING atau REJECTED → halaman menunggu verifikasi
    case 'customer':
      return '/'; // F2: customer → home (bukan /marketplace)
    default:
      // Fail-closed: role tak dikenal → logout dan redirect ke /login
      removeToken();
      return '/login';
  }
}

/**
 * Check if user has specific role
 * @param {string} requiredRole - Required role (case-insensitive)
 * @returns {boolean} True if user has required role
 */
export function hasRole(requiredRole) {
  const user = getUser();
  if (!user) return false;
  // Normalisasi case defensif: lowercase untuk role
  const normalizedRole = String(user.role || '').toLowerCase();
  const normalizedRequired = String(requiredRole || '').toLowerCase();
  return normalizedRole === normalizedRequired;
}

/**
 * Check if user is admin
 * @returns {boolean} True if user is admin
 */
export function isAdmin() {
  return hasRole('ADMIN');
}

/**
 * Check if user is UMKM
 * @returns {boolean} True if user is UMKM
 */
export function isUMKM() {
  return hasRole('UMKM');
}

/**
 * Check if user is customer
 * @returns {boolean} True if user is customer
 */
export function isCustomer() {
  return hasRole('CUSTOMER');
}
