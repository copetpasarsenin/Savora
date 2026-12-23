// Konstanta input AC-MFR yang juga divalidasi backend. Ubah bersamaan dengan:
// - SUPPORTED_CITIES  -> backend/models/city.go (SupportedCities)
// - PRODUCT_TAGS      -> backend/models/tags.go (AllowedProductTags, urutan sama)
// - ALLERGEN_OPTIONS  -> backend/models/allergens.go (AllowedAllergens) + CHECK migrations/allergens_up.sql
// - INDONESIA_BBOX    -> backend/handlers/location.go (indoLat*/indoLon*)
// - PRODUCT_CATEGORIES, CATEGORY_ALIASES -> backend/models/category.go
// - BUSINESS_TYPES    -> backend/models/umkm.go (ValidJenisBisnis)

// Lantai waktu ambil order setelah dibayar (menit) = t_buf AC-MFR: tBuf() di
// backend/services/pickup_window.go = acmfr.DefaultConfig().TBuf (0.25 jam). Ubah bersamaan.
export const PICKUP_MIN_MINUTES = 15;

export const PICKUP_DEADLINE_HELP = `Pembeli yang membayar mendekati batas ini tetap diberi waktu ambil minimal ${PICKUP_MIN_MINUTES} menit.`;

export const SUPPORTED_CITIES = ["Bandung", "Cimahi"];

// Pilihan jenis bisnis UMKM; value = umkm_profiles.jenis_bisnis.
export const BUSINESS_TYPES = [
  { value: "restoran", label: "Restoran" },
  { value: "cafe", label: "Café" },
  { value: "bakery", label: "Bakery" },
  { value: "katering", label: "Katering" },
  { value: "hotel", label: "Hotel" },
  { value: "warteg", label: "Warteg" },
  { value: "lainnya", label: "Lainnya" },
];

export const PRODUCT_CATEGORIES = [
  "Makanan Siap Saji",
  "Bakery & Roti",
  "Minuman & Bowl",
  "Sandwich & Wrap",
  "Pizza & Pasta",
  "Makanan Sehat",
  "Kue & Pastri",
  "Snack & Camilan",
];

const CATEGORY_ALIASES = {
  nasi: "Makanan Siap Saji",
  resto: "Makanan Siap Saji",
  catering: "Makanan Siap Saji",
  "makanan berat": "Makanan Siap Saji",
  "mixed / campuran": "Makanan Siap Saji",
  vegan: "Makanan Sehat",
  minuman: "Minuman & Bowl",
  drinks: "Minuman & Bowl",
  cafe: "Minuman & Bowl",
  bakery: "Bakery & Roti",
  "bakeri & roti": "Bakery & Roti",
  "bakery & pastry": "Bakery & Roti",
  "kue & pastry": "Kue & Pastri",
  snack: "Snack & Camilan",
  snacks: "Snack & Camilan",
  dessert: "Snack & Camilan",
};

// Kategori mentah (kanonik/alias) -> kanonik; tak dikenal -> null. Sama dengan NormalizeCategory backend.
export function normalizeCategory(raw) {
  const key = String(raw || "").trim().toLowerCase().replace(/\s+/g, " ");
  return PRODUCT_CATEGORIES.find((c) => c.toLowerCase() === key) ?? (Object.hasOwn(CATEGORY_ALIASES, key) ? CATEGORY_ALIASES[key] : null);
}

export const PRODUCT_TAGS = ["Halal", "Vegetarian", "Gluten Free", "Pedas", "Vegan", "Organik"];

export const ALLERGEN_OPTIONS = ["Telur", "Susu", "Seafood", "Kacang", "Kedelai", "Lainnya"];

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

// Pesan error per kolom [lat, lon]; "" = kolom valid dan sama dengan pin.
export function coordErrors(text, value) {
  if (!value && !text[0].trim() && !text[1].trim()) return ["", ""];
  const b = INDONESIA_BBOX;
  const nums = text.map((t) => (t.trim() ? Number(t) : NaN));
  const invalid = [
    ["Latitude", b.latMin, b.latMax],
    ["Longitude", b.lonMin, b.lonMax],
  ].map(([label, min, max], i) => (nums[i] >= min && nums[i] <= max ? "" : `${label} harus angka antara ${min} dan ${max}.`));
  if (invalid.some(Boolean)) return invalid;
  const pin = [value?.lat, value?.lon];
  return nums.map((n, i) => (n === pin[i] ? "" : "Belum sinkron dengan pin. Tekan Enter atau pindah kolom."));
}
