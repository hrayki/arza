import { addDays, format, isValid, nextDay, parseISO, startOfWeek, type Day } from "date-fns"
import type { Priority, TaskProperties } from "@/api/schema"
import { WEEK_STARTS_ON } from "@/features/calendar/events"
import { deviceZone } from "@/lib/zone"

export type NewTask = { title: string; properties: TaskProperties }

type Kind = "repeat" | "priority" | "date" | "time"
type Hit = { words: number; says: Partial<Record<Kind, true>>; tell: (into: TaskProperties) => void }

const days = new Map<string, Day>(
  Object.entries({ sunday: 0, monday: 1, tuesday: 2, wednesday: 3, thursday: 4, friday: 5, saturday: 6 } satisfies Record<string, Day>),
)
const shortDays = new Map<string, Day>(
  Object.entries({ sun: 0, mon: 1, tue: 2, tues: 2, wed: 3, thu: 4, thur: 4, thurs: 4, fri: 5, sat: 6 } satisfies Record<string, Day>),
)
const alsoWords = new Set(["sun", "mon", "wed", "sat"])
const notADayAfter = new Set("the a an some more any no my our your his her their in of under i we he she they it who you that".split(" "))
const leaveAfter = new Set("for until till from since before after of to and or & every".split(" "))
const units = new Map<string, TaskProperties["repeat"]>(
  Object.entries({ day: "daily", week: "weekly", month: "monthly", year: "yearly" } satisfies Record<string, TaskProperties["repeat"]>),
)
const priorities = new Map<string, Priority>(
  Object.entries({ "!1": "high", "!2": "medium", "!3": "low", "!high": "high", "!medium": "medium", "!low": "low" } satisfies Record<
    string,
    Priority
  >),
)

const ymd = (d: Date) => format(d, "yyyy-MM-dd")
const dayOf = (word = ""): Day | undefined => days.get(word) ?? shortDays.get(word)
const onOrAfter = (from: Date, day: Day) => nextDay(addDays(from, -1), day)
export const nextWeek = (from: Date) => nextDay(from, WEEK_STARTS_ON)
const inNextWeek = (from: Date, day: Day) => onOrAfter(addDays(startOfWeek(from, { weekStartsOn: WEEK_STARTS_ON }), 7), day)

function repeatAt(words: string[], i: number, now: Date): Hit | undefined {
  if (words[i] !== "every") return undefined
  const count = words[i + 1] === "other" ? 2 : /^\d{1,3}$/.test(words[i + 1] ?? "") ? Number(words[i + 1]) : undefined
  const what = words[i + (count === undefined ? 1 : 2)] ?? ""
  const length = count === undefined ? 2 : 3
  const every = count !== undefined && count > 1 ? { repeat_every: count } : {}
  const repeat = units.get(what.replace(/s$/, ""))
  if (repeat) return { words: length, says: { repeat: true }, tell: (p) => Object.assign(p, { repeat, ...every }) }
  const day = dayOf(what)
  const several = ["and", "or", "&"].includes(words[i + length]) || dayOf(words[i + length]) !== undefined
  if (day === undefined || several) return undefined
  return {
    words: length,
    says: { repeat: true, date: true },
    tell: (p) => Object.assign(p, { repeat: "weekly", ...every, due_date: ymd(onOrAfter(now, day)) }),
  }
}

function dateAt(words: string[], i: number, now: Date): Hit | undefined {
  if (leaveAfter.has(words[i - 1])) return undefined
  let at = i
  if (words[at] === "due") at++
  if (words[at] === "on" || words[at] === "by") at++
  const led = at > i
  const on = (date: Date, words: number, time?: string): Hit => ({
    words: at - i + words,
    says: { date: true },
    tell: (p) => {
      p.due_date = ymd(date)
      if (time) p.due_time ??= time
    },
  })
  const word = words[at] ?? ""
  if (word === "today") return on(now, 1)
  if (word === "tonight") return on(now, 1, "20:00")
  if (word === "tomorrow" || word === "tmrw") return on(addDays(now, 1), 1)
  if (/^\d{4}-\d{2}-\d{2}$/.test(word) && isValid(parseISO(word))) return on(parseISO(word), 1)
  const following = dayOf(words[at + 1])
  if (word === "next" && words[at + 1] === "week") return on(nextWeek(now), 2)
  if (word === "next" && following !== undefined) return on(inNextWeek(now, following), 2)
  if (word === "this" && following !== undefined) return on(onOrAfter(now, following), 2)
  const day = dayOf(word)
  return led && day !== undefined ? on(nextDay(now, day), 1) : undefined
}

