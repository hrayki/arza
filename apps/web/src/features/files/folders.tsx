import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import { MoreHorizontal } from "lucide-react"
import { useState, type ReactNode } from "react"
import { toast } from "sonner"
import { api, unwrap } from "@/api/client"
import { useAILock, useUpdateEntity } from "@/api/hooks"
import { listAll } from "@/api/items"
import { keepItem, keys, refresh } from "@/api/keys"
import type { Entity, FileEntity, FileFolderEntity, FolderContents } from "@/api/schema"
import { askValue } from "@/components/confirm"
import { FolderFace, folderCell } from "@/components/folder-links"
import { HideOrDelete } from "@/components/item-menu"
import { ContextMenu, ContextMenuContent, ContextMenuTrigger } from "@/components/ui/context-menu"
import { DropdownMenu, DropdownMenuContent, DropdownMenuTrigger } from "@/components/ui/dropdown-menu"
import { contextParts, dropdownParts, type MenuParts } from "@/components/ui/menu-parts"
import { useRemove } from "@/lib/remove"
import { cn, counted } from "@/lib/utils"

const DRAG_FILE = "application/x-arza-file"

export function useFileFolders() {
  return useQuery({
    queryKey: keys.folders,
    queryFn: () => listAll(["file_folder"]),
  })
}

export function folderPath(all: FileFolderEntity[], id?: string): FileFolderEntity[] {
  const byId = new Map(all.map((f) => [f.id, f]))
  const out: FileFolderEntity[] = []
  for (let f = id ? byId.get(id) : undefined; f && out.length < 50; f = f.parent_id ? byId.get(f.parent_id) : undefined) out.unshift(f)
  return out
}

export function useFolderActions() {
  const qc = useQueryClient()
  const keep = (item: Entity) => {
    keepItem(qc, item)
    refresh(qc, item.type)
  }
  const create = useMutation({
    mutationFn: (body: { title: string; parent_id?: string }) =>
      unwrap(api.POST("/api/v1/entities", { body: { type: "file_folder", ...body } })),
    onSuccess: keep,
    onError: (err) => toast.error(err instanceof Error ? err.message : "Couldn't make the folder"),
  })
  const moving = useMutation({
    mutationFn: ({ id, to }: { id: string; to: string | null }) =>
      unwrap(api.PATCH("/api/v1/entities/{id}", { params: { path: { id } }, body: to ? { move_to: to } : { clear_parent: true } })),
    onSuccess: keep,
    onError: (err) => toast.error(err instanceof Error ? err.message : "Couldn't move it"),
  })
  const move = (id: string, to: string | null) => moving.mutate({ id, to })
  const newFolder = async (parent?: string) => {
    const title = (await askValue("New folder", { label: "Name", action: "Create" }))?.trim()
    if (title) create.mutate({ title, parent_id: parent })
  }
  return { move, newFolder }
}

export function dropTarget(folder: string | null, move: (id: string, to: string | null) => void, setOver: (v: boolean) => void) {
  return {
    onDragOver: (e: React.DragEvent) => {
      if (e.dataTransfer.types.includes(DRAG_FILE)) {
        e.preventDefault()
        e.stopPropagation()
        setOver(true)
      }
    },
    onDragLeave: () => setOver(false),
    onDrop: (e: React.DragEvent) => {
      const id = e.dataTransfer.getData(DRAG_FILE)
      setOver(false)
      if (!id || id === folder) return
      e.preventDefault()
      e.stopPropagation()
      move(id, folder)
    },
  }
}

export function useFoldersIn(parent: string | undefined, enabled: boolean) {
  return useQuery({
    queryKey: [...keys.files, "folders", parent ?? "root"],
    enabled,
    queryFn: async () => {
      const found = await unwrap(api.GET("/api/v1/files/folders", { params: { query: { parent_id: parent } } }))
      return new Map(found.map((f) => [f.id, f]))
    },
  })
}

export function FolderCell({ folder, all, inside }: { folder: FileFolderEntity; all: FileFolderEntity[]; inside?: FolderContents }) {
  const { move } = useFolderActions()
  const [over, setOver] = useState(false)
  const count = (inside?.files ?? 0) + all.filter((f) => f.parent_id === folder.id).length
  return (
    <ContextMenu>
      <ContextMenuTrigger asChild>
        <Link
          to="/files"
          search={{ folder: folder.id }}
          draggable={!folder.metadata.builtin}
          onDragStart={(e) => {
            e.dataTransfer.setData(DRAG_FILE, folder.id)
            e.dataTransfer.effectAllowed = "move"
          }}
          {...dropTarget(folder.id, move, setOver)}
          className={cn(folderCell, over && "bg-ochre-soft ring-1 ring-ring")}
        >
          <FolderFace
            name={folder.title || "Untitled"}
            locked={folder.locked}
            color="var(--ochre)"
            count={inside && count > 0 ? counted(count) : undefined}
          />
        </Link>
      </ContextMenuTrigger>
      <ContextMenuContent>
        <FolderMenu parts={contextParts} folder={folder} all={all} />
      </ContextMenuContent>
    </ContextMenu>
  )
}

