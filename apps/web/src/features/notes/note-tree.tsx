import { useQueries } from "@tanstack/react-query"
import { Link, useNavigate, useParams, useSearch } from "@tanstack/react-router"
import { ChevronRight, FileText, Folder, FolderOpen, FolderPlus, Lock, MoreHorizontal, Plus } from "lucide-react"
import { useEffect, useMemo, useState, type DragEvent } from "react"
import { useAILock, useCreateEntity, useNoteFolders, useUpdateEntity } from "@/api/hooks"
import { listAll } from "@/api/items"
import { keys } from "@/api/keys"
import type { FolderEntity, NoteEntity } from "@/api/schema"
import { PageHeader } from "@/components/page"
import { ContextMenu, ContextMenuContent, ContextMenuTrigger } from "@/components/ui/context-menu"
import { DropdownMenu, DropdownMenuContent, DropdownMenuTrigger } from "@/components/ui/dropdown-menu"
import { contextParts, dropdownParts, type MenuParts } from "@/components/ui/menu-parts"
import { Rows } from "@/components/virtual"
import { useRemove } from "@/lib/remove"
import { stored, strings } from "@/lib/stored"
import { cn } from "@/lib/utils"
import { folderPaths, isWithin, pathTo } from "./folders"
import { useNewNote } from "./new-note"

type Item = NoteEntity | FolderEntity
type Line = { item: Item; depth: number }

const DRAG_TYPE = "application/x-arza-entity"
const TOP = "top"

const unfolded = stored("arza.tree.expanded", strings)

function unfold(ids: string[], open = true) {
  const others = unfolded.get().filter((id) => !ids.includes(id))
  unfolded.set(open ? [...others, ...ids] : others)
}

const byTitle = (a: Item, b: Item) => (a.title || "Untitled").localeCompare(b.title || "Untitled", undefined, { numeric: true })

function useLines() {
  const folders = useNoteFolders()
  const open = unfolded.use()
  const all = useMemo(() => folders.data ?? [], [folders.data])
  const places = useMemo(() => [TOP, ...all.filter((f) => open.includes(f.id)).map((f) => f.id)], [all, open])
  const notes = useQueries({
    queries: places.map((place) => ({
      queryKey: keys.notesIn(place === TOP ? undefined : place),
      queryFn: () => listAll(["note"], place === TOP ? { root_only: true } : { parent_id: place }),
    })),
    combine: (found) => found.map((q) => q.data),
  })
  const lines = useMemo(() => {
    const ids = new Set(all.map((f) => f.id))
    const inside = new Map<string, FolderEntity[]>()
    for (const f of [...all].sort(byTitle)) {
      const parent = f.parent_id && ids.has(f.parent_id) ? f.parent_id : TOP
      inside.set(parent, [...(inside.get(parent) ?? []), f])
    }
    const notesIn = new Map(places.map((place, i) => [place, notes[i] ?? []]))
    const out: Line[] = []
    const walk = (place: string, depth: number) => {
      for (const f of inside.get(place) ?? []) {
        out.push({ item: f, depth })
        if (open.includes(f.id)) walk(f.id, depth + 1)
      }
      for (const n of [...(notesIn.get(place) ?? [])].sort(byTitle)) out.push({ item: n, depth })
    }
    walk(TOP, 0)
    return out
  }, [all, open, places, notes])
  return { folders: all, lines, ready: folders.isSuccess && notes[0] !== undefined }
}

const headButton = "rounded-md p-1.5 text-muted-foreground hover:bg-accent hover:text-foreground"

