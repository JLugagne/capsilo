import { defineConfig, devices } from '@playwright/test';

// Templates run against harness/server.mjs: every template on its own
// http://<template>.localhost:<port>/ origin with a stubbed runtime. Chromium resolves
// *.localhost to the loopback interface natively.
const PORT = Number(process.env.PREVIEW_PORT || 4599);

export default defineConfig({
  testDir: './specs',
  timeout: 30_000,
  expect: { timeout: 5_000 },
  fullyParallel: true,
  retries: process.env.CI ? 1 : 0,
  reporter: [['list'], ['html', { open: 'never', outputFolder: 'playwright-report' }]],
  use: {
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
    viewport: { width: 1366, height: 860 },
  },
  webServer: {
    command: `node harness/server.mjs ${PORT}`,
    url: `http://kit.localhost:${PORT}/`,
    reuseExistingServer: !process.env.CI,
  },
  projects: [{ name: 'chromium', use: { ...devices['Desktop Chrome'], viewport: { width: 1366, height: 860 } } }],
});
