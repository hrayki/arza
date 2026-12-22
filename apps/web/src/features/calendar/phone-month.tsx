import { addDays, format, isSameDay, isSameMonth } from "date-fns"
import { MapPin, Plus, Repeat } from "lucide-react"
import { useRef } from "react"
import { useToday } from "@/lib/today"
import { cn } from "@/lib/utils"
import { TaskMark } from "./task-mark"
import { dayKey, onDay, sortEvents, timeLabel, type CalEvent } from "./events"

type Props = {
  gridStart: Date
  anchor: Date
  events: CalEvent[]
  onPick: (day: Date) => void
  onStep: (dir: 1 | -1) => void
  onCreate: (day: Date) => void
  onOpen: (id: string) => void
}

export function PhoneMonth({ gridStart, anchor, events, onPick, onStep, onCreate, onOpen }: Props) {
  const days = Array.from({ length: 42 }, (_, i) => addDays(gridStart, i))
  const picked = events.filter((e) => onDay(e, anchor)).sort(sortEvents)
  const touch = useRef<{ x: number; y: number } | null>(null)
  const today = useToday()

  return (
    <div className="min-h-0 flex-1 overflow-y-auto">
      <div
        className="border-b px-1 pb-1"
        data-own-swipe
        onTouchStart={(e) => (touch.current = { x: e.touches[0].clientX, y: e.touches[0].clientY })}
        onTouchEnd={(e) => {
          const t = touch.current
          touch.current = null
          if (!t) return
          const dx = e.changedTouches[0].clientX - t.x
          const dy = e.changedTouches[0].clientY - t.y
          if (Math.abs(dx) > 50 && Math.abs(dx) > Math.abs(dy) * 1.5) onStep(dx < 0 ? 1 : -1)
        }}
      >
        <div className="grid grid-cols-7 text-center text-[11px] font-medium text-muted-foreground">
          {days.slice(0, 7).map((d) => (
            <div key={d.toISOString()} className="py-1.5">
              {format(d, "EEEEE")}
            </div>
          ))}
        </div>
        <div className="grid grid-cols-7">
          {days.map((day) => {
            const n = events.filter((e) => onDay(e, day)).length
            const sel = isSameDay(day, anchor)
            const now = dayKey(day) === today
            return (
              <button key={dayKey(day)} onClick={() => onPick(day)} className="flex h-12 flex-col items-center gap-1 pt-1">
                <span
                  className={cn(
                    "flex size-8 items-center justify-center rounded-full text-[15px] tabular-nums",
                    !isSameMonth(day, anchor) && "text-muted-foreground/60",
                    now && !sel && "font-semibold text-today",
                    sel && (now ? "bg-today font-semibold text-white" : "bg-foreground font-semibold text-background"),
                  )}
                >
                  {format(day, "d")}
                </span>
                <span className="flex h-1 gap-0.5">
                  {Array.from({ length: Math.min(n, 3) }, (_, i) => (
                    <span key={i} className="size-1 rounded-full bg-event" />
                  ))}
                </span>
              </button>
            )
          })}
        </div>
      </div>

      <div className="px-4 pt-4 pb-6">
        <div className="mb-2 flex items-center">
          <h2 className="text-sm font-semibold">{dayKey(anchor) === today ? "Today" : format(anchor, "EEEE, MMMM d")}</h2>
          <button
            onClick={() => onCreate(anchor)}
            className="ml-auto flex items-center gap-1 rounded-md px-2 py-1.5 text-sm text-muted-foreground active:bg-accent"
          >
            <Plus className="size-4" />
            Add
          </button>
        </div>
        {picked.length === 0 ? (
          <p className="py-6 text-center text-sm text-muted-foreground">Nothing planned.</p>
        ) : (
          <div className="flex flex-col">
            {picked.map((e) => (
              <button
                key={e.key}
                onClick={() => onOpen(e.id)}
                className="flex items-center gap-3 rounded-md px-1 py-2.5 text-left active:bg-accent"
              >
                <span className={cn("h-9 w-1 shrink-0 rounded-full", e.allDay ? "bg-event/40" : "bg-event")} />
                <span className="w-12 shrink-0 text-xs text-muted-foreground tabular-nums">
                  {e.allDay ? "All day" : isSameDay(e.start, anchor) ? timeLabel(e.start) : "…"}
                </span>
                <span className="min-w-0 flex-1">
                  <span className="flex items-center gap-1.5">
                    {e.task && <TaskMark />}
                    <span className="truncate text-[15px] font-medium">{e.title || "Untitled"}</span>
                    {e.recurring && <Repeat className="size-3 shrink-0 opacity-50" />}
                  </span>
                  {((!e.allDay && !e.task) || e.location) && (
                    <span className="flex items-center gap-2 text-xs text-muted-foreground">
                      {!e.allDay && !e.task && <span className="tabular-nums">until {timeLabel(e.end)}</span>}
                      {e.location && (
                        <span className="flex min-w-0 items-center gap-1 truncate">
                          <MapPin className="size-3 shrink-0" />
                          {e.location}
                        </span>
                      )}
                    </span>
                  )}
                </span>
              </button>
            ))}
          </div>
        )}
      </div>
    </div>
  )
}
