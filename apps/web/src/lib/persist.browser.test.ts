import { answer, goOffline } from "../../test/server"
import { QueryClient, type QueryKey } from "@tanstack/react-query"
import { afterEach, beforeEach, expect, test, vi } from "vitest"
import { forgetCache, keepCache, restoreCache } from "./persist"
import { confirmSession } from "./session"

const me = { username: "dev" }

function usedArza(data: [QueryKey, unknown][]) {
  const qc = new QueryClient()
  keepCache(qc)
  for (const [key, value] of data) qc.setQueryData(key, value)
  window.dispatchEvent(new Event("pagehide"))
  return qc
}

async function openedAgain() {
  const qc = new QueryClient()
  const user = await restoreCache(qc)
  return { qc, user, kept: qc.getQueryCache().getAll() }
}

beforeEach(forgetCache)
afterEach(() => {
  vi.useRealTimers()
  goOffline()
})

test("what the main pages showed is there again at once, and marked to be refreshed", async () => {
  usedArza([
    [["me"], me],
    [["home"], { date: "2026-12-22" }],
    [["tasks", "all"], [{ id: "t", title: "Water plants" }]],
    [["library", "list", "book"], [{ id: "b", title: "Dune" }]],
  ])

  const { qc, user, kept } = await openedAgain()
  expect(user).toBe("dev")
  expect(qc.getQueryData(["home"])).toEqual({ date: "2026-12-22" })
  expect(qc.getQueryData(["tasks", "all"])).toEqual([{ id: "t", title: "Water plants" }])
  expect(qc.getQueryData(["library", "list", "book"])).toEqual([{ id: "b", title: "Dune" }])
  expect(kept.map((q) => q.state.isInvalidated)).toEqual([true, true, true, true])
})

test("settings, access, searches and the text of files never stay in the browser", async () => {
  usedArza([
    [["me"], me],
    [["files", "list", "", "", "top", 0], [{ id: "f" }]],
    [["files", "list", "", "", "top", 7], [{ id: "f" }]],
    [["files", "list", "", "tax return", "all", 0], [{ id: "f" }]],
    [["files", "text", "f"], "private words"],
    [["search", "tax", []], [{ id: "f" }]],
    [["settings"], { time_zone: "Europe/Berlin" }],
    [["tokens"], [{ name: "Claude" }]],
    [["account", "sessions"], [{ id: "s" }]],
    [["oauth-grants"], [{ id: "g" }]],
  ])

  const { kept } = await openedAgain()
  expect(kept.map((q) => q.queryKey)).toEqual([["me"], ["files", "list", "", "", "top", 0]])
})

test("nothing is kept before anyone has signed in", async () => {
  usedArza([[["tasks", "all"], [{ id: "t" }]]])
  expect((await openedAgain()).kept).toEqual([])
})

test("what was kept is gone after a week", async () => {
  vi.useFakeTimers({ toFake: ["Date"], now: new Date("2026-03-01T12:00:00Z") })
  usedArza([[["me"], me]])
  expect((await openedAgain()).user).toBe("dev")
  vi.setSystemTime(new Date("2026-03-08T11:00:00Z"))
  expect((await openedAgain()).user).toBe("dev")
  vi.setSystemTime(new Date("2026-03-08T13:00:00Z"))
  expect((await openedAgain()).user).toBeUndefined()
  vi.setSystemTime(new Date("2026-03-01T12:00:00Z"))
  expect((await openedAgain()).user).toBeUndefined()
})

test.each([
  { when: "the session has ended", server: () => answer("GET /api/v1/auth/status", { title: "Unauthorized" }, 401), left: undefined },
  {
    when: "someone else is signed in",
    server: () => answer("GET /api/v1/auth/status", { signed_in: true, username: "guest" }),
    left: undefined,
  },
  { when: "the same person is signed in", server: () => answer("GET /api/v1/auth/status", { signed_in: true, ...me }), left: "dev" },
  { when: "the server can't be reached", server: goOffline, left: "dev" },
])("when $when, what was kept belongs to $left", async ({ server, left }) => {
  usedArza([[["me"], me]])
  const { qc, user } = await openedAgain()
  server()
  await confirmSession(qc, { navigate: async () => {} }, user!)
  expect(qc.getQueryData<{ username: string }>(["me"])?.username).toBe(left)
  expect((await openedAgain()).user).toBe(left)
})
