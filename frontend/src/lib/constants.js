// Konstanta input AC-MFR yang juga divalidasi backend. Ubah bersamaan dengan:
// - SUPPORTED_CITIES  -> backend/models/city.go (SupportedCities)
// - PRODUCT_TAGS      -> backend/models/tags.go (AllowedProductTags, urutan sama)
// - INDONESIA_BBOX    -> backend/handlers/location.go (indoLat*/indoLon*)

export const SUPPORTED_CITIES = ["Bandung", "Cimahi"];

export const PRODUCT_TAGS = ["Halal", "Vegetarian", "Gluten Free", "Pedas", "Vegan", "Organik"];

export const INDONESIA_BBOX = { latMin: -11, latMax: 6, lonMin: 94, lonMax: 142 };

// Pusat peta default: Bandung.
export const DEFAULT_MAP_CENTER = { lat: -6.9175, lon: 107.6191 };

// Sama dengan validateCoordinates di backend: bentuk !(a && b) juga menolak NaN.
export function isInIndonesia(lat, lon) {
  const b = INDONESIA_BBOX;
  return lat >= b.latMin && lat <= b.latMax && lon >= b.lonMin && lon <= b.lonMax;
}

// "-6.9215, 107.607" (format salin dari Google Maps) -> ["-6.9215", "107.607"]; selain itu null.
export function parseCoordPair(text) {
  const m = /^\s*(-?\d+(?:\.\d+)?)\s*,\s*(-?\d+(?:\.\d+)?)\s*$/.exec(text);
  return m ? [m[1], m[2]] : null;
}
