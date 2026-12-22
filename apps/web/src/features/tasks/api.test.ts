import { afterEach, expect, test, vi } from "vitest"
import { dueLabel } from "./api"

function at(zone: string, instant: string) {
  vi.stubEnv("TZ", zone)
  vi.useFakeTimers({ now: new Date(instant) })
}

afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllEnvs()
})

test.each([
  ["2026-10-20", undefined, "Yesterday"],
  ["2026-10-18", undefined, "18 October"],
  ["2026-10-14", undefined, "14 October"],
  ["2026-10-22", "17:00", "Tomorrow 17:00"],
  ["2026-10-26", undefined, "Monday"],
  ["2026-10-28", undefined, "28 October"],
  ["2027-01-02", undefined, "2 January 2027"],
])("a task due %s at %s reads %s", (due, time, label) => {
  at("Europe/Berlin", "2026-10-21T21:30:00Z")
  expect(dueLabel(due, time)).toBe(label)
})
