import { useEffect, useRef, useState, type ReactNode } from "react"

// Small charts drawn as SVG in the app's colours (--chart-*): thin marks, a recessive grid, one axis, and a hover layer
// that reads every series at the pointer. Text stays in text colours; identity comes from the mark beside it.

function useWidth<T extends HTMLElement>() {
  const ref = useRef<T>(null)
  const [width, setWidth] = useState(0)
  useEffect(() => {
    const el = ref.current
    if (!el) return
    const ro = new ResizeObserver(([e]) => setWidth(Math.floor(e.contentRect.width)))
    ro.observe(el)
    return () => ro.disconnect()
  }, [])
  return [ref, width] as const
}

/** Round axis steps: 0 and up to 4 clean ticks covering max; whole steps only for things that come whole (workouts). */
function ticks(max: number, whole = false) {
  if (!(max > 0)) return [0, 1]
  const raw = max / 4
  const mag = 10 ** Math.floor(Math.log10(raw))
  let step = [1, 2, 2.5, 5, 10].map((m) => m * mag).find((s) => s >= raw) ?? raw
  if (whole) step = Math.max(1, Math.ceil(step))
  const out = []
  for (let v = 0; v <= max + step * 0.001; v += step) out.push(v)
  if (out[out.length - 1] < max) out.push(out[out.length - 1] + step)
  return out
}

/** Clean ticks spanning min to max, for an axis that doesn't start at 0. */
function rangeTicks(min: number, max: number) {
  if (!Number.isFinite(min) || !Number.isFinite(max)) return [0, 1]
  const span = Math.max(max - min, Math.abs(max) * 0.02, 1)
  const raw = span / 4
  const mag = 10 ** Math.floor(Math.log10(raw))
  const step = [1, 2, 2.5, 5, 10].map((m) => m * mag).find((t) => t >= raw) ?? raw
  const out = []
  for (let v = Math.floor(min / step) * step; v < max + step; v += step) {
    out.push(Math.round(v * 1000) / 1000)
    if (v >= max) break
  }
  return out
}

const compact = (n: number) =>
  Math.abs(n) >= 10_000 ? new Intl.NumberFormat(undefined, { notation: "compact", maximumFractionDigits: 1 }).format(n) : n.toLocaleString()

export type LineSeries = {
  name: string
  values: (number | null)[]
  color: string
  /** A wash under the line (the series the chart is about). */
  wash?: boolean
  /** A guide rather than data (an even pace through the month, say). */
  dashed?: boolean
}

const PAD = { top: 12, right: 12, bottom: 22, left: 44 }

// The first and last x labels hang inward so they aren't cut at the chart's edges.
const edge = (k: number, n: number) => (k === 0 ? "start" : k === n - 1 ? "end" : "middle")

