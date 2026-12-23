import { useQueryClient } from "@tanstack/react-query"
import { useEffect, useRef, useState, type Ref } from "react"
import { addToBody } from "@/lib/editing"
import type { Edits } from "@/lib/edits"
import { useOpenEntity } from "@/lib/open-entity"
import type { MarkdownEditorHandle } from "./markdown-editor"
import { uploadFor } from "./uploads"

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

const looks = {
  page: "[--editor-below:2rem] [--editor-font:var(--font-reading)] [--editor-size:18px] min-h-[45vh] max-md:[--editor-size:17px]",
  box: "[--editor-below:0px] [--editor-font:var(--font-sans)] [--editor-size:15px] max-md:[--editor-size:16px]",
}

export function BodyEditor({
  edits,
  placeholder,
  autoFocus,
  look = "box",
  ref,
}: {
  edits: Edits
  placeholder?: string
  autoFocus?: boolean
  look?: keyof typeof looks
  ref?: Ref<MarkdownEditorHandle>
}) {
  const editor = useEditor()
  const own = useRef<MarkdownEditorHandle>(null)
  const openEntity = useOpenEntity()
  const qc = useQueryClient()
  const body = edits.text("body")
  useEffect(() => {
    own.current?.replace(edits.text("body"))
  }, [edits, edits.replaced])
  return (
    <div className={looks[look]}>
      {editor ? (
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
          upload={(file, onProgress) => uploadFor(qc, edits.item, file, onProgress)}
          onLate={(markdown) => void addToBody(edits.id, markdown)}
        />
      ) : (
        <div className="pt-1 font-(family-name:--editor-font) text-(length:--editor-size) leading-[1.62] whitespace-pre-wrap">
          {body || <span className="text-muted-foreground">{placeholder}</span>}
        </div>
      )}
    </div>
  )
}
