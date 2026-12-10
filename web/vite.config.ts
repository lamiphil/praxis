import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';

// Built into ../static/app and embedded in the Go binary; Go serves
// index.html for every /app/ route.
export default defineConfig({
  plugins: [react()],
  base: '/static/app/',
  build: { outDir: '../static/app', emptyOutDir: true, modulePreload: { polyfill: false } },
});
