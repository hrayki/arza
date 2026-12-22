import { useEffect, useRef } from "react"

export function More({ waits, load }: { waits: boolean; load: () => void }) {
  const end = useRef<HTMLDivElement>(null)
  const ask = useRef(load)
  ask.current = load
  useEffect(() => {
    const el = end.current
    if (!el || waits) return
    const watch = new IntersectionObserver(([entry]) => entry.isIntersecting && ask.current(), { rootMargin: "600px" })
    watch.observe(el)
    return () => watch.disconnect()
  }, [waits])
  return (
    <div ref={end} role="status" className="h-11 pt-3 text-[13px] text-muted-foreground">
      {waits && "Loading more…"}
    </div>
  )
}
