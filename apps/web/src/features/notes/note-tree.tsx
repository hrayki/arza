import { useQueries } from "@tanstack/react-query"
import { Link, useLocation, useParams, useSearch, type LinkProps } from "@tanstack/react-router"
import { ChevronRight, FileText, Folder, FolderOpen, FolderPlus, Lock, MoreHorizontal, NotebookPen, Pin, Plus, Search } from "lucide-react"
import { useEffect, useMemo, useState, type DragEvent, type ReactNode } from "react"
import { useCreateEntity, useEntity, useNoteFolders, useSearch as useWords, useUpdateEntity } from "@/api/hooks"
import { getItem, listAll } from "@/api/items"
import { keys } from "@/api/keys"
import type { FolderEntity } from "@/api/schema"
import { askValue } from "@/components/confirm"
import { barButton, PageHeader } from "@/components/page"
import { ContextMenu, ContextMenuContent, ContextMenuTrigger } from "@/components/ui/context-menu"
import { DropdownMenu, DropdownMenuContent, DropdownMenuTrigger } from "@/components/ui/dropdown-menu"
import { Input } from "@/components/ui/input"
import { contextParts, dropdownParts, type MenuParts } from "@/components/ui/menu-parts"
import { Rows } from "@/components/virtual"
import { useSettled } from "@/lib/settled"
import { stored, strings } from "@/lib/stored"
import { cn } from "@/lib/utils"
import { byTitle, pathTo } from "./folders"
import { useNewNote } from "./new-note"
import { DRAG_NOTE, dragged, NoteMenu, useMoveNote, type Item } from "./note-menu"

type Line = { item: Item; depth: number }

const TOP = "top"

const unfolded = stored("arza.tree.expanded", strings)

function unfold(ids: string[], open = true) {
  const others = unfolded.get().filter((id) => !ids.includes(id))
  unfolded.set(open ? [...others, ...ids] : others)
}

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

export function useNewFolder() {
  const create = useCreateEntity()
  return async (parent?: string) => {
    const title = (await askValue("New folder", { label: "Name", action: "Create" }))?.trim()
    if (title) create.mutate({ type: "folder", title, parent_id: parent }, { onSuccess: () => parent && unfold([parent]) })
  }
}

export function NotesPanel() {
  const newFolder = useNewFolder()
  const { folder } = useSearch({ strict: false })
  const { pathname } = useLocation()
  return (
    <>
      <div className="shrink-0 px-4 pt-5">
        <PageHeader
          className="mb-3"
          title="Notes"
          tools={
            <button title="New folder" aria-label="New folder" className={barButton} onClick={() => void newFolder(folder)}>
              <FolderPlus />
            </button>
          }
        />
      </div>
      <div className="min-h-0 flex-1 overflow-y-auto px-2 pb-6">
        <NoteTree>
          <Link to="/notes" className={cn(row, "px-1.5", pathname === "/notes" && !folder ? on : off)}>
            <NotebookPen className="mr-0.5 ml-0.5 size-3.5 shrink-0 opacity-70" />
            Recent
          </Link>
        </NoteTree>
      </div>
    </>
  )
}

const row = "group flex h-7 items-center gap-1 rounded-md pr-1 text-[13px] select-none max-md:h-11 max-md:text-[15px]"
const on = "bg-accent text-foreground"
const off = "hover:bg-accent/60"
const mostFound = 40

export function NoteTree({ children }: { children?: ReactNode }) {
  const [words, setWords] = useState("")
  const asked = useSettled(words.trim())
  return (
    <div className="max-md:-mx-2">
      <div className="relative mb-2 max-md:mx-2 max-md:mb-3">
        <Search className="pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-muted-foreground" />
        <Input
          value={words}
          onChange={(e) => setWords(e.target.value)}
          onKeyDown={(e) => e.key === "Escape" && setWords("")}
          aria-label="Find a folder or note"
          placeholder="Find a folder or note"
          className="h-8 pl-8 text-[13px] max-md:h-11"
        />
      </div>
      {asked ? (
        <Found words={asked} />
      ) : (
        <>
          {children}
          <Tree />
        </>
      )}
    </div>
  )
}

