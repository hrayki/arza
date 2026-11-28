import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { addDays, format, isToday, isTomorrow, nextDay, parseISO, differenceInCalendarDays, type Day } from "date-fns"
import { api, unwrap, type EntitySummary } from "@/api/client"
import { keys } from "@/api/hooks"

export type TaskItem = EntitySummary & { overdue: boolean; subtasks_total: number; subtasks_done: number }
export type TaskView = "upcoming" | "done"

export const tp = (t: { properties: unknown }) => t.properties as Record<string, unknown>
export const isDone = (t: { properties: unknown }) => tp(t).done === true

const PAGE = 500

async function allTasks() {
  const seen = new Map<string, EntitySummary>()
  for (let offset = 0; ; offset += PAGE) {
    const page = (await unwrap(api.GET("/api/v1/entities", { params: { query: { type: "task", limit: PAGE, offset } } }))) ?? []
    for (const t of page) if (!seen.has(t.id)) seen.set(t.id, t)
    if (page.length < PAGE) return [...seen.values()]
  }
}

const cmp = (a: string, b: string) => (a < b ? -1 : a > b ? 1 : 0)
const str = (t: EntitySummary, k: string) => {
  const v = tp(t)[k]
  return typeof v === "string" ? v : ""
}
const rank: Record<string, number> = { high: 0, medium: 1, low: 2 }

function arrange(all: EntitySummary[], view: "open" | "done" | "today"): TaskItem[] {
  const today = ymd(new Date())
  const children = new Map<string, EntitySummary[]>()
  const roots: EntitySummary[] = []
  for (const t of all) {
    if (t.parent_id) children.set(t.parent_id, [...(children.get(t.parent_id) ?? []), t])
    else roots.push(t)
  }
  let picked = roots.filter((t) => {
    if (view === "done") return isDone(t)
    const due = str(t, "due_date")
    return !isDone(t) && (view === "open" || (due !== "" && due <= today))
  })
  picked.sort((a, b) => {
    if (view === "done") return cmp(str(b, "completed_at"), str(a, "completed_at"))
    for (const k of ["due_date", "due_time"]) {
      const x = str(a, k),
        y = str(b, k)
      if (x !== y) return !x ? 1 : !y ? -1 : cmp(x, y)
    }
    const pa = rank[str(a, "priority")] ?? 3,
      pb = rank[str(b, "priority")] ?? 3
    if (pa !== pb) return pa - pb
    return new Date(b.updated_at).getTime() - new Date(a.updated_at).getTime()
  })
  if (view === "done") picked = picked.slice(0, 200)
  const out: TaskItem[] = []
  const added = new Set<string>()
  const add = (t: EntitySummary) => {
    if (added.has(t.id)) return
    added.add(t.id)
    const subs = [...(children.get(t.id) ?? [])].sort((a, b) => cmp(a.id, b.id))
    const due = str(t, "due_date")
    out.push({
      ...t,
      overdue: !isDone(t) && due !== "" && due < today,
      subtasks_total: subs.length,
      subtasks_done: subs.filter(isDone).length,
    })
    for (const c of subs) add(c)
  }
  for (const t of picked) add(t)
  return out
}

const pick = {
  open: (all: EntitySummary[]) => arrange(all, "open"),
  done: (all: EntitySummary[]) => arrange(all, "done"),
  today: (all: EntitySummary[]) => arrange(all, "today"),
}

export function useTasks(view: "open" | "done" | "today") {
  return useQuery({
    queryKey: ["tasks", "all"],
    queryFn: allTasks,
    select: pick[view],
  })
}

function useRefreshTasks() {
  const qc = useQueryClient()
  return () => {
    qc.invalidateQueries({ queryKey: ["tasks"] })
    qc.invalidateQueries({ queryKey: ["today"] })
    qc.invalidateQueries({ queryKey: ["entity"] })
    qc.invalidateQueries({ queryKey: ["activity"] })
    qc.invalidateQueries({ queryKey: keys.calendarAll })
  }
}

export async function restoreDeleted(id: string) {
  const done = (await unwrap(api.GET("/api/v1/activity", { params: { query: { entity_id: id, limit: 10 } } }))) ?? []
  const deleted = done.find((a) => a.action === "deleted" && !a.undone_at)
  if (!deleted) throw new Error("Could not undo")
  await unwrap(api.POST("/api/v1/activity/{id}/undo", { params: { path: { id: deleted.id } } }))
}

export function useCompleteTask() {
  const refresh = useRefreshTasks()
  return useMutation({
    mutationFn: ({ id, done }: { id: string; done: boolean }) =>
      unwrap(api.POST("/api/v1/tasks/{id}/complete", { params: { path: { id } }, body: { done } })),
    onSuccess: refresh,
  })
}

export type NewTask = { title: string; properties?: Record<string, unknown>; parent_id?: string }

