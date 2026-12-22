import { FolderInput } from "lucide-react"
import type { ReactNode } from "react"
import { toast } from "sonner"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { useAlbums, useMovePhotos } from "./api"

/** "Move to album" for one photo or several; current is their album, null for no album, undefined when they're mixed. */
export function MoveToAlbum({
  ids,
  current,
  trigger,
  onMoved,
}: {
  ids: string[]
  current?: string | null
  trigger?: ReactNode
  onMoved?: () => void
}) {
  const albums = useAlbums()
  const move = useMovePhotos()
  const root = albums.data?.root_id
  const to = (id: string, title: string) =>
    move.mutate(
      { ids, to: id },
      {
        onSuccess: () => {
          toast.success(ids.length === 1 ? `Moved to ${title}` : `Moved ${ids.length} to ${title}`)
          onMoved?.()
        },
        onError: (e) => toast.error(e instanceof Error ? e.message : "Couldn't move them"),
      },
    )
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild disabled={!ids.length || move.isPending}>
        {trigger ?? (
          <button className="rounded-full p-2 text-white/85 hover:bg-white/15 hover:text-white" aria-label="Move to album">
            <FolderInput className="size-5" />
          </button>
        )}
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="max-h-80 overflow-y-auto">
        <DropdownMenuLabel>Move to album</DropdownMenuLabel>
        {(albums.data?.albums ?? [])
          .filter((a) => a.id !== current)
          .map((a) => (
            <DropdownMenuItem key={a.id} onSelect={() => to(a.id, a.title)}>
              {a.title}
            </DropdownMenuItem>
          ))}
        {root && current !== null && (
          <>
            <DropdownMenuSeparator />
            <DropdownMenuItem onSelect={() => to(root, "No album")}>No album</DropdownMenuItem>
          </>
        )}
        {!albums.data?.albums?.length && current === null && <DropdownMenuItem disabled>No albums yet</DropdownMenuItem>}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
