import { defineConfig, devices } from '@playwright/test'

const snapshotPlatform = process.env.E2E_SNAPSHOT_PLATFORM ?? process.platform
const browserServerEndpoint = process.env.PLAYWRIGHT_WS_ENDPOINT

if (!/^[a-z0-9_-]+$/i.test(snapshotPlatform)) {
  throw new Error('E2E_SNAPSHOT_PLATFORM must be a filesystem-safe platform name')
}

export default defineConfig({
  testDir: './e2e',
  fullyParallel: false,
  forbidOnly: Boolean(process.env.CI),
  retries: 0,
  reporter: 'html',
  snapshotPathTemplate: `{testDir}/__screenshots__/${snapshotPlatform}/{projectName}/{testFilePath}/{arg}{ext}`,
  use: {
    baseURL: 'http://localhost:13100',
    trace: 'retain-on-failure',
    colorScheme: 'light',
    connectOptions: browserServerEndpoint
      ? { wsEndpoint: browserServerEndpoint, exposeNetwork: '<loopback>' }
      : undefined,
  },
  projects: [
    {
      name: 'desktop-chromium',
      use: { ...devices['Desktop Chrome'], viewport: { width: 1440, height: 1000 } },
    },
  ],
  webServer: process.env.E2E_EXTERNAL_SERVER
    ? undefined
    : {
        command: './scripts/e2e-stack.sh up',
        cwd: '..',
        url: 'http://localhost:13100/health/ready',
        reuseExistingServer: false,
        gracefulShutdown: { signal: 'SIGTERM', timeout: 30_000 },
        timeout: 300_000,
      },
})
