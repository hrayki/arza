import { syntaxTree } from "@codemirror/language"
import type { EditorState } from "@codemirror/state"
import type { SyntaxNode } from "@lezer/common"
import { aroundOf } from "./around"
import { linkedItem } from "./linked-items"

const arza = /^arza:([0-9a-fA-F-]{36})$/

export const arzaId = (href: string) => arza.exec(href.trim())?.[1]

export function webHref(raw: string): string | null {
  const s = raw.trim()
  if (/^(https?:\/\/|mailto:|tel:)/i.test(s)) return s
  if (/^www\./i.test(s)) return `https://${s}`
  if (/^[^\s@/:]+@[^\s@/]+\.[^\s@/]+$/.test(s)) return `mailto:${s}`
  return null
}

export type FoundLink = { from: number; to: number; href: string }

export function linkAt(state: EditorState, pos: number): FoundLink | null {
  const tree = syntaxTree(state)
  for (const side of [1, -1] as const) {
    for (let n: SyntaxNode | null = tree.resolveInner(pos, side); n; n = n.parent) {
      if (n.name === "Link" || n.name === "Autolink" || n.name === "Image") {
        const url = n.getChild("URL")
        if (url) return { from: n.from, to: n.to, href: state.sliceDoc(url.from, url.to) }
        break
      }
      if (n.name === "URL" && n.parent?.name !== "Link" && n.parent?.name !== "Autolink" && n.parent?.name !== "Image")
        return { from: n.from, to: n.to, href: state.sliceDoc(n.from, n.to) }
    }
  }
  return null
}

export function shownLink(state: EditorState, id: string, label: string): HTMLElement {
  const el = document.createElement("span")
  el.className = "cm-arza-link"
  el.dataset.arzaId = id
  const name = document.createElement("span")
  const kind = document.createElement("span")
  kind.className = "cm-arza-kind"
  name.textContent = label || "Untitled"
  el.append(name, kind)
  linkedItem(aroundOf(state).look, id, (item) => {
    if (!item) {
      el.classList.add("cm-arza-gone")
      el.title = "This isn’t here any more · Alt+click to edit"
      return
    }
    if (!label) name.textContent = item.title
    kind.textContent = item.kind
    el.title = `${item.kind}: ${item.title} · Alt+click to edit`
  })
  return el
}
