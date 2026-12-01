import { addDays, differenceInCalendarDays, format, parseISO, startOfDay } from "date-fns"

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

type Timed = {
  id: string
  title: string
  properties: Record<string, unknown>
  date?: string
  start?: string
  end?: string
  repeat?: string
}

export function toCalEvent(e: Timed): CalEvent | null {
  const p = e.properties
  const recurring = !!e.repeat
  const base = { key: recurring && e.date ? `${e.id}:${e.date}` : e.id, id: e.id, recurring }
  if (p.all_day === true && typeof p.start_date === "string") {
    const first = parseISO(p.start_date)
    const last = typeof p.end_date === "string" ? parseISO(p.end_date) : first
    const start = e.date ? parseISO(e.date) : first
    return {
      ...base,
      title: e.title,
      allDay: true,
      start,
      end: addDays(start, differenceInCalendarDays(last, first) + 1),
      location: p.location as string,
    }
  }
  const from = e.start ?? p.start
  if (typeof from === "string") {
    const start = new Date(from)
    const to = e.end ?? p.end
    const end = typeof to === "string" ? new Date(to) : start
    return { ...base, title: e.title, allDay: false, start, end, location: p.location as string }
  }
  return null
}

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
