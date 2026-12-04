/// <reference types="vitest" />
import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

// 与 ESM 兼容的 __dirname
const __filename = fileURLToPath(import.meta.url)
const __dirname = path.dirname(__filename)

// Vite 配置：W497 桌面前端
export default defineConfig({
  plugins: [react()],
  resolve: {
    alias: {
      '@': path.resolve(__dirname, 'src')
    }
  },
  // dev 模式下 Wails 的 ExternalAssetHandler 会用 tcp4 127.0.0.1 代理到 Vite。
  // 若此处不显式绑定 IPv4，Windows 上 localhost 默认解析到 ::1 (IPv6)，
  // 导致 Wails 代理 dial 127.0.0.1:9245 被拒，webview 报 HTTP 502。
  server: {
    host: '127.0.0.1',
    strictPort: true
  },
  build: {
    outDir: 'dist',
    emptyOutDir: true
  },
  test: {
    environment: 'jsdom',
    globals: true,
    setupFiles: ['./src/test/setup.ts']
  }
})