export function NoteTree() {
  const { folders, lines, ready } = useLines()
  const open = unfolded.use()
  const [renaming, setRenaming] = useState<string | null>(null)
  const [dropAt, setDropAt] = useState<string | null>(null)
  const params = useParams({ strict: false })
  const { folder: asked } = useSearch({ strict: false })
  const create = useCreateEntity()
  const update = useUpdateEntity()
  const createNote = useNewNote()

  useEffect(() => {
    if (asked && folders.length) unfold(pathTo(folders, asked).map((f) => f.id))
  }, [asked, folders])

  const move = (id: string, to: string | null) => {
    if (id === to) return
    update.mutate({ id, parent_id: to ?? "" }, { onSuccess: () => to && unfold([to]) })
  }
  const newNote = (parent?: string) => {
    if (parent) unfold([parent])
    void createNote(parent)
  }
  const newFolder = (parent?: string) =>
    create.mutate(
      { type: "folder", title: "New folder", parent_id: parent },
      {
        onSuccess: (folder) => {
          if (parent) unfold([parent])
          setRenaming(folder.id)
        },
      },
    )
  const drop = (target: string | null) => ({
    onDragOver: (e: DragEvent) => {
      if (!e.dataTransfer.types.includes(DRAG_TYPE)) return
      e.preventDefault()
      e.stopPropagation()
      setDropAt(target ?? TOP)
    },
    onDragLeave: () => setDropAt(null),
    onDrop: (e: DragEvent) => {
      e.preventDefault()
      e.stopPropagation()
      setDropAt(null)
      const id = e.dataTransfer.getData(DRAG_TYPE)
      if (id) move(id, target)
    },
  })

  return (
    <div className="pb-6">
      <div className="px-4 pt-5 max-md:pt-2">
        <PageHeader
          className="mb-3"
          title="Notes"
          actions={
            <>
              <button title="New folder" aria-label="New folder" className={headButton} onClick={() => newFolder()}>
                <FolderPlus className="size-4" />
              </button>
              <button title="New note (Alt+N)" aria-label="New note" className={headButton} onClick={() => newNote()}>
                <Plus className="size-4" />
              </button>
            </>
          }
        />
      </div>
      <div {...drop(null)} className={cn("min-h-12 px-1.5", dropAt === TOP && "bg-sidebar-accent/40")}>
        {ready && lines.length === 0 && (
          <button
            onClick={() => newNote()}
            className="w-full rounded-md px-2 py-1.5 text-left text-[13px] text-muted-foreground hover:bg-sidebar-accent/60"
          >
            Create your first note
          </button>
        )}
        <Rows
          count={lines.length}
          height={28}
          keyOf={(i) => lines[i].item.id}
          held={renaming ? lines.findIndex((l) => l.item.id === renaming) : undefined}
          reveal={asked || renaming ? lines.findIndex((l) => l.item.id === (renaming ?? asked)) : undefined}
        >
          {(i) => {
            const { item, depth } = lines[i]
            return (
              <Row
                item={item}
                depth={depth}
                folders={folders}
                open={open.includes(item.id)}
                active={params.noteId === item.id || asked === item.id}
                dropping={dropAt === item.id}
                drop={item.type === "folder" ? drop(item.id) : {}}
                renaming={renaming === item.id}
                onRenaming={(on) => setRenaming(on ? item.id : null)}
                onNewNote={() => newNote(item.id)}
                onNewFolder={() => newFolder(item.id)}
                onMove={(to) => move(item.id, to)}
              />
            )
          }}
        </Rows>
      </div>
    </div>
  )
}

const small = "rounded-[3px] p-0.5 hover:bg-background/70 max-md:p-2"

function Row({
  item,
  depth,
  folders,
  open,
  active,
  dropping,
  drop,
  renaming,
  onRenaming,
  onNewNote,
  onNewFolder,
  onMove,
}: {
  item: Item
  depth: number
  folders: FolderEntity[]
  open: boolean
  active: boolean
  dropping: boolean
  drop: object
  renaming: boolean
  onRenaming: (on: boolean) => void
  onNewNote: () => void
  onNewFolder: () => void
  onMove: (to: string | null) => void
}) {
  const isFolder = item.type === "folder"
  const name = item.title || "Untitled"
  const menu = (parts: MenuParts) => (
    <RowMenu
      parts={parts}
      item={item}
      folders={folders}
      onRename={() => onRenaming(true)}
      onNewNote={onNewNote}
      onNewFolder={onNewFolder}
      onMove={onMove}
    />
  )
  const label = <span className={cn("min-w-0 flex-1 truncate text-left", !item.title && "text-muted-foreground")}>{name}</span>
  const opener = "flex h-full min-w-0 flex-1 items-center gap-1.5 rounded-md outline-offset-[-2px]"
  return (
    <ContextMenu>
      <ContextMenuTrigger asChild>
        <div
          draggable={!renaming}
          onDragStart={(e) => {
            e.dataTransfer.setData(DRAG_TYPE, item.id)
            e.dataTransfer.effectAllowed = "move"
          }}
          {...drop}
          className={cn(
            "group flex h-7 items-center gap-1 rounded-md pr-1 text-[13px] select-none max-md:h-11 max-md:text-[15px]",
            active ? "bg-sidebar-accent text-foreground" : "hover:bg-sidebar-accent/60",
            dropping && "ring-1 ring-ring",
          )}
          style={{ paddingLeft: 6 + depth * 14 }}
        >
          {renaming ? (
            <Rename item={item} onDone={() => onRenaming(false)} />
          ) : isFolder ? (
            <button className={opener} aria-expanded={open} onClick={() => unfold([item.id], !open)}>
              <ChevronRight className={cn("size-3.5 shrink-0 opacity-50 transition-transform", open && "rotate-90")} />
              {open ? <FolderOpen className="size-3.5 shrink-0 opacity-70" /> : <Folder className="size-3.5 shrink-0 opacity-70" />}
              {label}
            </button>
          ) : (
            <Link to="/notes/$noteId" params={{ noteId: item.id }} draggable={false} className={opener}>
              <FileText className="ml-5 size-3.5 shrink-0 opacity-50" />
              {label}
            </Link>
          )}
          {item.locked && (
            <span title="Hidden from AI" className="shrink-0">
              <Lock className="size-3 opacity-60" />
            </span>
          )}
          <div className="flex shrink-0 items-center opacity-0 group-focus-within:opacity-100 group-hover:opacity-100 has-[[data-state=open]]:opacity-100 pointer-coarse:opacity-60">
            {isFolder && (
              <button title="New note here" aria-label={`New note in ${name}`} className={small} onClick={onNewNote}>
                <Plus className="size-3.5" />
              </button>
            )}
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <button title="More" aria-label={`More for ${name}`} className={small}>
                  <MoreHorizontal className="size-3.5" />
                </button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="start">{menu(dropdownParts)}</DropdownMenuContent>
            </DropdownMenu>
          </div>
        </div>
      </ContextMenuTrigger>
      <ContextMenuContent>{menu(contextParts)}</ContextMenuContent>
    </ContextMenu>
  )
}

