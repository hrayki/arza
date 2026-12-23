import { Link } from "@tanstack/react-router"
import { addDays, format } from "date-fns"
import { Repeat } from "lucide-react"
import { useEffect, useRef, useState, type RefObject } from "react"
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover"
import { isDone } from "@/features/tasks/api"
import { TaskCheck } from "@/features/tasks/task-row"
import { dayInWords, timeOf, ymd } from "@/lib/dates"
import { useMinute, useToday } from "@/lib/today"
import { cn } from "@/lib/utils"
import { fillsDays, layoutDay, layoutWeek, minuteOf, onClock, onDay, type CalEvent } from "./events"
import { canMove, daysBetween, useMoving } from "./moving"

const HOUR = 52
const SNAP = 15
const ALL_DAY_ROW = 25
const MOST_ALL_DAY = 6
const MORE_WIDTH = 30
const LANE_WIDTH = 46

type Props = { week: Date; events: CalEvent[]; onCreate: (day: Date, start?: Date) => void; onOpen: (id: string) => void }

type Held = { e: CalEvent; from: string; grabbed: number }

const DAY = 24 * 60

function movedTo(e: CalEvent, start: Date): CalEvent {
  const lasts = Math.max(30 * 60_000, e.end.getTime() - e.start.getTime())
  return { ...e, start, end: new Date(start.getTime() + lasts) }
}

