import { useEffect, useRef, useState, type Ref } from "react"
import type { Edits } from "@/lib/edits"
import { useOpenEntity } from "@/lib/open-entity"
import type { MarkdownEditorHandle } from "./markdown-editor"

let loaded: typeof import("./markdown-editor") | undefined

const load = async () => (loaded ??= await import("./markdown-editor"))

export const preloadEditor = () => load().catch(() => undefined)

function useEditor() {
  const [editor, setEditor] = useState(loaded)
  const [failed, setFailed] = useState<Error>()
  useEffect(() => {
    if (!editor) load().then(setEditor, setFailed)
  }, [editor])
  if (failed) throw failed
  return editor
}

export function BodyEditor({
  edits,
  placeholder,
  autoFocus,
  ref,
}: {
  edits: Edits
  placeholder?: string
  autoFocus?: boolean
  ref?: Ref<MarkdownEditorHandle>
}) {
  const editor = useEditor()
  const own = useRef<MarkdownEditorHandle>(null)
  const openEntity = useOpenEntity()
  const body = edits.text("body")
  useEffect(() => {
    own.current?.replace(edits.text("body"))
  }, [edits, edits.replaced])
  if (!editor)
    return (
      <div className="min-h-[50vh] pt-1 text-[16px] leading-[1.7] whitespace-pre-wrap">
        {body || <span className="text-muted-foreground">{placeholder}</span>}
      </div>
    )
  return (
    <editor.MarkdownEditor
      key={edits.id}
      ref={(handle) => {
        own.current = handle
        if (typeof ref === "function") return ref(handle)
        if (ref) ref.current = handle
      }}
      initialValue={body}
      placeholder={placeholder}
      autoFocus={autoFocus}
      onChange={(value) => edits.edit({ body: value })}
      onOpenEntity={openEntity}
    />
  )
}
