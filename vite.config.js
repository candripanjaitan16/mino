import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

// Dev mode: request /chanthecno/* dan /uploads/* diteruskan ke server Go (:8080)
export default defineConfig({
  plugins: [react(), tailwindcss()],
  server: {
    proxy: {
      '/chanthecno': 'http://localhost:8080',
      '/uploads': 'http://localhost:8080',
      '/healthz': 'http://localhost:8080',
    },
  },
})
