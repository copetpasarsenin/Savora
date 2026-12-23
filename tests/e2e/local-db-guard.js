// Pengaman e2e: tolak jalan kalau backend yang akan dinyalakan (`go run main.go` di backend/) tidak ke DB lokal.
// Aturan host sama dengan services.CheckLocalDSN di backend. Tidak pernah mencetak DSN.
const fs = require('fs');
const path = require('path');

const LOCAL_HOSTS = new Set(['localhost', '127.0.0.1', '::1', 'savora-local-db']);

function readDotenv(file) {
  if (!fs.existsSync(file)) return {};
  const out = {};
  for (const line of fs.readFileSync(file, 'utf8').split(/\r?\n/)) {
    const m = line.match(/^\s*(?:export\s+)?([A-Za-z_][A-Za-z0-9_]*)\s*=\s*(.*)$/);
    if (m) out[m[1]] = m[2].trim().replace(/^(['"])(.*)\1$/, '$2');
  }
  return out;
}

function stripPort(h) {
  if (h.startsWith('[')) return h.slice(1, h.indexOf(']'));
  return h.split(':')[0];
}

// Semua host di DSN (URL atau key=value), termasuk fallback multi-host dan ?host=.
function dsnHosts(dsn) {
  if (/^postgres(ql)?:\/\//.test(dsn)) {
    const rest = dsn.replace(/^postgres(ql)?:\/\//, '');
    const authority = rest.split(/[/?]/)[0];
    const hosts = authority.slice(authority.lastIndexOf('@') + 1).split(',').map(stripPort);
    const q = rest.includes('?') ? new URLSearchParams(rest.slice(rest.indexOf('?') + 1)) : null;
    for (const h of q ? q.getAll('host') : []) hosts.push(...h.split(',').map(stripPort));
    return hosts;
  }
  const m = dsn.match(/(?:^|\s)host=(\S+)/);
  return m ? m[1].split(',') : [];
}

function isLocalDSN(dsn) {
  const hosts = dsn ? dsnHosts(dsn) : [];
  return hosts.length > 0 && hosts.every((h) => LOCAL_HOSTS.has(decodeURIComponent(h)));
}

// env: process.env; fileEnv: isi backend/.env. godotenv tidak menimpa env proses, jadi proses menang.
function checkE2EEnv(env, fileEnv) {
  const get = (k) => env[k] || fileEnv[k] || '';
  const errors = [];
  if (env.APP_ENV === 'production') errors.push('APP_ENV=production ada di environment proses; e2e tidak boleh jalan dalam mode produksi.');
  const dsn = get('DATABASE_URL') || (get('DB_HOST') ? `host=${get('DB_HOST')}` : '');
  if (!isLocalDSN(dsn)) errors.push('DATABASE_URL (atau DB_HOST) efektif untuk backend bukan localhost/127.0.0.1/::1/savora-local-db.');
  for (const k of ['API_URL', 'BASE_URL']) {
    if (env[k] && !LOCAL_HOSTS.has(new URL(env[k]).hostname.replace(/^\[|\]$/g, ''))) errors.push(`${k} bukan host lokal.`);
  }
  return errors;
}

// Sumber port backend: env proses, lalu backend/.env, default 3001.
function backendPort(rootDir) {
  return process.env.PORT || readDotenv(path.join(rootDir, 'backend', '.env')).PORT || '3001';
}

function assertLocalE2E(rootDir) {
  const errors = checkE2EEnv(process.env, readDotenv(path.join(rootDir, 'backend', '.env')));
  if (errors.length) {
    throw new Error(
      `❌ E2E dibatalkan: bisa menulis ke database non-lokal.\n- ${errors.join('\n- ')}\n` +
        'backend/.env harus mengarah ke savora-local-db (lihat docs/RUN_LOCAL.md). Nilai produksi ada di ~/.config/savora/prod.env.'
    );
  }
}

module.exports = { backendPort, assertLocalE2E, checkE2EEnv, isLocalDSN };

// Self-check: node tests/e2e/local-db-guard.js
if (require.main === module) {
  const assert = require('assert');
  const remote = 'postgres://u:p@aws-0-ap-southeast-1.pooler.supabase.com:6543/postgres?sslmode=require';
  const local = 'postgres://postgres:p%40ss@127.0.0.1:5433/savora?sslmode=disable';
  assert(isLocalDSN(local));
  assert(isLocalDSN('postgresql://u@[::1]:5433/x'));
  assert(isLocalDSN('postgres://u:p@savora-local-db:5432/savora'));
  assert(isLocalDSN('host=localhost port=5432 user=u dbname=x'));
  assert(!isLocalDSN(remote));
  assert(!isLocalDSN('postgres://u:p@localhost:5433,db.invalid:5432/x'));
  assert(!isLocalDSN('postgres://u:p@localhost/x?host=db.invalid'));
  assert(!isLocalDSN('postgres://u:p@127.0.0.1.nip.io/x'));
  assert(!isLocalDSN('host=127.0.0.1,db.invalid user=u'));
  assert(!isLocalDSN(''));
  assert.deepStrictEqual(checkE2EEnv({}, { DATABASE_URL: local }), []);
  assert.strictEqual(checkE2EEnv({}, { DATABASE_URL: remote }).length, 1);
  assert.strictEqual(checkE2EEnv({ DATABASE_URL: remote }, { DATABASE_URL: local }).length, 1, 'env proses menang atas .env');
  assert.strictEqual(checkE2EEnv({ APP_ENV: 'production' }, { DATABASE_URL: local }).length, 1);
  assert.strictEqual(checkE2EEnv({}, { DB_HOST: 'db.abc.supabase.co' }).length, 1);
  assert.strictEqual(checkE2EEnv({}, {}).length, 1, 'tanpa DSN harus ditolak');
  assert.strictEqual(checkE2EEnv({ API_URL: 'https://api.example.com' }, { DATABASE_URL: local }).length, 1);
  assert.deepStrictEqual(checkE2EEnv({ API_URL: 'http://localhost:8000' }, { DATABASE_URL: local }), []);
  console.log('local-db-guard self-check OK');
}
