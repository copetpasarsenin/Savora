// Pricing — Richard Firmansyah (Batch 2, sisi customer)
//
// Helper murni untuk perhitungan harga final sesuai PRD 13.3 & 14.4:
// service fee 5% DITAMBAHKAN ke total pembayaran customer.
// Harga final harus jelas sebelum checkout (PRD 13.3 Guardrail).

/** Persentase service fee platform (PRD 14.4). */
export const SERVICE_FEE_PERCENT = 5;

/**
 * Hitung rincian harga final untuk checkout.
 *
 * @param {number} unitPrice  harga rescue per porsi (rescue_price).
 * @param {number} quantity   jumlah porsi.
 * @returns {{ subtotal: number, serviceFee: number, total: number }}
 */
export function computeCheckoutPricing(unitPrice, quantity) {
  const price = Math.max(0, Math.floor(Number(unitPrice) || 0));
  const qty = Math.max(1, Math.floor(Number(quantity) || 1));
  const subtotal = price * qty;
  const serviceFee = Math.round(subtotal * SERVICE_FEE_PERCENT / 100);
  const total = subtotal + serviceFee;
  return { subtotal, serviceFee, total };
}

/**
 * Harga satuan yang ditampilkan & ditagih: harga dinamis F7 (pricing.unit_price) bila ada,
 * lalu unit_price tersimpan (item keranjang / order), terakhir rescue_price.
 */
export function unitPrice(p) {
  return Number(p?.pricing?.unit_price ?? p?.unit_price ?? p?.rescue_price) || 0;
}

/** Harga sedang diturunkan otomatis oleh harga dinamis. */
export function isAutoDiscounted(p) {
  return Boolean(p?.pricing?.dynamic_active) && Number(p.pricing.unit_price) < Number(p.pricing.p_orig);
}

/** Validasi klien min_price saat harga dinamis aktif (sama dengan ValidMinPrice backend). null = sah. */
export function minPriceError(minPrice, rescuePrice) {
  const min = Number(minPrice);
  if (!Number.isFinite(min) || min <= 0) return "Harga minimum wajib diisi dan lebih dari 0.";
  if (min > Number(rescuePrice)) return "Harga minimum tidak boleh melebihi harga rescue.";
  return null;
}

/** 422 milik field min_price hanya bila payload mengirim dynamic_pricing_enabled: true (backend tanpa code). */
export function isMinPriceServerError(err, payload) {
  return err?.status === 422 && payload?.dynamic_pricing_enabled === true;
}

/**
 * Field harga dinamis untuk payload produk. original = null -> form tambah: flag selalu dikirim.
 * Edit: flag dikirim bila toggle diubah, atau toggle aktif dan min_price/rescue_price diubah;
 * produk lama yang harganya tidak diubah tidak mengirim flag sehingga tidak bisa kena 422.
 */
export function dynamicPricingFields(current, original) {
  const enabled = Boolean(current.dynamic_pricing_enabled);
  const min = Number(current.min_price) || 0;
  if (!original) return { dynamic_pricing_enabled: enabled, min_price: min };
  const toggled = enabled !== Boolean(original.dynamic_pricing_enabled);
  const minChanged = min !== (Number(original.min_price) || 0);
  const rescueChanged = (Number(current.rescue_price) || 0) !== (Number(original.rescue_price) || 0);
  const out = {};
  if (minChanged) out.min_price = min;
  if (toggled || (enabled && (minChanged || rescueChanged))) out.dynamic_pricing_enabled = enabled;
  return out;
}
