import { syntaxTree } from "@codemirror/language"
import type { EditorState, Extension, Range } from "@codemirror/state"
import { Decoration, type DecorationSet, EditorView, ViewPlugin, type ViewUpdate, WidgetType } from "@codemirror/view"
import type { SyntaxNode } from "@lezer/common"
import { toast } from "sonner"
import { askForMaths, MathsWidget, mathsLoaded } from "./blocks"
import { isFocused, isTouched } from "./focus"
import { texIn } from "./inline"
import { arzaId, shownLink, webHref } from "./link-targets"
import { mathsHTML, mathsReady } from "./maths"
import { pictures, pictureSource, PictureWidget } from "./pictures"

class LinkWidget extends WidgetType {
  constructor(
    readonly id: string,
    readonly label: string,
  ) {
    super()
  }
  eq(other: LinkWidget) {
    return other.id === this.id && other.label === this.label
  }
  toDOM() {
    return shownLink(this.id, this.label)
  }
  ignoreEvent() {
    return false
  }
}

class BulletWidget extends WidgetType {
  eq() {
    return true
  }
  toDOM() {
    const el = document.createElement("span")
    el.className = "cm-bullet"
    el.textContent = "•"
    return el
  }
  ignoreEvent() {
    return false
  }
}

class RuleWidget extends WidgetType {
  eq() {
    return true
  }
  toDOM() {
    const el = document.createElement("span")
    el.className = "cm-rule"
    return el
  }
  ignoreEvent() {
    return false
  }
}

const box = /^(\s*(?:[-*+]|\d+[.)])\s+\[)([ xX])\]/

export function tick(view: EditorView, pos: number): boolean {
  const line = view.state.doc.lineAt(pos)
  const found = box.exec(line.text.replace(/^\s*(>\s?)+/, (quote) => " ".repeat(quote.length)))
  if (!found) return false
  const at = line.from + found[1].length
  view.dispatch({ changes: { from: at, to: at + 1, insert: found[2] === " " ? "x" : " " }, userEvent: "input.tick" })
  return true
}

class CheckWidget extends WidgetType {
  constructor(
    readonly done: boolean,
    readonly says: string,
  ) {
    super()
  }
  eq(other: CheckWidget) {
    return other.done === this.done && other.says === this.says
  }
  toDOM(view: EditorView) {
    const el = document.createElement("span")
    el.className = "cm-check"
    el.setAttribute("role", "checkbox")
    el.setAttribute("aria-checked", String(this.done))
    el.setAttribute("aria-label", this.says)
    el.addEventListener("mousedown", (e) => e.preventDefault())
    el.addEventListener("click", (e) => {
      e.preventDefault()
      tick(view, view.posAtDOM(el))
    })
    return el
  }
}

class CopyWidget extends WidgetType {
  constructor(readonly language: string) {
    super()
  }
  eq(other: CopyWidget) {
    return other.language === this.language
  }
  toDOM(view: EditorView) {
    const el = document.createElement("span")
    el.className = "cm-code-head"
    const name = document.createElement("span")
    name.textContent = this.language
    const copy = document.createElement("button")
    copy.type = "button"
    copy.textContent = "Copy"
    copy.addEventListener("mousedown", (e) => e.preventDefault())
    copy.addEventListener("click", () => {
      const code = codeAt(view.state, view.posAtDOM(el))
      if (code === undefined) return
      navigator.clipboard.writeText(code).then(
        () => toast.success("Copied"),
        () => toast.error("The browser didn’t let Arza copy it"),
      )
    })
    el.append(name, copy)
    return el
  }
}

function codeAt(state: EditorState, pos: number) {
  let node: SyntaxNode | null = syntaxTree(state).resolveInner(pos, 1)
  while (node && node.name !== "FencedCode") node = node.parent
  if (!node) return undefined
  const code = node.getChildren("CodeText")
  return code.length ? state.sliceDoc(code[0].from, code[code.length - 1].to) : ""
}

const hidden = Decoration.replace({})
const bullet = Decoration.replace({ widget: new BulletWidget() })
const rule = Decoration.replace({ widget: new RuleWidget() })
const webLink = Decoration.mark({ class: "cm-web-link" })
const done = Decoration.mark({ class: "cm-done" })
const quoted = Decoration.line({ class: "cm-quoted" })
const listed = Decoration.line({ class: "cm-listed" })
const underHeading = Decoration.line({ class: "cm-under-heading" })

