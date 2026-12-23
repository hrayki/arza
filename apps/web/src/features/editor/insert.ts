import { startCompletion } from "@codemirror/autocomplete"
import { EditorSelection } from "@codemirror/state"
import type { EditorView } from "@codemirror/view"

export type Insertion = "checklist" | "table" | "maths" | "code" | "heading" | "link"

function onOwnLines(view: EditorView, text: string, cursor: number) {
  const { state } = view
  const line = state.doc.lineAt(state.selection.main.head)
  const empty = !line.text.trim()
  const from = empty ? line.from : line.to
  const above = line.number > 1 && empty && state.doc.line(line.number - 1).text.trim() ? "\n" : ""
  const before = empty ? above : "\n\n"
  view.dispatch({
    changes: { from, to: line.to, insert: `${before}${text}\n` },
    selection: { anchor: from + before.length + cursor },
    scrollIntoView: true,
    userEvent: "input",
  })
}

function atLineStart(view: EditorView, mark: string, already: RegExp) {
  const { state } = view
  const { from, to } = state.selection.main
  const changes = []
  for (let n = state.doc.lineAt(from).number; n <= state.doc.lineAt(to).number; n++) {
    const line = state.doc.line(n)
    const had = already.exec(line.text)
    const at = line.from + (line.text.length - line.text.trimStart().length)
    changes.push({ from: at, to: had ? line.from + had[0].length : at, insert: mark })
  }
  const set = state.changes(changes)
  view.dispatch({ changes: set, selection: state.selection.map(set, 1), userEvent: "input" })
}

export function insertInto(view: EditorView, what: Insertion) {
  switch (what) {
    case "checklist":
      atLineStart(view, "- [ ] ", /^\s*(?:[-*+]|\d+[.)])\s+(?:\[[ xX]\]\s+)?/)
      break
    case "heading":
      atLineStart(view, "## ", /^#{1,6}\s+/)
      break
    case "table":
      onOwnLines(view, "|  |  |\n| --- | --- |\n|  |  |", 2)
      break
    case "maths":
      onOwnLines(view, "$$\n\n$$", 3)
      break
    case "code":
      onOwnLines(view, "```\n\n```", 4)
      break
    case "link": {
      const { head } = view.state.selection.main
      view.dispatch({ changes: { from: head, insert: "[[" }, selection: EditorSelection.cursor(head + 2), userEvent: "input" })
      startCompletion(view)
    }
  }
  view.focus()
}
