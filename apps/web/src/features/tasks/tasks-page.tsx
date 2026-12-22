import { addDays, format, parseISO } from "date-fns"
import { MapPin, Repeat, Trash2, X } from "lucide-react"
import { useCallback, useMemo, type ReactNode } from "react"
import { useCalendar, useEntity, useUpdateEntity } from "@/api/hooks"
import type { Priority, TaskChange, TaskEntity } from "@/api/schema"
import { PageHeader } from "@/components/page"
import { TitleField } from "@/components/saving"
import { Teach } from "@/components/teach"
import { Dialog, DialogContent, DialogTitle } from "@/components/ui/dialog"
import { Select } from "@/components/ui/select"
import { Rows } from "@/components/virtual"
import { eventsIn, REPEATS, timeLabel, type CalEvent } from "@/features/calendar/events"
import { EntityNotes } from "@/features/editor/entity-notes"
import { useRemove } from "@/lib/remove"
import { deviceTimeZone } from "@/lib/settings"
import { useMinute, useToday } from "@/lib/today"
import { cn } from "@/lib/utils"
import { isDone, useTasks, ymd, type TaskView } from "./api"
import { nextWeek } from "./quick-add"
import { QuickAdd } from "./quick-add-field"
import { TaskCheck, TaskRow } from "./task-row"

const views: { id: TaskView; label: string }[] = [
  { id: "upcoming", label: "Upcoming" },
  { id: "done", label: "Done" },
]

const AHEAD_DAYS = 30

const priorities: (Priority | "")[] = ["", "low", "medium", "high"]

type Entry = { at: string; task?: TaskEntity; event?: CalEvent }
type Line = { key: string; day?: string; first?: boolean; task?: TaskEntity; event?: CalEvent }

const OVERDUE = "!"
const UNDATED = "~"

function upcoming(tasks: TaskEntity[], events: CalEvent[], today: string, more: boolean): Line[] {
  const groups = new Map<string, Entry[]>()
  const put = (key: string, entry: Entry) => {
    const group = groups.get(key)
    if (group) group.push(entry)
    else groups.set(key, [entry])
  }
  for (const task of tasks) {
    const { due_date: due, due_time: time } = task.properties
    put(!due ? UNDATED : due < today ? OVERDUE : due, { at: time ? `1${time}` : "2", task })
  }
  const until = more ? (tasks.at(-1)?.properties.due_date ?? UNDATED) : UNDATED
  for (const event of events) {
    const day = ymd(event.start)
    if (day <= until) put(day < today ? today : day, { at: event.allDay || day < today ? "0" : `1${timeLabel(event.start)}`, event })
  }
  const rank = (k: string) => (k === OVERDUE ? "0" : k === UNDATED ? "2" : "1" + k)
  return [...groups.entries()]
    .sort(([a], [b]) => (rank(a) < rank(b) ? -1 : 1))
    .flatMap(([day, entries], i) => {
      if (day !== OVERDUE && day !== UNDATED) entries.sort((a, b) => (a.at < b.at ? -1 : a.at > b.at ? 1 : 0))
      return [
        { key: `day ${day}`, day, first: i === 0 },
        ...entries.map(({ task, event }) => ({ key: task?.id ?? `${day} ${event?.key}`, day, task, event })),
      ]
    })
}

const doneLines = (tasks: TaskEntity[]): Line[] => tasks.map((task) => ({ key: task.id, task }))

export function TasksPanel({
  view,
  onView,
  selected,
  onOpen,
  onOpenEvent,
  pane,
}: {
  view: TaskView
  onView: (v: TaskView) => void
  selected?: string
  onOpen: (id: string) => void
  onOpenEvent: (id: string) => void
  pane?: boolean
}) {
  const { tasks, total, more, loadMore } = useTasks(view)
  const today = useToday()
  const { data: schedule } = useCalendar(today, ymd(addDays(parseISO(today), AHEAD_DAYS)))
  const events = useMemo(() => eventsIn(schedule ?? []), [schedule])
  const lines = useMemo(
    () => (view === "done" ? doneLines(tasks) : upcoming(tasks, events, today, more)),
    [view, tasks, events, today, more],
  )
  const near = lines.length - 30
  const onRange = useCallback((_: number, to: number) => to >= near && loadMore(), [near, loadMore])

  return (
    <div className="px-4 pt-5 pb-6 max-md:pt-2">
      <PageHeader
        className="mb-3"
        title="Tasks"
        level={2}
        repeats={pane}
        tabs={{
          value: view,
          onChange: onView,
          options: views.map((v) => [v.id, <TabLabel key={v.id} label={v.label} count={v.id === view ? total : undefined} />] as const),
        }}
      />

      {view !== "done" && <QuickAdd />}

      <div className="mt-3">
        {total === undefined ? null : lines.length === 0 ? (
          view === "done" ? (
            <p className="px-2 py-6 text-center text-xs text-muted-foreground">Nothing completed yet.</p>
          ) : (
            <Teach title="Nothing to do" className="mt-2 p-4">
              Type a task above. A date, a time or “every monday” in it is understood.
            </Teach>
          )
        ) : (
          <Rows
            key={view}
            count={lines.length}
            height={(i) => (lines[i].task || lines[i].event ? 40 : 36)}
            keyOf={(i) => lines[i].key}
            onRange={onRange}
          >
            {(i) => {
              const { day, first, task, event } = lines[i]
              if (task) return <TaskRow task={task} selected={selected === task.id} onOpen={onOpen} showDue={!day || day === OVERDUE} />
              if (event && day) return <EventRow event={event} day={day} onOpen={onOpenEvent} />
              return day ? <DayHeading day={day} today={today} first={first} /> : null
            }}
          </Rows>
        )}
      </div>
    </div>
  )
}

