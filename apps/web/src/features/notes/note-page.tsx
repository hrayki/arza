import { useQueryClient } from "@tanstack/react-query"
import { Link, useParams, useSearch } from "@tanstack/react-router"
import { ChevronRight } from "lucide-react"
import { useCallback, useEffect, useMemo, useRef, useState } from "react"
import { api, ApiError, unwrap, type Entity } from "@/api/client"
import { keys, useEntity, useTree } from "@/api/hooks"
import { Button } from "@/components/ui/button"
import { MarkdownEditor, type MarkdownEditorHandle } from "@/features/editor/markdown-editor"
import { useOpenEntity } from "@/lib/open-entity"
import { cn } from "@/lib/utils"
import { BackLink } from "@/components/page"
import { typedInto } from "./new-note"

export function NotePage() {
  const { noteId } = useParams({ from: "/app/notes/$noteId" })
  const { data: note, error } = useEntity(noteId)
  if (error instanceof ApiError && error.status === 404) {
    return <div className="p-10 text-sm text-muted-foreground">This note doesn’t exist (or was deleted).</div>
  }
  if (!note) return null
  return <NoteEditor key={noteId} note={note} />
}

type SaveState = "saved" | "pending" | "saving" | "error"

function NoteEditor({ note }: { note: Entity }) {
  const qc = useQueryClient()
  const openEntity = useOpenEntity()
  const { focus } = useSearch({ from: "/app/notes/$noteId" })
  const editor = useRef<MarkdownEditorHandle>(null)
  const titleInput = useRef<HTMLInputElement>(null)
  const [typed] = useState(() => (focus === "title" ? typedInto(note.id) : null))

  const [title, setTitle] = useState(note.title || typed?.title || "")
  const [saveState, setSaveState] = useState<SaveState>("saved")
  const [conflict, setConflict] = useState<Entity | null>(null)

  const version = useRef(note.version)
  const pending = useRef<{ title?: string; body?: string }>({})
  const inFlight = useRef(false)
  const timer = useRef<number | undefined>(undefined)

  const flush = useCallback(
    async (opts?: { force?: boolean }) => {
      window.clearTimeout(timer.current)
      if (inFlight.current || Object.keys(pending.current).length === 0) return
      const changes = pending.current
      pending.current = {}
      inFlight.current = true
      setSaveState("saving")
      try {
        const e = await unwrap(
          api.PATCH("/api/v1/entities/{id}", {
            params: { path: { id: note.id } },
            body: { ...changes, expected_version: opts?.force ? undefined : version.current },
          }),
        )
        version.current = e.version
        qc.setQueryData(keys.entity(e.id), e)
        if (changes.title !== undefined) qc.invalidateQueries({ queryKey: keys.tree })
        setSaveState(Object.keys(pending.current).length ? "pending" : "saved")
      } catch (err) {
        pending.current = { ...changes, ...pending.current }
        if (err instanceof ApiError && err.isConflict) {
          const latest = await unwrap(api.GET("/api/v1/entities/{id}", { params: { path: { id: note.id } } }))
          setConflict(latest.entity)
        }
        setSaveState("error")
      } finally {
        inFlight.current = false
      }
      if (Object.keys(pending.current).length && !opts?.force) schedule()
    },
    [note.id, qc],
  )

  const schedule = useCallback(() => {
    setSaveState("pending")
    window.clearTimeout(timer.current)
    timer.current = window.setTimeout(() => flush(), 600)
  }, [flush])

  const queue = (change: { title?: string; body?: string }) => {
    pending.current = { ...pending.current, ...change }
    if (!conflict) schedule()
  }

  useEffect(() => {
    if (!typed) return
    if (typed.title || typed.body) queue({ ...(typed.title ? { title: typed.title } : {}), ...(typed.body ? { body: typed.body } : {}) })
    if (typed.enter) editor.current?.focus()
    else titleInput.current?.setSelectionRange(typed.title.length, typed.title.length)
  }, [])

  useEffect(() => {
    const onUnload = (e: BeforeUnloadEvent) => {
      if (Object.keys(pending.current).length) {
        flush()
        e.preventDefault()
      }
    }
    window.addEventListener("beforeunload", onUnload)
    return () => {
      window.removeEventListener("beforeunload", onUnload)
      flush()
    }
  }, [flush])

  useEffect(() => {
    if (note.version <= version.current) return
    qc.invalidateQueries({ queryKey: keys.tree })
    if (inFlight.current || Object.keys(pending.current).length) return
    version.current = note.version
    setTitle(note.title)
    editor.current?.replace(note.body ?? "")
  }, [note, qc])

  const resolveConflict = (keep: "mine" | "theirs") => {
    if (!conflict) return
    if (keep === "theirs") {
      pending.current = {}
      version.current = conflict.version
      setTitle(conflict.title)
      editor.current?.replace(conflict.body ?? "")
      qc.setQueryData(keys.entity(conflict.id), conflict)
      setSaveState("saved")
    } else {
      version.current = conflict.version
      flush({ force: true })
    }
    setConflict(null)
  }

  return (
    <div className="flex h-full flex-col">
      <header className="flex h-11 shrink-0 items-center gap-2 px-4 text-xs text-muted-foreground max-md:px-2">
        <BackLink to="/notes" label="All notes" iconOnly className="-ml-0.5 rounded-md p-1.5 text-foreground md:hidden" />
        <Breadcrumb parentId={note.parent_id} />
        <div className="ml-auto">
          <SaveIndicator state={saveState} />
        </div>
      </header>

      {conflict && (
        <div className="mx-auto mb-2 flex w-full max-w-3xl items-center gap-3 rounded-xl border border-amber-500/40 bg-amber-500/10 px-4 py-2.5 text-sm">
          <span className="flex-1">This note was changed somewhere else while you were editing.</span>
          <Button size="sm" variant="outline" onClick={() => resolveConflict("theirs")}>
            Use their version
          </Button>
          <Button size="sm" onClick={() => resolveConflict("mine")}>
            Keep mine
          </Button>
        </div>
      )}

      <div className="min-h-0 flex-1 overflow-y-auto">
        <div className="mx-auto w-full max-w-3xl px-8 pt-6 pb-16 max-md:px-4 max-md:pt-2">
          <input
            ref={titleInput}
            value={title}
            autoFocus={focus === "title" && !typed?.enter}
            placeholder="Untitled"
            onChange={(e) => {
              setTitle(e.target.value)
              queue({ title: e.target.value })
            }}
            onKeyDown={(e) => {
              if (e.key === "Enter" || e.key === "ArrowDown") {
                e.preventDefault()
                editor.current?.focus()
              }
            }}
            className="w-full bg-transparent text-[32px] leading-tight font-bold tracking-tight max-md:text-[24px] outline-none placeholder:text-muted-foreground/50"
          />
          <div className="mt-4">
            <MarkdownEditor
              ref={editor}
              initialValue={note.body || typed?.body || ""}
              autoFocus={focus !== "title" || Boolean(typed?.enter)}
              onChange={(body) => queue({ body })}
              onOpenEntity={openEntity}
            />
          </div>
        </div>
      </div>
    </div>
  )
}

function Breadcrumb({ parentId }: { parentId?: string }) {
  const { data: items = [] } = useTree()
  const path = useMemo(() => {
    const byId = new Map(items.map((i) => [i.id, i]))
    const out: string[] = []
    let cur = parentId ? byId.get(parentId) : undefined
    while (cur && out.length < 10) {
      out.unshift(cur.title || "Untitled")
      cur = cur.parent_id ? byId.get(cur.parent_id) : undefined
    }
    return out
  }, [items, parentId])
  return (
    <div className="flex min-w-0 items-center gap-1 truncate">
      <Link to="/notes" className="hover:text-foreground hover:underline">
        Notes
      </Link>
      {path.map((p, i) => (
        <span key={i} className="flex items-center gap-1">
          <ChevronRight className="size-3 opacity-50" />
          {p}
        </span>
      ))}
    </div>
  )
}

function SaveIndicator({ state }: { state: SaveState }) {
  const label = { saved: "Saved", pending: "Editing…", saving: "Saving…", error: "Not saved" }[state]
  return <span className={cn("tabular-nums", state === "error" && "text-destructive", state === "saved" && "opacity-60")}>{label}</span>
}
