import { autocompletion, closeBrackets, closeBracketsKeymap, type CompletionContext, type CompletionResult } from "@codemirror/autocomplete"
import { defaultKeymap, history, historyKeymap, indentWithTab } from "@codemirror/commands"
import { cssLanguage } from "@codemirror/lang-css"
import { htmlLanguage } from "@codemirror/lang-html"
import { javascriptLanguage, jsxLanguage, tsxLanguage, typescriptLanguage } from "@codemirror/lang-javascript"
import { markdown, markdownLanguage } from "@codemirror/lang-markdown"
import { type Language, syntaxHighlighting } from "@codemirror/language"
import { highlightSelectionMatches, searchKeymap } from "@codemirror/search"
import { Annotation, EditorSelection, type Extension, Prec } from "@codemirror/state"
import { drawSelection, EditorView, keymap, placeholder } from "@codemirror/view"
import { styleTags, tags } from "@lezer/highlight"
import { searchItems } from "@/api/items"
import { api, unwrap } from "@/api/client"
import { lookOf } from "@/lib/type-icon"
import { blocks } from "./blocks"
import { drawn, tick } from "./drawn"
import { watchFocus } from "./focus"
import { followLink, type LinkHooks, links } from "./links"
import { mathSyntax } from "./maths-syntax"
import { highlight, theme } from "./theme"

const quietTasks = { props: [styleTags({ TaskMarker: tags.processingInstruction })] }

const enoughToSearch = 2

async function linkCompletion(ctx: CompletionContext): Promise<CompletionResult | null> {
  const before = ctx.matchBefore(/\[\[[^[\]\n]*$/)
  if (!before) return null
  const q = before.text.slice(2).trim()
  const found = await (
    q.length >= enoughToSearch ? searchItems(q, undefined, 12) : unwrap(api.GET("/api/v1/entities", { params: { query: { limit: 12 } } }))
  ).catch(() => [])
  const usable = found.filter((it) => it.type !== "folder" && it.type !== "file_folder" && it.title)
  if (!usable.length) return null
  return {
    from: before.from,
    filter: false,
    options: usable.map((it) => ({
      label: it.title,
      detail: lookOf(it.type).name,
      apply: (view, _completion, from, to) => {
        const after = view.state.doc.sliceString(to, to + 2)
        const end = after === "]]" ? to + 2 : to
        const text = `[${it.title.replace(/[[\]]/g, "")}](arza:${it.id})`
        view.dispatch({ changes: { from, to: end, insert: text }, selection: { anchor: from + text.length } })
      },
    })),
  }
}

function wrap(marker: string) {
  return (view: EditorView) => {
    view.dispatch(
      view.state.changeByRange((range) => {
        const text = view.state.sliceDoc(range.from, range.to)
        return {
          changes: { from: range.from, to: range.to, insert: marker + text + marker },
          range: EditorSelection.range(range.from + marker.length, range.to + marker.length),
        }
      }),
    )
    return true
  }
}

const languages: Record<string, Language> = {
  js: javascriptLanguage,
  javascript: javascriptLanguage,
  json: javascriptLanguage,
  jsx: jsxLanguage,
  ts: typescriptLanguage,
  typescript: typescriptLanguage,
  tsx: tsxLanguage,
  html: htmlLanguage,
  css: cssLanguage,
}

export type EditorHooks = LinkHooks & { onChange: (value: string) => void }

export const externalUpdate = Annotation.define<boolean>()

export function editorExtensions(hooks: EditorHooks, placeholderText = "Start writing…"): Extension[] {
  return [
    history(),
    drawSelection(),
    closeBrackets(),
    autocompletion({ override: [linkCompletion], activateOnTyping: true, icons: false }),
    EditorView.lineWrapping,
    markdown({
      base: markdownLanguage,
      extensions: [mathSyntax, quietTasks],
      codeLanguages: (info) => languages[info.trim().toLowerCase()] ?? null,
    }),
    syntaxHighlighting(highlight),
    highlightSelectionMatches(),
    placeholder(placeholderText),
    watchFocus,
    blocks,
    drawn,
    links(hooks),
    Prec.highest(
      keymap.of([
        {
          key: "Mod-Enter",
          run: (view) => tick(view, view.state.selection.main.head) || followLink(view, hooks),
        },
      ]),
    ),
    keymap.of([
      { key: "Mod-b", run: wrap("**") },
      { key: "Mod-i", run: wrap("*") },
      ...closeBracketsKeymap,
      ...defaultKeymap,
      ...historyKeymap,
      ...searchKeymap,
      indentWithTab,
    ]),
    theme,
    EditorView.contentAttributes.of({ spellcheck: "true", autocorrect: "on", autocapitalize: "sentences" }),
    EditorView.updateListener.of((u) => {
      if (u.docChanged && !u.transactions.some((tr) => tr.annotation(externalUpdate))) hooks.onChange(u.state.doc.toString())
    }),
  ]
}