export function WeekView({ week, events, onCreate, onOpen }: Props) {
  const scroller = useRef<HTMLDivElement>(null)
  const today = useToday()
  const now = new Date(useMinute())
  const lanes = useLanes(scroller)
  const move = useMoving()
  const held = useRef<Held>(undefined)
  const [drop, setDrop] = useState<Date>()
  const [overDay, setOverDay] = useState<string>()
  const days = Array.from({ length: 7 }, (_, i) => addDays(week, i))
  const columns = { gridTemplateColumns: `3.5rem repeat(7, minmax(0, 1fr))` }

  const whole = events.filter(fillsDays)
  const timed = events.filter((e) => !fillsDays(e))
  const { placed, hidden } = layoutWeek(whole, week, MOST_ALL_DAY)
  const rows = Math.min(MOST_ALL_DAY, Math.max(1, ...placed.map((p) => p.slot + 1), hidden.some(Boolean) ? MOST_ALL_DAY : 0))

  const first = useRef(timed.length ? Math.min(...timed.map((e) => minuteOf(e.start))) : 8 * 60)
  useEffect(() => {
    scroller.current?.scrollTo({ top: Math.max(0, (Math.min(first.current, 9 * 60) / 60 - 0.75) * HOUR) })
  }, [])

  const letGo = () => {
    held.current = undefined
    setDrop(undefined)
    setOverDay(undefined)
  }
  const dropAt = ({ e, from, grabbed }: Held, day: Date, ev: React.DragEvent<HTMLElement>) => {
    if (e.task) return onClock(day, minuteOf(e.start))
    const y = ev.clientY - ev.currentTarget.getBoundingClientRect().top
    const top = Math.round(((y / HOUR) * 60 - grabbed) / SNAP) * SNAP
    const begunBefore = daysBetween(ymd(e.start), from) * DAY
    if (begunBefore > 0) return onClock(day, top - (begunBefore - minuteOf(e.start)))
    return onClock(day, Math.min(DAY - SNAP, Math.max(0, top)))
  }

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <div className="grid [scrollbar-gutter:stable] overflow-y-hidden border-b pb-1" style={columns}>
        <div />
        {days.map((d) => {
          const key = ymd(d)
          return (
            <Link
              key={key}
              to="/calendar"
              search={{ view: "day", date: key }}
              aria-label={dayInWords(key)}
              className="flex h-9 items-center gap-1.5 rounded-md px-2 text-[13px] hover:bg-accent/60"
            >
              <span className="text-muted-foreground">{format(d, "EEE")}</span>
              <span
                className={cn(
                  "flex h-6 min-w-6 items-center justify-center rounded-full px-1 tabular-nums",
                  key < today && "text-muted-foreground",
                  key === today && "bg-today font-semibold text-primary-foreground",
                )}
              >
                {format(d, "d")}
              </span>
            </Link>
          )
        })}
        <div className="py-1 pr-2 text-right text-xs text-muted-foreground">All day</div>
        <div
          className="relative col-span-7 grid grid-cols-7"
          style={{ height: rows * ALL_DAY_ROW + 4 }}
          onDragOver={(ev) => {
            if (!held.current?.e.allDay) return
            ev.preventDefault()
            const { left, width } = ev.currentTarget.getBoundingClientRect()
            setOverDay(ymd(addDays(week, Math.min(6, Math.floor(((ev.clientX - left) / width) * 7)))))
          }}
          onDragLeave={() => setOverDay(undefined)}
          onDrop={(ev) => {
            const { current } = held
            if (!current || !overDay) return
            ev.preventDefault()
            move(current.e, daysBetween(current.from, overDay))
            letGo()
          }}
        >
          {days.map((d, i) => (
            <button
              key={i}
              onClick={() => onCreate(d)}
              aria-label={`New event on ${dayInWords(d)}`}
              className={cn("relative border-l hover:bg-accent/40", overDay === ymd(d) && "bg-accent!")}
            >
              {hidden[i] > 0 && (
                <span
                  className="absolute left-2 text-[13px] leading-5 text-muted-foreground"
                  style={{ top: (MOST_ALL_DAY - 1) * ALL_DAY_ROW }}
                >
                  {hidden[i]} more
                </span>
              )}
            </button>
          ))}
          {placed.map(({ e, col, span, slot, before, after }) => {
            const done = !!e.task && isDone(e.task)
            return (
              <div
                key={e.key}
                draggable={canMove(e) && e.allDay}
                onDragStart={(ev) => {
                  const { left, width } = ev.currentTarget.getBoundingClientRect()
                  ev.dataTransfer.setData("text/plain", e.title)
                  held.current = { e, from: ymd(addDays(week, col + Math.floor(((ev.clientX - left) / width) * span))), grabbed: 0 }
                }}
                onDragEnd={letGo}
                className={cn(
                  "absolute flex h-[22px] items-center gap-1.5 overflow-hidden px-1.5 text-[13px]",
                  e.task ? "hover:bg-accent" : "bg-event-soft",
                  !before && "rounded-l-md",
                  !after && "rounded-r-md",
                )}
                style={{
                  top: slot * ALL_DAY_ROW + 1,
                  left: `calc(${(col * 100) / 7}% + ${before ? 0 : 3}px)`,
                  width: `calc(${(span * 100) / 7}% - ${before && after ? 0 : 5}px)`,
                }}
              >
                {e.task && <TaskCheck task={e.task} small />}
                <button
                  onClick={() => onOpen(e.id)}
                  title={e.title || "Untitled"}
                  className={cn("min-w-0 flex-1 truncate text-left leading-5", done && "text-muted-foreground line-through")}
                >
                  {e.title || "Untitled"}
                </button>
              </div>
            )
          })}
        </div>
      </div>

      <div ref={scroller} className="min-h-0 flex-1 [scrollbar-gutter:stable] overflow-y-auto">
        <div className="relative grid" style={{ ...columns, height: HOUR * 24 }}>
          <div className="relative">
            {Array.from({ length: 23 }, (_, h) => (
              <div
                key={h}
                className="absolute right-2 -translate-y-1/2 text-xs text-muted-foreground tabular-nums"
                style={{ top: (h + 1) * HOUR }}
              >
                {String(h + 1).padStart(2, "0")}:00
              </div>
            ))}
          </div>
          {days.map((d) => {
            const key = ymd(d)
            return (
              <div
                key={key}
                className={cn("relative border-l", key === today && "bg-today/4")}
                onClick={(ev) => {
                  if (ev.target !== ev.currentTarget) return
                  const y = ev.clientY - ev.currentTarget.getBoundingClientRect().top
                  onCreate(d, onClock(d, Math.min(47, Math.floor((y / HOUR) * 2)) * 30))
                }}
                onDragOver={(ev) => {
                  if (!held.current || held.current.e.allDay) return
                  ev.preventDefault()
                  const to = dropAt(held.current, d, ev)
                  setDrop((was) => (was?.getTime() === to.getTime() ? was : to))
                }}
                onDrop={(ev) => {
                  const { current } = held
                  if (!current || current.e.allDay) return
                  ev.preventDefault()
                  const to = dropAt(current, d, ev)
                  move(current.e, daysBetween(ymd(current.e.start), ymd(to)), minuteOf(to) - minuteOf(current.e.start))
                  letGo()
                }}
              >
                {Array.from({ length: 24 }, (_, h) => (
                  <div key={h} className="pointer-events-none absolute inset-x-0 border-t border-border/60" style={{ top: h * HOUR }} />
                ))}
                {drop && held.current && <Landing e={movedTo(held.current.e, drop)} day={d} />}
                <DayEvents
                  events={timed.filter((e) => onDay(e, d))}
                  day={d}
                  lanes={lanes}
                  onOpen={onOpen}
                  onHold={(e, grabbed) => (held.current = { e, from: key, grabbed })}
                  onLetGo={letGo}
                />
                {key === today && (
                  <div
                    className="pointer-events-none absolute inset-x-0 z-10 border-t-2 border-today"
                    style={{ top: ((now.getHours() * 60 + now.getMinutes()) / 60) * HOUR }}
                  >
                    <div className="-mt-[5px] -ml-[5px] size-2 rounded-full bg-today" />
                  </div>
                )}
              </div>
            )
          })}
        </div>
      </div>
    </div>
  )
}

