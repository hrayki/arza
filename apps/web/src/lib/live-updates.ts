import { useQueryClient } from "@tanstack/react-query"
import { useEffect } from "react"

type Change = { id?: string; type: string; parent_id?: string; action?: string }

const broad = [
  ["tree"],
  ["calendar"],
  ["library"],
  ["tasks"],
  ["stats"],
  ["search"],
  ["activity"],
  ["backlinks"],
  ["trash"],
  ["today"],
  ["files"],
  ["hall"],
  ["notes"],
]

export function useLiveUpdates() {
  const qc = useQueryClient()
  useEffect(() => {
    let pending = new Map<string, Change>()
    let timer: number | undefined
    let resync = false

    const flush = () => {
      timer = undefined
      const changes = [...pending.values()]
      pending = new Map()
      if (resync) {
        resync = false
        qc.invalidateQueries()
        return
      }
      let entities = false
      for (const c of changes) {
        if (c.type === "notification") {
          qc.invalidateQueries({ queryKey: ["notifications", "list"] })
          continue
        }
        if (c.type === "settings") {
          qc.invalidateQueries({ queryKey: ["settings"] })
          continue
        }
        entities = true
        if (c.id) qc.invalidateQueries({ queryKey: ["entity", c.id] })
        if (c.parent_id) qc.invalidateQueries({ queryKey: ["entity", c.parent_id] })
        if (c.type === "meal" || c.type === "food") qc.invalidateQueries({ queryKey: ["nutrition"] })
        if (c.type === "transaction" || c.type === "money_account" || c.type === "budget") qc.invalidateQueries({ queryKey: ["money"] })
        if (c.type === "measurement" || c.type === "activity") {
          qc.invalidateQueries({ queryKey: ["body"] })
          qc.invalidateQueries({ queryKey: ["suggestion"] })
          qc.invalidateQueries({ queryKey: ["nutrition"] })
        }
        if (c.type === "workout" || c.type === "routine" || c.type === "activity") {
          qc.invalidateQueries({ queryKey: ["training"] })
          qc.invalidateQueries({ queryKey: ["exercise-history"] })
        }
      }
      if (entities) for (const key of broad) qc.invalidateQueries({ queryKey: key })
    }
    const schedule = () => {
      timer ??= window.setTimeout(flush, 300)
    }

    const source = new EventSource("/api/v1/events")
    source.onmessage = (e) => {
      try {
        const c = JSON.parse(e.data) as Change
        pending.set(`${c.type}:${c.id ?? ""}`, c)
        schedule()
      } catch {
        /* ignore malformed */
      }
    }
    let opened = false
    source.onopen = () => {
      if (opened) {
        resync = true
        schedule()
      }
      opened = true
    }
    return () => {
      source.close()
      window.clearTimeout(timer)
    }
  }, [qc])
}
