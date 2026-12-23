/**
 * Modul keranjang belanja murni (tanpa React).
 * Semua fungsi pure, tidak ada side effect kecuali persist ke localStorage.
 *
 * Item minimal: { id, name, photo_url, rescue_price, unit_price, stock, qty }
 * unit_price = snapshot harga tampil saat ditambahkan (bisa basi); syncCartPrices memperbaruinya.
 * Item lama tanpa unit_price tetap terbaca lewat unitPrice() -> rescue_price.
 *
 * NOTE: Data keranjang disimpan per-akun menggunakan namespace otomatis dari userStorage.
 * Setiap user punya keranjang sendiri; guest punya keranjang terpisah.
 */

import { readUserData, writeUserData, migrateOldData, getNamespacedKey } from "./userStorage.js";
import { unitPrice } from "./pricing.js";

const STORAGE_KEY = "saveplate_cart";

/**
 * Tambah item ke keranjang. Jika sudah ada, tambahkan qty (clamp ke stock).
 */
export function addItem(items, product, qty) {
  if (!product || !product.id) return items;

  const existing = items.find((item) => item.id === product.id);

  if (existing) {
    const newQty = Math.min(existing.qty + qty, product.stock);
    return items.map((item) =>
      item.id === product.id ? { ...item, qty: newQty } : item
    );
  }

  const clampedQty = Math.max(1, Math.min(qty, product.stock));
  const newItem = {
    id: product.id,
    name: product.name,
    photo_url: product.photo_url,
    rescue_price: product.rescue_price,
    unit_price: unitPrice(product),
    stock: product.stock,
    qty: clampedQty,
  };

  return [...items, newItem];
}

/**
 * Bisakah 1 porsi produk ditambah dari kartu? Tidak bila timer habis (ended), stok habis/tak diketahui,
 * atau qty di keranjang sudah = stok. Perbandingan id sama dengan addItem.
 */
export function canAddToCart(product, items, ended) {
  const stock = Number(product?.stock);
  if (ended || !product?.id || !(stock > 0)) return false;
  const inCart = (items || []).find((item) => item.id === product.id);
  return (inCart ? inCart.qty : 0) < stock;
}

/**
 * Hapus item dari keranjang berdasarkan productId.
 */
export function removeItem(items, productId) {
  return items.filter((item) => item.id !== productId);
}

/**
 * Item yang akan di-checkout berikutnya (1 order = 1 produk): yang tersedia pertama, atau null.
 */
export function nextCheckoutItem(items) {
  return items.find((item) => !item.unavailable) || null;
}

/**
 * Read-modify-write sinkron atas keranjang TERSIMPAN milik namespace: fn menerima isi storage terbaru
 * (bukan state React yang bisa basi), hasilnya langsung ditulis lalu dikembalikan untuk state.
 * Karena sinkron, storage sudah berubah sebelum render/redirect berikutnya (mis. item yang di-order).
 */
export function updateSavedCart(namespace, fn) {
  const next = fn(loadCartFor(namespace));
  saveCartFor(namespace, next);
  return next;
}

/**
 * Update quantity item, dengan clamp ke [1, stock].
 */
export function updateQty(items, productId, qty) {
  return items.map((item) => {
    if (item.id !== productId) return item;
    const clampedQty = Math.max(1, Math.min(qty, item.stock));
    return { ...item, qty: clampedQty };
  });
}

/**
 * Hitung subtotal (harga satuan × qty; item unavailable tidak dihitung).
 */
export function computeSubtotal(items) {
  return items.reduce((sum, item) => sum + (item.unavailable ? 0 : unitPrice(item) * item.qty), 0);
}

/**
 * Estimasi service fee keranjang: backend membuat 1 order per produk dan membulatkan fee per order
 * (CalculateServiceFee), jadi fee = jumlah fee per item, bukan 5% dari subtotal gabungan.
 */
export function computeCartServiceFee(items) {
  return items.reduce((sum, item) => sum + (item.unavailable ? 0 : computeServiceFee(unitPrice(item) * item.qty)), 0);
}

/**
 * Perbarui harga & stok item dari daftar marketplace terbaru (daftar LENGKAP).
 * Produk yang tidak ada lagi atau stok habis -> unavailable: true.
 * Harga berbeda dari snapshot -> prev_unit_price berisi harga lama.
 */
export function syncCartPrices(items, products) {
  const byId = new Map((products || []).map((p) => [String(p.id), p]));
  return items.map((item) => {
    const product = byId.get(String(item.id));
    if (!product || !(Number(product.stock) > 0)) return { ...item, unavailable: true, prev_unit_price: undefined };
    const oldPrice = unitPrice(item);
    const newPrice = unitPrice(product);
    return {
      ...item,
      unit_price: newPrice,
      stock: Number(product.stock),
      qty: Math.max(1, Math.min(item.qty, Number(product.stock))),
      unavailable: false,
      prev_unit_price: oldPrice !== newPrice ? oldPrice : undefined,
    };
  });
}

/**
 * Hitung service fee 5% dari subtotal.
 */
export function computeServiceFee(subtotal) {
  return Math.round(subtotal * 0.05);
}

/**
 * Hitung total (subtotal + service fee).
 */
export function computeTotal(items) {
  return computeSubtotal(items) + computeCartServiceFee(items);
}

/**
 * Kosongkan keranjang (return array kosong).
 */
export function clearCart() {
  return [];
}

/**
 * Load keranjang dari localStorage dengan namespace per-akun.
 * Guard SSR dan JSON rusak.
 *
 * Migrasi otomatis: data lama di kunci global dipindahkan ke namespace akun saat ini.
 */
