import { defaultRangeExtractor, useVirtualizer, type Range } from "@tanstack/react-virtual"
import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState, type ReactNode } from "react"

function scrollerOf(el: HTMLElement): HTMLElement {
  for (let up = el.parentElement; up; up = up.parentElement) if (/auto|scroll/.test(getComputedStyle(up).overflowY)) return up
  return document.documentElement
}

export function usePlaceInScroller() {
  const box = useRef<HTMLDivElement>(null)
  const [place, setPlace] = useState<{ scroller: HTMLElement | null; above: number; width: number }>({ scroller: null, above: 0, width: 0 })
  useLayoutEffect(() => {
    const el = box.current
    if (!el) return
    const scroller = scrollerOf(el)
    const measure = () => {
      const above = Math.round(el.getBoundingClientRect().top - scroller.getBoundingClientRect().top + scroller.scrollTop)
      const width = el.clientWidth
      setPlace((p) => (p.scroller === scroller && p.above === above && p.width === width ? p : { scroller, above, width }))
    }
    const observer = new ResizeObserver(measure)
    observer.observe(scroller)
    for (const child of scroller.children) observer.observe(child)
    measure()
    return () => observer.disconnect()
  }, [])
  return { box, ...place }
}

type Lines = {
  count: number
  height: number | ((index: number) => number)
  keyOf: (index: number) => string | number
  gap?: number
  overscan?: number
  held?: number
  reveal?: number
  onRange?: (from: number, to: number) => void
  className?: string
  children: (index: number) => ReactNode
}

function Lines({
  count,
  height,
  keyOf,
  gap = 0,
  overscan = 8,
  held,
  reveal,
  onRange,
  className,
  children,
  box,
  scroller,
  above,
}: Lines & ReturnType<typeof usePlaceInScroller>) {
  const sizeOf = typeof height === "number" ? () => height : height
  const drawn = useCallback(
    (range: Range) => {
      const shown = defaultRangeExtractor(range)
      return held === undefined || held < 0 || held >= range.count || shown.includes(held) ? shown : [...shown, held].sort((a, b) => a - b)
    },
    [held],
  )
  const lines = useVirtualizer({
    count,
    getScrollElement: () => scroller,
    estimateSize: sizeOf,
    getItemKey: keyOf,
    scrollMargin: above,
    gap,
    overscan,
    rangeExtractor: drawn,
    initialRect: { width: window.innerWidth, height: window.innerHeight },
  })
  const shown = lines.getVirtualItems()
  const from = shown[0]?.index ?? 0
  const to = shown.at(-1)?.index ?? 0
  useEffect(() => {
    onRange?.(from, to)
  }, [from, to, onRange])
  useEffect(() => {
    if (reveal !== undefined && reveal >= 0 && scroller) lines.scrollToIndex(reveal, { align: "auto" })
  }, [reveal, scroller, lines])
  return (
    <div ref={box} className={className} style={{ height: lines.getTotalSize(), position: "relative" }}>
      {shown.map((line) => (
        <div
          key={line.key}
          ref={lines.measureElement}
          data-index={line.index}
          style={{ position: "absolute", top: 0, left: 0, width: "100%", transform: `translateY(${line.start - above}px)` }}
        >
          {children(line.index)}
        </div>
      ))}
    </div>
  )
}

export function Rows(props: Lines) {
  return <Lines {...props} {...usePlaceInScroller()} />
}

export type TileSection = { key: string; heading?: ReactNode; count: number }

type Line = { key: string; heading?: ReactNode; from: number; count: number }

function linesOf(sections: TileSection[], across: number): Line[] {
  const out: Line[] = []
  let from = 0
  for (const { key, heading, count } of sections) {
    if (heading !== undefined) out.push({ key, heading, from, count: 0 })
    for (let i = 0; i < count; i += across) out.push({ key: `${key} ${across} ${i}`, from: from + i, count: Math.min(across, count - i) })
    from += count
  }
  return out
}

export function Tiles({
  sections,
  across,
  gap,
  rowGap = gap,
  height,
  headingHeight = 0,
  keyOf,
  onRange,
  className,
  children,
}: {
  sections: TileSection[]
  across: (width: number) => number
  gap: number
  rowGap?: number
  height: (width: number) => number
  headingHeight?: number
  keyOf: (index: number) => string | number
  onRange?: (from: number, to: number) => void
  className?: string
  children: (index: number) => ReactNode
}) {
  const place = usePlaceInScroller()
  const columns = Math.max(1, across(place.width))
  const width = (place.width - gap * (columns - 1)) / columns
  const lines = useMemo(() => (place.width ? linesOf(sections, columns) : []), [place.width, sections, columns])
  const tell = useCallback(
    (from: number, to: number) => {
      const last = lines[to]
      if (last) onRange?.(lines[from].from, last.from + last.count - 1)
    },
    [lines, onRange],
  )
  return (
    <Lines
      {...place}
      count={lines.length}
      height={(i) => (lines[i].count ? height(width) : headingHeight)}
      keyOf={(i) => lines[i].key}
      gap={rowGap}
      overscan={3}
      onRange={tell}
      className={className}
    >
      {(i) => {
        const { heading, from, count } = lines[i]
        if (!count) return heading
        return (
          <div className="grid" style={{ gridTemplateColumns: `repeat(${columns}, minmax(0, 1fr))`, columnGap: gap }}>
            {Array.from({ length: count }, (_, n) => (
              <div key={keyOf(from + n)} className="min-w-0">
                {children(from + n)}
              </div>
            ))}
          </div>
        )
      }}
    </Lines>
  )
}

export const fitting = (narrowest: number, gap: number) => (width: number) => Math.floor((width + gap) / (narrowest + gap))
