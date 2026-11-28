import { Repeat } from "lucide-react"
import { addDays, addMinutes, format, isToday, startOfDay } from "date-fns"
import { useEffect, useRef, useState } from "react"
import { cn } from "@/lib/utils"
import { layoutDay, onDay, sortEvents, timeLabel, type CalEvent } from "./events"

const HOUR = 48

type Props = {
  weekStart: Date
  events: CalEvent[]
  onCreate: (day: Date, start?: Date) => void
  onOpen: (id: string) => void
}

export function WeekView({ weekStart, events, onCreate, onOpen }: Props) {
  const days = Array.from({ length: 7 }, (_, i) => addDays(weekStart, i))
  const scroller = useRef<HTMLDivElement>(null)
  const now = useNow()

  useEffect(() => {
    scroller.current?.scrollTo({ top: HOUR * 7.5 })
  }, [])

  const allDay = events.filter((e) => e.allDay)
  const timed = events.filter((e) => !e.allDay)

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <div className="grid grid-cols-[3.5rem_repeat(7,minmax(0,1fr))] overflow-y-hidden border-b [scrollbar-gutter:stable]">
        <div />
        {days.map((d) => (
          <div key={d.toISOString()} className="flex items-baseline gap-1.5 border-l px-2 py-1.5">
            <span className="text-[11px] font-medium tracking-wide text-muted-foreground uppercase">{format(d, "EEE")}</span>
            <span
              className={cn(
                "flex size-6 items-center justify-center rounded-full text-sm tabular-nums",
                isToday(d) && "bg-today font-semibold text-white",
              )}
            >
              {format(d, "d")}
            </span>
          </div>
        ))}
        <div className="py-1 pr-1 text-right text-[10px] text-muted-foreground">all-day</div>
        {days.map((d) => (
          <div key={d.toISOString()} className="flex min-h-7 cursor-pointer flex-col gap-0.5 border-l p-0.5" onClick={() => onCreate(d)}>
            {allDay
              .filter((e) => onDay(e, d))
              .sort(sortEvents)
              .map((e) => (
                <button
                  key={e.key}
                  onClick={(ev) => {
                    ev.stopPropagation()
                    onOpen(e.id)
                  }}
                  className="truncate rounded-[3px] bg-event-soft px-1.5 py-0.5 text-left text-xs"
                >
                  {e.title || "Untitled"}
                </button>
              ))}
          </div>
        ))}
      </div>

      <div ref={scroller} className="min-h-0 flex-1 overflow-y-auto [scrollbar-gutter:stable]">
        <div className="relative grid grid-cols-[3.5rem_repeat(7,minmax(0,1fr))]" style={{ height: HOUR * 24 }}>
          <div className="relative">
            {Array.from({ length: 23 }, (_, h) => (
              <div
                key={h}
                className="absolute right-2 -translate-y-1/2 text-[10px] text-muted-foreground tabular-nums"
                style={{ top: (h + 1) * HOUR }}
              >
                {String(h + 1).padStart(2, "0")}:00
              </div>
            ))}
          </div>
          {days.map((d) => (
            <div
              key={d.toISOString()}
              className="relative cursor-pointer border-l"
              onClick={(e) => {
                const rect = e.currentTarget.getBoundingClientRect()
                const minutes = Math.floor(((e.clientY - rect.top) / HOUR) * 2) * 30
                onCreate(d, addMinutes(startOfDay(d), minutes))
              }}
            >
              {Array.from({ length: 24 }, (_, h) => (
                <div key={h} className="pointer-events-none absolute inset-x-0 border-t border-border/60" style={{ top: h * HOUR }} />
              ))}
              {layoutDay(
                timed.filter((e) => onDay(e, d)),
                d,
              ).map(({ e, topMin, durationMin, col, cols }) => (
                <button
                  key={e.key}
                  onClick={(ev) => {
                    ev.stopPropagation()
                    onOpen(e.id)
                  }}
                  className="absolute overflow-hidden rounded-md border-l-2 border-event bg-event-soft px-1.5 py-0.5 text-left text-xs leading-tight hover:brightness-95"
                  style={{
                    top: (topMin / 60) * HOUR + 1,
                    height: Math.max((durationMin / 60) * HOUR - 2, 16),
                    left: `calc(${(col / cols) * 100}% + 2px)`,
                    width: `calc(${100 / cols}% - 4px)`,
                  }}
                >
                  <div className="flex items-center gap-1 truncate font-medium">
                    <span className="truncate">{e.title || "Untitled"}</span>
                    {e.recurring && <Repeat className="size-3 shrink-0 opacity-50" />}
                  </div>
                  {durationMin >= 45 && (
                    <div className="truncate text-muted-foreground tabular-nums">
                      {timeLabel(e.start)}–{timeLabel(e.end)}
                      {e.location ? ` · ${e.location}` : ""}
                    </div>
                  )}
                </button>
              ))}
              {isToday(d) && (
                <div
                  className="pointer-events-none absolute inset-x-0 z-10 border-t-2 border-today"
                  style={{ top: ((now.getHours() * 60 + now.getMinutes()) / 60) * HOUR }}
                >
                  <div className="-mt-[5px] -ml-[5px] size-2 rounded-full bg-today" />
                </div>
              )}
            </div>
          ))}
        </div>
      </div>
    </div>
  )
}

function useNow() {
  const [now, setNow] = useState(() => new Date())
  useEffect(() => {
    const t = setInterval(() => setNow(new Date()), 60_000)
    return () => clearInterval(t)
  }, [])
  return now
}
