import { useNavigate, useParams } from "@tanstack/react-router"
import type { ReactNode } from "react"
import { toast } from "sonner"
import { useAILock, useUpdateEntity } from "@/api/hooks"
import type { FolderEntity, NoteEntity } from "@/api/schema"
import { ContextMenu, ContextMenuContent, ContextMenuTrigger } from "@/components/ui/context-menu"
import { contextParts, type MenuParts } from "@/components/ui/menu-parts"
import { useRemove } from "@/lib/remove"
import { folderPaths, isWithin } from "./folders"

export type Item = NoteEntity | FolderEntity

export const DRAG_NOTE = "application/x-arza-entity"

export const dragged = (item: Item) => ({
  draggable: true,
  onDragStart: (e: React.DragEvent) => {
    e.dataTransfer.setData(DRAG_NOTE, item.id)
    e.dataTransfer.effectAllowed = "move"
  },
})

function usePin() {
  const update = useUpdateEntity()
  return async (note: NoteEntity) => {
    const pinned = !note.properties.pinned
    const now = await update.mutateAsync({ id: note.id, properties: { pinned } }).catch(() => undefined)
    if (!now) return
    toast.success(pinned ? "Pinned to the top" : "Unpinned", {
      description: pinned && !note.locked ? "An AI you connect reads pinned notes first." : undefined,
    })
  }
}

export function useMoveNote(folders: FolderEntity[]) {
  const update = useUpdateEntity()
  return async ({ id, parent_id: from }: Item, to: string | null) => {
    if (id === to || (from ?? null) === to) return
    const name = folders.find((f) => f.id === to)?.title || "Untitled"
    const now = await update.mutateAsync({ id, parent_id: to ?? "" }).catch(() => undefined)
    if (!now) return
    toast.success(to ? `Moved to ${name}` : "Moved out of its folder", {
      action: { label: "Undo", onClick: () => update.mutate({ id, parent_id: from ?? "" }) },
    })
  }
}

export function NoteMenu({
  parts: P,
  item,
  folders,
  children,
}: {
  parts: MenuParts
  item: Item
  folders: FolderEntity[]
  children?: ReactNode
}) {
  const aiLock = useAILock()
  const remove = useRemove()
  const pin = usePin()
  const move = useMoveNote(folders)
  const navigate = useNavigate()
  const { noteId } = useParams({ strict: false })
  const isFolder = item.type === "folder"
  const targets = folderPaths(folders).filter((f) => f.id !== item.parent_id && !(isFolder && isWithin(folders, f.id, item.id)))
  const leaves = () => {
    if (noteId === item.id) void navigate({ to: "/notes" })
  }
  return (
    <>
      {children}
      {!isFolder && <P.Item onSelect={() => void pin(item)}>{item.properties.pinned ? "Unpin" : "Pin to the top"}</P.Item>}
      <P.Sub>
        <P.SubTrigger>Move to</P.SubTrigger>
        <P.SubContent className="max-h-80 max-w-[min(20rem,70vw)] overflow-y-auto">
          {item.parent_id && <P.Item onSelect={() => void move(item, null)}>No folder</P.Item>}
          {targets.map((f) => (
            <P.Item key={f.id} onSelect={() => void move(item, f.id)}>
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

export function WithNoteMenu({ item, folders, children }: { item: Item; folders: FolderEntity[]; children: ReactNode }) {
  return (
    <ContextMenu>
      <ContextMenuTrigger asChild>{children}</ContextMenuTrigger>
      <ContextMenuContent>
        <NoteMenu parts={contextParts} item={item} folders={folders} />
      </ContextMenuContent>
    </ContextMenu>
  )
}