/** Lines over the same x positions (days of a month, say), with an optional reference line (a budget). */
export function LineChart({
  series,
  labels,
  format,
  height = 200,
  reference,
  xTicks,
  zeroBased = true,
}: {
  series: LineSeries[]
  labels: string[]
  format: (n: number) => string
  height?: number
  reference?: { value: number; label: string }
  xTicks?: number[]
  /** false fits the axis to the values (a weight, say) instead of starting at 0. */
  zeroBased?: boolean
}) {
  const [ref, width] = useWidth<HTMLDivElement>()
  const [hover, setHover] = useState<number | null>(null)
  const n = labels.length
  const max = Math.max(reference?.value ?? 0, ...series.flatMap((s) => s.values.map((v) => v ?? 0)))
  const min = Math.min(...series.flatMap((s) => s.values.filter((v): v is number => v != null)), reference?.value ?? Infinity)
  const ys = zeroBased ? ticks(max) : rangeTicks(min, max)
  const lo = ys[0]
  const top = ys[ys.length - 1] || 1
  const w = Math.max(0, width - PAD.left - PAD.right)
  const h = height - PAD.top - PAD.bottom
  const x = (i: number) => PAD.left + (n <= 1 ? 0 : (i / (n - 1)) * w)
  const y = (v: number) => PAD.top + h - ((v - lo) / (top - lo || 1)) * h
  const path = (vals: (number | null)[]) => {
    let d = ""
    vals.forEach((v, i) => {
      if (v == null) return
      d += `${d && vals[i - 1] != null ? "L" : "M"}${x(i).toFixed(1)},${y(v).toFixed(1)}`
    })
    return d
  }
  const last = (vals: (number | null)[]) => vals.reduce<number>((k, v, i) => (v != null ? i : k), -1)
  const xs = xTicks ?? [0, Math.round((n - 1) / 2), n - 1]
  return (
    <div ref={ref} className="relative">
      {width > 0 && (
        <svg
          width={width}
          height={height}
          className="block touch-none"
          onPointerMove={(e) => {
            const r = e.currentTarget.getBoundingClientRect()
            const i = Math.round(((e.clientX - r.left - PAD.left) / (w || 1)) * (n - 1))
            setHover(Math.max(0, Math.min(n - 1, i)))
          }}
          onPointerLeave={() => setHover(null)}
          role="img"
          aria-label={series.map((s) => s.name).join(", ")}
        >
          {ys.map((v) => (
            <g key={v}>
              <line x1={PAD.left} x2={PAD.left + w} y1={y(v)} y2={y(v)} className="stroke-border" strokeWidth={1} />
              <text x={PAD.left - 6} y={y(v)} dy="0.32em" textAnchor="end" className="fill-muted-foreground text-[10px] tabular-nums">
                {compact(v)}
              </text>
            </g>
          ))}
          {xs.map((i, k) => (
            <text key={i} x={x(i)} y={height - 6} textAnchor={edge(k, xs.length)} className="fill-muted-foreground text-[10px]">
              {labels[i]}
            </text>
          ))}
          {reference && (
            <g>
              <line
                x1={PAD.left}
                x2={PAD.left + w}
                y1={y(reference.value)}
                y2={y(reference.value)}
                stroke="var(--muted-foreground)"
                strokeWidth={1}
                strokeDasharray="4 3"
              />
              <text
                x={PAD.left + w}
                y={y(reference.value) + (y(reference.value) - PAD.top < 14 ? 12 : -5)}
                textAnchor="end"
                stroke="var(--background)"
                strokeWidth={3}
                paintOrder="stroke"
                className="fill-muted-foreground text-[10px]"
              >
                {reference.label}
              </text>
            </g>
          )}
          {series.map((s) => {
            const d = path(s.values)
            const end = last(s.values)
            return (
              <g key={s.name}>
                {s.wash && end > 0 && <path d={`${d}L${x(end)},${y(lo)}L${x(0)},${y(lo)}Z`} fill={s.color} opacity={0.1} stroke="none" />}
                <path
                  d={d}
                  fill="none"
                  stroke={s.color}
                  strokeWidth={s.dashed ? 1.5 : 2}
                  strokeDasharray={s.dashed ? "4 4" : undefined}
                  strokeLinejoin="round"
                  strokeLinecap="round"
                />
                {end >= 0 && s.wash && (
                  <circle cx={x(end)} cy={y(s.values[end] ?? 0)} r={4} fill={s.color} stroke="var(--background)" strokeWidth={2} />
                )}
              </g>
            )
          })}
          {hover != null && (
            <g pointerEvents="none">
              <line x1={x(hover)} x2={x(hover)} y1={PAD.top} y2={PAD.top + h} className="stroke-muted-foreground/50" strokeWidth={1} />
              {series.map((s) =>
                s.values[hover] == null ? null : (
                  <circle
                    key={s.name}
                    cx={x(hover)}
                    cy={y(s.values[hover]!)}
                    r={s.dashed ? 3 : 4.5}
                    fill={s.dashed ? "var(--background)" : s.color}
                    stroke={s.dashed ? s.color : "var(--background)"}
                    strokeWidth={2}
                  />
                ),
              )}
            </g>
          )}
        </svg>
      )}
      {hover != null && width > 0 && (
        <Tip x={x(hover)} width={width}>
          <div className="mb-1 text-[11px] text-muted-foreground">{labels[hover]}</div>
          {series.map((s) =>
            s.values[hover] == null ? null : (
              <div key={s.name} className="flex items-center gap-2">
                <span className="h-0.5 w-3 rounded-[3px]" style={{ backgroundColor: s.color }} />
                <span className="font-semibold tabular-nums">{format(s.values[hover]!)}</span>
                <span className="text-muted-foreground">{s.name}</span>
              </div>
            ),
          )}
        </Tip>
      )}
    </div>
  )
}

