import type { PhotoItem, PhotoMonth } from "@/api/schema"
import { ymd } from "@/lib/dates"
import { justify, shapeOf } from "./justified"

type Cell = { photo: PhotoItem; left: number; width: number; begins?: string }

type Placed = { key: string; month: string; top: number; height: number }

export type Line = Placed & ({ is: "month"; count: number } | { is: "row"; cells: Cell[]; labelled: boolean } | { is: "waiting" })

export type Timeline = { lines: Line[]; months: { month: string; top: number }[]; height: number }

export type Measures = { width: number; gap: number; wanted: number; heading: number; label: number }

const usualShape = 1.3

function guessed(count: number, { width, gap, wanted, label }: Measures) {
  const inRow = Math.max(1, Math.round(width / (usualShape * wanted + gap)))
  return Math.ceil(count / inRow) * (wanted + gap + label)
}

const dayOf = (photo: PhotoItem) => ymd(new Date(photo.taken_at))

export function layTimeline(months: PhotoMonth[], loaded: Map<string, PhotoItem[]>, m: Measures): Timeline {
  const lines: Line[] = []
  const starts: Timeline["months"] = []
  let top = 0
  const put = (line: Omit<Line, "top" | "month">, month: string) => {
    lines.push({ ...line, month, top } as Line)
    top += line.height
  }
  for (const { month, count } of months) {
    const kept = loaded.get(month)
    const photos = kept?.length ? kept : undefined
    starts.push({ month, top })
    put({ is: "month", key: month, height: m.heading, count: photos?.length ?? count } as Omit<Line, "top" | "month">, month)
    if (!photos) {
      put({ is: "waiting", key: `${month} waiting`, height: guessed(count, m) }, month)
      continue
    }
    let day = ""
    for (const row of justify(photos.map(shapeOf), m.width, m.gap, m.wanted)) {
      let left = 0
      let labelled = false
      const cells = photos.slice(row.from, row.from + row.count).map((photo): Cell => {
        const width = shapeOf(photo) * row.height
        const its = dayOf(photo)
        const begins = its === day ? undefined : its
        if (begins) [day, labelled] = [its, true]
        const cell = { photo, left, width, begins }
        left += width + m.gap
        return cell
      })
      const height = row.height + m.gap + (labelled ? m.label : 0)
      put({ is: "row", key: cells[0].photo.id, height, cells, labelled } as Omit<Line, "top" | "month">, month)
    }
  }
  return { lines, months: starts, height: top }
}

export function lineAt(lines: Placed[], y: number) {
  let [low, high] = [0, lines.length - 1]
  while (low < high) {
    const middle = (low + high + 1) >> 1
    if (lines[middle].top <= y) low = middle
    else high = middle - 1
  }
  return low
}

export type Anchor = { month: string; photo?: string; past: number; share: number }

export function anchorAt({ lines }: Timeline, y: number): Anchor | undefined {
  const line = lines[lineAt(lines, y)]
  if (!line) return undefined
  return {
    month: line.month,
    photo: line.is === "row" ? line.cells[0].photo.id : undefined,
    past: y - line.top,
    share: line.is === "waiting" ? (y - line.top) / line.height : 0,
  }
}

export function placeOf({ lines, height, months }: Timeline, { month, photo, past, share }: Anchor): number | undefined {
  const row = photo && lines.find((l) => l.is === "row" && l.cells.some((c) => c.photo.id === photo))
  if (row) return row.top + past
  const at = months.findIndex((m) => m.month === month)
  if (at < 0) return undefined
  if (!share) return months[at].top + Math.min(past, 0)
  const end = months[at + 1]?.top ?? height
  return months[at].top + share * (end - months[at].top)
}
