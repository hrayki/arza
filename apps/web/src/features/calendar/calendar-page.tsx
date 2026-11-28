import { useNavigate, useSearch } from "@tanstack/react-router"
import { addDays, addMinutes, addMonths, addWeeks, endOfWeek, format, parseISO, startOfMonth, startOfWeek } from "date-fns"
import { PanelLeftClose, PanelLeftOpen, Plus, Repeat } from "lucide-react"
import { useEffect, useMemo, useState } from "react"
import { useCalendar } from "@/api/hooks"
import { useTasks } from "@/features/tasks/api"
import { TaskDetail, TasksPanel } from "@/features/tasks/tasks-page"
import { PageHeader, PageTools, Stepper } from "@/components/page"
import { Button } from "@/components/ui/button"
import { SegmentedControl } from "@/components/ui/select"
import { useIsMobile, useMedia } from "@/lib/use-mobile"
import { EventDialog, type EventTarget } from "./event-dialog"
import { dayKey, toCalEvent, WEEK_STARTS_ON, type CalEvent } from "./events"
import { useLived } from "./lived"
import { MonthView } from "./month-view"
import { PhoneMonth } from "./phone-month"
import { SubscriptionsDialog } from "./subscriptions"
import { WeekView } from "./week-view"

const VIEW_KEY = "arza.calendar.view"
const PANEL_KEY = "arza.calendar.panel"

function storedPanel(): boolean {
  try {
    return localStorage.getItem(PANEL_KEY) !== "hidden"
  } catch {
    return true
  }
}

function storedView(): "month" | "week" {
  try {
    return localStorage.getItem(VIEW_KEY) === "week" ? "week" : "month"
  } catch {
    return "month"
  }
}

