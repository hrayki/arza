import { useQuery } from "@tanstack/react-query"
import { format, parseISO } from "date-fns"
import { CalendarDays, Flag, ListTree, Plus, Repeat, Trash2, X } from "lucide-react"
import { useEffect, useMemo, useState } from "react"
import { toast } from "sonner"
import { api, unwrap, type Entity } from "@/api/client"
import { useEntity } from "@/api/hooks"
import { PageHeader } from "@/components/page"
import { Teach } from "@/components/teach"
import { Button } from "@/components/ui/button"
import { Dialog, DialogContent, DialogTitle } from "@/components/ui/dialog"
import { Select } from "@/components/ui/select"
import { EntityNotes } from "@/features/editor/entity-notes"
import { HistoryButton } from "@/features/history/history-button"
import { cn } from "@/lib/utils"
import {
  dueLabel,
  isDone,
  parseQuickAdd,
  repeatLabel,
  tp,
  useAddTask,
  useDeleteTask,
  useTasks,
  useUpdateTask,
  restoreDeleted,
  ymd,
  type NewTask,
  type TaskItem,
  type TaskView,
} from "./api"
import { TaskCheck, TaskRow } from "./task-row"

const views: { id: TaskView; label: string }[] = [
  { id: "upcoming", label: "Upcoming" },
  { id: "done", label: "Done" },
]

type Row = { task: TaskItem; depth: number }

/** Open tasks in order, each subtask under its parent, grouped by when they're due: overdue, each day, then no date. */
function upcoming(items: TaskItem[], today: string) {
  const byId = new Map(items.map((t) => [t.id, t]))
  const depthOf = (t: TaskItem): number => {
    let d = 0
    let cur = t
    while (cur.parent_id && byId.has(cur.parent_id) && d < 10) {
      cur = byId.get(cur.parent_id)!
      d++
    }
    return d
  }
  const groups = new Map<string, Row[]>()
  let key = ""
  for (const t of items) {
    const depth = depthOf(t)
    if (depth === 0) {
      const due = tp(t).due_date as string | undefined
      key = !due ? "~" : due < today ? "!" : due
    }
    groups.set(key, [...(groups.get(key) ?? []), { task: t, depth }])
  }
  const rank = (k: string) => (k === "!" ? "0" : k === "~" ? "2" : "1" + k)
  return [...groups.entries()].sort(([a], [b]) => (rank(a) < rank(b) ? -1 : rank(a) > rank(b) ? 1 : 0))
}

