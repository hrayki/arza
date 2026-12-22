import { useQueryClient, type QueryClient } from "@tanstack/react-query"
import { useRouter, useRouterState, type AnyRouter } from "@tanstack/react-router"
import { keys } from "@/api/keys"
import { KINDS } from "@/features/library/kinds"
import { stored } from "@/lib/stored"

type Visit = [index: number, href: string]

const isVisit = (kept: unknown): kept is Visit => Array.isArray(kept) && typeof kept[0] === "number" && typeof kept[1] === "string"

const visited = stored("arza.visited", (kept) => (Array.isArray(kept) ? kept.filter(isVisit) : []), "session")

export function trackHistory(router: AnyRouter) {
  router.subscribe("onResolved", () => {
    const { matches, location } = router.state
    if (!matches.some((m) => m.routeId === "/app")) return
    const { href, state } = location
    visited.set([...visited.get().filter(([index]) => index !== state.__TSR_index), [state.__TSR_index, href] satisfies Visit].slice(-200))
  })
}

const sections: Record<string, string> = {
  "/": "Home",
  "/calendar": "Calendar",
  "/notes": "Notes",
  "/files": "Files",
  "/photos": "Photos",
  "/music": "Music",
  "/activity": "Recent activity",
  "/settings": "Settings",
  ...Object.fromEntries(Object.values(KINDS).map((k) => [k.path, k.plural])),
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
  const own = titleIn(qc.getQueryData(keys.entity(id)), id)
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
  const href = visited.get().find(([at]) => at === index - 1)?.[1]
  if (href === undefined) return null
  return { href, label: labelFor(qc, href), go: () => router.history.back() }
}
