import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vitest/config'

// In dev the SPA calls the API same-origin (/api) and Vite proxies it, so the
// refresh-token cookie works without cross-origin setup.
const apiTarget = process.env.VITE_PROXY_TARGET ?? 'http://localhost:8080'

// Docker Desktop (macOS/Windows) often does not forward inotify from bind
// mounts, so `make dev` enables polling. Host `npm run dev` keeps native watch.
const dockerDev = process.env.VITE_DOCKER_DEV === '1'

export default defineConfig({
  plugins: [react(), tailwindcss()],
  server: {
    // The contract test reads the server's migrations and models. Only tests get
    // that access, not the dev server.
    fs: process.env.VITEST ? { allow: ['.', '../../server/migrations', '../../server/internal'] } : undefined,
    port: 5173,
    host: true,
    // Browser talks to published :5173; without this, HMR can target the
    // container hostname and never reconnect after a change.
    hmr: dockerDev ? { clientPort: 5173 } : undefined,
    watch: dockerDev ? { usePolling: true, interval: 200 } : undefined,
    proxy: {
      '/api': { target: apiTarget, changeOrigin: false },
      '/health': { target: apiTarget },
      '/public-api': { target: apiTarget },
    },
  },
  test: {
    environment: 'jsdom',
    setupFiles: ['./src/test/setup.ts'],
    css: false,
    // Playwright specs in e2e/ run under `npm run test:e2e`, not Vitest.
    include: ['src/**/*.test.{ts,tsx}'],
  },
})
