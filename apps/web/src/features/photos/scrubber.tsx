import { ChevronsUpDown } from "lucide-react"
import { useEffect, useRef, useState, type KeyboardEvent, type PointerEvent } from "react"
import { monthName } from "@/lib/dates"
import { cn } from "@/lib/utils"
import type { Timeline } from "./timeline"

const lingers = 1200
const labelHeight = 18
const margin = 14
const belowHeader = 96

export function Scrubber({ timeline, scroller, above }: { timeline: Timeline; scroller: HTMLElement | null; above: number }) {
  const { months, height } = timeline
  const track = useRef<HTMLDivElement>(null)
  const [at, setAt] = useState({ top: 0, tall: 0, all: 1 })
  const [moving, setMoving] = useState(false)
  const [dragging, setDragging] = useState(false)

  useEffect(() => {
    if (!scroller) return
    let rest: number | undefined
    const look = () => setAt({ top: scroller.scrollTop, tall: scroller.clientHeight, all: scroller.scrollHeight })
    const scrolled = () => {
      look()
      setMoving(true)
      window.clearTimeout(rest)
      rest = window.setTimeout(() => setMoving(false), lingers)
    }
    look()
    scroller.addEventListener("scroll", scrolled, { passive: true })
    const watch = new ResizeObserver(look)
    watch.observe(scroller)
    return () => {
      window.clearTimeout(rest)
      scroller.removeEventListener("scroll", scrolled)
      watch.disconnect()
    }
  }, [scroller, height])

  if (!scroller || !at.tall || at.all < 2.5 * at.tall) return null
  const long = at.tall - belowHeader - margin
  const y = (top: number) => belowHeader + (Math.min(top + above, at.all - at.tall) / (at.all - at.tall)) * long
  const share = at.top / (at.all - at.tall)
  const monthAt = (top: number) =>
    Math.max(
      0,
      months.findLastIndex((m) => m.top + above <= top + at.tall / 3),
    )
  const here = monthAt(at.top)

  const years: { year: string; top: number; y: number }[] = []
  for (const { month, top } of months) {
    const year = month.slice(0, 4)
    if (years.at(-1)?.year === year) continue
    const place = y(top)
    if (years.length && place - years[years.length - 1].y < labelHeight) continue
    years.push({ year, top, y: place })
  }

  const go = (top: number) => (scroller.scrollTop = top + above)
  const drag = (e: PointerEvent) => {
    const box = track.current?.getBoundingClientRect()
    if (box) scroller.scrollTop = Math.min(1, Math.max(0, (e.clientY - box.top - belowHeader) / long)) * (at.all - at.tall)
  }
  const press = (e: KeyboardEvent) => {
    const by = { ArrowDown: 1, ArrowUp: -1, PageDown: 12, PageUp: -12, Home: -Infinity, End: Infinity }[e.key]
    if (!by) return
    e.preventDefault()
    go(months[Math.min(months.length - 1, Math.max(0, monthAt(scroller.scrollTop) + by))].top)
  }
  const current = months[here]?.month ?? ""
  return (
    <div className="pointer-events-none sticky top-0 z-10 h-0">
      <div
        ref={track}
        className="absolute -right-10 w-14 touch-none select-none max-md:-right-4 max-md:w-11"
        style={{ height: at.tall, top: Math.min(0, at.top - above) }}
      >
        <div
          className="pointer-events-auto absolute inset-0 cursor-ns-resize max-md:hidden"
          onPointerDown={(e) => {
            e.currentTarget.setPointerCapture(e.pointerId)
            setDragging(true)
            drag(e)
          }}
          onPointerMove={(e) => dragging && drag(e)}
          onPointerUp={() => setDragging(false)}
          onPointerCancel={() => setDragging(false)}
        />
        {years.map((mark) => (
          <button
            key={mark.year}
            tabIndex={-1}
            onClick={() => go(mark.top)}
            style={{ top: mark.y }}
            className={cn(
              "pointer-events-auto absolute right-2 -translate-y-1/2 rounded-md px-1 text-[12px] leading-4.5 tabular-nums hover:text-foreground max-md:hidden",
              current.startsWith(mark.year) ? "font-medium text-foreground" : "text-muted-foreground",
            )}
          >
            {mark.year}
          </button>
        ))}
        <div
          role="slider"
          tabIndex={0}
          aria-label="Month"
          aria-orientation="vertical"
          aria-valuemin={0}
          aria-valuemax={months.length - 1}
          aria-valuenow={here}
          aria-valuetext={current && monthName(current)}
          onKeyDown={press}
          onPointerDown={(e) => {
            e.currentTarget.setPointerCapture(e.pointerId)
            setDragging(true)
          }}
          onPointerMove={(e) => dragging && drag(e)}
          onPointerUp={() => setDragging(false)}
          onPointerCancel={() => setDragging(false)}
          style={{ top: belowHeader + share * long }}
          className={cn(
            "pointer-events-auto absolute right-0 flex h-6 w-14 -translate-y-1/2 cursor-ns-resize items-center justify-end rounded-[3px] outline-none focus-visible:ring-2 focus-visible:ring-ring max-md:h-12 max-md:w-11",
            "max-md:transition-opacity",
            !moving && !dragging && "max-md:pointer-events-none max-md:opacity-0",
          )}
        >
          <span className="h-0.5 w-4 rounded-full bg-rubric md:block max-md:flex max-md:h-11 max-md:w-8 max-md:items-center max-md:justify-center max-md:rounded-r-none max-md:border max-md:border-r-0 max-md:bg-popover max-md:shadow-md">
            <ChevronsUpDown className="size-4 text-muted-foreground md:hidden" />
          </span>
          {(dragging || moving) && current && (
            <span
              className={cn(
                "absolute right-full mr-1 rounded-md bg-foreground px-2.5 py-1 font-serif text-[15px] whitespace-nowrap text-background lining-nums shadow-md",
                !dragging && "md:hidden",
              )}
            >
              {monthName(current)}
            </span>
          )}
        </div>
      </div>
    </div>
  )
}
