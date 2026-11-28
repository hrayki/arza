import { EditorState } from "@codemirror/state"
import { EditorView } from "@codemirror/view"
import { useEffect, useImperativeHandle, useRef, type Ref } from "react"
import { editorExtensions, externalUpdate, type EditorHooks } from "./extensions"

export type MarkdownEditorHandle = {
  replace: (value: string) => void
  focus: () => void
}

type Props = EditorHooks & {
  initialValue: string
  onChange: (value: string) => void
  autoFocus?: boolean
  placeholder?: string
  readOnly?: boolean
  short?: boolean
  ref?: Ref<MarkdownEditorHandle>
}

export function MarkdownEditor({ initialValue, onChange, autoFocus, placeholder, readOnly, short, ref, ...hooks }: Props) {
  const host = useRef<HTMLDivElement>(null)
  const view = useRef<EditorView | null>(null)
  const latest = useRef({ onChange, hooks })
  latest.current = { onChange, hooks }

  useEffect(() => {
    const stable: EditorHooks = {
      onOpenEntity: (id) => latest.current.hooks.onOpenEntity(id),
      searchLinks: (q) => latest.current.hooks.searchLinks(q),
      createLinkedNote: (title) => latest.current.hooks.createLinkedNote(title),
      resolveLinks: (ids) => latest.current.hooks.resolveLinks(ids),
    }
    const v = new EditorView({
      parent: host.current!,
      state: EditorState.create({
        doc: initialValue,
        extensions: [
          editorExtensions(stable, (value) => latest.current.onChange(value), placeholder),
          readOnly ? [EditorState.readOnly.of(true), EditorView.editable.of(false)] : [],
        ],
      }),
    })
    view.current = v
    if (autoFocus) v.focus()
    return () => {
      v.destroy()
      view.current = null
    }
    // The editor owns its document after mount; remount (via key) to switch documents.
  }, [])

  useImperativeHandle(ref, () => ({
    replace(value) {
      const v = view.current
      if (!v || v.state.doc.toString() === value) return
      const head = Math.min(v.state.selection.main.head, value.length)
      v.dispatch({
        changes: { from: 0, to: v.state.doc.length, insert: value },
        selection: { anchor: head },
        annotations: externalUpdate.of(true),
      })
    },
    focus() {
      view.current?.focus()
    },
  }))

  return <div ref={host} className={short ? "min-h-24 [&_.cm-content]:pb-6!" : "min-h-[50vh]"} />
}
