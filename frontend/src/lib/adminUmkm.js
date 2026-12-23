/** Samakan nama field profil UMKM dari GET /admin/umkm dengan yang dipakai halaman Kelola UMKM dan Verifikasi. */
export function normalizeAdminUmkm(u) {
  return {
    ...u,
    business_name: u.business_name || u.nama_bisnis || u.user_name || "-",
    category: u.category || u.jenis_bisnis || "",
    email: u.email || u.user_email || "",
    status: u.status || u.user_status || "ACTIVE",
    phone: u.phone || u.kontak_telepon || "",
    address: u.address || u.alamat_operasional || "",
    document_url: u.document_url || u.dokumen_url || "",
  };
}
