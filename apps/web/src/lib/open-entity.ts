import { useQueryClient } from "@tanstack/react-query"
import { useNavigate } from "@tanstack/react-router"
import { useCallback } from "react"
import { toast } from "sonner"
import { api, unwrap, type EntitySummary } from "@/api/client"
import { keys } from "@/api/hooks"

type Openable = Pick<EntitySummary, "id" | "type" | "properties"> & { parent_id?: string }

function eventDate(props: Record<string, unknown>): string | undefined {
  if (typeof props.start_date === "string") return props.start_date
  if (typeof props.start === "string") {
    const d = new Date(props.start)
    const pad = (n: number) => String(n).padStart(2, "0")
    return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
  }
}

export function useOpenEntity() {
  const navigate = useNavigate()
  const qc = useQueryClient()
  return useCallback(
    async (target: string | Openable) => {
      let e: Openable
      if (typeof target === "string") {
        try {
          e = await qc.fetchQuery({
            queryKey: keys.entity(target),
            queryFn: async () => (await unwrap(api.GET("/api/v1/entities/{id}", { params: { path: { id: target } } }))).entity,
          })
        } catch {
          toast.error("That item no longer exists")
          return
        }
      } else {
        e = target
      }
      switch (e.type) {
        case "movie":
        case "show":
        case "book":
        case "podcast":
        case "article":
        case "episode":
          navigate({
            to: "/library/$id",
            params: { id: e.type === "episode" && "parent_id" in e && e.parent_id ? String(e.parent_id) : e.id },
          })
          break
        case "album":
          navigate({ to: "/music/$id", params: { id: e.id } })
          break
        case "task":
          navigate({ to: "/calendar", search: { task: e.id } })
          break
        case "event":
          navigate({ to: "/calendar", search: { date: eventDate(e.properties), event: e.id } })
          break
        case "recipe":
          navigate({ to: "/food", search: { recipe: e.id } })
          break
        case "file":
          navigate({ to: "/files/$id", params: { id: e.id } })
          break
        case "meal": {
          const date = (e.properties as Record<string, unknown> | undefined)?.date
          navigate({ to: "/health", search: typeof date === "string" ? { date } : {} })
          break
        }
        case "food":
          navigate({ to: "/health", search: { view: "workouts" } })
          break
        case "workout":
          navigate({ to: "/health", search: { workout: e.id } })
          break
        case "routine":
          navigate({ to: "/health", search: { routine: e.id } })
          break
        case "activity":
          navigate({ to: "/health", search: {} })
          break
        case "measurement":
          navigate({ to: "/health", search: { view: "body" } })
          break
        default:
          navigate({ to: "/notes/$noteId", params: { noteId: e.id } })
      }
    },
    [navigate, qc],
  )
}
