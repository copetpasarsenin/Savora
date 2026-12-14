// Pengambil screenshot bukti KSI (BP-01, BP-05, BP-07). Hanya localhost.
// Pakai: node ambil_screenshot.cjs <before|after|before2|after2> <sha256-binary-api>
//   before : API versi asli  -> hanya bukti D sebelum fix (file 07)
//   after  : API versi fix   -> semua bukti lain
//   before2/after2 : bukti tambahan per test case fitur D (file 13-16), hanya API, tanpa frontend
// Browser: Google Chrome terpasang, profil sementara (BUKAN profil Chrome milik pengguna).
const fs = require('fs');
const path = require('path');
// PW_CORE: path playwright-core lain bila frontend/node_modules belum terpasang di checkout ini
const { chromium } = require(process.env.PW_CORE || path.resolve(__dirname, '../../frontend/node_modules/playwright-core'));

const FE = 'http://127.0.0.1:3900';
const API = 'http://127.0.0.1:3901/api';
const OUT = path.join(__dirname, 'screenshots');
const phase = process.argv[2];
const sha = (process.argv[3] || '').slice(0, 12);
if (!['before', 'after', 'before2', 'after2'].includes(phase)) throw new Error('arg1 harus before|after|before2|after2');
fs.mkdirSync(OUT, { recursive: true });

const VERSI = phase.startsWith('before') ? `SEBELUM fix (binary ${sha})` : `SESUDAH fix (binary ${sha})`;
const esc = (s) => String(s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
const SEED_PW = new Set(['umkm123', 'admin123']);

// Kirim request dari dalam halaman aplikasi (origin http://127.0.0.1:3900), rekam apa adanya.
async function rekam(page, { method = 'GET', url, body, token }) {
  assertLocal(url);
  const headers = { Accept: 'application/json' };
  if (body !== undefined) headers['Content-Type'] = 'application/json';
  if (token) headers.Authorization = 'Bearer ' + token;
  const t0 = Date.now();
  const res = await page.evaluate(async ({ method, url, body, headers }) => {
    const r = await fetch(url, { method, headers, body: body === undefined ? undefined : JSON.stringify(body) });
    return { status: r.status, statusText: r.statusText, text: await r.text() };
  }, { method, url, body, headers });
  const shownHeaders = { ...headers };
  if (shownHeaders.Authorization) shownHeaders.Authorization = 'Bearer ***(disamarkan)***';
  let shownBody = body === undefined ? undefined : JSON.parse(JSON.stringify(body));
  if (shownBody && SEED_PW.has(shownBody.password)) shownBody.password = '***';
  return { method, url, headers: shownHeaders, body: shownBody, ms: Date.now() - t0, ...res };
}

function assertLocal(u) {
  if (!/^http:\/\/127\.0\.0\.1:(3900|3901)\//.test(u)) throw new Error('bukan localhost: ' + u);
}

function ringkas(text, max = 520) {
  return text.length > max ? text.slice(0, max) + ' …(dipotong)' : text;
}

// Halaman bukti: render rekaman request/response NYATA dari browser. Ini bukan tampilan DevTools.
async function simpanBukti(browser, file, judul, catatan, rekaman) {
  const rows = rekaman.map((r, i) => {
    const kelas = r.status >= 500 ? 'bad' : r.status >= 400 ? 'warn' : 'ok';
    return `<section>
      <div class="lbl">${esc(r.label || 'Request ' + (i + 1))}</div>
      <pre class="req">${esc(r.method)} ${esc(r.url)}
${Object.entries(r.headers).map(([k, v]) => esc(k) + ': ' + esc(v)).join('\n')}${r.body !== undefined ? '\n\n' + esc(JSON.stringify(r.body)) : ''}</pre>
      <div class="st ${kelas}">HTTP ${r.status} ${esc(r.statusText || '')} · ${r.ms} ms</div>
      <pre class="res">${esc(ringkas(r.text))}</pre>
      ${r.ringkasan ? `<div class="sum">Ringkasan: ${esc(r.ringkasan)}</div>` : ''}
    </section>`;
  }).join('');
  const html = `<!doctype html><meta charset=utf-8><style>
    body{font:13px/1.45 ui-monospace,Menlo,monospace;margin:0;padding:24px;background:#0f172a;color:#e2e8f0;width:1180px}
    h1{font:600 18px system-ui;margin:0 0 4px} .meta{color:#94a3b8;font:12px system-ui;margin-bottom:14px}
    .ver{display:inline-block;background:#1e293b;border:1px solid #334155;border-radius:6px;padding:3px 8px;margin-right:6px;color:#fbbf24}
    section{background:#111c33;border:1px solid #243049;border-radius:8px;padding:12px 14px;margin:10px 0}
    .lbl{font:600 12px system-ui;color:#7dd3fc;margin-bottom:6px} pre{margin:0;white-space:pre-wrap;word-break:break-all}
    .req{color:#cbd5e1} .res{color:#a7f3d0;margin-top:6px} .st{margin-top:8px;font-weight:700}
    .ok{color:#4ade80}.warn{color:#fbbf24}.bad{color:#f87171} .sum{margin-top:6px;color:#fcd34d;font:12px system-ui}
    .foot{margin-top:12px;color:#64748b;font:11px system-ui}</style>
    <h1>${esc(judul)}</h1>
    <div class="meta"><span class="ver">API: ${esc(VERSI)}</span><span class="ver">DB: savora_ksi_dummy (127.0.0.1:55432)</span>${esc(catatan)}</div>
    ${rows}
    <div class="foot">Rekaman request/response nyata yang dikirim dari browser (Chrome via Playwright) ke API lokal 127.0.0.1:3901. Token disamarkan. Ini render dari rekaman, bukan tampilan DevTools.</div>`;
  const ctx = await browser.newContext({ viewport: { width: 1230, height: 700 }, deviceScaleFactor: 2 });
  const p = await ctx.newPage();
  await p.setContent(html);
  // fullPage pada dpr 2 menghasilkan gambar berubin/terpotong di headless Chrome -> samakan viewport dengan tinggi konten.
  // tinggi isi (bukan scrollHeight dokumen, yang minimal setinggi viewport 700 px)
  const h = await p.evaluate(() => Math.ceil(document.body.getBoundingClientRect().bottom));
  await p.setViewportSize({ width: 1230, height: h });
  // tunggu raster selesai setelah resize (tanpa ini sebagian gambar keluar berubin/terpotong)
  await p.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))));
  await p.waitForTimeout(400);
  await p.screenshot({ path: path.join(OUT, file) });
  await ctx.close();
  console.log('  disimpan', file);
}

