import { useEffect, useRef, useState, type ReactNode } from "react"

export function WhenSeen({ children, className }: { children: ReactNode; className?: string }) {
  const [seen, setSeen] = useState(false)
  const here = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (seen || !here.current) return
    const watch = new IntersectionObserver(([entry]) => entry.isIntersecting && setSeen(true), { rootMargin: "800px" })
    watch.observe(here.current)
    return () => watch.disconnect()
  }, [seen])
  return (
    <div ref={here} className={className}>
      {seen && children}
    </div>
  )
}
