import { describe, expect, test } from "vitest"
import type { SeriesView, TitleStatus } from "@/api/schema"
import type { LibraryItem } from "./api"
import { buildShelf, byYearFinished, type ShelfEntry } from "./shelf"

const book = (title: string, status: TitleStatus, more: { year?: number; added?: string; finished?: string } = {}): LibraryItem => ({
  id: title,
  type: "book",
  title,
  properties: { status, finished_on: more.finished },
  metadata: more.year ? { year: more.year } : {},
  updated_at: "2026-01-01T00:00:00Z",
  version: 1,
  created_at: more.added ?? "2026-01-01T00:00:00Z",
  episodes_aired: 0,
  episodes_watched: 0,
})

const series = (title: string, items: LibraryItem[], more: { collapse?: boolean; labels?: string[] } = {}): SeriesView => ({
  series: {
    id: title,
    type: "series",
    title,
    properties: {},
    created_at: "2026-01-01T00:00:00Z",
    updated_at: "2026-01-01T00:00:00Z",
    version: 1,
  },
  kind: "book",
  collapse: more.collapse ?? true,
  items: items.map((item, i) => ({ item, position: i + 1, label: more.labels?.[i] })),
  done: 0,
  total: items.length,
})

const names = (shelf: ShelfEntry[]) => shelf.map((e) => (e.type === "title" ? e.item.title : `[${e.series.view.series.title}]`))

describe("a series that shows as one", () => {
  const colour = book("The Colour of Magic", "done")
  const light = book("The Light Fantastic", "want")
  const rites = book("Equal Rites", "in_progress")
  const dune = book("Dune", "want")
  const items = [colour, light, rites, dune]
  const discworld = series("Discworld", [colour, light, rites], { labels: ["1", "", "Witches 1"] })

  test("stands for its titles, with the one being read and how many are done", () => {
    const [entry, ...rest] = buildShelf(items, [discworld], "all", "title")
    expect(names(rest)).toEqual(["Dune"])
    if (entry.type !== "series") throw new Error("the series isn't on the shelf")
    expect(entry.series.members.map((m) => [m.item.title, m.number])).toEqual([
      ["The Colour of Magic", "#1"],
      ["The Light Fantastic", "#2"],
      ["Equal Rites", "Witches 1"],
    ])
    expect(entry.series.current?.item.title).toBe("Equal Rites")
    expect(entry.series.done).toBe(1)
  })

  test("shows under a status only when one of its titles has it", () => {
    expect(names(buildShelf(items, [discworld], "want", "title"))).toEqual(["[Discworld]", "Dune"])
    expect(names(buildShelf(items, [discworld], "in_progress", "title"))).toEqual(["[Discworld]"])
    expect(names(buildShelf(items, [discworld], "dropped", "title"))).toEqual([])
  })

  test("leaves its titles on their own when it isn't collapsed or only one of them is in the library", () => {
    const open = series("Discworld", [colour, light, rites], { collapse: false })
    expect(names(buildShelf(items, [open], "all", "title"))).toEqual(["Dune", "Equal Rites", "The Colour of Magic", "The Light Fantastic"])
    expect(names(buildShelf([colour, dune], [discworld], "all", "title"))).toEqual(["Dune", "The Colour of Magic"])
  })
})

describe("sorting", () => {
  const one = book("Book 1", "want", { year: 1990, added: "2026-03-01T00:00:00Z" })
  const two = book("Book 2", "done", { year: 2020, added: "2026-01-01T00:00:00Z" })
  const nine = book("Volume 9", "want", { year: 2010, added: "2026-04-01T00:00:00Z" })
  const ten = book("Volume 10", "want", { added: "2026-02-01T00:00:00Z" })
  const items = [ten, two, nine, one]
  const set = series("Set", [one, two])

  test("by name, numbers count as numbers", () => {
    expect(names(buildShelf(items, [set], "all", "title"))).toEqual(["[Set]", "Volume 9", "Volume 10"])
  })

  test("by year, newest first, a series by its newest title and no year last", () => {
    expect(names(buildShelf(items, [set], "all", "year"))).toEqual(["[Set]", "Volume 9", "Volume 10"])
  })

  test("by when it was added, a series by the last title added", () => {
    expect(names(buildShelf(items, [set], "all", "added"))).toEqual(["Volume 9", "[Set]", "Volume 10"])
  })

  test("under a status, a series sorts by the titles that have it", () => {
    expect(names(buildShelf(items, [set], "want", "year"))).toEqual(["Volume 9", "[Set]", "Volume 10"])
  })
})

test("what was finished goes by year, the last one first and those without a day at the end", () => {
  const items = [
    book("Emma", "done", { finished: "2025-12-31" }),
    book("Mort", "done"),
    book("Dune", "want"),
    book("Sourcery", "done", { finished: "2026-02-01" }),
    book("Hogfather", "done", { finished: "2026-05-03" }),
  ]
  expect(byYearFinished(items).map(({ year, items }) => [year, ...items.map((it) => it.title)])).toEqual([
    ["2026", "Hogfather", "Sourcery"],
    ["2025", "Emma"],
    ["", "Mort"],
  ])
})