async function shot(page, file, full = true) {
  // Sembunyikan badge dev "N" milik Next.js (alat dev, bukan bagian aplikasi); isi halaman tidak diubah.
  await page.addStyleTag({ content: 'nextjs-portal{display:none!important}' }).catch(() => {});
  await page.screenshot({ path: path.join(OUT, file), fullPage: full });
  console.log('  disimpan', file);
}

const Q = (s) => encodeURIComponent(s).replace(/'/g, '%27');
const PAYLOAD = "' OR '1'='1' --";

(async () => {
  const browser = await chromium.launch({ channel: 'chrome', headless: true, args: ['--disable-gpu'] });
  const newCtx = () => browser.newContext({ viewport: { width: 1280, height: 800 }, deviceScaleFactor: 2 });

  if (phase === 'before2' || phase === 'after2') {
    // Halaman asal = API lokal itu sendiri (same-origin), jadi frontend tidak perlu dijalankan.
    const ctx = await newCtx(); const page = await ctx.newPage();
    await page.goto(`${API}/products/umkm/1`, { waitUntil: 'domcontentloaded' });
    const ringkasD = (t) => { try { const j = JSON.parse(t); if (!Array.isArray(j)) return 'bukan daftar produk'; return `${j.length} produk; umkm_id pada respons: ${[...new Set(j.map((x) => x.umkm_id))].join(', ') || '-'}`; } catch { return 'bukan JSON daftar produk'; } };
    const satu = async (file, judul, catatan, label, url) => {
      const r = await rekam(page, { url }); r.label = label; r.ringkasan = ringkasD(r.text);
      if (r.status === 200) r.text = ringkas(r.text, 260);
      await simpanBukti(browser, file, judul, catatan, [r]);
    };
    const J = 'Fitur D — GET /api/products/umkm/:umkm_id';
    const DB = 'DB dummy dibuat ulang 14 Des 2026 (seeder + data_dummy_fitur_c.sql + data_dummy_ui.sql)';
    if (phase === 'before2') {
      await satu('13_produk_TC-02_negatif_SEBELUM_fix.png', J, DB, 'D-TC-02 negative (umkm_id=999)', `${API}/products/umkm/999`);
      await satu('14_produk_TC-03_kutip_SEBELUM_fix.png', J, DB, "D-TC-03 special character (umkm_id=')", `${API}/products/umkm/${Q("'")}`);
    } else {
      await satu('15_produk_RT-03_kutip_SESUDAH_fix.png', J, DB, "RT-03 special character (umkm_id=')", `${API}/products/umkm/${Q("'")}`);
      await satu('16_produk_RT-01_normal_SESUDAH_fix.png', J, DB, 'RT-01 normal (umkm_id=1, input sama dengan D-TC-01)', `${API}/products/umkm/1`);
    }
    await ctx.close(); await browser.close(); return;
  }

  if (phase === 'before') {
    // Hanya bukti D sebelum fix. Endpoint D publik, tidak perlu login.
    const ctx = await newCtx(); const page = await ctx.newPage();
    await page.goto(FE + '/login', { waitUntil: 'domcontentloaded' });
    const r = [];
    r.push({ label: 'D-TC-01 normal (umkm_id=1)', ...(await rekam(page, { url: `${API}/products/umkm/1` })) });
    r[0].text = ringkas(r[0].text, 200); r[0].ringkasan = 'daftar produk UMKM 1 (4 produk)';
    r.push({ label: "D-TC-04 payload ' OR '1'='1' --", ...(await rekam(page, { url: `${API}/products/umkm/${Q(PAYLOAD)}` })) });
    r.push({ label: "D-TC-06 kutip mentah 1'OR'1'='1'--", ...(await rekam(page, { url: `${API}/products/umkm/1'OR'1'='1'--` })) });
    await simpanBukti(browser, '07_produk_request_payload_SEBELUM_fix.png',
      'Fitur D — GET /api/products/umkm/:umkm_id', 'Kebocoran pesan error PostgreSQL (CWE-209)', r);
    await ctx.close(); await browser.close(); return;
  }

  // ===== phase after =====
  // --- Login UMKM normal (seeder lokal) lewat UI ---
  let ctx = await newCtx(); let page = await ctx.newPage();
  await page.goto(FE + '/login', { waitUntil: 'networkidle' });
  await page.fill('input[name=email]', 'umkm@savora.com');
  await page.fill('input[name=password]', 'umkm123');
  await shot(page, '01_login_form_normal.png', false);
  await Promise.all([page.waitForURL((u) => !u.pathname.startsWith('/login'), { timeout: 20000 }), page.click('button[type=submit]')]);
  await page.waitForLoadState('networkidle');
  await shot(page, '02_login_hasil_normal.png', false);

  // --- /produk dan /analitik sebagai UMKM ---
  const token = await page.evaluate(() => localStorage.getItem('saveplate_token'));
  await page.goto(FE + '/produk', { waitUntil: 'networkidle' }); await page.waitForTimeout(800);
  await shot(page, '06_produk_halaman.png');
  const rD = [];
  rD.push({ label: 'D-TC-01 normal (umkm_id=3, dipanggil halaman /produk)', ...(await rekam(page, { url: `${API}/products/umkm/3` })) });
  rD[0].text = ringkas(rD[0].text, 200); rD[0].ringkasan = 'daftar produk UMKM 3 (3 produk)';
  rD.push({ label: "D-TC-04 payload ' OR '1'='1' --", ...(await rekam(page, { url: `${API}/products/umkm/${Q(PAYLOAD)}` })) });
  rD.push({ label: "D-TC-06 kutip mentah 1'OR'1'='1'--", ...(await rekam(page, { url: `${API}/products/umkm/1'OR'1'='1'--` })) });
  await simpanBukti(browser, '08_produk_request_payload_SESUDAH_fix.png',
    'Fitur D — GET /api/products/umkm/:umkm_id', 'Payload ditolak 400 sebelum menyentuh database', rD);

  await page.goto(FE + '/analitik', { waitUntil: 'networkidle' }); await page.waitForTimeout(1500);
  await shot(page, '09_analitik_halaman.png');
  const ringkasC = (t) => { try { const j = JSON.parse(t); return `revenue=${j.total_revenue}; unit=${j.total_units}; review=${j.review_count}; rating=${j.avg_rating}; produk_terlaris=${(j.top_products || []).length}`; } catch { return 'bukan insight (respons kosong/ditolak)'; } };
  const rC = [];
  for (const [label, u] of [
    ['C-TC-01 normal (umkm_id=1)', `${API}/analytics/insight/1`],
    ["C-TC-04 payload ' OR '1'='1' --", `${API}/analytics/insight/${Q(PAYLOAD)}`],
    ["C-TC-06 kutip mentah 1'OR'1'='1'--", `${API}/analytics/insight/1'OR'1'='1'--`],
  ]) { const r = await rekam(page, { url: u }); r.label = label; r.ringkasan = ringkasC(r.text); rC.push(r); }
  await simpanBukti(browser, '10_analitik_request_payload.png',
    'Fitur C — GET /api/analytics/insight/:umkm_id (raw SQL berparameter)',
    'Jika filter bobol: revenue 507000 / unit 24 / review 7 (gabungan UMKM 1+2)', rC);
  await ctx.close();

  // --- Login dengan payload lewat UI (logged out) ---
  ctx = await newCtx(); page = await ctx.newPage();
  await page.goto(FE + '/login', { waitUntil: 'networkidle' });
  const emailUI = "'or'1'='1'--@x.com";   // lolos validasi HTML5 type=email; payload penuh diuji via request API
  await page.fill('input[name=email]', emailUI);
  await page.fill('input[name=password]', PAYLOAD);
  await page.locator('input[name=password] ~ button').click().catch(() => {});
  await shot(page, '03_login_form_payload.png', false);
  const respLogin = page.waitForResponse((r) => r.url().includes('/auth/login'), { timeout: 15000 });
  await page.click('button[type=submit]');
  const rl = await respLogin; console.log('  login payload UI ->', rl.status());
  await page.waitForTimeout(800);
  await shot(page, '04_login_hasil_payload.png', false);
  const rA = [];
  for (const [label, body] of [
    ['A-TC-01 normal', { email: 'admin@savora.com', password: 'admin123' }],
    ["A-TC-04 payload penuh ' OR '1'='1' --", { email: PAYLOAD, password: PAYLOAD }],
    ["A-TC-05 komentar --", { email: "admin@savora.com' --", password: 'x' }],
  ]) {
    const r = await rekam(page, { method: 'POST', url: `${API}/auth/login`, body });
    r.label = label; if (r.status === 200) r.text = ringkas(r.text.replace(/"token":"[^"]+"/, '"token":"***"'), 200);
    rA.push(r);
  }
  await simpanBukti(browser, '05_login_request_payload_penuh_API.png', 'Fitur A — POST /api/auth/login',
    'Browser memblokir payload penuh di field email (type=email), jadi dikirim langsung sebagai request', rA);
  await ctx.close();

  // --- Admin: halaman + request B ---
  ctx = await newCtx(); page = await ctx.newPage();
  await page.goto(FE + '/login', { waitUntil: 'networkidle' });
  await page.fill('input[name=email]', 'admin@savora.com'); await page.fill('input[name=password]', 'admin123');
  await Promise.all([page.waitForURL((u) => !u.pathname.startsWith('/login'), { timeout: 20000 }), page.click('button[type=submit]')]);
  await page.waitForLoadState('networkidle');
  const adminToken = await page.evaluate(() => localStorage.getItem('saveplate_token'));
  await page.goto(FE + '/admin/customers', { waitUntil: 'networkidle' }); await page.waitForTimeout(1200);
  await shot(page, '11_admin_users_halaman.png');
  const totalB = (t) => { try { return `total=${JSON.parse(t).data.total}`; } catch { return ''; } };
  const rB = [];
  for (const [label, qs] of [
    ['B-REF tanpa filter', ''],
    ['B-TC-01 normal search=admin', '?search=admin'],
    ["B-TC-04 payload search=' OR '1'='1' --", `?search=${Q(PAYLOAD)}`],
  ]) { const r = await rekam(page, { url: `${API}/admin/users${qs}`, token: adminToken }); r.label = label; r.ringkasan = totalB(r.text); r.text = ringkas(r.text, 260); rB.push(r); }
  await simpanBukti(browser, '12_admin_users_request_payload.png', 'Fitur B — GET /api/admin/users?search=',
    'Halaman admin menyaring di sisi klien; parameter search diuji langsung ke API. Payload -> 0 user (bukan 6)', rB);
  await ctx.close();
  await browser.close();
})().catch((e) => { console.error('GAGAL:', e.message); process.exit(1); });
