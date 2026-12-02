import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';

// dev-сервер проксирует /api на Go-бэкенд (localhost:8080)
export default defineConfig({
  plugins: [react()],
  server: {
    proxy: { '/api': 'http://localhost:8080' },
  },
});