function TabLabel({ label, count }: { label: string; count?: number }): ReactNode {
  return (
    <>
      {label}
      {count !== undefined && count > 0 && (
        <span className="ml-1 font-normal text-muted-foreground tabular-nums">{count.toLocaleString()}</span>
      )}
    </>
  )
}

function DayHeading({ day, today, first }: { day: string; today: string; first?: boolean }) {
  const tomorrow = ymd(addDays(parseISO(today), 1))
  const dated = day !== OVERDUE && day !== UNDATED
  const name =
    day === OVERDUE
      ? "Overdue"
      : day === UNDATED
        ? "No date"
        : day === today
          ? "Today"
          : day === tomorrow
            ? "Tomorrow"
            : format(parseISO(day), "EEEE")
  return (
    <h3 className={cn("flex items-baseline gap-2 px-2 pb-1 text-xs font-medium", !first && "pt-5", day === OVERDUE && "text-rubric")}>
      {name}
      {dated && <span className="font-normal text-muted-foreground">{format(parseISO(day), "d MMM")}</span>}
    </h3>
  )
}

function EventRow({ event, day, onOpen }: { event: CalEvent; day: string; onOpen: (id: string) => void }) {
  const now = useMinute()
  const started = ymd(event.start) < day
  const lastDay = ymd(event.allDay ? addDays(event.end, -1) : event.end)
  const when = event.allDay
    ? lastDay > day
      ? `All day, until ${format(parseISO(lastDay), "d MMM")}`
      : "All day"
    : started
      ? `Until ${lastDay > day ? format(event.end, "d MMM, ") : ""}${timeLabel(event.end)}`
      : event.end > event.start
        ? `${timeLabel(event.start)} – ${lastDay > day ? format(event.end, "d MMM, ") : ""}${timeLabel(event.end)}`
        : timeLabel(event.start)
  return (
    <button
      type="button"
      onClick={() => onOpen(event.id)}
      className={cn(
        "flex w-full items-start gap-3 rounded-md px-2 py-2 text-left hover:bg-accent/50",
        !event.allDay && event.end.getTime() <= now && "opacity-50",
      )}
    >
      <span className="flex h-5 w-[18px] shrink-0 items-center justify-center">
        <span className={cn("size-2 rounded-full", event.allDay ? "bg-event/40" : "bg-event")} />
      </span>
      <span className="min-w-0 flex-1">
        <span className="block text-sm leading-snug">{event.title || "Untitled"}</span>
        <span className="mt-0.5 flex flex-wrap items-center gap-x-2.5 gap-y-0.5 text-xs text-muted-foreground">
          <span className="tabular-nums">{when}</span>
          {event.recurring && <Repeat className="size-3" />}
          {event.location && (
            <span className="flex min-w-0 items-center gap-1">
              <MapPin className="size-3 shrink-0" />
              <span className="truncate">{event.location}</span>
            </span>
          )}
        </span>
      </span>
    </button>
  )
}

export function TaskDetail({ id, onClose }: { id: string; onClose: () => void }) {
  const { data: task } = useEntity(id)
  if (task?.type !== "task") return null
  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="gap-0 p-0 sm:max-w-lg" showCloseButton={false} onOpenAutoFocus={(e) => e.preventDefault()}>
        <DialogTitle className="sr-only">{task.title || "Task"}</DialogTitle>
        <TaskDetailBody task={task} onClose={onClose} />
      </DialogContent>
    </Dialog>
  )
}