/** Columns, one per label (spending each day, say), with the pointer's value in a tooltip. */
export function ColumnChart({
  values,
  labels,
  format,
  color = "var(--chart-1)",
  height = 140,
  xTicks,
  reference,
  tick,
  whole,
}: {
  values: number[]
  labels: string[]
  format: (n: number) => string
  color?: string
  height?: number
  xTicks?: number[]
  reference?: { value: number; label: string }
  /** A shorter label for the axis than the tooltip's (a weekday, say). */
  tick?: (i: number) => string
  /** Counts of whole things: the axis steps by whole numbers. */
  whole?: boolean
}) {
  const [ref, width] = useWidth<HTMLDivElement>()
  const [hover, setHover] = useState<number | null>(null)
  const n = values.length
  const ys = ticks(Math.max(...values, reference?.value ?? 0, 0), whole)
  const top = ys[ys.length - 1] || 1
  const w = Math.max(0, width - PAD.left - PAD.right)
  const h = height - PAD.top - PAD.bottom
  const band = n ? w / n : 0
  const bw = Math.min(24, Math.max(2, band - 2))
  const y = (v: number) => PAD.top + h - (v / top) * h
  const xs = xTicks ?? [0, Math.round((n - 1) / 2), n - 1]
  return (
    <div ref={ref} className="relative">
      {width > 0 && (
        <svg width={width} height={height} className="block touch-none" onPointerLeave={() => setHover(null)} role="img">
          {ys.map((v) => (
            <g key={v}>
              <line x1={PAD.left} x2={PAD.left + w} y1={y(v)} y2={y(v)} className="stroke-border" strokeWidth={1} />
              <text x={PAD.left - 6} y={y(v)} dy="0.32em" textAnchor="end" className="fill-muted-foreground text-[10px] tabular-nums">
                {compact(v)}
              </text>
            </g>
          ))}
          {reference && (
            <g>
              <line
                x1={PAD.left}
                x2={PAD.left + w}
                y1={y(reference.value)}
                y2={y(reference.value)}
                stroke="var(--muted-foreground)"
                strokeWidth={1}
                strokeDasharray="4 3"
              />
              <text
                x={PAD.left + w}
                y={y(reference.value) + (y(reference.value) - PAD.top < 14 ? 12 : -5)}
                textAnchor="end"
                stroke="var(--background)"
                strokeWidth={3}
                paintOrder="stroke"
                className="fill-muted-foreground text-[10px]"
              >
                {reference.label}
              </text>
            </g>
          )}
          {values.map((v, i) => {
            const cx = PAD.left + band * i + band / 2
            const bh = Math.max(0, y(0) - y(v))
            const r = Math.min(4, bh, bw / 2)
            const x0 = cx - bw / 2
            const top0 = y(0) - bh
            return (
              <g key={i} onPointerEnter={() => setHover(i)}>
                <rect x={PAD.left + band * i} y={PAD.top} width={band} height={h} fill="transparent" />
                {bh > 0 && (
                  <path
                    d={`M${x0},${y(0)}V${top0 + r}Q${x0},${top0} ${x0 + r},${top0}H${x0 + bw - r}Q${x0 + bw},${top0} ${x0 + bw},${top0 + r}V${y(0)}Z`}
                    fill={color}
                    opacity={hover == null || hover === i ? 1 : 0.55}
                  />
                )}
              </g>
            )
          })}
          {xs.map((i) => (
            <text
              key={i}
              x={PAD.left + band * i + band / 2}
              y={height - 6}
              textAnchor="middle"
              className="fill-muted-foreground text-[10px]"
            >
              {tick ? tick(i) : labels[i]}
            </text>
          ))}
        </svg>
      )}
      {hover != null && width > 0 && (
        <Tip x={PAD.left + band * hover + band / 2} width={width}>
          <div className="text-[11px] text-muted-foreground">{labels[hover]}</div>
          <div className="font-semibold tabular-nums">{format(values[hover])}</div>
        </Tip>
      )}
    </div>
  )
}

// The tooltip keeps to the top corner away from the pointer, so it never sits on what's being read.
function Tip({ x, width, children }: { x: number; width: number; children: ReactNode }) {
  const left = x > width / 2 ? PAD.left + 4 : width - 168
  return (
    <div
      className="pointer-events-none absolute top-1 z-10 w-40 rounded-md border bg-popover/90 px-2.5 py-1.5 text-xs shadow-md backdrop-blur-sm"
      style={{ left }}
    >
      {children}
    </div>
  )
}
