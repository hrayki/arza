import { afterEach, beforeEach, describe, expect, test, vi } from "vitest"
import type { EventProperties } from "@/api/schema"
import { timeOf, ymd } from "@/lib/dates"
import { layoutDay, layoutWeek, onDay, shifted, sortEvents, toCalEvent, weeksOf, type CalEvent } from "./events"

beforeEach(() => vi.stubEnv("TZ", "Europe/Berlin"))
afterEach(() => vi.unstubAllEnvs())

const shown = (title: string, properties: EventProperties, at?: Parameters<typeof toCalEvent>[1]): CalEvent => {
  const event = toCalEvent({ id: title, title, properties }, at)
  if (!event) throw new Error(`"${title}" isn't shown at all`)
  return event
}

const daysOf = (event: CalEvent, from: string, count: number) => {
  const [y, m, d] = from.split("-").map(Number)
  return Array.from({ length: count }, (_, i) => new Date(y, m - 1, d + i))
    .filter((day) => onDay(event, day))
    .map(ymd)
}

const timed = (title: string, start: string, end: string) => shown(title, { start, end })

describe("a repeating event", () => {
  test("keeps its time of day when the clocks change, and each time is an entry of its own", () => {
    const weekly: EventProperties = { start: "2026-10-19T07:00:00Z", end: "2026-10-19T08:00:00Z", repeat: "weekly" }
    const [before, after] = [
      { date: "2026-10-19", start: "2026-10-19T07:00:00Z", end: "2026-10-19T08:00:00Z" },
      { date: "2026-10-26", start: "2026-10-26T08:00:00Z", end: "2026-10-26T09:00:00Z" },
    ].map((at) => shown("standup", weekly, at))

    expect([before, after].map((e) => [ymd(e.start), timeOf(e.start), timeOf(e.end)])).toEqual([
      ["2026-10-19", "09:00", "10:00"],
      ["2026-10-26", "09:00", "10:00"],
    ])
    expect(before.key).not.toBe(after.key)
    expect([before.id, after.id]).toEqual(["standup", "standup"])
  })

  test("that lasts days fills the same number of days every time", () => {
    const trip: EventProperties = { all_day: true, start_date: "2025-10-24", end_date: "2025-10-26", repeat: "yearly" }
    expect(daysOf(shown("Trip", trip, { date: "2025-10-24" }), "2025-10-20", 10)).toEqual(["2025-10-24", "2025-10-25", "2025-10-26"])
    expect(daysOf(shown("Trip", trip, { date: "2026-10-24" }), "2026-10-20", 10)).toEqual(["2026-10-24", "2026-10-25", "2026-10-26"])
  })
})

describe("the days an event is on", () => {
  test("one that ends at midnight isn't on the next day", () => {
    expect(daysOf(timed("Party", "2026-07-10T18:00:00Z", "2026-07-10T22:00:00Z"), "2026-07-09", 4)).toEqual(["2026-07-10"])
  })

  test("one that runs past midnight is on both days", () => {
    expect(daysOf(timed("Night bus", "2026-07-10T20:00:00Z", "2026-07-11T03:00:00Z"), "2026-07-09", 4)).toEqual([
      "2026-07-10",
      "2026-07-11",
    ])
  })

  test("one with no end is on its day, even at midnight", () => {
    const event = shown("New year", { start: "2026-12-31T23:00:00Z" })
    expect(daysOf(event, "2026-12-30", 4)).toEqual(["2027-01-01"])
  })
})

test("a day lists all-day events first, then by time, then by name", () => {
  const events = [
    timed("Lunch", "2026-07-10T10:00:00Z", "2026-07-10T11:00:00Z"),
    timed("Call", "2026-07-10T10:00:00Z", "2026-07-10T10:30:00Z"),
    timed("Run", "2026-07-10T05:00:00Z", "2026-07-10T06:00:00Z"),
    shown("Holiday", { all_day: true, start_date: "2026-07-10" }),
  ]
  expect(events.sort(sortEvents).map((e) => e.title)).toEqual(["Holiday", "Run", "Call", "Lunch"])
})

