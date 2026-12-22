export type Row = { key: string; label: string }

export type Offers<R extends Row> = {
  pages: R[]
  commands: R[]
  found: R[]
  article?: R
  task: R
  others: R[]
  lookUps: R[]
}

export type Group<R extends Row> = { heading: string; rows: R[] }

const plain = (s: string) => s.trim().toLowerCase()

export function arrange<R extends Row>(typed: string, dated: boolean, offers: Offers<R>): Group<R>[] {
  const { pages, commands, found, article, task, others, lookUps } = offers
  const asked = plain(typed)
  const words = asked.split(/\s+/)
  const begins = (row: R) => plain(row.label).startsWith(asked) || (asked.length > 1 && plain(row.label).startsWith(`new ${asked}`))
  const holds = (row: R) => !begins(row) && words.every((w) => plain(row.label).includes(w))
  const goTo = { heading: "Go to", rows: pages.filter(begins) }
  const act = { heading: "Actions", rows: commands.filter(begins) }
  const library = { heading: "In your library", rows: found }
  const add = { heading: "Add", rows: dated ? [task, ...others] : [...others.slice(0, 1), task, ...others.slice(1)] }
  const saveFirst = { heading: "Add", rows: article ? [article] : [] }
  const known = found.some((row) => plain(row.label) === asked)
  return [
    saveFirst,
    goTo,
    ...(known ? [library, act, add] : dated ? [act, add, library] : [act, library, add]),
    { heading: "Look up", rows: lookUps },
    { heading: "More", rows: [...pages, ...commands].filter(holds) },
  ].filter((group) => group.rows.length > 0)
}

const address = /^(?:https?:\/\/[^\s/]+\.[^\s]+|www\.[^\s/]+\.[^\s]+|[a-z0-9-]+(?:\.[a-z0-9-]+)*\.[a-z]{2,}\/\S*)$/i

export function linkIn(typed: string): string | undefined {
  const text = typed.trim()
  if (!address.test(text)) return undefined
  const link = /^https?:/i.test(text) ? text : `https://${text}`
  return URL.canParse(link) ? link : undefined
}
