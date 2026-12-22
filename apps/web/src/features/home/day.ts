import { differenceInCalendarDays, format, parseISO } from "date-fns"
import type { EventEntity, Home, TaskEntity } from "@/api/schema"
import { plusDays, shortDay } from "@/lib/dates"

type LineState = "later" | "next" | "now" | "over" | "late"

export type Line = {
  key: string
  item: EventEntity | TaskEntity
  time: string
  until: string
  state: LineState
  hint: string
}

export type Late = { task: TaskEntity; due: string }

export type Coming = { key: string; item: EventEntity; day: string; time: string }

export type Plan = { day: string; lines: Line[]; overdue: Late[]; coming: Coming[] }

const daysAhead = 7
const mostComing = 5
const hintWithin = 6 * 60

const clocks = new Map<string, Intl.DateTimeFormat>()

function clockIn(zone: string) {
  let clock = clocks.get(zone)
  if (!clock) {
    const parts = { year: "numeric", month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit", hourCycle: "h23" } as const
    clock = new Intl.DateTimeFormat("en-CA", { timeZone: zone, ...parts })
    clocks.set(zone, clock)
  }
  return clock
}

function wall(zone: string, at: Date) {
  const said = Object.fromEntries(
    clockIn(zone)
      .formatToParts(at)
      .map((p) => [p.type, p.value]),
  )
  return { day: `${said.year}-${said.month}-${said.day}`, time: `${said.hour}:${said.minute}` }
}

type Placed<T> = { at: string; it: T }

type Span = { first: string; last: string; time: string; ends: string; start?: number; end?: number }

function spanOf({ item, start, end, date }: Home["schedule"][number], zone: string): Span | undefined {
  if (item.type !== "event") return undefined
  const p = item.properties
  if (p.all_day && p.start_date) {
    const first = date ?? p.start_date
    const days = p.end_date ? differenceInCalendarDays(parseISO(p.end_date), parseISO(p.start_date)) : 0
    return { first, last: plusDays(first, days), time: "", ends: "" }
  }
  const from = start ?? p.start
  if (!from) return undefined
  const [begins, stops] = [new Date(from), new Date(end ?? p.end ?? from)]
  const [a, b] = [wall(zone, begins), wall(zone, stops)]
  const last = b.time === "00:00" && stops > begins ? plusDays(b.day, -1) : b.day
  return { first: a.day, last, time: a.time, ends: b.time, start: begins.getTime(), end: stops.getTime() }
}

function startsIn(minutes: number) {
  if (minutes < 1) return "now"
  if (minutes < 60) return `in ${minutes} min`
  const [hours, rest] = [Math.floor(minutes / 60), minutes % 60]
  return rest ? `in ${hours} h ${rest} min` : `in ${hours} h`
}

function dayName(day: string, today: string) {
  return day === plusDays(today, 1) ? "Tomorrow" : format(parseISO(day), "EEE d")
}

function lateSince(due: string, today: string) {
  const days = differenceInCalendarDays(parseISO(today), parseISO(due))
  if (days === 1) return "Yesterday"
  if (days < 7) return `${days} days ago`
  return format(parseISO(due), due.slice(0, 4) === today.slice(0, 4) ? "d MMM" : "MMM yyyy")
}

function eventLine(entry: Home["schedule"][number], zone: string, day: string, now: number): Placed<Line> | undefined {
  const { item } = entry
  const span = spanOf(entry, zone)
  if (item.type !== "event" || !span || span.first > day || span.last < day) return undefined
  const { first, last, start = 0, end = 0 } = span
  const line = { key: `${item.id} ${first}`, item, until: "", hint: "" }
  if (!span.time || (first < day && last > day)) {
    const until = last > day ? `until ${shortDay(last, parseISO(day))}` : ""
    return { at: "0", it: { ...line, time: "All day", until, state: "later" } }
  }
  const state = end <= now ? "over" : start <= now ? "now" : "later"
  if (first < day) return { at: "1", it: { ...line, time: `until ${span.ends}`, state } }
  const until = end === start ? "" : `until ${last > day ? `${shortDay(last, parseISO(day))}, ` : ""}${span.ends}`
  return { at: `3${span.time}`, it: { ...line, time: span.time, until, state } }
}

function taskLine(item: TaskEntity, clock: string): Placed<Line> {
  const { due_time: time = "", done } = item.properties
  const state = done ? "over" : time && time <= clock ? "late" : "later"
  return { at: time ? `3${time}` : "2", it: { key: item.id, item, time, until: "", state, hint: "" } }
}

const minutesOf = (time: string) => Number(time.slice(0, 2)) * 60 + Number(time.slice(3, 5))

function withNext(lines: Line[], clock: string): Line[] {
  const next = lines.findIndex((l) => l.state === "later" && /^\d/.test(l.time))
  return lines.map((line, i) => {
    if (line.state === "now") return { ...line, hint: "now" }
    if (i !== next) return line
    const wait = minutesOf(line.time) - minutesOf(clock)
    return { ...line, state: "next", hint: wait <= hintWithin ? startsIn(wait) : "" }
  })
}

const byTime = (a: { at: string }, b: { at: string }) => (a.at < b.at ? -1 : a.at > b.at ? 1 : 0)

export function linesOf(schedule: Home["schedule"], zone: string, day: string, now: number): Line[] {
  const { day: today, time } = wall(zone, new Date(now))
  const at = day === today ? now : 0
  const lines = schedule.flatMap((entry) => {
    const { item } = entry
    if (item.type === "task") return item.properties.due_date === day ? [taskLine(item, at ? time : "")] : []
    return eventLine(entry, zone, day, at) ?? []
  })
  const sorted = lines.sort(byTime).map(({ it }) => it)
  return at ? withNext(sorted, time) : sorted
}

export function planOf(home: Pick<Home, "schedule" | "overdue" | "time_zone">, now: number): Plan {
  const zone = home.time_zone
  const { day, time: clock } = wall(zone, new Date(now))

  const tasks = new Map<string, TaskEntity>()
  for (const item of [...home.schedule.map((s) => s.item), ...home.overdue]) if (item.type === "task") tasks.set(item.id, item)

  const lines: Placed<Line>[] = []
  const coming: Placed<Coming>[] = []
  for (const entry of home.schedule) {
    const { item } = entry
    if (item.type !== "event") continue
    const line = eventLine(entry, zone, day, now)
    if (line) {
      lines.push(line)
      continue
    }
    const span = spanOf(entry, zone)
    if (span && span.first > day && span.first <= plusDays(day, daysAhead))
      coming.push({ at: span.first + span.time, it: { key: item.id, item, day: dayName(span.first, day), time: span.time } })
  }
  const overdue: TaskEntity[] = []
  for (const task of tasks.values()) {
    const { due_date: due, done } = task.properties
    if (due === day) lines.push(taskLine(task, clock))
    else if (due && due < day && !done) overdue.push(task)
  }

  const dueAt = ({ properties: p }: TaskEntity) => `${p.due_date} ${p.due_time ?? ""}`
  const seen = new Set(lines.map(({ it }) => it.item.id))
  return {
    day,
    lines: withNext(
      lines.sort(byTime).map(({ it }) => it),
      clock,
    ),
    overdue: overdue
      .sort((a, b) => (dueAt(a) < dueAt(b) ? 1 : dueAt(a) > dueAt(b) ? -1 : 0))
      .map((task) => ({ task, due: lateSince(task.properties.due_date ?? day, day) })),
    coming: coming
      .sort(byTime)
      .map(({ it }) => it)
      .filter(({ item }) => !seen.has(item.id) && seen.add(item.id))
      .slice(0, mostComing),
  }
}
