import { Folder, Lock } from "lucide-react"
import type { ReactNode } from "react"
import { cn } from "@/lib/utils"

export const folderGrid = "grid grid-cols-[repeat(auto-fill,minmax(13rem,1fr))] gap-2 max-md:grid-cols-2"

export const folderCell =
  "flex h-12 min-w-0 items-center gap-2.5 rounded-xl border bg-card pr-2 pl-3 text-left hover:border-input hover:bg-accent/40"

export function FolderFace({
  name,
  count,
  locked,
  color,
  picture,
}: {
  name: string
  count?: ReactNode
  locked?: boolean
  color: string
  picture?: ReactNode
}) {
  return (
    <>
      {picture ?? <Folder className="size-4.5 shrink-0 fill-current/15" strokeWidth={1.6} style={{ color }} />}
      <span className="min-w-0 flex-1 truncate text-[14px] font-medium">{name}</span>
      {locked && <Lock aria-label="Hidden from AI" className="size-3.5 shrink-0 text-muted-foreground" />}
      {count !== undefined && <span className={cn("shrink-0 text-[12px] text-muted-foreground tabular-nums")}>{count}</span>}
    </>
  )
}
