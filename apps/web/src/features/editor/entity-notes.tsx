import { useQueryClient } from "@tanstack/react-query"
import { useEffect, useRef, useState } from "react"
import { toast } from "sonner"
import { api, ApiError, unwrap, type Entity } from "@/api/client"
import { keys } from "@/api/hooks"
import { Button } from "@/components/ui/button"
import { useOpenEntity } from "@/lib/open-entity"
import { LazyMarkdownEditor } from "./lazy-editor"
import type { MarkdownEditorHandle } from "./markdown-editor"

class Conflict extends Error {
  constructor(readonly latest: Entity) {
    super("Changed somewhere else")
  }
}

const patchBody = (id: string, body: string, version: number) =>
  unwrap(api.PATCH("/api/v1/entities/{id}", { params: { path: { id } }, body: { body, expected_version: version } }))

const fetchLatest = async (id: string) => (await unwrap(api.GET("/api/v1/entities/{id}", { params: { path: { id } } }))).entity

async function saveBody(id: string, body: string, version: number, base: string) {
  try {
    return await patchBody(id, body, version)
  } catch (err) {
    if (!(err instanceof ApiError && err.isConflict)) throw err
    const latest = await fetchLatest(id)
    if ((latest.body ?? "") !== base) throw new Conflict(latest)
    return patchBody(id, body, latest.version)
  }
}

export function EntityNotes({ entity, placeholder, short }: { entity: Entity; placeholder?: string; short?: boolean }) {
  const qc = useQueryClient()
  const openEntity = useOpenEntity()
  const editor = useRef<MarkdownEditorHandle>(null)
  const pending = useRef<string | null>(null)
  const inFlight = useRef(false)
  const timer = useRef<number | undefined>(undefined)
  const lastSaved = useRef(entity.body ?? "")
  const version = useRef(entity.version)
  const [state, setState] = useState<"saved" | "saving" | "pending" | "error">("saved")
  const [error, setError] = useState("")
  const [conflict, setConflict] = useState<Entity | null>(null)
  const conflicted = useRef(false)

  const flush = async () => {
    window.clearTimeout(timer.current)
    const body = pending.current
    if (body === null || inFlight.current || conflicted.current) return
    pending.current = null
    inFlight.current = true
    setState("saving")
    let retry = 700
    try {
      const e = await saveBody(entity.id, body, version.current, lastSaved.current)
      lastSaved.current = body
      version.current = e.version
      qc.setQueryData(keys.entity(e.id), e)
      setError("")
      setState(pending.current === null ? "saved" : "pending")
    } catch (err) {
      if (pending.current === null) pending.current = body
      if (err instanceof Conflict) {
        conflicted.current = true
        setConflict(err.latest)
        setState("error")
        return
      }
      setError(err instanceof Error ? err.message : "Couldn't save")
      setState("error")
      retry = 5000
    } finally {
      inFlight.current = false
    }
    if (pending.current === null) return
    window.clearTimeout(timer.current)
    timer.current = window.setTimeout(flush, retry)
  }

  const resolve = (keep: "mine" | "theirs") => {
    if (!conflict) return
    conflicted.current = false
    lastSaved.current = conflict.body ?? ""
    version.current = conflict.version
    qc.setQueryData(keys.entity(conflict.id), conflict)
    setConflict(null)
    if (keep === "theirs") {
      pending.current = null
      editor.current?.replace(conflict.body ?? "")
      setState("saved")
    } else {
      void flush()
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
      saveBody(entity.id, body, version.current, lastSaved.current)
        .then((e) => qc.setQueryData(keys.entity(e.id), e))
        .catch((err) =>
          toast.error(
            err instanceof Conflict ? "Your last edit wasn't saved: it was changed somewhere else" : "Your last edit couldn't be saved",
            {
              description: body.slice(0, 200),
              duration: Infinity,
              action: { label: "Copy it", onClick: () => void navigator.clipboard.writeText(body) },
            },
          ),
        )
    }
  }, [entity.id])

  useEffect(() => {
    if (entity.version <= version.current || pending.current !== null || inFlight.current) return
    version.current = entity.version
    const body = entity.body ?? ""
    if (body !== lastSaved.current) {
      lastSaved.current = body
      editor.current?.replace(body)
    }
  }, [entity])

  return (
    <div className="relative">
      <span className="absolute -top-6 right-0 text-xs text-muted-foreground opacity-60">
        {conflict ? (
          ""
        ) : state === "error" ? (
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
      {conflict && (
        <div className="mb-3 flex flex-wrap items-center gap-x-3 gap-y-2 rounded-xl border border-ochre/40 bg-ochre-soft px-4 py-2.5 text-sm">
          <span className="min-w-0 flex-1">These notes were changed somewhere else while you were editing.</span>
          <span className="flex shrink-0 gap-2">
            <Button size="sm" variant="outline" onClick={() => resolve("theirs")}>
              Use their version
            </Button>
            <Button size="sm" onClick={() => resolve("mine")}>
              Keep mine
            </Button>
          </span>
        </div>
      )}
      <LazyMarkdownEditor
        key={entity.id}
        ref={editor}
        initialValue={entity.body ?? ""}
        placeholder={placeholder}
        short={short}
        onChange={(body) => {
          pending.current = body
          if (conflicted.current) return
          setState("pending")
          window.clearTimeout(timer.current)
          timer.current = window.setTimeout(flush, 700)
        }}
        onOpenEntity={openEntity}
      />
    </div>
  )
}
