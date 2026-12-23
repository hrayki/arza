import { addDays, format, isSameMonth, parseISO } from "date-fns"
import type { ScheduleItem } from "@/api/schema"
import { SectionTitle } from "@/components/page"
import { isDone } from "@/features/tasks/api"
import { QuickAdd } from "@/features/tasks/quick-add-field"
import { linesOf } from "@/features/home/day"
import { dayInWords, ymd } from "@/lib/dates"
import { useMinute, useToday } from "@/lib/today"
import { cn } from "@/lib/utils"
import { deviceZone } from "@/lib/zone"
import { onDay, weeksOf, type CalEvent } from "./events"
import { DayRow } from "./rows"

const mostDots = 3

export function PhoneMonth({
  day,
  events,
  schedule,
  onPick,
}: {
  day: string
  events: CalEvent[]
  schedule: ScheduleItem[]
  onPick: (day: string) => void
}) {
  const anchor = parseISO(day)
  const weeks = weeksOf(anchor)
  const today = useToday()
  const lines = linesOf(schedule, deviceZone(), day, useMinute())
  return (
    <div className="min-h-0 flex-1 overflow-y-auto">
      <div className="px-2">
        <div className="grid grid-cols-7 text-center text-xs text-muted-foreground">
          {Array.from({ length: 7 }, (_, i) => (
            <div key={i} className="pb-1">
              {format(addDays(weeks[0], i), "EEEEEE")}
            </div>
          ))}
        </div>
        <div className="grid grid-cols-7">
          {weeks
            .flatMap((week) => Array.from({ length: 7 }, (_, i) => addDays(week, i)))
            .map((date) => {
              const key = ymd(date)
              const on = events.filter((e) => onDay(e, date) && !(e.task && isDone(e.task)))
              const picked = key === day
              const now = key === today
              return (
                <button
                  key={key}
                  onClick={() => onPick(key)}
                  aria-label={`${dayInWords(key)}${on.length ? `, ${on.length} planned` : ""}`}
                  aria-pressed={picked}
                  className="flex h-12 flex-col items-center gap-1 pt-1"
                >
                  <span
                    className={cn(
                      "flex size-8 items-center justify-center rounded-full text-[15px] tabular-nums",
                      !isSameMonth(date, anchor) && "text-muted-foreground",
                      now && !picked && "font-semibold text-rubric",
                      picked && (now ? "bg-today font-semibold text-primary-foreground" : "bg-foreground font-semibold text-background"),
                    )}
                  >
                    {format(date, "d")}
                  </span>
                  <span className="flex h-1 gap-0.5">
                    {on.slice(0, mostDots).map((e) => (
                      <span key={e.key} className={cn("size-1 rounded-full", e.task ? "bg-faint" : "bg-event")} />
                    ))}
                  </span>
                </button>
              )
            })}
        </div>
      </div>
      <section className="border-t px-4 pt-3 pb-8">
        <SectionTitle to="/calendar" search={{ view: "day", date: day }} className="mb-1">
          {dayInWords(day)}
        </SectionTitle>
        {lines.length > 0 && (
          <ul>
            {lines.map((line) => (
              <DayRow key={line.key} line={line} />
            ))}
          </ul>
        )}
        <QuickAdd key={day} day={day} placeholder="Add a task to this day" className="mt-2" />
      </section>
    </div>
  )
}
