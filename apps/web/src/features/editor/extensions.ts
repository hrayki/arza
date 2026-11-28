import {
  autocompletion,
  closeBrackets,
  closeBracketsKeymap,
  completionKeymap,
  type Completion,
  type CompletionContext,
  type CompletionResult,
} from "@codemirror/autocomplete"
import { defaultKeymap, history, historyKeymap, indentWithTab } from "@codemirror/commands"
import { markdown, markdownLanguage } from "@codemirror/lang-markdown"
import { HighlightStyle, syntaxHighlighting, syntaxTree } from "@codemirror/language"
import { highlightSelectionMatches, searchKeymap } from "@codemirror/search"
import { Annotation, EditorSelection, type Extension, RangeSetBuilder, StateEffect, StateField } from "@codemirror/state"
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

type LinkTarget = { id: string; title: string; type: string }
type LinkInfo = { id: string; title: string; deleted: boolean }

export type EditorHooks = {
  onOpenEntity: (id: string) => void
  searchLinks: (query: string) => Promise<LinkTarget[]>
  createLinkedNote: (title: string) => Promise<LinkTarget>
  resolveLinks: (ids: string[]) => Promise<LinkInfo[]>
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
  ".cm-arza-link-deleted": { color: "var(--muted-foreground)", textDecoration: "line-through" },
  ".cm-tooltip": {
    border: "1px solid var(--border)",
    backgroundColor: "var(--popover)",
    borderRadius: "8px",
    overflow: "hidden",
    boxShadow: "0 8px 24px rgb(0 0 0 / 0.12)",
  },
  ".cm-tooltip.cm-tooltip-autocomplete > ul": { fontFamily: "var(--font-sans)", maxHeight: "16rem" },
  ".cm-tooltip.cm-tooltip-autocomplete > ul > li": { padding: "4px 10px", lineHeight: "1.5" },
  ".cm-tooltip-autocomplete ul li[aria-selected]": {
    backgroundColor: "var(--accent)",
    color: "var(--accent-foreground)",
  },
  ".cm-completionDetail": { marginLeft: "0.75em", fontStyle: "normal", opacity: "0.55", fontSize: "0.85em" },
  ".cm-completionIcon": { display: "none" },
})

const LINK_RE = /\[([^\]\n]*)\]\(arza:([0-9a-fA-F-]{36})\)/g

const setLinkInfo = StateEffect.define<LinkInfo[]>()
const linkInfo = StateField.define<Map<string, LinkInfo>>({
  create: () => new Map(),
  update(value, tr) {
    for (const e of tr.effects) {
      if (e.is(setLinkInfo)) {
        value = new Map(value)
        for (const info of e.value) value.set(info.id, info)
      }
    }
    return value
  },
})

class LinkWidget extends WidgetType {
  constructor(
    readonly id: string,
    readonly text: string,
    readonly deleted: boolean,
  ) {
    super()
  }
  eq(other: LinkWidget) {
    return other.id === this.id && other.text === this.text && other.deleted === this.deleted
  }
  toDOM() {
    const el = document.createElement("span")
    el.className = this.deleted ? "cm-arza-link cm-arza-link-deleted" : "cm-arza-link"
    el.textContent = this.text
    el.dataset.arzaId = this.id
    el.title = this.deleted ? "In the trash · Alt+click to edit" : "Open · Alt+click to edit"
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
    const infos = view.state.field(linkInfo)
    for (const { from, to } of view.visibleRanges) {
      const text = view.state.doc.sliceString(from, to)
      for (const m of text.matchAll(LINK_RE)) {
        const start = from + m.index!
        const end = start + m[0].length
        const editing = sel.from <= end && sel.to >= start
        const info = infos.get(m[2].toLowerCase())
        const label = info?.title || m[1] || "Untitled"
        if (editing) {
          builder.add(start, end, rawMark)
        } else {
          builder.add(start, end, Decoration.replace({ widget: new LinkWidget(m[2], label, !!info?.deleted) }))
        }
      }
    }
    return builder.finish()
  }

