import { answer } from "../../test/server"
import { QueryClient, QueryClientProvider } from "@tanstack/react-query"
import { RouterContextProvider } from "@tanstack/react-router"
import { act } from "react"
import { createRoot, type Root } from "react-dom/client"
import { afterEach, beforeEach, expect, test, vi } from "vitest"
import { page } from "vitest/browser"
import { Toaster } from "@/components/ui/sonner"
import { keepItem } from "@/api/keys"
import type { Entity } from "@/api/schema"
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
  ["home"],
  ["tree", "folders"],
  ["notes", "recent"],
  ["calendar", "October"],
  ["tasks", "open"],
  ["library", "list", "movie"],
  ["library", "list", "show"],
  ["library", "episodes"],
  ["series", "list"],
  ["music", "library"],
  ["music", "stats"],
  ["files", "top"],
  ["file-folders"],
  ["photos", "meta"],
  ["entity", "changed"],
  ["entity", "parent"],
  ["entity", "other"],
  ["entity-links", "other"],
  ["search", "x"],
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
let router: ReturnType<typeof makeRouter>

const say = (change: object) => Events.current.onmessage?.({ data: JSON.stringify(change) })

async function refreshed() {
  await act(() => vi.advanceTimersByTimeAsync(300))
  return qc
    .getQueryCache()
    .getAll()
    .filter((q) => q.state.isInvalidated)
    .map((q) => q.queryKey.slice(0, 3).join(" "))
}

beforeEach(async () => {
  vi.stubGlobal("IS_REACT_ACT_ENVIRONMENT", true)
  vi.stubGlobal("EventSource", Events)
  vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] })
  qc = new QueryClient()
  for (const key of seen) qc.setQueryData(key, [])
  router = makeRouter(qc)
  root = createRoot(document.body.appendChild(document.createElement("div")))
  await act(async () =>
    root.render(
      <QueryClientProvider client={qc}>
        <RouterContextProvider router={router}>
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

const found = ["entity-links other", "search x", "activity recent"]

test.each([
  ["note", ["home", "tree folders", "notes recent"]],
  ["event", ["home", "calendar October"]],
  ["task", ["home", "calendar October", "tasks open"]],
  ["movie", ["home", "library list movie", "series list"]],
  ["track", ["music library", "music stats"]],
  ["file", ["home", "music library", "music stats", "files top", "file-folders", "photos meta"]],
])("a changed %s refreshes only what shows one", async (type, shown) => {
  say({ type, id: "changed", action: "updated", version: 2 })
  expect((await refreshed()).sort()).toEqual(["entity changed", ...found, ...shown].sort())
})

test("a note whose text changed somewhere else doesn't reload the lists of notes", async () => {
  say({ type: "note", id: "changed", action: "updated", version: 2, fields: ["body"] })
  expect((await refreshed()).sort()).toEqual(["entity changed", "home", "notes recent", ...found].sort())
})

test("a change made here isn't fetched again when the server tells of it, and a later one from elsewhere is", async () => {
  const note = { id: "changed", type: "note", version: 2, title: "Plan" } as Entity
  keepItem(qc, note)
  say({ type: "note", id: "changed", action: "updated", version: 2, fields: ["title"] })
  expect(await refreshed()).toEqual([])
  say({ type: "note", id: "changed", action: "updated", version: 3, fields: ["title"] })
  expect(await refreshed()).toContain("entity changed")
})

test("a change inside something refreshes what it is in", async () => {
  say({ type: "episode", id: "changed", parent_id: "parent", action: "updated" })
  expect((await refreshed()).sort()).toEqual(
    ["activity recent", "entity changed", "entity parent", "home", "library list show", "library episodes", "series list"].sort(),
  )
})

test("a kind this version doesn't know refreshes every list", async () => {
  say({ type: "recipe", id: "changed", action: "created" })
  const stay = ["entity parent", "entity other", "notifications", "settings", "me"]
  expect((await refreshed()).sort()).toEqual(
    seen
      .map((key) => key.join(" "))
      .filter((key) => !stay.includes(key))
      .sort(),
  )
})

test("after the connection drops, everything that could have changed meanwhile refreshes", async () => {
  Events.current.onopen?.()
  expect(await refreshed()).not.toContain("me")
  expect(await refreshed()).toEqual(expect.arrayContaining(["entity other", "tasks open", "notifications", "settings"]))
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
  expect(qc.getQueryData(["tasks", "open"])).toEqual([])

  const go = vi.spyOn(router, "navigate").mockResolvedValue()
  answer("GET /api/v1/auth/status", { has_account: true, signed_in: false })
  refuse()
  await vi.waitFor(() => expect(go).toHaveBeenCalledWith(expect.objectContaining({ to: "/login" })))
  expect(qc.getQueryData(["me"])).toBeUndefined()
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
