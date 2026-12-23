import { test } from 'node:test';
import assert from 'node:assert/strict';
import { normalizeAdminUmkm } from '../src/lib/adminUmkm.js';

// Bentuk baris GET /admin/umkm (models.UMKMProfile + kolom users).
const row = {
  id: 37, user_id: 263, nama_bisnis: 'Warteg Bahari', jenis_bisnis: 'warteg', alamat_operasional: 'Jl. Sarijadi 1',
  kontak_telepon: '0812', dokumen_url: 'https://contoh.test/nib.pdf', verification_status: 'PENDING',
  user_name: 'Bu Sri', user_email: 'sri@contoh.test', user_status: 'SUSPENDED', user_created_at: '2026-12-01T00:00:00Z',
};

test('field API dipetakan ke nama yang dibaca halaman Admin', () => {
  const got = normalizeAdminUmkm(row);
  assert.equal(got.business_name, 'Warteg Bahari');
  assert.equal(got.category, 'warteg');
  assert.equal(got.address, 'Jl. Sarijadi 1');
  assert.equal(got.phone, '0812');
  assert.equal(got.email, 'sri@contoh.test');
  assert.equal(got.status, 'SUSPENDED');
  assert.equal(got.document_url, 'https://contoh.test/nib.pdf');
});

test('field asli tetap ada dan objek sumber tidak berubah', () => {
  const before = structuredClone(row);
  const got = normalizeAdminUmkm(row);
  assert.deepEqual(row, before);
  for (const key of Object.keys(row)) assert.equal(got[key], row[key], key);
});

test('profil tanpa isian memakai nilai cadangan', () => {
  const got = normalizeAdminUmkm({ id: 1, nama_bisnis: '', user_name: 'Bu Sri', dokumen_url: '' });
  assert.equal(got.business_name, 'Bu Sri');
  assert.equal(got.status, 'ACTIVE');
  for (const key of ['category', 'address', 'phone', 'email', 'document_url']) assert.equal(got[key], '', key);
  assert.equal(normalizeAdminUmkm({ id: 2 }).business_name, '-');
});
