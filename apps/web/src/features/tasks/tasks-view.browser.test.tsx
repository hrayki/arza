import { answer } from "../../../test/server"
import { QueryClient, QueryClientProvider } from "@tanstack/react-query"
import { RouterContextProvider } from "@tanstack/react-router"
import { act } from "react"
import { createRoot, type Root } from "react-dom/client"
import { afterEach, beforeEach, expect, test, vi } from "vitest"
import { page } from "vitest/browser"
import { makeRouter } from "@/router"
import { TasksView } from "./tasks-view"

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
const { timeZone } = Intl.DateTimeFormat().resolvedOptions()

const tasks = (when: string, due: string[]) =>
  answer(`GET /api/v1/tasks?${new URLSearchParams({ when, tz: timeZone, limit: "100", offset: "0" }).toString()}`, {
    tasks: due.map((due_date) => item("task", "Water plants", { due_date })),
    total: due.length,
  })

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
  tasks("overdue", [])
  tasks("planned", ["2026-12-22"])
  tasks("someday", [])
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  await act(async () =>
    root.render(
      <QueryClientProvider client={qc}>
        <RouterContextProvider router={makeRouter(qc)}>
          <TasksView onShow={() => {}} />
        </RouterContextProvider>
      </QueryClientProvider>,
    ),
  )
  await settle()
  await expect.element(page.getByText("Water plants")).toBeVisible()
  reads("Planned Today 22 Dec Water plants")

  tasks("overdue", ["2026-12-22"])
  tasks("planned", [])
  await act(() => vi.advanceTimersByTimeAsync(60_000))
  await settle()
  await expect.element(page.getByText("Overdue")).toBeVisible()
  reads("Overdue 1 Yesterday Water plants Today")
})
