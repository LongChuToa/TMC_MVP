import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import { loadEnv } from "vite";
import { VitePWA } from "vite-plugin-pwa";

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), "");
  const proxy = { "/api": { target: env.API_PROXY_TARGET || "http://127.0.0.1:5000", changeOrigin: true } };
  return {
    plugins: [
      react(),
      VitePWA({
        registerType: "autoUpdate",
        workbox: { globPatterns: ["**/*.{js,css,html,ico,png,svg}"] },
        manifest: {
          id: "/",
          name: "TMC Employee Access PWA",
          short_name: "TMC QR",
          description: "Ứng dụng điểm danh và kiểm soát ra vào mã QR động Ed25519",
          theme_color: "#0f172a",
          background_color: "#f8fafc",
          display: "standalone",
          orientation: "portrait",
          start_url: "/",
          scope: "/",
          icons: [
            { src: "/icons/pwa-192.png", sizes: "192x192", type: "image/png", purpose: "any" },
            { src: "/icons/pwa-512.png", sizes: "512x512", type: "image/png", purpose: "any" }
          ]
        }
      })
    ],
    server: { port: 5174, strictPort: true, proxy },
    preview: { port: 5174, strictPort: true, proxy }
  };
});
