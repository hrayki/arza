import { Link } from "@tanstack/react-router"
import { addDays, format } from "date-fns"
import { ChevronRight } from "lucide-react"
import type { ScheduleItem } from "@/api/schema"
import { linesOf } from "@/features/home/day"
import { ymd } from "@/lib/dates"
import { useMinute, useToday } from "@/lib/today"
import { cn } from "@/lib/utils"
import { deviceZone } from "@/lib/zone"
import { DayRow } from "./rows"

export function WeekList({ week, schedule }: { week: Date; schedule: ScheduleItem[] }) {
  const now = useMinute()
  const today = useToday()
  return (
    <div className="min-h-0 flex-1 overflow-y-auto px-4 pb-8">
      {Array.from({ length: 7 }, (_, i) => {
        const date = addDays(week, i)
        const day = ymd(date)
        const lines = linesOf(schedule, deviceZone(), day, now)
        return (
          <section key={day} className="border-t py-1 first:border-t-0">
            <Link
              to="/calendar"
              search={{ view: "day", date: day }}
              className={cn(
                "flex h-11 items-center gap-1.5 text-[15px] font-medium",
                lines.length === 0 && "font-normal text-muted-foreground",
              )}
            >
              <span className={cn(day === today && "text-rubric")}>{day === today ? "Today" : format(date, "EEEE")}</span>
              <span className="font-normal text-muted-foreground">{format(date, "d MMM")}</span>
              <ChevronRight className="ml-auto size-4 text-muted-foreground" />
            </Link>
            {lines.length > 0 && (
              <ul className="pb-2">
                {lines.map((line) => (
                  <DayRow key={line.key} line={line} />
                ))}
              </ul>
            )}
          </section>
        )
      })}
    </div>
  )
}
