import { useQueryClient } from "@tanstack/react-query"
import { Link, useNavigate, useParams, useSearch } from "@tanstack/react-router"
import { Check, ChevronRight, FolderInput, Lock, MoreHorizontal, Trash2 } from "lucide-react"
import { useCallback, useEffect, useMemo, useRef, useState } from "react"
import { toast } from "sonner"
import { api, ApiError, unwrap, type Entity, type EntitySummary } from "@/api/client"
import { keys, useAILock, useDeleteEntity, useEntity, useTree, useUpdateEntity } from "@/api/hooks"
import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { MarkdownEditor, type MarkdownEditorHandle } from "@/features/editor/markdown-editor"
import { useOpenEntity } from "@/lib/open-entity"
import { cn } from "@/lib/utils"
import { BackLink, barButton } from "@/components/page"
import { EntityLinksSection } from "@/components/entity-links"
import { typedInto } from "./new-note"
import { restore } from "./note-tree"
import { useDocumentTitle } from "@/lib/document-title"

export function NotePage() {
  const { noteId } = useParams({ from: "/app/notes/$noteId" })
  const { data: note, error } = useEntity(noteId)
  useDocumentTitle(note ? note.title || "Untitled" : undefined)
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
        <div className="ml-auto flex shrink-0 items-center gap-0.5">
          <span className="mr-1.5">
            <SaveIndicator state={saveState} />
          </span>
          {note.locked && (
            <span title="Hidden from Arza" className="mr-1 flex items-center">
              <Lock className="size-3.5" />
            </span>
          )}
          <NoteActions note={note} />
        </div>
      </header>

      {conflict && (
        <div className="mx-auto mb-2 flex w-full max-w-3xl items-center gap-3 rounded-xl border border-ochre/40 bg-ochre-soft px-4 py-2.5 text-sm">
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
            aria-label="Title"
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
            className="w-full bg-transparent font-serif text-[32px] leading-tight font-medium tracking-tight outline-none placeholder:text-muted-foreground/50 max-md:text-[24px]"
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
          <EntityLinksSection entityId={note.id} className="mt-10 border-t pt-6" />
        </div>
      </div>
    </div>
  )
}

function NoteActions({ note }: { note: Entity }) {
  const qc = useQueryClient()
  const navigate = useNavigate()
  const { data: items = [] } = useTree()
  const update = useUpdateEntity()
  const remove = useDeleteEntity()
  const aiLock = useAILock()
  const folders = useMemo(() => folderPaths(items), [items])

  const move = (parentId: string) => {
    if (parentId === (note.parent_id ?? "")) return
    update.mutate(
      { id: note.id, parent_id: parentId },
      { onSuccess: () => toast(`Moved to ${folders.find((f) => f.id === parentId)?.path ?? "the top level"}`) },
    )
  }
  const del = () =>
    remove.mutate(note, {
      onSuccess: () => {
        navigate({ to: "/notes" })
        toast(`Deleted “${note.title || "Untitled"}”`, {
          action: {
            label: "Undo",
            onClick: async () => {
              await restore(note.id)
              qc.invalidateQueries({ queryKey: keys.tree })
            },
          },
        })
      },
    })

  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <button className={barButton} title="Move to a folder" aria-label="Move to a folder">
            <FolderInput />
            <span className="max-md:hidden">Move</span>
          </button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="max-h-80 overflow-y-auto">
          <DropdownMenuLabel>Move to</DropdownMenuLabel>
          <DropdownMenuItem onSelect={() => move("")}>
            <span className="flex-1">Top level</span>
            {!note.parent_id && <Check />}
          </DropdownMenuItem>
          {folders.map((f) => (
            <DropdownMenuItem key={f.id} onSelect={() => move(f.id)}>
              <span className="max-w-64 flex-1 truncate">{f.path}</span>
              {note.parent_id === f.id && <Check />}
            </DropdownMenuItem>
          ))}
        </DropdownMenuContent>
      </DropdownMenu>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <button className={barButton} title="More" aria-label="More">
            <MoreHorizontal />
          </button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end">
          <DropdownMenuItem onSelect={() => aiLock.mutate({ id: note.id, locked: !note.locked })}>
            <Lock />
            {note.locked ? "Show to Arza" : "Hide from Arza"}
          </DropdownMenuItem>
          <DropdownMenuSeparator />
          <DropdownMenuItem variant="destructive" onSelect={del}>
            <Trash2 />
            Delete
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
    </>
  )
}

function folderPaths(items: EntitySummary[]) {
  const byId = new Map(items.map((i) => [i.id, i]))
  const pathOf = (i: EntitySummary) => {
    const out: string[] = []
    let cur: EntitySummary | undefined = i
    while (cur && out.length < 10) {
      out.unshift(cur.title || "Untitled")
      cur = cur.parent_id ? byId.get(cur.parent_id) : undefined
    }
    return out.join(" / ")
  }
  return items
    .filter((i) => i.type === "folder")
    .map((f) => ({ id: f.id, path: pathOf(f) }))
    .sort((a, b) => a.path.localeCompare(b.path, undefined, { numeric: true }))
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
