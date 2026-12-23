import { expect, test } from "vitest"
import type { PhotoItem } from "@/api/schema"
import { anchorAt, layTimeline, lineAt, placeOf } from "./timeline"

const measures = { width: 1000, gap: 4, wanted: 200, heading: 60, label: 28 }

const photo = (id: string, day: string, width = 1500, height = 1000): PhotoItem => ({
  id,
  title: id,
  kind: "image",
  taken_at: `${day}T12:00:00Z`,
  width,
  height,
  thumb: true,
})

const dayOf = (photo: PhotoItem) => photo.taken_at.slice(0, 10)

const may = Array.from({ length: 40 }, (_, i) => photo(`may-${i}`, `2026-05-${String(28 - Math.floor(i / 2)).padStart(2, "0")}`))
const april = [photo("april-0", "2026-04-20"), photo("april-1", "2026-04-02", 800, 1200)]
const months = [
  { month: "2026-05", count: 40 },
  { month: "2026-04", count: 2 },
  { month: "2025-01", count: 500 },
]

const loaded = new Map([
  ["2026-05", may],
  ["2026-04", april],
])

test("days share rows, each named where it begins, and every photo is drawn once", () => {
  const { lines } = layTimeline(months, loaded, measures, dayOf)
  const rows = lines.filter((l) => l.is === "row")
  const cells = rows.flatMap((r) => r.cells)
  expect(cells.map((c) => c.photo.id)).toEqual([...may, ...april].map((p) => p.id))
  expect(cells.filter((c) => c.begins).map((c) => c.begins)).toEqual([
    ...Array.from({ length: 20 }, (_, i) => `2026-05-${String(28 - i).padStart(2, "0")}`),
    "2026-04-20",
    "2026-04-02",
  ])
  expect(rows.filter((r) => r.month === "2026-04")).toHaveLength(1)
  for (const { cells } of rows) expect(Math.round(cells.at(-1)!.left + cells.at(-1)!.width)).toBeLessThanOrEqual(1000)
})

test("lines follow each other without holes, and a place finds its line", () => {
  const { lines, height } = layTimeline(months, loaded, measures, dayOf)
  let end = 0
  for (const line of lines) {
    expect(line.top).toBeCloseTo(end)
    end = line.top + line.height
  }
  expect(height).toBeCloseTo(end)
  for (const at of [0, 3, lines.length - 1]) expect(lineAt(lines, lines[at].top + 1)).toBe(at)
})

test("what is on the screen stays there when a month above it arrives", () => {
  const before = layTimeline(months, new Map([["2026-04", april]]), measures, dayOf)
  const after = layTimeline(months, loaded, measures, dayOf)
  const row = before.lines.find((l) => l.is === "row")!
  const anchor = anchorAt(before, row.top + 30)!
  expect(placeOf(after, anchor)).toBeCloseTo(after.lines.find((l) => l.key === row.key)!.top + 30)
})

test("a place inside a month that was only guessed stays as far into it", () => {
  const before = layTimeline(months, new Map([["2026-04", april]]), measures, dayOf)
  const after = layTimeline(months, loaded, measures, dayOf)
  const waiting = before.lines.find((l) => l.is === "waiting")!
  const place = placeOf(after, anchorAt(before, waiting.top + waiting.height / 2)!)!
  const end = after.months.find((m) => m.month === "2026-04")!.top
  expect(place / end).toBeCloseTo(0.5)
})

test("a month that was emptied and has photos again waits for them", () => {
  const { lines } = layTimeline([{ month: "2026-05", count: 1 }], new Map([["2026-05", []]]), measures, dayOf)
  expect(lines.map((l) => l.is)).toEqual(["month", "waiting"])
})