export function FolderMenu({
  parts: P,
  folder,
  all,
  gone,
}: {
  parts: MenuParts
  folder: FileFolderEntity
  all: FileFolderEntity[]
  gone?: () => void
}) {
  const { move, newFolder } = useFolderActions()
  const update = useUpdateEntity()
  const remove = useRemove()
  const aiLock = useAILock()
  return (
    <>
      <P.Item onSelect={() => newFolder(folder.id)}>New folder inside</P.Item>
      {!folder.metadata.builtin && (
        <P.Item
          onSelect={async () => {
            const title = (await askValue("Rename folder", { initial: folder.title, action: "Rename" }))?.trim()
            if (title && title !== folder.title) update.mutate({ id: folder.id, title })
          }}
        >
          Rename
        </P.Item>
      )}
      {!folder.metadata.builtin && <MoveTo parts={P} id={folder.id} current={folder.parent_id ?? null} all={all} onMove={move} />}
      <P.Item onSelect={() => aiLock.mutate({ id: folder.id, locked: !folder.locked })}>
        {folder.locked ? "Show to AI" : "Hide folder from AI"}
      </P.Item>
      {!folder.metadata.builtin && <P.Separator />}
      {!folder.metadata.builtin && (
        <P.Item variant="destructive" onSelect={() => void remove(folder, gone)}>
          Delete
        </P.Item>
      )}
    </>
  )
}

function MoveTo({
  parts: P,
  id,
  current,
  all,
  onMove,
}: {
  parts: MenuParts
  id: string
  current: string | null
  all: FileFolderEntity[]
  onMove: (id: string, to: string | null) => void
}) {
  const inside = (f: FileFolderEntity) => folderPath(all, f.id).some((p) => p.id === id)
  const targets = all.filter((f) => f.id !== current && !inside(f)).sort((a, b) => label(all, a).localeCompare(label(all, b)))
  return (
    <P.Sub>
      <P.SubTrigger>Move to</P.SubTrigger>
      <P.SubContent className="max-h-80 overflow-y-auto">
        {current && <P.Item onSelect={() => onMove(id, null)}>Files (top)</P.Item>}
        {targets.map((f) => (
          <P.Item key={f.id} onSelect={() => onMove(id, f.id)}>
            {label(all, f)}
          </P.Item>
        ))}
        {!current && targets.length === 0 && <P.Item disabled>No folders yet</P.Item>}
      </P.SubContent>
    </P.Sub>
  )
}

const label = (all: FileFolderEntity[], f: FileFolderEntity) =>
  folderPath(all, f.id)
    .map((p) => p.title || "Untitled")
    .join(" / ")

export function WithFileMenu({ file, all, children }: { file: FileEntity; all: FileFolderEntity[]; children: ReactNode }) {
  return (
    <ContextMenu>
      <ContextMenuTrigger asChild>
        <div
          draggable
          className="group/file relative"
          onDragStart={(e) => {
            e.dataTransfer.setData(DRAG_FILE, file.id)
            e.dataTransfer.effectAllowed = "move"
          }}
        >
          {children}
        </div>
      </ContextMenuTrigger>
      <ContextMenuContent>
        <FileMenu parts={contextParts} file={file} all={all} />
      </ContextMenuContent>
    </ContextMenu>
  )
}

export function FileMenuButton({ file, all, className }: { file: FileEntity; all: FileFolderEntity[]; className?: string }) {
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <button
          aria-label={`More for ${file.title}`}
          title="More"
          className={cn(
            "flex size-8 shrink-0 items-center justify-center rounded-md text-muted-foreground opacity-0 group-hover/file:opacity-100 hover:bg-accent hover:text-foreground focus-visible:opacity-100 data-[state=open]:opacity-100 max-md:size-11 pointer-coarse:opacity-100",
            className,
          )}
        >
          <MoreHorizontal className="size-4" />
        </button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        <FileMenu parts={dropdownParts} file={file} all={all} />
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

export function FileMenu({
  parts: P,
  file,
  all,
  gone,
}: {
  parts: MenuParts
  file: FileEntity
  all: FileFolderEntity[]
  gone?: () => void
}) {
  const { move } = useFolderActions()
  const update = useUpdateEntity()
  return (
    <>
      <P.Item
        onSelect={async () => {
          const title = (await askValue("Rename file", { initial: file.title, label: "Name", action: "Rename" }))?.trim()
          if (title && title !== file.title) update.mutate({ id: file.id, title })
        }}
      >
        Rename
      </P.Item>
      <MoveTo parts={P} id={file.id} current={file.parent_id ?? null} all={all} onMove={move} />
      <HideOrDelete parts={P} item={file} gone={gone} />
    </>
  )
}
