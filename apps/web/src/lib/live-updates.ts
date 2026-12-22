import { useQueryClient, type QueryClient, type QueryKey } from "@tanstack/react-query"
import { useRouter } from "@tanstack/react-router"
import { useEffect } from "react"
import { toast } from "sonner"
import { meQuery } from "@/api/hooks"
import { dueLine, fetchNotifications, notificationsKey } from "@/components/reminders"
import { useOpenEntity } from "@/lib/open-entity"
import { confirmSession } from "@/lib/session"

type Change = { id?: string; type: string; parent_id?: string; action?: string }

const library = [["library"], ["series"]]
const music = [["music"]]
const files = [["files"], ["file-folders"], ["photos"], ["music"]]

const byType: Record<string, QueryKey[]> = {
  note: [["tree"], ["notes"]],
  folder: [["tree"], ["notes"]],
  event: [["calendar"]],
  task: [["tasks"], ["calendar"]],
  movie: library,
  show: library,
  book: library,
  game: library,
  podcast: library,
  article: library,
  series: library,
  episode: [["library"], ["calendar"]],
  album: music,
  track: music,
  artist: music,
  playlist: music,
  music_listen: music,
  file: files,
  file_folder: files,
}

const everything = [
  ...new Set(
    Object.values(byType)
      .flat()
      .map((k) => JSON.stringify(k)),
  ),
].map((k) => JSON.parse(k) as QueryKey)

const reopenAfter = 5000

const toasted = new Set<string>()

async function remind(qc: QueryClient, open: (id: string) => void) {
  const list = await qc.fetchQuery({ queryKey: notificationsKey, queryFn: fetchNotifications, staleTime: 0 })
  const fresh = list.filter((n) => !n.read_at && !toasted.has(n.id) && Date.now() - new Date(n.created_at).getTime() < 15 * 60_000)
  for (const n of fresh.slice(0, 3)) {
    toasted.add(n.id)
    toast(n.title || "Untitled task", {
      description: dueLine(n),
      duration: 30_000,
      action: n.entity_id ? { label: "Open", onClick: () => open(n.entity_id!) } : undefined,
    })
  }
}

export function useLiveUpdates() {
  const qc = useQueryClient()
  const router = useRouter()
  const openEntity = useOpenEntity()
  useEffect(() => {
    let pending = new Map<string, Change>()
    let timer: number | undefined
    let resync = false

    const flush = () => {
      timer = undefined
      const changes = [...pending.values()]
      pending = new Map()
      const stale = new Map<string, QueryKey>()
      const mark = (key: QueryKey) => stale.set(JSON.stringify(key), key)
      if (resync) {
        resync = false
        everything.forEach(mark)
        mark(["entity"])
        mark(notificationsKey)
        mark(["settings"])
      }
      for (const c of changes) {
        if (c.type === "notification") {
          if (c.action === "created") void remind(qc, (id) => void openEntity(id))
          else mark(notificationsKey)
          continue
        }
        if (c.type === "settings") {
          mark(["settings"])
          continue
        }
        if (c.id) mark(["entity", c.id])
        if (c.parent_id) mark(["entity", c.parent_id])
        mark(["entity-links"])
        ;(byType[c.type] ?? everything).forEach(mark)
        mark(["search"])
        mark(["activity"])
      }
      for (const key of stale.values()) qc.invalidateQueries({ queryKey: key })
    }
    const schedule = () => {
      timer ??= window.setTimeout(flush, 300)
    }

    let source: EventSource
    let reopening: number | undefined
    let opened = false
    const open = () => {
      source = new EventSource("/api/v1/events")
      source.onmessage = (e) => {
        try {
          const c = JSON.parse(e.data) as Change
          pending.set(`${c.type}:${c.id ?? ""}:${c.action ?? ""}`, c)
          schedule()
        } catch {
          return
        }
      }
      source.onopen = () => {
        if (opened) {
          resync = true
          schedule()
        }
        opened = true
      }
      source.onerror = () => {
        if (source.readyState !== EventSource.CLOSED) return
        reopening = window.setTimeout(open, reopenAfter)
        const user = qc.getQueryData(meQuery.queryKey)?.username
        if (user) void confirmSession(qc, router, user)
      }
    }
    open()
    return () => {
      source.close()
      window.clearTimeout(timer)
      window.clearTimeout(reopening)
    }
  }, [qc, router, openEntity])
}
