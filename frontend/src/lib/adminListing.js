// Status listing (backend/models/product.go, ProductStatus*) -> type Badge di Moderasi Listing.
const STATUS_TYPES = {
  Aktif: "success",
  Habis: "info",
  Kedaluwarsa: "warning",
  Limbah: "draft",
  Suspended: "critical",
};

/** Label dan type Badge untuk status listing; status tak dikenal tampil apa adanya. */
export function listingStatusBadge(status) {
  return { label: status || "-", type: Object.hasOwn(STATUS_TYPES, status) ? STATUS_TYPES[status] : "default" };
}
