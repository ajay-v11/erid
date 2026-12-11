import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';

// `pnpm dev`: the Go server runs on 127.0.0.1:8080 with
// ERID_ORIGIN=http://localhost:5173, so cookies and passkeys work here.
export default defineConfig({
  plugins: [react()],
  server: {
    host: 'localhost',
    port: 5173,
    strictPort: true,
    proxy: {
      '/api': { target: 'http://127.0.0.1:8080', changeOrigin: false },
      '/healthz': { target: 'http://127.0.0.1:8080' },
    },
  },
  build: {
    outDir: 'dist',
    assetsDir: 'assets',
    // No inline scripts or data: modules: the CSP is script-src 'self'.
    assetsInlineLimit: 0,
    modulePreload: { polyfill: false },
  },
});
