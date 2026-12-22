import type katex from "katex"

let draw: typeof katex.renderToString | undefined
let loading: Promise<void> | undefined

const drawn = new Map<string, string | null>()
const kept = 500

export const mathsReady = () => draw !== undefined

export function loadMaths(): Promise<void> {
  loading ??= Promise.all([import("katex"), import("katex/dist/katex.min.css")]).then(
    ([{ renderToString }]) => void (draw = renderToString),
    () => void (loading = undefined),
  )
  return loading
}

export function mathsHTML(tex: string, display: boolean): string | null {
  if (!draw) return null
  const key = (display ? "$$" : "$") + tex
  const known = drawn.get(key)
  if (known !== undefined) return known
  let html: string | null = null
  try {
    html = draw(tex, { displayMode: display, throwOnError: true, strict: "ignore", trust: false, maxExpand: 500, maxSize: 40 })
  } catch {
    html = null
  }
  if (drawn.size >= kept) drawn.delete([...drawn.keys()][0])
  drawn.set(key, html)
  return html
}
