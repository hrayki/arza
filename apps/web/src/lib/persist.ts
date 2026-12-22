import { dehydrate, hydrate, type DehydratedState, type Query, type QueryClient } from "@tanstack/react-query"
import { keys } from "@/api/keys"
import type { AuthStatus } from "@/api/schema"

// What the main views show is kept in the browser, so opening Arza again draws them at once while they refresh. Only these
// kinds of data are kept, never the account or the server's settings.
const kept = new Set<unknown>(
  [
    keys.me,
    keys.tree,
    keys.entities,
    keys.library,
    keys.series,
    keys.tasks,
    keys.calendar,
    keys.music,
    keys.photos,
    keys.notifications,
    keys.notes,
    keys.files,
    keys.folders,
  ].map(([head]) => head),
)

type Saved = { build: string; user: string; at: number; state: DehydratedState }

const build = import.meta.url
const maxAge = 7 * 24 * 60 * 60_000

function store(mode: IDBTransactionMode): Promise<IDBObjectStore> {
  return new Promise((resolve, reject) => {
    const open = indexedDB.open("arza", 1)
    open.onupgradeneeded = () => open.result.createObjectStore("cache")
    open.onerror = () => reject(open.error)
    open.onsuccess = () => resolve(open.result.transaction("cache", mode).objectStore("cache"))
  })
}

function request<T>(r: IDBRequest<T>): Promise<T> {
  return new Promise((resolve, reject) => {
    r.onsuccess = () => resolve(r.result)
    r.onerror = () => reject(r.error)
  })
}

export async function forgetCache() {
  try {
    await request((await store("readwrite")).delete("queries"))
  } catch {
    return
  }
}

function keep(q: Query) {
  const [head, view, words] = q.queryKey
  if (q.state.status !== "success" || q.state.data === undefined || !kept.has(head)) return false
  return !(head === keys.files[0] && (view === "text" || (q.queryKey.length === 4 && words)))
}

/** Draws what was kept, at once, and says whose it was: the caller asks the server whether that person is still signed in. */
export async function restoreCache(qc: QueryClient): Promise<string | undefined> {
  for (const head of kept) qc.setQueryDefaults([head], { gcTime: maxAge })
  try {
    const saved = await request<Saved | undefined>((await store("readonly")).get("queries"))
    if (!saved) return
    if (saved.build !== build || Date.now() - saved.at > maxAge) return void forgetCache()
    hydrate(qc, saved.state)
    for (const q of saved.state.queries) qc.getQueryCache().find({ queryKey: q.queryKey, exact: true })?.invalidate()
    return saved.user
  } catch {
    return
  }
}

/** Keeps the main views' data as it changes, and at once when the page is left. */
export function keepCache(qc: QueryClient) {
  let timer: number | undefined
  const save = async () => {
    window.clearTimeout(timer)
    timer = undefined
    const user = qc.getQueryData<AuthStatus>(keys.me)?.username
    if (!user) return
    const state = dehydrate(qc, { shouldDehydrateQuery: keep })
    try {
      await request((await store("readwrite")).put({ build, user, at: Date.now(), state } satisfies Saved, "queries"))
    } catch {
      return
    }
  }
  qc.getQueryCache().subscribe((e) => {
    if (e.type !== "updated" && e.type !== "removed") return
    window.clearTimeout(timer)
    timer = window.setTimeout(save, 2000)
  })
  const leaving = () => {
    if (timer !== undefined) void save()
  }
  window.addEventListener("pagehide", leaving)
  document.addEventListener("visibilitychange", () => document.visibilityState === "hidden" && leaving())
}