  const plugin = ViewPlugin.fromClass(
    class {
      decorations: DecorationSet
      requested = new Set<string>()
      timer: number | undefined
      constructor(readonly view: EditorView) {
        this.decorations = build(view)
        this.resolve()
      }
      update(u: ViewUpdate) {
        const infoChanged = u.startState.field(linkInfo) !== u.state.field(linkInfo)
        if (u.docChanged || u.viewportChanged || u.selectionSet || infoChanged) this.decorations = build(u.view)
        if (u.docChanged) {
          window.clearTimeout(this.timer)
          this.timer = window.setTimeout(() => this.resolve(), 400)
        }
      }
      resolve() {
        const ids = new Set<string>()
        for (const m of this.view.state.doc.toString().matchAll(LINK_RE)) ids.add(m[2].toLowerCase())
        const missing = [...ids].filter((id) => !this.requested.has(id))
        if (!missing.length) return
        missing.forEach((id) => this.requested.add(id))
        hooks
          .resolveLinks(missing)
          .then((infos) => {
            const found = new Set(infos.map((i) => i.id.toLowerCase()))
            const all = [
              ...infos.map((i) => ({ ...i, id: i.id.toLowerCase() })),
              ...missing.filter((id) => !found.has(id)).map((id) => ({ id, title: "", deleted: true })),
            ]
            this.view.dispatch({ effects: setLinkInfo.of(all) })
          })
          .catch(() => missing.forEach((id) => this.requested.delete(id)))
      }
      destroy() {
        window.clearTimeout(this.timer)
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

  return [linkInfo, plugin, clicks]
}

function linkCompletion(hooks: EditorHooks) {
  const insertLink = (view: EditorView, target: LinkTarget, from: number, to: number) => {
    const after = view.state.sliceDoc(to, to + 2)
    const end = after === "]]" ? to + 2 : after.startsWith("]") ? to + 1 : to
    const label = (target.title || "Untitled").replace(/[[\]]/g, "")
    const text = `[${label}](arza:${target.id})`
    view.dispatch({
      changes: { from, to: end, insert: text },
      selection: EditorSelection.cursor(from + text.length),
      userEvent: "input.complete",
    })
  }

  return async (ctx: CompletionContext): Promise<CompletionResult | null> => {
    const m = ctx.matchBefore(/\[\[[^\]\n]*$/)
    if (!m) return null
    const query = m.text.slice(2)
    const results = await hooks.searchLinks(query)
    if (ctx.aborted) return null
    const options: Completion[] = results.map((r) => ({
      label: r.title || "Untitled",
      detail: r.type,
      apply: (view, _c, from, to) => insertLink(view, r, from, to),
    }))
    const trimmed = query.trim()
    if (trimmed && !results.some((r) => r.title.toLowerCase() === trimmed.toLowerCase())) {
      options.push({
        label: `Create note “${trimmed}”`,
        detail: "new",
        apply: (view, _c, from, to) => {
          hooks.createLinkedNote(trimmed).then((target) => {
            const current = view.state.sliceDoc(from, to)
            if (current.startsWith("[[")) insertLink(view, target, from, to)
          })
        },
      })
    }
    return { from: m.from, options, filter: false }
  }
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

export function editorExtensions(
  hooks: EditorHooks,
  onChange: (value: string) => void,
  placeholderText = "Start writing…  Type [[ to link to anything in Arza.",
): Extension[] {
  return [
    history(),
    drawSelection(),
    closeBrackets(),
    EditorView.lineWrapping,
    markdown({ base: markdownLanguage }),
    syntaxHighlighting(highlight),
    highlightSelectionMatches(),
    autocompletion({ override: [linkCompletion(hooks)], icons: false }),
    placeholder(placeholderText),
    keymap.of([
      { key: "Mod-b", run: wrap("**") },
      { key: "Mod-i", run: wrap("*") },
      ...closeBracketsKeymap,
      ...completionKeymap,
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
