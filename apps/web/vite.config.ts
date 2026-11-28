import fs from "node:fs"
import path from "node:path"
import { brotliCompressSync, constants } from "node:zlib"
import tailwindcss from "@tailwindcss/vite"
import react from "@vitejs/plugin-react"
import { defineConfig, type Plugin } from "vite"

const api = "http://127.0.0.1:7700"

function tidyAndCompress(): Plugin {
  return {
    name: "arza-tidy-and-compress",
    apply: "build",
    writeBundle(options, bundle) {
      const dir = options.dir!
      const made = new Set(Object.keys(bundle).flatMap((f) => [f, f + ".br"]))
      for (const f of fs.readdirSync(path.join(dir, "assets"))) if (!made.has("assets/" + f)) fs.rmSync(path.join(dir, "assets", f))
      for (const f of Object.keys(bundle)) {
        if (!/\.(js|css|svg)$/.test(f)) continue
        const raw = fs.readFileSync(path.join(dir, f))
        if (raw.length < 1024) continue
        const br = brotliCompressSync(raw, {
          params: { [constants.BROTLI_PARAM_QUALITY]: 11, [constants.BROTLI_PARAM_SIZE_HINT]: raw.length },
        })
        fs.writeFileSync(path.join(dir, f + ".br"), br)
      }
    },
  }
}

export default defineConfig({
  plugins: [react(), tailwindcss(), tidyAndCompress()],
  resolve: {
    alias: { "@": path.resolve(import.meta.dirname, "src") },
  },
  server: {
    port: 5173,
    strictPort: true,
    proxy: {
      "/api": api,
      "/mcp": api,
      "/oauth/authorize": api,
      "/oauth/token": api,
      "/oauth/register": api,
      "/.well-known": api,
      "/media": api,
    },
  },
  build: {
    outDir: "../api/internal/webui/dist",
    emptyOutDir: false,
    rollupOptions: {
      input: { app: path.resolve(import.meta.dirname, "index.html") },
    },
  },
})
