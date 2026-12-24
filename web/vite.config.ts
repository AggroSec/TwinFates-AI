/// <reference types="vitest/config" />
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

// The Go server serves the built app at /app/ (internal/server/web.go), with the API at the root.
const API_PREFIXES = ['/auth', '/campaigns', '/characters', '/combat', '/ai', '/rolls', '/health']
const API_TARGET = process.env.API_TARGET ?? 'http://localhost:8080'

export default defineConfig({
  base: '/app/',
  plugins: [react()],
  server: {
    // `npm run dev` proxies API calls to the real backend, so there's no CORS to configure
    proxy: Object.fromEntries(API_PREFIXES.map((p) => [p, { target: API_TARGET, changeOrigin: true }])),
  },
  test: {
    environment: 'jsdom',
    setupFiles: ['./src/test/setup.ts'],
  },
})
