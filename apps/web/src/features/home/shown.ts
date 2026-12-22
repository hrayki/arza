import type { ArticleEntity, Entity, Home, UpNextItem } from "@/api/schema"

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
