import { useQueryClient } from "@tanstack/react-query"
import { useNavigate, type NavigateOptions } from "@tanstack/react-router"
import { format } from "date-fns"
import { useCallback } from "react"
import { toast } from "sonner"
import { entityQuery } from "@/api/hooks"
import type { Entity } from "@/api/schema"

function placeOf(e: Entity): NavigateOptions {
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
      return { to: "/library/$id", params: { id: e.id } }
    case "article":
      return { to: "/library/$id/read", params: { id: e.id } }
    case "episode":
      return { to: "/library/$id", params: { id: e.parent_id || e.id } }
    case "series":
      return { to: "/library/series/$id", params: { id: e.id } }
    case "album":
    case "artist":
    case "playlist":
      return { to: "/music/$id", params: { id: e.id } }
    case "track": {
      const home = e.properties.album || e.properties.artist
      return { to: "/music/$id", params: { id: home || e.id }, search: home ? { track: e.id } : {} }
    }
    case "task":
      return { to: "/calendar", search: { task: e.id } }
    case "event": {
      const { start_date, start, repeat } = e.properties
      const first = start_date ?? (start && format(new Date(start), "yyyy-MM-dd"))
      return { to: "/calendar", search: { date: repeat ? undefined : first, event: e.id } }
    }
    case "file":
      return { to: "/files/$id", params: { id: e.id } }
    case "file_folder":
      return { to: "/files", search: { folder: e.id } }
  }
}

export function useOpenEntity() {
  const navigate = useNavigate()
  const qc = useQueryClient()
  return useCallback(
    async (target: string | Entity, opts?: { replace?: boolean }) => {
      let place: NavigateOptions | undefined
      try {
        place = placeOf(typeof target === "string" ? await qc.fetchQuery(entityQuery(target)) : target)
      } catch {
        toast.error("That item no longer exists")
        return false
      }
      if (!place) {
        toast("This has no page of its own to open")
        return false
      }
      await navigate({ ...place, replace: opts?.replace })
      return true
    },
    [navigate, qc],
  )
}
