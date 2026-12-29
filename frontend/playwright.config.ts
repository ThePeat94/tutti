import { defineConfig, devices } from '@playwright/test';

const databaseUrl =
  process.env.E2E_DATABASE_URL ?? 'postgres://tutti:tutti@127.0.0.1:5439/tutti?sslmode=disable';
const executablePath = process.env.CHROMIUM_PATH;

/** Another port lets a second run work at the same time, with a database of its own. */
const port = Number(process.env.E2E_PORT ?? 8180);
export const ports = { server: port, spotify: port + 10 };
const server = `127.0.0.1:${ports.server}`;
const spotify = `127.0.0.1:${ports.spotify}`;

export default defineConfig({
  testDir: 'e2e',
  workers: 1, // all tests share the simulated Spotify apps
  timeout: 60_000, // Tutti only looks at an app every 20 seconds
  forbidOnly: Boolean(process.env.CI),
  retries: process.env.CI ? 1 : 0,
  reporter: process.env.CI ? [['html', { open: 'never' }], ['github']] : 'list',
  use: {
    baseURL: `http://${server}`,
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
      env: { LISTEN_ADDR: spotify },
      port: ports.spotify,
    },
    {
      command: 'go run ./cmd/server',
      cwd: '../backend',
      env: {
        LISTEN_ADDR: server,
        PUBLIC_URL: `http://${server}`,
        DATABASE_URL: databaseUrl,
        APP_SECRET: 'only-for-tests-only-for-tests-only-for-tests',
        STATIC_DIR: '../frontend/dist',
        SPOTIFY_CLIENT_ID: 'fake',
        SPOTIFY_CLIENT_SECRET: 'fake',
        SPOTIFY_ACCOUNTS_URL: `http://${spotify}`,
        SPOTIFY_API_URL: `http://${spotify}/v1`,
      },
      url: `http://${server}/api/health`,
    },
  ],
});
