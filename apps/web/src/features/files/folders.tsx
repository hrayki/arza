import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Link, useNavigate } from "@tanstack/react-router"
import { ChevronRight, Folder, Lock, MoreHorizontal } from "lucide-react"
import { useState, type ReactNode } from "react"
import { toast } from "sonner"
import { api, unwrap, type EntitySummary } from "@/api/client"
import { useAILock, useDeleteEntity, useUpdateEntity } from "@/api/hooks"
import { askValue, confirmAction } from "@/components/confirm"
import { ContextMenu, ContextMenuContent, ContextMenuTrigger } from "@/components/ui/context-menu"
import { DropdownMenu, DropdownMenuContent, DropdownMenuTrigger } from "@/components/ui/dropdown-menu"
import { contextParts, dropdownParts, type MenuParts } from "@/components/ui/menu-parts"
import { cn } from "@/lib/utils"
import { asFileItem, fileMeta, filesKey, fileUrl, listAll, type FileItem } from "./api"

const fileFoldersKey = ["file-folders"] as const
const DRAG_FILE = "application/x-arza-file"

export function useFileFolders() {
  return useQuery({
    queryKey: fileFoldersKey,
    queryFn: () => listAll({ type: "file_folder" }),
  })
}

export function folderPath(all: EntitySummary[], id?: string): EntitySummary[] {
  const byId = new Map(all.map((f) => [f.id, f]))
  const out: EntitySummary[] = []
  for (let f = id ? byId.get(id) : undefined; f && out.length < 50; f = f.parent_id ? byId.get(f.parent_id) : undefined) out.unshift(f)
  return out
}

export function useFolderActions() {
  const qc = useQueryClient()
  const refresh = () => {
    qc.invalidateQueries({ queryKey: filesKey })
    qc.invalidateQueries({ queryKey: fileFoldersKey })
  }
  const create = useMutation({
    mutationFn: (body: { title: string; parent_id?: string }) =>
      unwrap(api.POST("/api/v1/entities", { body: { type: "file_folder", ...body } })),
    onSuccess: refresh,
    onError: (err) => toast.error(err instanceof Error ? err.message : "Couldn't make the folder"),
  })
  // The refresh lives on the mutation, not the call: a menu that started the move may be gone by the time it's done.
  const moving = useMutation({
    mutationFn: ({ id, to }: { id: string; to: string | null }) =>
      unwrap(api.PATCH("/api/v1/entities/{id}", { params: { path: { id } }, body: to ? { move_to: to } : { clear_parent: true } })),
    onSuccess: refresh,
    onError: (err) => toast.error(err instanceof Error ? err.message : "Couldn't move it"),
  })
  const move = (id: string, to: string | null) => moving.mutate({ id, to })
  const newFolder = async (parent?: string) => {
    const title = (await askValue("New folder", { label: "Name", action: "Create" }))?.trim()
    if (title) create.mutate({ title, parent_id: parent })
  }
  return { move, newFolder, refresh }
}

