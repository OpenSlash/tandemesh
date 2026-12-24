import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'
import pkg from './package.json'

// Display name only; storage keys, headers and URL schemes keep their names.
const productName = process.env.TANDEMESH_PRODUCT_NAME || 'Tandemesh'

export default defineConfig({
  resolve: { alias: { '@': new URL('./src', import.meta.url).pathname } },
  plugins: [
    react(),
    tailwindcss(),
    {
      name: 'product-name',
      transformIndexHtml: (html) => html.replace('<title>Tandemesh</title>', `<title>${productName}</title>`),
    },
  ],
  define: {
    __PRODUCT_NAME__: JSON.stringify(productName),
    // Packaged builds pass their release version; plain web builds fall back
    // to package.json.
    __APP_VERSION__: JSON.stringify(process.env.TANDEMESH_VERSION || pkg.version),
  },
  server: {
    port: 5173,
    watch: {
      ignored: ['**/.*.tmpdir/**', '**/*.tmp'],
    },
    proxy: {
      '/api': { target: 'http://127.0.0.1:8080', ws: true },
      '/healthz': 'http://127.0.0.1:8080',
      '/webhooks': 'http://127.0.0.1:8080',
    },
  },
})
