import { useQueries, type QueryKey } from "@tanstack/react-query"
import { useCallback, useRef, useState } from "react"

export type Page<T, More = undefined> = { rows: T[]; total: number; more?: More }

export const pageSize = 100

export function usePaged<T, More>(queryKey: QueryKey, load: (limit: number, offset: number) => Promise<Page<T, More>>) {
  const [shown, setShown] = useState({ from: 0, to: 0 })
  const kept = useRef<{ total: number; more?: More } | undefined>(undefined)
  const numbers = Array.from({ length: shown.to - shown.from + 1 }, (_, i) => shown.from + i)
  const pages = useQueries({
    queries: numbers.map((n) => ({ queryKey: [...queryKey, n], queryFn: () => load(pageSize, n * pageSize) })),
  })
  const latest = pages.filter((p) => p.data).sort((a, b) => b.dataUpdatedAt - a.dataUpdatedAt)[0]
  kept.current = latest?.data ?? kept.current
  const show = useCallback((first: number, last: number) => {
    const next = { from: Math.floor(Math.max(0, first) / pageSize), to: Math.floor(Math.max(0, last) / pageSize) }
    setShown((was) => (was.from === next.from && was.to === next.to ? was : next))
  }, [])
  const at = (index: number): T | undefined => pages[Math.floor(index / pageSize) - shown.from]?.data?.rows[index % pageSize]
  return { total: kept.current?.total, more: kept.current?.more, at, show, error: pages.find((p) => p.error)?.error }
}
