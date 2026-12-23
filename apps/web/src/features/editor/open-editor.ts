import { redo, redoDepth, undo, undoDepth } from "@codemirror/commands"
import { forceParsing } from "@codemirror/language"
import { EditorState, type Extension, Transaction } from "@codemirror/state"
import { EditorView } from "@codemirror/view"
import type { Around } from "./around"
import { attaching, type AttachHooks } from "./attach"
import { editorExtensions, externalUpdate, type OnChange } from "./extensions"
import { insertInto, type Insertion } from "./insert"

const parsedAtOnce = 100

export function difference(from: string, to: string) {
  const most = Math.min(from.length, to.length)
  let start = 0
  while (start < most && from[start] === to[start]) start++
  let end = 0
  while (end < most - start && from[from.length - 1 - end] === to[to.length - 1 - end]) end++
  return { from: start, to: from.length - end, insert: to.slice(start, to.length - end) }
}

export type Opening = {
  parent: HTMLElement
  text: string
  placeholder?: string
  around: Around
  onChange: OnChange
  more?: Extension
} & Omit<AttachHooks, "say">

export function openEditor({ parent, text, placeholder, around, onChange, more = [], ...hooks }: Opening) {
  const files = attaching({ ...hooks, say: around.say })
  const view = new EditorView({
    parent,
    state: EditorState.create({ doc: text, extensions: [editorExtensions(around, onChange, placeholder), files.extension, more] }),
  })
  forceParsing(view, view.viewport.to, parsedAtOnce)
  return {
    view,
    replace(value: string) {
      const shown = view.state.sliceDoc()
      if (shown === value) return
      view.dispatch({ changes: difference(shown, value), annotations: [externalUpdate.of(true), Transaction.addToHistory.of(false)] })
    },
    insert: (what: Insertion) => insertInto(view, what),
    attach: (picked: File[]) => files.attach(view, picked),
    attachAtTheEnd: (picked: File[]) => files.attach(view, picked, view.state.doc.length, true),
    undo: () => undo(view),
    redo: () => redo(view),
    can: () => ({ undo: undoDepth(view.state) > 0, redo: redoDepth(view.state) > 0 }),
  }
}

export type OpenEditor = ReturnType<typeof openEditor>
