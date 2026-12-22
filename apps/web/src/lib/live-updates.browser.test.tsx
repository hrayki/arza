import { answer } from "../../test/server"
import { QueryClient, QueryClientProvider } from "@tanstack/react-query"
import { RouterContextProvider } from "@tanstack/react-router"
import { act } from "react"
import { createRoot, type Root } from "react-dom/client"
import { afterEach, beforeEach, expect, test, vi } from "vitest"
import { page } from "vitest/browser"
import { Toaster } from "@/components/ui/sonner"
import { makeRouter } from "@/router"
import { useLiveUpdates } from "./live-updates"

class Events {
  static CLOSED = 2
  static current: Events
  static opened = 0
  readyState = 1
  onerror?: () => void
  onmessage?: (e: { data: string }) => void
  onopen?: () => void
  constructor(readonly url: string) {
    Events.current = this
    Events.opened++
  }
  close() {}
}

const seen = [
  ["tree"],
  ["notes", "recent"],
  ["calendar", "2026-10-01", "2026-11-12"],
  ["tasks", "all"],
  ["library", "list", "movie"],
  ["series", "list", "all"],
  ["music"],
  ["files", "", "", "root"],
  ["file-folders"],
  ["photos", "meta"],
  ["entity", "changed"],
  ["entity", "parent"],
  ["entity", "other"],
  ["entity-links", "other"],
  ["search", "x", []],
  ["activity", "recent"],
  ["notifications"],
  ["settings"],
  ["me"],
]

function Listener() {
  useLiveUpdates()
  return <Toaster />
}

let qc: QueryClient
let root: Root

const say = (change: object) => Events.current.onmessage?.({ data: JSON.stringify(change) })

async function refreshed() {
  await act(() => vi.advanceTimersByTimeAsync(300))
  return qc
    .getQueryCache()
    .getAll()
    .filter((q) => q.state.isInvalidated)
    .map((q) => q.queryKey.slice(0, q.queryKey[0] === "entity" ? 2 : 1).join(" "))
}

beforeEach(async () => {
  vi.stubGlobal("IS_REACT_ACT_ENVIRONMENT", true)
  vi.stubGlobal("EventSource", Events)
  vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] })
  qc = new QueryClient()
  for (const key of seen) qc.setQueryData(key, [])
  root = createRoot(document.body.appendChild(document.createElement("div")))
  await act(async () =>
    root.render(
      <QueryClientProvider client={qc}>
        <RouterContextProvider router={makeRouter(qc)}>
          <Listener />
        </RouterContextProvider>
      </QueryClientProvider>,
    ),
  )
  Events.current.onopen?.()
})

afterEach(async () => {
  await act(async () => root.unmount())
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

const always = ["entity changed", "entity-links", "search", "activity"]

test.each([
  ["note", ["tree", "notes"]],
  ["event", ["calendar"]],
  ["task", ["calendar", "tasks"]],
  ["movie", ["library", "series"]],
  ["series", ["library", "series"]],
  ["track", ["music"]],
  ["file", ["music", "files", "file-folders", "photos"]],
])("a changed %s refreshes only the pages that show one", async (type, pages) => {
  say({ type, id: "changed", action: "updated" })
  expect((await refreshed()).sort()).toEqual([...always, ...pages].sort())
})

test("a change inside something refreshes what it is in", async () => {
  say({ type: "episode", id: "changed", parent_id: "parent", action: "updated" })
  expect((await refreshed()).sort()).toEqual([...always, "entity parent", "calendar", "library"].sort())
})

test("a changed setting refreshes only the settings", async () => {
  say({ type: "settings", action: "updated" })
  expect(await refreshed()).toEqual(["settings"])
})

test("a kind this version doesn't know refreshes every list", async () => {
  say({ type: "recipe", id: "changed", action: "created" })
  const lists = ["tree", "notes", "calendar", "tasks", "library", "series", "music", "files", "file-folders", "photos"]
  expect((await refreshed()).sort()).toEqual([...always, ...lists].sort())
})

test("after the connection drops, everything that could have changed meanwhile refreshes", async () => {
  Events.current.onopen?.()
  expect(await refreshed()).not.toContain("me")
  expect(await refreshed()).toEqual(expect.arrayContaining(["entity other", "tasks", "notifications", "settings"]))
})

test("a stream the server refused opens again, and a session it no longer knows ends", async () => {
  const refuse = () => {
    Events.current.readyState = Events.CLOSED
    Events.current.onerror?.()
  }
  qc.setQueryData(["me"], { has_account: true, signed_in: true, username: "dev" })
  const before = Events.opened

  answer("GET /api/v1/auth/status", { has_account: true, signed_in: true, username: "dev" })
  refuse()
  await act(() => vi.advanceTimersByTimeAsync(5000))
  expect(Events.opened).toBe(before + 1)
  expect(qc.getQueryData(["tasks", "all"])).toEqual([])

  answer("GET /api/v1/auth/status", { has_account: true, signed_in: false })
  refuse()
  await vi.waitFor(() => expect(qc.getQueryData(["tasks", "all"])).toBeUndefined())
})

test("a task that comes due shows once, however often the server says so", async () => {
  vi.useRealTimers()
  const due = (id: string, title: string, created_at = new Date().toISOString()) => ({
    id,
    kind: "task_due",
    title,
    body: "Due",
    created_at,
  })
  const old = due("old", "Yesterday's", "2026-01-01T00:00:00Z")
  const plants = due("plants", "Water plants")

  answer("GET /api/v1/notifications", [plants, old])
  say({ type: "notification", id: "plants", action: "created" })
  await expect.element(page.getByText("Water plants")).toBeVisible()

  answer("GET /api/v1/notifications", [due("bins", "Take the bins out"), plants, old])
  say({ type: "notification", id: "plants", action: "created" })
  await expect.element(page.getByText("Take the bins out")).toBeVisible()
  expect(page.getByText("Water plants").elements()).toHaveLength(1)
  expect(page.getByText("Yesterday's").elements()).toHaveLength(0)
})
