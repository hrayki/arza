import { useQuery } from "@tanstack/react-query"
import { api, unwrap } from "@/api/client"
import { Card } from "@/components/page"
import { listAll, today, toKg, toUnit, useWeightUnit, type Unit } from "@/features/training/training-page"

type Point = { id: string; date: string; weight?: number }
type HealthDay = { date: string; steps?: number }
type Trend = { latest?: number; weekly_change?: number }
type Body = { measurements: Point[]; days: HealthDay[]; trend: Trend }

const shift = (date: string, days: number) => {
  const d = new Date(`${date}T12:00:00Z`)
  d.setUTCDate(d.getUTCDate() + days)
  return d.toISOString().slice(0, 10)
}
const fmt = (n: number | undefined, digits = 1) => (n === undefined ? "–" : n.toLocaleString(undefined, { maximumFractionDigits: digits }))
const shortDate = (date: string) =>
  new Date(`${date}T12:00:00Z`).toLocaleDateString(undefined, { month: "short", day: "numeric", timeZone: "UTC" })

export const bodyKey = ["body"] as const

const numOf = (v: unknown) => (typeof v === "number" ? v : undefined)
const byDate = <T extends { date: string }>(a: T, b: T) => a.date.localeCompare(b.date)

function weightTrend(points: Point[], now: string): Trend {
  const t: Trend = {}
  const from = shift(now, -30)
  const pts: { day: number; kg: number }[] = []
  for (const p of points) {
    if (!p.weight || p.weight <= 0 || p.date > now) continue
    t.latest = p.weight
    if (p.date >= from) pts.push({ day: (Date.parse(p.date) - Date.parse(now)) / 864e5, kg: p.weight })
  }
  if (pts.length < 3 || pts[pts.length - 1].day - pts[0].day < 10) return t
  let sx = 0
  let sy = 0
  let sxx = 0
  let sxy = 0
  for (const p of pts) {
    sx += p.day
    sy += p.kg
    sxx += p.day * p.day
    sxy += p.day * p.kg
  }
  const den = pts.length * sxx - sx * sx
  if (den === 0) return t
  const slope = (pts.length * sxy - sx * sy) / den
  t.weekly_change = Math.round(slope * 7 * 100) / 100
  return t
}

async function fetchBody(): Promise<Body> {
  const [ms, hd] = await Promise.all([listAll("measurement"), listAll("health_day")])
  const now = today()
  const all = ms
    .map((m): Point => {
      const p = m.properties as Record<string, unknown>
      return { id: m.id, date: String(p.date ?? ""), weight: numOf(p.weight) }
    })
    .filter((p) => p.date)
    .sort(byDate)
  const days = hd
    .map((d): HealthDay => {
      const p = d.properties as Record<string, unknown>
      return { date: String(p.date ?? ""), steps: numOf(p.steps) }
    })
    .filter((d) => d.date >= shift(now, -13))
    .sort(byDate)
  return { measurements: all.filter((p) => p.date >= shift(now, -89)), days, trend: weightTrend(all, now) }
}

export function useBody() {
  return useQuery({ queryKey: bodyKey, queryFn: fetchBody })
}

export async function logWeight(weight: number, unit: Unit) {
  const date = today()
  const kg = toKg(weight, unit)
  const same = (await listAll("measurement")).filter((m) => m.properties.date === date)
  if (same.length)
    return unwrap(api.PATCH("/api/v1/entities/{id}", { params: { path: { id: same[0].id } }, body: { properties: { weight: kg } } }))
  return unwrap(api.POST("/api/v1/entities", { body: { type: "measurement", title: "Measurements", properties: { date, weight: kg } } }))
}

export function WeightCard({ body }: { body: Body }) {
  const unit = useWeightUnit()
  const points = (body.measurements ?? []).filter((m) => m.weight !== undefined)
  return (
    <Card title="Weight" action={<span className="tabular-nums">Last 90 days</span>}>
      <WeightChart points={points} unit={unit} />
    </Card>
  )
}

function WeightChart({ points, unit }: { points: Point[]; unit: Unit }) {
  const W = 600
  const H = 140
  const pad = 6
  const xs = points.map((p) => new Date(`${p.date}T12:00:00Z`).getTime())
  const ys = points.map((p) => toUnit(p.weight, unit)!)
  const lo = Math.min(...ys) - 0.5
  const hi = Math.max(...ys) + 0.5
  const x0 = xs[0]
  const x1 = Math.max(xs.at(-1)!, x0 + 1)
  const X = (v: number) => pad + ((v - x0) / (x1 - x0)) * (W - 2 * pad)
  const Y = (v: number) => pad + (1 - (v - lo) / (hi - lo)) * (H - 2 * pad)
  const smooth = ys.map((v, i) => {
    if (ys.length < 7) return v
    const s = ys.slice(Math.max(0, i - 3), i + 4)
    return s.reduce((a, b) => a + b, 0) / s.length
  })
  return (
    <div>
      <svg viewBox={`0 0 ${W} ${H}`} className="h-36 w-full" preserveAspectRatio="none" role="img" aria-label="Weight, last 90 days">
        <polyline
          points={smooth.map((v, i) => `${X(xs[i])},${Y(v)}`).join(" ")}
          fill="none"
          className="stroke-foreground"
          strokeWidth={2}
          vectorEffect="non-scaling-stroke"
        />
        {ys.map((v, i) => (
          <circle key={i} cx={X(xs[i])} cy={Y(v)} r={2.5} className="fill-muted-foreground/50" />
        ))}
      </svg>
      <div className="mt-1 flex justify-between text-[11px] text-muted-foreground tabular-nums">
        <span>{shortDate(points[0].date)}</span>
        <span>
          {fmt(lo + 0.5)}–{fmt(hi - 0.5)} {unit}
        </span>
        <span>{shortDate(points.at(-1)!.date)}</span>
      </div>
    </div>
  )
}
