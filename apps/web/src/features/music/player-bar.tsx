import { Link } from "@tanstack/react-router"
import { Disc3, Pause, Play, SkipBack, SkipForward, X } from "lucide-react"
import { cn } from "@/lib/utils"
import { next, previous, seek, stop, toggle, usePlayer } from "./player"

export const clock = (s: number) => {
  if (!Number.isFinite(s) || s < 0) s = 0
  const m = Math.floor(s / 60)
  return `${m}:${String(Math.floor(s % 60)).padStart(2, "0")}`
}

/** The bar under the page while music plays: what's playing, its controls and where it is. */
export function PlayerBar({ compact }: { compact?: boolean }) {
  const p = usePlayer()
  const t = p.track
  if (!t) return null
  const length = p.duration || t.duration || 0
  const button = "rounded-full p-2 text-foreground hover:bg-accent disabled:opacity-40"
  return (
    <div className={cn("shrink-0 border-t bg-background print:hidden", compact ? "px-2 py-1.5" : "px-4 py-2")}>
      {compact && (
        <div className="mb-1 h-0.5 w-full bg-muted">
          <div className="h-full bg-foreground/60" style={{ width: length ? `${(p.position / length) * 100}%` : 0 }} />
        </div>
      )}
      <div className="flex items-center gap-3">
        <Link
          to="/music/$id"
          params={{ id: t.album_id || t.artist_id || t.id }}
          className="flex min-w-0 flex-1 items-center gap-3"
          title="Open"
        >
          {t.cover ? (
            <img src={t.cover} alt="" className="size-10 shrink-0 rounded-[3px] object-cover" />
          ) : (
            <span className="flex size-10 shrink-0 items-center justify-center rounded-[3px] bg-muted">
              <Disc3 className="size-5 text-muted-foreground" />
            </span>
          )}
          <span className="min-w-0">
            <span className="block truncate text-sm font-medium">{t.title}</span>
            <span className="block truncate text-xs text-muted-foreground">
              {t.artist}
              {t.album && !compact && ` · ${t.album}`}
            </span>
          </span>
        </Link>
        {!compact && (
          <button className={button} onClick={previous} aria-label="Previous">
            <SkipBack className="size-4" />
          </button>
        )}
        <button className={button} onClick={toggle} aria-label={p.playing ? "Pause" : "Play"}>
          {p.playing ? <Pause className="size-5" /> : <Play className="size-5" />}
        </button>
        <button className={button} onClick={next} disabled={p.index + 1 >= p.queue.length} aria-label="Next">
          <SkipForward className="size-4" />
        </button>
        {!compact && (
          <div className="flex w-72 items-center gap-2 text-[11px] text-muted-foreground tabular-nums max-lg:w-48">
            <span>{clock(p.position)}</span>
            <input
              type="range"
              min={0}
              max={Math.max(1, length)}
              step={1}
              value={Math.min(p.position, length)}
              onChange={(e) => seek(Number(e.target.value))}
              className="h-1 min-w-0 flex-1 accent-foreground"
              aria-label="Position"
            />
            <span>{clock(length)}</span>
          </div>
        )}
        <button className={cn(button, "text-muted-foreground")} onClick={stop} aria-label="Stop and close">
          <X className="size-4" />
        </button>
      </div>
    </div>
  )
}
