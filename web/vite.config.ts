import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

// 빌드 결과물은 Go 서버가 서빙하는 cmd/server/build/ 에 둔다.
// 개발 서버(npm run dev)는 /api 요청을 로컬 Go 서버로 넘긴다.
export default defineConfig({
  plugins: [react()],
  build: {
    outDir: '../cmd/server/build',
    emptyOutDir: true,
  },
  server: {
    proxy: {
      '/api': 'http://127.0.0.1:8080',
    },
  },
})