function TaskDetailBody({ task, onClose }: { task: TaskEntity; onClose: () => void }) {
  const update = useUpdateEntity()
  const remove = useRemove()
  const p = task.properties
  const set = (properties: TaskChange) => update.mutate({ id: task.id, properties })
  const today = parseISO(useToday())

  return (
    <aside className="flex flex-col">
      <div className="flex h-11 items-center gap-2 border-b px-4 text-xs text-muted-foreground">
        <span>Task</span>
        <div className="ml-auto flex items-center gap-1">
          <button
            title="Delete task"
            aria-label="Delete task"
            onClick={() => void remove(task, onClose)}
            className="rounded-[3px] p-1 hover:bg-accent hover:text-foreground"
          >
            <Trash2 className="size-3.5" />
          </button>
          <button title="Close" aria-label="Close" onClick={onClose} className="rounded-[3px] p-1 hover:bg-accent hover:text-foreground">
            <X className="size-4" />
          </button>
        </div>
      </div>

      <div className="space-y-5 p-4">
        <div className="flex items-start gap-3">
          <div className="pt-1.5">
            <TaskCheck task={task} />
          </div>
          <TitleField item={task} required className={cn("text-lg font-semibold", isDone(task) && "text-muted-foreground line-through")} />
        </div>

        <div className="grid grid-cols-[6rem_1fr] items-center gap-x-3 gap-y-3 text-sm">
          <span className="text-xs text-muted-foreground">Due</span>
          <div className="flex flex-wrap items-center gap-2">
            <input
              type="date"
              value={p.due_date ?? ""}
              onChange={(e) => set(e.target.value ? { due_date: e.target.value } : { due_date: null, due_time: null, repeat: null })}
              className="h-8 rounded-md border bg-transparent px-2 text-sm"
            />
            {p.due_date && (
              <input
                type="time"
                value={p.due_time ?? ""}
                onChange={(e) =>
                  set(e.target.value ? { due_time: e.target.value, time_zone: deviceTimeZone } : { due_time: null, time_zone: null })
                }
                title="You're reminded at this time"
                className="h-8 rounded-md border bg-transparent px-2 text-sm"
              />
            )}
            {!p.due_date && (
              <div className="flex gap-1">
                {(
                  [
                    ["Today", today],
                    ["Tomorrow", addDays(today, 1)],
                    ["Next week", nextWeek(today)],
                  ] as const
                ).map(([label, day]) => (
                  <button
                    key={label}
                    onClick={() => set({ due_date: ymd(day) })}
                    className="rounded-[3px] px-1.5 py-1 text-xs text-muted-foreground hover:bg-accent hover:text-foreground"
                  >
                    {label}
                  </button>
                ))}
              </div>
            )}
          </div>

          <span className="text-xs text-muted-foreground">Priority</span>
          <div className="flex gap-1">
            {priorities.map((pr) => (
              <button
                key={pr || "none"}
                onClick={() => set({ priority: pr || null })}
                className={cn(
                  "rounded-md border px-2 py-1 text-xs",
                  (p.priority ?? "") === pr ? "border-foreground bg-accent" : "text-muted-foreground hover:text-foreground",
                )}
              >
                {pr ? pr[0].toUpperCase() + pr.slice(1) : "None"}
              </button>
            ))}
          </div>

          <span className="text-xs text-muted-foreground">Repeat</span>
          <div className="flex flex-wrap items-center gap-2">
            {p.due_date ? (
              <Select
                value={p.repeat ?? ""}
                onChange={(v) => set({ repeat: v || null })}
                size="sm"
                placeholder="Never"
                emptyIsChoice
                clearLabel="Never"
                aria-label="Repeat"
                options={REPEATS}
              />
            ) : (
              <span className="text-xs text-muted-foreground">Set a due date first</span>
            )}
            {p.repeat && (
              <>
                <span className="text-xs text-muted-foreground">every</span>
                <input
                  type="number"
                  min={1}
                  max={366}
                  value={p.repeat_every ?? 1}
                  onChange={(e) => Number(e.target.value) >= 1 && set({ repeat_every: Number(e.target.value) })}
                  className="h-8 w-16 rounded-md border bg-transparent px-2 text-sm"
                />
                <span className="text-xs text-muted-foreground">until</span>
                <input
                  type="date"
                  value={p.repeat_until ?? ""}
                  onChange={(e) => set({ repeat_until: e.target.value || null })}
                  className="h-8 rounded-md border bg-transparent px-2 text-sm"
                />
              </>
            )}
          </div>
        </div>

        <section>
          <h3 className="mb-2 text-xs font-medium text-muted-foreground">Notes</h3>
          <EntityNotes entity={task} placeholder="Details, links…" />
        </section>

        {isDone(task) && p.completed_at && (
          <p className="text-xs text-muted-foreground">Completed {format(parseISO(p.completed_at), "PPp")}</p>
        )}
      </div>
    </aside>
  )
}