export function CalendarPage() {
  const search = useSearch({ from: "/app/calendar" })
  const navigate = useNavigate({ from: "/calendar" })
  const mobile = useIsMobile()
  const wide = useMedia("(min-width: 1280px)")
  const [pane, setPane] = useState<"calendar" | "tasks">(search.tasks ? "tasks" : "calendar")
  const view = mobile ? "month" : (search.view ?? storedView())
  const anchor = search.date ? parseISO(search.date) : new Date()
  const [target, setTarget] = useState<EventTarget | null>(null)
  const [subs, setSubs] = useState(false)

  useEffect(() => {
    if (search.event) setTarget({ kind: "edit", id: search.event })
    else if (search.create) setTarget({ kind: "new", day: anchor, start: undefined })
  }, [search.event, search.create])

  const range = useMemo(() => {
    if (view === "week") {
      const start = startOfWeek(anchor, { weekStartsOn: WEEK_STARTS_ON })
      return { start, end: addDays(start, 7) }
    }
    const start = startOfWeek(startOfMonth(anchor), { weekStartsOn: WEEK_STARTS_ON })
    return { start, end: addDays(start, 42) }
  }, [view, anchor.toDateString()])

  const { data = [] } = useCalendar(dayKey(range.start), dayKey(range.end))
  const lived = useLived(startOfWeek(startOfMonth(anchor), { weekStartsOn: WEEK_STARTS_ON }), anchor)
  const { data: tasks = [] } = useTasks("open")
  const taskEvents = useMemo(() => {
    const out: CalEvent[] = []
    for (const t of tasks) {
      const p = t.properties as Record<string, unknown>
      if (t.parent_id || typeof p.due_date !== "string") continue
      const day = parseISO(p.due_date)
      if (day < range.start || day >= range.end) continue
      const base = { key: `task:${t.id}`, id: t.id, recurring: typeof p.repeat === "string", title: `○ ${t.title}` }
      if (typeof p.due_time === "string") {
        const start = parseISO(`${p.due_date}T${p.due_time}`)
        out.push({ ...base, allDay: false, start, end: addMinutes(start, 30) })
      } else {
        out.push({ ...base, allDay: true, start: day, end: addDays(day, 1) })
      }
    }
    return out
  }, [tasks, range.start, range.end])
  const taskIds = useMemo(() => new Set(taskEvents.map((e) => e.id)), [taskEvents])
  const events = useMemo(
    () => [
      ...data
        .filter((i) => i.kind === "event")
        .map(toCalEvent)
        .filter((e): e is CalEvent => !!e),
      ...taskEvents,
    ],
    [data, taskEvents],
  )
  const openTask = (id?: string) => navigate({ search: (s) => ({ ...s, task: id }) })
  const openItem = (id: string) => {
    if (taskIds.has(id)) openTask(id)
    else setTarget({ kind: "edit", id })
  }
  const [panel, setPanel] = useState(storedPanel)
  const togglePanel = () => {
    setPanel(!panel)
    try {
      localStorage.setItem(PANEL_KEY, panel ? "hidden" : "shown")
    } catch {
      /* storage unavailable */
    }
  }

  const go = (next: Partial<{ view: "month" | "week"; date: Date }>) => {
    if (next.view) {
      try {
        localStorage.setItem(VIEW_KEY, next.view)
      } catch {
        /* storage unavailable */
      }
    }
    navigate({
      search: (s) => ({
        ...s,
        view: next.view ?? search.view,
        date: next.date ? dayKey(next.date) : search.date,
      }),
    })
  }
  const step = (dir: 1 | -1) => go({ date: view === "week" ? addWeeks(anchor, dir) : addMonths(anchor, dir) })

  const closeDialog = () => {
    setTarget(null)
    if (search.event || search.create) navigate({ search: (s) => ({ ...s, event: undefined, create: undefined }) })
  }

  const title =
    view === "week" && !mobile
      ? weekTitle(range.start, endOfWeek(range.start, { weekStartsOn: WEEK_STARTS_ON }))
      : format(anchor, mobile ? "MMM yyyy" : "MMMM yyyy")

  return (
    <div className="flex h-full">
      {panel && wide && (
        <aside className="flex w-[22rem] shrink-0 flex-col border-r">
          <div className="min-h-0 flex-1 overflow-y-auto">
            <TasksPanel
              view={search.tasks ?? "upcoming"}
              onView={(v) => navigate({ search: (s) => ({ ...s, tasks: v }) })}
              selected={search.task}
              onOpen={openTask}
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
                : { value: pane, onChange: (v: string) => setPane(v as typeof pane), options: paneTabs }
            }
            actions={
              <>
                <Button
                  variant="ghost"
                  size="sm"
                  className="h-8 text-muted-foreground max-md:size-9 max-md:p-0"
                  onClick={() => setSubs(true)}
                  title="Subscriptions"
                >
                  <Repeat className="size-3.5 max-md:size-4" />
                  <span className="max-2xl:hidden">Subscriptions</span>
                </Button>
                <Button
                  size="sm"
                  className="h-8 max-md:w-8 max-md:px-0"
                  onClick={() => setTarget({ kind: "new", day: anchor })}
                  title="New event"
                >
                  <Plus className="size-3.5" />
                  <span className="max-md:hidden">Event</span>
                </Button>
              </>
            }
          />
          {(wide || pane === "calendar") && (
            <PageTools
              className="mb-3 max-md:mb-2"
              right={
                !wide &&
                !mobile && (
                  <SegmentedControl
                    size="sm"
                    value={view}
                    onChange={(v) => go({ view: v })}
                    options={[
                      { value: "month", label: "Month" },
                      { value: "week", label: "Week" },
                    ]}
                  />
                )
              }
            >
              <Stepper label={title} onStep={step}>
                <Button variant="outline" size="sm" className="ml-2 h-8" onClick={() => go({ date: new Date() })}>
                  Today
                </Button>
              </Stepper>
              <Button
                variant="ghost"
                size="sm"
                className="hidden h-8 text-muted-foreground xl:inline-flex"
                onClick={togglePanel}
                title={panel ? "Hide tasks" : "Show tasks"}
              >
                {panel ? <PanelLeftClose className="size-3.5" /> : <PanelLeftOpen className="size-3.5" />}
                Tasks
              </Button>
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
            />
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
                  lived={lived}
                  onOpenDay={(day) => navigate({ to: "/today", search: { date: dayKey(day) } })}
                />
              ) : (
                <WeekView
                  weekStart={range.start}
                  events={events}
                  onCreate={(day, start) => setTarget({ kind: "new", day, start })}
                  onOpen={openItem}
                />
              )}
            </div>
          </div>
        )}
      </div>
      {search.task && <TaskDetail key={search.task} id={search.task} onClose={() => openTask(undefined)} onOpen={openTask} popup />}

      <EventDialog target={target} onClose={closeDialog} />
      <SubscriptionsDialog open={subs} onOpenChange={setSubs} onOpen={(id) => (setSubs(false), setTarget({ kind: "edit", id }))} />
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
