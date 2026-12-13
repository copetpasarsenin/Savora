import { apiFetch } from './api.js';

// Sama dengan gate acmfrIsActive di backend: kota + latitude + longitude harus lengkap.
export function umkmLocationComplete(profile) {
  return Boolean(profile?.city) && profile.latitude != null && profile.longitude != null;
}

// PATCH /api/me: city/latitude/longitude dikirim bersama (aturan semua-atau-tidak di backend).
export function saveUmkmLocation(city, location) {
  return apiFetch('/me', { method: 'PATCH', body: { city, latitude: location.lat, longitude: location.lon } });
}
