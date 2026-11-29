import { useQueryClient } from "@tanstack/react-query"
import { useEffect, useRef, useState } from "react"
import { toast } from "sonner"
import { api, unwrap, type Entity } from "@/api/client"
import { keys } from "@/api/hooks"
import { useOpenEntity } from "@/lib/open-entity"
import { LazyMarkdownEditor } from "./lazy-editor"
import type { MarkdownEditorHandle } from "./markdown-editor"

export function EntityNotes({ entity, placeholder, short }: { entity: Entity; placeholder?: string; short?: boolean }) {
  const qc = useQueryClient()
  const openEntity = useOpenEntity()
  const editor = useRef<MarkdownEditorHandle>(null)
  const pending = useRef<string | null>(null)
  const timer = useRef<number | undefined>(undefined)
  const lastSaved = useRef(entity.body ?? "")
  const [state, setState] = useState<"saved" | "saving" | "pending" | "error">("saved")
  const [error, setError] = useState("")

  const flush = async () => {
    window.clearTimeout(timer.current)
    const body = pending.current
    if (body === null) return
    pending.current = null
    setState("saving")
    try {
      const e = await unwrap(api.PATCH("/api/v1/entities/{id}", { params: { path: { id: entity.id } }, body: { body } }))
      lastSaved.current = body
      qc.setQueryData(keys.entity(e.id), e)
      setError("")
      setState(pending.current === null ? "saved" : "pending")
    } catch (err) {
      if (pending.current === null) pending.current = body
      setError(err instanceof Error ? err.message : "Couldn't save")
      setState("error")
      timer.current = window.setTimeout(flush, 5000)
    }
  }

  useEffect(() => {
    const onLeave = (e: BeforeUnloadEvent) => {
      if (pending.current !== null) e.preventDefault()
    }
    window.addEventListener("beforeunload", onLeave)
    return () => {
      window.removeEventListener("beforeunload", onLeave)
      const body = pending.current
      if (body === null) return
      window.clearTimeout(timer.current)
      unwrap(api.PATCH("/api/v1/entities/{id}", { params: { path: { id: entity.id } }, body: { body } }))
        .then((e) => qc.setQueryData(keys.entity(e.id), e))
        .catch(() => toast.error("Your last note edit couldn't be saved", { description: body.slice(0, 200) }))
    }
  }, [entity.id])

  useEffect(() => {
    const body = entity.body ?? ""
    if (pending.current === null && body !== lastSaved.current) {
      lastSaved.current = body
      editor.current?.replace(body)
    }
  }, [entity.body])

  return (
    <div className="relative">
      <span className="absolute -top-6 right-0 text-xs text-muted-foreground opacity-60">
        {state === "error" ? (
          <span className="text-destructive opacity-100" title={error}>
            Not saved, retrying…
          </span>
        ) : state === "saved" ? (
          ""
        ) : state === "saving" ? (
          "Saving…"
        ) : (
          "Editing…"
        )}
      </span>
      <LazyMarkdownEditor
        key={entity.id}
        ref={editor}
        initialValue={entity.body ?? ""}
        placeholder={placeholder}
        short={short}
        onChange={(body) => {
          pending.current = body
          setState("pending")
          window.clearTimeout(timer.current)
          timer.current = window.setTimeout(flush, 700)
        }}
        onOpenEntity={openEntity}
      />
    </div>
  )
}
