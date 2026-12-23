import { Pause, Play, Repeat, Shuffle, SkipBack, SkipForward } from "lucide-react"
import type { CSSProperties } from "react"
import { clock } from "@/lib/clock"
import { cn } from "@/lib/utils"
import { next, previous, repeat, seek, shuffle, toggle, usePlayer } from "./player"

const round =
  "relative flex shrink-0 items-center justify-center rounded-full text-foreground hover:bg-accent disabled:opacity-40 disabled:hover:bg-transparent"

export function Controls({ large }: { large?: boolean }) {
  const { playing, place, length, shuffled, repeats } = usePlayer()
  const small = cn(round, large ? "size-12 [&_svg]:size-5" : "size-8 [&_svg]:size-4")
  const middle = cn(round, large ? "size-12 [&_svg]:size-7" : "size-9 [&_svg]:size-4.5")
  const chosen = (on: boolean) =>
    on ? "text-verdigris after:absolute after:bottom-0.5 after:size-1 after:rounded-full after:bg-current" : "text-muted-foreground"
  return (
    <div className={cn("flex items-center", large ? "justify-between" : "justify-center gap-1.5")}>
      <button
        className={cn(small, chosen(shuffled))}
        aria-pressed={shuffled}
        onClick={() => shuffle(!shuffled)}
        aria-label="Shuffle"
        title="Shuffle"
      >
        <Shuffle />
      </button>
      <button className={middle} onClick={previous} aria-label="Previous" title="Previous">
        <SkipBack className="fill-current" />
      </button>
      <PlayPause playing={playing} className={large ? "size-16 [&_svg]:size-7" : "size-10 [&_svg]:size-4.5"} />
      <button className={middle} onClick={next} disabled={place + 1 >= length && !repeats} aria-label="Next" title="Next">
        <SkipForward className="fill-current" />
      </button>
      <button
        className={cn(small, chosen(repeats))}
        aria-pressed={repeats}
        onClick={() => repeat(!repeats)}
        aria-label="Repeat"
        title="Repeat"
      >
        <Repeat />
      </button>
    </div>
  )
}

export function PlayPause({ playing, className }: { playing: boolean; className?: string }) {
  const label = playing ? "Pause" : "Play"
  return (
    <button
      onClick={toggle}
      aria-label={label}
      title={label}
      className={cn("flex shrink-0 items-center justify-center rounded-full bg-foreground text-background hover:opacity-85", className)}
    >
      {playing ? <Pause className="fill-current" /> : <Play className="ml-[8%] fill-current" />}
    </button>
  )
}

export function Seek({ below }: { below?: boolean }) {
  const { position, duration } = usePlayer()
  const long = Math.max(1, duration)
  const at = Math.min(position, long)
  const slider = (
    <input
      type="range"
      min={0}
      max={long}
      step={1}
      value={at}
      onChange={(e) => seek(Number(e.target.value))}
      className={cn("seek min-w-0", below ? "h-8 w-full" : "flex-1")}
      style={{ "--done": `${(at / long) * 100}%` } as CSSProperties}
      aria-label="Place in the song"
      aria-valuetext={`${clock(position)} of ${clock(duration)}`}
    />
  )
  const time = "w-9 shrink-0 text-[12px] text-muted-foreground tabular-nums"
  if (below)
    return (
      <div>
        {slider}
        <div className="flex justify-between">
          <span className={time}>{clock(position)}</span>
          <span className={cn(time, "text-right")}>{clock(duration)}</span>
        </div>
      </div>
    )
  return (
    <div className="flex items-center gap-2">
      <span className={cn(time, "text-right")}>{clock(position)}</span>
      {slider}
      <span className={time}>{clock(duration)}</span>
    </div>
  )
}