export function loadCart() {
  if (typeof window === "undefined") return [];

  try {
    // Migrasi data lama sekali jalan (dari kunci global ke namespace per-akun)
    migrateOldData(STORAGE_KEY);

    // Baca dari kunci dengan namespace
    const raw = readUserData(STORAGE_KEY);
    if (!raw) return [];
    const parsed = JSON.parse(raw);
    return Array.isArray(parsed) ? parsed : [];
  } catch (err) {
    return [];
  }
}

/**
 * Save keranjang ke localStorage dengan namespace per-akun.
 * Guard SSR.
 */
export function saveCart(items) {
  if (typeof window === "undefined") return;

  try {
    writeUserData(STORAGE_KEY, JSON.stringify(items));
  } catch (err) {
    // Silent fail untuk quota exceeded, dll.
  }
}

/**
 * Baca keranjang tersimpan milik namespace tertentu ("guest" atau "user_<id>"), bukan akun saat ini.
 */
export function loadCartFor(namespace) {
  if (typeof window === "undefined") return [];
  try {
    const parsed = JSON.parse(window.localStorage.getItem(getNamespacedKey(STORAGE_KEY, namespace)) || "[]");
    return Array.isArray(parsed) ? parsed : [];
  } catch (err) {
    return [];
  }
}

/**
 * Tulis keranjang milik namespace tertentu ("guest" atau "user_<id>").
 */
export function saveCartFor(namespace, items) {
  if (typeof window === "undefined") return;
  try {
    window.localStorage.setItem(getNamespacedKey(STORAGE_KEY, namespace), JSON.stringify(items));
  } catch (err) {
    // Silent fail untuk quota exceeded, dll.
  }
}

/**
 * Hapus keranjang tersimpan milik namespace tertentu.
 */
export function clearSavedCartFor(namespace) {
  if (typeof window === "undefined") return;
  try {
    window.localStorage.removeItem(getNamespacedKey(STORAGE_KEY, namespace));
  } catch (err) {
    // Silent fail
  }
}

/**
 * Gabungkan keranjang guest ke keranjang akun saat login.
 * Item sama: qty dijumlah, stock = nilai terkecil yang diketahui, qty dibatasi stock itu
 * (syncCartPrices memperbarui stock/harga sesudahnya). Item beda: ditambahkan setelah item akun.
 * Pure: input tidak dimutasi.
 */
export function mergeCarts(guestItems, accountItems) {
  const merged = (accountItems || []).map((item) => ({ ...item }));
  for (const g of guestItems || []) {
    const target = merged.find((item) => String(item.id) === String(g.id));
    if (!target) {
      merged.push({ ...g });
      continue;
    }
    const stocks = [target.stock, g.stock].map(Number).filter((n) => Number.isFinite(n) && n > 0);
    const total = target.qty + g.qty;
    if (stocks.length === 0) {
      target.qty = total;
    } else {
      target.stock = Math.min(...stocks);
      target.qty = Math.min(total, target.stock);
    }
  }
  return merged;
}

/**
 * Tentukan isi keranjang saat namespace berganti (login/logout/ganti akun).
 * storage: { [namespace]: items[] } (isi tersimpan TERBARU). Hasil: { items, write, clearNs }:
 * write = { ns, items } yang harus ditulis (atau null), clearNs = namespace yang key-nya harus dihapus.
 * - guest -> akun (merge=true, tab yang login): gabung keranjang guest TERSIMPAN ke akun, tulis, hapus key guest.
 * - selain itu: muat keranjang namespace baru apa adanya tanpa menulis; state lama TIDAK dibawa.
 * merge=false untuk perubahan dari tab lain: tab itu yang menggabungkan & menulis; tab ini hanya membaca.
 */
export function resolveNamespaceChange(prevNs, nextNs, stateItems, storage, { merge = true } = {}) {
  if (prevNs === nextNs) return { items: stateItems, write: null, clearNs: [] };
  const stored = (storage && storage[nextNs]) || [];
  if (merge && prevNs === "guest") {
    const items = mergeCarts((storage && storage.guest) || [], stored);
    return { items, write: { ns: nextNs, items }, clearNs: ["guest"] };
  }
  return { items: stored, write: null, clearNs: [] };
}

/**
 * Reaksi tab terhadap event "storage" (perubahan dari tab LAIN). Tidak pernah berujung menulis.
 * activeNs = namespace milik state tab ini, liveNs = namespace menurut storage sekarang.
 * - "adopt": muat ulang keranjang activeNs dari storage ke state.
 * - "namespace": akun berganti di tab lain -> ganti namespace (resolveNamespaceChange merge=false).
 * - "ignore": key lain.
 */
export function cartStorageEventAction(key, activeNs, liveNs) {
  if (activeNs == null) return "ignore"; // belum hydration: hydration akan membaca storage sendiri
  if (key === getNamespacedKey(STORAGE_KEY, activeNs)) return "adopt";
  if (key === null || key === "saveplate_user") return liveNs === activeNs ? "adopt" : "namespace";
  return "ignore";
}

/**
 * Hasil sinkron harga yang boleh ditulis: null bila namespace sudah berganti sejak fetch dimulai
 * (hasil dibuang, tidak ditulis ke key mana pun); selain itu syncCartPrices atas isi storage TERBARU.
 */
export function priceSyncWrite(startNs, liveNs, storedItems, products) {
  if (startNs !== liveNs) return null;
  return syncCartPrices(storedItems, products);
}
