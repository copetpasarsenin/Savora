"use client";

import { useCallback, useState, useEffect } from "react";
import { useRouter } from "next/navigation";
import Link from "next/link";
import { useAuthGuard } from "@/lib/useAuthGuard";
import { apiFetch } from "@/lib/api";
import { refreshSession, umkmApplicationView } from "@/lib/session";
import { SUPPORTED_CITIES } from "@/lib/constants";
import LocationPicker from "@/components/molecules/LocationPicker";

const cardButtonStyle = { padding: "0.75rem 1.5rem", background: "var(--primary-color)", color: "white", border: "none", borderRadius: "8px", fontSize: "16px", fontWeight: "600", cursor: "pointer", marginBottom: "1.5rem" };

function StatusCard({ icon, title, children }) {
  return (
    <div style={{ minHeight: "100vh", display: "flex", alignItems: "center", justifyContent: "center", padding: "2rem" }}>
      <div style={{ maxWidth: "600px", textAlign: "center", background: "var(--card-bg)", padding: "3rem", borderRadius: "12px", boxShadow: "0 2px 8px rgba(0,0,0,0.1)" }}>
        <div aria-hidden="true" style={{ fontSize: "48px", color: "var(--primary-color)", marginBottom: "1rem" }}>{icon}</div>
        <h2 style={{ color: "var(--text-main)", marginBottom: "1rem" }}>{title}</h2>
        {children}
      </div>
    </div>
  );
}

function CardLinks({ href, label }) {
  return (
    <div style={{ display: "flex", gap: "1rem", justifyContent: "center" }}>
      <Link href={href} style={{ color: "var(--primary-color)", textDecoration: "none", fontWeight: "500" }}>{label}</Link>
      <Link href="/mitra" style={{ color: "var(--text-muted)", textDecoration: "none" }}>Kembali</Link>
    </div>
  );
}

