import { addDays, differenceInCalendarDays, format, parseISO } from "date-fns"

type When = Date | string

const read = (when: When) => (typeof when === "string" ? parseISO(when) : when)

const inYear = (d: Date, now: Date, without: string) => format(d, d.getFullYear() === now.getFullYear() ? without : `${without} yyyy`)

const near = (d: Date, now: Date) => {
  switch (differenceInCalendarDays(d, now)) {
    case 0:
      return "Today"
    case 1:
      return "Tomorrow"
    case -1:
      return "Yesterday"
  }
}

export const ymd = (when: When) => format(read(when), "yyyy-MM-dd")

export const plusDays = (day: string, days: number) => ymd(addDays(parseISO(day), days))

export const timeOf = (when: When) => format(read(when), "HH:mm")

export const shortDay = (when: When, now = new Date()) => inYear(read(when), now, "d MMM")

export const fullDay = (when: When, now = new Date()) => inYear(read(when), now, "d MMMM")

export function dayName(when: When, now = new Date()) {
  const d = read(when)
  const ahead = differenceInCalendarDays(d, now)
  return near(d, now) ?? (ahead > 0 && ahead < 7 ? format(d, "EEEE") : fullDay(d, now))
}

export function dayInWords(when: When, now = new Date()) {
  const d = read(when)
  return near(d, now) ?? `${format(d, "EEEE")}, ${fullDay(d, now)}`
}

export function daysAgo(when: When, now = new Date()) {
  const d = read(when)
  const days = differenceInCalendarDays(now, d)
  if (days > 1 && days < 7) return `${days} days ago`
  return near(d, now) ?? format(d, d.getFullYear() === now.getFullYear() ? "d MMM" : "MMM yyyy")
}

export function moment(when: When, now = new Date()) {
  const d = read(when)
  const ago = differenceInCalendarDays(now, d)
  return ago === 0 ? timeOf(d) : ago === 1 ? "Yesterday" : shortDay(d, now)
}

export function momentInWords(when: When, now = new Date()) {
  const d = read(when)
  const day = near(d, now)
  return `${day ? day.toLowerCase() : inYear(d, now, "d MMMM")} at ${timeOf(d)}`
}

export function daysInWords(first: Date, last: Date) {
  const same = (part: string) => format(first, part) === format(last, part)
  const from = format(first, same("yyyyMM") ? "d" : same("yyyy") ? "d MMM" : "d MMM yyyy")
  return `${from} – ${format(last, same("yyyyMM") ? "d MMMM yyyy" : "d MMM yyyy")}`
}

export const yearsAgo = (year: number, now: number) => (now - year === 1 ? "A year ago" : `${now - year} years ago`)

export const weekdayAndDay = (when: When) => format(read(when), "EEE d")

export const dayAndMonth = (when: When) => format(read(when), "d MMM")

export const monthName = (month: string) => format(parseISO(`${month}-01`), "MMMM yyyy")
