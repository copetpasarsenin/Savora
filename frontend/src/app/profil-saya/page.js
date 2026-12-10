"use client";

import { useState, useEffect } from 'react';
import { useAuthGuard } from '@/lib/useAuthGuard';
import { getUser } from '@/lib/auth';
import { apiGet, apiFetch } from '@/lib/api';
import { SUPPORTED_CITIES } from '@/lib/constants';
import SavePlateNavbar from '@/components/navbar/SavePlateNavbar';

/**
 * F4: Halaman /profil-saya — Profil untuk semua role (milik Alia)
 * Guard: useAuthGuard tanpa allowedRoles (cuma cek authenticated)
 * Data: dari saveplate_user (localStorage) dengan optional fetch /api/me untuk data segar
 */

// Helper: role label ramah user (case-insensitive input)
function getRoleLabel(role) {
  const normalized = String(role || '').toUpperCase();
  switch (normalized) {
    case 'CUSTOMER':
      return 'Customer';
    case 'UMKM':
      return 'UMKM';
    case 'ADMIN':
      return 'Admin';
    default:
      return 'Pengguna';
  }
}

// Helper: format tanggal bergabung (ISO → "5 Januari 2026")
function formatJoinDate(isoDate) {
  if (!isoDate) return 'Tidak tersedia';

  try {
    const date = new Date(isoDate);
    const months = [
      'Januari', 'Februari', 'Maret', 'April', 'Mei', 'Juni',
      'Juli', 'Agustus', 'September', 'Oktober', 'November', 'Desember'
    ];

    const day = date.getDate();
    const month = months[date.getMonth()];
    const year = date.getFullYear();

    return `${day} ${month} ${year}`;
  } catch (err) {
    return 'Tidak tersedia';
  }
}

// Helper: avatar inisial (name → email → "?")
function getInitials(name, email) {
  if (name && name.trim()) {
    const parts = name.trim().split(/\s+/);
    if (parts.length >= 2) {
      return (parts[0][0] + parts[parts.length - 1][0]).toUpperCase();
    }
    return name[0].toUpperCase();
  }

  if (email && email.trim()) {
    return email[0].toUpperCase();
  }

  return '?';
}

