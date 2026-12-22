import { Link, useNavigate, useParams, useSearch } from "@tanstack/react-router"
import { Check, ChevronRight, FolderInput, Lock, MoreHorizontal, Trash2 } from "lucide-react"
import { useEffect, useMemo, useRef, useState } from "react"
import { toast } from "sonner"
import { ApiError } from "@/api/client"
import { useAILock, useEntity, useNoteFolders, useUpdateEntity } from "@/api/hooks"
import type { Entity } from "@/api/schema"
import { EntityLinksSection } from "@/components/entity-links"
import { BackLink, barButton } from "@/components/page"
import { SaveIndicator, SaveNotice } from "@/components/saving"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { BodyEditor } from "@/features/editor/lazy-editor"
import type { MarkdownEditorHandle } from "@/features/editor/markdown-editor"
import { useDocumentTitle } from "@/lib/document-title"
import { useEdits, useUnsaved } from "@/lib/editing"
import { useRemove } from "@/lib/remove"
import { folderPaths, pathTo } from "./folders"
import { takeTyped, typedPastTitle } from "./new-note"

export function NotePage() {
  const { noteId } = useParams({ from: "/app/notes/$noteId" })
  const { data: note, error } = useEntity(noteId)
  const unsaved = useUnsaved().some((e) => e.id === noteId)
  useDocumentTitle(note ? note.title || "Untitled" : undefined)
  if (error instanceof ApiError && error.status === 404 && !(note && unsaved)) {
    return <div className="p-10 text-sm text-muted-foreground">This note doesn’t exist (or was deleted).</div>
  }
  if (!note) return null
  return <NoteEditor key={noteId} note={note} />
}

function NoteEditor({ note }: { note: Entity }) {
  const { focus } = useSearch({ from: "/app/notes/$noteId" })
  const edits = useEdits(note)
  const editor = useRef<MarkdownEditorHandle>(null)
  const [inWords, setInWords] = useState(() => focus !== "title" || typedPastTitle(note.id))
  const title = edits.text("title")
  const intoWords = () => {
    setInWords(true)
    editor.current?.focus()
  }

  useEffect(() => {
    const typed = takeTyped(note.id)
    if (typed?.title || typed?.body)
      edits.putBack({
        ...(typed.title && { title: edits.text("title") + typed.title }),
        ...(typed.body && { body: edits.text("body") + typed.body }),
      })
  }, [note.id, edits])

  return (
    <div className="flex h-full flex-col">
      <header className="flex h-11 shrink-0 items-center gap-2 px-4 text-xs text-muted-foreground max-md:px-2">
        <BackLink to="/notes" label="All notes" iconOnly className="-ml-0.5 rounded-md p-1.5 text-foreground md:hidden" />
        <Breadcrumb parentId={note.parent_id} />
        <div className="ml-auto flex shrink-0 items-center gap-0.5">
          <span className="mr-1.5">
            <SaveIndicator edits={edits} />
          </span>
          {note.locked && (
            <span title="Hidden from AI" className="mr-1 flex items-center">
              <Lock className="size-3.5" />
            </span>
          )}
          <NoteActions note={note} />
        </div>
      </header>

      <SaveNotice edits={edits} className="mx-auto mb-2 w-full max-w-3xl max-md:rounded-none" />

      <div className="min-h-0 flex-1 overflow-y-auto">
        <div className="mx-auto w-full max-w-3xl px-8 pt-6 pb-16 max-md:px-4 max-md:pt-2">
          <input
            value={title}
            aria-label="Title"
            autoFocus={!inWords}
            placeholder="Untitled"
            onChange={(e) => edits.edit({ title: e.target.value })}
            onKeyDown={(e) => {
              if ((e.key !== "Enter" && e.key !== "ArrowDown") || e.nativeEvent.isComposing) return
              e.preventDefault()
              intoWords()
            }}
            className="w-full bg-transparent font-serif text-[32px] leading-tight font-medium tracking-tight outline-none placeholder:text-muted-foreground/50 max-md:text-[24px]"
          />
          <div className="mt-4">
            <BodyEditor ref={editor} edits={edits} autoFocus={inWords} />
          </div>
          <EntityLinksSection entityId={note.id} className="mt-10 border-t pt-6" />
        </div>
      </div>
    </div>
  )
}

function NoteActions({ note }: { note: Entity }) {
  const navigate = useNavigate()
  const { data } = useNoteFolders()
  const update = useUpdateEntity()
  const remove = useRemove()
  const aiLock = useAILock()
  const folders = useMemo(() => folderPaths(data ?? []), [data])

  const move = (parentId: string) => {
    if (parentId === (note.parent_id ?? "")) return
    update.mutate(
      { id: note.id, parent_id: parentId },
      { onSuccess: () => toast(`Moved to ${folders.find((f) => f.id === parentId)?.path ?? "the top level"}`) },
    )
  }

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
            {note.locked ? "Show to AI" : "Hide from AI"}
          </DropdownMenuItem>
          <DropdownMenuSeparator />
          <DropdownMenuItem variant="destructive" onSelect={() => void remove(note, () => void navigate({ to: "/notes" }))}>
            <Trash2 />
            Delete
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
    </>
  )
}

function Breadcrumb({ parentId }: { parentId?: string }) {
  const { data } = useNoteFolders()
  const path = useMemo(() => pathTo(data ?? [], parentId), [data, parentId])
  return (
    <div className="flex min-w-0 items-center gap-1 truncate">
      <Link to="/notes" className="hover:text-foreground hover:underline">
        Notes
      </Link>
      {path.map((f) => (
        <span key={f.id} className="flex items-center gap-1">
          <ChevronRight className="size-3 opacity-50" />
          <Link to="/notes" search={{ folder: f.id }} className="hover:text-foreground hover:underline">
            {f.title || "Untitled"}
          </Link>
        </span>
      ))}
    </div>
  )
}
