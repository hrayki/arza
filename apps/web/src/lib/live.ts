import { useEffect } from "react"
import { useQueryClient } from "@tanstack/react-query"

export function useLiveUpdates(enabled: boolean) {
  const qc = useQueryClient()
  useEffect(() => {
    if (!enabled) return
    const es = new EventSource("/api/v1/events")
    es.onmessage = () => {
      void qc.invalidateQueries()
    }
    return () => es.close()
  }, [enabled, qc])
}
