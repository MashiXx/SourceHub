import { defineConfig } from 'vite'
import { svelte } from '@sveltejs/vite-plugin-svelte'
import tailwindcss from '@tailwindcss/vite'

export default defineConfig({
  plugins: [svelte(), tailwindcss()],
  // Keep /*! license notices (dockview-core's MIT notice in src/lib/dock/dockview-core.css) when
  // minifying; vite's esbuild CSS/JS minify drops them otherwise. Costs ~2.5 KB.
  esbuild: { legalComments: 'inline' },
  // e2e output must not trigger dev-server reloads mid-test.
  server: { watch: { ignored: ['**/e2e/**', '**/test-results/**', '**/playwright-report/**'] } },
  test: { include: ['src/**/*.test.ts'], environment: 'node' },
} as any)