export default function GabungUMKMPage() {
  const router = useRouter();
  const { loading: authLoading } = useAuthGuard([]); // Require authentication
  const [loading, setLoading] = useState(false);
  const [session, setSession] = useState(null); // data /me: akun + pendaftaran UMKM miliknya
  const [loadError, setLoadError] = useState("");
  const [error, setError] = useState("");
  const [justSubmitted, setJustSubmitted] = useState(false);
  const [agreedToTerms, setAgreedToTerms] = useState(false);

  // Form state
  const [formData, setFormData] = useState({
    nama_bisnis: "",
    jenis_bisnis: "",
    alamat_operasional: "",
    kontak_telepon: "",
    estimasi_volume_sampah: "",
    jam_operasional: "",
    dokumen_url: "",
    city: "",
  });
  const [location, setLocation] = useState(null); // { lat, lon } dari pemilih peta
  const [coordsValid, setCoordsValid] = useState(true);

  // Status pendaftaran selalu dari server, dan sesi ikut disegarkan kalau role sudah berubah.
  const loadStatus = useCallback(async () => {
    try {
      const data = await refreshSession();
      if (!data) {
        router.replace("/login");
        return;
      }
      setSession(data);
      setJustSubmitted(false);
      setLoadError("");
    } catch (err) {
      if (err.status === 401) router.replace("/login");
      else setLoadError(err.message);
    }
  }, [router]);

  useEffect(() => {
    if (authLoading) return;
    queueMicrotask(loadStatus);
  }, [authLoading, loadStatus]);

  const handleChange = (e) => {
    setFormData({
      ...formData,
      [e.target.name]: e.target.value,
    });
  };

  const handleSubmit = async (e) => {
    e.preventDefault();
    setLoading(true);
    setError("");

    if (!location) {
      setError("Titik lokasi toko wajib dipilih di peta.");
      setLoading(false);
      return;
    }

    try {
      const data = await apiFetch('/umkm/register', {
        method: 'POST',
        body: { ...formData, latitude: location.lat, longitude: location.lon }
      });

      if (!data.success) {
        throw new Error(data.error?.message || "Gagal mengirim pendaftaran");
      }

      setSession((prev) => ({ ...prev, umkm_profile: data.data.profile }));
      setJustSubmitted(true);
    } catch (err) {
      setError(err.message);
    } finally {
      setLoading(false);
    }
  };

  // Tunggu status dari server, supaya formulir kosong tidak sempat muncul untuk yang sudah mendaftar
  if (authLoading || (!session && !loadError)) {
    return (
      <div style={{ minHeight: "100vh", display: "flex", alignItems: "center", justifyContent: "center" }}>
        <div style={{ textAlign: "center" }}>
          <div style={{ fontSize: "14px", color: "var(--text-muted)" }}>Memuat...</div>
        </div>
      </div>
    );
  }

  if (loadError) {
    return (
      <StatusCard icon="⚠️" title="Status Belum Bisa Dimuat">
        <p style={{ color: "var(--text-muted)", marginBottom: "2rem" }}>{loadError}</p>
        <button type="button" onClick={loadStatus} style={cardButtonStyle}>Coba Lagi</button>
      </StatusCard>
    );
  }

  const view = umkmApplicationView(session);

  if (view === "approved") {
    return (
      <StatusCard icon="✓" title="Anda Sudah Terdaftar">
        <p style={{ color: "var(--text-muted)", marginBottom: "2rem" }}>
          Akun Anda sudah terdaftar sebagai UMKM. Anda dapat mengelola bisnis Anda melalui dashboard.
        </p>
        <CardLinks href="/dashboard" label="Ke Dashboard →" />
      </StatusCard>
    );
  }

  if (view === "suspended") {
    return (
      <StatusCard icon="⚠️" title="Akun Sedang Ditangguhkan">
        <p style={{ color: "var(--text-muted)", marginBottom: "2rem" }}>
          Pendaftaran UMKM Anda sudah disetujui, tetapi dashboard tidak bisa dibuka selama akun ditangguhkan. Hubungi Admin untuk informasi lebih lanjut.
        </p>
        <CardLinks href="/help-center" label="Ke Pusat Bantuan →" />
      </StatusCard>
    );
  }

  if (view === "pending") {
    return (
      <StatusCard icon="⏳" title={justSubmitted ? "Pendaftaran Terkirim" : "Menunggu Verifikasi Admin"}>
        <p style={{ color: "var(--text-muted)", marginBottom: "2rem" }}>
          Pendaftaran <strong>{session.umkm_profile.nama_bisnis}</strong> sedang ditinjau Admin, biasanya 3-7 hari kerja.
          Buka lagi halaman ini untuk melihat hasilnya. Setelah disetujui, Dashboard UMKM bisa langsung dibuka tanpa login ulang.
        </p>
        <button type="button" onClick={loadStatus} style={cardButtonStyle}>Perbarui Status</button>
        <CardLinks href="/" label="Ke Beranda →" />
      </StatusCard>
    );
  }

  if (view === "rejected") {
    return (
      <StatusCard icon="❌" title="Pendaftaran Ditolak">
        <p style={{ color: "var(--text-muted)", marginBottom: "1rem" }}>
          Pendaftaran <strong>{session.umkm_profile.nama_bisnis}</strong> belum dapat disetujui.
        </p>
        <div style={{ background: "#fee", border: "1px solid var(--danger-color)", color: "var(--danger-color)", padding: "1rem", borderRadius: "8px", marginBottom: "1rem", textAlign: "left", overflowWrap: "anywhere" }}>
          <strong>Alasan:</strong> {session.umkm_profile.rejection_reason || "Tidak dicantumkan."}
        </div>
        <p style={{ color: "var(--text-muted)", marginBottom: "2rem" }}>Hubungi Admin untuk informasi lebih lanjut.</p>
        <CardLinks href="/help-center" label="Ke Pusat Bantuan →" />
      </StatusCard>
    );
  }

  // Main registration form (for CUSTOMER role)
  return (
    <div style={{ minHeight: "100vh", background: "var(--bg-color)", padding: "2rem 1rem" }}>
      <div style={{ maxWidth: "800px", margin: "0 auto" }}>
        {/* Header */}
        <div style={{ marginBottom: "2rem" }}>
          <Link href="/mitra" style={{ color: "var(--primary-color)", textDecoration: "none", display: "inline-flex", alignItems: "center", marginBottom: "1rem" }}>
            ← Kembali
          </Link>
          <h1 style={{ fontSize: "32px", fontWeight: "700", color: "var(--text-main)", marginBottom: "0.5rem" }}>
            Daftar Sebagai UMKM Kuliner
          </h1>
          <p style={{ color: "var(--text-muted)", fontSize: "16px" }}>
            Kelola sisa makanan Anda dengan bertanggung jawab dan tingkatkan dampak sosial bisnis Anda.
          </p>
        </div>

        {/* Form Card */}
        <div style={{ background: "var(--card-bg)", padding: "2rem", borderRadius: "12px", boxShadow: "0 2px 8px rgba(0,0,0,0.1)" }}>
          {error && (
            <div style={{ background: "#fee", border: "1px solid var(--danger-color)", color: "var(--danger-color)", padding: "1rem", borderRadius: "8px", marginBottom: "1.5rem" }}>
              {error}
            </div>
          )}

          <form onSubmit={handleSubmit}>
            {/* Nama Bisnis */}
            <div style={{ marginBottom: "1.5rem" }}>
              <label style={{ display: "block", fontWeight: "600", color: "var(--text-main)", marginBottom: "0.5rem" }}>
                Nama Bisnis <span style={{ color: "var(--danger-color)" }}>*</span>
              </label>
              <input
                type="text"
                name="nama_bisnis"
                value={formData.nama_bisnis}
                onChange={handleChange}
                required
                style={{ width: "100%", padding: "0.75rem", border: "1px solid var(--border-color)", borderRadius: "8px", fontSize: "16px" }}
                placeholder="Contoh: Warung Makan Bu Yanti"
              />
            </div>

            {/* Jenis Bisnis */}
            <div style={{ marginBottom: "1.5rem" }}>
              <label style={{ display: "block", fontWeight: "600", color: "var(--text-main)", marginBottom: "0.5rem" }}>
                Jenis Bisnis <span style={{ color: "var(--danger-color)" }}>*</span>
              </label>
              <select
                name="jenis_bisnis"
                value={formData.jenis_bisnis}
                onChange={handleChange}
                required
                style={{ width: "100%", padding: "0.75rem", border: "1px solid var(--border-color)", borderRadius: "8px", fontSize: "16px" }}
              >
                <option value="">-- Pilih Jenis --</option>
                <option value="restoran">Restoran</option>
                <option value="cafe">Café</option>
                <option value="bakery">Bakery</option>
                <option value="katering">Katering</option>
                <option value="hotel">Hotel</option>
                <option value="warteg">Warteg</option>
                <option value="lainnya">Lainnya</option>
              </select>
            </div>

            {/* Alamat Operasional */}
            <div style={{ marginBottom: "1.5rem" }}>
              <label style={{ display: "block", fontWeight: "600", color: "var(--text-main)", marginBottom: "0.5rem" }}>
                Alamat Operasional <span style={{ color: "var(--danger-color)" }}>*</span>
              </label>
              <textarea
                name="alamat_operasional"
                value={formData.alamat_operasional}
                onChange={handleChange}
                required
                rows="3"
                style={{ width: "100%", padding: "0.75rem", border: "1px solid var(--border-color)", borderRadius: "8px", fontSize: "16px", resize: "vertical" }}
                placeholder="Alamat lengkap lokasi usaha"
              />
            </div>

            {/* Kota & Titik Lokasi (wajib, dipakai rekomendasi) */}
            <div style={{ marginBottom: "1.5rem" }}>
              <label htmlFor="city" style={{ display: "block", fontWeight: "600", color: "var(--text-main)", marginBottom: "0.5rem" }}>
                Kota <span style={{ color: "var(--danger-color)" }}>*</span>
              </label>
              <select
                id="city"
                name="city"
                value={formData.city}
                onChange={handleChange}
                required
                style={{ width: "100%", padding: "0.75rem", border: "1px solid var(--border-color)", borderRadius: "8px", fontSize: "16px" }}
              >
                <option value="">-- Pilih Kota --</option>
                {SUPPORTED_CITIES.map((c) => <option key={c} value={c}>{c}</option>)}
              </select>
            </div>
            <div style={{ marginBottom: "1.5rem" }}>
              <label style={{ display: "block", fontWeight: "600", color: "var(--text-main)", marginBottom: "0.5rem" }}>
                Titik Lokasi Toko <span style={{ color: "var(--danger-color)" }}>*</span>
              </label>
              <LocationPicker value={location} onChange={setLocation} onValidityChange={setCoordsValid} />
              <small style={{ color: "var(--text-muted)", fontSize: "14px" }}>Klik peta atau geser pin ke lokasi pickup toko.</small>
            </div>

            {/* Kontak Telepon & Estimasi Volume Sampah (2 kolom) */}
            <div style={{ display: "grid", gridTemplateColumns: "1fr 1fr", gap: "1rem", marginBottom: "1.5rem" }}>
              <div>
                <label style={{ display: "block", fontWeight: "600", color: "var(--text-main)", marginBottom: "0.5rem" }}>
                  Kontak Telepon <span style={{ color: "var(--danger-color)" }}>*</span>
                </label>
                <input
                  type="tel"
                  name="kontak_telepon"
                  value={formData.kontak_telepon}
                  onChange={handleChange}
                  required
                  style={{ width: "100%", padding: "0.75rem", border: "1px solid var(--border-color)", borderRadius: "8px", fontSize: "16px" }}
                  placeholder="081234567890"
                />
              </div>
              <div>
                <label style={{ display: "block", fontWeight: "600", color: "var(--text-main)", marginBottom: "0.5rem" }}>
                  Estimasi Volume Sampah/Hari <span style={{ color: "var(--danger-color)" }}>*</span>
                </label>
                <input
                  type="text"
                  name="estimasi_volume_sampah"
                  value={formData.estimasi_volume_sampah}
                  onChange={handleChange}
                  required
                  style={{ width: "100%", padding: "0.75rem", border: "1px solid var(--border-color)", borderRadius: "8px", fontSize: "16px" }}
                  placeholder="Contoh: 30 kg/hari"
                />
              </div>
            </div>

            {/* Jam Operasional */}
            <div style={{ marginBottom: "1.5rem" }}>
              <label style={{ display: "block", fontWeight: "600", color: "var(--text-main)", marginBottom: "0.5rem" }}>
                Jam Operasional <span style={{ color: "var(--danger-color)" }}>*</span>
              </label>
              <input
                type="text"
                name="jam_operasional"
                value={formData.jam_operasional}
                onChange={handleChange}
                required
                style={{ width: "100%", padding: "0.75rem", border: "1px solid var(--border-color)", borderRadius: "8px", fontSize: "16px" }}
                placeholder="Contoh: Senin-Minggu 08:00-22:00"
              />
            </div>

            {/* Dokumen Usaha */}
            <div style={{ marginBottom: "2rem" }}>
              <label style={{ display: "block", fontWeight: "600", color: "var(--text-main)", marginBottom: "0.5rem" }}>
                URL Dokumen Usaha <span style={{ color: "var(--text-muted)", fontWeight: "400" }}>(opsional)</span>
              </label>
              <input
                type="url"
                name="dokumen_url"
                value={formData.dokumen_url}
                onChange={handleChange}
                style={{ width: "100%", padding: "0.75rem", border: "1px solid var(--border-color)", borderRadius: "8px", fontSize: "16px" }}
                placeholder="https://drive.google.com/file/d/..."
              />
              <small style={{ color: "var(--text-muted)", fontSize: "14px" }}>Upload dokumen NIB/SIUP/izin usaha ke Google Drive/Dropbox dan paste link-nya</small>
            </div>

            {/* Info Callout */}
            <div style={{ marginBottom: "1.5rem", padding: "1rem", background: "var(--secondary-color)", borderRadius: "8px", border: "1px solid var(--primary-color)" }}>
              <p style={{ color: "var(--text-main)", fontSize: "14px", margin: 0 }}>
                <strong>Info:</strong> Aplikasi akan diverifikasi dalam 3-7 hari kerja. Pastikan data sudah benar.
              </p>
            </div>

            {/* Terms Checkbox */}
            <div style={{ marginBottom: "1.5rem" }}>
              <label style={{ display: "flex", alignItems: "flex-start", cursor: "pointer" }}>
                <input
                  type="checkbox"
                  checked={agreedToTerms}
                  onChange={(e) => setAgreedToTerms(e.target.checked)}
                  style={{ marginRight: "0.75rem", marginTop: "0.25rem", cursor: "pointer" }}
                />
                <span style={{ color: "var(--text-main)", fontSize: "14px" }}>
                  Saya menyetujui Syarat & Ketentuan serta Kebijakan Privasi SavePlate.
                </span>
              </label>
            </div>

            {/* Submit Button */}
            <button
              type="submit"
              disabled={loading || !agreedToTerms || !coordsValid}
              style={{
                width: "100%",
                padding: "1rem",
                background: (loading || !agreedToTerms || !coordsValid) ? "var(--text-muted)" : "var(--primary-color)",
                color: "white",
                border: "none",
                borderRadius: "8px",
                fontSize: "16px",
                fontWeight: "600",
                cursor: (loading || !agreedToTerms || !coordsValid) ? "not-allowed" : "pointer",
              }}
            >
              {loading ? "Mengirim..." : "Kirim Pendaftaran"}
            </button>
          </form>
        </div>
      </div>
    </div>
  );
}
