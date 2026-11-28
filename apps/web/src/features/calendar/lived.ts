import { useQuery } from "@tanstack/react-query"
import { addDays, format, getDaysInMonth, parseISO } from "date-fns"
import { api, unwrap, type EntitySummary } from "@/api/client"
import { dayKey } from "./events"

export type Lived = { ate?: boolean; spent?: boolean; trained?: boolean }

type LedgerType = "meal" | "transaction" | "money_account" | "workout" | "activity"

const area: Record<LedgerType, string> = {
  meal: "nutrition",
  transaction: "money",
  money_account: "money",
  workout: "training",
  activity: "training",
}

const text = (v: unknown) => (typeof v === "string" && v ? v : undefined)
const num = (v: unknown) => (typeof v === "number" ? v : undefined)

function useLedger(type: LedgerType) {
  return useQuery({
    queryKey: [area[type], "entities", type],
    queryFn: async () => (await unwrap(api.GET("/api/v1/entities", { params: { query: { type, limit: 500 } } }))) ?? [],
    throwOnError: false,
  })
}

export type Meal = { id: string; title: string; date?: string; meal?: string; eaten_at?: string; totals: { kcal?: number } }

export const asMeal = (e: EntitySummary): Meal => ({
  id: e.id,
  title: e.title,
  date: text(e.properties.date),
  meal: text(e.properties.meal),
  eaten_at: text(e.properties.eaten_at),
  totals: { kcal: num(e.properties.kcal) },
})

export function useMeals() {
  const { data } = useLedger("meal")
  return (data ?? []).map(asMeal)
}

export function useFoodDay(date: string) {
  return useQuery({
    queryKey: ["nutrition", "day", date],
    queryFn: () => unwrap(api.GET("/api/v1/food/day", { params: { query: { date } } })),
    throwOnError: false,
  })
}

export type Transaction = {
  id: string
  title: string
  amount: number
  currency: string
  kind: string
  date: string
  category?: string
  account?: string
}

export function useTransactions(): Transaction[] {
  const { data: txs } = useLedger("transaction")
  const { data: accounts } = useLedger("money_account")
  const names = new Map((accounts ?? []).map((a) => [a.id, a.title]))
  return (txs ?? []).map((t) => {
    const p = t.properties
    const account = text(p.account)
    return {
      id: t.id,
      title: t.title,
      amount: num(p.amount) ?? 0,
      currency: text(p.currency) ?? "",
      kind: text(p.kind) ?? "spending",
      date: text(p.date) ?? "",
      category: text(p.category),
      account: account ? names.get(account) : undefined,
    }
  })
}

export function spentByDay(tx: Transaction[], month: string) {
  const days = Array.from({ length: getDaysInMonth(parseISO(`${month}-01`)) }, () => 0)
  for (const t of tx) if (t.kind === "spending" && t.date.startsWith(month)) days[Number(t.date.slice(8, 10)) - 1] += t.amount
  return days
}

export function useMoneySummary(month: string) {
  return useQuery({
    queryKey: ["money", "summary", month],
    queryFn: () => unwrap(api.GET("/api/v1/money/summary", { params: { query: { month } } })),
    throwOnError: false,
  })
}

type Workout = {
  id: string
  title: string
  date: string
  started_at?: string
  active: boolean
  minutes?: number
  set_count?: number
  exercises: string[]
}

type Moved = { id: string; title: string; kind?: string; date: string; minutes?: number; distance?: number; kcal?: number }

export function useTrainingLog() {
  const { data: w } = useLedger("workout")
  const { data: a } = useLedger("activity")
  const workouts: Workout[] = (w ?? []).map((e) => {
    const p = e.properties
    const names: string[] = []
    for (const s of Array.isArray(p.sets) ? (p.sets as Record<string, unknown>[]) : []) {
      const n = text(s.exercise)
      if (n && !names.some((x) => x.toLowerCase() === n.toLowerCase())) names.push(n)
    }
    return {
      id: e.id,
      title: e.title,
      date: text(p.date) ?? "",
      started_at: text(p.started_at),
      active: !!text(p.started_at) && !text(p.ended_at),
      minutes: num(p.duration_minutes),
      set_count: num(p.set_count),
      exercises: names,
    }
  })
  const activities: Moved[] = (a ?? []).map((e) => {
    const p = e.properties
    return {
      id: e.id,
      title: e.title,
      kind: text(p.kind),
      date: text(p.date) ?? "",
      minutes: num(p.duration_minutes),
      distance: num(p.distance),
      kcal: num(p.kcal),
    }
  })
  const weekFrom = dayKey(addDays(new Date(), -6))
  return {
    loaded: w !== undefined,
    workouts,
    activities,
    week: { workouts: workouts.filter((x) => x.date >= weekFrom && !x.active).length },
  }
}

export function useRecentNotes() {
  return useQuery({
    queryKey: ["notes", "recent"],
    queryFn: async () => (await unwrap(api.GET("/api/v1/entities", { params: { query: { type: "note", limit: 200 } } }))) ?? [],
    throwOnError: false,
  })
}

/** What was written down on each day of a month's grid: whether anything was eaten, spent or trained. The past of
 * the calendar fills itself from the ledgers. */
export function useLived(gridStart: Date, anchor: Date): Map<string, Lived> {
  const first = dayKey(gridStart)
  const end = dayKey(addDays(gridStart, 41))
  const month = format(anchor, "yyyy-MM")
  const meals = useMeals()
  const tx = useTransactions()
  const training = useTrainingLog()
  const out = new Map<string, Lived>()
  const at = (d: string) => out.get(d) ?? out.set(d, {}).get(d)!
  const inGrid = (d?: string): d is string => !!d && d >= first && d <= end
  for (const m of meals) if (inGrid(m.date)) at(m.date).ate = true
  spentByDay(tx, month).forEach((v, i) => {
    if (v > 0) at(`${month}-${String(i + 1).padStart(2, "0")}`).spent = true
  })
  for (const w of training.workouts) if (inGrid(w.date)) at(w.date).trained = true
  for (const a of training.activities) if (inGrid(a.date)) at(a.date).trained = true
  return out
}
