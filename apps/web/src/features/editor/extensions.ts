import { autocompletion, closeBrackets, closeBracketsKeymap, type CompletionContext, type CompletionResult } from "@codemirror/autocomplete"
import { defaultKeymap, history, historyKeymap, indentWithTab } from "@codemirror/commands"
import { markdown, markdownLanguage } from "@codemirror/lang-markdown"
import { HighlightStyle, syntaxHighlighting, syntaxTree } from "@codemirror/language"
import { highlightSelectionMatches, searchKeymap } from "@codemirror/search"
import { Annotation, EditorSelection, type Extension, RangeSetBuilder } from "@codemirror/state"
import {
  Decoration,
  type DecorationSet,
  drawSelection,
  EditorView,
  keymap,
  placeholder,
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

function arzaLinks(hooks: EditorHooks): Extension {
  const rawMark = Decoration.mark({ class: "cm-arza-link-raw" })

  const build = (view: EditorView): DecorationSet => {
    const builder = new RangeSetBuilder<Decoration>()
    const sel = view.state.selection.main
    for (const { from, to } of view.visibleRanges) {
      const text = view.state.doc.sliceString(from, to)
      for (const m of text.matchAll(LINK_RE)) {
        const start = from + m.index!
        const end = start + m[0].length
        if (sel.from <= end && sel.to >= start) {
          builder.add(start, end, rawMark)
        } else {
          builder.add(start, end, Decoration.replace({ widget: new LinkWidget(m[2], m[1] || "Untitled") }))
        }
      }
    }
    return builder.finish()
  }

  const plugin = ViewPlugin.fromClass(
    class {
      decorations: DecorationSet
      constructor(view: EditorView) {
        this.decorations = build(view)
      }
      update(u: ViewUpdate) {
        if (u.docChanged || u.viewportChanged || u.selectionSet) this.decorations = build(u.view)
      }
    },
    { decorations: (v) => v.decorations },
  )

  const clicks = EditorView.domEventHandlers({
    mousedown(event) {
      const el = (event.target as HTMLElement).closest<HTMLElement>("[data-arza-id]")
      if (!el || event.altKey || event.button !== 0) return false
      event.preventDefault()
      hooks.onOpenEntity(el.dataset.arzaId!)
      return true
    },
  })

  return [plugin, clicks]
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
