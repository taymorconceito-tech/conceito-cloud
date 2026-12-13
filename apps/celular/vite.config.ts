import tailwindcss from '@tailwindcss/vite';
import react from '@vitejs/plugin-react';
import { defineConfig } from 'vitest/config';

export default defineConfig({
  plugins: [react(), tailwindcss()],
  // O WebView de um Android antigo pode estar desatualizado.
  build: { target: 'chrome100' },
  test: { environment: 'jsdom', setupFiles: './src/teste.ts' },
});
