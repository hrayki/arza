import { answer, received } from "../../../test/server"
import { QueryClient, QueryClientProvider } from "@tanstack/react-query"
import { act } from "react"
import { createRoot, type Root } from "react-dom/client"
import { afterEach, beforeEach, expect, test } from "vitest"
import { page } from "vitest/browser"
import { EventDialog, targetOf, type EventTarget } from "./event-dialog"
import { unfinishedEvents } from "./unfinished"

const at = "2026-03-01T12:00:00Z"
const event = (title: string, more = {}) => ({
  id: "01a29cb8-d029-75ed-bf75-dc20577b6584",
  type: "event",
  title,
  body: "",
  properties: { all_day: true, start_date: "2026-03-02", end_date: "2026-03-02", ...more },
  metadata: {},
  version: 1,
  created_at: at,
  updated_at: at,
})

let root: Root
let closed: boolean

function show(target: EventTarget) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return act(async () =>
    root.render(
      <QueryClientProvider client={qc}>
        <EventDialog target={target} onClose={() => (closed = true)} />
      </QueryClientProvider>,
    ),
  )
}

beforeEach(() => {
  closed = false
  root = createRoot(document.body.appendChild(document.createElement("div")))
})

afterEach(() => act(async () => root.unmount()))

test("an event the server didn't take stays in the form and in the browser until it does", async () => {
  answer("POST /api/v1/entities", { detail: "The server isn't ready yet" }, 503)
  await show({ kind: "new", day: new Date(2026, 2, 2) })
  await page.getByRole("textbox", { name: "Title" }).fill("Dinner")
  await page.getByRole("button", { name: "Create" }).click()
  await expect.element(page.getByRole("alert")).toHaveTextContent("Not saved: The server isn't ready yet")
  expect(closed).toBe(false)
  expect(Object.values(unfinishedEvents.get()).map(({ form }) => form.title)).toEqual(["Dinner"])

  answer("POST /api/v1/entities", event("Dinner", { remind_minutes_before: 0 }))
  await page.getByRole("button", { name: "Create" }).click()
  await expect.poll(() => closed).toBe(true)
  expect(unfinishedEvents.get()).toEqual({})
})

test("what changed after a Create whose answer got lost is saved too", async () => {
  const { id } = event("Dinner")
  answer("POST /api/v1/entities", event("Dinner", { remind_minutes_before: 0 }))
  answer(`PATCH /api/v1/entities/${id}`, event("Dinner with Ada"))
  await show({ kind: "new", day: new Date(2026, 2, 2) })
  await page.getByRole("textbox", { name: "Title" }).fill("Dinner with Ada")
  await page.getByRole("textbox", { name: "Location" }).fill("Main street")
  await page.getByRole("button", { name: "Create" }).click()
  await expect.poll(() => closed).toBe(true)
  expect(received(`PATCH /api/v1/entities/${id}`)).toEqual({ title: "Dinner with Ada", properties: { location: "Main street" } })
})

test("a space after a title, which the server trims, isn't something to save", async () => {
  const { id } = event("Dentist")
  answer(`GET /api/v1/entities/${id}`, { entity: event("Dentist"), relations: [] })
  await show({ kind: "edit", id })
  await page.getByRole("textbox", { name: "Title" }).fill("Dentist ")
  expect(unfinishedEvents.get()).toEqual({})
  await page.getByRole("textbox", { name: "Title" }).fill("Dentist at last ")
  expect(Object.keys(unfinishedEvents.get())).toEqual([id])
  answer(`PATCH /api/v1/entities/${id}`, event("Dentist at last"))
  await page.getByRole("button", { name: "Save" }).click()
  await expect.poll(() => closed).toBe(true)
  expect(received(`PATCH /api/v1/entities/${id}`)).toEqual({ title: "Dentist at last" })
})

