import { defineConfig } from "vite"
import react from "@vitejs/plugin-react"

// The portal and the API must share an origin so the refresh cookie
// (SameSite=Lax, Path=/api/v1/auth) is sent. Vite forwards /api to the Go server.
export default defineConfig({
  plugins: [react()],
  server: {
    port: 5173,
    proxy: {
      "/api": {
        target: "http://localhost:5000",
        changeOrigin: true,
      },
    },
  },
})
