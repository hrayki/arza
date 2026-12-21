import { afterEach, describe, expect, test, vi } from "vitest"
import { dueLabel, parseQuickAdd } from "./api"

function at(zone: string, instant: string) {
  vi.stubEnv("TZ", zone)
  vi.useFakeTimers({ now: new Date(instant) })
}

afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllEnvs()
})

describe("typing a task on one line, on a Wednesday morning", () => {
  test.each([
    ["Buy bread", { title: "Buy bread", properties: {} }],
    ["Call mum tomorrow at 5pm", { title: "Call mum", properties: { due_date: "2026-10-22", due_time: "17:00" } }],
    ["Gym on friday 7:15am", { title: "Gym", properties: { due_date: "2026-10-23", due_time: "07:15" } }],
    ["wednesday review", { title: "review", properties: { due_date: "2026-10-28" } }],
    ["Bins next week", { title: "Bins", properties: { due_date: "2026-10-26" } }],
    ["Dentist 2026-12-24 14:30", { title: "Dentist", properties: { due_date: "2026-12-24", due_time: "14:30" } }],
    ["Dinner tonight", { title: "Dinner", properties: { due_date: "2026-10-21", due_time: "20:00" } }],
    ["Dinner tonight at 9pm", { title: "Dinner", properties: { due_date: "2026-10-21", due_time: "21:00" } }],
    ["Lunch 12pm", { title: "Lunch", properties: { due_date: "2026-10-21", due_time: "12:00" } }],
    ["Take pills 12am", { title: "Take pills", properties: { due_date: "2026-10-21", due_time: "00:00" } }],
    ["Pay rent every month", { title: "Pay rent", properties: { repeat: "monthly", due_date: "2026-10-21" } }],
    [
      "Water plants every 2 weeks tomorrow !high",
      { title: "Water plants", properties: { repeat: "weekly", repeat_every: 2, due_date: "2026-10-22", priority: "high" } },
    ],
    ["Ship it !2", { title: "Ship it", properties: { priority: "medium" } }],
    ["Fix the 10:75 bug", { title: "Fix the 10:75 bug", properties: {} }],
    ["Plan the marathon", { title: "Plan the marathon", properties: {} }],
    ["today", { title: "today", properties: { due_date: "2026-10-21" } }],
  ])("%s", (typed, task) => {
    at("Europe/Berlin", "2026-10-21T08:00:00Z")
    expect(parseQuickAdd(typed)).toEqual(task)
  })
})

describe("days are the person's own", () => {
  test.each([
    ["Pacific/Auckland", "2026-06-01T20:00:00Z", "2026-06-02", "2026-06-03"],
    ["Pacific/Honolulu", "2026-06-02T05:00:00Z", "2026-06-01", "2026-06-02"],
    ["America/New_York", "2026-11-01T04:30:00Z", "2026-11-01", "2026-11-02"],
    ["America/New_York", "2026-03-08T04:30:00Z", "2026-03-07", "2026-03-08"],
    ["Europe/Berlin", "2026-12-31T22:59:00Z", "2026-12-31", "2027-01-01"],
  ])("in %s at %s", (zone, instant, today, tomorrow) => {
    at(zone, instant)
    expect(parseQuickAdd("Bins today").properties?.due_date).toBe(today)
    expect(parseQuickAdd("Bins tomorrow").properties?.due_date).toBe(tomorrow)
    expect(dueLabel(today)).toBe("Today")
    expect(dueLabel(tomorrow)).toBe("Tomorrow")
  })
})

test.each([
  ["2026-10-20", undefined, "Yesterday"],
  ["2026-10-18", undefined, "3 days ago"],
  ["2026-10-14", undefined, "Oct 14"],
  ["2026-10-22", "17:00", "Tomorrow 17:00"],
  ["2026-10-26", undefined, "Monday"],
  ["2026-10-28", undefined, "Oct 28"],
  ["2027-01-02", undefined, "Jan 2, 2027"],
])("a task due %s at %s reads %s", (due, time, label) => {
  at("Europe/Berlin", "2026-10-21T21:30:00Z")
  expect(dueLabel(due, time)).toBe(label)
})