const code = (where: string) => Decoration.line({ class: `cm-code ${where}` })
const codeLines = {
  first: code("cm-code-first"),
  last: code("cm-code-last"),
  shut: code("cm-code-last cm-code-shut"),
  only: code("cm-code-first cm-code-last"),
  middle: code(""),
}

const inlineMarks = new Set(["EmphasisMark", "StrikethroughMark", "CodeMark", "HeaderMark"])

const isAlone = (node: SyntaxNode) => {
  const { parent } = node
  return parent?.name === "Paragraph" && parent.from === node.from && parent.to === node.to && parent.parent?.name === "Document"
}

function build(view: EditorView): DecorationSet {
  const { state } = view
  const { doc } = state
  const out: Range<Decoration>[] = []
  const active = new Set<number>()
  if (isFocused(state))
    for (const r of state.selection.ranges) for (let n = doc.lineAt(r.from).number; n <= doc.lineAt(r.to).number; n++) active.add(n)
  const onActive = (pos: number) => active.has(doc.lineAt(pos).number)
  const touched = (from: number, to: number) => isTouched(state, from, to)
  const onOneLine = (from: number, to: number) => to <= doc.lineAt(from).to
  const replace = (from: number, to: number, widget: WidgetType) => out.push(Decoration.replace({ widget }).range(from, to))
  const hide = (from: number, to: number) => {
    for (let line = doc.lineAt(from); ; line = doc.line(line.number + 1)) {
      const [start, end] = [Math.max(from, line.from), Math.min(to, line.to)]
      if (end > start) out.push(hidden.range(start, end))
      if (to <= line.to) return
    }
  }

  const drawCode = (node: SyntaxNode, from: number, to: number) => {
    const fenced = node.name === "FencedCode"
    const [first, last] = [doc.lineAt(node.from), doc.lineAt(node.to)]
    const editing = touched(first.from, last.to)
    const start = Math.max(first.number, doc.lineAt(Math.max(from, node.from)).number)
    const end = Math.min(last.number, doc.lineAt(Math.min(to, node.to)).number)
    const closed = node.getChildren("CodeMark").length > 1 && last.number > first.number
    for (let n = start; n <= end; n++) {
      const line = doc.line(n)
      const where =
        first.number === last.number
          ? "only"
          : n === first.number
            ? "first"
            : n < last.number
              ? "middle"
              : closed && !editing
                ? "shut"
                : "last"
      out.push(codeLines[where].range(line.from))
    }
    if (!fenced || editing) return
    if (start === first.number) {
      const info = node.getChild("CodeInfo")
      replace(node.from, first.to, new CopyWidget(info ? state.sliceDoc(info.from, info.to).split(/\s/)[0] : ""))
    }
    if (closed && end === last.number) out.push(hidden.range(last.from + (last.text.length - last.text.trimStart().length), last.to))
  }

  const drawLink = (node: SyntaxNode) => {
    const url = node.name === "URL" ? node : node.getChild("URL")
    const href = url && state.sliceDoc(url.from, url.to)
    if (!url || !href) return
    const id = arzaId(href)
    const marks = node.getChildren("LinkMark")
    const label = node.name === "Link" && marks[1] ? { from: node.from + 1, to: marks[1].from } : undefined
    if (id && onOneLine(node.from, node.to)) {
      if (!touched(node.from, node.to)) replace(node.from, node.to, new LinkWidget(id, label ? state.sliceDoc(label.from, label.to) : ""))
      return
    }
    if (!id && !webHref(href)) return
    if (!label || label.from === label.to) {
      out.push(webLink.range(url.from, url.to))
      return
    }
    out.push(webLink.range(label.from, label.to))
    if (touched(node.from, node.to)) return
    hide(node.from, label.from)
    hide(label.to, node.to)
  }

  for (const { from, to } of view.visibleRanges) {
    syntaxTree(state).iterate({
      from,
      to,
      enter: (at) => {
        const { name } = at
        if (name === "Table" || name === "BlockMath") return false
        if (name === "FencedCode" || name === "CodeBlock") {
          drawCode(at.node, from, to)
          return false
        }
        if (name.startsWith("ATXHeading")) {
          const next = doc.lineAt(at.to).number + 1
          if (next < doc.lines && !doc.line(next).text.trim()) out.push(underHeading.range(doc.line(next).from))
          return
        }
        if (name === "Link" || name === "Autolink" || name === "URL") {
          drawLink(at.node)
          return name === "Link" &&
            !arzaId(state.sliceDoc(at.node.getChild("URL")?.from ?? at.from, at.node.getChild("URL")?.to ?? at.from))
            ? undefined
            : false
        }
        if (name === "Image") {
          const picture =
            !isAlone(at.node) && onOneLine(at.from, at.to) && !touched(at.from, at.to) && pictureSource(state, at.node)
          if (picture) replace(at.from, at.to, new PictureWidget(picture, false))
          return false
        }
        if (name === "InlineMath") {
          const source = state.sliceDoc(at.from, at.to)
          const { tex, display } = texIn(source)
          askForMaths(view)
          if (mathsReady() && onOneLine(at.from, at.to) && !touched(at.from, at.to) && mathsHTML(tex, display) !== null)
            replace(at.from, at.to, new MathsWidget(source, false))
          return false
        }
        if (name === "Blockquote") {
          const last = doc.lineAt(Math.min(at.to, to)).number
          for (let n = doc.lineAt(Math.max(at.from, from)).number; n <= last; n++) out.push(quoted.range(doc.line(n).from))
          return
        }
        if (name === "QuoteMark") {
          if (!onActive(at.from)) out.push(hidden.range(at.from, doc.sliceString(at.to, at.to + 1) === " " ? at.to + 1 : at.to))
          return
        }
        if (name === "HorizontalRule") {
          if (!onActive(at.from)) out.push(rule.range(at.from, at.to))
          return
        }
        if (name === "ListMark") {
          drawListMark(at.node)
          return
        }
        if (name === "Task") {
          const marker = at.node.getChild("TaskMarker")
          if (marker && /x/i.test(state.sliceDoc(marker.from, marker.to)) && marker.to < at.to) out.push(done.range(marker.to, at.to))
          return
        }
        if (!inlineMarks.has(name) || onActive(at.from)) return
        const end = name === "HeaderMark" && doc.sliceString(at.to, at.to + 1) === " " ? at.to + 1 : at.to
        if (end > at.from) out.push(hidden.range(at.from, end))
      },
    })
  }

  function drawListMark(mark: SyntaxNode) {
    const line = doc.lineAt(mark.from)
    const points = /^[-*+]$/.test(state.sliceDoc(mark.from, mark.to))
    const task = mark.parent?.getChild("Task")
    const marker = task?.getChild("TaskMarker")
    if (points || marker) out.push(listed.range(line.from))
    if (marker && marker.from <= line.to) {
      const start = points ? mark.from : marker.from
      const space = doc.sliceString(marker.to, marker.to + 1) === " " ? 1 : 0
      if (touched(start, marker.to)) return
      const ticked = state.sliceDoc(marker.from + 1, marker.from + 2) !== " "
      replace(start, marker.to + space, new CheckWidget(ticked, doc.sliceString(marker.to, line.to).trim() || "Empty item"))
      return
    }
    if (points && !touched(mark.from, mark.to))
      out.push(bullet.range(mark.from, doc.sliceString(mark.to, mark.to + 1) === " " ? mark.to + 1 : mark.to))
  }

  return Decoration.set(out, true)
}

export const drawn: Extension = ViewPlugin.fromClass(
  class {
    decorations: DecorationSet
    constructor(view: EditorView) {
      this.decorations = build(view)
    }
    update(u: ViewUpdate) {
      if (
        u.docChanged ||
        u.viewportChanged ||
        u.selectionSet ||
        isFocused(u.startState) !== isFocused(u.state) ||
        u.startState.field(pictures) !== u.state.field(pictures) ||
        u.transactions.some((tr) => tr.effects.some((e) => e.is(mathsLoaded))) ||
        syntaxTree(u.startState) !== syntaxTree(u.state)
      )
        this.decorations = build(u.view)
    }
  },
  { decorations: (v) => v.decorations },
)