export function TasksPanel({
  view,
  onView,
  selected,
  onOpen,
  pane,
}: {
  view: TaskView
  onView: (v: TaskView) => void
  selected?: string
  onOpen: (id?: string) => void
  pane?: boolean
}) {
  const { data: open = [], isLoading } = useTasks("open")
  const { data: done = [] } = useTasks("done")
  const today = ymd(new Date())
  const groups = useMemo(() => upcoming(open, today), [open, today])
  const rows: Row[] =
    view === "done"
      ? done.map((t) => ({ task: t, depth: t.parent_id && done.some((d) => d.id === t.parent_id) ? 1 : 0 }))
      : groups.flatMap(([, rs]) => rs)
  const counts = { upcoming: open.filter((t) => !t.parent_id || !open.some((o) => o.id === t.parent_id)).length, done: 0 }

  return (
    <div className="px-4 pt-5 pb-6 max-md:pt-2">
      <PageHeader
        className="mb-3"
        title="Tasks"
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

      {view !== "done" && <QuickAdd compact />}

      <div className="mt-3">
        {isLoading ? null : rows.length === 0 ? (
          <EmptyState view={view} none={open.length === 0 && done.length === 0} />
        ) : view === "upcoming" ? (
          <Grouped groups={groups} today={today} selected={selected} onOpen={onOpen} />
        ) : (
          <div>
            {rows.map((r) => (
              <TaskRow key={r.task.id} task={r.task} depth={r.depth} selected={selected === r.task.id} onOpen={onOpen} />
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
}: {
  groups: [string, Row[]][]
  today: string
  selected?: string
  onOpen: (id: string) => void
}) {
  const tomorrow = ymd(new Date(Date.now() + 86_400_000))
  return (
    <div className="space-y-5">
      {groups.map(([key, rs]) => (
        <div key={key}>
          <h3 className={cn("mb-1 flex items-baseline gap-2 px-2 text-xs font-medium", key === "!" && "text-rose-500")}>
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
          {rs.map((r) => (
            <TaskRow
              key={r.task.id}
              task={r.task}
              depth={r.depth}
              selected={selected === r.task.id}
              onOpen={onOpen}
              showDue={r.depth > 0 || key === "!"}
            />
          ))}
        </div>
      ))}
    </div>
  )
}

function QuickAdd({ parentId, compact }: { parentId?: string; compact?: boolean }) {
  const add = useAddTask()
  const [text, setText] = useState("")
  const parsed = text.trim() ? parseQuickAdd(text) : null
  const submit = () => {
    if (!parsed?.title) return
    const t: NewTask = { ...parsed, parent_id: parentId }
    add.mutate(t, { onSuccess: () => setText("") })
  }
  const p = parsed?.properties ?? {}
  return (
    <div className={cn(compact ? "mt-1" : "mt-4")}>
      <div className="flex items-center gap-2 rounded-md border px-3 focus-within:ring-1 focus-within:ring-ring">
        <Plus className="size-4 shrink-0 text-muted-foreground" />
        <input
          value={text}
          onChange={(e) => setText(e.target.value)}
          onKeyDown={(e) => e.key === "Enter" && submit()}
          placeholder={parentId ? "Add a subtask" : "Add a task, like “Pay rent tomorrow”"}
          className={cn("w-full bg-transparent text-sm outline-none", compact ? "h-8" : "h-10")}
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

const asItem = (e: { id: string; title: string; type: string; properties: unknown; updated_at: string; parent_id?: string }): TaskItem => ({
  ...e,
  properties: e.properties as TaskItem["properties"],
  overdue: false,
  subtasks_total: 0,
  subtasks_done: 0,
})

// A task's details: a pane beside the list on the Tasks page, a pop-up over the calendar.
export function TaskDetail({
  id,
  onClose,
  onOpen,
  popup,
}: {
  id: string
  onClose: () => void
  onOpen: (id?: string) => void
  popup?: boolean
}) {
  const { data: task } = useEntity(id)
  if (!task) return null
  if (task.type !== "task") return null
  if (popup)
    return (
      <Dialog open onOpenChange={(o) => !o && onClose()}>
        <DialogContent className="gap-0 p-0 sm:max-w-lg" showCloseButton={false} onOpenAutoFocus={(e) => e.preventDefault()}>
          <DialogTitle className="sr-only">{task.title || "Task"}</DialogTitle>
          <TaskDetailBody task={task} onClose={onClose} onOpen={onOpen} popup />
        </DialogContent>
      </Dialog>
    )
  return <TaskDetailBody task={task} onClose={onClose} onOpen={onOpen} />
}

function TaskDetailBody({
  task,
  onClose,
  onOpen,
  popup,
}: {
  task: Entity
  onClose: () => void
  onOpen: (id?: string) => void
  popup?: boolean
}) {
  const update = useUpdateTask()
  const del = useDeleteTask()
  const p = task.properties as Record<string, unknown>
  const [title, setTitle] = useState(task.title)
  useEffect(() => setTitle(task.title), [task.title])
  const { data: subtasks = [] } = useQuery({
    queryKey: ["tasks", "children", task.id],
    queryFn: async () =>
      (await unwrap(api.GET("/api/v1/entities", { params: { query: { parent_id: task.id, type: "task", limit: 200 } } }))) ?? [],
  })
  const { data: parent } = useQuery({
    queryKey: ["entity", task.parent_id ?? "none"],
    queryFn: async () => (await unwrap(api.GET("/api/v1/entities/{id}", { params: { path: { id: task.parent_id! } } }))).entity,
    enabled: Boolean(task.parent_id),
  })
  const set = (properties: Record<string, unknown>) => update.mutate({ id: task.id, properties })
  const item = asItem(task)
  const sortedSubs = [...subtasks].sort((a, b) => a.id.localeCompare(b.id))

  return (
    <aside
      className={
        popup
          ? "flex flex-col"
          : "fixed inset-0 z-40 flex flex-col overflow-y-auto border-l bg-background pt-[env(safe-area-inset-top)] md:static md:w-[26rem] md:shrink-0 md:pt-0"
      }
    >
      <div className="flex h-11 items-center gap-2 border-b px-4 text-xs text-muted-foreground">
        {parent ? (
          <button onClick={() => onOpen(parent.id)} className="truncate hover:text-foreground">
            ↑ {parent.title}
          </button>
        ) : (
          <span>Task</span>
        )}
        <div className="ml-auto flex items-center gap-1">
          <HistoryButton entityId={task.id} />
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
            <TaskCheck task={item} />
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
                {[
                  ["Today", 0],
                  ["Tomorrow", 1],
                  ["Next week", 7],
                ].map(([label, days]) => (
                  <button
                    key={label}
                    onClick={() => set({ due_date: ymd(new Date(Date.now() + Number(days) * 86400000)) })}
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
          <h3 className="mb-1 flex items-center gap-1.5 text-xs font-medium text-muted-foreground">
            <ListTree className="size-3.5" />
            Subtasks
            {sortedSubs.length > 0 && (
              <span className="tabular-nums">
                {sortedSubs.filter(isDone).length}/{sortedSubs.length}
              </span>
            )}
          </h3>
          {sortedSubs.map((s) => (
            <TaskRow key={s.id} task={asItem(s)} onOpen={(sid) => onOpen(sid)} />
          ))}
          <QuickAdd parentId={task.id} compact />
        </section>

        <section>
          <h3 className="mb-2 text-xs font-medium text-muted-foreground">Notes</h3>
          <EntityNotes entity={task} placeholder="Details, links ([[ to link anything)…" />
        </section>

        {isDone(task) && typeof p.completed_at === "string" && (
          <p className="text-xs text-muted-foreground">Completed {format(parseISO(p.completed_at), "PPp")}</p>
        )}
        {!popup && (
          <Button variant="ghost" size="sm" className="md:hidden" onClick={onClose}>
            Close
          </Button>
        )}
      </div>
    </aside>
  )
}
