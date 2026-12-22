import { Repeat } from "lucide-react"
import { addDays, format, isSameDay, isSameMonth } from "date-fns"
import { useEffect, useRef, useState, type RefObject } from "react"
import { useToday } from "@/lib/today"
import { cn } from "@/lib/utils"
import { TaskMark } from "./task-mark"
import { dayKey, onDay, sortEvents, timeLabel, type CalEvent } from "./events"

type Props = {
  gridStart: Date
  anchor: Date
  events: CalEvent[]
  onCreate: (day: Date) => void
  onOpen: (id: string) => void
  onShowDay: (day: Date) => void
}

const ROW = 20
const DAY_NUMBER = 34

function useFits(grid: RefObject<HTMLDivElement | null>) {
  const [fits, setFits] = useState(3)
  useEffect(() => {
    const el = grid.current
    if (!el) return
    const measure = () => setFits(Math.max(1, Math.floor((el.clientHeight / 6 - DAY_NUMBER) / ROW)))
    const observer = new ResizeObserver(measure)
    observer.observe(el)
    measure()
    return () => observer.disconnect()
  }, [grid])
  return fits
}

export function MonthView({ gridStart, anchor, events, onCreate, onOpen, onShowDay }: Props) {
  const days = Array.from({ length: 42 }, (_, i) => addDays(gridStart, i))
  const grid = useRef<HTMLDivElement>(null)
  const fits = useFits(grid)
  const today = useToday()
  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <div className="grid grid-cols-7 border-b text-[11px] font-medium tracking-wide text-muted-foreground uppercase">
        {days.slice(0, 7).map((d) => (
          <div key={d.toISOString()} className="px-2 py-1.5">
            {format(d, "EEE")}
          </div>
        ))}
      </div>
      <div ref={grid} className="grid min-h-0 flex-1 grid-cols-7 grid-rows-6">
        {days.map((day) => {
          const dayEvents = events.filter((e) => onDay(e, day)).sort(sortEvents)
          const hidden = dayEvents.length - fits
          return (
            <div
              key={dayKey(day)}
              onClick={() => onCreate(day)}
              className={cn(
                "group @container flex min-h-0 cursor-pointer flex-col gap-0.5 overflow-hidden border-r border-b p-1 last:border-r-0 [&:nth-child(7n)]:border-r-0",
                !isSameMonth(day, anchor) && "bg-muted/40",
              )}
            >
              <div className="flex justify-end">
                <button
                  onClick={(e) => {
                    e.stopPropagation()
                    onShowDay(day)
                  }}
                  className={cn(
                    "flex size-6 items-center justify-center rounded-full text-xs tabular-nums hover:bg-accent",
                    !isSameMonth(day, anchor) && "text-muted-foreground",
                    dayKey(day) === today && "bg-today font-semibold text-white hover:bg-today",
                  )}
                >
                  {format(day, "d")}
                </button>
              </div>
              {dayEvents.slice(0, hidden > 0 ? fits - 1 : fits).map((e) => (
                <button
                  key={e.key}
                  title={`${e.allDay ? "" : `${timeLabel(e.start)} `}${e.title || "Untitled"}`}
                  onClick={(ev) => {
                    ev.stopPropagation()
                    onOpen(e.id)
                  }}
                  className={cn(
                    "flex h-[18px] w-full shrink-0 items-center gap-1 truncate rounded-[3px] px-1.5 text-left text-xs @max-[8rem]:px-1",
                    e.allDay ? "bg-event-soft text-foreground" : "hover:bg-accent",
                  )}
                >
                  {e.task ? <TaskMark /> : !e.allDay && <span className="size-1.5 shrink-0 rounded-full bg-event" />}
                  {!e.allDay && isSameDay(e.start, day) && (
                    <span className="shrink-0 text-muted-foreground tabular-nums @max-[9rem]:hidden">{timeLabel(e.start)}</span>
                  )}
                  <span className="truncate">{e.title || "Untitled"}</span>
                  {e.recurring && <Repeat className="size-3 shrink-0 opacity-50" />}
                </button>
              ))}
              {hidden > 0 && (
                <button
                  onClick={(ev) => {
                    ev.stopPropagation()
                    onShowDay(day)
                  }}
                  className="px-1.5 text-left text-xs text-muted-foreground hover:text-foreground"
                >
                  {hidden + 1} more
                </button>
              )}
            </div>
          )
        })}
      </div>
    </div>
  )
}
