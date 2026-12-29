import { resolve } from "node:path"
import tailwindcss from "@tailwindcss/vite"
import react from "@vitejs/plugin-react"
import { defineConfig } from "vite"

const relix = process.env.RELIX_URL ?? "http://localhost:8080"

// https://vite.dev/config/
export default defineConfig({
  plugins: [react(), tailwindcss()],
  resolve: {
    alias: {
      "@": resolve(import.meta.dirname, "./src"),
    },
  },
  server: {
    // Same-origin in development too, so the browser never makes a CORS request.
    proxy: {
      "/api": relix,
      "/metrics": relix,
      "/health": relix,
      "/mcp": relix,
      "/docs": relix,
      "/openapi.json": relix,
      "/ws": { target: relix, ws: true },
    },
  },
})
