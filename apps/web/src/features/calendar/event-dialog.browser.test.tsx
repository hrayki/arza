import { answer } from "../../../test/server"
import { QueryClient, QueryClientProvider } from "@tanstack/react-query"
import { act } from "react"
import { createRoot, type Root } from "react-dom/client"
import { afterEach, beforeEach, expect, test } from "vitest"
import { page } from "vitest/browser"
import { EventDialog, type EventTarget } from "./event-dialog"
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

  answer("POST /api/v1/entities", event("Dinner"))
  await page.getByRole("button", { name: "Create" }).click()
  await expect.poll(() => closed).toBe(true)
  expect(unfinishedEvents.get()).toEqual({})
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
