import { useQueryClient } from "@tanstack/react-query"
import { useNavigate, useParams, useSearch } from "@tanstack/react-router"
import { ChevronRight, FileText, Folder, FolderOpen, FolderPlus, Lock, MoreHorizontal, Plus } from "lucide-react"
import { useEffect, useMemo, useState, type DragEvent } from "react"
import { toast } from "sonner"
import { api, unwrap, type EntitySummary } from "@/api/client"
import { SectionHeader, useSectionOpen } from "@/components/sidebar-section"
import { keys, useAILock, useCreateEntity, useDeleteEntity, useTree, useUpdateEntity } from "@/api/hooks"
import { ContextMenu, ContextMenuContent, ContextMenuTrigger } from "@/components/ui/context-menu"
import { DropdownMenu, DropdownMenuContent, DropdownMenuTrigger } from "@/components/ui/dropdown-menu"
import { contextParts, dropdownParts, type MenuParts } from "@/components/ui/menu-parts"
import { PageHeader } from "@/components/page"
import { cn } from "@/lib/utils"
import { usePersistentSet } from "@/lib/use-persistent"
import { useNewNote } from "./new-note"

type Node = EntitySummary & { children: Node[] }

function buildTree(items: EntitySummary[]): Node[] {
  const byId = new Map<string, Node>()
  for (const it of items) byId.set(it.id, { ...it, children: [] })
  const roots: Node[] = []
  for (const node of byId.values()) {
    const parent = node.parent_id ? byId.get(node.parent_id) : undefined
    if (parent) parent.children.push(node)
    else roots.push(node)
  }
  const sort = (nodes: Node[]) => {
    nodes.sort((a, b) => {
      if (a.type !== b.type) return a.type === "folder" ? -1 : 1
      return (a.title || "Untitled").localeCompare(b.title || "Untitled", undefined, { numeric: true })
    })
    nodes.forEach((n) => sort(n.children))
  }
  sort(roots)
  return roots
}

const DRAG_TYPE = "application/x-arza-entity"

export async function restore(id: string) {
  const done = (await unwrap(api.GET("/api/v1/activity", { params: { query: { entity_id: id, limit: 5 } } }))) ?? []
  const last = done.find((a) => a.action === "deleted" && !a.undone_at)
  if (last) await unwrap(api.POST("/api/v1/activity/{id}/undo", { params: { path: { id: last.id } } }))
}

