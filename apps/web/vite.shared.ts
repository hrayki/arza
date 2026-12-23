import path from "node:path"
import { pathToFileURL } from "node:url"
import type { Plugin } from "vite"

const drawings = path.resolve(import.meta.dirname, "node_modules/lucide-react/dist/esm/icons")

export function icons(): Plugin {
  const prefix = "icon:"
  return {
    name: "arza-icons",
    resolveId: (id) => (id.startsWith(prefix) ? id : undefined),
    async load(id) {
      if (!id.startsWith(prefix)) return
      const drawing = await import(pathToFileURL(path.join(drawings, `${id.slice(prefix.length)}.mjs`)).href)
      return `export default ${JSON.stringify(drawing.__iconData.node)}`
    },
  }
}

export function onlyWoff2(): Plugin {
  return {
    name: "arza-only-woff2",
    enforce: "pre",
    transform: {
      filter: { id: /katex.*\.css/ },
      handler: (css) => css.replace(/,\s*url\([^)]+\.(?:woff|ttf)\)\s*format\([^)]+\)/g, ""),
    },
  }
}
