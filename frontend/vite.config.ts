import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";

// In development, /api calls are proxied to the Go API so no CORS setup is needed.
// In production, set VITE_API_URL to the deployed API (e.g. https://stokkasir-api.onrender.com).
export default defineConfig({
  plugins: [react(), tailwindcss()],
  server: {
    port: 5174,
    strictPort: true,
    proxy: {
      "/api": process.env.API_PROXY_TARGET ?? "http://localhost:8081",
    },
  },
});