import { Repeat } from "lucide-react"
import { format, isToday, set } from "date-fns"
import { useEffect, useRef, useState, type RefObject } from "react"
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover"
import { cn } from "@/lib/utils"
import { TaskMark } from "./task-mark"
import { layoutDay, onDay, sortEvents, timeLabel, type CalEvent } from "./events"

const HOUR = 48

type Props = {
  days: Date[]
  events: CalEvent[]
  onCreate: (day: Date, start?: Date) => void
  onOpen: (id: string) => void
}

export function WeekView({ days, events, onCreate, onOpen }: Props) {
  const scroller = useRef<HTMLDivElement>(null)
  const now = useNow()
  const lanes = useLanes(scroller, days.length)
  const columns = { gridTemplateColumns: `3.5rem repeat(${days.length}, minmax(0, 1fr))` }

  useEffect(() => {
    scroller.current?.scrollTo({ top: HOUR * 7.5 })
  }, [])

  const allDay = events.filter((e) => e.allDay)
  const timed = events.filter((e) => !e.allDay)

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <div className="grid overflow-y-hidden border-b [scrollbar-gutter:stable]" style={columns}>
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
                  title={e.title || "Untitled"}
                  className="flex items-center gap-1 rounded-[3px] bg-event-soft px-1.5 py-0.5 text-left text-xs"
                >
                  {e.task && <TaskMark />}
                  <span className="truncate">{e.title || "Untitled"}</span>
                </button>
              ))}
          </div>
        ))}
      </div>

      <div ref={scroller} className="min-h-0 flex-1 overflow-y-auto [scrollbar-gutter:stable]">
        <div className="relative grid" style={{ ...columns, height: HOUR * 24 }}>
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
                const half = Math.min(47, Math.floor(((e.clientY - rect.top) / HOUR) * 2))
                onCreate(d, set(d, { hours: Math.floor(half / 2), minutes: (half % 2) * 30, seconds: 0, milliseconds: 0 }))
              }}
            >
              {Array.from({ length: 24 }, (_, h) => (
                <div key={h} className="pointer-events-none absolute inset-x-0 border-t border-border/60" style={{ top: h * HOUR }} />
              ))}
              <DayEvents events={timed.filter((e) => onDay(e, d))} day={d} lanes={lanes} onOpen={onOpen} />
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

const MORE_WIDTH = 30
const LANE_WIDTH = 64

function useLanes(scroller: RefObject<HTMLDivElement | null>, count: number) {
  const [lanes, setLanes] = useState(2)
  useEffect(() => {
    const el = scroller.current
    if (!el) return
    const measure = () => setLanes(Math.max(1, Math.floor(((el.clientWidth - 56) / count - MORE_WIDTH) / LANE_WIDTH)))
    const observer = new ResizeObserver(measure)
    observer.observe(el)
    measure()
    return () => observer.disconnect()
  }, [scroller, count])
  return lanes
}

function DayEvents({ events, day, lanes, onOpen }: { events: CalEvent[]; day: Date; lanes: number; onOpen: (id: string) => void }) {
  const laid = layoutDay(events, day)
  const crowded = new Set(laid.filter((l) => l.cols > lanes).map((l) => l.cluster))
  const hidden = new Map<number, typeof laid>()
  for (const l of laid) if (crowded.has(l.cluster) && l.col >= lanes) hidden.set(l.cluster, [...(hidden.get(l.cluster) ?? []), l])
  return (
    <>
      {laid
        .filter((l) => !crowded.has(l.cluster) || l.col < lanes)
        .map(({ e, topMin, durationMin, col, cols, cluster }) => {
          const across = crowded.has(cluster) ? lanes : cols
          const room = crowded.has(cluster) ? `(100% - ${MORE_WIDTH}px)` : "100%"
          return (
            <button
              key={e.key}
              title={`${timeLabel(e.start)} ${e.title || "Untitled"}`}
              onClick={(ev) => {
                ev.stopPropagation()
                onOpen(e.id)
              }}
              className="absolute overflow-hidden rounded-md border-l-2 border-event bg-event-soft px-1.5 py-0.5 text-left text-xs leading-tight hover:brightness-95"
              style={{
                top: (topMin / 60) * HOUR + 1,
                height: Math.max((durationMin / 60) * HOUR - 2, 16),
                left: `calc(${room} * ${col / across} + 2px)`,
                width: `calc(${room} / ${across} - 4px)`,
              }}
            >
              <div className="flex items-center gap-1 truncate font-medium">
                {e.task && <TaskMark />}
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
          )
        })}
      {[...hidden.values()].map((more) => (
        <More
          key={more[0].e.key}
          events={more.map((m) => m.e)}
          top={(Math.min(...more.map((m) => m.topMin)) / 60) * HOUR + 1}
          onOpen={onOpen}
        />
      ))}
    </>
  )
}

function More({ events, top, onOpen }: { events: CalEvent[]; top: number; onOpen: (id: string) => void }) {
  const [open, setOpen] = useState(false)
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <button
          onClick={(ev) => ev.stopPropagation()}
          aria-label={`${events.length} more`}
          className="absolute right-0.5 flex h-5 items-center justify-center rounded-md bg-muted text-[11px] font-medium text-muted-foreground tabular-nums hover:bg-accent hover:text-foreground"
          style={{ top, width: MORE_WIDTH - 4 }}
        >
          +{events.length}
        </button>
      </PopoverTrigger>
      <PopoverContent align="start" className="w-64 p-1" onClick={(ev) => ev.stopPropagation()}>
        {events.map((e) => (
          <button
            key={e.key}
            onClick={() => {
              setOpen(false)
              onOpen(e.id)
            }}
            className="flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-sm hover:bg-accent"
          >
            <span className="shrink-0 text-xs text-muted-foreground tabular-nums">{timeLabel(e.start)}</span>
            {e.task && <TaskMark />}
            <span className="truncate">{e.title || "Untitled"}</span>
          </button>
        ))}
      </PopoverContent>
    </Popover>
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
