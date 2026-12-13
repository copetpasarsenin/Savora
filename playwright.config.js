// playwright.config.js - SavePlate E2E Test Configuration
// Sebelum apa pun: tes e2e menulis (register/order), jadi backend wajib ke DB lokal.
const { assertLocalE2E, backendPort } = require('./tests/e2e/local-db-guard');
assertLocalE2E(__dirname);
const port = backendPort(__dirname);
// Dibaca spec lewat process.env; di-set setelah guard supaya API_URL dari luar tetap diperiksa.
process.env.API_URL ||= `http://localhost:${port}`;
const { defineConfig, devices } = require('@playwright/test');

module.exports = defineConfig({
  testDir: './tests/e2e',
  fullyParallel: false,
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 2 : 0,
  workers: 1,
  reporter: [
    ['html', { outputFolder: 'test-results/html' }],
    ['json', { outputFile: 'test-results/results.json' }],
    ['list'],
  ],
  use: {
    baseURL: process.env.BASE_URL || 'http://localhost:3000',
    trace: 'on-first-retry',
    screenshot: 'only-on-failure',
    video: 'retain-on-failure',
    actionTimeout: 10000,
  },

  projects: [
    {
      name: 'chromium',
      use: { ...devices['Desktop Chrome'] },
    },
  ],

  webServer: [
    {
      command: 'cd backend && go run main.go',
      // `port`, bukan `url`: backend tidak punya route `/` (404 dianggap belum siap).
      port: Number(port),
      env: { PORT: port },
      // Jangan pakai backend yang sudah jalan: DB-nya tidak bisa dicek. Port terpakai = gagal jelas.
      reuseExistingServer: false,
      timeout: 30000,
    },
    {
      command: 'cd frontend && npm run dev',
      url: 'http://localhost:3000',
      // PORT di env proses milik backend; jangan sampai ikut dipakai Next.
      env: { PORT: '3000', NEXT_PUBLIC_API_BASE_URL: process.env.API_URL },
      reuseExistingServer: !process.env.CI,
      timeout: 30000,
    },
  ],
});