export function folderPaths(items: EntitySummary[]) {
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

/** The notes and their folders; `panel` is the column beside the open note, with its own heading. */
export function NoteTree({ panel }: { panel?: boolean } = {}) {
  const { data: items = [], isLoading } = useTree()
  const tree = useMemo(() => buildTree(items), [items])
  const [expanded, setExpanded] = usePersistentSet("arza.tree.expanded")
  const [renaming, setRenaming] = useState<string | null>(null)
  const aiLock = useAILock()
  const folders = useMemo(() => folderPaths(items), [items])
  const within = (id: string, ancestor: string) => {
    const byId = new Map(items.map((i) => [i.id, i]))
    for (let f = byId.get(id); f; f = f.parent_id ? byId.get(f.parent_id) : undefined) if (f.id === ancestor) return true
    return false
  }
  const menuItems = (P: MenuParts, node: Node, isFolder: boolean) => (
    <>
      {isFolder && (
        <>
          <P.Item onSelect={() => newNote(node.id)}>New note</P.Item>
          <P.Item onSelect={() => newFolder(node.id)}>New folder</P.Item>
          <P.Item onSelect={() => setRenaming(node.id)}>Rename</P.Item>
        </>
      )}
      <P.Sub>
        <P.SubTrigger>Move to</P.SubTrigger>
        <P.SubContent className="max-h-80 max-w-[min(20rem,70vw)] overflow-y-auto">
          {node.parent_id && <P.Item onSelect={() => move(node.id, null)}>Notes (top)</P.Item>}
          {folders
            .filter((f) => f.id !== node.parent_id && !(isFolder && within(f.id, node.id)))
            .map((f) => (
              <P.Item key={f.id} onSelect={() => move(node.id, f.id)}>
                <span className="truncate">{f.path}</span>
              </P.Item>
            ))}
          {!node.parent_id && folders.every((f) => isFolder && within(f.id, node.id)) && <P.Item disabled>No folders yet</P.Item>}
        </P.SubContent>
      </P.Sub>
      <P.Item onSelect={() => aiLock.mutate({ id: node.id, locked: !node.locked })}>
        {node.locked ? "Show to Arza" : isFolder ? "Hide folder from Arza" : "Hide from Arza"}
      </P.Item>
      <P.Separator />
      <P.Item variant="destructive" onSelect={() => del(node)}>
        Delete
      </P.Item>
    </>
  )
  const [dropTarget, setDropTarget] = useState<string | null>(null)
  const [opened, setOpen] = useSectionOpen("notes")
  const open = panel || opened
  const params = useParams({ strict: false }) as { noteId?: string }
  const { folder: reveal } = useSearch({ strict: false }) as { folder?: string }
  useEffect(() => {
    if (!reveal) return
    const byId = new Map(items.map((i) => [i.id, i]))
    for (let f = byId.get(reveal); f; f = f.parent_id ? byId.get(f.parent_id) : undefined) setExpanded(f.id, true)
    const frame = requestAnimationFrame(() => document.querySelector(`[data-node="${reveal}"]`)?.scrollIntoView({ block: "nearest" }))
    return () => cancelAnimationFrame(frame)
  }, [reveal, items, setExpanded])
  const navigate = useNavigate()
  const create = useCreateEntity()
  const update = useUpdateEntity()
  const remove = useDeleteEntity()
  const qc = useQueryClient()

  const createNote = useNewNote()
  const newNote = async (parentId?: string) => {
    if (parentId) setExpanded(parentId, true)
    await createNote(parentId)
  }
  const newFolder = async (parentId?: string) => {
    const e = await create.mutateAsync({ type: "folder", title: "New folder", parent_id: parentId })
    if (parentId) setExpanded(parentId, true)
    setRenaming(e.id)
  }
  const move = (id: string, parentId: string | null) => {
    if (id === parentId) return
    update.mutate(
      { id, parent_id: parentId ?? "" },
      {
        onSuccess: () => parentId && setExpanded(parentId, true),
      },
    )
  }
  const del = async (node: Node) => {
    const within = (n: Node): Node[] => n.children.flatMap((c) => [c, ...within(c)])
    const inner = within(node)
    await Promise.all(inner.map((c) => unwrap(api.DELETE("/api/v1/entities/{id}", { params: { path: { id: c.id } } })).catch(() => null)))
    remove.mutate(node, {
      onSuccess: () => {
        const deleted = [node, ...inner].map((n) => n.id)
        if (params.noteId && deleted.includes(params.noteId)) navigate({ to: "/notes" })
        const n = deleted.length
        toast(`Deleted “${node.title || "Untitled"}”${n > 1 ? ` and ${n - 1} more` : ""}`, {
          action: {
            label: "Undo",
            onClick: async () => {
              await Promise.all(deleted.map(restore))
              qc.invalidateQueries({ queryKey: keys.tree })
            },
          },
        })
      },
    })
  }

  const dropProps = (targetId: string | null) => ({
    onDragOver: (e: DragEvent) => {
      if (!e.dataTransfer.types.includes(DRAG_TYPE)) return
      e.preventDefault()
      e.stopPropagation()
      setDropTarget(targetId ?? "root")
    },
    onDragLeave: () => setDropTarget(null),
    onDrop: (e: DragEvent) => {
      e.preventDefault()
      e.stopPropagation()
      setDropTarget(null)
      const id = e.dataTransfer.getData(DRAG_TYPE)
      if (id) move(id, targetId)
    },
  })

  const renderNode = (node: Node, depth: number) => {
    const isFolder = node.type === "folder"
    const open = expanded.has(node.id)
    const active = params.noteId === node.id || reveal === node.id
    return (
      <div key={node.id}>
        <ContextMenu>
          <ContextMenuTrigger asChild>
            <div
              data-node={node.id}
              draggable={renaming !== node.id}
              onDragStart={(e) => {
                e.dataTransfer.setData(DRAG_TYPE, node.id)
                e.dataTransfer.effectAllowed = "move"
              }}
              {...(isFolder ? dropProps(node.id) : {})}
              className={cn(
                "group flex h-7 cursor-pointer items-center gap-1.5 rounded-md pr-1 text-[13px] select-none max-md:h-10 max-md:text-[15px]",
                active ? "bg-sidebar-accent text-foreground" : "hover:bg-sidebar-accent/60",
                dropTarget === node.id && "ring-1 ring-ring",
              )}
              style={{ paddingLeft: 6 + depth * 14 }}
              onClick={() => {
                if (isFolder) setExpanded(node.id, !open)
                else navigate({ to: "/notes/$noteId", params: { noteId: node.id } })
              }}
            >
              {isFolder ? (
                <>
                  <ChevronRight className={cn("size-3.5 shrink-0 opacity-50 transition-transform", open && "rotate-90")} />
                  {open ? <FolderOpen className="size-3.5 shrink-0 opacity-70" /> : <Folder className="size-3.5 shrink-0 opacity-70" />}
                </>
              ) : (
                <FileText className="ml-5 size-3.5 shrink-0 opacity-50" />
              )}
              {renaming === node.id ? (
                <input
                  autoFocus
                  defaultValue={node.title}
                  onFocus={(e) => e.currentTarget.select()}
                  onClick={(e) => e.stopPropagation()}
                  onBlur={(e) => {
                    const title = e.currentTarget.value.trim()
                    if (title && title !== node.title) update.mutate({ id: node.id, title })
                    setRenaming(null)
                  }}
                  onKeyDown={(e) => {
                    if (e.key === "Enter") e.currentTarget.blur()
                    if (e.key === "Escape") setRenaming(null)
                  }}
                  className="h-5 min-w-0 flex-1 rounded-[3px] bg-background px-1 outline-none ring-1 ring-ring"
                />
              ) : (
                <span className={cn("min-w-0 flex-1 truncate", !node.title && "text-muted-foreground")}>{node.title || "Untitled"}</span>
              )}
              {node.locked && (
                <span title="Hidden from Arza" className="shrink-0">
                  <Lock className="size-3 opacity-60" />
                </span>
              )}
              <div className="flex shrink-0 items-center opacity-0 group-hover:opacity-100 has-[[data-state=open]]:opacity-100">
                {isFolder && (
                  <button
                    title="New note here"
                    aria-label={`New note in ${node.title || "Untitled"}`}
                    className="rounded-[3px] p-0.5 hover:bg-background/70"
                    onClick={(e) => {
                      e.stopPropagation()
                      void newNote(node.id)
                    }}
                  >
                    <Plus className="size-3.5" />
                  </button>
                )}
                <DropdownMenu>
                  <DropdownMenuTrigger asChild onClick={(e) => e.stopPropagation()}>
                    <button
                      title="More"
                      aria-label={`More for ${node.title || "Untitled"}`}
                      className="rounded-[3px] p-0.5 hover:bg-background/70"
                    >
                      <MoreHorizontal className="size-3.5" />
                    </button>
                  </DropdownMenuTrigger>
                  <DropdownMenuContent align="start" onClick={(e) => e.stopPropagation()}>
                    {menuItems(dropdownParts, node, isFolder)}
                  </DropdownMenuContent>
                </DropdownMenu>
              </div>
            </div>
          </ContextMenuTrigger>
          <ContextMenuContent>{menuItems(contextParts, node, isFolder)}</ContextMenuContent>
        </ContextMenu>
        {isFolder && open && node.children.map((c) => renderNode(c, depth + 1))}
      </div>
    )
  }

  return (
    <div className="pb-6">
      {panel ? (
        <div className="px-4 pt-5 max-md:pt-2">
          <PageHeader
            className="mb-3"
            title="Notes"
            actions={
              <>
                <button
                  title="New folder"
                  aria-label="New folder"
                  className="rounded-md p-1.5 text-muted-foreground hover:bg-accent hover:text-foreground"
                  onClick={() => newFolder()}
                >
                  <FolderPlus className="size-4" />
                </button>
                <button
                  title="New note (Alt+N)"
                  aria-label="New note"
                  className="rounded-md p-1.5 text-muted-foreground hover:bg-accent hover:text-foreground"
                  onClick={() => newNote()}
                >
                  <Plus className="size-4" />
                </button>
              </>
            }
          />
        </div>
      ) : (
        <div className="px-2">
          <SectionHeader title="Notes" open={open} onToggle={() => setOpen(!open)}>
            <div className="flex opacity-60 group-hover:opacity-100">
              <button title="New folder" className="rounded-[3px] p-1 hover:bg-sidebar-accent" onClick={() => newFolder()}>
                <FolderPlus className="size-3.5" />
              </button>
              <button title="New note (Alt+N)" className="rounded-[3px] p-1 hover:bg-sidebar-accent" onClick={() => newNote()}>
                <Plus className="size-3.5" />
              </button>
            </div>
          </SectionHeader>
        </div>
      )}
      <div {...dropProps(null)} className={cn("min-h-12 px-1.5", !open && "hidden", dropTarget === "root" && "bg-sidebar-accent/40")}>
        {isLoading ? null : tree.length === 0 ? (
          <button
            onClick={() => newNote()}
            className="w-full rounded-md px-2 py-1.5 text-left text-[13px] text-muted-foreground hover:bg-sidebar-accent/60"
          >
            Create your first note
          </button>
        ) : (
          tree.map((n) => renderNode(n, 0))
        )}
      </div>
    </div>
  )
}
