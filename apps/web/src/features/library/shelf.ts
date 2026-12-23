import type { SeriesView, TitleEntity, TitleStatus } from "@/api/schema"
import type { LibraryItem } from "./api"

export type Sort = "added" | "title" | "year"

type Member = { item: LibraryItem; number: string }

export type ShelfSeries = {
  view: SeriesView
  members: Member[]
  matching: Member[]
  current?: Member
  done: number
}

export type ShelfEntry = { type: "title"; item: LibraryItem } | { type: "series"; series: ShelfSeries }

const statusOf = (it: LibraryItem) => it.properties.status

const finished = (it: LibraryItem) => statusOf(it) === "done" || statusOf(it) === "dropped"

export const underway = (it: LibraryItem) => statusOf(it) === "in_progress" || (it.episodes_watched > 0 && !finished(it))

function membersOf(view: SeriesView, byId: Map<string, LibraryItem>): Member[] {
  const out: Member[] = []
  for (const e of view.items) {
    const item = byId.get(e.item.id)
    const label = e.label?.trim() || String(out.length + 1)
    if (item) out.push({ item, number: /^\d+$/.test(label) ? `#${label}` : label })
  }
  return out
}

function currentOf(members: Member[], active: (it: LibraryItem) => boolean = underway) {
  return members.find((m) => active(m.item)) ?? members.find((m) => !finished(m.item))
}

const year = (it: LibraryItem) => it.metadata.year ?? -1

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

export function buildShelf(items: LibraryItem[], series: SeriesView[], status: TitleStatus | "all", sort: Sort): ShelfEntry[] {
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

export function allSeries(series: SeriesView[], items: LibraryItem[], sort: Sort): ShelfSeries[] {
  const byId = new Map(items.map((it) => [it.id, it]))
  return series
    .map((view) => {
      const members = membersOf(view, byId)
      return {
        view,
        members,
        matching: members,
        current: currentOf(members),
        done: members.filter((m) => statusOf(m.item) === "done").length,
      }
    })
    .map((s) => ({ s, k: sort === "added" ? s.view.series.created_at : s.view.series.title }))
    .sort((a, b) => (sort === "added" ? b.k.localeCompare(a.k) : a.k.localeCompare(b.k, undefined, { numeric: true })))
    .map(({ s }) => s)
}

export function byYearFinished<T extends TitleEntity>(items: T[]) {
  const done = items.filter((it) => it.properties.status === "done")
  const day = (it: T) => it.properties.finished_on ?? ""
  const years = new Map<string, T[]>()
  for (const it of done.sort((a, b) => day(b).localeCompare(day(a)) || b.created_at.localeCompare(a.created_at))) {
    const year = day(it).slice(0, 4)
    years.set(year, [...(years.get(year) ?? []), it])
  }
  return [...years].map(([year, items]) => ({ year, items }))
}
