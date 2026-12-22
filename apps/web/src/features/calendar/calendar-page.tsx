import { useNavigate, useSearch } from "@tanstack/react-router"
import { addDays, addMonths, endOfWeek, format, parseISO, startOfWeek } from "date-fns"
import { CalendarDays, CircleCheck } from "lucide-react"
import { useEffect, useMemo, useRef, useState } from "react"
import { useCalendar } from "@/api/hooks"
import { find } from "@/components/finding"
import { Page, PageHeader, PageTools, Stepper } from "@/components/page"
import { Button } from "@/components/ui/button"
import { useActedSchedule } from "@/features/home/acting"
import { TaskDialog } from "@/features/tasks/task-dialog"
import { TasksView } from "@/features/tasks/tasks-view"
import { dayInWords, daysInWords, shortDay, ymd } from "@/lib/dates"
import { oneOf, stored } from "@/lib/stored"
import { useToday } from "@/lib/today"
import { useKey } from "@/lib/use-key"
import { useIsMobile } from "@/lib/use-mobile"
import { DayView } from "./day-view"
import { EventDialog, targetOf, type EventTarget } from "./event-dialog"
import { eventsIn, tasksIn, WEEK_STARTS_ON, weeksOf } from "./events"
import { MonthView } from "./month-view"
import { PhoneMonth } from "./phone-month"
import { useUnfinishedOffers } from "./unfinished"
import { WeekList } from "./week-list"
import { WeekView } from "./week-view"
import { ZoneNotice } from "./zone-notice"

const views = ["month", "week", "day", "tasks"] as const
type View = (typeof views)[number]

const tabs: [View, string][] = [
  ["month", "Month"],
  ["week", "Week"],
  ["day", "Day"],
  ["tasks", "Tasks"],
]

const lastView = stored("arza.calendar.view", oneOf(["month", "week", "day"] as const, "month"))

const letters: Partial<Record<string, View>> = { m: "month", w: "week", d: "day", k: "tasks" }

const week = (day: Date) => startOfWeek(day, { weekStartsOn: WEEK_STARTS_ON })

function stepped(view: View, day: string, dir: 1 | -1): string {
  const at = parseISO(day)
  return ymd(view === "month" ? addMonths(at, dir) : addDays(at, view === "week" ? 7 * dir : dir))
}

function titleOf(view: View, day: string, phone: boolean) {
  const at = parseISO(day)
  if (view === "day") return phone ? `${format(at, "EEE")} ${shortDay(at)}` : dayInWords(day)
  if (view === "week")
    return phone
      ? `${format(week(at), "d MMM")} – ${format(addDays(week(at), 6), "d MMM")}`
      : daysInWords(week(at), endOfWeek(at, { weekStartsOn: WEEK_STARTS_ON }))
  return format(at, phone ? "MMM yyyy" : "MMMM yyyy")
}

