// Analitik Penjualan UMKM — modul Dashboard UMKM.
//
// Membaca agregasi analitik dari backend Go (services/analytics.go) dengan pola
// fetch + fallback demo lokal yang sama seperti src/lib/marketplace.js dan
// src/lib/ads.js, agar UI tetap jalan saat backend belum tersedia.

import { baseUrl } from './apiBase.js';
import { getToken } from './auth.js';

const DEFAULT_UMKM_ID = 1;

// Fallback demo (dipakai bila API belum tersedia).
export const fallbackTopProducts = [
  { product_id: 1, name: "Nasi Kotak Ayam Bakar", category: "Makanan Siap Saji", units_sold: 284, revenue: 5680000, orders_count: 210 },
  { product_id: 2, name: "Nasi Gudeg Komplit", category: "Makanan Siap Saji", units_sold: 267, revenue: 5340000, orders_count: 198 },
  { product_id: 3, name: "Salad Bowl Superfood", category: "Makanan Sehat", units_sold: 156, revenue: 4368000, orders_count: 140 },
];

export function normalizeAiInsight(raw) {
  const base = raw && typeof raw === "object" ? raw : {};
  return {
    summary: typeof base.summary === "string" ? base.summary : "",
    recommendations: Array.isArray(base.recommendations)
      ? base.recommendations.map((item) => String(item || "").trim()).filter(Boolean)
      : [],
    model: typeof base.model === "string" ? base.model : "",
    source: typeof base.source === "string" && base.source ? base.source : "deterministic_fallback",
  };
}

/**
 * Rapikan satu baris penjualan produk agar aman dirender.
 * @param {object} raw
 */
export function normalizeProductSales(raw) {
  const base = raw || {};
  return {
    product_id: base.product_id ?? base.id ?? 0,
    name: base.name || "Produk",
    category: base.category || "-",
    units_sold: Number(base.units_sold ?? 0),
    revenue: Number(base.revenue ?? 0),
    orders_count: Number(base.orders_count ?? 0),
  };
}

/**
 * Rapikan insight UMKM (rating + produk terlaris).
 * @param {object} raw
 */
export function normalizeInsight(raw) {
  const base = raw || {};
  const top = Array.isArray(base.top_products) ? base.top_products.map(normalizeProductSales) : [];
  return {
    umkm_id: base.umkm_id ?? DEFAULT_UMKM_ID,
    avg_rating: Number(base.avg_rating ?? 0),
    review_count: Number(base.review_count ?? 0),
    total_revenue: Number(base.total_revenue ?? 0),
    total_units: Number(base.total_units ?? 0),
    top_products: top,
    keyword_safety: base.keyword_safety || { badge: "Belum Cukup Data", top_positive: [], top_negative: [] },
    ai_insight: normalizeAiInsight(base.ai_insight),
  };
}

async function fetchJson(path, timeoutMs = 5000) {
  const token = getToken();
  const response = await fetch(`${baseUrl()}${path}`, {
    headers: token ? { Authorization: `Bearer ${token}` } : {},
    signal: AbortSignal.timeout(timeoutMs),
  });
  const contentType = response.headers.get("content-type") || "";
  if (!response.ok || !contentType.includes("application/json")) {
    throw new Error("Analytics API tidak tersedia");
  }
  return response.json();
}

/**
 * Ambil produk terlaris. Fallback ke demo lokal bila API gagal.
 * @param {number} [umkmId]
 * @param {number} [limit]
 */
export async function fetchTopProducts(umkmId = DEFAULT_UMKM_ID, limit = 5) {
  try {
    const data = await fetchJson(`/api/analytics/top-products/${umkmId}?limit=${limit}`);
    if (!Array.isArray(data)) throw new Error("Respons top-products tidak valid");
    return data.map(normalizeProductSales);
  } catch {
    return fallbackTopProducts.slice(0, limit).map(normalizeProductSales);
  }
}

/**
 * Ambil insight UMKM (rating + produk terlaris). Fallback ke demo lokal.
 * @param {number} [umkmId]
 */
export async function fetchUmkmInsight(umkmId = DEFAULT_UMKM_ID) {
  try {
    const data = await fetchJson(`/api/analytics/insight/${umkmId}`, 15000);
    return {
      ...normalizeInsight(data),
      source: "api",
    };
  } catch {
    // Jangan tampilkan angka demo di dashboard UMKM: kosong + source "error" agar UI tampil empty state.
    return {
      ...normalizeInsight({ umkm_id: umkmId }),
      source: "error",
    };
  }
}

/**
 * Ambil tren penjualan per periode. Fallback ke array kosong.
 * @param {number} [umkmId]
 * @param {string} [granularity] - "daily", "weekly", atau "monthly"
 */
export async function fetchSalesTrend(umkmId = DEFAULT_UMKM_ID, granularity = "daily") {
  try {
    const data = await fetchJson(`/api/analytics/trend/${umkmId}?granularity=${granularity}`);
    if (!Array.isArray(data)) throw new Error("Respons trend tidak valid");
    return data.map((point) => ({
      period: String(point.period ?? ""),
      revenue: Number(point.revenue ?? 0),
      units_sold: Number(point.units_sold ?? 0),
		orders: Number(point.orders ?? 0),
		}));
	} catch {
		return [];
	}
}

/**
 * Ambil daftar Waste Log untuk UMKM tertentu.
 */
export async function fetchWasteLogs(umkmId = DEFAULT_UMKM_ID) {
	try {
		const data = await fetchJson(`/api/waste-logs/umkm/${umkmId}`);
		if (!Array.isArray(data)) return [];
		return data;
	} catch {
		return [];
	}
}

/**
 * Catat Waste Log baru.
 */
export async function createWasteLog(payload) {
	const token = getToken();
	const headers = {
		"Content-Type": "application/json",
	};
	if (token) {
		headers.Authorization = `Bearer ${token}`;
	}
	const response = await fetch(`${baseUrl()}/api/waste-logs`, {
		method: "POST",
		headers,
		body: JSON.stringify(payload)
	});
	if (!response.ok) {
		throw new Error("Gagal membuat waste log");
	}
	return response.json();
}

/**
 * Ambil metrik performa listing.
 */
export async function fetchListingMetrics(umkmId = DEFAULT_UMKM_ID) {
	try {
		const data = await fetchJson(`/api/analytics/listing-metrics/${umkmId}`);
		if (!Array.isArray(data)) return [];
		return data;
	} catch {
		return [];
	}
}
