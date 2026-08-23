import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

// 后端固定地址;开发时通过 /api 代理,后端亦已允许 CORS(双保险)
export default defineConfig({
  plugins: [vue()],
  server: {
    port: 5173,
    proxy: {
      '/api': {
        target: 'http://127.0.0.1:18788',
        changeOrigin: true,
      },
    },
  },
  build: {
    outDir: 'dist',
    chunkSizeWarningLimit: 1600,
  },
})
