import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import { fileURLToPath, URL } from "node:url";

// Local dev: default API. In Docker Compose dev, set VITE_DEV_API_ORIGIN=http://api:8080
const devApiOrigin =
  process.env.VITE_DEV_API_ORIGIN ?? "http://127.0.0.1:8080";

export default defineConfig({
  plugins: [react()],
  resolve: {
    alias: {
      "@": fileURLToPath(new URL("./src", import.meta.url)),
    },
  },
  server: {
    port: 5173,
    proxy: {
      "/v1": {
        target: devApiOrigin,
        changeOrigin: true,
      },
      "/health": {
        target: devApiOrigin,
        changeOrigin: true,
      },
    },
  },
});
