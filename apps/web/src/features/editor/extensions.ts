import { autocompletion, closeBrackets, closeBracketsKeymap, type CompletionContext, type CompletionResult } from "@codemirror/autocomplete"
import { defaultKeymap, history, historyKeymap, indentWithTab } from "@codemirror/commands"
import { markdown, markdownLanguage } from "@codemirror/lang-markdown"
import { HighlightStyle, syntaxHighlighting, syntaxTree } from "@codemirror/language"
import { highlightSelectionMatches, searchKeymap } from "@codemirror/search"
import {
  Annotation,
  EditorSelection,
  type EditorState,
  type Extension,
  type Range,
  RangeSetBuilder,
  StateEffect,
  StateField,
} from "@codemirror/state"
import {
  Decoration,
  type DecorationSet,
  drawSelection,
  EditorView,
  keymap,
  placeholder,
  showTooltip,
  type Tooltip,
  ViewPlugin,
  type ViewUpdate,
  WidgetType,
} from "@codemirror/view"
import { tags as t } from "@lezer/highlight"
import { api } from "@/api/client"

export type EditorHooks = {
  onOpenEntity: (id: string) => void
}

const highlight = HighlightStyle.define([
  { tag: t.heading1, fontSize: "1.6em", fontWeight: "700", letterSpacing: "-0.01em" },
  { tag: t.heading2, fontSize: "1.3em", fontWeight: "650" },
  { tag: t.heading3, fontSize: "1.12em", fontWeight: "650" },
  { tag: [t.heading4, t.heading5, t.heading6], fontWeight: "650" },
  { tag: t.strong, fontWeight: "700" },
  { tag: t.emphasis, fontStyle: "italic" },
  { tag: t.strikethrough, textDecoration: "line-through" },
  { tag: t.link, color: "var(--link)" },
  { tag: t.url, color: "var(--muted-foreground)" },
  { tag: t.monospace, fontFamily: "var(--font-mono)", fontSize: "0.88em" },
  { tag: t.quote, color: "var(--muted-foreground)" },
  { tag: t.processingInstruction, color: "var(--muted-foreground)", opacity: "0.6" },
  { tag: t.contentSeparator, color: "var(--muted-foreground)" },
])

const theme = EditorView.theme({
  "&": { fontSize: "15.5px", backgroundColor: "transparent", color: "var(--foreground)" },
  "&.cm-focused": { outline: "none" },
  ".cm-scroller": { fontFamily: "var(--font-sans)", lineHeight: "1.7", overflow: "visible" },
  ".cm-content": { padding: "4px 0 40vh", caretColor: "var(--foreground)" },
  ".cm-line": { padding: "0" },
  ".cm-bullet": { color: "var(--muted-foreground)", display: "inline-block", width: "0.7em" },
  ".cm-cursor": { borderLeftColor: "var(--foreground)", borderLeftWidth: "1.5px" },
  "&.cm-focused .cm-selectionBackground, .cm-selectionBackground, ::selection": {
    backgroundColor: "color-mix(in oklch, var(--link) 22%, transparent) !important",
  },
  ".cm-placeholder": { color: "var(--muted-foreground)", opacity: "0.7" },
  ".cm-arza-link": {
    color: "var(--link)",
    cursor: "pointer",
    textDecoration: "underline",
    textDecorationColor: "color-mix(in oklch, var(--link) 35%, transparent)",
    textUnderlineOffset: "3px",
  },
  ".cm-arza-link:hover": { textDecorationColor: "var(--link)" },
  ".cm-arza-link-raw": { color: "var(--link)" },
  ".cm-web-url, .cm-web-url *": { color: "var(--link)" },
  ".cm-tooltip.cm-link-bubble": {
    display: "flex",
    alignItems: "center",
    gap: "8px",
    maxWidth: "min(320px, 80vw)",
    padding: "3px 4px",
    backgroundColor: "var(--popover)",
    color: "var(--popover-foreground)",
    border: "1px solid var(--border)",
    borderRadius: "6px",
    boxShadow: "0 4px 14px -4px rgb(0 0 0 / 0.16)",
    fontFamily: "var(--font-sans)",
    fontSize: "13px",
    lineHeight: "1.4",
  },
  ".cm-link-bubble a": {
    flexShrink: "0",
    borderRadius: "3px",
    padding: "3px 8px",
    color: "var(--link)",
    fontWeight: "600",
    textDecoration: "none",
  },
  ".cm-link-bubble a:hover": { backgroundColor: "var(--accent)" },
  ".cm-link-bubble span": {
    minWidth: "0",
    overflow: "hidden",
    paddingRight: "6px",
    color: "var(--muted-foreground)",
    textOverflow: "ellipsis",
    whiteSpace: "nowrap",
  },
  ".cm-tooltip.cm-tooltip-autocomplete": {
    backgroundColor: "var(--popover)",
    color: "var(--popover-foreground)",
    border: "1px solid var(--border)",
    borderRadius: "10px",
    boxShadow: "0 8px 24px -4px rgb(0 0 0 / 0.14)",
    overflow: "hidden",
    padding: "4px",
  },
  ".cm-tooltip-autocomplete ul li": {
    borderRadius: "6px",
    padding: "5px 10px",
    fontFamily: "var(--font-sans)",
    fontSize: "13px",
  },
  ".cm-tooltip-autocomplete ul li[aria-selected]": {
    backgroundColor: "var(--accent)",
    color: "var(--accent-foreground)",
  },
  ".cm-completionDetail": {
    color: "var(--muted-foreground)",
    marginLeft: "8px",
    fontStyle: "normal",
    fontSize: "11px",
  },
})

