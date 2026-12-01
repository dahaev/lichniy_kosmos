import { defineConfig, devices } from '@playwright/test'

const port = 5174
const baseURL = `http://127.0.0.1:${port}`

// The integration stand (slices B1, 5, 6): Vite without MSW proxies every
// /api call to `cosmos serve` (make dev-up migrate places-sample run), so
// places, profile checks, code login, order creation and the order read are
// real. COSMOS_BACKEND_URL points the proxy at another API port. A separate
// port keeps it apart from the mock-only stand.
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
    command: `npm run dev:api -- --host 127.0.0.1 --port ${String(port)}`,
    cwd: '../frontend',
    url: baseURL,
    reuseExistingServer: !process.env.CI,
    timeout: 60_000,
  },
})
