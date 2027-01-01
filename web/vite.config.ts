import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

export default defineConfig({
  plugins: [react(), tailwindcss()],
  build: { chunkSizeWarningLimit: 700 }, // Three.js, loaded by the map page only
  server: {
    port: 5180,
    strictPort: true,
    proxy: { '/api': 'http://127.0.0.1:8795' },
    fs: { allow: ['.', '../server/internal/ask', '../server/internal/sample'] }, // the example questions and the outlines
  },
})
