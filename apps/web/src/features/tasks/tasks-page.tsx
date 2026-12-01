import { addDays, format, parseISO } from "date-fns"
import { CalendarDays, Flag, MapPin, Plus, Repeat, Trash2, X } from "lucide-react"
import { useEffect, useMemo, useState } from "react"
import { toast } from "sonner"
import type { Entity } from "@/api/client"
import { useCalendar, useEntity } from "@/api/hooks"
import { PageHeader } from "@/components/page"
import { Teach } from "@/components/teach"
import { Dialog, DialogContent, DialogTitle } from "@/components/ui/dialog"
import { Select } from "@/components/ui/select"
import { timeLabel, toCalEvent, type CalEvent } from "@/features/calendar/events"
import { EntityNotes } from "@/features/editor/entity-notes"
import { cn } from "@/lib/utils"
import {
  dueLabel,
  isDone,
  nextWeek,
  parseQuickAdd,
  repeatLabel,
  tp,
  useAddTask,
  useDeleteTask,
  useTasks,
  useUpdateTask,
  restoreDeleted,
  ymd,
  type TaskItem,
  type TaskView,
} from "./api"
import { TaskCheck, TaskRow } from "./task-row"

const views: { id: TaskView; label: string }[] = [
  { id: "upcoming", label: "Upcoming" },
  { id: "done", label: "Done" },
]

const AHEAD_DAYS = 30

type Entry = { at: string; task?: TaskItem; event?: CalEvent }

function upcoming(tasks: TaskItem[], events: CalEvent[], today: string) {
  const groups = new Map<string, Entry[]>()
  const put = (key: string, entry: Entry) => groups.set(key, [...(groups.get(key) ?? []), entry])
  for (const task of tasks) {
    const due = tp(task).due_date as string | undefined
    const time = tp(task).due_time as string | undefined
    put(!due ? "~" : due < today ? "!" : due, { at: time ? `1${time}` : "2", task })
  }
  for (const event of events) {
    const day = ymd(event.start)
    put(day < today ? today : day, { at: event.allDay || day < today ? "0" : `1${timeLabel(event.start)}`, event })
  }
  const rank = (k: string) => (k === "!" ? "0" : k === "~" ? "2" : "1" + k)
  return [...groups.entries()]
    .sort(([a], [b]) => (rank(a) < rank(b) ? -1 : rank(a) > rank(b) ? 1 : 0))
    .map(
      ([key, entries]) =>
        [key, key === "!" || key === "~" ? entries : entries.sort((a, b) => (a.at < b.at ? -1 : a.at > b.at ? 1 : 0))] as const,
    )
}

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
  onOpen: (id?: string) => void
  onOpenEvent: (id: string) => void
  pane?: boolean
}) {
  const { data: open = [], isLoading } = useTasks("open")
  const { data: done = [] } = useTasks("done")
  const today = ymd(new Date())
  const { data: schedule = [] } = useCalendar(today, ymd(addDays(parseISO(today), AHEAD_DAYS)))
  const events = useMemo(
    () =>
      schedule
        .filter((i) => i.kind === "event")
        .map(toCalEvent)
        .filter((e): e is CalEvent => !!e),
    [schedule],
  )
  const groups = useMemo(() => upcoming(open, events, today), [open, events, today])
  const empty = view === "done" ? done.length === 0 : groups.length === 0
  const counts = { upcoming: open.length, done: 0 }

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
          options: views.map(
            (v) =>
              [
                v.id,
                <>
                  {v.label}
                  {counts[v.id] > 0 && <span className="ml-1 font-normal text-muted-foreground tabular-nums">{counts[v.id]}</span>}
                </>,
              ] as const,
          ),
        }}
      />

      {view !== "done" && <QuickAdd />}

      <div className="mt-3">
        {isLoading ? null : empty ? (
          <EmptyState view={view} none={open.length === 0 && done.length === 0} />
        ) : view === "upcoming" ? (
          <Grouped groups={groups} today={today} selected={selected} onOpen={onOpen} onOpenEvent={onOpenEvent} />
        ) : (
          <div>
            {done.map((t) => (
              <TaskRow key={t.id} task={t} selected={selected === t.id} onOpen={onOpen} />
            ))}
          </div>
        )}
      </div>
    </div>
  )
}