test("an event cut off while it was changed keeps what was typed and what changed elsewhere", async () => {
  const { id } = event("Dentist")
  answer(`GET /api/v1/entities/${id}`, { entity: event("Dentist"), relations: [] })
  await show({ kind: "edit", id })
  await page.getByRole("textbox", { name: "Title" }).fill("Dentist at last")
  await act(async () => root.unmount())

  root = createRoot(document.body.appendChild(document.createElement("div")))
  answer(`GET /api/v1/entities/${id}`, { entity: event("Dentist", { location: "Main street" }), relations: [] })
  await show({ kind: "edit", id })
  await expect.element(page.getByRole("textbox", { name: "Title" })).toHaveValue("Dentist at last")
  await expect.element(page.getByRole("textbox", { name: "Location" })).toHaveValue("Main street")
})

const reminder = () => page.getByRole("combobox", { name: "Reminder" })
const allDay = () => page.getByRole("switch", { name: "All day" })
const pick = async (name: string) => {
  await reminder().click()
  await page.getByRole("option", { name, exact: true }).click()
}

test("a new event reminds, the all-day switch moves the usual time to the morning, and a choice stays", async () => {
  answer("POST /api/v1/entities", event("", { remind_minutes_before: 0 }))
  await show({ kind: "new", day: new Date(2026, 2, 2), start: new Date(2026, 2, 2, 19) })
  await expect.element(reminder()).toHaveTextContent("30 minutes before")
  await allDay().click()
  await expect.element(reminder()).toHaveTextContent("On the day at 09:00")
  await allDay().click()
  await expect.element(reminder()).toHaveTextContent("30 minutes before")
  await pick("At the start")
  await allDay().click()
  await expect.element(reminder()).toHaveTextContent("On the day at 09:00")
  await page.getByRole("button", { name: "Create" }).click()
  await expect.poll(() => closed).toBe(true)
  expect(received("POST /api/v1/entities")).toMatchObject({ properties: { all_day: true, remind_minutes_before: 0 } })
})

test("an event without a reminder is saved without one", async () => {
  const { id } = event("Dentist")
  answer(`GET /api/v1/entities/${id}`, { entity: event("Dentist"), relations: [] })
  answer(`PATCH /api/v1/entities/${id}`, event("Dentist at last"))
  await show({ kind: "edit", id })
  await expect.element(reminder()).toHaveTextContent("No reminder")
  await allDay().click()
  await expect.element(reminder()).toHaveTextContent("No reminder")
  await allDay().click()
  await page.getByRole("textbox", { name: "Title" }).fill("Dentist at last")
  await page.getByRole("button", { name: "Save" }).click()
  await expect.poll(() => closed).toBe(true)
  expect(received(`PATCH /api/v1/entities/${id}`)).toEqual({ title: "Dentist at last" })
})

test("a time an AI client set is offered as it is, and taking the reminder away says so to the server", async () => {
  const { id } = event("Dentist")
  answer(`GET /api/v1/entities/${id}`, { entity: event("Dentist", { remind_minutes_before: 4320 }), relations: [] })
  answer(`PATCH /api/v1/entities/${id}`, event("Dentist"))
  await show({ kind: "edit", id })
  await expect.element(reminder()).toHaveTextContent("3 days before")
  await pick("The day before at 09:00")
  await pick("3 days before")
  await pick("No reminder")
  await page.getByRole("button", { name: "Save" }).click()
  await expect.poll(() => closed).toBe(true)
  expect(received(`PATCH /api/v1/entities/${id}`)).toEqual({ properties: { remind_minutes_before: null } })
})

test("a form kept from before events had reminders still opens", async () => {
  await show({ kind: "new", day: new Date(2026, 2, 2), start: new Date(2026, 2, 2, 19) })
  await page.getByRole("textbox", { name: "Title" }).fill("Dinner")
  await act(async () => root.unmount())
  const [[key, kept]] = Object.entries(unfinishedEvents.get())
  Reflect.deleteProperty(kept.before, "remind")
  Reflect.deleteProperty(kept.form, "remind")
  unfinishedEvents.put(key, kept)

  root = createRoot(document.body.appendChild(document.createElement("div")))
  await show(targetOf(key, unfinishedEvents.get()[key]))
  await expect.element(page.getByRole("textbox", { name: "Title" })).toHaveValue("Dinner")
  await expect.element(reminder()).toHaveTextContent("30 minutes before")
  unfinishedEvents.drop(key)
})
