import type { LibraryItem } from "./api"
import type { SeriesView } from "./series-api"

export type Sort = "added" | "title" | "year"

export type Member = { item: LibraryItem; number: string }

export type ShelfSeries = {
  view: SeriesView
  members: Member[]
  matching: Member[]
  current?: Member
  done: number
}

export type ShelfEntry = { type: "title"; item: LibraryItem } | { type: "series"; series: ShelfSeries }

export const statusOf = (it: { properties?: unknown }) => String(((it.properties ?? {}) as Record<string, unknown>).status ?? "")

const finished = (it: LibraryItem) => statusOf(it) === "done" || statusOf(it) === "dropped"

export const underway = (it: LibraryItem) => statusOf(it) === "in_progress" || (it.episodes_watched > 0 && !finished(it))

export function membersOf(view: SeriesView, byId: Map<string, LibraryItem>): Member[] {
  const out: Member[] = []
  for (const e of view.items) {
    const item = byId.get(e.item.id)
    const label = e.label?.trim() || String(out.length + 1)
    if (item) out.push({ item, number: /^\d+$/.test(label) ? `#${label}` : label })
  }
  return out
}

export function currentOf(members: Member[], active: (it: LibraryItem) => boolean = underway) {
  return members.find((m) => active(m.item)) ?? members.find((m) => !finished(m.item))
}

const year = (it: LibraryItem) => {
  const y = ((it.metadata ?? {}) as Record<string, unknown>).year
  return typeof y === "number" ? y : -1
}

function sortKey(e: ShelfEntry, sort: Sort): string | number {
  const items = e.type === "title" ? [e.item] : e.series.matching.map((m) => m.item)
  switch (sort) {
    case "title":
      return e.type === "title" ? e.item.title : e.series.view.series.title
    case "year":
      return Math.max(...items.map(year))
    default:
      return items.reduce((a, it) => (it.created_at > a ? it.created_at : a), "")
  }
}

export function buildShelf(items: LibraryItem[], series: SeriesView[], status: string, sort: Sort): ShelfEntry[] {
  const byId = new Map(items.map((it) => [it.id, it]))
  const matches = (it: LibraryItem) => status === "all" || statusOf(it) === status
  const grouped = new Set<string>()
  const entries: ShelfEntry[] = []
  for (const view of series) {
    if (!view.collapse) continue
    const members = membersOf(view, byId)
    if (members.length < 2) continue
    for (const m of members) grouped.add(m.item.id)
    const matching = members.filter((m) => matches(m.item))
    if (!matching.length) continue
    const done = members.filter((m) => statusOf(m.item) === "done").length
    entries.push({ type: "series", series: { view, members, matching, current: currentOf(members), done } })
  }
  for (const it of items) if (!grouped.has(it.id) && matches(it)) entries.push({ type: "title", item: it })
  const keyed = entries.map((e) => ({ e, k: sortKey(e, sort) }))
  keyed.sort((a, b) =>
    sort === "title"
      ? String(a.k).localeCompare(String(b.k), undefined, { numeric: true })
      : sort === "year"
        ? Number(b.k) - Number(a.k)
        : String(b.k).localeCompare(String(a.k)),
  )
  return keyed.map((x) => x.e)
}

export const seriesOnShelf = (series: SeriesView[], items: LibraryItem[]) => {
  const byId = new Map(items.map((it) => [it.id, it]))
  return new Set(series.filter((s) => s.collapse && membersOf(s, byId).length >= 2).map((s) => s.series.id))
}
