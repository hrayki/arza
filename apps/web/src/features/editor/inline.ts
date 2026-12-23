import type { EditorState } from "@codemirror/state"
import type { EditorView } from "@codemirror/view"
import type { SyntaxNode } from "@lezer/common"
import { arzaId, shownLink, webHref } from "./link-targets"
import { mathsHTML } from "./maths"
import { pictureElement, pictureSource } from "./pictures"

const tags: Record<string, string> = { StrongEmphasis: "strong", Emphasis: "em", Strikethrough: "s", InlineCode: "code" }

const marks = new Set(["EmphasisMark", "StrikethroughMark", "CodeMark", "LinkMark", "TableDelimiter"])

export function mathsElement(tex: string, display: boolean): HTMLElement | null {
  const html = mathsHTML(tex, display)
  if (html === null) return null
  const el = document.createElement("span")
  el.innerHTML = html
  return el
}

export const texIn = (source: string) => {
  const display = source.startsWith("$$")
  const marks = display ? 2 : 1
  return { tex: source.slice(marks, -marks).trim(), display }
}

export function drawInline(view: EditorView, state: EditorState, node: SyntaxNode, from: number, to: number, into: HTMLElement) {
  let at = from
  const text = (until: number) => {
    if (until > at) into.append(state.sliceDoc(at, until).replaceAll("\\|", "|"))
    at = Math.max(at, until)
  }
  for (let child = node.childAfter(from - 1); child && child.from < to; child = child.nextSibling) {
    if (child.from < at) continue
    text(child.from)
    if (child.name === "TableCell") drawInline(view, state, child, child.from, child.to, into)
    else into.append(drawNode(view, state, child))
    at = child.to
  }
  text(to)
}

function drawNode(view: EditorView, state: EditorState, node: SyntaxNode): Node {
  const source = state.sliceDoc(node.from, node.to)
  if (marks.has(node.name)) return document.createTextNode("")
  if (node.name === "Escape") return document.createTextNode(source.slice(1))
  if (node.name === "InlineMath") {
    const { tex, display } = texIn(source)
    return mathsElement(tex, display) ?? document.createTextNode(source)
  }
  if (node.name === "Image") {
    const src = pictureSource(state, node)
    return src ? pictureElement(src, view) : document.createTextNode(source)
  }
  if (node.name === "Link" || node.name === "Autolink" || node.name === "URL") return drawLink(state, node, source)
  const tag = tags[node.name]
  if (!tag) return document.createTextNode(source)
  const el = document.createElement(tag)
  drawInline(view, state, node, node.from, node.to, el)
  return el
}

function drawLink(state: EditorState, node: SyntaxNode, source: string): Node {
  const url = node.name === "URL" ? node : node.getChild("URL")
  const href = url && state.sliceDoc(url.from, url.to)
  const id = href && arzaId(href)
  const web = href && webHref(href)
  if (!href || (!id && !web)) return document.createTextNode(source)
  const label = node.name === "Link" ? state.sliceDoc(node.from + 1, node.getChildren("LinkMark")[1]?.from ?? node.from + 1) : ""
  if (id) return shownLink(state, id, label)
  const a = document.createElement("a")
  a.className = "cm-web-link"
  a.href = web ?? ""
  a.target = "_blank"
  a.rel = "noopener noreferrer"
  a.textContent = label || href
  return a
}
