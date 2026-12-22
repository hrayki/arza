import { Check, Heart, Play } from "lucide-react"
import { useRef } from "react"
import type { PhotoItem } from "@/api/schema"
import { clock } from "@/lib/clock"
import { cn } from "@/lib/utils"
import { Thumb } from "./thumb"

const held = 420

export function PhotoTile({
  photo: p,
  chosen,
  onOpen,
  onChoose,
}: {
  photo: PhotoItem
  chosen?: boolean
  onOpen: () => void
  onChoose?: () => void
}) {
  const holding = useRef<number>(undefined)
  const wasHeld = useRef(false)
  const choosing = chosen !== undefined
  const release = () => window.clearTimeout(holding.current)
  return (
    <div className={cn("group/photo relative size-full overflow-hidden rounded-[3px] bg-muted", chosen && "bg-accent")}>
      <button
        aria-label={p.title}
        aria-pressed={chosen}
        onClick={() => {
          if (wasHeld.current) wasHeld.current = false
          else if (choosing) onChoose?.()
          else onOpen()
        }}
        onPointerDown={(e) => {
          wasHeld.current = false
          if (e.pointerType !== "touch" || !onChoose || choosing) return
          holding.current = window.setTimeout(() => {
            wasHeld.current = true
            onChoose()
          }, held)
        }}
        onPointerUp={release}
        onPointerCancel={release}
        onPointerLeave={release}
        onContextMenu={(e) => matchMedia("(pointer: coarse)").matches && e.preventDefault()}
        className={cn("block size-full [-webkit-touch-callout:none] select-none", chosen && "scale-[0.88] overflow-hidden rounded-[3px]")}
      >
        <Thumb photo={p} className="size-full object-cover" />
      </button>
      {onChoose && (
        <button
          tabIndex={choosing ? -1 : undefined}
          aria-label={chosen ? `Take ${p.title} out` : `Select ${p.title}`}
          onClick={onChoose}
          className={cn(
            "absolute top-1.5 left-1.5 flex size-6 items-center justify-center rounded-full border-2 border-white text-white shadow-sm",
            chosen ? "bg-foreground" : "bg-black/25",
            choosing ? "pointer-events-none" : "opacity-0 group-hover/photo:opacity-100 focus-visible:opacity-100 pointer-coarse:hidden",
          )}
        >
          <Check className={cn("size-3.5", !chosen && choosing && "opacity-0")} strokeWidth={3} />
        </button>
      )}
      {p.favourite && <Heart className="pointer-events-none absolute right-1.5 bottom-1.5 size-4 fill-white text-white drop-shadow-md" />}
      {p.kind === "video" && (
        <span className="pointer-events-none absolute top-1.5 right-1.5 flex items-center gap-1 rounded-[3px] bg-black/60 px-1.5 py-0.5 text-[11px] text-white tabular-nums">
          <Play className="size-2.5 fill-current" />
          {p.duration ? clock(p.duration) : ""}
        </span>
      )}
    </div>
  )
}
