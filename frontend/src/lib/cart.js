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

import { readUserData, writeUserData, migrateOldData } from "./userStorage.js";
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
 * Hapus item dari keranjang TERSIMPAN sekarang juga: redirect penuh ke halaman bayar
 * bisa mendahului useEffect penyimpan di CartContext. Key akun sama (loadCart/saveCart).
 */
export function removeSavedItem(productId) {
  saveCart(removeItem(loadCart(), productId));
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
