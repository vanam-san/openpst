import { cpSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import tailwindcss from '@tailwindcss/vite'
import vue from '@vitejs/plugin-vue'
import type { Plugin } from 'vite'
import { defineConfig } from 'vitest/config'

/** Puts the character maps, fonts and decoders of pdf.js next to the app, so PDFs with unusual
 * fonts or pictures show without the internet. */
function pdfFiles(): Plugin {
  const from = fileURLToPath(
    new URL('./node_modules/pdfjs-dist', import.meta.url),
  )
  let out = ''
  return {
    name: 'openpst-pdf-files',
    apply: 'build',
    configResolved: (config) => {
      out = join(config.root, config.build.outDir, 'pdfjs')
    },
    writeBundle: () => {
      for (const dir of ['cmaps', 'standard_fonts', 'wasm', 'iccs'])
        cpSync(join(from, dir), join(out, dir), { recursive: true })
    },
  }
}

export default defineConfig({
  plugins: [vue(), tailwindcss(), pdfFiles()],
  resolve: {
    alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) },
  },
  test: { environment: 'happy-dom' },
  // WebView2 is kept up to date by Windows, so nothing older needs support.
  build: { target: 'chrome130' },
  server: {
    host: '127.0.0.1',
    // Wails proxies this exact port. A silent fallback would leave its webview disconnected.
    port: Number(process.env.WAILS_VITE_PORT || 9245),
    strictPort: true,
    // Bind mounts do not always forward host file events.
    watch: { usePolling: process.env.WAILS_VITE_POLLING === '1' },
  },
})
