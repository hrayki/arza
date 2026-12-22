import { EditorState, Transaction } from "@codemirror/state"
import { EditorView } from "@codemirror/view"
import { useEffect, useEffectEvent, useImperativeHandle, useRef, type Ref } from "react"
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
  ref?: Ref<MarkdownEditorHandle>
}

export function difference(from: string, to: string) {
  const most = Math.min(from.length, to.length)
  let start = 0
  while (start < most && from[start] === to[start]) start++
  let end = 0
  while (end < most - start && from[from.length - 1 - end] === to[to.length - 1 - end]) end++
  return { from: start, to: from.length - end, insert: to.slice(start, to.length - end) }
}

export function MarkdownEditor({ initialValue, onChange, onOpenEntity, autoFocus, placeholder, ref }: Props) {
  const host = useRef<HTMLDivElement>(null)
  const view = useRef<EditorView | null>(null)
  const latest = useRef({ onChange, onOpenEntity })
  latest.current = { onChange, onOpenEntity }

  const open = useEffectEvent((parent: HTMLElement) => {
    const hooks: EditorHooks = { onOpenEntity: (id) => latest.current.onOpenEntity(id) }
    const editor = new EditorView({
      parent,
      state: EditorState.create({
        doc: initialValue,
        extensions: editorExtensions(hooks, (value) => latest.current.onChange(value), placeholder),
      }),
    })
    if (autoFocus) editor.focus()
    return editor
  })
  useEffect(() => {
    if (!host.current) return
    const editor = open(host.current)
    view.current = editor
    return () => {
      editor.destroy()
      view.current = null
    }
  }, [])

  useImperativeHandle(ref, () => ({
    replace(value) {
      const v = view.current
      const shown = v?.state.sliceDoc() ?? value
      if (!v || shown === value) return
      v.dispatch({ changes: difference(shown, value), annotations: [externalUpdate.of(true), Transaction.addToHistory.of(false)] })
    },
    focus() {
      view.current?.focus()
    },
  }))

  return <div ref={host} className="min-h-[50vh]" />
}
