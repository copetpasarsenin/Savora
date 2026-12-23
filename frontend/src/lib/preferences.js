import { apiFetch } from './api.js';
import { PRODUCT_TAGS } from './constants.js';

// Onboarding minat pembeli = p_u^init AC-MFR (Pers. 11). Nilai = nama atribut x_i di backend:
// klaster -> services.acmfrClusters (urutan sama), tag -> models.AllowedProductTags (= PRODUCT_TAGS).
export const FOOD_INTEREST_CLUSTERS = [
  { value: 'Main Course / Staples', label: 'Makanan berat' },
  { value: 'Healthy Food & Salad', label: 'Makanan sehat & salad' },
  { value: 'Beverage', label: 'Minuman' },
  { value: 'Bakery & Pastry', label: 'Roti & pastri' },
  { value: 'Dessert & Snack', label: 'Dessert & camilan' },
];

export const FOOD_INTEREST_TAGS = PRODUCT_TAGS.map((t) => ({ value: t, label: t }));

export const ONBOARDING_PATH = '/akun/preferensi?onboarding=1';

// GET /api/me/preferences -> { food_interests: string[] | null, answered: boolean }
export async function fetchFoodPreferences() {
  const res = await apiFetch('/me/preferences', { method: 'GET' });
  return res.data;
}

// PUT /api/me/preferences. [] = lewati (tersimpan sebagai sudah menjawab, tanpa p_u^init).
export async function saveFoodPreferences(interests) {
  const res = await apiFetch('/me/preferences', { method: 'PUT', body: { food_interests: interests } });
  return res.data;
}

export function toggleInterest(list, value) {
  return list.includes(value) ? list.filter((v) => v !== value) : [...list, value];
}

// Tujuan sesudah login: pembeli yang belum pernah menjawab ke onboarding. Gagal cek -> tujuan biasa,
// karena onboarding opsional dan tidak boleh menghalangi login.
export async function pathAfterLogin(role, defaultPath) {
  if (String(role || '').toLowerCase() !== 'customer') return defaultPath;
  try {
    const prefs = await fetchFoodPreferences();
    return prefs?.answered ? defaultPath : ONBOARDING_PATH;
  } catch {
    return defaultPath;
  }
}
