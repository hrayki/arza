import { useCallback, useLayoutEffect, useRef, type ComponentProps } from "react"
import { cn } from "@/lib/utils"

export function Sideways({ className, children, ...props }: ComponentProps<"div">) {
  const row = useRef<HTMLDivElement>(null)
  const look = useCallback(() => {
    const el = row.current
    if (!el) return
    const room = el.scrollWidth - el.clientWidth
    el.toggleAttribute("data-before", el.scrollLeft > 1)
    el.toggleAttribute("data-after", el.scrollLeft < room - 1)
  }, [])
  useLayoutEffect(() => {
    const el = row.current
    if (!el) return
    const watch = new ResizeObserver(look)
    watch.observe(el)
    for (const child of el.children) watch.observe(child)
    look()
    return () => watch.disconnect()
  }, [look, children])
  return (
    <div ref={row} onScroll={look} className={cn("sideways flex min-w-0 overflow-x-auto", className)} {...props}>
      {children}
    </div>
  )
}
