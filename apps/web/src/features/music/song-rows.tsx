import { Link } from "@tanstack/react-router"
import { Pause, Play } from "lucide-react"
import { useState, type ReactNode } from "react"
import type { Song } from "@/api/schema"
import { Rows } from "@/components/virtual"
import { clock } from "@/lib/clock"
import { useIsMobile } from "@/lib/use-mobile"
import { cn, counted } from "@/lib/utils"
import { Cover } from "./covers"
import { playQueue, toggle, usePlayer } from "./player"
import { songCover, type Queue } from "./songs"

type Shown = {
  count: number
  at: (index: number) => Song | undefined
  queue: Queue
  onRange?: (from: number, to: number) => void
  reveal?: number
  onAlbum?: boolean
  menu: (song: Song, index: number) => ReactNode
  onMove?: (song: Song, beside: Song, after: boolean) => void
}

const album = "w-[28%] shrink-0 max-lg:hidden"
const plays = "w-12 shrink-0 text-right max-md:hidden"
const length = "w-12 shrink-0 text-right"
const menuSpace = "w-8 shrink-0 max-md:w-11"

export function SongRows({ count, at, queue, onRange, reveal, onAlbum, menu, onMove }: Shown) {
  const { song: now, playing } = usePlayer()
  const phone = useIsMobile()
  const [over, setOver] = useState<{ id: string; after: boolean }>()
  const height = phone ? 60 : onAlbum ? 46 : 56
  if (count === 0) return null
  return (
    <div className="-mx-2">
      <div className="sticky top-0 z-10 flex h-8 items-center gap-3 border-b bg-background px-2 text-[13px] text-muted-foreground max-md:hidden">
        <span className="w-7 shrink-0 text-right">#</span>
        <span className="min-w-0 flex-1">Title</span>
        {!onAlbum && <span className={album}>Album</span>}
        <span className={plays}>Plays</span>
        <span className={length}>Length</span>
        <span className={menuSpace} />
      </div>
      <Rows count={count} height={height} keyOf={(i) => at(i)?.id ?? i} onRange={onRange} reveal={reveal}>
        {(i) => {
          const song = at(i)
          if (!song) return <div style={{ height }} />
          const on = now?.id === song.id
          return (
            <div
              style={{ height }}
              draggable={!!onMove}
              onDragStart={(e) => {
                e.dataTransfer.setData(dragSong, String(i))
                e.dataTransfer.effectAllowed = "move"
              }}
              onDragOver={(e) => {
                if (!onMove || !e.dataTransfer.types.includes(dragSong)) return
                e.preventDefault()
                const box = e.currentTarget.getBoundingClientRect()
                setOver({ id: song.id, after: e.clientY > box.top + box.height / 2 })
              }}
              onDragLeave={() => setOver(undefined)}
              onDrop={(e) => {
                const moved = at(Number(e.dataTransfer.getData(dragSong)))
                if (moved && over && moved.id !== song.id) onMove?.(moved, song, over.after)
                setOver(undefined)
              }}
              className={cn(
                "group relative flex items-center gap-3 rounded-md px-2 hover:bg-accent/50",
                i === reveal && "bg-accent",
                over?.id === song.id &&
                  "before:absolute before:inset-x-0 before:h-0.5 before:bg-verdigris " +
                    (over.after ? "before:-bottom-px" : "before:-top-px"),
              )}
            >
              <button
                onClick={() => (on ? toggle() : void playQueue(queue, { from: i, song }))}
                className="flex min-w-0 flex-1 items-center gap-3 self-stretch text-left"
                aria-label={on && playing ? `Pause ${song.title}` : `Play ${song.title}`}
              >
                <span className="flex w-7 shrink-0 justify-end text-[13px] text-muted-foreground tabular-nums max-md:hidden">
                  <span className={cn(on ? "hidden" : "group-hover:hidden")}>{(onAlbum && song.track_number) || i + 1}</span>
                  <span className={cn("text-foreground", on ? "text-verdigris" : "hidden group-hover:block")}>
                    {on && playing ? <Pause className="size-3.5 fill-current" /> : <Play className="size-3.5 fill-current" />}
                  </span>
                </span>
                {!onAlbum && (
                  <span className="size-10 shrink-0 max-md:size-11">
                    <Cover src={songCover(song)} name={song.album || song.title} className="rounded-md" />
                  </span>
                )}
                {onAlbum && (
                  <span className="w-5 shrink-0 text-right text-[13px] text-muted-foreground tabular-nums md:hidden">
                    {song.track_number || i + 1}
                  </span>
                )}
                <span className="min-w-0 flex-1">
                  <span className={cn("block truncate text-[15px] leading-5", on && "font-medium text-verdigris")}>{song.title}</span>
                  {!onAlbum && (song.artist || song.album) && (
                    <span className="block truncate text-[13px] leading-5 text-muted-foreground">
                      {song.artist}
                      {song.album && <span className="lg:hidden">{song.artist ? ` · ${song.album}` : song.album}</span>}
                    </span>
                  )}
                </span>
              </button>
              {!onAlbum &&
                (song.album_id ? (
                  <Link
                    to="/music/$id"
                    params={{ id: song.album_id }}
                    search={{ track: song.id }}
                    className={cn(album, "truncate py-1 text-[13px] text-muted-foreground hover:text-foreground hover:underline")}
                  >
                    {song.album}
                  </Link>
                ) : (
                  <span className={album} />
                ))}
              <span className={cn(plays, "text-[13px] text-muted-foreground tabular-nums")}>{song.plays > 0 && counted(song.plays)}</span>
              <span className={cn(length, "text-[13px] text-muted-foreground tabular-nums max-md:w-auto")}>
                {song.duration > 0 && clock(song.duration)}
              </span>
              <span className={cn(menuSpace, "flex justify-end")}>{menu(song, i)}</span>
            </div>
          )
        }}
      </Rows>
    </div>
  )
}

const dragSong = "application/x-arza-song"
