import { useNavigate, useSearch } from "@tanstack/react-router"
import { addDays, addMonths, addWeeks, endOfWeek, format, parseISO, startOfDay, startOfMonth, startOfWeek } from "date-fns"
import { Plus } from "lucide-react"
import { useEffect, useMemo, useRef, useState } from "react"
import { useCalendar } from "@/api/hooks"
import { TaskDetail, TasksPanel } from "@/features/tasks/tasks-page"
import { PageHeader, PageTools, Stepper } from "@/components/page"
import { Button } from "@/components/ui/button"
import { SegmentedControl } from "@/components/ui/select"
import { oneOf, stored } from "@/lib/stored"
import { useToday } from "@/lib/today"
import { useIsMobile, useMedia } from "@/lib/use-mobile"
import { ZoneNotice } from "./zone-notice"
import { EventDialog, targetOf, type EventTarget } from "./event-dialog"
import { dayKey, eventsIn, tasksIn, WEEK_STARTS_ON } from "./events"
import { MonthView } from "./month-view"
import { PhoneMonth } from "./phone-month"
import { useUnfinishedOffers } from "./unfinished"
import { WeekView } from "./week-view"

const views = ["month", "week", "day"] as const
type View = (typeof views)[number]

const lastView = stored("arza.calendar.view", oneOf(views, "month"))

