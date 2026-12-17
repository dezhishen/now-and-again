import { defineConfig, devices } from '@playwright/test';

const IS_CI = !!process.env.CI;
const executablePath = process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE;

const gpuArgs: string[] = [];
const launchOptions = {
  ...(executablePath ? { executablePath } : {}),
  ...(gpuArgs.length > 0 ? { args: gpuArgs } : {}),
};

export default defineConfig({
  testDir: './specs',
  timeout: 60_000,
  expect: { timeout: 15_000 },
  fullyParallel: false,
  retries: 0,
  // CI 使用 4 个 worker 并行执行不同 spec 文件；本地可减少
  workers: IS_CI ? 4 : 1,
  reporter: [['list'], ['html', { open: 'never' }]],

  use: {
    baseURL: IS_CI ? 'http://localhost:8080' : 'http://localhost:5173',
    trace: 'on-first-retry',
    screenshot: 'only-on-failure',
  },

  projects: [
    {
      name: 'chromium',
      use: {
        ...devices['Desktop Chrome'],
        launchOptions,
      },
    },
  ],

  // In CI servers are started manually; locally use webServer for convenience.
  webServer: IS_CI
    ? undefined
    : [
        {
          command: 'cd ../.. && make dev-backend',
          port: 8080,
          timeout: 15_000,
          reuseExistingServer: true,
        },
        {
          command: 'cd .. && pnpm run dev',
          port: 5173,
          timeout: 15_000,
          reuseExistingServer: true,
        },
      ],
});