function EmptyState({ view, none }: { view: TaskView; none: boolean }) {
  if (none && view !== "done")
    return (
      <Teach title="No tasks yet" className="mt-2 p-4">
        Type one above.
      </Teach>
    )
  const text = view === "upcoming" ? "Nothing to do. Add something above." : "Nothing completed yet."
  return <p className="px-2 py-6 text-center text-xs text-muted-foreground">{text}</p>
}

function Grouped({
  groups,
  today,
  selected,
  onOpen,
  onOpenEvent,
}: {
  groups: (readonly [string, Entry[]])[]
  today: string
  selected?: string
  onOpen: (id: string) => void
  onOpenEvent: (id: string) => void
}) {
  const tomorrow = ymd(addDays(parseISO(today), 1))
  return (
    <div className="space-y-5">
      {groups.map(([key, entries]) => (
        <div key={key}>
          <h3 className={cn("mb-1 flex items-baseline gap-2 px-2 text-xs font-medium", key === "!" && "text-rubric")}>
            {key === "!"
              ? "Overdue"
              : key === "~"
                ? "No date"
                : key === today
                  ? "Today"
                  : key === tomorrow
                    ? "Tomorrow"
                    : format(parseISO(key), "EEEE")}
            {key !== "!" && key !== "~" && <span className="font-normal text-muted-foreground">{format(parseISO(key), "d MMM")}</span>}
          </h3>
          {entries.map(({ task, event }) =>
            task ? (
              <TaskRow key={task.id} task={task} selected={selected === task.id} onOpen={onOpen} showDue={key === "!"} />
            ) : event ? (
              <EventRow key={event.key} event={event} day={key} onOpen={onOpenEvent} />
            ) : null,
          )}
        </div>
      ))}
    </div>
  )
}

function EventRow({ event, day, onOpen }: { event: CalEvent; day: string; onOpen: (id: string) => void }) {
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
        !event.allDay && event.end < new Date() && "opacity-50",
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

function QuickAdd() {
  const add = useAddTask()
  const [text, setText] = useState("")
  const parsed = text.trim() ? parseQuickAdd(text) : null
  const submit = () => {
    if (!parsed?.title) return
    add.mutate(parsed, { onSuccess: () => setText("") })
  }
  const p = parsed?.properties ?? {}
  return (
    <div className="mt-1">
      <div className="flex items-center gap-2 rounded-md border px-3 focus-within:ring-1 focus-within:ring-ring">
        <Plus className="size-4 shrink-0 text-muted-foreground" />
        <input
          value={text}
          onChange={(e) => setText(e.target.value)}
          onKeyDown={(e) => e.key === "Enter" && submit()}
          aria-label="New task"
          placeholder="Add a task, like “Pay rent tomorrow”"
          className="h-8 w-full bg-transparent text-sm outline-none"
        />
      </div>
      {parsed && Boolean(p.due_date || p.priority || p.repeat) && (
        <div className="mt-1.5 flex flex-wrap gap-1.5 px-1 text-xs text-muted-foreground">
          {typeof p.due_date === "string" && (
            <span className="flex items-center gap-1 rounded-[3px] bg-muted px-1.5 py-0.5">
              <CalendarDays className="size-3" />
              {dueLabel(p.due_date, p.due_time)}
            </span>
          )}
          {typeof p.priority === "string" && (
            <span className="flex items-center gap-1 rounded-[3px] bg-muted px-1.5 py-0.5">
              <Flag className="size-3" />
              {p.priority}
            </span>
          )}
          {typeof p.repeat === "string" && (
            <span className="flex items-center gap-1 rounded-[3px] bg-muted px-1.5 py-0.5">
              <Repeat className="size-3" />
              {repeatLabel(p)}
            </span>
          )}
          <span className="py-0.5">→ “{parsed.title}”</span>
        </div>
      )}
    </div>
  )
}

export function TaskDetail({ id, onClose }: { id: string; onClose: () => void }) {
  const { data: task } = useEntity(id)
  if (!task) return null
  if (task.type !== "task") return null
  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="gap-0 p-0 sm:max-w-lg" showCloseButton={false} onOpenAutoFocus={(e) => e.preventDefault()}>
        <DialogTitle className="sr-only">{task.title || "Task"}</DialogTitle>
        <TaskDetailBody task={task} onClose={onClose} />
      </DialogContent>
    </Dialog>
  )
}