export function CalendarPage() {
  const search = useSearch({ from: "/app/calendar" })
  const navigate = useNavigate({ from: "/calendar" })
  const mobile = useIsMobile()
  const wide = useMedia("(min-width: 1280px)")
  const pane = search.tasks ? "tasks" : "calendar"
  const asked = search.view ?? lastView.get()
  const view: View = asked === "month" ? "month" : mobile ? "day" : "week"
  const today = useToday()
  const day = search.date ?? today
  const anchor = parseISO(day)
  const [target, setTarget] = useState<EventTarget | null>(null)

  useEffect(() => {
    if (search.event) setTarget({ kind: "edit", id: search.event })
  }, [search.event])

  useUnfinishedOffers(target !== null || search.event !== undefined, (key, unfinished) => setTarget(targetOf(key, unfinished)))

  const range = useMemo(() => {
    const anchor = parseISO(day)
    if (view === "day") {
      const start = startOfDay(anchor)
      return { start, end: addDays(start, 1) }
    }
    if (view === "week") {
      const start = startOfWeek(anchor, { weekStartsOn: WEEK_STARTS_ON })
      return { start, end: addDays(start, 7) }
    }
    const start = startOfWeek(startOfMonth(anchor), { weekStartsOn: WEEK_STARTS_ON })
    return { start, end: addDays(start, 42) }
  }, [view, day])

  const { data } = useCalendar(dayKey(range.start), dayKey(range.end))
  const tasks = useMemo(() => tasksIn(data ?? []), [data])
  const taskIds = useMemo(() => new Set(tasks.map((t) => t.id)), [tasks])
  const events = useMemo(() => [...eventsIn(data ?? []), ...tasks], [data, tasks])
  const openTask = (id?: string) => navigate({ search: (s) => ({ ...s, task: id }) })
  const openItem = (id: string) => {
    if (taskIds.has(id)) void openTask(id)
    else setTarget({ kind: "edit", id })
  }

  const go = (next: Partial<{ view: View; date: Date }>) => {
    if (next.view) lastView.set(next.view)
    navigate({
      search: (s) => ({
        ...s,
        view: next.view ?? search.view,
        date: next.date ? dayKey(next.date) : search.date,
      }),
    })
  }
  const showTasks = (on: boolean) => void navigate({ search: (s) => ({ ...s, tasks: on ? "upcoming" : undefined }), replace: true })
  const step = (dir: 1 | -1) =>
    go({ date: view === "day" ? addDays(anchor, dir) : view === "week" ? addWeeks(anchor, dir) : addMonths(anchor, dir) })

  const closeDialog = () => {
    setTarget(null)
    if (search.event) void navigate({ search: (s) => ({ ...s, event: undefined }) })
  }

  const title =
    view === "week"
      ? weekTitle(range.start, endOfWeek(range.start, { weekStartsOn: WEEK_STARTS_ON }))
      : view === "day"
        ? format(anchor, "EEE d MMM")
        : format(anchor, mobile ? "MMM yyyy" : "MMMM yyyy")
  const swipe = useRef<{ x: number; y: number } | null>(null)

  return (
    <div className="flex h-full">
      {wide && (
        <aside className="flex w-[22rem] shrink-0 flex-col border-r">
          <div className="min-h-0 flex-1 overflow-y-auto">
            <TasksPanel
              view={search.tasks ?? "upcoming"}
              onView={(v) => navigate({ search: (s) => ({ ...s, tasks: v }) })}
              selected={search.task}
              onOpen={openTask}
              onOpenEvent={(id) => setTarget({ kind: "edit", id })}
            />
          </div>
        </aside>
      )}
      <div className="flex min-w-0 flex-1 flex-col">
        <div className="shrink-0 px-10 pt-5 max-md:px-4 max-md:pt-2">
          <PageHeader
            className="mb-3 max-md:mb-2"
            title="Calendar"
            tabs={
              wide
                ? { value: view, onChange: (v: string) => go({ view: v as typeof view }), options: viewTabs }
                : { value: pane, onChange: (v: string) => showTasks(v === "tasks"), options: paneTabs }
            }
            actions={
              <Button
                size="sm"
                className="h-8 max-md:w-8 max-md:px-0"
                onClick={() => setTarget({ kind: "new", day: anchor })}
                title="New event"
              >
                <Plus className="size-3.5" />
                <span className="max-md:hidden">Event</span>
              </Button>
            }
          />
          <ZoneNotice />
          {(wide || pane === "calendar") && (
            <PageTools
              className="mb-3 max-md:mb-2"
              right={
                !wide && (
                  <SegmentedControl
                    size="sm"
                    value={view}
                    onChange={(v) => go({ view: v })}
                    options={[
                      { value: "month", label: "Month" },
                      mobile ? { value: "day", label: "Day" } : { value: "week", label: "Week" },
                    ]}
                  />
                )
              }
            >
              <Stepper label={title} onStep={step}>
                <Button
                  variant="outline"
                  size="sm"
                  className="ml-2 h-8"
                  onClick={() => void navigate({ search: (s) => ({ ...s, date: undefined }) })}
                >
                  Today
                </Button>
              </Stepper>
            </PageTools>
          )}
        </div>

        {!wide && pane === "tasks" ? (
          <div className="min-h-0 flex-1 overflow-y-auto">
            <TasksPanel
              pane
              view={search.tasks ?? "upcoming"}
              onView={(v) => navigate({ search: (s) => ({ ...s, tasks: v }) })}
              selected={search.task}
              onOpen={openTask}
              onOpenEvent={(id) => setTarget({ kind: "edit", id })}
            />
          </div>
        ) : mobile && view === "day" ? (
          <div
            className="flex min-h-0 flex-1 flex-col px-4 pb-3"
            data-own-swipe
            onTouchStart={(e) => (swipe.current = { x: e.touches[0].clientX, y: e.touches[0].clientY })}
            onTouchEnd={(e) => {
              const t = swipe.current
              swipe.current = null
              if (!t) return
              const dx = e.changedTouches[0].clientX - t.x
              const dy = e.changedTouches[0].clientY - t.y
              if (Math.abs(dx) > 50 && Math.abs(dx) > Math.abs(dy) * 1.5) step(dx < 0 ? 1 : -1)
            }}
          >
            <div className="flex min-h-0 flex-1 flex-col overflow-hidden rounded-xl border">
              <WeekView
                days={[range.start]}
                events={events}
                onCreate={(day, start) => setTarget({ kind: "new", day, start })}
                onOpen={openItem}
              />
            </div>
          </div>
        ) : mobile ? (
          <PhoneMonth
            gridStart={range.start}
            anchor={anchor}
            events={events}
            onPick={(day) => go({ date: day })}
            onStep={step}
            onCreate={(day) => setTarget({ kind: "new", day })}
            onOpen={openItem}
          />
        ) : (
          <div className="flex min-h-0 flex-1 flex-col px-10 pb-8">
            <div className="flex min-h-0 flex-1 flex-col overflow-hidden rounded-xl border">
              {view === "month" ? (
                <MonthView
                  gridStart={range.start}
                  anchor={anchor}
                  events={events}
                  onCreate={(day) => setTarget({ kind: "new", day })}
                  onOpen={openItem}
                  onShowDay={(day) => go({ view: "week", date: day })}
                />
              ) : (
                <WeekView
                  days={Array.from({ length: 7 }, (_, i) => addDays(range.start, i))}
                  events={events}
                  onCreate={(day, start) => setTarget({ kind: "new", day, start })}
                  onOpen={openItem}
                />
              )}
            </div>
          </div>
        )}
      </div>
      {search.task && <TaskDetail key={search.task} id={search.task} onClose={() => openTask(undefined)} />}

      <EventDialog target={target} onClose={closeDialog} />
    </div>
  )
}

const viewTabs: [string, string][] = [
  ["month", "Month"],
  ["week", "Week"],
]

const paneTabs: [string, string][] = [
  ["calendar", "Calendar"],
  ["tasks", "Tasks"],
]

function weekTitle(start: Date, end: Date) {
  if (start.getMonth() === end.getMonth()) return `${format(start, "MMMM d")} – ${format(end, "d, yyyy")}`
  if (start.getFullYear() === end.getFullYear()) return `${format(start, "MMM d")} – ${format(end, "MMM d, yyyy")}`
  return `${format(start, "MMM d, yyyy")} – ${format(end, "MMM d, yyyy")}`
}
