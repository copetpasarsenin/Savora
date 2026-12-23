import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync, readFileSync } from 'node:fs';
import nextConfig from '../next.config.mjs';
import { listingStatusBadge } from '../src/lib/adminListing.js';
import { BUSINESS_TYPES } from '../src/lib/constants.js';

const readGo = (file) => readFileSync(new URL(`../../backend/models/${file}`, import.meta.url), 'utf8');

test('alamat Admin lama dialihkan sementara ke halaman penggantinya', async () => {
  const redirects = await nextConfig.redirects();
  assert.deepEqual(Object.fromEntries(redirects.map((r) => [r.source, r.destination])), {
    '/admin/verifikasi-umkm': '/admin/verifikasi',
    '/admin/listings': '/admin/moderasi-listing',
    '/admin/moderasi': '/admin/customers',
  });
  for (const r of redirects) {
    assert.equal(r.permanent, false, r.source);
    assert.ok(existsSync(new URL(`../src/app${r.destination}/page.js`, import.meta.url)), r.destination);
  }
});

test('setiap status listing backend tampil dengan nama dan warna sendiri', () => {
  const statuses = [...readGo('product.go').matchAll(/ProductStatus\w+\s*=\s*"([^"]+)"/g)].map((m) => m[1]);
  assert.ok(statuses.length >= 5);
  const badges = statuses.map(listingStatusBadge);
  assert.deepEqual(badges.map((b) => b.label), statuses);
  assert.equal(new Set(badges.map((b) => b.type)).size, statuses.length);
  assert.equal(listingStatusBadge('Aktif').type, 'success');
  assert.equal(listingStatusBadge('Suspended').type, 'critical');
});

test('type badge listing dikenal Badge.js', () => {
  const src = readFileSync(new URL('../src/components/atoms/Badge.js', import.meta.url), 'utf8');
  const known = [...src.matchAll(/^\s+(\w+): \{ bg:/gm)].map((m) => m[1]);
  for (const status of ['Aktif', 'Habis', 'Kedaluwarsa', 'Limbah', 'Suspended', 'Lainnya']) {
    assert.ok(known.includes(listingStatusBadge(status).type), status);
  }
});

test('status listing tak dikenal atau kosong tidak disamarkan menjadi Suspended', () => {
  assert.deepEqual(listingStatusBadge('Arsip'), { label: 'Arsip', type: 'default' });
  assert.deepEqual(listingStatusBadge(''), { label: '-', type: 'default' });
  assert.deepEqual(listingStatusBadge(undefined), { label: '-', type: 'default' });
  assert.equal(listingStatusBadge('constructor').type, 'default');
});

test('jenis bisnis sama dengan ValidJenisBisnis di backend/models/umkm.go', () => {
  const body = readGo('umkm.go').match(/ValidJenisBisnis\s*=\s*\[\]string\{([^}]*)\}/)[1];
  const valid = [...body.matchAll(/"([^"]*)"/g)].map((m) => m[1]);
  assert.deepEqual(BUSINESS_TYPES.map((b) => b.value).sort(), valid.sort());
  for (const b of BUSINESS_TYPES) assert.ok(b.label, b.value);
});
