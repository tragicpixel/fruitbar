import { defineConfig } from '@playwright/test';

// Opt-in recording against the local Docker demo; never part of the CI test suite.
export default defineConfig({
  testDir: './demo',
  testMatch: 'portfolio.spec.js',
  outputDir: './test-results/portfolio',
  workers: 1,
  retries: 0,
  timeout: 120_000,
  globalTimeout: 180_000,
  expect: { timeout: 10_000 },
  reporter: 'list',
  use: {
    browserName: 'chromium',
    baseURL: 'http://127.0.0.1:3000',
    viewport: { width: 1280, height: 800 },
    video: { mode: 'on', size: { width: 1280, height: 800 } },
    trace: 'off',
    screenshot: 'only-on-failure',
    actionTimeout: 15_000,
    navigationTimeout: 30_000,
    launchOptions: { slowMo: 120 },
  },
});
