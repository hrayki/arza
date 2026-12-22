import { Play, Volume2 } from "lucide-react"
import type { ReactNode } from "react"
import type { Song } from "@/api/schema"
import { Rows } from "@/components/virtual"
import { clock } from "@/lib/clock"
import { cn, plural } from "@/lib/utils"
import { Cover } from "./covers"
import { playQueue, usePlayer } from "./player"
import { songCover, type Queue } from "./songs"

export function SongRows({
  count,
  at,
  queue,
  onRange,
  reveal,
  onAlbum,
  actions,
}: {
  count: number
  at: (index: number) => Song | undefined
  queue: Queue
  onRange?: (from: number, to: number) => void
  reveal?: number
  onAlbum?: boolean
  actions?: (song: Song, index: number) => ReactNode
}) {
  const { song: now, playing } = usePlayer()
  return (
    <Rows count={count} height={48} keyOf={(i) => at(i)?.id ?? i} onRange={onRange} reveal={reveal} className="-mx-2">
      {(i) => {
        const song = at(i)
        if (!song) return <div className="h-12" />
        const on = now?.id === song.id
        const number = (onAlbum && song.track_number) || i + 1
        return (
          <div className={cn("group flex h-12 items-center gap-3 rounded-md px-2 text-sm hover:bg-accent/60", i === reveal && "bg-accent")}>
            <button
              onClick={() => void playQueue(queue, { from: i, song })}
              className="flex h-full min-w-0 flex-1 items-center gap-3 text-left"
              aria-label={`Play ${song.title}`}
              title="Play from here"
            >
              <span className="flex w-6 shrink-0 justify-end text-xs text-muted-foreground tabular-nums">
                {on && playing ? (
                  <Volume2 className="size-3.5 text-chart-4" />
                ) : (
                  <>
                    <span className="group-hover:hidden">{number}</span>
                    <Play className="hidden size-3.5 fill-current text-foreground group-hover:block" />
                  </>
                )}
              </span>
              {!onAlbum && (
                <span className="size-9 shrink-0">
                  <Cover src={songCover(song)} name={song.album || song.title} className="rounded-md" />
                </span>
              )}
              <span className="min-w-0 flex-1">
                <span className={cn("block truncate font-medium", on && "text-chart-4")}>{song.title}</span>
                <span className="block truncate text-xs text-muted-foreground">
                  {song.artist}
                  {!onAlbum && song.album && <span className="lg:hidden">{song.artist ? ` · ${song.album}` : song.album}</span>}
                </span>
              </span>
              {!onAlbum && <span className="w-1/4 shrink-0 truncate text-xs text-muted-foreground max-lg:hidden">{song.album}</span>}
            </button>
            <span
              className="w-8 shrink-0 text-right text-xs text-muted-foreground tabular-nums max-sm:hidden"
              title={song.plays > 0 ? `Played ${plural(song.plays, "time")}` : undefined}
            >
              {song.plays > 0 && song.plays.toLocaleString()}
            </span>
            <span className="w-10 shrink-0 text-right text-xs text-muted-foreground tabular-nums">
              {song.duration > 0 && clock(song.duration)}
            </span>
            {actions?.(song, i)}
          </div>
        )
      }}
    </Rows>
  )
}
