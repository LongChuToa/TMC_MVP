import { defineConfig, loadEnv } from "vite"
import react from "@vitejs/plugin-react"

// The portal and the API must share an origin so the refresh cookie
// (SameSite=Lax, Path=/api/v1/auth) is sent. Vite forwards /api to the Go server.
export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), "")
  const proxy = { "/api": { target: env.API_PROXY_TARGET || "http://127.0.0.1:5000", changeOrigin: true } }
  return {
    plugins: [react()],
    server: {
      port: 5173,
      strictPort: true,
      proxy,
    },
    preview: { port: 5173, strictPort: true, proxy },
  }
})
