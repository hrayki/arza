import { dehydrate, hydrate, type DehydratedState, type Query, type QueryClient } from "@tanstack/react-query"

// What the main views show is kept in the browser, so opening Arza again draws them at once while they refresh. Only these
// kinds of data are kept, never the locked folder, the account or the server's settings.
const kept = new Set([
  "me",
  "tree",
  "entity",
  "library",
  "series",
  "money",
  "training",
  "body",
  "tasks",
  "calendar",
  "music",
  "photos",
  "notifications",
  "notes",
  "files",
  "file-folders",
])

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

function lockedFolders(qc: QueryClient) {
  const folders = qc.getQueryData(["file-folders"]) as { id: string; parent_id?: string | null; builtin?: string }[] | undefined
  const out = new Set((folders ?? []).filter((f) => f.builtin === "locked").map((f) => f.id))
  for (let grew = true; grew;) {
    grew = false
    for (const f of folders ?? [])
      if (f.parent_id && out.has(f.parent_id) && !out.has(f.id)) {
        out.add(f.id)
        grew = true
      }
  }
  return out
}

function keep(q: Query, locked: Set<string>) {
  const head = q.queryKey[0]
  if (q.state.status !== "success" || q.state.data === undefined || typeof head !== "string" || !kept.has(head)) return false
  if (head === "files" && (q.queryKey[1] === "text" || (q.queryKey.length === 4 && q.queryKey[2]))) return false
  if (head === "entity") {
    const e = q.state.data as { id?: string; parent_id?: string }
    if ((e.parent_id && locked.has(e.parent_id)) || (e.id && locked.has(e.id))) return false
  }
  return true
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
    const user = (qc.getQueryData(["me"]) as { username?: string } | undefined)?.username
    if (!user) return
    const locked = lockedFolders(qc)
    const state = dehydrate(qc, { shouldDehydrateQuery: (q) => keep(q, locked) })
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
