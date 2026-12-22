import { Link } from "@tanstack/react-router"
import { Pause, Play, SkipBack, SkipForward, X } from "lucide-react"
import { clock } from "@/lib/clock"
import { cn } from "@/lib/utils"
import { Cover } from "./covers"
import { next, previous, seek, stop, toggle, usePlayer } from "./player"
import { songCover } from "./songs"

export function PlayerBar({ compact }: { compact?: boolean }) {
  const { song, playing, position, duration, place, length } = usePlayer()
  if (!song) return null
  const home = song.album_id || song.artist_id
  const button = "rounded-full p-2 text-foreground hover:bg-accent disabled:opacity-40"
  return (
    <div className={cn("shrink-0 border-t bg-background print:hidden", compact ? "px-2 py-1.5" : "px-4 py-2")}>
      {compact && (
        <div className="mb-1 h-0.5 w-full bg-muted">
          <div className="h-full bg-foreground/60" style={{ width: duration ? `${(position / duration) * 100}%` : 0 }} />
        </div>
      )}
      <div className="flex items-center gap-3">
        <Link
          to="/music/$id"
          params={{ id: home ?? song.id }}
          search={home ? { track: song.id } : {}}
          className="flex min-w-0 flex-1 items-center gap-3"
          title="Open"
        >
          <span className="size-10 shrink-0">
            <Cover src={songCover(song)} name={song.album || song.title} className="rounded-[3px]" />
          </span>
          <span className="min-w-0">
            <span className="block truncate text-sm font-medium">{song.title}</span>
            <span className="block truncate text-xs text-muted-foreground">
              {[song.artist, !compact && song.album].filter(Boolean).join(" · ")}
            </span>
          </span>
        </Link>
        {!compact && (
          <button className={button} onClick={previous} aria-label="Previous">
            <SkipBack className="size-4" />
          </button>
        )}
        <button className={button} onClick={toggle} aria-label={playing ? "Pause" : "Play"}>
          {playing ? <Pause className="size-5" /> : <Play className="size-5" />}
        </button>
        <button className={button} onClick={next} disabled={place + 1 >= length} aria-label="Next">
          <SkipForward className="size-4" />
        </button>
        {!compact && (
          <div className="flex w-72 items-center gap-2 text-[11px] text-muted-foreground tabular-nums max-lg:w-48">
            <span>{clock(position)}</span>
            <input
              type="range"
              min={0}
              max={Math.max(1, duration)}
              step={1}
              value={Math.min(position, duration)}
              onChange={(e) => seek(Number(e.target.value))}
              className="h-1 min-w-0 flex-1 accent-foreground"
              aria-label="Position"
            />
            <span>{clock(duration)}</span>
          </div>
        )}
        <button className={cn(button, "text-muted-foreground")} onClick={stop} aria-label="Stop and close">
          <X className="size-4" />
        </button>
      </div>
    </div>
  )
}