export function CalendarPage() {
  const search = useSearch({ from: "/app/calendar" })
  const navigate = useNavigate({ from: "/calendar" })
  const phone = useIsMobile()
  const view = search.view ?? lastView.get()
  const today = useToday()
  const day = search.date ?? today
  const [target, setTarget] = useState<EventTarget | null>(null)

  const go = (next: { view?: View; date?: string }) => {
    if (next.view && next.view !== "tasks") lastView.set(next.view)
    void navigate({ search: { view: next.view ?? view, date: next.date ?? search.date } })
  }
  const step = (dir: 1 | -1) => void navigate({ search: { view, date: stepped(view, day, dir) }, replace: true })
  const toToday = () => void navigate({ search: { view } })

  useKey((e) => {
    const to = letters[e.key.toLowerCase()]
    if (to) return go({ view: to })
    if (view === "tasks") return
    if (e.key === "ArrowLeft") step(-1)
    if (e.key === "ArrowRight") step(1)
    if (e.key === "t") toToday()
  })

  useEffect(() => {
    if (search.event) setTarget({ kind: "edit", id: search.event })
  }, [search.event])
  useUnfinishedOffers(target !== null || search.event !== undefined, (key, unfinished) => setTarget(targetOf(key, unfinished)))

  const closeEvent = () => {
    setTarget(null)
    if (search.event) void navigate({ search: (s) => ({ ...s, event: undefined }), replace: true })
  }
  const create = (at: Date, start?: Date) => setTarget({ kind: "new", day: at, start })

  const header = (
    <>
      <PageHeader
        className="mb-4 max-md:mb-1"
        title="Calendar"
        tabs={{ value: view, options: tabs, onChange: (v: View) => go({ view: v }) }}
        acts={[
          { key: "event", label: "Event", icon: CalendarDays, color: "var(--event)", run: () => create(parseISO(day)) },
          { key: "task", label: "Task", icon: CircleCheck, color: "var(--event)", run: () => find({ words: "", task: true }) },
        ]}
      />
      <ZoneNotice />
      {view !== "tasks" && (
        <PageTools className="mb-3 max-md:mb-1">
          <Stepper label={titleOf(view, day, phone)} onStep={step} />
          {!shows(view, day, today) && (
            <Button variant="outline" size="sm" onClick={toToday}>
              Today
            </Button>
          )}
        </PageTools>
      )}
    </>
  )

  return (
    <>
      {view === "day" || view === "tasks" ? (
        <Page>
          {header}
          {view === "tasks" ? (
            <TasksView show={search.show} onShow={(show) => void navigate({ search: { view: "tasks", show } })} />
          ) : (
            <Swiped onStep={step}>
              <DayView key={day} day={day} />
            </Swiped>
          )}
        </Page>
      ) : (
        <div className="flex h-full flex-col">
          <div className="shrink-0 px-10 pt-5 max-md:px-4 max-md:pt-2">{header}</div>
          <Planned
            view={view}
            day={day}
            phone={phone}
            onStep={step}
            onPick={(date) => void navigate({ search: { view, date }, replace: true })}
            onCreate={create}
            onOpen={(id, task) => (task ? void navigate({ search: (s) => ({ ...s, task: id }) }) : setTarget({ kind: "edit", id }))}
          />
        </div>
      )}
      {search.task && (
        <TaskDialog
          key={search.task}
          id={search.task}
          onClose={() => void navigate({ search: (s) => ({ ...s, task: undefined }), replace: true })}
        />
      )}
      <EventDialog target={target} onClose={closeEvent} />
    </>
  )
}

function shows(view: View, day: string, today: string) {
  if (view === "day") return day === today
  if (view === "week") return ymd(week(parseISO(day))) === ymd(week(parseISO(today)))
  return day.slice(0, 7) === today.slice(0, 7)
}

function Planned({
  view,
  day,
  phone,
  onStep,
  onPick,
  onCreate,
  onOpen,
}: {
  view: "month" | "week"
  day: string
  phone: boolean
  onStep: (dir: 1 | -1) => void
  onPick: (day: string) => void
  onCreate: (day: Date, start?: Date) => void
  onOpen: (id: string, task: boolean) => void
}) {
  const range = useMemo(() => {
    const at = parseISO(day)
    const weeks = view === "week" ? [week(at)] : weeksOf(at)
    return { from: ymd(weeks[0]), to: ymd(addDays(weeks[weeks.length - 1], 7)) }
  }, [view, day])
  const { data } = useCalendar(range.from, range.to)
  const schedule = useActedSchedule(data)
  const events = useMemo(() => [...eventsIn(schedule ?? []), ...tasksIn(schedule ?? [])], [schedule])
  if (!schedule) return null
  const open = (id: string) =>
    onOpen(
      id,
      events.some((e) => e.id === id && e.task),
    )

  if (phone)
    return (
      <Swiped onStep={onStep} className="flex min-h-0 flex-1 flex-col">
        {view === "month" ? (
          <PhoneMonth day={day} events={events} schedule={schedule} onPick={onPick} />
        ) : (
          <WeekList week={week(parseISO(day))} schedule={schedule} />
        )}
      </Swiped>
    )
  return (
    <div className="flex min-h-0 flex-1 flex-col px-10 pb-6">
      {view === "month" ? (
        <MonthView day={day} events={events} onCreate={onCreate} onOpen={open} />
      ) : (
        <WeekView key={range.from} week={week(parseISO(day))} events={events} onCreate={onCreate} onOpen={open} />
      )}
    </div>
  )
}

function Swiped({ onStep, className, children }: { onStep: (dir: 1 | -1) => void; className?: string; children: React.ReactNode }) {
  const from = useRef<{ x: number; y: number } | null>(null)
  return (
    <div
      className={className}
      data-own-swipe
      onTouchStart={(e) => (from.current = { x: e.touches[0].clientX, y: e.touches[0].clientY })}
      onTouchEnd={(e) => {
        const start = from.current
        from.current = null
        if (!start) return
        const [dx, dy] = [e.changedTouches[0].clientX - start.x, e.changedTouches[0].clientY - start.y]
        if (Math.abs(dx) > 60 && Math.abs(dx) > Math.abs(dy) * 1.5) onStep(dx < 0 ? 1 : -1)
      }}
    >
      {children}
    </div>
  )
}
