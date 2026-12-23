import { describe, expect, test, vi, afterEach } from "vitest"
import examples from "../../../../../testdata/quick-add.json"
import { parseQuickAdd } from "./quick-add"

afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllEnvs()
})

type Example = { typed: string; day?: string; title: string }

test.each(examples.examples.map(({ typed, ...rest }: Example) => [typed, rest] as const))("%s", (typed, { day, title, ...properties }) => {
  const task = parseQuickAdd(typed, new Date(examples.now), day)
  const { time_zone, ...read } = task.properties
  expect({ title: task.title, ...read }).toEqual({ title, ...properties })
  expect(time_zone !== undefined).toBe(read.due_time !== undefined)
})

describe("days are the person's own", () => {
  test.each([
    ["Pacific/Auckland", "2026-06-01T20:00:00Z", "2026-06-02", "2026-06-03"],
    ["Pacific/Honolulu", "2026-06-02T05:00:00Z", "2026-06-01", "2026-06-02"],
    ["America/New_York", "2026-11-01T04:30:00Z", "2026-11-01", "2026-11-02"],
    ["America/New_York", "2026-03-08T04:30:00Z", "2026-03-07", "2026-03-08"],
    ["Europe/Berlin", "2026-12-31T22:59:00Z", "2026-12-31", "2027-01-01"],
  ])("in %s at %s", (zone, instant, today, tomorrow) => {
    vi.stubEnv("TZ", zone)
    vi.useFakeTimers({ now: new Date(instant) })
    expect(parseQuickAdd("Bins today").properties.due_date).toBe(today)
    expect(parseQuickAdd("Bins tomorrow").properties.due_date).toBe(tomorrow)
  })
})
