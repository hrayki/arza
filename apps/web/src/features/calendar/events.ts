import { addDays, differenceInCalendarDays, format, parseISO, startOfDay } from "date-fns"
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

export function layoutDay(events: CalEvent[], day: Date) {
  const dayStart = startOfDay(day).getTime()
  const dayEnd = addDays(startOfDay(day), 1).getTime()
  const items = events
    .map((e) => ({
      e,
      top: Math.max(e.start.getTime(), dayStart),
      bottom: Math.min(Math.max(e.end.getTime(), e.start.getTime() + 20 * 60_000), dayEnd),
    }))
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
  return out.map((o) => ({
    ...o,
    topMin: (o.top - dayStart) / 60_000,
    durationMin: (o.bottom - o.top) / 60_000,
  }))
}
