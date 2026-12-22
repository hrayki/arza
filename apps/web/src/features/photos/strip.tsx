import { useLayoutEffect, useMemo, useRef, useState } from "react"
import { Play } from "lucide-react"
import type { PhotoItem } from "@/api/schema"
import { justify, shapeOf } from "./justified"
import { Thumb } from "./thumb"

const gap = 4

export function PhotoStrip({ photos, onOpen, height = 150 }: { photos: PhotoItem[]; onOpen: (photo: PhotoItem) => void; height?: number }) {
  const box = useRef<HTMLDivElement>(null)
  const [width, setWidth] = useState(0)
  useLayoutEffect(() => {
    const el = box.current
    if (!el) return
    const watch = new ResizeObserver(() => setWidth(el.clientWidth))
    watch.observe(el)
    setWidth(el.clientWidth)
    return () => watch.disconnect()
  }, [])
  const rows = useMemo(() => (width ? justify(photos.map(shapeOf), width, gap, height) : []), [photos, width, height])
  return (
    <div ref={box} className="space-y-1">
      {rows.map((row) => (
        <div key={photos[row.from].id} className="flex gap-1" style={{ height: row.height }}>
          {photos.slice(row.from, row.from + row.count).map((p) => (
            <button
              key={p.id}
              onClick={() => onOpen(p)}
              aria-label={p.title}
              className="relative h-full overflow-hidden rounded-[3px] bg-muted"
              style={{ width: shapeOf(p) * row.height }}
            >
              <Thumb photo={p} className="size-full object-cover" />
              {p.kind === "video" && <Play className="absolute bottom-1.5 left-1.5 size-4 fill-white text-white drop-shadow" />}
            </button>
          ))}
        </div>
      ))}
    </div>
  )
}
