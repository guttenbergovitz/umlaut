import { defineConfig, devices } from '@playwright/test';

// The server runs from the repository root with an in-memory store, so each run starts from an
// empty content set. The administrator is created from the environment at start.
const port = 39400;
const baseURL = `http://127.0.0.1:${port}`;

export default defineConfig({
  testDir: './tests',
  workers: 1,
  forbidOnly: Boolean(process.env.CI),
  retries: process.env.CI ? 1 : 0,
  reporter: [['list'], ['html', { open: 'never', outputFolder: 'playwright-report' }]],
  outputDir: 'test-results',
  use: {
    baseURL,
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
  },
  projects: [{ name: 'chromium', use: { ...devices['Desktop Chrome'] } }],
  webServer: {
    command: `go run ./cmd/umlaut serve --schema contracts/content-types.example.yaml --addr 127.0.0.1:${port}`,
    cwd: '..',
    url: `${baseURL}/admin/login`,
    reuseExistingServer: !process.env.CI,
    timeout: 180_000,
    env: {
      UMLAUT_ADMIN_USERNAME: 'tester',
      UMLAUT_ADMIN_PASSWORD: 'e2e-test-password',
      UMLAUT_ADMIN_TOKEN: 'e2e-api-token-0123456789abcdef0123456789',
      UMLAUT_CATALOGUE: '1',
      // Uploads go to a scratch folder under test-results, not to the repository's media folder.
      UMLAUT_MEDIA_PATH: 'e2e/test-results/media',
    },
  },
});