function Landing({ e, day }: { e: CalEvent; day: Date }) {
  if (!onDay(e, day)) return null
  const [{ topMin, durationMin }] = layoutDay([e], day)
  return (
    <div
      className="pointer-events-none absolute inset-x-1 z-20 rounded-md border-2 border-dashed border-event px-1.5 text-[13px] font-medium text-event tabular-nums"
      style={{ top: (topMin / 60) * HOUR, height: (durationMin / 60) * HOUR }}
    >
      {timeOf(e.start)}
    </div>
  )
}

function useLanes(scroller: RefObject<HTMLDivElement | null>) {
  const [lanes, setLanes] = useState({ alone: 2, beside: 1 })
  useEffect(() => {
    const el = scroller.current
    if (!el) return
    const measure = () => {
      const width = (el.clientWidth - 56) / 7
      const fit = (room: number) => Math.max(1, Math.floor(room / LANE_WIDTH))
      setLanes({ alone: fit(width), beside: fit(width - MORE_WIDTH) })
    }
    const observer = new ResizeObserver(measure)
    observer.observe(el)
    measure()
    return () => observer.disconnect()
  }, [scroller])
  return lanes
}

type DayEventsProps = {
  events: CalEvent[]
  day: Date
  lanes: ReturnType<typeof useLanes>
  onOpen: (id: string) => void
  onHold: (e: CalEvent, grabbed: number) => void
  onLetGo: () => void
}

function DayEvents({ events, day, lanes, onOpen, onHold, onLetGo }: DayEventsProps) {
  const laid = layoutDay(events, day)
  const crowded = new Set(laid.filter((l) => l.cols > lanes.alone).map((l) => l.cluster))
  const hidden = new Map<number, typeof laid>()
  for (const l of laid) if (crowded.has(l.cluster) && l.col >= lanes.beside) hidden.set(l.cluster, [...(hidden.get(l.cluster) ?? []), l])
  return (
    <>
      {laid
        .filter((l) => !crowded.has(l.cluster) || l.col < lanes.beside)
        .map(({ e, topMin, durationMin, col, cols, cluster }) => {
          const across = crowded.has(cluster) ? lanes.beside : cols
          const room = crowded.has(cluster) ? `(100% - ${MORE_WIDTH}px)` : "100%"
          const done = !!e.task && isDone(e.task)
          const height = Math.max((durationMin / 60) * HOUR - 2, 20)
          return (
            <div
              key={e.key}
              draggable={canMove(e)}
              onDragStart={(ev) => {
                ev.dataTransfer.effectAllowed = "move"
                ev.dataTransfer.setData("text/plain", e.title)
                onHold(e, ((ev.clientY - ev.currentTarget.getBoundingClientRect().top) / HOUR) * 60)
              }}
              onDragEnd={onLetGo}
              className={cn(
                "@container absolute flex gap-1.5 overflow-hidden rounded-md px-1.5 text-[13px]",
                e.task ? "items-center border bg-background hover:bg-accent" : "bg-event-soft hover:brightness-95",
              )}
              style={{
                top: (topMin / 60) * HOUR + 1,
                height,
                left: `calc(${room} * ${col / across} + 2px)`,
                width: `calc(${room} / ${across} - 4px)`,
              }}
            >
              {e.task && <TaskCheck task={e.task} small />}
              <button
                onClick={() => onOpen(e.id)}
                title={`${timeOf(e.start)} ${e.title || "Untitled"}`}
                className="flex min-w-0 flex-1 flex-col self-stretch py-0.5 text-left leading-4"
              >
                <span className="flex items-center gap-1">
                  <span
                    className={cn(height > 44 ? "line-clamp-2" : "truncate", "font-medium", done && "text-muted-foreground line-through")}
                  >
                    {e.title || "Untitled"}
                  </span>
                  {e.recurring && (
                    <Repeat aria-label="Repeats" className="hidden size-3 shrink-0 text-muted-foreground @min-[5.5rem]:block" />
                  )}
                </span>
                {height > 34 && !e.task && (
                  <span className="truncate text-xs text-muted-foreground tabular-nums">
                    {timeOf(e.start)} – {timeOf(e.end)}
                    {e.location ? ` · ${e.location}` : ""}
                  </span>
                )}
              </button>
            </div>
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
          aria-label={`${events.length} more`}
          className="absolute right-0.5 flex h-6 items-center justify-center rounded-md bg-muted text-xs font-medium text-muted-foreground tabular-nums hover:bg-accent hover:text-foreground"
          style={{ top, width: MORE_WIDTH - 4 }}
        >
          +{events.length}
        </button>
      </PopoverTrigger>
      <PopoverContent align="start" className="w-64 p-1">
        {events.map((e) => (
          <button
            key={e.key}
            onClick={() => {
              setOpen(false)
              onOpen(e.id)
            }}
            className="flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-sm hover:bg-accent"
          >
            <span className="shrink-0 text-[13px] text-muted-foreground tabular-nums">{timeOf(e.start)}</span>
            <span className="truncate">{e.title || "Untitled"}</span>
          </button>
        ))}
      </PopoverContent>
    </Popover>
  )
}
