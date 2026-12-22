import { useRouterState } from "@tanstack/react-router"
import { useCallback, useEffect, useRef } from "react"

const places = new Map<string, number>()

export function useKeptScroll() {
  const visit = useRouterState({ select: (s) => s.location.state.__TSR_key ?? "" })
  const scroller = useRef<HTMLDivElement | null>(null)
  const first = useRef(visit)
  useEffect(() => {
    if (scroller.current) places.set(visit, scroller.current.scrollTop)
  }, [visit])
  return {
    ref: useCallback((el: HTMLDivElement | null) => {
      scroller.current = el
      if (el) el.scrollTop = places.get(first.current) ?? 0
    }, []),
    onScroll: () => {
      if (scroller.current) places.set(visit, scroller.current.scrollTop)
    },
  }
}
