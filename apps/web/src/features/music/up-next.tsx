import { useEffect, useState } from "react"
import { listed } from "@/components/page"
import { clock } from "@/lib/clock"
import { cn, counted } from "@/lib/utils"
import { Cover } from "./covers"
import { jump, upcoming, usePlayer } from "./player"
import { songCover } from "./songs"

const most = 25

export function UpNext({ className }: { className?: string }) {
  const { place, length, arranged } = usePlayer()
  const [ahead, setAhead] = useState<Awaited<ReturnType<typeof upcoming>>>()
  useEffect(() => {
    let asked = true
    void upcoming(most).then(
      (songs) => asked && setAhead(songs),
      () => asked && setAhead([]),
    )
    return () => {
      asked = false
    }
  }, [place, length, arranged])
  const left = length - place - 1
  if (!ahead) return null
  if (left <= 0) return <p className={cn("text-[15px] text-muted-foreground", className)}>This is the last song.</p>
  return (
    <div className={className}>
      <ul>
        {ahead.map(({ place: at, song }) => (
          <li key={`${at} ${song.id}`}>
            <button onClick={() => jump(at)} className={cn(listed, "min-h-13 w-[calc(100%+1rem)] text-left max-md:min-h-14")}>
              <span className="size-10 shrink-0">
                <Cover src={songCover(song)} name={song.album || song.title} className="rounded-md" />
              </span>
              <span className="min-w-0 flex-1">
                <span className="block truncate text-[15px] leading-5">{song.title}</span>
                {song.artist && <span className="block truncate text-[13px] leading-5 text-muted-foreground">{song.artist}</span>}
              </span>
              <span className="shrink-0 text-[13px] text-muted-foreground tabular-nums">{song.duration > 0 && clock(song.duration)}</span>
            </button>
          </li>
        ))}
      </ul>
      {left > ahead.length && <p className="pt-2 text-[13px] text-muted-foreground">and {counted(left - ahead.length)} more after these</p>}
    </div>
  )
}
