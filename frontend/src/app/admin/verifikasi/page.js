'use client';

import { useState, useEffect } from 'react';
import { useRouter } from 'next/navigation';
import Link from 'next/link';
import Badge from '../../../components/atoms/Badge';
import { apiGet, apiPatch } from '@/lib/api';
import { isAdmin } from '@/lib/auth';
import { normalizeAdminUmkm } from '@/lib/adminUmkm';

export default function VerifikasiPage() {
  const router = useRouter();

  useEffect(() => {
    if (!isAdmin()) {
      router.push('/login');
      return;
    }
  }, [router]);
  const [umkmList, setUmkmList] = useState([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState(null);

  // Dialog states
  const [showDialog, setShowDialog] = useState(false);
  const [dialogType, setDialogType] = useState(''); // 'approve' | 'reject' | 'view'
  const [selectedItem, setSelectedItem] = useState(null);
  const [note, setNote] = useState('');
  const [submitting, setSubmitting] = useState(false);

  // Badge counts
  const [umkmPendingCount, setUmkmPendingCount] = useState(0);

  // Utility functions
  const formatDate = (dateString) => {
    if (!dateString) return '-';
    const date = new Date(dateString);
    return date.toLocaleDateString('id-ID', {
      day: '2-digit',
      month: 'short',
      year: 'numeric'
    });
  };

  // Fetch UMKM list
  const fetchUMKMList = async () => {
    try {
      const result = await apiGet('/admin/umkm?status=PENDING');
      if (result.success) {
        setUmkmList((result.data.umkm_list || []).map(normalizeAdminUmkm));
        setUmkmPendingCount(result.data.total || 0);
      }
    } catch (err) {
      console.error('Error fetching UMKM:', err);
      setError(err.message);
    }
  };

  // Fetch data on mount
  useEffect(() => {
    const fetchData = async () => {
      setLoading(true);
      setError(null);
      try {
        await fetchUMKMList();
      } catch (err) {
        setError('Gagal memuat data verifikasi');
      } finally {
        setLoading(false);
      }
    };

    fetchData();
  }, []);

  // Handle verify action
  const handleVerifyAction = async () => {
    if (!note.trim()) {
      alert('Catatan wajib diisi');
      return;
    }

    setSubmitting(true);
    try {
      const endpoint = `/admin/umkm/${selectedItem.id}/verification`;
      const status = dialogType === 'approve' ? 'APPROVED' : 'REJECTED';

      await apiPatch(endpoint, { status, note: note.trim() });
      await fetchUMKMList();

      // Close dialog and reset
      setShowDialog(false);
      setSelectedItem(null);
      setNote('');
      setDialogType('');

      alert(`Berhasil ${status === 'APPROVED' ? 'menyetujui' : 'menolak'} UMKM`);
    } catch (err) {
      console.error('Error verifying:', err);
      alert(err.message);
    } finally {
      setSubmitting(false);
    }
  };

  // Handle open dialog
  const openDialog = (type, item) => {
    setDialogType(type);
    setSelectedItem(item);
    setNote('');
    setShowDialog(true);
  };

  // Handle close dialog
  const closeDialog = () => {
    setShowDialog(false);
    setSelectedItem(null);
    setNote('');
    setDialogType('');
  };

  // Loading state
  if (loading) {
    return (
      <div style={{ padding: '2rem', textAlign: 'center' }}>
        <p style={{ color: 'var(--text-muted)' }}>Memuat data verifikasi...</p>
      </div>
    );
  }

  // Error state
  if (error && umkmList.length === 0) {
    return (
      <div style={{ padding: '2rem', textAlign: 'center' }}>
        <p style={{ color: 'var(--danger-color)', marginBottom: '1rem' }}>{error}</p>
        <button
          onClick={() => window.location.reload()}
          style={{
            padding: '0.5rem 1rem',
            backgroundColor: 'var(--primary-color)',
            color: 'white',
            border: 'none',
            borderRadius: '8px',
            cursor: 'pointer'
          }}
        >
          Coba Lagi
        </button>
      </div>
    );
  }

  return (
    <>
      {/* Header */}
      <div style={{ marginBottom: '2rem', display: 'flex', alignItems: 'center', justifyContent: 'space-between', flexWrap: 'wrap', gap: '1rem' }}>
        <div>
          <h1 style={{
            fontSize: '1.875rem',
            fontWeight: '700',
            color: 'var(--text-main)',
            marginBottom: '0.5rem'
          }}>
            Verifikasi UMKM
          </h1>
          <p style={{ color: 'var(--text-muted)', fontSize: '0.875rem' }}>
            Tinjau dan verifikasi pendaftaran UMKM yang menunggu persetujuan
          </p>
        </div>
        {umkmPendingCount > 0 && (
          <Badge variant="danger" size="sm">{umkmPendingCount} Menunggu</Badge>
        )}
      </div>

      {/* Content */}
      <div style={{ backgroundColor: 'var(--card-bg)', borderRadius: '12px', border: '1px solid var(--border-color)', overflow: 'hidden' }}>
        {umkmList.length === 0 ? (
          <div style={{ padding: '3rem', textAlign: 'center' }}>
            <p style={{ color: 'var(--text-muted)', marginBottom: '0.5rem' }}>Tidak ada UMKM yang menunggu verifikasi</p>
            <p style={{ color: 'var(--text-muted)', fontSize: '0.875rem' }}>Semua pendaftaran UMKM telah diproses</p>
          </div>
        ) : (
          <div style={{ overflowX: 'auto' }}>
            <table style={{ width: '100%', borderCollapse: 'collapse' }}>
              <thead>
                <tr style={{ backgroundColor: 'var(--secondary-color)', borderBottom: '2px solid var(--border-color)' }}>
                  <th style={{ padding: '1rem', textAlign: 'left', fontWeight: '600', color: 'var(--text-main)', fontSize: '0.875rem' }}>Nama Bisnis</th>
                  <th style={{ padding: '1rem', textAlign: 'left', fontWeight: '600', color: 'var(--text-main)', fontSize: '0.875rem' }}>Kategori</th>
                  <th style={{ padding: '1rem', textAlign: 'left', fontWeight: '600', color: 'var(--text-main)', fontSize: '0.875rem' }}>Alamat</th>
                  <th style={{ padding: '1rem', textAlign: 'left', fontWeight: '600', color: 'var(--text-main)', fontSize: '0.875rem' }}>Tanggal Daftar</th>
                  <th style={{ padding: '1rem', textAlign: 'center', fontWeight: '600', color: 'var(--text-main)', fontSize: '0.875rem' }}>Aksi</th>
                </tr>
              </thead>
              <tbody>
                {umkmList.map((umkm) => (
                  <tr key={umkm.id} style={{ borderBottom: '1px solid var(--border-color)' }}>
                    <td style={{ padding: '1rem' }}>
                      <div style={{ fontWeight: '600', color: 'var(--text-main)', marginBottom: '0.25rem' }}>{umkm.business_name || '-'}</div>
                      <div style={{ fontSize: '0.75rem', color: 'var(--text-muted)' }}>{umkm.user_email || '-'}</div>
                    </td>
                    <td style={{ padding: '1rem', color: 'var(--text-main)' }}>{umkm.category || '-'}</td>
                    <td style={{ padding: '1rem', color: 'var(--text-main)', maxWidth: '200px', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                      {umkm.address || '-'}
                    </td>
                    <td style={{ padding: '1rem', color: 'var(--text-muted)', fontSize: '0.875rem' }}>{formatDate(umkm.user_created_at || umkm.created_at)}</td>
                    <td style={{ padding: '1rem' }}>
                      <div style={{ display: 'flex', gap: '0.5rem', justifyContent: 'center', flexWrap: 'wrap' }}>
                        <button
                          onClick={() => openDialog('view', umkm)}
                          style={{
                            padding: '0.5rem 0.75rem',
                            backgroundColor: 'var(--secondary-color)',
                            color: 'var(--primary-color)',
                            border: 'none',
                            borderRadius: '6px',
                            cursor: 'pointer',
                            fontSize: '0.8125rem',
                            fontWeight: '600'
                          }}
                        >
                          Lihat
                        </button>
                        <button
                          onClick={() => openDialog('approve', umkm)}
                          style={{
                            padding: '0.5rem 0.75rem',
                            backgroundColor: 'var(--success-color)',
                            color: 'white',
                            border: 'none',
                            borderRadius: '6px',
                            cursor: 'pointer',
                            fontSize: '0.8125rem',
                            fontWeight: '600'
                          }}
                        >
                          Setujui
                        </button>
                        <button
                          onClick={() => openDialog('reject', umkm)}
                          style={{
                            padding: '0.5rem 0.75rem',
                            backgroundColor: 'var(--danger-color)',
                            color: 'white',
                            border: 'none',
                            borderRadius: '6px',
                            cursor: 'pointer',
                            fontSize: '0.8125rem',
                            fontWeight: '600'
                          }}
                        >
                          Tolak
                        </button>
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>

      {/* Dialog */}
      {showDialog && (
        <div style={{
          position: 'fixed',
          top: 0,
          left: 0,
          right: 0,
          bottom: 0,
          backgroundColor: 'rgba(0, 0, 0, 0.5)',
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'center',
          zIndex: 9999,
          backdropFilter: 'blur(4px)'
        }}>
          <div style={{
            backgroundColor: 'var(--card-bg)',
            borderRadius: '12px',
            padding: '2rem',
            maxWidth: '500px',
            width: '90%',
            maxHeight: '80vh',
            overflowY: 'auto',
            boxShadow: '0 20px 25px -5px rgba(0, 0, 0, 0.1), 0 10px 10px -5px rgba(0, 0, 0, 0.04)'
          }}>
            {dialogType === 'view' && selectedItem && (
              <>
                <h2 style={{ fontSize: '1.25rem', fontWeight: '700', color: 'var(--text-main)', marginBottom: '1.5rem' }}>
                  Detail UMKM
                </h2>
                <div style={{ marginBottom: '1rem' }}>
                  <label style={{ display: 'block', fontSize: '0.875rem', fontWeight: '600', color: 'var(--text-main)', marginBottom: '0.5rem' }}>
                    Nama Bisnis
                  </label>
                  <p style={{ color: 'var(--text-main)' }}>{selectedItem.business_name}</p>
                </div>
                <div style={{ marginBottom: '1rem' }}>
                  <label style={{ display: 'block', fontSize: '0.875rem', fontWeight: '600', color: 'var(--text-main)', marginBottom: '0.5rem' }}>
                    Kategori
                  </label>
                  <p style={{ color: 'var(--text-main)' }}>{selectedItem.category || '-'}</p>
                </div>
                <div style={{ marginBottom: '1rem' }}>
                  <label style={{ display: 'block', fontSize: '0.875rem', fontWeight: '600', color: 'var(--text-main)', marginBottom: '0.5rem' }}>Alamat</label>
                  <p style={{ color: 'var(--text-main)' }}>{selectedItem.address || '-'}</p>
                </div>
                {selectedItem.phone && (
                  <div style={{ marginBottom: '1rem' }}>
                    <label style={{ display: 'block', fontSize: '0.875rem', fontWeight: '600', color: 'var(--text-main)', marginBottom: '0.5rem' }}>Telepon</label>
                    <p style={{ color: 'var(--text-main)' }}>{selectedItem.phone}</p>
                  </div>
                )}
                {selectedItem.document_url && (
                  <div style={{ marginBottom: '1rem' }}>
                    <label style={{ display: 'block', fontSize: '0.875rem', fontWeight: '600', color: 'var(--text-main)', marginBottom: '0.5rem' }}>Dokumen</label>
                    <a href={selectedItem.document_url} target="_blank" rel="noopener noreferrer" style={{ color: 'var(--primary-color)', textDecoration: 'underline' }}>
                      Lihat Dokumen
                    </a>
                  </div>
                )}
                <div style={{ display: 'flex', gap: '0.75rem', marginTop: '2rem' }}>
                  <button
                    onClick={closeDialog}
                    style={{
                      flex: 1,
                      padding: '0.75rem',
                      backgroundColor: 'var(--border-color)',
                      color: 'var(--text-main)',
                      border: 'none',
                      borderRadius: '8px',
                      cursor: 'pointer',
                      fontWeight: '600'
                    }}
                  >
                    Tutup
                  </button>
                </div>
              </>
            )}

            {(dialogType === 'approve' || dialogType === 'reject') && selectedItem && (
              <>
                <h2 style={{ fontSize: '1.25rem', fontWeight: '700', color: 'var(--text-main)', marginBottom: '1.5rem' }}>
                  {dialogType === 'approve' ? 'Setujui' : 'Tolak'} UMKM
                </h2>
                <div style={{ marginBottom: '1.5rem', padding: '1rem', backgroundColor: 'var(--secondary-color)', borderRadius: '8px' }}>
                  <p style={{ fontWeight: '600', color: 'var(--text-main)' }}>
                    {selectedItem.business_name}
                  </p>
                  <p style={{ fontSize: '0.875rem', color: 'var(--text-muted)', marginTop: '0.25rem' }}>
                    {selectedItem.user_email}
                  </p>
                </div>
                <div style={{ marginBottom: '1.5rem' }}>
                  <label style={{ display: 'block', fontSize: '0.875rem', fontWeight: '600', color: 'var(--text-main)', marginBottom: '0.5rem' }}>
                    Catatan <span style={{ color: 'var(--danger-color)' }}>*</span>
                  </label>
                  <textarea
                    value={note}
                    onChange={(e) => setNote(e.target.value)}
                    placeholder={`Berikan catatan ${dialogType === 'approve' ? 'persetujuan' : 'penolakan'}...`}
                    rows={4}
                    style={{
                      width: '100%',
                      padding: '0.75rem',
                      border: '1px solid var(--border-color)',
                      borderRadius: '8px',
                      fontSize: '0.875rem',
                      fontFamily: 'inherit',
                      resize: 'vertical',
                      boxSizing: 'border-box'
                    }}
                  />
                  <p style={{ fontSize: '0.75rem', color: 'var(--text-muted)', marginTop: '0.5rem' }}>
                    Catatan wajib diisi dan akan dikirimkan ke UMKM
                  </p>
                </div>
                <div style={{ display: 'flex', gap: '0.75rem' }}>
                  <button
                    onClick={closeDialog}
                    disabled={submitting}
                    style={{
                      flex: 1,
                      padding: '0.75rem',
                      backgroundColor: 'var(--border-color)',
                      color: 'var(--text-main)',
                      border: 'none',
                      borderRadius: '8px',
                      cursor: submitting ? 'not-allowed' : 'pointer',
                      fontWeight: '600',
                      opacity: submitting ? 0.6 : 1
                    }}
                  >
                    Batal
                  </button>
                  <button
                    onClick={handleVerifyAction}
                    disabled={submitting || !note.trim()}
                    style={{
                      flex: 1,
                      padding: '0.75rem',
                      backgroundColor: dialogType === 'approve' ? 'var(--success-color)' : 'var(--danger-color)',
                      color: 'white',
                      border: 'none',
                      borderRadius: '8px',
                      cursor: (submitting || !note.trim()) ? 'not-allowed' : 'pointer',
                      fontWeight: '600',
                      opacity: (submitting || !note.trim()) ? 0.6 : 1
                    }}
                  >
                    {submitting ? 'Memproses...' : (dialogType === 'approve' ? 'Setujui' : 'Tolak')}
                  </button>
                </div>
              </>
            )}
          </div>
        </div>
      )}
    </>
  );
}
