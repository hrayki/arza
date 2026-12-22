import { answer, received } from "../../../test/server"
import { QueryClient, QueryClientProvider } from "@tanstack/react-query"
import { RouterContextProvider } from "@tanstack/react-router"
import { createRoot, type Root } from "react-dom/client"
import { afterEach, beforeEach, expect, test, vi } from "vitest"
import { page } from "vitest/browser"
import { Toaster } from "@/components/ui/sonner"
import { makeRouter } from "@/router"
import { DaySection, OverdueSection } from "./day-list"
import { useHome } from "./home"

const at = "2026-12-01T12:00:00Z"
const task = (title: string, due_date: string, version = 1) => ({
  id: title,
  type: "task",
  title,
  properties: { due_date },
  version,
  created_at: at,
  updated_at: at,
})
type Task = ReturnType<typeof task>

const { timeZone } = Intl.DateTimeFormat().resolvedOptions()

const home = (date: string, today: Task[], overdue: Task[]) =>
  answer(`GET /api/v1/home?${new URLSearchParams({ tz: timeZone }).toString()}`, {
    date,
    time_zone: timeZone,
    schedule: today.map((item) => ({ item })),
    overdue,
    up_next: [],
    to_read: [],
    notes: [],
    files: [],
    on_this_day: [],
    empty: false,
  })

function Day() {
  const { home } = useHome()
  if (!home) return null
  return (
    <>
      <DaySection plan={home.plan} />
      <OverdueSection late={home.plan.overdue} today={home.plan.day} />
      <Toaster />
    </>
  )
}

let root: Root

function open() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  root.render(
    <QueryClientProvider client={qc}>
      <RouterContextProvider router={makeRouter(qc)}>
        <Day />
      </RouterContextProvider>
    </QueryClientProvider>,
  )
}

beforeEach(() => {
  vi.useFakeTimers({ now: new Date(2026, 11, 22, 23, 59, 30), toFake: ["Date"] })
  root = createRoot(document.body.appendChild(document.createElement("div")))
})

afterEach(() => {
  root.unmount()
  vi.useRealTimers()
})

const today = () => page.getByRole("region", { name: "Today" })

test("a task the server won't move goes back to where it was, with the reason", async () => {
  home("2026-12-22", [task("Water plants", "2026-12-22")], [task("Pay rent", "2026-12-20")])
  open()
  await expect.element(page.getByText("2 days ago")).toBeVisible()

  answer("POST /api/v1/tasks/reschedule", { detail: "the library is being restored" }, 503)
  await page.getByRole("button", { name: "Today", exact: true }).click()
  await expect.element(page.getByText("“Pay rent” wasn't moved")).toBeVisible()
  await expect.element(page.getByText("The library is being restored")).toBeVisible()
  await expect.element(page.getByText("2 days ago")).toBeVisible()
  await expect.element(today().getByText("Pay rent")).not.toBeInTheDocument()

  answer("POST /api/v1/tasks/reschedule", [task("Pay rent", "2026-12-22", 2)])
  home("2026-12-22", [task("Water plants", "2026-12-22"), task("Pay rent", "2026-12-22", 2)], [])
  await page.getByRole("button", { name: "Today", exact: true }).click()
  await expect.element(today().getByText("Pay rent")).toBeVisible()
  await expect.element(page.getByText("Overdue")).not.toBeInTheDocument()

  answer("POST /api/v1/tasks/reschedule", [task("Pay rent", "2026-12-20", 3)])
  home("2026-12-22", [task("Water plants", "2026-12-22")], [task("Pay rent", "2026-12-20", 3)])
  await page.getByRole("button", { name: "Undo" }).click()
  await expect.element(page.getByText("2 days ago")).toBeVisible()
  expect(received("POST /api/v1/tasks/reschedule")).toEqual({ tasks: [{ id: "Pay rent", due_date: "2026-12-20" }] })
})

test("left open over midnight, it asks for the new day", async () => {
  home("2026-12-22", [task("Water plants", "2026-12-22")], [])
  open()
  await expect.element(today().getByText("Water plants")).toBeVisible()

  home("2026-12-23", [task("Buy bulbs", "2026-12-23")], [task("Water plants", "2026-12-22")])
  vi.setSystemTime(new Date(2026, 11, 23, 0, 0, 5))
  document.dispatchEvent(new Event("visibilitychange"))
  await expect.element(page.getByText("Yesterday")).toBeVisible()
  await expect.element(today().getByText("Buy bulbs")).toBeVisible()
})
