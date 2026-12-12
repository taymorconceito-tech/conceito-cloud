import tailwindcss from '@tailwindcss/vite';
import react from '@vitejs/plugin-react';
import { VitePWA } from 'vite-plugin-pwa';
import { defineConfig } from 'vitest/config';

const api = process.env.API_URL ?? 'http://127.0.0.1:3000';

export default defineConfig({
  // O .env fica na raiz do repositório; só as variáveis VITE_* chegam ao navegador.
  envDir: '../..',
  plugins: [
    react(),
    tailwindcss(),
    VitePWA({
      registerType: 'autoUpdate',
      includeAssets: ['icone.svg'],
      manifest: {
        name: 'Conceito Cloud',
        short_name: 'Conceito',
        description: 'A nuvem de arquivos da Conceito',
        lang: 'pt-BR',
        start_url: '/',
        display: 'standalone',
        background_color: '#f6f8f8',
        theme_color: '#0d5560',
        icons: [
          { src: '/icone-192.png', sizes: '192x192', type: 'image/png' },
          { src: '/icone-512.png', sizes: '512x512', type: 'image/png' },
          { src: '/icone-512.png', sizes: '512x512', type: 'image/png', purpose: 'maskable' },
        ],
      },
      workbox: {
        // Só a interface fica guardada no aparelho; arquivos e respostas da API, nunca.
        globPatterns: ['**/*.{js,css,html,svg,png,mjs}'],
        maximumFileSizeToCacheInBytes: 4 * 1024 * 1024,
        navigateFallbackDenylist: [/^\/(api|dav|s|health)(\/|$)/],
      },
    }),
  ],
  server: {
    host: true,
    port: 5173,
    // Endereço que o Codespace dá a esta porta; fica atrás do login do GitHub.
    allowedHosts: ['.app.github.dev'],
    proxy: { '/api': api, '/dav': api, '^/s/': api, '/health': api },
  },
  test: { environment: 'jsdom', setupFiles: './src/teste.ts' },
});
