import { useQueryClient } from "@tanstack/react-query"
import { useNavigate, type NavigateOptions } from "@tanstack/react-router"
import { useCallback } from "react"
import { toast } from "sonner"
import { api, unwrap, type EntitySummary } from "@/api/client"
import { keys } from "@/api/hooks"

type Openable = Pick<EntitySummary, "id" | "type" | "properties"> & { parent_id?: string }

const text = (v: unknown) => (typeof v === "string" && v ? v : undefined)

function eventDate(props: Record<string, unknown>): string | undefined {
  if (typeof props.start_date === "string") return props.start_date
  if (typeof props.start === "string") {
    const d = new Date(props.start)
    const pad = (n: number) => String(n).padStart(2, "0")
    return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
  }
}

function entityPlace(e: Openable): NavigateOptions | undefined {
  const p = e.properties ?? {}
  switch (e.type) {
    case "note":
      return { to: "/notes/$noteId", params: { noteId: e.id } }
    case "folder":
      return { to: "/notes", search: { folder: e.id } }
    case "movie":
    case "show":
    case "book":
    case "podcast":
    case "game":
    case "article":
      return { to: "/library/$id", params: { id: e.id } }
    case "episode":
      return { to: "/library/$id", params: { id: e.parent_id || e.id } }
    case "series":
      return { to: "/library/series/$id", params: { id: e.id } }
    case "album":
    case "artist":
    case "playlist":
      return { to: "/music/$id", params: { id: e.id } }
    case "track": {
      const home = text(p.album) ?? text(p.artist)
      return home ? { to: "/music/$id", params: { id: home }, search: { track: e.id } } : { to: "/music", search: {} }
    }
    case "task":
      return { to: "/calendar", search: { task: e.id } }
    case "event":
      return { to: "/calendar", search: { date: eventDate(p), event: e.id } }
    case "file":
      return { to: "/files/$id", params: { id: e.id } }
    case "file_folder":
      return { to: "/files", search: { folder: e.id } }
    case "workout":
      return { to: "/health", search: { workout: e.id } }
    case "routine":
      return { to: "/health", search: { routine: e.id } }
    case "measurement":
    case "health_day":
      return { to: "/health", search: text(p.date) ? { date: text(p.date) } : {} }
    case "transaction": {
      const month = text(p.date)?.slice(0, 7)
      return { to: "/money", search: { view: "transactions", ...(month ? { month } : {}), tx: e.id } }
    }
    case "money_account":
      return { to: "/money", search: { account: e.id } }
    case "budget":
      return { to: "/money", search: {} }
  }
}

export function useOpenEntity() {
  const navigate = useNavigate()
  const qc = useQueryClient()
  return useCallback(
    async (target: string | Openable, opts?: { replace?: boolean }) => {
      let e: Openable
      if (typeof target === "string") {
        try {
          e = await qc.fetchQuery({
            queryKey: keys.entity(target),
            queryFn: async () => (await unwrap(api.GET("/api/v1/entities/{id}", { params: { path: { id: target } } }))).entity,
          })
        } catch {
          toast.error("That item no longer exists")
          return false
        }
      } else {
        e = target
      }
      const place = entityPlace(e)
      if (!place) {
        toast("This has no page of its own to open")
        return false
      }
      await navigate({ ...place, replace: opts?.replace } as NavigateOptions)
      return true
    },
    [navigate, qc],
  )
}