test("events that overlap share the width, and the rest of the day keeps all of it", () => {
  const day = layoutDay(
    [
      timed("Long", "2026-07-10T07:00:00Z", "2026-07-10T10:00:00Z"),
      timed("First", "2026-07-10T07:30:00Z", "2026-07-10T08:30:00Z"),
      timed("Second", "2026-07-10T08:30:00Z", "2026-07-10T09:30:00Z"),
      timed("Alone", "2026-07-10T12:00:00Z", "2026-07-10T13:00:00Z"),
      timed("Night", "2026-07-10T21:00:00Z", "2026-07-11T02:00:00Z"),
    ],
    new Date(2026, 6, 10),
  )
  expect(day.map(({ e, col, cols, topMin, durationMin }) => [e.title, col, cols, topMin, durationMin])).toEqual([
    ["Long", 0, 2, 540, 180],
    ["First", 1, 2, 570, 60],
    ["Second", 1, 2, 630, 60],
    ["Alone", 0, 1, 840, 60],
    ["Night", 0, 1, 1380, 60],
  ])
})

test.each([
  ["the night the clocks go forward", new Date(2026, 2, 29), "2026-03-29T07:00:00Z", 9],
  ["the night the clocks go back", new Date(2026, 9, 25), "2026-10-25T08:00:00Z", 9],
])("on %s, nine o'clock is drawn at nine", (_, day, start, hour) => {
  const end = new Date(Date.parse(start) + 60 * 60_000).toISOString()
  expect(layoutDay([timed("Breakfast", start, end)], day).map((l) => [l.topMin, l.durationMin])).toEqual([[hour * 60, 60]])
})

test.each([
  ["to nine on the day the clocks go forward", "2026-03-29T00:30:00+01:00", "2026-03-29T01:30:00+01:00", 0, 510, "2026-03-29 09:00", 60],
  ["to the day the clocks go back", "2026-10-24T09:00:00+02:00", "2026-10-24T10:00:00+02:00", 1, 0, "2026-10-25 09:00", 60],
  ["over the hour that is there twice", "2026-10-23T23:00:00+02:00", "2026-10-24T05:00:00+02:00", 1, 0, "2026-10-24 23:00", 360],
])("an event moved %s starts at the time it was dropped on and lasts as long", (_, start, end, days, minutes, starts, lasts) => {
  const to = shifted({ properties: { start, end } }, days, minutes)
  expect(`${ymd(to.start!)} ${timeOf(to.start!)}`).toBe(starts)
  expect((Date.parse(to.end!) - Date.parse(to.start!)) / 60_000).toBe(lasts)
})

describe("a week of the month", () => {
  const monday = new Date(2026, 6, 6)
  const days = (title: string, start_date: string, end_date = start_date) => shown(title, { all_day: true, start_date, end_date })
  const where = ({ placed }: ReturnType<typeof layoutWeek>) => placed.map((p) => [p.e.title, p.col, p.span, p.slot])

  test("draws a long event once across its days, cut where the week ends", () => {
    const week = layoutWeek(
      [
        timed("Run", "2026-07-08T05:00:00Z", "2026-07-08T06:00:00Z"),
        days("Trip", "2026-07-08", "2026-07-14"),
        days("Fair", "2026-07-01", "2026-07-08"),
      ],
      monday,
    )
    expect(where(week)).toEqual([
      ["Fair", 0, 3, 0],
      ["Trip", 2, 5, 1],
      ["Run", 2, 1, 2],
    ])
    expect(week.placed.map((p) => [p.before, p.after])).toEqual([
      [true, false],
      [false, true],
      [false, false],
    ])
  })

  test("a full day says how many more there are, and never counts what it shows", () => {
    const busy = ["A", "B", "C", "D"].map((title) => days(title, "2026-07-07"))
    const week = layoutWeek([...busy, days("Trip", "2026-07-07", "2026-07-09")], monday, 3)
    expect(week.placed.map((p) => p.e.title)).toEqual(["Trip", "A"])
    expect(week.hidden).toEqual([0, 3, 0, 0, 0, 0, 0])
    expect(layoutWeek(busy.slice(0, 3), monday, 3).hidden).toEqual([0, 0, 0, 0, 0, 0, 0])
  })

  test("a month shows only the weeks it has days in", () => {
    expect(weeksOf(new Date(2027, 1, 10)).map(ymd)).toEqual(["2027-02-01", "2027-02-08", "2027-02-15", "2027-02-22"])
    expect(weeksOf(new Date(2026, 10, 1)).length).toBe(6)
  })
})
