import { Link } from "@tanstack/react-router"
import { addDays, format, isSameMonth, parseISO } from "date-fns"
import { Plus, Repeat } from "lucide-react"
import { useEffect, useRef, useState, type RefObject } from "react"
import { TaskCheck } from "@/features/tasks/task-row"
import { isDone } from "@/features/tasks/api"
import { dayInWords, timeOf, ymd } from "@/lib/dates"
import { useToday } from "@/lib/today"
import { cn, plural } from "@/lib/utils"
import { isLong, layoutWeek, weeksOf, type CalEvent, type Placed } from "./events"
import { canMove, daysBetween, useMoving } from "./moving"

const ROW = 23
const TOP = 32

function useFits(grid: RefObject<HTMLDivElement | null>, weeks: number) {
  const [fits, setFits] = useState(3)
  useEffect(() => {
    const el = grid.current
    if (!el) return
    const measure = () => setFits(Math.max(2, Math.floor((el.clientHeight / weeks - TOP - 2) / ROW)))
    const observer = new ResizeObserver(measure)
    observer.observe(el)
    measure()
    return () => observer.disconnect()
  }, [grid, weeks])
  return fits
}

type Props = { day: string; events: CalEvent[]; onCreate: (day: Date) => void; onOpen: (id: string) => void }

type Held = { e: CalEvent; from: string }

export function MonthView({ day, events, onCreate, onOpen }: Props) {
  const anchor = parseISO(day)
  const weeks = weeksOf(anchor)
  const grid = useRef<HTMLDivElement>(null)
  const fits = useFits(grid, weeks.length)
  const today = useToday()
  const move = useMoving()
  const held = useRef<Held>(undefined)
  const [over, setOver] = useState<string>()

  const dayAt = (week: Date, e: React.DragEvent<HTMLElement>) => {
    const { left, width } = e.currentTarget.getBoundingClientRect()
    return ymd(addDays(week, Math.min(6, Math.max(0, Math.floor(((e.clientX - left) / width) * 7)))))
  }

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <div className="grid grid-cols-7 border-b pb-1.5 text-[13px] text-muted-foreground">
        {Array.from({ length: 7 }, (_, i) => (
          <div key={i} className="px-2">
            {format(addDays(weeks[0], i), "EEE")}
          </div>
        ))}
      </div>
      <div ref={grid} className="flex min-h-0 flex-1 flex-col">
        {weeks.map((week) => {
          const { placed, hidden } = layoutWeek(events, week, fits)
          return (
            <div
              key={ymd(week)}
              className="relative grid min-h-0 flex-1 grid-cols-7 border-b"
              onDragOver={(e) => {
                if (!held.current) return
                e.preventDefault()
                setOver(dayAt(week, e))
              }}
              onDragLeave={() => setOver(undefined)}
              onDrop={(e) => {
                const { current } = held
                setOver(undefined)
                if (!current) return
                e.preventDefault()
                move(current.e, daysBetween(current.from, dayAt(week, e)))
              }}
            >
              {Array.from({ length: 7 }, (_, i) => {
                const date = addDays(week, i)
                const key = ymd(date)
                const count = events.filter((e) => e.start < addDays(date, 1) && (e.end > date || e.start >= date)).length
                return (
                  <div
                    key={key}
                    className={cn("group/day relative min-w-0 border-l first:border-l-0 hover:bg-accent/40", over === key && "bg-accent!")}
                  >
                    <Link
                      to="/calendar"
                      search={{ view: "day", date: key }}
                      aria-label={`${dayInWords(key)}${count ? `, ${plural(count, "thing")}` : ""}`}
                      className="absolute inset-0"
                    >
                      <span
                        className={cn(
                          "absolute top-1 left-1 flex h-6 min-w-6 items-center justify-center rounded-full px-1 text-[13px] tabular-nums",
                          key < today && "text-muted-foreground",
                          !isSameMonth(date, anchor) && "text-muted-foreground",
                          key === today && "bg-today font-semibold text-primary-foreground",
                        )}
                      >
                        {!isSameMonth(date, anchor) && date.getDate() === 1 ? format(date, "d MMM") : format(date, "d")}
                      </span>
                    </Link>
                    <button
                      onClick={() => onCreate(date)}
                      aria-label={`New event on ${dayInWords(key)}`}
                      title="New event"
                      className="absolute top-1 right-1 flex size-6 items-center justify-center rounded-md text-muted-foreground opacity-0 group-hover/day:opacity-100 hover:bg-accent hover:text-foreground focus-visible:opacity-100"
                    >
                      <Plus className="size-4" />
                    </button>
                    {hidden[i] > 0 && (
                      <span
                        className="pointer-events-none absolute left-2 text-[13px] leading-5 text-muted-foreground"
                        style={{ top: TOP + (fits - 1) * ROW }}
                      >
                        {hidden[i]} more
                      </span>
                    )}
                  </div>
                )
              })}
              {placed.map((p) => (
                <Chip
                  key={`${p.e.key} ${p.col}`}
                  placed={p}
                  onOpen={onOpen}
                  over={ymd(addDays(week, p.col + p.span - 1)) < today}
                  onDragStart={(x) => {
                    held.current = { e: p.e, from: ymd(addDays(week, p.col + Math.floor(x * p.span))) }
                  }}
                  onDragEnd={() => {
                    held.current = undefined
                    setOver(undefined)
                  }}
                />
              ))}
            </div>
          )
        })}
      </div>
    </div>
  )
}

