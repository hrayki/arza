import { useQueryClient, type QueryClient } from "@tanstack/react-query"
import { useRouter, useRouterState, type AnyRouter } from "@tanstack/react-router"
import { COLLECTIONS } from "@/features/people/kinds"
import { KINDS } from "@/features/library/kinds"

const visitedKey = "arza.visited"
const visited = new Map<number, string>(readVisited())

function readVisited(): [number, string][] {
  try {
    return JSON.parse(sessionStorage.getItem(visitedKey) ?? "[]")
  } catch {
    return []
  }
}

export function trackHistory(router: AnyRouter) {
  const note = () => {
    visited.set(router.state.location.state.__TSR_index, router.state.location.href)
    try {
      sessionStorage.setItem(visitedKey, JSON.stringify([...visited].slice(-200)))
    } catch {
      return
    }
  }
  note()
  router.subscribe("onResolved", note)
}

const sections: Record<string, string> = {
  "/": "Home",
  "/today": "Today",
  "/chat": "Chat",
  "/calendar": "Calendar",
  "/notes": "Notes",
  "/files": "Files",
  "/photos": "Photos",
  "/music": "Music",
  "/approvals": "Approvals",
  "/agents": "Agents",
  "/trash": "Trash",
  "/shared": "Shared with me",
  "/household": "Household",
  "/series": "Series",
  "/health": "Health",
  "/food": "Food",
  "/money": "Money",
  "/review": "Your year",
  "/settings": "Settings",
  ...Object.fromEntries(Object.values(KINDS).map((k) => [k.path, k.plural])),
  ...Object.fromEntries(Object.values(COLLECTIONS).flatMap((k) => (k.path === "/health" ? [] : [[k.path, k.plural]]))),
}

const idPattern = /[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/i

function titleIn(data: unknown, id: string, depth = 0): string | undefined {
  if (!data || typeof data !== "object" || depth > 4) return undefined
  if (Array.isArray(data)) {
    for (const x of data) {
      const t = titleIn(x, id, depth + 1)
      if (t) return t
    }
    return undefined
  }
  const o = data as Record<string, unknown>
  if (o.id === id && typeof o.title === "string" && o.title) return o.title
  for (const v of Object.values(o)) {
    if (v && typeof v === "object") {
      const t = titleIn(v, id, depth + 1)
      if (t) return t
    }
  }
  return undefined
}

function cachedTitle(qc: QueryClient, id: string) {
  const own = titleIn(qc.getQueryData(["entity", id]), id)
  if (own) return own
  for (const [, data] of qc.getQueriesData({})) {
    const t = titleIn(data, id)
    if (t) return t
  }
  return undefined
}

function labelFor(qc: QueryClient, href: string): string {
  const url = new URL(href, window.location.origin)
  const id = url.pathname.match(idPattern)?.[0] ?? url.searchParams.get("folder")?.match(idPattern)?.[0]
  if (id) {
    const t = cachedTitle(qc, id)
    if (t) return t
  }
  return sections[url.pathname] ?? "Back"
}

export function useCameFrom(): { href: string; label: string; go: () => void } | null {
  const router = useRouter()
  const qc = useQueryClient()
  const index = useRouterState({ select: (s) => s.location.state.__TSR_index })
  const href = visited.get(index - 1)
  if (href === undefined) return null
  return { href, label: labelFor(qc, href), go: () => router.history.back() }
}
