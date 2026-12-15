import { defineConfig } from '@playwright/test'

export default defineConfig({
  testDir: './e2e',
  timeout: 45_000,
  expect: { timeout: 15_000 },
  workers: 1,
  retries: 0,
  reporter: [['list'], ['json', { outputFile: 'e2e/.results/report.json' }]],
  globalSetup: './e2e/global-setup.ts',
  use: {
    baseURL: process.env.EAIS_E2E_BASE_URL ?? 'http://localhost:5173',
    actionTimeout: 10_000,
    viewport: { width: 1440, height: 900 },
    screenshot: 'only-on-failure',
    launchOptions: {
      executablePath: process.env.EAIS_E2E_CHROMIUM ?? '/snap/bin/chromium',
      args: ['--no-sandbox', '--disable-gpu'],
    },
  },
  projects: [
    { name: 'anonymous', testMatch: /auth\.spec\.ts/ },
    {
      name: 'signed-in',
      testIgnore: /auth\.spec\.ts/,
      use: { storageState: 'e2e/.auth/state.json' },
    },
  ],
})
