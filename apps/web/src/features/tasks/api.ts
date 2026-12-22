import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { addDays, format, isToday, isTomorrow, nextDay, parseISO, differenceInCalendarDays, type Day } from "date-fns"
import { api, unwrap } from "@/api/client"
import { listAll } from "@/api/items"
import { keys, refresh } from "@/api/keys"
import type { Priority, TaskEntity, TaskProperties } from "@/api/schema"
import { repeatUnit, WEEK_STARTS_ON } from "@/features/calendar/events"

export type TaskItem = TaskEntity & { overdue: boolean }
export type TaskView = "upcoming" | "done"

export const isDone = (t: Pick<TaskEntity, "properties">) => t.properties.done === true

const cmp = (a: string, b: string) => (a < b ? -1 : a > b ? 1 : 0)
const emptyLast = (a: string, b: string) => (a === b ? 0 : !a ? 1 : !b ? -1 : cmp(a, b))
const rank: Record<Priority, number> = { high: 0, medium: 1, low: 2 }
const urgency = ({ properties: { priority } }: TaskEntity) => (priority ? rank[priority] : 3)

function arrangeOpen(all: TaskEntity[]): TaskItem[] {
  const today = ymd(new Date())
  return all
    .filter((t) => !isDone(t))
    .sort(
      (a, b) =>
        emptyLast(a.properties.due_date ?? "", b.properties.due_date ?? "") ||
        emptyLast(a.properties.due_time ?? "", b.properties.due_time ?? "") ||
        urgency(a) - urgency(b) ||
        Date.parse(b.updated_at) - Date.parse(a.updated_at),
    )
    .map((t) => ({ ...t, overdue: !!t.properties.due_date && t.properties.due_date < today }))
}

const arrangeDone = (all: TaskEntity[]): TaskItem[] =>
  all
    .filter(isDone)
    .sort((a, b) => cmp(b.properties.completed_at ?? "", a.properties.completed_at ?? ""))
    .slice(0, 200)
    .map((t) => ({ ...t, overdue: false }))

export function useTasks(view: "open" | "done") {
  return useQuery({
    queryKey: [...keys.tasks, "all"],
    queryFn: () => listAll(["task"]),
    select: view === "open" ? arrangeOpen : arrangeDone,
  })
}

export function useCompleteTask() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, done, due }: { id: string; done: boolean; due?: string }) =>
      unwrap(api.POST("/api/v1/tasks/{id}/complete", { params: { path: { id } }, body: { done, due_date: due } })),
    onSuccess: (task) => {
      qc.setQueryData(keys.entity(task.id), task)
      refresh(qc, "task")
    },
  })
}

export type NewTask = { title: string; properties: TaskProperties }

export const ymd = (d: Date) => format(d, "yyyy-MM-dd")

export const nextWeek = (from: Date) => nextDay(from, WEEK_STARTS_ON)

export function dueLabel(due: string, time?: string) {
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
  return time ? `${s} ${time}` : s
}

export const repeatLabel = ({ repeat, repeat_every: every = 1 }: TaskProperties) => {
  if (!repeat) return ""
  return every === 1 ? `Every ${repeatUnit[repeat]}` : `Every ${every} ${repeatUnit[repeat]}s`
}

const repeatEach: Record<string, TaskProperties["repeat"]> = { day: "daily", week: "weekly", month: "monthly", year: "yearly" }
const priorities: Record<string, Priority> = { "1": "high", "2": "medium", "3": "low", high: "high", medium: "medium", low: "low" }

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
  const props: TaskProperties = {}
  const take = (re: RegExp, fn: (m: RegExpMatchArray) => void) => {
    const m = text.match(re)
    if (m) {
      fn(m)
      text = text.replace(m[0], " ")
    }
  }
  const now = new Date()
  take(/\severy\s+(?:(\d+)\s+)?(day|week|month|year)s?\b/i, (m) => {
    props.repeat = repeatEach[m[2].toLowerCase()]
    if (m[1] && Number(m[1]) > 1) props.repeat_every = Number(m[1])
  })
  take(/\s!(high|medium|low|1|2|3)\b/i, (m) => {
    props.priority = priorities[m[1].toLowerCase()]
  })
  take(/\s(\d{4}-\d{2}-\d{2})\b/, (m) => (props.due_date = m[1]))
  take(/\s(today|tonight)\b/i, (m) => {
    props.due_date = ymd(now)
    if (m[1].toLowerCase() === "tonight" && !props.due_time) props.due_time = "20:00"
  })
  take(/\s(tomorrow|tmrw)\b/i, () => (props.due_date = ymd(addDays(now, 1))))
  take(/\snext week\b/i, () => (props.due_date = ymd(nextWeek(now))))
  take(/\s(?:on\s+)?(sun|mon|tue|tues|wed|thu|thur|thurs|fri|sat)(?:day|nesday|sday|urday)?\b/i, (m) => {
    props.due_date = ymd(nextDay(now, weekdays[m[1].toLowerCase()]))
  })
  take(/\s(?:at\s+)?(1[0-2]|0?[1-9])(?::([0-5]\d))?\s*([ap])\.?m\.?(?!\w)/i, (m) => {
    const hour = (Number(m[1]) % 12) + (m[3].toLowerCase() === "p" ? 12 : 0)
    props.due_time = `${String(hour).padStart(2, "0")}:${m[2] ?? "00"}`
  })
  take(/\s(?:at\s+)?([01]?\d|2[0-3]):([0-5]\d)\b/, (m) => (props.due_time = `${m[1].padStart(2, "0")}:${m[2]}`))
  if (props.due_time) props.due_date ??= ymd(now)
  if (props.repeat && !props.due_date) props.due_date = ymd(now)
  return { title: text.replace(/\s+/g, " ").trim() || input.trim(), properties: props }
}
