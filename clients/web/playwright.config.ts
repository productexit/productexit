import { defineConfig, devices } from '@playwright/test'

// Tests run against a stack that is already up. Nothing here starts a server.
//
// CSP smoke (CI job `csp-smoke`, `npm run test:e2e`) needs the prod web image,
// because the Content-Security-Policy lives in nginx:
//
//   docker compose -f docker-compose.yml -f docker-compose.dev.yml -f docker-compose.smoke.yml up --build -d
//   cd clients/web && npm run test:e2e
//
// Money flows (`npm run test:e2e:money`) are not part of that job. Run them
// against `make dev` (Vite on :5173). See e2e/README.md.
//
// E2E_BASE_URL overrides the CSP target (default http://localhost:3000).
// Money uses E2E_MONEY_URL, then E2E_BASE_URL, then http://localhost:5173.
const sharedURL = process.env.E2E_BASE_URL

export default defineConfig({
  testDir: './e2e',
  timeout: 60_000,
  fullyParallel: false,
  retries: 0,
  reporter: [['list']],
  use: {
    trace: 'retain-on-failure',
  },
  projects: [
    {
      name: 'csp',
      testMatch: /csp-smoke\.spec\.ts/,
      use: { ...devices['Desktop Chrome'], baseURL: sharedURL ?? 'http://localhost:3000' },
    },
    {
      // Axe scans. Tagged @a11y. Runs against make dev (Vite on :5173).
      name: 'a11y',
      grep: /@a11y/,
      use: {
        ...devices['Desktop Chrome'],
        baseURL: process.env.E2E_A11Y_URL ?? sharedURL ?? 'http://localhost:5173',
      },
    },
    {
      // Phone-width layout checks. Needs `make dev` with demo data.
      name: 'mobile',
      testMatch: /mobile\.spec\.ts/,
      use: { ...devices['Desktop Chrome'], baseURL: process.env.E2E_MONEY_URL ?? sharedURL ?? 'http://localhost:5173' },
    },
    {
      // Buyer and seller onboarding panels for fresh signups. Needs `make dev`.
      name: 'onboarding',
      testMatch: /onboarding\.spec\.ts/,
      timeout: 120_000,
      use: { ...devices['Desktop Chrome'], baseURL: process.env.E2E_MONEY_URL ?? sharedURL ?? 'http://localhost:5173' },
    },
    {
      // Tagged @money. `npm run test:e2e` does not select this project.
      name: 'money',
      grep: /@money/,
      timeout: 240_000,
      use: {
        ...devices['Desktop Chrome'],
        baseURL: process.env.E2E_MONEY_URL ?? sharedURL ?? 'http://localhost:5173',
      },
    },
  ],
})
