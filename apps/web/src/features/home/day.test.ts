import { expect, test } from "vitest"
import examples from "../../../../../testdata/day.json"
import type { Home } from "@/api/schema"
import { planOf } from "./day"

type Written = { type: string; title: string; properties: object; start?: string; end?: string; date?: string }

const item = ({ type, title, properties }: Written) => ({
  id: title,
  type,
  title,
  properties,
  metadata: {},
  version: 1,
  created_at: "",
  updated_at: "",
})

const answer = (day: (typeof examples.days)[number]): Home => {
  const schedule = day.schedule.map(({ start, end, date, ...written }: Written) => ({ item: item(written), start, end, date }))
  return JSON.parse(JSON.stringify({ time_zone: day.zone, schedule, overdue: day.overdue.map(item) }))
}

test.each(examples.days.map((day) => [day.name, day] as const))("%s", (_, day) => {
  const plan = planOf(answer(day), Date.parse(day.now))
  expect(plan.day).toBe(day.day)
  expect(
    plan.lines.map((l) => [l.time, l.item.title, l.until, l.hint || (l.state === "over" || l.state === "late" ? l.state : "")]),
  ).toEqual(day.lines)
  expect(new Set(plan.lines.map((line) => line.key)).size).toBe(plan.lines.length)
  expect(plan.overdue.map((late) => [late.due, late.task.title])).toEqual(day.late)
  expect(plan.coming.map((c) => [c.day, c.time, c.item.title])).toEqual(day.coming)
})