export function useAddTask() {
  const refresh = useRefreshTasks()
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (t: NewTask) =>
      unwrap(
        api.POST("/api/v1/entities", {
          body: { type: "task", title: t.title, properties: t.properties ?? {}, parent_id: t.parent_id },
        }),
      ),
    onSuccess: (e) => {
      qc.setQueryData(keys.entity(e.id), e)
      refresh()
    },
  })
}

export function useUpdateTask() {
  const refresh = useRefreshTasks()
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, ...body }: { id: string; title?: string; properties?: Record<string, unknown> }) =>
      unwrap(api.PATCH("/api/v1/entities/{id}", { params: { path: { id } }, body })),
    onSuccess: (e) => {
      qc.setQueryData(keys.entity(e.id), e)
      refresh()
    },
  })
}

export function useDeleteTask() {
  const refresh = useRefreshTasks()
  return useMutation({
    mutationFn: (id: string) => unwrap(api.DELETE("/api/v1/entities/{id}", { params: { path: { id } } })),
    onSuccess: refresh,
  })
}

export const ymd = (d: Date) => format(d, "yyyy-MM-dd")

export function dueLabel(due: string, time?: unknown) {
  const d = parseISO(due)
  const diff = differenceInCalendarDays(d, new Date())
  let s: string
  if (isToday(d)) s = "Today"
  else if (isTomorrow(d)) s = "Tomorrow"
  else if (diff === -1) s = "Yesterday"
  else if (diff < -1 && diff > -7) s = `${-diff} days ago`
  else if (diff > 1 && diff < 7) s = format(d, "EEEE")
  else if (d.getFullYear() === new Date().getFullYear()) s = format(d, "MMM d")
  else s = format(d, "MMM d, yyyy")
  return typeof time === "string" && time ? `${s} ${time}` : s
}

export const repeatLabel = (p: Record<string, unknown>) => {
  if (typeof p.repeat !== "string") return ""
  const every = typeof p.repeat_every === "number" ? p.repeat_every : 1
  const unit = { daily: "day", weekly: "week", monthly: "month", yearly: "year" }[p.repeat] ?? p.repeat
  return every === 1 ? `Every ${unit}` : `Every ${every} ${unit}s`
}

const weekdays: Record<string, Day> = {
  sun: 0,
  sunday: 0,
  mon: 1,
  monday: 1,
  tue: 2,
  tues: 2,
  tuesday: 2,
  wed: 3,
  wednesday: 3,
  thu: 4,
  thur: 4,
  thurs: 4,
  thursday: 4,
  fri: 5,
  friday: 5,
  sat: 6,
  saturday: 6,
}

export function parseQuickAdd(input: string): NewTask {
  let text = ` ${input} `
  const props: Record<string, unknown> = {}
  const take = (re: RegExp, fn: (m: RegExpMatchArray) => void) => {
    const m = text.match(re)
    if (m) {
      fn(m)
      text = text.replace(m[0], " ")
    }
  }
  const now = new Date()
  take(/\severy\s+(?:(\d+)\s+)?(day|week|month|year)s?\b/i, (m) => {
    props.repeat = { day: "daily", week: "weekly", month: "monthly", year: "yearly" }[m[2].toLowerCase()]
    if (m[1] && Number(m[1]) > 1) props.repeat_every = Number(m[1])
  })
  take(/\s!(high|medium|low|1|2|3)\b/i, (m) => {
    const v = m[1].toLowerCase()
    props.priority = { "1": "high", "2": "medium", "3": "low" }[v] ?? v
  })
  take(/\s(\d{4}-\d{2}-\d{2})\b/, (m) => (props.due_date = m[1]))
  take(/\s(today|tonight)\b/i, (m) => {
    props.due_date = ymd(now)
    if (m[1].toLowerCase() === "tonight" && !props.due_time) props.due_time = "20:00"
  })
  take(/\s(tomorrow|tmrw)\b/i, () => (props.due_date = ymd(addDays(now, 1))))
  take(/\snext week\b/i, () => (props.due_date = ymd(nextDay(now, 1))))
  take(/\s(?:on\s+)?(sun|mon|tue|tues|wed|thu|thur|thurs|fri|sat)(?:day|nesday|sday|urday)?\b/i, (m) => {
    props.due_date = ymd(nextDay(now, weekdays[m[1].toLowerCase()]))
  })
  take(/\s(?:at\s+)?([01]?\d|2[0-3]):([0-5]\d)\b/, (m) => {
    props.due_time = `${m[1].padStart(2, "0")}:${m[2]}`
    props.due_date ??= ymd(now)
  })
  if (props.repeat && !props.due_date) props.due_date = ymd(now)
  return { title: text.replace(/\s+/g, " ").trim() || input.trim(), properties: props }
}
