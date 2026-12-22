import { createHash } from "node:crypto"
import fs from "node:fs"
import path from "node:path"
import { brotliCompressSync, constants } from "node:zlib"
import tailwindcss from "@tailwindcss/vite"
import react from "@vitejs/plugin-react"
import { defineConfig, type Plugin } from "vite"

const api = "http://127.0.0.1:7700"

const firstFonts = /^assets\/(SourceSans3|EBGaramond)-[\w-]{8}\.woff2$/

const firstTheme = path.resolve(import.meta.dirname, "src/lib/first-theme.js")

function serveFirstTheme(): Plugin {
  return {
    name: "arza-first-theme",
    apply: "serve",
    configureServer(server) {
      server.middlewares.use("/theme.js", (_req, res) => {
        res.setHeader("Content-Type", "text/javascript")
        res.end(fs.readFileSync(firstTheme))
      })
    },
  }
}

function onlyWoff2(): Plugin {
  return {
    name: "arza-only-woff2",
    enforce: "pre",
    transform: {
      filter: { id: /katex.*\.css/ },
      handler: (css) => css.replace(/,\s*url\([^)]+\.(?:woff|ttf)\)\s*format\([^)]+\)/g, ""),
    },
  }
}

function tidyAndCompress(): Plugin {
  return {
    name: "arza-tidy-and-compress",
    apply: "build",
    enforce: "post",
    generateBundle(_options, bundle) {
      const page = bundle["index.html"]
      if (page?.type !== "asset") return
      const theme = fs.readFileSync(firstTheme)
      const fileName = `assets/theme-${createHash("sha256").update(theme).digest("base64url").slice(0, 8)}.js`
      this.emitFile({ type: "asset", fileName, source: theme })
      const fonts = Object.keys(bundle)
        .filter((f) => firstFonts.test(f))
        .map((f) => `<link rel="preload" as="font" type="font/woff2" crossorigin href="/${f}">\n    `)
      page.source = String(page.source)
        .replace('src="/theme.js"', `src="/${fileName}"`)
        .replace('<link rel="stylesheet"', fonts.join("") + '<link rel="stylesheet"')
    },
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
  plugins: [react(), tailwindcss(), serveFirstTheme(), onlyWoff2(), tidyAndCompress()],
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
    assetsInlineLimit: (file) => (file.endsWith(".woff2") ? false : undefined),
    rolldownOptions: {
      input: { app: path.resolve(import.meta.dirname, "index.html") },
      output: {
        codeSplitting: {
          groups: [
            { name: "editor", test: /node_modules\/.*(codemirror|@lezer|crelt|style-mod|w3c-keyname)/, priority: 2 },
            { name: "shared", test: /node_modules|src\/(api|components|lib)\//, minShareCount: 3, priority: 1 },
          ],
        },
      },
    },
  },
})
