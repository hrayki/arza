import { EditorState, Transaction } from "@codemirror/state"
import { EditorView } from "@codemirror/view"
import { useEffect, useEffectEvent, useImperativeHandle, useRef, useState, type Ref } from "react"
import { attaching, type AttachHooks } from "./attach"
import { editorExtensions, externalUpdate, type EditorHooks } from "./extensions"
import { insertInto, type Insertion } from "./insert"
import { print, printsWhole } from "./print"

export type MarkdownEditorHandle = {
  replace: (value: string) => void
  focus: () => void
  insert: (what: Insertion) => void
  attach: (files: File[]) => void
  print: () => void
}

type Hooks = EditorHooks & AttachHooks

type Props = Hooks & {
  initialValue: string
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

export function MarkdownEditor({ initialValue, autoFocus, placeholder, ref, ...hooks }: Props) {
  const host = useRef<HTMLDivElement>(null)
  const view = useRef<EditorView | null>(null)
  const latest = useRef<Hooks>(hooks)
  latest.current = hooks
  const [files] = useState(() =>
    attaching({
      upload: (file, onProgress) => latest.current.upload(file, onProgress),
      onLate: (markdown) => latest.current.onLate(markdown),
    }),
  )

  const open = useEffectEvent((parent: HTMLElement) => {
    const editor = new EditorView({
      parent,
      state: EditorState.create({
        doc: initialValue,
        extensions: [
          editorExtensions(
            {
              onOpenEntity: (id) => latest.current.onOpenEntity(id),
              onChange: (value) => latest.current.onChange(value),
            },
            placeholder,
          ),
          files.extension,
          printsWhole,
        ],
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
    insert(what) {
      if (view.current) insertInto(view.current, what)
    },
    attach(picked) {
      if (view.current) files.attach(view.current, picked)
    },
    print() {
      if (view.current) void print(view.current)
    },
  }))

  return <div ref={host} className="h-full" />
}
