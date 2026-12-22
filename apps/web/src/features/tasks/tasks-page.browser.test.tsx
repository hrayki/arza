import { answer } from "../../../test/server"
import { QueryClient, QueryClientProvider } from "@tanstack/react-query"
import { RouterContextProvider } from "@tanstack/react-router"
import { act } from "react"
import { createRoot, type Root } from "react-dom/client"
import { afterEach, beforeEach, expect, test, vi } from "vitest"
import { page } from "vitest/browser"
import { makeRouter } from "@/router"
import { TasksPanel } from "./tasks-page"

const at = "2026-12-01T12:00:00Z"
const item = (type: string, title: string, properties: object) => ({
  id: title,
  type,
  title,
  properties,
  metadata: {},
  version: 1,
  created_at: at,
  updated_at: at,
})
const allDay = (title: string, day: string) => ({
  date: day,
  item: item("event", title, { all_day: true, start_date: day, end_date: day }),
})

const schedule = (from: string, to: string, entries: object[]) =>
  answer(
    `GET /api/v1/schedule?${new URLSearchParams({ from, to, tz: Intl.DateTimeFormat().resolvedOptions().timeZone }).toString()}`,
    entries,
  )

let root: Root

beforeEach(() => {
  vi.stubGlobal("IS_REACT_ACT_ENVIRONMENT", true)
  vi.useFakeTimers({ now: new Date(2026, 11, 22, 23, 59, 30), toFake: ["Date", "setTimeout", "clearTimeout"] })
  root = createRoot(document.body.appendChild(document.createElement("div")))
})

afterEach(async () => {
  await act(async () => root.unmount())
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

const settle = () => act(() => vi.advanceTimersByTimeAsync(50))
const unspaced = (text: string) => text.replace(/\s+/g, "")
const reads = (text: string) => expect(unspaced(document.body.innerText)).toContain(unspaced(text))

test("a list left open moves on at midnight, and after the computer slept through days", async () => {
  answer("GET /api/v1/tasks?done=false&limit=100&offset=0", {
    tasks: [item("task", "Water plants", { due_date: "2026-12-22" })],
    total: 1,
  })
  schedule("2026-12-22", "2027-01-21", [allDay("Dentist", "2026-12-23")])
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  await act(async () =>
    root.render(
      <QueryClientProvider client={qc}>
        <RouterContextProvider router={makeRouter(qc)}>
          <TasksPanel view="upcoming" onView={() => {}} onOpen={() => {}} onOpenEvent={() => {}} />
        </RouterContextProvider>
      </QueryClientProvider>,
    ),
  )
  await settle()
  await expect.element(page.getByText("Water plants")).toBeVisible()
  reads("Today 22 Dec Water plants Tomorrow 23 Dec Dentist")

  schedule("2026-12-23", "2027-01-22", [allDay("Dentist", "2026-12-23"), allDay("Party", "2027-01-22")])
  await act(() => vi.advanceTimersByTimeAsync(60_000))
  await settle()
  reads("Overdue Water plants Yesterday Today 23 Dec Dentist All day Friday 22 Jan Party")

  schedule("2026-12-30", "2027-01-29", [allDay("Party", "2027-01-22")])
  vi.setSystemTime(new Date(2026, 11, 30, 8))
  await act(async () => void document.dispatchEvent(new Event("visibilitychange")))
  await settle()
  reads("Overdue Water plants Dec 22 Friday 22 Jan Party")
})
