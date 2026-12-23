import { useEffect, useEffectEvent, useImperativeHandle, useRef, type Ref } from "react"
import { type Attached, type AttachHooks, oneAtATime } from "./attach"
import type { Insertion } from "./insert"
import { openEditor, type OpenEditor } from "./open-editor"
import { print, printsWhole } from "./print"
import { webAround } from "./web-around"

export type MarkdownEditorHandle = {
  replace: (value: string) => void
  focus: () => void
  insert: (what: Insertion) => void
  attach: (files: File[]) => void
  print: () => void
}

type Hooks = Omit<AttachHooks, "say" | "upload"> & {
  upload: (file: File, onProgress: (fraction: number) => void) => Promise<Attached>
  onChange: (value: string) => void
  onOpenEntity: (id: string) => void
}

type Props = Hooks & {
  initialValue: string
  autoFocus?: boolean
  placeholder?: string
  ref?: Ref<MarkdownEditorHandle>
}

export function MarkdownEditor({ initialValue, autoFocus, placeholder, ref, ...hooks }: Props) {
  const host = useRef<HTMLDivElement>(null)
  const editor = useRef<OpenEditor | null>(null)
  const latest = useRef<Hooks>(hooks)
  latest.current = hooks

  const open = useEffectEvent((parent: HTMLElement) => {
    const opened = openEditor({
      parent,
      text: initialValue,
      placeholder,
      around: webAround((id) => latest.current.onOpenEntity(id)),
      onChange: (update) => latest.current.onChange(update.state.doc.toString()),
      upload: oneAtATime((file, tell) => latest.current.upload(file, (sent) => tell({ sent }))),
      onLate: (markdown) => latest.current.onLate(markdown),
      more: printsWhole,
    })
    if (autoFocus) opened.view.focus()
    return opened
  })
  useEffect(() => {
    if (!host.current) return
    const opened = open(host.current)
    editor.current = opened
    return () => {
      opened.view.destroy()
      editor.current = null
    }
  }, [])

  useImperativeHandle(ref, () => ({
    replace: (value) => editor.current?.replace(value),
    focus: () => editor.current?.view.focus(),
    insert: (what) => editor.current?.insert(what),
    attach: (picked) => editor.current?.attach(picked),
    print() {
      if (editor.current) void print(editor.current.view)
    },
  }))

  return <div ref={host} className="h-full" />
}
