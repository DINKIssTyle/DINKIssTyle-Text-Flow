import {defineConfig} from 'vite'
import react from '@vitejs/plugin-react'

// https://vitejs.dev/config/
export default defineConfig({
  plugins: [react()],
  // Wails proxies development assets over IPv4. On macOS, Vite's default
  // localhost can bind only ::1 and leave the app's 127.0.0.1 requests refused.
  server: {
    host: '127.0.0.1',
    strictPort: true,
  },
})