async function linkCompletion(ctx: CompletionContext): Promise<CompletionResult | null> {
  const before = ctx.matchBefore(/\[\[[^[\]\n]*$/)
  if (!before) return null
  const q = before.text.slice(2).trim()
  let items: { id: string; title: string; type: string }[] = []
  try {
    if (q.length >= 2) {
      const { data } = await api.GET("/api/v1/search", { params: { query: { q, limit: 12 } } })
      items = data ?? []
    } else {
      const { data } = await api.GET("/api/v1/entities", { params: { query: { limit: 12 } } })
      items = (data ?? []).filter((it) => !q || it.title.toLowerCase().includes(q.toLowerCase()))
    }
  } catch {
    return null
  }
  const usable = items.filter((it) => it.type !== "folder" && it.type !== "file_folder" && it.title)
  if (!usable.length) return null
  return {
    from: before.from,
    filter: false,
    options: usable.map((it) => ({
      label: it.title,
      detail: it.type,
      apply: (view, _completion, from, to) => {
        const after = view.state.doc.sliceString(to, to + 2)
        const end = after === "]]" ? to + 2 : to
        const safeTitle = it.title.replace(/[[\]]/g, "")
        const text = `[${safeTitle}](arza:${it.id})`
        view.dispatch({
          changes: { from, to: end, insert: text },
          selection: { anchor: from + text.length },
        })
      },
    })),
  }
}

const LINK_RE = /\[([^\]\n]*)\]\(arza:([0-9a-fA-F-]{36})\)/g
const ARZA_HREF = /^arza:([0-9a-fA-F-]{36})$/

const mac = typeof navigator !== "undefined" && /Mac|iPhone|iPad/.test(navigator.platform)
const tabHint = `${mac ? "⌘" : "Ctrl"}+click to open`

type FoundLink = { from: number; to: number; href: string }

function linkAt(state: EditorState, pos: number): FoundLink | null {
  const tree = syntaxTree(state)
  for (const side of [1, -1] as const) {
    for (let n: ReturnType<typeof tree.resolveInner> | null = tree.resolveInner(pos, side); n; n = n.parent) {
      if (n.name === "Image") break
      if (n.name === "Link" || n.name === "Autolink") {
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

function webHref(raw: string): string | null {
  const s = raw.trim()
  if (/^(https?:\/\/|mailto:|tel:)/i.test(s)) return s
  if (/^www\./i.test(s)) return `https://${s}`
  if (/^[^\s@/:]+@[^\s@/]+\.[^\s@/]+$/.test(s)) return `mailto:${s}`
  return null
}

const arzaId = (href: string) => ARZA_HREF.exec(href.trim())?.[1]

const openInTab = (href: string) => window.open(href, "_blank", "noopener,noreferrer")

const arzaPage = (id: string) => `/open/${id}`

class LinkWidget extends WidgetType {
  constructor(
    readonly id: string,
    readonly text: string,
  ) {
    super()
  }
  eq(other: LinkWidget) {
    return other.id === this.id && other.text === this.text
  }
  toDOM() {
    const el = document.createElement("span")
    el.className = "cm-arza-link"
    el.textContent = this.text
    el.dataset.arzaId = this.id
    el.title = "Open · Alt+click to edit"
    return el
  }
  ignoreEvent() {
    return false
  }
}

const focusChanged = StateEffect.define<boolean>()

const editorFocused = StateField.define<boolean>({
  create: () => false,
  update(value, tr) {
    for (const e of tr.effects) if (e.is(focusChanged)) value = e.value
    return value
  },
})

function linkBubble(hooks: EditorHooks): Extension {
  const make = (link: FoundLink): Tooltip | null => {
    const id = arzaId(link.href)
    const web = id ? null : webHref(link.href)
    if (!id && !web) return null
    return {
      pos: link.from,
      above: true,
      create: () => {
        const dom = document.createElement("div")
        dom.className = "cm-link-bubble"
        dom.addEventListener("mousedown", (e) => e.preventDefault())
        const a = document.createElement("a")
        a.textContent = id ? "Open" : "Open ↗"
        if (id) {
          a.href = arzaPage(id)
          a.addEventListener("click", (e) => {
            if (e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return
            e.preventDefault()
            hooks.onOpenEntity(id)
          })
        } else {
          a.href = web!
          a.target = "_blank"
          a.rel = "noopener noreferrer"
          const where = document.createElement("span")
          where.textContent = web!.replace(/^(https?:\/\/(www\.)?|mailto:|tel:)/i, "").replace(/\/$/, "")
          dom.append(a, where)
          return { dom }
        }
        dom.append(a)
        return { dom }
      },
    }
  }
  const bubble = StateField.define<{ key: string; tooltip: Tooltip | null }>({
    create: () => ({ key: "", tooltip: null }),
    update(prev, tr) {
      const sel = tr.state.selection.main
      const link = tr.state.field(editorFocused) && sel.empty ? linkAt(tr.state, sel.head) : null
      const key = link ? `${link.from}:${link.href}` : ""
      if (key === prev.key) return prev
      return { key, tooltip: link ? make(link) : null }
    },
    provide: (f) => showTooltip.from(f, (v) => v.tooltip),
  })
  return [editorFocused, EditorView.focusChangeEffect.of((_state, focusing) => focusChanged.of(focusing)), bubble]
}

function arzaLinks(hooks: EditorHooks): Extension {
  const rawMark = Decoration.mark({ class: "cm-arza-link-raw" })
  const webMark = Decoration.mark({ attributes: { title: tabHint } })
  const bareMark = Decoration.mark({ class: "cm-web-url", attributes: { title: tabHint } })

  const build = (view: EditorView): DecorationSet => {
    const { state } = view
    const ranges: Range<Decoration>[] = []
    const sel = state.selection.main
    for (const { from, to } of view.visibleRanges) {
      const text = state.doc.sliceString(from, to)
      for (const m of text.matchAll(LINK_RE)) {
        const start = from + m.index!
        const end = start + m[0].length
        if (sel.from <= end && sel.to >= start) {
          ranges.push(rawMark.range(start, end))
        } else {
          ranges.push(Decoration.replace({ widget: new LinkWidget(m[2], m[1] || "Untitled") }).range(start, end))
        }
      }
      syntaxTree(state).iterate({
        from,
        to,
        enter: (node) => {
          if (node.name === "Image" || node.name === "FencedCode" || node.name === "CodeBlock" || node.name === "InlineCode") return false
          if (node.name === "Link" || node.name === "Autolink") {
            const url = node.node.getChild("URL")
            if (url && webHref(state.sliceDoc(url.from, url.to))) ranges.push(webMark.range(node.from, node.to))
            return false
          }
          if (node.name === "URL" && webHref(state.sliceDoc(node.from, node.to))) ranges.push(bareMark.range(node.from, node.to))
        },
      })
    }
    return Decoration.set(ranges, true)
  }

  const plugin = ViewPlugin.fromClass(
    class {
      decorations: DecorationSet
      constructor(view: EditorView) {
        this.decorations = build(view)
      }
      update(u: ViewUpdate) {
        if (u.docChanged || u.viewportChanged || u.selectionSet || syntaxTree(u.startState) !== syntaxTree(u.state))
          this.decorations = build(u.view)
      }
    },
    { decorations: (v) => v.decorations },
  )

  const editLink = (view: EditorView, el: HTMLElement) => {
    const at = view.posAtDOM(el)
    const m = /^\[([^\]\n]*)\]\(arza:/.exec(view.state.sliceDoc(at, at + 2000))
    if (!m) return
    view.focus()
    view.dispatch({ selection: { anchor: at + 1 + m[1].length }, scrollIntoView: true })
  }

  let press: { timer: number; x: number; y: number; el: HTMLElement } | null = null
  let pressed = false
  let swallowUntil = 0
  let middle = false
  const cancelPress = () => {
    if (press) window.clearTimeout(press.timer)
    press = null
  }
  const widgetOf = (target: EventTarget | null) => (target instanceof Element ? target.closest<HTMLElement>("[data-arza-id]") : null)

  const events = EditorView.domEventHandlers({
    mousedown(event, view) {
      if (event.button !== 0 && event.button !== 1) return false
      const tab = event.button === 1 || event.metaKey || event.ctrlKey
      const widget = widgetOf(event.target)
      if (pressed || Date.now() < swallowUntil) {
        pressed = false
        swallowUntil = 0
        event.preventDefault()
        return true
      }
      if (widget) {
        if (event.altKey && !tab) return false
        event.preventDefault()
        middle = event.button === 1
        if (tab) openInTab(arzaPage(widget.dataset.arzaId!))
        else hooks.onOpenEntity(widget.dataset.arzaId!)
        return true
      }
      if (!tab) return false
      const pos = view.posAtCoords({ x: event.clientX, y: event.clientY })
      if (pos == null) return false
      const link = linkAt(view.state, pos)
      if (!link || pos < link.from || pos > link.to) return false
      const edge = pos === link.to ? view.coordsAtPos(pos, -1) : null
      if (edge && event.clientX > edge.right + 2) return false
      const id = arzaId(link.href)
      const href = id ? arzaPage(id) : webHref(link.href)
      if (!href) return false
      event.preventDefault()
      middle = event.button === 1
      openInTab(href)
      return true
    },
    mouseup(event) {
      if (event.button !== 1 || !middle) return false
      event.preventDefault()
      return true
    },
    auxclick(event) {
      if (event.button !== 1 || !middle) return false
      middle = false
      event.preventDefault()
      return true
    },
    touchstart(event, view) {
      cancelPress()
      const el = widgetOf(event.target)
      if (!el || event.touches.length !== 1) return false
      const t = event.touches[0]
      press = {
        el,
        x: t.clientX,
        y: t.clientY,
        timer: window.setTimeout(() => {
          press = null
          pressed = true
          editLink(view, el)
        }, 500),
      }
      return false
    },
    touchmove(event) {
      const t = event.touches[0]
      if (press && t && Math.hypot(t.clientX - press.x, t.clientY - press.y) > 10) cancelPress()
      return false
    },
    touchend(event) {
      cancelPress()
      if (!pressed) return false
      pressed = false
      swallowUntil = Date.now() + 800
      event.preventDefault()
      return true
    },
    touchcancel() {
      cancelPress()
      return false
    },
    contextmenu(event, view) {
      const el = widgetOf(event.target)
      if (!el || (!press && !pressed)) return false
      event.preventDefault()
      if (press) {
        cancelPress()
        pressed = true
        editLink(view, el)
      }
      return true
    },
  })

  return [plugin, events, linkBubble(hooks)]
}

function wrap(marker: string) {
  return (view: EditorView) => {
    view.dispatch(
      view.state.changeByRange((range) => {
        const text = view.state.sliceDoc(range.from, range.to)
        const insert = marker + text + marker
        return {
          changes: { from: range.from, to: range.to, insert },
          range: EditorSelection.range(range.from + marker.length, range.to + marker.length),
        }
      }),
    )
    return true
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
}

const hiddenMarks = new Set(["HeaderMark", "EmphasisMark", "StrikethroughMark", "CodeMark"])

function livePreview(): Extension {
  const hide = Decoration.replace({})
  const bullet = Decoration.replace({ widget: new BulletWidget() })
  const build = (view: EditorView): DecorationSet => {
    const { state } = view
    const active = new Set<number>()
    for (const r of view.hasFocus ? state.selection.ranges : []) {
      for (let l = state.doc.lineAt(r.from).number; l <= state.doc.lineAt(r.to).number; l++) active.add(l)
    }
    const builder = new RangeSetBuilder<Decoration>()
    for (const { from, to } of view.visibleRanges) {
      syntaxTree(state).iterate({
        from,
        to,
        enter: (node) => {
          if (node.name === "FencedCode" || node.name === "CodeBlock") return false
          if (!hiddenMarks.has(node.name) && node.name !== "ListMark") return
          const line = state.doc.lineAt(node.from)
          if (active.has(line.number)) return
          if (node.name === "ListMark") {
            const mark = state.doc.sliceString(node.from, node.to)
            if (mark === "-" || mark === "*" || mark === "+") builder.add(node.from, node.to, bullet)
            return
          }
          const end = node.name === "HeaderMark" && state.doc.sliceString(node.to, node.to + 1) === " " ? node.to + 1 : node.to
          if (end > node.from) builder.add(node.from, end, hide)
        },
      })
    }
    return builder.finish()
  }
  return ViewPlugin.fromClass(
    class {
      decorations: DecorationSet
      constructor(view: EditorView) {
        this.decorations = build(view)
      }
      update(u: ViewUpdate) {
        if (u.docChanged || u.viewportChanged || u.selectionSet || u.focusChanged || syntaxTree(u.startState) !== syntaxTree(u.state)) {
          this.decorations = build(u.view)
        }
      }
    },
    { decorations: (v) => v.decorations },
  )
}

export function editorExtensions(hooks: EditorHooks, onChange: (value: string) => void, placeholderText = "Start writing…"): Extension[] {
  return [
    history(),
    drawSelection(),
    closeBrackets(),
    autocompletion({ override: [linkCompletion], activateOnTyping: true, icons: false }),
    EditorView.lineWrapping,
    markdown({ base: markdownLanguage }),
    syntaxHighlighting(highlight),
    highlightSelectionMatches(),
    placeholder(placeholderText),
    keymap.of([
      { key: "Mod-b", run: wrap("**") },
      { key: "Mod-i", run: wrap("*") },
      ...closeBracketsKeymap,
      ...defaultKeymap,
      ...historyKeymap,
      ...searchKeymap,
      indentWithTab,
    ]),
    arzaLinks(hooks),
    livePreview(),
    theme,
    EditorView.updateListener.of((u) => {
      if (u.docChanged && !u.transactions.some((tr) => tr.annotation(externalUpdate))) {
        onChange(u.state.doc.toString())
      }
    }),
  ]
}

// Marks transactions that apply a newer server copy, so they are not echoed back as edits.
export const externalUpdate = Annotation.define<boolean>()