function Found({ words }: { words: string }) {
  const { data: folders = [] } = useNoteFolders()
  const { data: notes = [], isFetching } = useWords(words, ["note"], true, mostFound)
  const wanted = words.toLowerCase()
  const found = [...folders.filter((f) => f.title.toLowerCase().includes(wanted)).sort(byTitle), ...notes].filter(
    (item) => item.type === "folder" || item.type === "note",
  )
  if (found.length === 0)
    return <p className="px-2 py-1.5 text-[13px] text-muted-foreground">{isFetching ? "Looking…" : "Nothing by that name."}</p>
  return (
    <ul>
      {found.map((item) => {
        const above = pathTo(folders, item.parent_id)
        return (
          <li key={item.id}>
            <Link
              {...placeOf(item)}
              className="flex items-start gap-2 rounded-md px-2 py-1.5 text-[13px] hover:bg-accent/60 max-md:min-h-11 max-md:text-[15px]"
            >
              {item.type === "folder" ? (
                <Folder className="mt-0.5 size-3.5 shrink-0 text-(--chart-3)" />
              ) : (
                <FileText className="mt-0.5 size-3.5 shrink-0 opacity-50" />
              )}
              <span className="min-w-0">
                <span className="block truncate">{item.title || "Untitled"}</span>
                {above.length > 0 && (
                  <span className="block truncate text-[12px] text-muted-foreground">
                    {above.map((f) => f.title || "Untitled").join(" / ")}
                  </span>
                )}
              </span>
            </Link>
          </li>
        )
      })}
    </ul>
  )
}

function Tree() {
  const { folders, lines, ready } = useLines()
  const open = unfolded.use()
  const [renaming, setRenaming] = useState<string | null>(null)
  const [dropAt, setDropAt] = useState<string | null>(null)
  const { noteId } = useParams({ strict: false })
  const { folder: asked } = useSearch({ strict: false })
  const createNote = useNewNote()
  const newFolder = useNewFolder()
  const move = useMoveNote(folders)
  const { data: note } = useEntity(noteId ?? "", Boolean(noteId))
  const home = noteId ? note?.parent_id : asked
  const here = noteId ?? asked

  useEffect(() => {
    if (home && folders.length) unfold(pathTo(folders, home).map((f) => f.id))
  }, [home, folders])

  const newNote = (parent: string) => {
    unfold([parent])
    void createNote(parent)
  }
  const drop = (target: string | null) => ({
    onDragOver: (e: DragEvent) => {
      if (!e.dataTransfer.types.includes(DRAG_NOTE)) return
      e.preventDefault()
      e.stopPropagation()
      setDropAt(target ?? TOP)
    },
    onDragLeave: () => setDropAt(null),
    onDrop: (e: DragEvent) => {
      e.preventDefault()
      e.stopPropagation()
      setDropAt(null)
      const id = e.dataTransfer.getData(DRAG_NOTE)
      if (!id) return
      void getItem(id).then((item) => {
        if (item.type !== "note" && item.type !== "folder") return
        void move(item, target)
        if (target) unfold([target])
      })
    },
  })

  return (
    <div {...drop(null)} className={cn("min-h-12 rounded-md", dropAt === TOP && "bg-accent/40")}>
      {ready && lines.length === 0 && <p className="px-2 py-1.5 text-[13px] text-muted-foreground">Folders and notes show here.</p>}
      <Rows
        count={lines.length}
        height={28}
        keyOf={(i) => lines[i].item.id}
        held={renaming ? lines.findIndex((l) => l.item.id === renaming) : undefined}
        reveal={here || renaming ? lines.findIndex((l) => l.item.id === (renaming ?? here)) : undefined}
      >
        {(i) => {
          const { item, depth } = lines[i]
          return (
            <Row
              item={item}
              depth={depth}
              folders={folders}
              open={open.includes(item.id)}
              active={here === item.id}
              dropping={dropAt === item.id}
              drop={item.type === "folder" ? drop(item.id) : {}}
              renaming={renaming === item.id}
              onRenaming={(renames) => setRenaming(renames ? item.id : null)}
              onNewNote={() => newNote(item.id)}
              onNewFolder={() => void newFolder(item.id)}
            />
          )
        }}
      </Rows>
    </div>
  )
}

