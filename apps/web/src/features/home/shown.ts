import type { ArticleEntity, Day, Entity, Home, ScheduleItem, UpNextItem } from "@/api/schema"
import { isDone } from "@/features/tasks/api"

type Titled = UpNextItem["item"]

const at = <T extends Entity>(items: T[], item: T) => items.findIndex((i) => i.id === item.id)

function put<T extends Entity>(items: T[], item: T): T[] {
  const i = at(items, item)
  return i < 0 ? [...items, item] : items.with(i, item)
}

export const withTitle = (list: UpNextItem[], item: Titled): UpNextItem[] => list.map((u) => (u.item.id === item.id ? { ...u, item } : u))

export const withUpNext = (list: UpNextItem[], next: UpNextItem): UpNextItem[] =>
  list.some((u) => u.item.id === next.item.id) ? list.map((u) => (u.item.id === next.item.id ? next : u)) : [next, ...list]

export const withoutUpNext = (list: UpNextItem[], id: string): UpNextItem[] => list.filter((u) => u.item.id !== id)

export function onSchedule(list: ScheduleItem[], item: Entity): ScheduleItem[] {
  if (item.type !== "event" && item.type !== "task") return list
  if (!list.some((s) => s.item.id === item.id)) return item.type === "task" ? [...list, { item, date: item.properties.due_date }] : list
  if (item.type === "event" && item.properties.repeat) return list.map((s) => (s.item.id === item.id ? { ...s, item } : s))
  return list.map((s) => (s.item.id === item.id ? { item } : s))
}

export function onDay(day: Day, item: Entity): Day {
  const schedule = onSchedule(day.schedule, item)
  if (item.type !== "task") return { ...day, schedule }
  const done = day.done.flatMap((task) => (task.id !== item.id ? [task] : isDone(item) ? [item] : []))
  return { ...day, schedule, done }
}

export function withItem(home: Home, item: Entity): Home {
  switch (item.type) {
    case "task": {
      const i = home.schedule.findIndex((s) => s.item.id === item.id)
      if (i >= 0) return { ...home, schedule: home.schedule.with(i, { ...home.schedule[i], item }) }
      if (at(home.overdue, item) >= 0) return { ...home, overdue: put(home.overdue, item) }
      return { ...home, schedule: [...home.schedule, { item }] }
    }
    case "article":
      return { ...home, to_read: put(home.to_read, item) }
    case "movie":
    case "show":
    case "book":
    case "game":
    case "podcast":
      return { ...home, up_next: withTitle(home.up_next, item) }
    default:
      return home
  }
}

const begun = ({ properties }: ArticleEntity) => (properties.status === "in_progress" ? 0 : 1)

const finished = ({ properties: { status } }: Titled) => status === "done" || status === "dropped"

export const toRead = (home: Home): ArticleEntity[] =>
  home.to_read.filter((a) => !finished(a)).sort((a, b) => begun(a) - begun(b) || (a.id < b.id ? 1 : -1))

export const upNext = (list: UpNextItem[]): UpNextItem[] => list.filter((u) => !finished(u.item))

const tall = (rows: number, each: number) => (rows > 0 ? 64 + rows * each : 0)

type Columns = Pick<Home, "up_next" | "to_read" | "notes" | "files"> & {
  plan: { lines: unknown[]; overdue: unknown[]; coming: unknown[] }
}

export function notesGoAside({ plan, up_next, to_read, notes, files }: Columns): boolean {
  const left = tall(Math.min(20, plan.lines.length), 36) + tall(Math.min(5, plan.overdue.length), 36) + tall(plan.coming.length, 48)
  const right = tall(up_next.length, 72) + tall(to_read.length, 52) + tall(files.length, 36)
  const own = tall(notes.length, 36)
  return Math.abs(left - right - own) < Math.abs(left + own - right)
}
