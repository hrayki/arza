import { afterEach, expect, test, vi } from "vitest"
import { reloadForNewVersion } from "./new-version"

afterEach(() => vi.unstubAllGlobals())

function page(server: () => Promise<Response>) {
  const kept = new Map<string, string>()
  const reload = vi.fn()
  vi.stubGlobal("fetch", server)
  vi.stubGlobal("location", { reload })
  vi.stubGlobal("sessionStorage", { getItem: (k: string) => kept.get(k) ?? null, setItem: (k: string, v: string) => kept.set(k, v) })
  return reload
}

test("a page whose files are gone reloads once the new server answers", async () => {
  const reload = page(async () => new Response())
  await reloadForNewVersion()
  await reloadForNewVersion()
  expect(reload).toHaveBeenCalledTimes(1)
})

test("a page doesn't reload into a server that is restarting", async () => {
  const refused = page(() => Promise.reject(new TypeError("Failed to fetch")))
  await reloadForNewVersion()
  expect(refused).not.toHaveBeenCalled()
  const starting = page(async () => new Response(null, { status: 503 }))
  await reloadForNewVersion()
  expect(starting).not.toHaveBeenCalled()
})
