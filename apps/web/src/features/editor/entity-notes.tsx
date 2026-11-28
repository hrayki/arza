import { useQueryClient } from "@tanstack/react-query"
import { useEffect, useMemo, useRef, useState } from "react"
import { toast } from "sonner"
import { api, ApiError, unwrap, type Entity } from "@/api/client"
import { keys, searchEntities } from "@/api/hooks"
import { useOpenEntity } from "@/lib/open-entity"
import { LazyMarkdownEditor } from "./lazy-editor"
import type { MarkdownEditorHandle } from "./markdown-editor"

export async function resolveLinks(ids: string[]) {
  const found = await Promise.all(
    ids.map((id) =>
      unwrap(api.GET("/api/v1/entities/{id}", { params: { path: { id } } })).then(
        (r) => ({ id: r.entity.id, title: r.entity.title, deleted: false }),
        (err) => {
          if (err instanceof ApiError && err.status === 404) return null
          throw err
        },
      ),
    ),
  )
  return found.filter((l) => l !== null)
}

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
      qc.invalidateQueries({ queryKey: ["backlinks"] })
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

  const hooks = useMemo(
    () => ({
      onOpenEntity: (id: string) => openEntity(id),
      searchLinks: async (q: string) =>
        (await searchEntities(q, [], 8)).filter((r) => r.id !== entity.id).map((r) => ({ id: r.id, title: r.title, type: r.type })),
      createLinkedNote: async (t: string) => {
        const e = await unwrap(api.POST("/api/v1/entities", { body: { type: "note", title: t, body: "" } }))
        qc.invalidateQueries({ queryKey: keys.tree })
        return { id: e.id, title: e.title, type: e.type }
      },
      resolveLinks,
    }),
    [entity.id, openEntity, qc],
  )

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
        {...hooks}
      />
    </div>
  )
}
