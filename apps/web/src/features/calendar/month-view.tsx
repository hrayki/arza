import { Repeat } from "lucide-react"
import { addDays, format, isSameDay, isSameMonth, isToday } from "date-fns"
import { cn } from "@/lib/utils"
import { dayKey, onDay, sortEvents, timeLabel, type CalEvent } from "./events"
import type { Lived } from "./lived"

type Props = {
  gridStart: Date
  anchor: Date
  events: CalEvent[]
  onCreate: (day: Date) => void
  onOpen: (id: string) => void
  onShowDay: (day: Date) => void
  lived?: Map<string, Lived>
  onOpenDay?: (day: Date) => void
}

const MAX_VISIBLE = 3

export function MonthView({ gridStart, anchor, events, onCreate, onOpen, onShowDay, lived, onOpenDay }: Props) {
  const days = Array.from({ length: 42 }, (_, i) => addDays(gridStart, i))
  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <div className="grid grid-cols-7 border-b text-[11px] font-medium tracking-wide text-muted-foreground uppercase">
        {days.slice(0, 7).map((d) => (
          <div key={d.toISOString()} className="px-2 py-1.5">
            {format(d, "EEE")}
          </div>
        ))}
      </div>
      <div className="grid min-h-0 flex-1 grid-cols-7 grid-rows-6">
        {days.map((day) => {
          const dayEvents = events.filter((e) => onDay(e, day)).sort(sortEvents)
          const hidden = dayEvents.length - MAX_VISIBLE
          const was = lived?.get(dayKey(day))
          return (
            <div
              key={dayKey(day)}
              onClick={() => onCreate(day)}
              className={cn(
                "group flex min-h-0 cursor-pointer flex-col gap-0.5 overflow-hidden border-r border-b p-1 last:border-r-0 [&:nth-child(7n)]:border-r-0",
                !isSameMonth(day, anchor) && "bg-muted/40",
              )}
            >
              <div className="flex items-center justify-between">
                {was && (was.ate || was.spent || was.trained) ? (
                  <button
                    onClick={(e) => {
                      e.stopPropagation()
                      onOpenDay?.(day)
                    }}
                    title={`What was written down on ${format(day, "d MMMM")}: ${[was.ate && "food", was.spent && "spending", was.trained && "training"].filter(Boolean).join(", ")}`}
                    aria-label={`Open ${format(day, "d MMMM")}`}
                    className="flex h-6 items-center gap-1 rounded-full px-1.5 hover:bg-accent"
                  >
                    {was.ate && <span className="size-1.5 rounded-full bg-ochre" />}
                    {was.spent && <span className="size-1.5 rounded-full bg-earth" />}
                    {was.trained && <span className="size-1.5 rounded-full bg-madder" />}
                  </button>
                ) : (
                  <span />
                )}
                <button
                  onClick={(e) => {
                    e.stopPropagation()
                    onShowDay(day)
                  }}
                  className={cn(
                    "flex size-6 items-center justify-center rounded-full text-xs tabular-nums hover:bg-accent",
                    !isSameMonth(day, anchor) && "text-muted-foreground",
                    isToday(day) && "bg-today font-semibold text-white hover:bg-today",
                  )}
                >
                  {format(day, "d")}
                </button>
              </div>
              {dayEvents.slice(0, hidden > 0 ? MAX_VISIBLE - 1 : MAX_VISIBLE).map((e) => (
                <button
                  key={e.key}
                  onClick={(ev) => {
                    ev.stopPropagation()
                    onOpen(e.id)
                  }}
                  className={cn(
                    "flex w-full items-center gap-1 truncate rounded-[3px] px-1.5 py-0.5 text-left text-xs",
                    e.allDay ? "bg-event-soft text-foreground" : "hover:bg-accent",
                  )}
                >
                  {!e.allDay && <span className="size-1.5 shrink-0 rounded-full bg-event" />}
                  {!e.allDay && isSameDay(e.start, day) && (
                    <span className="shrink-0 text-muted-foreground tabular-nums">{timeLabel(e.start)}</span>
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
