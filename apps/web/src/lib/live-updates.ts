import { useQueryClient, type QueryClient } from "@tanstack/react-query"
import { useRouter } from "@tanstack/react-router"
import { useEffect } from "react"
import { toast } from "sonner"
import { apiUrl } from "@/api/client"
import { meQuery } from "@/api/hooks"
import { keys, refresh, refreshEverything } from "@/api/keys"
import type { LiveEvent } from "@/api/schema"
import { dueLine, fetchNotifications } from "@/components/reminders"
import { useOpenEntity } from "@/lib/open-entity"
import { confirmSession } from "@/lib/session"

const reopenAfter = 5000

const toasted = new Set<string>()

async function remind(qc: QueryClient, open: (id: string) => void) {
  const list = await qc.fetchQuery({ queryKey: keys.notifications, queryFn: fetchNotifications, staleTime: 0 })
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
    let pending = new Map<string, LiveEvent>()
    let timer: number | undefined
    let resync = false

    const flush = () => {
      timer = undefined
      const changes = [...pending.values()]
      pending = new Map()
      if (resync) {
        resync = false
        refreshEverything(qc)
      }
      const isReminder = (c: LiveEvent) => c.type === "notification" && c.action === "created"
      if (changes.some(isReminder)) void remind(qc, (id) => void openEntity(id))
      const others = changes.filter((c) => !isReminder(c))
      refresh(qc, ...others.map((c) => c.type))
      for (const id of new Set(others.flatMap((c) => [c.id, c.parent_id]))) if (id) void qc.invalidateQueries({ queryKey: keys.entity(id) })
    }
    const schedule = () => {
      timer ??= window.setTimeout(flush, 300)
    }

    let source: EventSource
    let reopening: number | undefined
    let opened = false
    const open = () => {
      source = new EventSource(apiUrl("/api/v1/events", {}))
      source.onmessage = (e) => {
        try {
          const c = JSON.parse(e.data) as LiveEvent
          pending.set(`${c.type}:${c.id ?? ""}:${c.action}`, c)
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
