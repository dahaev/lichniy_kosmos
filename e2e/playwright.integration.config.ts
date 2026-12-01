import { defineConfig, devices } from '@playwright/test'

const port = 5174
const baseURL = `http://127.0.0.1:${port}`

// Intake against the real backend (slice B1): the Vite server runs with
// VITE_API_REAL=intake, so places and profile checks go through the proxy to
// `cosmos serve` (make dev-up migrate places-sample run), everything else
// stays on MSW. A separate port keeps it apart from the mock-only stand.
export default defineConfig({
  testDir: 'integration',
  outputDir: 'test-results-integration',
  forbidOnly: !!process.env.CI,
  reporter: 'list',
  use: {
    ...devices['Desktop Chrome'],
    baseURL,
    locale: 'ru-RU',
    timezoneId: 'Europe/Moscow',
    trace: 'retain-on-failure',
  },
  webServer: {
    command: `npm run dev:intake -- --host 127.0.0.1 --port ${String(port)}`,
    cwd: '../frontend',
    url: baseURL,
    reuseExistingServer: !process.env.CI,
    timeout: 60_000,
  },
})
