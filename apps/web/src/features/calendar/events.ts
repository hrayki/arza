import {
  addDays,
  addMinutes,
  addMonths,
  differenceInCalendarDays,
  formatISO,
  isSameDay,
  parseISO,
  startOfDay,
  startOfMonth,
  startOfWeek,
} from "date-fns"
import type { EventEntity, EventProperties, Repeat, ScheduleItem, TaskEntity } from "@/api/schema"
import { ymd } from "@/lib/dates"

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
  event?: EventEntity
  task?: TaskEntity
}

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
  schedule.flatMap(({ item, ...at }) => {
    const shown = item.type === "event" && toCalEvent(item, at)
    return shown ? [{ ...shown, event: item }] : []
  })

export const tasksIn = (schedule: ScheduleItem[]): CalEvent[] =>
  schedule.flatMap(({ item }) => {
    if (item.type !== "task" || !item.properties.due_date) return []
    const { due_date, due_time, repeat } = item.properties
    const start = parseISO(due_time ? `${due_date}T${due_time}` : due_date)
    const end = due_time ? addMinutes(start, 30) : addDays(start, 1)
    return [{ key: `task:${item.id}`, id: item.id, recurring: !!repeat, title: item.title, task: item, allDay: !due_time, start, end }]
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

const allDayFirst = (e: CalEvent) => (!e.allDay ? 2 : e.task ? 1 : 0)

export function sortEvents(a: CalEvent, b: CalEvent) {
  return allDayFirst(a) - allDayFirst(b) || a.start.getTime() - b.start.getTime() || a.title.localeCompare(b.title)
}

export function weeksOf(day: Date): Date[] {
  const first = startOfWeek(startOfMonth(day), { weekStartsOn: WEEK_STARTS_ON })
  const next = addMonths(startOfMonth(day), 1)
  const weeks: Date[] = []
  for (let week = first; week < next; week = addDays(week, 7)) weeks.push(week)
  return weeks
}

const lastDayOf = (e: CalEvent) => (e.end > e.start ? new Date(e.end.getTime() - 1) : e.start)

export const isLong = (e: CalEvent) => !isSameDay(e.start, lastDayOf(e))

const aDay = 24 * 60 * 60_000

export const fillsDays = (e: CalEvent) => e.allDay || e.end.getTime() - e.start.getTime() >= aDay

export type Times = Pick<EventProperties, "start" | "end" | "start_date" | "end_date">

export const minuteOf = (at: Date) => at.getHours() * 60 + at.getMinutes()

export const onClock = (day: Date, minute: number) => new Date(day.getFullYear(), day.getMonth(), day.getDate(), 0, minute)

export function shifted({ properties: p }: Pick<EventEntity, "properties">, days: number, minutes = 0): Times {
  if (p.all_day) {
    const day = (at?: string) => at && ymd(addDays(parseISO(at), days))
    return { start_date: day(p.start_date), end_date: day(p.end_date) }
  }
  if (!p.start) return {}
  const was = parseISO(p.start)
  const start = onClock(addDays(was, days), minuteOf(was) + minutes)
  const end = p.end && formatISO(start.getTime() + parseISO(p.end).getTime() - was.getTime())
  return { start: formatISO(start), end }
}

export type Placed = { e: CalEvent; col: number; span: number; slot: number; before: boolean; after: boolean }

export function layoutWeek(events: CalEvent[], week: Date, fits = Infinity): { placed: Placed[]; hidden: number[] } {
  const laid = events
    .map((e) => ({ e, from: differenceInCalendarDays(e.start, week), to: differenceInCalendarDays(lastDayOf(e), week) }))
    .filter(({ from, to }) => from < 7 && to >= 0)
    .sort((a, b) => Number(isLong(b.e)) - Number(isLong(a.e)) || a.from - b.from || (isLong(a.e) ? b.to - a.to : 0) || sortEvents(a.e, b.e))
  const taken = Array.from({ length: 7 }, () => new Set<number>())
  const all = laid.map(({ e, from, to }) => {
    const [col, last] = [Math.max(0, from), Math.min(6, to)]
    const days = taken.slice(col, last + 1)
    let slot = 0
    while (days.some((day) => day.has(slot))) slot++
    days.forEach((day) => day.add(slot))
    return { e, col, span: last - col + 1, slot, before: from < 0, after: to > 6 }
  })
  const crowded = taken.map((day) => Math.max(-1, ...day) >= fits)
  const hidden = taken.map(() => 0)
  const placed = all.filter(({ col, span, slot }) => {
    const fitsIn = slot < fits - 1 || (slot < fits && !crowded.slice(col, col + span).some(Boolean))
    if (!fitsIn) for (let day = col; day < col + span; day++) hidden[day]++
    return fitsIn
  })
  return { placed, hidden }
}

const DAY = 24 * 60
const SHORTEST = 20

export function layoutDay(events: CalEvent[], day: Date) {
  const dayStart = startOfDay(day)
  const dayEnd = addDays(dayStart, 1)
  const clock = (at: Date) => (at <= dayStart ? 0 : at >= dayEnd ? DAY : minuteOf(at))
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
