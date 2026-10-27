import { defineConfig } from '@playwright/test'

// Browser journeys against the real synthetic API and Vite dev server.
// Start both first (see docs/project/RUNBOOK.md); nothing here is mocked.
const executablePath = process.env.RECORDS_E2E_CHROMIUM || undefined
// RECORDS_E2E_CHROMIUM_ARGS: extra browser flags, space separated (e.g. --disable-dev-shm-usage on a host with a small /dev/shm).
const args = (process.env.RECORDS_E2E_CHROMIUM_ARGS || '').split(' ').filter(Boolean)

export default defineConfig({
  testDir: './e2e',
  timeout: 180_000,
  workers: 1,
  reporter: [['list'], ['json', { outputFile: process.env.RECORDS_E2E_REPORT || 'test-results/e2e-report.json' }]],
  use: {
    baseURL: process.env.RECORDS_E2E_BASE_URL || 'http://127.0.0.1:5173',
    viewport: { width: 1440, height: 900 },
    launchOptions: { executablePath, args, slowMo: Number(process.env.RECORDS_E2E_SLOWMO || 0) },
    video: process.env.RECORDS_E2E_VIDEO ? { mode: 'on', size: { width: 1440, height: 900 } } : 'off',
    screenshot: 'only-on-failure',
    acceptDownloads: true,
    actionTimeout: 30_000,
    navigationTimeout: 30_000,
  },
})
