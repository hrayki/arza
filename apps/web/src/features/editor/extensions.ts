import { autocompletion, closeBrackets, closeBracketsKeymap, type CompletionContext, type CompletionResult } from "@codemirror/autocomplete"
import { defaultKeymap, history, historyKeymap, indentWithTab } from "@codemirror/commands"
import { cssLanguage } from "@codemirror/lang-css"
import { htmlLanguage } from "@codemirror/lang-html"
import { javascriptLanguage, jsxLanguage, tsxLanguage, typescriptLanguage } from "@codemirror/lang-javascript"
import { markdown, markdownLanguage } from "@codemirror/lang-markdown"
import { type Language, syntaxHighlighting } from "@codemirror/language"
import { highlightSelectionMatches, searchKeymap } from "@codemirror/search"
import { Annotation, EditorSelection, type Extension, Prec } from "@codemirror/state"
import { drawSelection, EditorView, keymap, placeholder, type ViewUpdate } from "@codemirror/view"
import { styleTags, tags } from "@lezer/highlight"
import { around, type Around, aroundOf } from "./around"
import { blocks } from "./blocks"
import { drawn, tick } from "./drawn"
import { watchFocus } from "./focus"
import { followLink, links } from "./links"
import { mathSyntax } from "./maths-syntax"
import { highlight, theme } from "./theme"

const quietTasks = { props: [styleTags({ TaskMarker: tags.processingInstruction })] }

async function linkCompletion(ctx: CompletionContext): Promise<CompletionResult | null> {
  const before = ctx.matchBefore(/\[\[[^[\]\n]*$/)
  if (!before) return null
  const found = await aroundOf(ctx.state)
    .find(before.text.slice(2).trim())
    .catch(() => [])
  if (!found.length) return null
  return {
    from: before.from,
    filter: false,
    options: found.map((it) => ({
      label: it.title,
      detail: it.kind,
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

export type OnChange = (update: ViewUpdate) => void

export const externalUpdate = Annotation.define<boolean>()

export function editorExtensions(given: Around, onChange: OnChange, placeholderText = "Start writing…"): Extension[] {
  return [
    around.of(given),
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
    links(),
    Prec.highest(
      keymap.of([
        {
          key: "Mod-Enter",
          run: (view) => tick(view, view.state.selection.main.head) || followLink(view),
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
      if (u.docChanged && !u.transactions.some((tr) => tr.annotation(externalUpdate))) onChange(u)
    }),
  ]
}
