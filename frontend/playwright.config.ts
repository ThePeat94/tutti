import { defineConfig, devices } from '@playwright/test';

const databaseUrl =
  process.env.E2E_DATABASE_URL ?? 'postgres://tutti:tutti@127.0.0.1:5439/tutti?sslmode=disable';
const executablePath = process.env.CHROMIUM_PATH;

export default defineConfig({
  testDir: 'e2e',
  workers: 1, // all tests share the simulated Spotify apps
  forbidOnly: Boolean(process.env.CI),
  retries: process.env.CI ? 1 : 0,
  reporter: process.env.CI ? [['html', { open: 'never' }], ['github']] : 'list',
  use: {
    baseURL: 'http://127.0.0.1:8180',
    trace: 'retain-on-failure',
    launchOptions: executablePath ? { executablePath } : {},
  },
  projects: [
    { name: 'desktop', use: { ...devices['Desktop Chrome'] } },
    { name: 'phone', use: { ...devices['Pixel 7'] } },
  ],
  webServer: [
    {
      command: 'go run ./cmd/fakespotify',
      cwd: '../backend',
      env: { LISTEN_ADDR: '127.0.0.1:8190' },
      port: 8190,
    },
    {
      command: 'go run ./cmd/server',
      cwd: '../backend',
      env: {
        LISTEN_ADDR: '127.0.0.1:8180',
        PUBLIC_URL: 'http://127.0.0.1:8180',
        DATABASE_URL: databaseUrl,
        APP_SECRET: 'only-for-tests-only-for-tests-only-for-tests',
        STATIC_DIR: '../frontend/dist',
        SPOTIFY_CLIENT_ID: 'fake',
        SPOTIFY_CLIENT_SECRET: 'fake',
        SPOTIFY_ACCOUNTS_URL: 'http://127.0.0.1:8190',
        SPOTIFY_API_URL: 'http://127.0.0.1:8190/v1',
      },
      url: 'http://127.0.0.1:8180/api/health',
    },
  ],
});
