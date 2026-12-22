import { Link } from "@tanstack/react-router"
import { ListMusic, SkipForward, X } from "lucide-react"
import { lazy, Suspense } from "react"
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover"
import { useOverlay } from "@/lib/overlay"
import { useKey } from "@/lib/use-key"
import { cn } from "@/lib/utils"
import { Controls, PlayPause, Seek } from "./controls"
import { Cover } from "./covers"
import { next, stop, toggle, usePlayer } from "./player"
import { songCover } from "./songs"

const NowPlaying = lazy(() => import("./now-playing").then((m) => ({ default: m.NowPlaying })))
const UpNext = lazy(() => import("./up-next").then((m) => ({ default: m.UpNext })))

const presses = (at: EventTarget | null) =>
  at instanceof Element && !!at.closest("button, a, [role=slider], [role=tab], [role=switch], audio, video") && at.matches(":focus-visible")

export function PlayerBar({ compact }: { compact?: boolean }) {
  const { song } = usePlayer()
  useKey((e) => {
    if (e.key !== " " || !song || presses(e.target)) return
    e.preventDefault()
    toggle()
  })
  if (!song) return null
  return compact ? <PhoneBar /> : <WideBar />
}

const quiet = "flex size-9 shrink-0 items-center justify-center rounded-full text-muted-foreground hover:bg-accent hover:text-foreground"

function WideBar() {
  const { song } = usePlayer()
  if (!song) return null
  const home = song.album_id || song.artist_id || song.id
  return (
    <section
      aria-label="Playing"
      className="grid shrink-0 grid-cols-[minmax(0,1fr)_minmax(16rem,28rem)_minmax(0,1fr)] items-center gap-6 border-t bg-card px-5 py-2.5 print:hidden"
    >
      <div className="flex min-w-0 items-center gap-3.5">
        <Link to="/music/$id" params={{ id: home }} search={{ track: song.id }} className="size-13 shrink-0" tabIndex={-1} aria-hidden>
          <Cover src={songCover(song)} name={song.album || song.title} className="rounded-md" />
        </Link>
        <div className="min-w-0">
          <Link
            to="/music/$id"
            params={{ id: home }}
            search={{ track: song.id }}
            className="block truncate font-serif text-[17px] leading-6 font-medium hover:underline"
          >
            {song.title}
          </Link>
          {song.artist && (
            <span className="block truncate text-[13px] text-muted-foreground">
              {song.artist_id ? (
                <Link to="/music/$id" params={{ id: song.artist_id }} className="hover:text-foreground hover:underline">
                  {song.artist}
                </Link>
              ) : (
                song.artist
              )}
            </span>
          )}
        </div>
      </div>
      <div>
        <Controls />
        <Seek />
      </div>
      <div className="flex justify-end gap-1">
        <Popover>
          <PopoverTrigger asChild>
            <button
              className={cn(quiet, "data-[state=open]:bg-accent data-[state=open]:text-foreground")}
              aria-label="What plays next"
              title="What plays next"
            >
              <ListMusic className="size-4.5" />
            </button>
          </PopoverTrigger>
          <PopoverContent align="end" sideOffset={14} className="max-h-[min(32rem,70vh)] w-96 overflow-y-auto px-5 py-4">
            <h2 className="mb-1 font-serif text-[20px] leading-7 font-medium">Next</h2>
            <Suspense>
              <UpNext />
            </Suspense>
          </PopoverContent>
        </Popover>
        <button className={quiet} onClick={stop} aria-label="Stop the music" title="Stop the music">
          <X className="size-4.5" />
        </button>
      </div>
    </section>
  )
}

function PhoneBar() {
  const { song, playing, position, duration, place, length, repeats } = usePlayer()
  const overlay = useOverlay()
  if (!song) return null
  return (
    <section aria-label="Playing" className="relative shrink-0 border-t bg-card print:hidden">
      <div
        className="absolute inset-x-0 -top-px h-0.5 origin-left bg-verdigris"
        style={{ transform: `scaleX(${duration ? position / duration : 0})` }}
      />
      <div className="flex items-center gap-1 py-1.5 pr-1 pl-3">
        <button
          onClick={overlay.show}
          aria-label={`${song.title}: open the player`}
          className="flex min-w-0 flex-1 items-center gap-3 text-left"
        >
          <span className="size-11 shrink-0">
            <Cover src={songCover(song)} name={song.album || song.title} className="rounded-md" />
          </span>
          <span className="min-w-0">
            <span className="block truncate text-[15px] leading-5 font-medium">{song.title}</span>
            <span className="block truncate text-[13px] leading-5 text-muted-foreground">{song.artist}</span>
          </span>
        </button>
        <PlayPause playing={playing} className="size-11 bg-transparent text-foreground [&_svg]:size-6" />
        <button
          className="flex size-11 items-center justify-center rounded-full disabled:opacity-40"
          onClick={next}
          disabled={place + 1 >= length && !repeats}
          aria-label="Next"
        >
          <SkipForward className="size-5 fill-current" />
        </button>
      </div>
      <Suspense>{overlay.shown && <NowPlaying onClose={overlay.hide} />}</Suspense>
    </section>
  )
}
