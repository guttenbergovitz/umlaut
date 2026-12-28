import { defineConfig, devices } from '@playwright/test';
import fs from 'node:fs';
import path from 'node:path';
import os from 'node:os';

// Each run starts a fresh SQLite store and real server so persistence, migrations and multi-editor
// flows are exercised. The administrator is created from the environment at start.
const scratchDir = fs.mkdtempSync(path.join(os.tmpdir(), 'umlaut-e2e-'));
const dbFile = path.join(scratchDir, 'e2e.sqlite3');
const mediaDir = path.join(scratchDir, 'media');
process.on('exit', () => {
  try { fs.rmSync(scratchDir, { recursive: true, force: true }); } catch {}
});

const port = Number(process.env.E2E_PORT || 39400);
const baseURL = `http://127.0.0.1:${port}`;

export default defineConfig({
  testDir: './tests',
  workers: 1,
  timeout: 90_000,
  expect: { timeout: 10_000 },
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
    command: `go run ./cmd/umlaut serve --schema e2e/content-types.yaml --db ${dbFile} --addr 127.0.0.1:${port}`,
    cwd: '..',
    url: `${baseURL}/admin/login`,
    reuseExistingServer: false,
    timeout: 180_000,
    env: {
      UMLAUT_ADMIN_USERNAME: 'tester',
      UMLAUT_ADMIN_PASSWORD: 'e2e-test-password',
      UMLAUT_ADMIN_TOKEN: 'e2e-api-token-0123456789abcdef0123456789',
      UMLAUT_CATALOGUE: '1',
      // Uploads go to a scratch folder outside the repository.
      UMLAUT_MEDIA_PATH: mediaDir,
    },
  },
});