function dropTarget(folder: string | null, move: (id: string, to: string | null) => void, setOver: (v: boolean) => void) {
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

export function Breadcrumb({ path, onMove }: { path: EntitySummary[]; onMove: (id: string, to: string | null) => void }) {
  const steps: { id: string | null; title: string }[] = [{ id: null, title: "Files" }, ...path.map((f) => ({ id: f.id, title: f.title }))]
  return (
    <nav className="flex min-w-0 flex-wrap items-center gap-1">
      {steps.map((s, i) => (
        <Step key={s.id ?? "top"} id={s.id} title={s.title} last={i === steps.length - 1} onMove={onMove} first={i === 0} />
      ))}
    </nav>
  )
}

function Step({
  id,
  title,
  last,
  first,
  onMove,
}: {
  id: string | null
  title: string
  last: boolean
  first: boolean
  onMove: (id: string, to: string | null) => void
}) {
  const [over, setOver] = useState(false)
  return (
    <>
      {!first && <ChevronRight className="size-5 self-center text-muted-foreground" />}
      {last ? (
        <h1 className="truncate">{title}</h1>
      ) : (
        <Link
          to="/files"
          search={id ? { folder: id } : {}}
          className={cn("truncate text-muted-foreground hover:text-foreground", over && "rounded-[3px] ring-1 ring-ring")}
          {...dropTarget(id, onMove, setOver)}
        >
          {title}
        </Link>
      )}
    </>
  )
}

const insideKey = (id: string) => [...filesKey, "inside", id] as const

const filesInside = async (id: string) =>
  ((await unwrap(api.GET("/api/v1/entities", { params: { query: { type: "file", parent_id: id, limit: 200 } } }))) ?? []).map(asFileItem)

export function FolderTile({ folder, all }: { folder: EntitySummary; all: EntitySummary[] }) {
  const navigate = useNavigate()
  const { move } = useFolderActions()
  const [over, setOver] = useState(false)
  const qc = useQueryClient()
  const { data: inside = [] } = useQuery({ queryKey: insideKey(folder.id), queryFn: () => filesInside(folder.id) })
  const subfolders = all.filter((f) => f.parent_id === folder.id).length
  const own = inside.filter((f) => fileMeta<string>(f, "thumb")).slice(0, 4)
  const { data: deeper = [] } = useQuery({
    queryKey: [...filesKey, "pictures-below", folder.id],
    enabled: own.length < 4 && subfolders > 0,
    queryFn: async () => {
      const found: FileItem[] = []
      const queue = all.filter((f) => f.parent_id === folder.id)
      for (let looked = 0; queue.length > 0 && found.length < 4 && looked < 12; looked++) {
        const next = queue.shift()!
        const files = await qc.fetchQuery({ queryKey: insideKey(next.id), queryFn: () => filesInside(next.id), staleTime: 10_000 })
        found.push(...files.filter((f) => fileMeta<string>(f, "thumb")))
        queue.push(...all.filter((f) => f.parent_id === next.id))
      }
      return found.slice(0, 4)
    },
  })
  const pictures = [...own, ...deeper].slice(0, 4)
  const count = inside.length + subfolders
  const open = () => navigate({ to: "/files", search: { folder: folder.id } })
  return (
    <ContextMenu>
      <ContextMenuTrigger asChild>
        <div
          role="button"
          tabIndex={0}
          draggable={!folder.builtin}
          onDragStart={(e) => {
            e.dataTransfer.setData(DRAG_FILE, folder.id)
            e.dataTransfer.effectAllowed = "move"
          }}
          onClick={open}
          onKeyDown={(e) => e.key === "Enter" && open()}
          {...dropTarget(folder.id, move, setOver)}
          className="group block cursor-pointer"
        >
          <div className={cn("relative aspect-square overflow-hidden rounded-xl border bg-muted", over && "ring-2 ring-ring")}>
            <Collage pictures={pictures} />
            <div
              className={cn(
                "absolute inset-x-0 bottom-0 flex items-center gap-1.5 px-2.5 pt-6 pb-2",
                pictures.length > 0 ? "bg-gradient-to-t from-black/60 to-transparent text-white" : "text-ochre",
              )}
            >
              <Folder className="size-4 shrink-0" />
              {folder.locked && (
                <span title="Hidden from Arza">
                  <Lock className="size-3.5" />
                </span>
              )}
            </div>
            <div className="absolute top-1.5 right-1.5" onClick={(e) => e.stopPropagation()}>
              <DropdownMenu>
                <DropdownMenuTrigger asChild>
                  <button
                    className="rounded-md bg-background/80 p-1 opacity-0 group-hover:opacity-100 hover:bg-background data-[state=open]:opacity-100"
                    aria-label="Folder actions"
                  >
                    <MoreHorizontal className="size-4" />
                  </button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end">
                  <FolderMenu parts={dropdownParts} folder={folder} all={all} />
                </DropdownMenuContent>
              </DropdownMenu>
            </div>
          </div>
          <div className="mt-1.5 truncate text-sm group-hover:underline">{folder.title || "Untitled"}</div>
          <div className="text-xs text-muted-foreground">{count === 0 ? "Empty" : count === 1 ? "1 item" : `${count} items`}</div>
        </div>
      </ContextMenuTrigger>
      <ContextMenuContent>
        <FolderMenu parts={contextParts} folder={folder} all={all} />
      </ContextMenuContent>
    </ContextMenu>
  )
}

function Collage({ pictures }: { pictures: FileItem[] }) {
  if (pictures.length === 0)
    return (
      <div
        className="absolute inset-0 flex items-center justify-center text-ochre"
        style={{ backgroundColor: "color-mix(in oklab, var(--ochre) 12%, var(--muted))" }}
      >
        <Folder className="size-14 fill-current opacity-25" strokeWidth={1.25} />
      </div>
    )
  const n = pictures.length
  return (
    <div className={cn("absolute inset-0 grid gap-0.5", n === 1 ? "grid-cols-1" : "grid-cols-2", n >= 3 && "grid-rows-2")}>
      {pictures.map((p, i) => (
        <img
          key={p.id}
          src={fileUrl(p.id, "thumb")}
          alt=""
          loading="lazy"
          className={cn("size-full object-cover", n === 3 && i === 0 && "row-span-2")}
        />
      ))}
    </div>
  )
}

function FolderMenu({ parts: P, folder, all }: { parts: MenuParts; folder: EntitySummary; all: EntitySummary[] }) {
  const { move, newFolder } = useFolderActions()
  const update = useUpdateEntity()
  const remove = useDeleteEntity()
  const aiLock = useAILock()
  const qc = useQueryClient()
  return (
    <>
      <P.Item onSelect={() => newFolder(folder.id)}>New folder inside</P.Item>
      {!folder.builtin && (
        <P.Item
          onSelect={async () => {
            const title = (await askValue("Rename folder", { initial: folder.title, action: "Rename" }))?.trim()
            if (title && title !== folder.title)
              update.mutate({ id: folder.id, title }, { onSuccess: () => qc.invalidateQueries({ queryKey: fileFoldersKey }) })
          }}
        >
          Rename
        </P.Item>
      )}
      {!folder.builtin && <MoveTo parts={P} id={folder.id} current={folder.parent_id ?? null} all={all} onMove={move} />}
      <P.Item
        onSelect={() =>
          aiLock.mutate({ id: folder.id, locked: !folder.locked }, { onSuccess: () => qc.invalidateQueries({ queryKey: fileFoldersKey }) })
        }
      >
        {folder.locked ? "Show to Arza" : "Hide folder from Arza"}
      </P.Item>
      {!folder.builtin && <P.Separator />}
      {!folder.builtin && (
        <P.Item
          variant="destructive"
          onSelect={async () => {
            const ok = await confirmAction(`Delete “${folder.title || "Untitled"}”?`, {
              body: "The folder and everything in it are deleted. You can restore them from Recent activity.",
              action: "Delete",
              destructive: true,
            })
            if (!ok) return
            await trashInside(folder.id, all)
            remove.mutate(folder, {
              onSuccess: () => {
                qc.invalidateQueries({ queryKey: fileFoldersKey })
                qc.invalidateQueries({ queryKey: filesKey })
              },
            })
          }}
        >
          Delete
        </P.Item>
      )}
    </>
  )
}

async function trashInside(id: string, all: EntitySummary[]) {
  const folders = all.filter((f) => f.id !== id && folderPath(all, f.id).some((p) => p.id === id))
  const files = (await Promise.all([id, ...folders.map((f) => f.id)].map((parent_id) => listAll({ type: "file", parent_id })))).flat()
  await Promise.all(
    [...files, ...folders].map((e) =>
      unwrap(api.DELETE("/api/v1/entities/{id}", { params: { path: { id: e.id } } })).catch(() => undefined),
    ),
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
  all: EntitySummary[]
  onMove: (id: string, to: string | null) => void
}) {
  const inside = (f: EntitySummary) => folderPath(all, f.id).some((p) => p.id === id)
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

const label = (all: EntitySummary[], f: EntitySummary) =>
  folderPath(all, f.id)
    .map((p) => p.title || "Untitled")
    .join(" / ")

export function FileTileMenu({
  file,
  all,
  children,
}: {
  file: { id: string; title?: string; locked?: boolean; parent_id?: string | null }
  all: EntitySummary[]
  children: ReactNode
}) {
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
          <div className="absolute top-1.5 right-1.5" onClick={(e) => e.preventDefault()}>
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <button
                  className="rounded-md bg-background/80 p-1 opacity-0 group-hover/file:opacity-100 hover:bg-background data-[state=open]:opacity-100 max-md:opacity-100"
                  aria-label="File actions"
                >
                  <MoreHorizontal className="size-4" />
                </button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                <FileMenu parts={dropdownParts} file={file} all={all} />
              </DropdownMenuContent>
            </DropdownMenu>
          </div>
        </div>
      </ContextMenuTrigger>
      <ContextMenuContent>
        <FileMenu parts={contextParts} file={file} all={all} />
      </ContextMenuContent>
    </ContextMenu>
  )
}

function FileMenu({
  parts: P,
  file,
  all,
}: {
  parts: MenuParts
  file: { id: string; title?: string; locked?: boolean; parent_id?: string | null }
  all: EntitySummary[]
}) {
  const { move, refresh } = useFolderActions()
  const update = useUpdateEntity()
  const remove = useDeleteEntity()
  const aiLock = useAILock()
  return (
    <>
      <P.Item
        onSelect={async () => {
          const title = (await askValue("Rename file", { initial: file.title, label: "Name", action: "Rename" }))?.trim()
          if (title && title !== file.title) update.mutate({ id: file.id, title }, { onSuccess: refresh })
        }}
      >
        Rename
      </P.Item>
      <MoveTo parts={P} id={file.id} current={file.parent_id ?? null} all={all} onMove={move} />
      <P.Item onSelect={() => aiLock.mutate({ id: file.id, locked: !file.locked }, { onSuccess: refresh })}>
        {file.locked ? "Show to Arza" : "Hide from Arza"}
      </P.Item>
      <P.Separator />
      <P.Item variant="destructive" onSelect={() => remove.mutate({ id: file.id, type: "file" }, { onSuccess: refresh })}>
        Delete
      </P.Item>
    </>
  )
}
