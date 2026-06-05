import path from 'node:path'
import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'

// Le code TS du contrat proto est généré dans ../gen/ts (repo app = source de vérité).
export default defineConfig({
  plugins: [react(), tailwindcss()],
  resolve: {
    alias: {
      '@': path.resolve(__dirname, 'src'),
      '@gen': path.resolve(__dirname, 'src/gen'),
    },
  },
  server: {
    proxy: {
      // En dev, les RPC Connect sont relayés vers le backend Go (:8080).
      '/floc.cave.v1': 'http://localhost:8080',
      '/floc.bottle.v1': 'http://localhost:8080',
      '/floc.sync.v1': 'http://localhost:8080',
      '/floc.settings.v1': 'http://localhost:8080',
      '/floc.iam.v1': 'http://localhost:8080',
      '/floc.notification.v1': 'http://localhost:8080',
      '/photo': 'http://localhost:8080', // photos scannées servies par le backend
    },
  },
  build: { outDir: '../internal/webui/dist', emptyOutDir: true },
})
