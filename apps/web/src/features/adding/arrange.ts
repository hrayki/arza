export type Row = { key: string; label: string; words?: string }

export type Group<R extends Row> = { heading: string; rows: R[]; inRow?: boolean }

export type Offers<R extends Row> = {
  pages: R[]
  commands: R[]
  found: Group<R>[]
  article?: R
  note: R
  task: R
  event: R
  lookUps: R[]
}

const most = 8
const mostOfAPart = 3

export function best<T, Part>(hits: T[], partOf: (hit: T) => Part) {
  const parts = new Map<Part, T[]>()
  for (const hit of hits) parts.set(partOf(hit), [...(parts.get(partOf(hit)) ?? []), hit])
  const few = parts.size === 1 ? most : mostOfAPart
  const shown = new Set(hits.filter((hit) => parts.get(partOf(hit))!.indexOf(hit) < few).slice(0, most))
  return [...parts]
    .map(([part, all]) => ({ part, items: all.filter((hit) => shown.has(hit)), all: all.length }))
    .filter(({ items }) => items.length > 0)
}

const plain = (s: string) => s.trim().toLowerCase()

export function arrange<R extends Row>(typed: string, dated: boolean, offers: Offers<R>): Group<R>[] {
  const { pages, commands, found, article, note, task, event, lookUps } = offers
  const asked = plain(typed)
  const words = asked.split(/\s+/)
  const begins = (row: R) => plain(row.label).startsWith(asked) || (asked.length > 1 && plain(row.label).startsWith(`new ${asked}`))
  const about = (row: R) => plain(`${row.label} ${row.words ?? ""}`).split(/\s+/)
  const holds = (row: R) => !begins(row) && words.every((w) => about(row).some((said) => said.startsWith(w)))
  const goTo = { heading: "Go to", rows: pages.filter(begins) }
  const act = { heading: "Actions", rows: commands.filter(begins) }
  const known = found.some(({ rows }) => rows.some((row) => plain(row.label) === asked))
  const first = { heading: "Add", rows: article ? [article] : dated ? [task] : [] }
  const others = article ? [note, task] : dated ? [note, event] : [note, task, event]
  const nearest = article
    ? [first, goTo, act, ...found]
    : known
      ? [goTo, ...found, act, first]
      : dated
        ? [goTo, act, first, ...found]
        : [goTo, act, ...found]
  return [
    ...nearest,
    { heading: "More", rows: [...pages, ...commands].filter(holds) },
    { heading: first.rows.length > 0 ? "Or add it as" : "Add it as", rows: others, inRow: true },
    { heading: "Look it up as", rows: lookUps, inRow: true },
  ].filter((group) => group.rows.length > 0)
}

const address = /^(?:https?:\/\/[^\s/]+\.[^\s]+|www\.[^\s/]+\.[^\s]+|[a-z0-9-]+(?:\.[a-z0-9-]+)*\.[a-z]{2,}\/\S*)$/i

export function linkIn(typed: string): string | undefined {
  const text = typed.trim()
  if (!address.test(text)) return undefined
  const link = /^https?:/i.test(text) ? text : `https://${text}`
  return URL.canParse(link) ? link : undefined
}
