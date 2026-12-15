import { defineConfig } from 'vite'
import { svelte } from '@sveltejs/vite-plugin-svelte'
import tailwindcss from '@tailwindcss/vite'

export default defineConfig({
  plugins: [svelte(), tailwindcss()],
  // e2e output must not trigger dev-server reloads mid-test.
  server: { watch: { ignored: ['**/e2e/**', '**/test-results/**', '**/playwright-report/**'] } },
  test: { include: ['src/**/*.test.ts'], environment: 'node' },
} as any)
