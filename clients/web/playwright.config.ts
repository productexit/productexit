import { defineConfig, devices } from '@playwright/test'

// The smoke test runs against a running stack, not a dev server it starts:
// the CSP lives in nginx (clients/web/security-headers.conf), so Vite on :5173
// would not exercise it. Bring the stack up with the dev seeds and the prod
// web image, then run the tests:
//
//   docker compose -f docker-compose.yml -f docker-compose.dev.yml -f docker-compose.prod.yml up --build -d
//   cd clients/web && npm run test:e2e
//
// E2E_BASE_URL defaults to the prod web container on :3000.
export default defineConfig({
  testDir: './e2e',
  timeout: 60_000,
  fullyParallel: false,
  retries: 0,
  reporter: [['list']],
  use: {
    baseURL: process.env.E2E_BASE_URL ?? 'http://localhost:3000',
    trace: 'retain-on-failure',
  },
  projects: [{ name: 'chromium', use: { ...devices['Desktop Chrome'] } }],
})