function timeAt(words: string[], i: number): Hit | undefined {
  if (leaveAfter.has(words[i - 1])) return undefined
  const led = words[i] === "at" || words[i] === "by" ? 1 : 0
  const word = words[i + led] ?? ""
  const at = (words: number, hour: number, minutes = "00"): Hit => ({
    words: led + words,
    says: { time: true },
    tell: (p) => (p.due_time = `${String(hour).padStart(2, "0")}:${minutes}`),
  })
  const apart = /^[ap]\.?m$/.test(words[i + led + 1] ?? "")
  const half = /^(1[0-2]|0?[1-9])(?::([0-5]\d))?([ap])\.?m$/.exec(apart ? word + words[i + led + 1] : word)
  if (half) return at(apart ? 2 : 1, (Number(half[1]) % 12) + (half[3] === "p" ? 12 : 0), half[2])
  const whole = /^([01]?\d|2[0-3]):([0-5]\d)$/.exec(word)
  return whole ? at(1, Number(whole[1]), whole[2]) : undefined
}

function priorityAt(words: string[], i: number): Hit | undefined {
  const priority = priorities.get(words[i])
  return priority && { words: 1, says: { priority: true }, tell: (p) => (p.priority = priority) }
}

const readers = [repeatAt, priorityAt, dateAt, timeAt]

export function parseQuickAdd(input: string, now = new Date(), day?: string): NewTask {
  const typed = input.trim().split(/\s+/)
  const words = typed.map((w) => w.toLowerCase().replace(/[,.;:!?]+$/, ""))
  const read: (Kind[] | undefined)[] = typed.map(() => undefined)
  const said = new Set<string>()
  const properties: TaskProperties = {}

  const take = (i: number, hit: Hit) => {
    const says = Object.keys(hit.says) as Kind[]
    says.forEach((kind) => said.add(kind))
    read.fill(says, i, i + hit.words)
    hit.tell(properties)
  }

  for (const reader of readers) {
    for (let i = 0; i < words.length; i++) {
      const hit = read[i] ? undefined : reader(words, i, now)
      if (hit && !Object.keys(hit.says).some((kind) => said.has(kind))) take(i, hit)
    }
  }

  for (let i = 0; i < words.length && !said.has("date"); i++) {
    const named = dayOf(words[i])
    if (named === undefined || read[i] || leaveAfter.has(words[i - 1])) continue
    const first = read.slice(0, i).every(Boolean)
    const last = read.slice(i + 1).every(Boolean)
    const besideTime = read[i - 1]?.includes("time") || read[i + 1]?.includes("time")
    const isWord = alsoWords.has(words[i])
    if (besideTime || (first && !isWord) || (last && !(isWord && (first || notADayAfter.has(words[i - 1])))))
      take(i, { words: 1, says: { date: true }, tell: (p) => (p.due_date = ymd(nextDay(now, named))) })
  }

  const passed = properties.due_time !== undefined && properties.due_time <= format(now, "HH:mm")
  if (!properties.due_date) {
    if (day) properties.due_date = day
    else if (properties.due_time || properties.repeat) properties.due_date = ymd(passed ? addDays(now, 1) : now)
  } else if (properties.repeat && passed && properties.due_date === ymd(now))
    properties.due_date = ymd(addDays(now, properties.repeat === "weekly" ? 7 : 1))
  if (properties.due_time) properties.time_zone = deviceZone()

  const title = typed
    .filter((_, i) => !read[i])
    .join(" ")
    .replace(/[\s,;:–-]+$/, "")
  return { title: title || input.trim(), properties }
}