const small = "rounded-[3px] p-0.5 hover:bg-background/70 max-md:p-3"

const placeOf = (item: Item): Pick<LinkProps, "to" | "params" | "search"> =>
  item.type === "folder" ? { to: "/notes", search: { folder: item.id } } : { to: "/notes/$noteId", params: { noteId: item.id } }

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
}) {
  const isFolder = item.type === "folder"
  const name = item.title || "Untitled"
  const menu = (P: MenuParts) => (
    <NoteMenu parts={P} item={item} folders={folders}>
      {isFolder && (
        <>
          <P.Item onSelect={onNewNote}>New note</P.Item>
          <P.Item onSelect={onNewFolder}>New folder</P.Item>
        </>
      )}
      <P.Item onSelect={() => onRenaming(true)}>Rename</P.Item>
    </NoteMenu>
  )
  return (
    <ContextMenu>
      <ContextMenuTrigger asChild>
        <div
          {...(renaming ? {} : dragged(item))}
          {...drop}
          className={cn(row, active ? on : off, dropping && "ring-1 ring-ring")}
          style={{ paddingLeft: 2 + depth * 14 }}
        >
          {isFolder ? (
            <button
              className="flex h-full w-5 shrink-0 items-center justify-center rounded-md max-md:w-9"
              aria-label={`${open ? "Fold" : "Unfold"} ${name}`}
              aria-expanded={open}
              onClick={() => unfold([item.id], !open)}
            >
              <ChevronRight className={cn("size-3.5 opacity-50 transition-transform", open && "rotate-90")} />
            </button>
          ) : (
            <span className="w-5 shrink-0 max-md:w-9" />
          )}
          {renaming ? (
            <Rename item={item} onDone={() => onRenaming(false)} />
          ) : (
            <Link
              {...placeOf(item)}
              onClick={() => isFolder && unfold([item.id])}
              draggable={false}
              className="flex h-full min-w-0 flex-1 items-center gap-1.5 rounded-md outline-offset-[-2px]"
            >
              {!isFolder ? (
                <FileText className="size-3.5 shrink-0 opacity-50" />
              ) : open ? (
                <FolderOpen className="size-3.5 shrink-0 text-(--chart-3)" />
              ) : (
                <Folder className="size-3.5 shrink-0 text-(--chart-3)" />
              )}
              <span className={cn("min-w-0 flex-1 truncate", !item.title && "text-muted-foreground")}>{name}</span>
            </Link>
          )}
          {item.type === "note" && item.properties.pinned && <Pin aria-label="Pinned" className="size-3 shrink-0 opacity-60" />}
          {item.locked && <Lock aria-label="Hidden from AI" className="size-3 shrink-0 opacity-60" />}
          <div className="flex shrink-0 items-center opacity-0 group-focus-within:opacity-100 group-hover:opacity-100 has-[[data-state=open]]:opacity-100 max-md:hidden">
            {isFolder && (
              <button title="New note here" aria-label={`New note in ${name}`} className={small} onClick={onNewNote}>
                <Plus className="size-3.5" />
              </button>
            )}
          </div>
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <button
                title="More"
                aria-label={`More for ${name}`}
                className={cn(
                  small,
                  "opacity-0 group-hover:opacity-100 focus-visible:opacity-100 data-[state=open]:opacity-100 max-md:opacity-60",
                )}
              >
                <MoreHorizontal className="size-3.5" />
              </button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="start">{menu(dropdownParts)}</DropdownMenuContent>
          </DropdownMenu>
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
      className="h-5 min-w-0 flex-1 rounded-[3px] bg-background px-1 ring-1 ring-ring outline-none max-md:h-8"
    />
  )
}
