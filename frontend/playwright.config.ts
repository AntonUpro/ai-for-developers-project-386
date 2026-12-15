import { defineConfig, devices } from '@playwright/test'
import { e2eDatabaseUrl } from './e2e/database'

const port = 4173

export default defineConfig({
  testDir: './e2e',
  fullyParallel: false,
  workers: 1,
  retries: 0,
  forbidOnly: Boolean(process.env.CI),
  timeout: 60_000,
  expect: {
    timeout: 10_000,
  },
  reporter: [
    ['list'],
    ['html', { open: 'never', outputFolder: 'playwright-report' }],
  ],
  use: {
    baseURL: `http://127.0.0.1:${port}`,
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
    video: 'retain-on-failure',
  },
  projects: [
    {
      name: 'chromium',
      use: { ...devices['Desktop Chrome'] },
    },
  ],
  webServer: {
    command: 'cd .. && ./bin/server',
    url: `http://127.0.0.1:${port}/api/health`,
    reuseExistingServer: false,
    timeout: 120_000,
    env: {
      ...(process.env as Record<string, string>),
      PORT: String(port),
      STATIC_DIR: 'frontend/dist',
      DATABASE_URL: e2eDatabaseUrl,
      TEST_FIXED_NOW: '2026-06-15T06:00:00Z',
      OWNER_AVAILABILITY_JSON: '',
    },
  },
})
