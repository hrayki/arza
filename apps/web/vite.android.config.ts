import path from "node:path"
import { defineConfig } from "vite"
import { icons, onlyWoff2 } from "./vite.shared.ts"

export default defineConfig({
  plugins: [onlyWoff2(), icons()],
  base: "/editor/",
  publicDir: false,
  resolve: { alias: { "@": path.resolve(import.meta.dirname, "src") } },
  build: {
    target: "chrome111",
    emptyOutDir: true,
    assetsInlineLimit: 0,
    modulePreload: false,
    chunkSizeWarningLimit: 1000,
    rolldownOptions: { input: { android: path.resolve(import.meta.dirname, "android.html") } },
  },
})
