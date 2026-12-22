import { addDays, addMinutes, differenceInCalendarDays, format, parseISO, startOfDay } from "date-fns"
import type { EventEntity, Repeat, ScheduleItem } from "@/api/schema"

export const WEEK_STARTS_ON = 1 as const

export type CalEvent = {
  key: string
  id: string
  recurring: boolean
  title: string
  allDay: boolean
  start: Date
  end: Date
  location?: string
  task?: boolean
}

export const dayKey = (d: Date) => format(d, "yyyy-MM-dd")

type EventLike = Pick<EventEntity, "id" | "title" | "properties">

export function toCalEvent({ id, title, properties: p }: EventLike, at: Omit<ScheduleItem, "item"> = {}): CalEvent | null {
  const recurring = !!p.repeat
  const base = { key: recurring && at.date ? `${id}:${at.date}` : id, id, recurring, title, location: p.location }
  if (p.all_day && p.start_date) {
    const first = parseISO(p.start_date)
    const last = p.end_date ? parseISO(p.end_date) : first
    const start = at.date ? parseISO(at.date) : first
    return { ...base, allDay: true, start, end: addDays(start, differenceInCalendarDays(last, first) + 1) }
  }
  const from = at.start ?? p.start
  if (!from) return null
  return { ...base, allDay: false, start: new Date(from), end: new Date(at.end ?? p.end ?? from) }
}

export const eventsIn = (schedule: ScheduleItem[]) =>
  schedule.flatMap(({ item, ...at }) => (item.type === "event" ? (toCalEvent(item, at) ?? []) : []))

export const tasksIn = (schedule: ScheduleItem[]): CalEvent[] =>
  schedule.flatMap(({ item }) => {
    if (item.type !== "task" || !item.properties.due_date) return []
    const { due_date, due_time, repeat } = item.properties
    const start = parseISO(due_time ? `${due_date}T${due_time}` : due_date)
    const end = due_time ? addMinutes(start, 30) : addDays(start, 1)
    return [{ key: `task:${item.id}`, id: item.id, recurring: !!repeat, title: item.title, task: true, allDay: !due_time, start, end }]
  })

export const REPEATS: { value: Repeat; label: string }[] = [
  { value: "daily", label: "Daily" },
  { value: "weekly", label: "Weekly" },
  { value: "monthly", label: "Monthly" },
  { value: "yearly", label: "Yearly" },
]

export const repeatUnit: Record<Repeat, string> = { daily: "day", weekly: "week", monthly: "month", yearly: "year" }

export function onDay(e: CalEvent, d: Date) {
  const dayStart = startOfDay(d)
  const dayEnd = addDays(dayStart, 1)
  if (e.start.getTime() === e.end.getTime()) return e.start >= dayStart && e.start < dayEnd
  return e.start < dayEnd && e.end > dayStart
}

export function sortEvents(a: CalEvent, b: CalEvent) {
  if (a.allDay !== b.allDay) return a.allDay ? -1 : 1
  return a.start.getTime() - b.start.getTime() || a.title.localeCompare(b.title)
}

export const timeLabel = (d: Date) => format(d, "HH:mm")

const DAY = 24 * 60
const SHORTEST = 20

export function layoutDay(events: CalEvent[], day: Date) {
  const dayStart = startOfDay(day)
  const dayEnd = addDays(dayStart, 1)
  const clock = (at: Date) => (at <= dayStart ? 0 : at >= dayEnd ? DAY : at.getHours() * 60 + at.getMinutes())
  const items = events
    .map((e) => {
      const top = clock(e.start)
      return { e, top, bottom: Math.min(DAY, Math.max(clock(e.end), top + SHORTEST)) }
    })
    .sort((a, b) => a.top - b.top || b.bottom - a.bottom)

  const out: { e: CalEvent; top: number; bottom: number; col: number; cols: number; cluster: number }[] = []
  let cluster: typeof out = []
  let clusterEnd = -Infinity
  let clusters = 0
  const close = () => {
    const cols = Math.max(0, ...cluster.map((c) => c.col)) + 1
    cluster.forEach((c) => {
      c.cols = cols
      c.cluster = clusters
    })
    clusters++
    out.push(...cluster)
    cluster = []
  }
  for (const it of items) {
    if (it.top >= clusterEnd && cluster.length) close()
    const used = new Set(cluster.filter((c) => c.bottom > it.top).map((c) => c.col))
    let col = 0
    while (used.has(col)) col++
    cluster.push({ ...it, col, cols: 1, cluster: 0 })
    clusterEnd = Math.max(clusterEnd, it.bottom)
  }
  if (cluster.length) close()
  return out.map(({ top, bottom, ...o }) => ({ ...o, topMin: top, durationMin: bottom - top }))
}
