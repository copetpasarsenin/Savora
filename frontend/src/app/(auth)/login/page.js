"use client";

import { useState, useEffect } from 'react';
import { useRouter } from 'next/navigation';
import Link from 'next/link';
import { apiPost } from '@/lib/api';
import { setToken, setUser, getRedirectAfterLogin, isAuthenticated, getUser } from '@/lib/auth';
import { pathAfterLogin } from '@/lib/preferences';
import Button from '@/components/atoms/Button';
import Input from '@/components/atoms/Input';
import { useHydrated } from '@/lib/useHydrated';

export default function LoginPage() {
  const router = useRouter();
  const hydrated = useHydrated();
  const [formData, setFormData] = useState({
    email: '',
    password: '',
  });
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(false);
  const [showPassword, setShowPassword] = useState(false);
  const [showRegisteredBanner, setShowRegisteredBanner] = useState(false);

  useEffect(() => {
    if (isAuthenticated()) {
      const user = getUser();
      if (user?.role) {
        const redirectUrl = getRedirectAfterLogin(user.role);
        router.replace(redirectUrl);
      }
    }
  }, [router]);

  // F1: Cek query param registered=1 via window.location.search (CSR-safe, tanpa Suspense)
  useEffect(() => {
    let active = true;
    if (typeof window !== 'undefined') {
      const params = new URLSearchParams(window.location.search);
      if (params.get('registered') === '1') {
        queueMicrotask(() => {
          if (active) setShowRegisteredBanner(true);
        });
      }
    }
    return () => {
      active = false;
    };
  }, []);

  const handleChange = (e) => {
    const { name, value } = e.target;
    setFormData(prev => ({ ...prev, [name]: value }));
    setError('');
  };

  const handleSubmit = async (e) => {
    e.preventDefault();
    setError('');
    setLoading(true);

    if (!formData.email || !formData.password) {
      setError('Email dan password wajib diisi');
      setLoading(false);
      return;
    }

    try {
      const response = await apiPost('/auth/login', formData);

      if (response.success && response.data) {
        setToken(response.data.token);
        // FIX 1: Gabungkan verification_status ke user object untuk disimpan di localStorage
        setUser({
          ...response.data.user,
          verification_status: response.data.verification_status
        });

        // Pembeli yang belum pernah mengisi minat (onboarding p_u^init) diarahkan ke /akun/preferensi dulu.
        const redirectUrl = await pathAfterLogin(response.data.user?.role, getRedirectAfterLogin(response.data));
        router.push(redirectUrl);
      } else {
        setError(response.error?.message || 'Login gagal');
      }
    } catch (err) {
      setError(err.message || 'Terjadi kesalahan. Silakan coba lagi.');
    } finally {
      setLoading(false);
    }
  };

  return (
    <div style={{ minHeight: '100vh', backgroundColor: '#F7F8F9' }}>
      {/* Top Bar */}
      <div style={{ backgroundColor: '#FFFFFF', borderBottom: '1px solid #E5E7EB', padding: '12px 24px' }}>
        <div style={{ display: 'flex', alignItems: 'center', gap: '8px' }}>
          <img src="/images/saveplate-logo.png" alt="SavePlate Logo" style={{ width: '28px', height: '28px' }} />
          <span style={{ fontSize: '18px', fontWeight: 600, color: '#1B7A43' }}>SavePlate</span>
        </div>
      </div>

      {/* Main Content */}
      <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'center', minHeight: 'calc(100vh - 52px)', padding: '32px 16px' }}>
        <div style={{ width: '100%', maxWidth: '380px', backgroundColor: '#FFFFFF', borderRadius: '16px', padding: '32px', boxShadow: '0 2px 8px rgba(0,0,0,0.06)' }}>
          {/* Logo dalam kartu */}
          <div style={{ display: 'flex', alignItems: 'center', gap: '6px', marginBottom: '24px' }}>
            <img src="/images/saveplate-logo.png" alt="SavePlate Logo" style={{ width: '24px', height: '24px' }} />
            <span style={{ fontSize: '16px', fontWeight: 600, color: '#1B7A43' }}>SavePlate</span>
          </div>

          {/* Ilustrasi Maskot */}
          <div style={{ textAlign: 'center', marginBottom: '20px' }}>
            <img src="/images/maskot-masuk-akun.png" alt="Maskot SavePlate" style={{ width: '180px', height: 'auto', margin: '0 auto' }} />
          </div>

          {/* Header */}
          <div style={{ textAlign: 'center', marginBottom: '24px' }}>
            <h1 style={{ fontSize: '20px', fontWeight: 600, margin: '0 0 8px', color: '#1F2937' }}>Selamat Datang di SavePlate!</h1>
            <p style={{ fontSize: '12px', color: '#6B7280', margin: 0, lineHeight: '1.5' }}>Solusi cerdas untuk menyelamatkan makanan dan menghemat pengeluaran, kapan saja dan di mana saja</p>
          </div>

          {/* Success Banner (F1: registered=1) */}
          {showRegisteredBanner && (
            <div style={{ padding: '12px 16px', backgroundColor: '#D1FAE5', border: '1px solid #059669', borderRadius: '8px', marginBottom: '16px', fontSize: '14px', color: '#065F46' }}>
              Pendaftaran berhasil, silakan masuk.
            </div>
          )}

          {/* Error Banner */}
          {error && (
            <div style={{ padding: '12px 16px', backgroundColor: '#FEE2E2', border: '1px solid #FCA5A5', borderRadius: '8px', marginBottom: '20px', fontSize: '14px', color: '#991B1B' }}>
              {error}
            </div>
          )}

          {/* Form */}
          {/* method="post": lapis kedua bila form ter-submit native, kredensial tidak masuk URL. */}
          <form method="post" action="/login" onSubmit={handleSubmit}>
            {/* Email */}
            <div style={{ marginBottom: '16px' }}>
              <label style={labelStyle}>Email</label>
              <Input
                type="email"
                name="email"
                value={formData.email}
                onChange={handleChange}
                placeholder="email@contoh.com"
                disabled={loading}
                required
                style={{ height: '42px', borderRadius: '10px', border: '1px solid #E5E7EB' }}
              />
            </div>

            {/* Kata Sandi */}
            <div style={{ marginBottom: '24px' }}>
              <label style={labelStyle}>Kata Sandi</label>
              <div style={{ position: 'relative' }}>
                <Input
                  type={showPassword ? 'text' : 'password'}
                  name="password"
                  value={formData.password}
                  onChange={handleChange}
                  placeholder="••••••••"
                  disabled={loading}
                  required
                  style={{ height: '42px', borderRadius: '10px', border: '1px solid #E5E7EB', paddingRight: '40px' }}
                />
                <button
                  type="button"
                  onClick={() => setShowPassword(!showPassword)}
                  style={{ position: 'absolute', right: '12px', top: '50%', transform: 'translateY(-50%)', background: 'none', border: 'none', cursor: 'pointer', padding: '4px', display: 'flex', alignItems: 'center' }}
                  disabled={loading}
                >
                  {showPassword ? (
                    <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="#6B7280" strokeWidth="2">
                      <path d="M17.94 17.94A10.07 10.07 0 0 1 12 20c-7 0-11-8-11-8a18.45 18.45 0 0 1 5.06-5.94M9.9 4.24A9.12 9.12 0 0 1 12 4c7 0 11 8 11 8a18.5 18.5 0 0 1-2.16 3.19m-6.72-1.07a3 3 0 1 1-4.24-4.24" />
                      <line x1="1" y1="1" x2="23" y2="23" />
                    </svg>
                  ) : (
                    <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="#6B7280" strokeWidth="2">
                      <path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z" />
                      <circle cx="12" cy="12" r="3" />
                    </svg>
                  )}
                </button>
              </div>
            </div>

            {/* Tombol Masuk */}
            <Button
              type="submit"
              variant="primary"
              disabled={loading || !hydrated}
              style={{ width: '100%', height: '44px', borderRadius: '9999px', fontSize: '14px', fontWeight: 600, backgroundColor: '#1B7A43', marginBottom: '12px' }}
            >
              {loading ? 'Memproses...' : 'Masuk'}
            </Button>

            {/* Tombol Daftar (Outline) */}
            <Link href="/register" style={{ textDecoration: 'none', display: 'block' }}>
              <Button
                type="button"
                disabled={loading}
                style={{ width: '100%', height: '44px', borderRadius: '9999px', fontSize: '14px', fontWeight: 600, backgroundColor: '#FFFFFF', border: '2px solid #1B7A43', color: '#1B7A43' }}
              >
                Saya baru, daftar sekarang!
              </Button>
            </Link>
          </form>
        </div>
      </div>
    </div>
  );
}

const labelStyle = { display: 'block', fontSize: '14px', fontWeight: 600, marginBottom: '6px', color: '#1F2937', textAlign: 'left' };
