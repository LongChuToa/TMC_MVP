import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import { VitePWA } from "vite-plugin-pwa";

export default defineConfig({
  plugins: [
    react(),
    VitePWA({
      registerType: "autoUpdate",
      workbox: {
        globPatterns: ["**/*.{js,css,html,ico,png,svg}"]
      },
      manifest: {
        name: "TMC Employee Access PWA",
        short_name: "TMC QR",
        description: "Ứng dụng điểm danh và kiểm soát ra vào mã QR động Ed25519",
        theme_color: "#0f172a",
        background_color: "#f8fafc",
        display: "standalone",
        orientation: "portrait",
        start_url: "/"
      }
    })
  ],
  server: {
    port: 5174,
    proxy: {
      "/api": {
        target: "http://localhost:5100",
        changeOrigin: true
      }
    }
  }
});