function TaskDetailBody({ task, onClose }: { task: Entity; onClose: () => void }) {
  const update = useUpdateTask()
  const del = useDeleteTask()
  const p = task.properties as Record<string, unknown>
  const [title, setTitle] = useState(task.title)
  useEffect(() => setTitle(task.title), [task.title])
  const set = (properties: Record<string, unknown>) => update.mutate({ id: task.id, properties })

  return (
    <aside className="flex flex-col">
      <div className="flex h-11 items-center gap-2 border-b px-4 text-xs text-muted-foreground">
        <span>Task</span>
        <div className="ml-auto flex items-center gap-1">
          <button
            title="Delete task"
            onClick={() =>
              del.mutate(task.id, {
                onSuccess: () => {
                  onClose()
                  toast(`Deleted “${task.title}”`, {
                    action: {
                      label: "Undo",
                      onClick: () => restoreDeleted(task.id),
                    },
                  })
                },
              })
            }
            className="rounded-[3px] p-1 hover:bg-accent hover:text-foreground"
          >
            <Trash2 className="size-3.5" />
          </button>
          <button title="Close" onClick={onClose} className="rounded-[3px] p-1 hover:bg-accent hover:text-foreground">
            <X className="size-4" />
          </button>
        </div>
      </div>

      <div className="space-y-5 p-4">
        <div className="flex items-start gap-3">
          <div className="pt-1.5">
            <TaskCheck task={task} />
          </div>
          <textarea
            value={title}
            rows={1}
            onChange={(e) => setTitle(e.target.value)}
            onBlur={() => title.trim() && title !== task.title && update.mutate({ id: task.id, title: title.trim() })}
            onKeyDown={(e) => {
              if (e.key === "Enter") {
                e.preventDefault()
                e.currentTarget.blur()
              }
            }}
            className={cn(
              "field-sizing-content w-full resize-none bg-transparent text-lg font-semibold outline-none",
              isDone(task) && "text-muted-foreground line-through",
            )}
          />
        </div>

        <div className="grid grid-cols-[6rem_1fr] items-center gap-x-3 gap-y-3 text-sm">
          <span className="text-xs text-muted-foreground">Due</span>
          <div className="flex flex-wrap items-center gap-2">
            <input
              type="date"
              value={(p.due_date as string) ?? ""}
              onChange={(e) => set(e.target.value ? { due_date: e.target.value } : { due_date: null, due_time: null, repeat: null })}
              className="h-8 rounded-md border bg-transparent px-2 text-sm"
            />
            {typeof p.due_date === "string" && (
              <input
                type="time"
                value={(p.due_time as string) ?? ""}
                onChange={(e) => set({ due_time: e.target.value || null })}
                title="You're reminded at this time"
                className="h-8 rounded-md border bg-transparent px-2 text-sm"
              />
            )}
            {!p.due_date && (
              <div className="flex gap-1">
                {(
                  [
                    ["Today", new Date()],
                    ["Tomorrow", addDays(new Date(), 1)],
                    ["Next week", nextWeek(new Date())],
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
            {(["", "low", "medium", "high"] as const).map((pr) => (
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
                value={(p.repeat as string) ?? ""}
                onChange={(v) => set({ repeat: v || null })}
                size="sm"
                placeholder="Never"
                emptyIsChoice
                clearLabel="Never"
                aria-label="Repeat"
                options={[
                  { value: "daily", label: "Daily" },
                  { value: "weekly", label: "Weekly" },
                  { value: "monthly", label: "Monthly" },
                  { value: "yearly", label: "Yearly" },
                ]}
              />
            ) : (
              <span className="text-xs text-muted-foreground">Set a due date first</span>
            )}
            {typeof p.repeat === "string" && (
              <>
                <span className="text-xs text-muted-foreground">every</span>
                <input
                  type="number"
                  min={1}
                  max={366}
                  value={(p.repeat_every as number) ?? 1}
                  onChange={(e) => Number(e.target.value) >= 1 && set({ repeat_every: Number(e.target.value) })}
                  className="h-8 w-16 rounded-md border bg-transparent px-2 text-sm"
                />
                <span className="text-xs text-muted-foreground">until</span>
                <input
                  type="date"
                  value={(p.repeat_until as string) ?? ""}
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

        {isDone(task) && typeof p.completed_at === "string" && (
          <p className="text-xs text-muted-foreground">Completed {format(parseISO(p.completed_at), "PPp")}</p>
        )}
      </div>
    </aside>
  )
}