function Chip({
  placed: { e, col, span, slot, before, after },
  over,
  onOpen,
  onDragStart,
  onDragEnd,
}: {
  placed: Placed
  over: boolean
  onOpen: (id: string) => void
  onDragStart: (across: number) => void
  onDragEnd: () => void
}) {
  const bar = !e.task && (e.allDay || isLong(e))
  const done = !!e.task && isDone(e.task)
  const title = e.title || "Untitled"
  return (
    <div
      draggable={canMove(e)}
      onDragStart={(ev) => {
        const { left, width } = ev.currentTarget.getBoundingClientRect()
        ev.dataTransfer.effectAllowed = "move"
        ev.dataTransfer.setData("text/plain", title)
        onDragStart(Math.min(0.999, Math.max(0, (ev.clientX - left) / width)))
      }}
      onDragEnd={onDragEnd}
      className={cn(
        "absolute flex h-[21px] items-center gap-1.5 overflow-hidden px-1.5 text-[13px] leading-none",
        !bar ? "hover:bg-accent" : over ? "bg-event-soft/60" : "bg-event-soft",
        !before && "rounded-l-md",
        !after && "rounded-r-md",
      )}
      style={{
        top: TOP + slot * ROW,
        left: `calc(${(col * 100) / 7}% + ${before ? 0 : 3}px)`,
        width: `calc(${(span * 100) / 7}% - ${before === after ? (before ? 0 : 6) : 3}px)`,
      }}
    >
      {e.task && <TaskCheck task={e.task} small />}
      <button
        onClick={() => onOpen(e.id)}
        title={`${e.allDay ? "" : `${timeOf(e.start)} `}${title}`}
        className="@container flex h-full min-w-0 flex-1 items-center gap-1.5 text-left"
      >
        {!e.task && !bar && <span className="size-1.5 shrink-0 rounded-full bg-event" />}
        {!e.allDay && !before && (
          <span className="hidden shrink-0 text-muted-foreground tabular-nums @min-[6rem]:block">{timeOf(e.start)}</span>
        )}
        <span className={cn("truncate leading-5", (over || done) && "text-muted-foreground", done && "line-through")}>{title}</span>
        {e.recurring && <Repeat aria-label="Repeats" className="hidden size-3 shrink-0 text-muted-foreground @min-[6.5rem]:block" />}
      </button>
    </div>
  )
}