function Rename({ item, onDone }: { item: Item; onDone: () => void }) {
  const update = useUpdateEntity()
  return (
    <input
      autoFocus
      defaultValue={item.title}
      aria-label="Name"
      onFocus={(e) => e.currentTarget.select()}
      onBlur={(e) => {
        const title = e.currentTarget.value.trim()
        if (title && title !== item.title) update.mutate({ id: item.id, title })
        onDone()
      }}
      onKeyDown={(e) => {
        if (e.key === "Enter") e.currentTarget.blur()
        if (e.key === "Escape") {
          e.currentTarget.value = item.title
          onDone()
        }
      }}
      className="ml-5 h-5 min-w-0 flex-1 rounded-[3px] bg-background px-1 ring-1 ring-ring outline-none max-md:h-8"
    />
  )
}

function RowMenu({
  parts: P,
  item,
  folders,
  onRename,
  onNewNote,
  onNewFolder,
  onMove,
}: {
  parts: MenuParts
  item: Item
  folders: FolderEntity[]
  onRename: () => void
  onNewNote: () => void
  onNewFolder: () => void
  onMove: (to: string | null) => void
}) {
  const aiLock = useAILock()
  const remove = useRemove()
  const navigate = useNavigate()
  const { noteId } = useParams({ strict: false })
  const isFolder = item.type === "folder"
  const targets = folderPaths(folders).filter((f) => f.id !== item.parent_id && !(isFolder && isWithin(folders, f.id, item.id)))
  const leaves = () => {
    if (noteId === item.id) void navigate({ to: "/notes" })
  }
  return (
    <>
      {isFolder && (
        <>
          <P.Item onSelect={onNewNote}>New note</P.Item>
          <P.Item onSelect={onNewFolder}>New folder</P.Item>
        </>
      )}
      <P.Item onSelect={onRename}>Rename</P.Item>
      <P.Sub>
        <P.SubTrigger>Move to</P.SubTrigger>
        <P.SubContent className="max-h-80 max-w-[min(20rem,70vw)] overflow-y-auto">
          {item.parent_id && <P.Item onSelect={() => onMove(null)}>Notes (top)</P.Item>}
          {targets.map((f) => (
            <P.Item key={f.id} onSelect={() => onMove(f.id)}>
              <span className="truncate">{f.path}</span>
            </P.Item>
          ))}
          {!item.parent_id && targets.length === 0 && <P.Item disabled>No folders yet</P.Item>}
        </P.SubContent>
      </P.Sub>
      <P.Item onSelect={() => aiLock.mutate({ id: item.id, locked: !item.locked })}>
        {item.locked ? "Show to AI" : isFolder ? "Hide folder from AI" : "Hide from AI"}
      </P.Item>
      <P.Separator />
      <P.Item variant="destructive" onSelect={() => remove(item, leaves)}>
        Delete
      </P.Item>
    </>
  )
}