export default function ProfilSayaPage() {
  const { loading: authLoading } = useAuthGuard([], {}); // Guest → /login; semua role login boleh

  const [userData, setUserData] = useState(null);
  const [dataLoading, setDataLoading] = useState(true);
  const [fetchError, setFetchError] = useState('');
  const [city, setCity] = useState('');
  const [cityStatus, setCityStatus] = useState({ saving: false, error: '', saved: false });

  async function saveCity() {
    setCityStatus({ saving: true, error: '', saved: false });
    try {
      await apiFetch('/me', { method: 'PATCH', body: { city } });
      setCityStatus({ saving: false, error: '', saved: true });
    } catch (err) {
      setCityStatus({ saving: false, error: err.message, saved: false });
    }
  }

  useEffect(() => {
    const loadUserData = async () => {
      // 1. Ambil dari localStorage dulu (saveplate_user)
      const localUser = getUser();

      if (!localUser) {
        setFetchError('Data pengguna tidak ditemukan. Silakan login ulang.');
        setDataLoading(false);
        return;
      }

      // Set data awal dari localStorage
      setUserData(localUser);

      // 2. Coba fetch dari /api/me untuk data segar (optional, fallback ke localUser)
      try {
        const response = await apiGet('/me');
        if (response.success && response.data?.user) {
          setUserData(response.data.user);
          setCity(response.data.customer_profile?.city || '');
        }
        // Jika gagal fetch, tetap pakai localUser (tidak masalah)
      } catch (err) {
        console.log('Failed to fetch fresh data, using localStorage:', err);
        // Tetap pakai localUser dari localStorage (sudah di-set di atas)
      } finally {
        setDataLoading(false);
      }
    };

    if (!authLoading) {
      loadUserData();
    }
  }, [authLoading]);

  // Loading state
  if (authLoading || dataLoading) {
    return (
      <div style={{ minHeight: '100vh', backgroundColor: '#F9FAFB' }}>
        <SavePlateNavbar />
        <div style={{
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'center',
          minHeight: 'calc(100vh - 64px)',
          fontSize: '14px',
          color: '#6B7280'
        }}>
          Memuat data...
        </div>
      </div>
    );
  }

  // Error state
  if (fetchError || !userData) {
    return (
      <div style={{ minHeight: '100vh', backgroundColor: '#F9FAFB' }}>
        <SavePlateNavbar />
        <div style={{
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'center',
          minHeight: 'calc(100vh - 64px)',
          flexDirection: 'column',
          gap: '12px'
        }}>
          <div style={{ fontSize: '14px', color: '#DC2626', fontWeight: 500 }}>
            {fetchError || 'Data tidak ditemukan'}
          </div>
        </div>
      </div>
    );
  }

  const initials = getInitials(userData.name, userData.email);
  const roleLabel = getRoleLabel(userData.role);
  const joinDate = formatJoinDate(userData.created_at);

  return (
    <div style={{ minHeight: '100vh', backgroundColor: '#F9FAFB' }}>
      <SavePlateNavbar />

      {/* Main Content */}
      <div style={{
        maxWidth: '680px',
        margin: '0 auto',
        padding: '32px 16px'
      }}>
        {/* Header */}
        <div style={{ marginBottom: '24px' }}>
          <h1 style={{
            fontSize: '24px',
            fontWeight: 700,
            color: '#111827',
            margin: '0 0 6px'
          }}>
            Profil Saya
          </h1>
          <p style={{
            fontSize: '14px',
            color: '#6B7280',
            margin: 0
          }}>
            Informasi profil dan pengaturan akun Anda
          </p>
        </div>

        {/* Kartu Profil */}
        <div style={{
          backgroundColor: '#FFFFFF',
          border: '1px solid #E5E7EB',
          borderRadius: '12px',
          padding: '24px',
          marginBottom: '20px'
        }}>
          {/* Avatar & Nama */}
          <div style={{
            display: 'flex',
            alignItems: 'center',
            gap: '16px',
            marginBottom: '24px'
          }}>
            {/* Avatar Inisial Besar */}
            <div style={{
              width: '80px',
              height: '80px',
              borderRadius: '50%',
              backgroundColor: '#1B7A43',
              color: '#FFFFFF',
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'center',
              fontSize: '28px',
              fontWeight: 700,
              flexShrink: 0
            }}>
              {initials}
            </div>

            {/* Nama & Role */}
            <div style={{ flex: 1 }}>
              <h2 style={{
                fontSize: '20px',
                fontWeight: 600,
                color: '#111827',
                margin: '0 0 4px'
              }}>
                {userData.name || 'Nama tidak tersedia'}
              </h2>
              <div style={{
                display: 'inline-block',
                padding: '4px 12px',
                backgroundColor: '#D1FAE5',
                color: '#065F46',
                fontSize: '12px',
                fontWeight: 600,
                borderRadius: '12px'
              }}>
                {roleLabel}
              </div>
            </div>
          </div>

          {/* Informasi Detail */}
          <div style={{
            display: 'flex',
            flexDirection: 'column',
            gap: '16px'
          }}>
            {/* Email */}
            <div>
              <div style={{
                fontSize: '12px',
                fontWeight: 600,
                color: '#6B7280',
                marginBottom: '4px',
                textTransform: 'uppercase',
                letterSpacing: '0.5px'
              }}>
                Email
              </div>
              <div style={{
                fontSize: '14px',
                color: '#111827',
                fontWeight: 500
              }}>
                {userData.email || 'Tidak tersedia'}
              </div>
            </div>

            {/* Kota (khusus pembeli, opsional) */}
            {userData.role === 'CUSTOMER' && (
              <div>
                <label htmlFor="customer-city" style={{ display: 'block', fontSize: '12px', fontWeight: 600, color: '#6B7280', marginBottom: '4px', textTransform: 'uppercase', letterSpacing: '0.5px' }}>
                  Kota (opsional)
                </label>
                <div style={{ display: 'flex', gap: '8px', alignItems: 'center' }}>
                  <select
                    id="customer-city"
                    value={city}
                    onChange={(e) => { setCity(e.target.value); setCityStatus({ saving: false, error: '', saved: false }); }}
                    style={{ flex: 1, padding: '8px 10px', borderRadius: '8px', border: '1px solid #D1D5DB', fontSize: '14px' }}
                  >
                    {/* shortcut: backend belum bisa mengosongkan kota (city kosong diabaikan), jadi pilihan kosong hanya untuk akun yang belum memilih */}
                    <option value="" disabled={Boolean(city)}>Pilih kota</option>
                    {SUPPORTED_CITIES.map((c) => <option key={c} value={c}>{c}</option>)}
                  </select>
                  <button
                    type="button"
                    onClick={saveCity}
                    disabled={!city || cityStatus.saving}
                    style={{ padding: '8px 14px', border: 'none', borderRadius: '8px', backgroundColor: '#1B7A43', color: '#FFFFFF', fontSize: '13px', fontWeight: 600, cursor: 'pointer', opacity: (!city || cityStatus.saving) ? 0.5 : 1 }}
                  >
                    {cityStatus.saving ? 'Menyimpan...' : 'Simpan'}
                  </button>
                </div>
                <div aria-live="polite" style={{ fontSize: '12px', marginTop: '4px' }}>
                  {cityStatus.error && <span style={{ color: '#B91C1C' }}>{cityStatus.error}</span>}
                  {cityStatus.saved && <span style={{ color: '#047857' }}>Kota tersimpan.</span>}
                </div>
              </div>
            )}

            {/* Tanggal Bergabung */}
            <div>
              <div style={{
                fontSize: '12px',
                fontWeight: 600,
                color: '#6B7280',
                marginBottom: '4px',
                textTransform: 'uppercase',
                letterSpacing: '0.5px'
              }}>
                Bergabung Sejak
              </div>
              <div style={{
                fontSize: '14px',
                color: '#111827',
                fontWeight: 500
              }}>
                {joinDate}
              </div>
            </div>
          </div>
        </div>

        {/* Kartu Reward (Soon) */}
        <div style={{
          backgroundColor: '#FFFFFF',
          border: '1px solid #E5E7EB',
          borderRadius: '12px',
          padding: '24px',
          position: 'relative'
        }}>
          {/* Badge "Soon" */}
          <div style={{
            position: 'absolute',
            top: '16px',
            right: '16px',
            padding: '4px 10px',
            backgroundColor: '#FEF3C7',
            color: '#92400E',
            fontSize: '11px',
            fontWeight: 700,
            borderRadius: '12px',
            textTransform: 'uppercase',
            letterSpacing: '0.5px'
          }}>
            Segera Hadir
          </div>

          <h3 style={{
            fontSize: '18px',
            fontWeight: 600,
            color: '#111827',
            margin: '0 0 8px'
          }}>
            Reward & Badge
          </h3>
          <p style={{
            fontSize: '14px',
            color: '#6B7280',
            margin: 0,
            lineHeight: '1.5'
          }}>
            Kumpulkan poin dari setiap transaksi dan dapatkan badge eksklusif sebagai penghargaan kontribusi Anda dalam mengurangi food waste.
          </p>
        </div>
      </div>
    </div>
  );
}
