import { useMutation, useQuery, useQueryClient, type QueryClient } from "@tanstack/react-query"
import { Link, useNavigate } from "@tanstack/react-router"
import { Check, ChevronLeft, ChevronRight, Loader2, Play, Plus, Search, Timer, Trash2, Trophy, X } from "lucide-react"
import { useEffect, useMemo, useRef, useState, type ReactNode } from "react"
import { toast } from "sonner"
import { api, unwrap, type EntitySummary } from "@/api/client"
import type { components } from "@/api/schema"
import { useEntity } from "@/api/hooks"
import { confirmAction } from "@/components/confirm"
import { BodyMap } from "@/components/body-map"
import { ExerciseDrawing } from "@/components/exercise-drawing"
import { listAll } from "@/features/people/api"
import { drawingOf } from "./drawings"
import { LineChart } from "@/components/charts"
import { BackLink, Page, TopBar } from "@/components/page"
import { Button } from "@/components/ui/button"
import { cn } from "@/lib/utils"

type Settings = { unit: "kg" | "lb"; rest_seconds: number }
type Exercise = components["schemas"]["Exercise"]
type Entity = components["schemas"]["Entity"]

// A set as stored on a workout: weights in kilograms.
type SetRow = {
  exercise: string
  exercise_id?: string
  weight?: number
  reps?: number
  seconds?: number
  distance?: number
  rpe?: number
  warmup?: boolean
  done?: boolean
}

// A routine's exercise as stored.
type PlanRow = {
  exercise: string
  exercise_id?: string
  sets?: number
  reps?: string
  weight?: number
  seconds?: number
  rest_seconds?: number
  notes?: string
}

type WorkoutSummary = {
  id: string
  title: string
  date: string
  started_at?: string
  ended_at?: string
  minutes?: number
  set_count: number
  volume: number
  exercises: string[]
  active?: boolean
}
type ActivitySummary = {
  id: string
  title: string
  kind: string
  date: string
  minutes?: number
  distance?: number
  kcal?: number
  source?: string
}
type RoutineSummary = { id: string; title: string; days: string[]; exercises: string[]; times_done?: number; last_done?: string }
type Summary = {
  workouts: WorkoutSummary[]
  activities: ActivitySummary[]
  routines: RoutineSummary[]
  muscles: { muscle: string; sets: number }[]
  settings: Settings
  week: { workouts: number; sets: number; volume: number; activities: number; minutes: number; burned: number }
}
type History = {
  exercise: string
  exercise_id?: string
  info?: Exercise
  unit: string
  sessions: { workout_id: string; date: string; sets: string[]; best: string; e1rm?: number }[]
  heaviest?: string
  best_e1rm?: number
  most_reps?: string
  last?: { weight?: number; reps?: number; seconds?: number }[]
}

const LB = 0.45359237
const zone = () => Intl.DateTimeFormat().resolvedOptions().timeZone
const today = () => new Intl.DateTimeFormat("en-CA", { timeZone: zone() }).format(new Date())
const dayLabel = (date: string) => {
  if (date === today()) return "Today"
  const y = new Date()
  y.setDate(y.getDate() - 1)
  if (date === new Intl.DateTimeFormat("en-CA", { timeZone: zone() }).format(y)) return "Yesterday"
  return new Date(`${date}T12:00:00Z`).toLocaleDateString(undefined, { weekday: "short", month: "short", day: "numeric", timeZone: "UTC" })
}
const toUnit = (kg: number | undefined, unit: string) =>
  kg === undefined ? undefined : Math.round((unit === "lb" ? kg / LB : kg) * 10) / 10
const toKg = (v: number, unit: string) => (unit === "lb" ? Math.round(v * LB * 100) / 100 : v)
const fmt = (n: number | undefined) => (n === undefined ? "" : n.toLocaleString(undefined, { maximumFractionDigits: 1 }))
const mmss = (sec: number) => {
  const s = Math.max(0, Math.round(sec))
  const h = Math.floor(s / 3600)
  const m = Math.floor((s % 3600) / 60)
  const r = String(s % 60).padStart(2, "0")
  return h ? `${h}:${String(m).padStart(2, "0")}:${r}` : `${m}:${r}`
}

const trainingKey = ["training"] as const
const workoutsKey = ["training", "workouts"] as const
const settings: Settings = { unit: "kg", rest_seconds: 90 }

const shift = (date: string, days: number) => {
  const d = new Date(`${date}T12:00:00Z`)
  d.setUTCDate(d.getUTCDate() + days)
  return d.toISOString().slice(0, 10)
}
const text = (v: unknown) => (typeof v === "string" ? v : "")
const numOf = (v: unknown) => (typeof v === "number" ? v : undefined)
const setsOf = (w: EntitySummary) => (Array.isArray(w.properties.sets) ? (w.properties.sets as SetRow[]) : [])
const inProgress = (w: EntitySummary) => !!w.properties.started_at && !w.properties.ended_at
const isDone = (r: SetRow) => r.done !== false
const keyOf = (r: { exercise?: string; exercise_id?: string }) => r.exercise_id || `name:${(r.exercise ?? "").trim().toLowerCase()}`
const sameFold = (list: string[], s: string) => list.some((x) => x.toLowerCase() === s.toLowerCase())

const fetchWorkouts = (qc: QueryClient) =>
  qc.fetchQuery({
    queryKey: workoutsKey,
    queryFn: async () =>
      (await listAll("workout")).sort(
        (a, b) =>
          text(a.properties.date).localeCompare(text(b.properties.date)) ||
          text(a.properties.started_at).localeCompare(text(b.properties.started_at)),
      ),
    staleTime: 5_000,
  })

function exerciseInfo(qc: QueryClient, id: string | undefined, name?: string) {
  if (!id?.startsWith("ex:")) return Promise.resolve(undefined)
  return qc
    .fetchQuery({
      queryKey: ["exercise-info", id],
      staleTime: Infinity,
      queryFn: async () => {
        const find = async (q: string) =>
          ((await unwrap(api.GET("/api/v1/training/exercises", { params: { query: { q, limit: 10 } } }))) ?? []).find((e) => e.id === id)
        return (name && (await find(name))) || (await find(id.slice(3).replaceAll("-", " "))) || null
      },
    })
    .then((e) => e ?? undefined)
}

const e1rm = (weight: number, reps: number) => (reps <= 0 || weight <= 0 ? 0 : reps === 1 ? weight : weight * (1 + reps / 30))

function strength(r: SetRow, info?: Exercise) {
  const w = r.weight ?? 0
  const reps = r.reps ?? 0
  if (w > 0 && reps > 0 && (!info || info.measure === "weight")) return e1rm(w, reps)
  if (reps > 0) return (reps + w / 1000) / 1000
  if (r.distance) return r.distance / 1000
  return (r.seconds ?? 0) / 1e6
}

const clock = (sec: number) =>
  sec >= 3600
    ? `${Math.floor(sec / 3600)}:${String(Math.floor(sec / 60) % 60).padStart(2, "0")}:${String(sec % 60).padStart(2, "0")}`
    : `${Math.floor(sec / 60)}:${String(sec % 60).padStart(2, "0")}`

function setLabel(r: SetRow, unit: string) {
  const w = r.weight ?? 0
  const reps = r.reps ?? 0
  const sec = r.seconds ?? 0
  const km = r.distance ?? 0
  if (w > 0 && reps > 0) return `${toUnit(w, unit)} ${unit} × ${reps}`
  if (reps > 0) return `${reps} reps`
  if (km > 0 && sec > 0) return `${km} km in ${clock(sec)}`
  if (sec > 0) return clock(sec)
  if (km > 0) return `${km} km`
  return ""
}

async function trainingSummary(qc: QueryClient): Promise<Summary> {
  const [all, acts, plans] = await Promise.all([fetchWorkouts(qc), listAll("activity"), listAll("routine")])
  const now = today()
  const from = shift(now, -89)
  const weekFrom = shift(now, -6)
  const out: Summary = {
    workouts: [],
    activities: [],
    routines: [],
    muscles: [],
    settings,
    week: { workouts: 0, sets: 0, volume: 0, activities: 0, minutes: 0, burned: 0 },
  }
  const counted: SetRow[] = []
  for (const w of [...all].reverse()) {
    const p = w.properties
    if (text(p.date) < from) continue
    const ws: WorkoutSummary = {
      id: w.id,
      title: w.title,
      date: text(p.date),
      started_at: text(p.started_at) || undefined,
      ended_at: text(p.ended_at) || undefined,
      minutes: numOf(p.duration_minutes),
      set_count: numOf(p.set_count) ?? 0,
      volume: Math.round(numOf(p.volume) ?? 0),
      exercises: [],
      active: inProgress(w) || undefined,
    }
    for (const r of setsOf(w)) if (!sameFold(ws.exercises, r.exercise ?? "")) ws.exercises.push(r.exercise ?? "")
    if (ws.date >= weekFrom && !ws.active) {
      out.week.workouts++
      out.week.sets += ws.set_count
      out.week.volume += ws.volume
      counted.push(...setsOf(w).filter((r) => !r.warmup))
    }
    out.workouts.push(ws)
  }
  for (const a of acts
    .filter((a) => text(a.properties.date) >= from)
    .sort((a, b) => text(b.properties.date).localeCompare(text(a.properties.date)))) {
    const p = a.properties
    const as: ActivitySummary = {
      id: a.id,
      title: a.title,
      kind: text(p.kind),
      date: text(p.date),
      minutes: numOf(p.duration_minutes),
      distance: numOf(p.distance),
      kcal: numOf(p.kcal),
      source: text(p.source) || undefined,
    }
    out.activities.push(as)
    if (as.date >= weekFrom) {
      out.week.activities++
      out.week.minutes += as.minutes ?? 0
      out.week.burned += as.kcal ?? 0
    }
  }
  out.routines = plans
    .map((r) => {
      const p = r.properties
      return {
        id: r.id,
        title: r.title,
        days: text(p.days).split(",").filter(Boolean),
        exercises: (Array.isArray(p.exercises) ? (p.exercises as PlanRow[]) : []).map((x) => x.exercise).filter(Boolean),
        times_done: numOf(p.times_done),
        last_done: text(p.last_done) || undefined,
      }
    })
    .sort((a, b) => (b.last_done ?? "").localeCompare(a.last_done ?? ""))
  const ids = [...new Map(counted.filter((r) => r.exercise_id).map((r) => [r.exercise_id!, r.exercise])).entries()]
  const infos = new Map(await Promise.all(ids.map(async ([id, name]) => [id, await exerciseInfo(qc, id, name)] as const)))
  const muscles: Record<string, number> = {}
  for (const r of counted) {
    const ex = infos.get(r.exercise_id ?? "")
    if (!ex) continue
    for (const m of ex.muscles ?? []) muscles[m] = (muscles[m] ?? 0) + 1
    for (const m of ex.secondary ?? []) muscles[m] = (muscles[m] ?? 0) + 0.5
  }
  out.muscles = Object.entries(muscles)
    .filter(([m]) => m !== "cardio" && m !== "full_body")
    .map(([muscle, sets]) => ({ muscle, sets }))
    .sort((a, b) => b.sets - a.sets || a.muscle.localeCompare(b.muscle))
  return out
}

export function useTraining() {
  const qc = useQueryClient()
  return useQuery({
    queryKey: trainingKey,
    queryFn: () => trainingSummary(qc),
  })
}

async function exerciseHistory(qc: QueryClient, q: { id?: string; name?: string; limit: number; skip?: string }): Promise<History> {
  const all = await fetchWorkouts(qc)
  const unit = settings.unit
  const key = keyOf({ exercise: q.name, exercise_id: q.id })
  const named = q.name || all.flatMap(setsOf).find((r) => keyOf(r) === key)?.exercise || ""
  const info = await exerciseInfo(qc, q.id, named)
  const out: History = { exercise: info?.name ?? named, exercise_id: q.id, info, unit, sessions: [] }
  let heavy: SetRow | undefined
  let most: SetRow | undefined
  let best = 0
  for (const w of [...all].reverse()) {
    if (inProgress(w) || w.id === q.skip) continue
    const sets = setsOf(w).filter((r) => keyOf(r) === key && isDone(r) && !r.warmup)
    if (!sets.length) continue
    let top = 0
    let bestLabel = ""
    for (const r of sets) {
      const st = strength(r, info)
      if (st > top || !bestLabel) ((top = st), (bestLabel = setLabel(r, unit)))
      if ((r.weight ?? 0) > (heavy?.weight ?? 0) || ((r.weight ?? 0) === (heavy?.weight ?? 0) && (r.reps ?? 0) > (heavy?.reps ?? 0)))
        heavy = r
      if ((r.reps ?? 0) > (most?.reps ?? 0)) most = r
    }
    best = Math.max(best, top)
    out.last ??= sets.map((r) => ({
      weight: r.weight ? toUnit(r.weight, unit) : undefined,
      reps: r.reps || undefined,
      seconds: r.seconds || undefined,
    }))
    if (out.sessions.length < Math.min(Math.max(q.limit, 1), 200))
      out.sessions.push({
        workout_id: w.id,
        date: text(w.properties.date),
        sets: sets.map((r) => setLabel(r, unit)),
        best: bestLabel,
        e1rm: top >= 1 ? toUnit(top, unit) : undefined,
      })
  }
  if (heavy?.weight) out.heaviest = setLabel(heavy, unit)
  if (best >= 1) out.best_e1rm = toUnit(best, unit)
  if (most?.reps) out.most_reps = setLabel(most, unit)
  return out
}

export async function exerciseProgress(qc: QueryClient) {
  const unit = settings.unit
  const now = today()
  const from = shift(now, -89)
  const recent = shift(now, -27)
  const before = shift(now, -55)
  const all = (await fetchWorkouts(qc)).filter((w) => text(w.properties.date) >= from && !inProgress(w))
  const ids = new Map(all.flatMap(setsOf).flatMap((r) => (r.exercise_id ? [[r.exercise_id, r.exercise] as const] : [])))
  const infos = new Map(await Promise.all([...ids].map(async ([id, name]) => [id, await exerciseInfo(qc, id, name)] as const)))
  type Acc = {
    exercise: string
    exercise_id?: string
    muscles: string[]
    workouts: number
    last: string
    best?: SetRow
    top: number
    prev: number
    lastBest?: SetRow
    lastScore: number
  }
  const byKey = new Map<string, Acc>()
  for (const w of all) {
    const date = text(w.properties.date)
    const tops = new Map<string, SetRow>()
    for (const r of setsOf(w)) {
      if (!isDone(r) || r.warmup || !r.exercise) continue
      const k = keyOf(r)
      const t = tops.get(k)
      if (!t || strength(r, infos.get(r.exercise_id ?? "")) > strength(t, infos.get(t.exercise_id ?? ""))) tops.set(k, r)
    }
    for (const [k, r] of tops) {
      const info = infos.get(r.exercise_id ?? "")
      let a = byKey.get(k)
      if (!a) {
        a = {
          exercise: info?.name ?? r.exercise,
          exercise_id: r.exercise_id,
          muscles: info?.muscles ?? [],
          workouts: 0,
          last: "",
          top: 0,
          prev: 0,
          lastScore: 0,
        }
        byKey.set(k, a)
      }
      const st = strength(r, info)
      if (date >= recent) {
        if (st > a.top) ((a.top = st), (a.best = r))
      } else if (date >= before) a.prev = Math.max(a.prev, st)
      a.workouts++
      if (date > a.last) ((a.last = date), (a.lastBest = r), (a.lastScore = st))
      else if (date === a.last && st > a.lastScore) ((a.lastBest = r), (a.lastScore = st))
    }
  }
  return [...byKey.values()]
    .map((a) => ({
      exercise: a.exercise,
      exercise_id: a.exercise_id,
      muscles: a.muscles,
      workouts: a.workouts,
      last: a.last,
      best: setLabel((a.top > 0 ? a.best : a.lastBest)!, unit),
      e1rm: a.top >= 1 ? Math.round(toUnit(a.top, unit)! * 10) / 10 : undefined,
      change: a.top >= 1 && a.prev >= 1 ? Math.round((toUnit(a.top, unit)! - toUnit(a.prev, unit)!) * 10) / 10 : undefined,
    }))
    .sort((x, y) => y.workouts - x.workouts || y.last.localeCompare(x.last))
}

function lastSets(all: EntitySummary[]) {
  const out = new Map<string, SetRow[]>()
  for (const w of [...all].reverse()) {
    if (inProgress(w)) continue
    const seen = new Map<string, SetRow[]>()
    for (const r of setsOf(w)) if (isDone(r) && !r.warmup) seen.set(keyOf(r), [...(seen.get(keyOf(r)) ?? []), r])
    for (const [k, v] of seen) if (!out.has(k)) out.set(k, v)
  }
  return out
}

async function startWorkout(qc: QueryClient, routine?: string) {
  const date = today()
  const props: Record<string, unknown> = { date, started_at: new Date().toISOString() }
  let title = "Workout"
  let plan: Entity | undefined
  if (routine) {
    plan = (await unwrap(api.GET("/api/v1/entities/{id}", { params: { path: { id: routine } } }))).entity
    if (plan.type !== "routine") throw new Error(`No routine ${routine}`)
    const last = lastSets(await fetchWorkouts(qc))
    const rows: SetRow[] = []
    for (const m of (plan.properties.exercises as PlanRow[] | undefined) ?? []) {
      const prev = last.get(keyOf(m)) ?? []
      for (let i = 0; i < (m.sets && m.sets >= 1 ? m.sets : 3) && rows.length < 100; i++) {
        const row: SetRow = { exercise: m.exercise, done: false }
        if (m.exercise_id) row.exercise_id = m.exercise_id
        const ps = prev[Math.min(i, prev.length - 1)]
        const reps = ps ? ps.reps : parseInt(m.reps ?? "", 10)
        if (ps ? ps.weight : m.weight) row.weight = ps ? ps.weight : m.weight
        if (reps && reps > 0) row.reps = reps
        if (ps ? ps.seconds : m.seconds) row.seconds = ps ? ps.seconds : m.seconds
        rows.push(row)
      }
    }
    props.sets = rows
    props.routine = plan.id
    title = plan.title
  }
  const w = await unwrap(api.POST("/api/v1/entities", { body: { type: "workout", title, properties: props } }))
  if (plan) {
    const p = plan.properties
    await unwrap(
      api.PATCH("/api/v1/entities/{id}", {
        params: { path: { id: plan.id } },
        body: { properties: { times_done: (numOf(p.times_done) ?? 0) + 1, ...(date > text(p.last_done) ? { last_done: date } : {}) } },
      }),
    )
  }
  return w
}

export function useStartWorkout() {
  const navigate = useNavigate()
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (routine?: string) => startWorkout(qc, routine),
    onSuccess: (w) => {
      qc.invalidateQueries({ queryKey: trainingKey })
      navigate({ to: "/health", search: { workout: w.id } })
    },
    onError: (e) => toast.error(e.message),
  })
}

export function useNewRoutine() {
  const navigate = useNavigate()
  return useMutation({
    mutationFn: () =>
      unwrap(api.POST("/api/v1/entities", { body: { type: "routine", title: "New routine", properties: { exercises: [] } } })),
    onSuccess: (r) => navigate({ to: "/health", search: { routine: r.id } }),
    onError: (e) => toast.error(e.message),
  })
}

export function Elapsed({ since }: { since?: string }) {
  const [now, setNow] = useState(Date.now())
  useEffect(() => {
    const t = setInterval(() => setNow(Date.now()), 1000)
    return () => clearInterval(t)
  }, [])
  if (!since) return null
  return <span className="tabular-nums">{mmss((now - new Date(since).getTime()) / 1000)}</span>
}

// Consecutive sets of the same exercise, shown as one block.
function groups(rows: SetRow[]) {
  const out: { exercise: string; exercise_id?: string; idx: number[] }[] = []
  rows.forEach((r, i) => {
    const last = out.at(-1)
    if (last && last.exercise === r.exercise) last.idx.push(i)
    else out.push({ exercise: r.exercise, exercise_id: r.exercise_id, idx: [i] })
  })
  return out
}

export function WorkoutView({ id }: { id: string }) {
  const { data: entity, isLoading, error } = useEntity(id)
  const { data: summary } = useTraining()
  const settings = summary?.settings ?? { unit: "kg", rest_seconds: 90 }
  if (isLoading || !summary)
    return (
      <Page bar={<Bar />}>
        <div className="mt-16 flex justify-center text-muted-foreground">
          <Loader2 className="size-5 animate-spin" />
        </div>
      </Page>
    )
  if (error || !entity)
    return (
      <Page bar={<Bar />}>
        <p className="text-sm text-muted-foreground">This workout isn't there anymore.</p>
      </Page>
    )
  return <WorkoutEditor key={entity.id} entity={entity} settings={settings} />
}

function Bar({ children }: { children?: ReactNode }) {
  return (
    <TopBar back={<BackLink to="/health" label="Health" />}>
      <div className="flex items-center gap-2">{children}</div>
    </TopBar>
  )
}

function WorkoutEditor({ entity, settings }: { entity: Entity; settings: Settings }) {
  const qc = useQueryClient()
  const navigate = useNavigate()
  const props = entity.properties as Record<string, unknown>
  const active = !!props.started_at && !props.ended_at
  const unit = settings.unit
  const [rows, setRows] = useState<SetRow[]>(() => (props.sets as SetRow[] | undefined) ?? [])
  const [title, setTitle] = useState(entity.title)
  const [rest, setRest] = useState<{ until: number; total: number } | null>(null)
  const [picking, setPicking] = useState(false)
  const pending = useRef<ReturnType<typeof setTimeout> | null>(null)

  const patch = useMutation({
    mutationFn: (body: components["schemas"]["UpdateEntityInput"]) =>
      unwrap(api.PATCH("/api/v1/entities/{id}", { params: { path: { id: entity.id } }, body })),
    onSuccess: (e) => {
      qc.setQueryData(["entity", entity.id], e)
      qc.invalidateQueries({ queryKey: trainingKey })
    },
    onError: (e) => toast.error(e.message),
  })
  const save = (next: SetRow[]) => {
    setRows(next)
    if (pending.current) clearTimeout(pending.current)
    pending.current = setTimeout(() => patch.mutate({ properties: { sets: next } }), 600)
  }
  useEffect(
    () => () => {
      if (pending.current) clearTimeout(pending.current)
    },
    [],
  )
  const flush = () => {
    if (pending.current) clearTimeout(pending.current)
    pending.current = null
  }

  const update = (i: number, change: Partial<SetRow>) => save(rows.map((r, j) => (j === i ? { ...r, ...change } : r)))
  const toggleDone = (i: number) => {
    const done = rows[i].done === false
    update(i, { done })
    if (done && active && settings.rest_seconds > 0)
      setRest({ until: Date.now() + settings.rest_seconds * 1000, total: settings.rest_seconds })
  }
  const addSet = (g: number[]) => {
    const last = rows[g.at(-1)!]
    const next = [...rows]
    next.splice(g.at(-1)! + 1, 0, {
      exercise: last.exercise,
      exercise_id: last.exercise_id,
      weight: last.weight,
      reps: last.reps,
      seconds: last.seconds,
      done: active ? false : undefined,
    })
    save(next)
  }
  const removeSet = (i: number) => save(rows.filter((_, j) => j !== i))
  const addExercise = (e: Exercise | { name: string; id?: string }) => {
    const name = "name" in e ? e.name : ""
    save([
      ...rows,
      ...Array.from({ length: 3 }, () => ({ exercise: name, exercise_id: e.id || undefined, done: active ? false : undefined })),
    ])
    setPicking(false)
  }

  // Finishing goes straight back to Health. Sets left unticked are out, unless nothing was ticked; the toast can put
  // them back.
  const [finishing, setFinishing] = useState(false)
  const finish = async () => {
    flush()
    if (!rows.length) return discard()
    setFinishing(true)
    const ticked = rows.some((r) => r.done === true)
    const kept = rows.filter((r) => !ticked || r.done !== false).map((r) => ({ ...r, done: undefined }))
    const dropped = ticked ? rows.filter((r) => r.done === false).map((r) => ({ ...r, done: undefined })) : []
    try {
      await unwrap(
        api.PATCH("/api/v1/entities/{id}", {
          params: { path: { id: entity.id } },
          body: { title: title.trim() || entity.title, properties: { sets: kept, ended_at: new Date().toISOString() } },
        }),
      )
    } catch (e) {
      setFinishing(false)
      return toast.error(e instanceof Error ? e.message : "Couldn't finish it")
    }
    qc.invalidateQueries({ queryKey: trainingKey })
    qc.invalidateQueries({ queryKey: ["entity", entity.id] })
    toast.success(
      "Workout saved",
      dropped.length
        ? {
            description: `${dropped.length} unticked ${dropped.length === 1 ? "set" : "sets"} left out`,
            action: {
              label: "Put back",
              onClick: async () => {
                await unwrap(
                  api.PATCH("/api/v1/entities/{id}", {
                    params: { path: { id: entity.id } },
                    body: { properties: { sets: [...kept, ...dropped] } },
                  }),
                )
                qc.invalidateQueries({ queryKey: trainingKey })
                qc.invalidateQueries({ queryKey: ["entity", entity.id] })
              },
            },
          }
        : undefined,
    )
    navigate({ to: "/health", search: {} })
  }
  const discard = async () => {
    if (
      !(await confirmAction(active ? "Discard this workout?" : "Delete this workout?", {
        action: active ? "Discard" : "Delete",
        destructive: true,
      }))
    )
      return
    flush()
    await unwrap(api.DELETE("/api/v1/entities/{id}", { params: { path: { id: entity.id } } }))
    qc.invalidateQueries({ queryKey: trainingKey })
    navigate({ to: "/health", search: {} })
  }

  const blocks = groups(rows)
  const date = typeof props.date === "string" ? props.date : ""

  return (
    <Page
      bar={
        <Bar>
          <Button size="sm" variant="ghost" className="h-8 text-muted-foreground" onClick={discard}>
            <Trash2 className="size-3.5" />
            {active ? "Discard" : "Delete"}
          </Button>
          {active && (
            <Button size="sm" className="h-8" onClick={finish} disabled={patch.isPending || finishing}>
              <Check className="size-3.5" />
              Finish
            </Button>
          )}
        </Bar>
      }
    >
      <input
        value={title}
        onChange={(e) => setTitle(e.target.value)}
        onBlur={() => title.trim() && title !== entity.title && patch.mutate({ title: title.trim() })}
        aria-label="Workout name"
        className="w-full bg-transparent text-2xl font-semibold tracking-tight outline-none max-md:text-xl"
      />
      <div className="mt-1 flex flex-wrap items-center gap-x-3 text-sm text-muted-foreground">
        <span>{dayLabel(date)}</span>
        {active ? (
          <span className="inline-flex items-center gap-1">
            <Timer className="size-3.5" />
            <Elapsed since={props.started_at as string} />
          </span>
        ) : typeof props.duration_minutes === "number" ? (
          <span>{props.duration_minutes} min</span>
        ) : null}
        {typeof props.volume === "number" && props.volume > 0 && (
          <span>
            {fmt(toUnit(props.volume as number, unit))} {unit} lifted
          </span>
        )}
      </div>
      {entity.body && <p className="mt-3 text-sm whitespace-pre-wrap text-muted-foreground">{entity.body}</p>}

      <div className="mt-6 flex flex-col gap-5">
        {blocks.map((b, bi) => (
          <ExerciseBlock
            key={`${b.exercise}-${bi}`}
            name={b.exercise}
            exerciseId={b.exercise_id}
            workoutId={entity.id}
            rows={b.idx.map((i) => rows[i])}
            unit={unit}
            active={active}
            onChange={(k, change) => update(b.idx[k], change)}
            onToggle={(k) => toggleDone(b.idx[k])}
            onRemove={(k) => removeSet(b.idx[k])}
            onAdd={() => addSet(b.idx)}
          />
        ))}
      </div>

      {picking ? (
        <ExercisePicker onPick={addExercise} onClose={() => setPicking(false)} />
      ) : (
        <Button variant="outline" className="mt-5 h-11 w-full" onClick={() => setPicking(true)}>
          <Plus className="size-4" />
          Add an exercise
        </Button>
      )}

      {rest && (
        <RestBar
          rest={rest}
          onDone={() => setRest(null)}
          onAdd={(s) => setRest((r) => r && { until: r.until + s * 1000, total: r.total + s })}
        />
      )}
      {rest && <div className="h-20" />}
    </Page>
  )
}

function ExerciseBlock({
  name,
  exerciseId,
  workoutId,
  rows,
  unit,
  active,
  onChange,
  onToggle,
  onRemove,
  onAdd,
}: {
  name: string
  exerciseId?: string
  workoutId: string
  rows: SetRow[]
  unit: string
  active: boolean
  onChange: (k: number, change: Partial<SetRow>) => void
  onToggle: (k: number) => void
  onRemove: (k: number) => void
  onAdd: () => void
}) {
  const qc = useQueryClient()
  const { data: history } = useQuery({
    queryKey: ["exercise-history", exerciseId ?? name, workoutId],
    queryFn: () => exerciseHistory(qc, exerciseId ? { id: exerciseId, limit: 5, skip: workoutId } : { name, limit: 5, skip: workoutId }),
    staleTime: 60_000,
  })
  const [showHistory, setShowHistory] = useState(false)
  const measure = history?.info?.measure ?? (rows.some((r) => r.seconds) && !rows.some((r) => r.reps) ? "time" : "weight")
  const timed = measure === "time" || measure === "cardio"
  const last = history?.last ?? []
  const prev = (k: number) => {
    const p = last[k]
    if (!p) return "–"
    if (p.weight && p.reps) return `${fmt(p.weight)} × ${p.reps}`
    if (p.reps) return `${p.reps}`
    if (p.seconds) return mmss(p.seconds)
    return "–"
  }
  return (
    <section className="rounded-xl border">
      <button className="flex w-full items-center gap-3 px-3 pt-3 pb-2 text-left" onClick={() => setShowHistory((v) => !v)}>
        <ExerciseDrawing id={exerciseId ?? history?.info?.id} name={name} className="size-11 rounded-md bg-muted" />
        <span className="font-medium text-sky-700 dark:text-sky-400">{name}</span>
        {history?.best_e1rm ? (
          <span className="ml-auto inline-flex items-center gap-1 text-xs text-muted-foreground">
            <Trophy className="size-3" />
            {fmt(history.best_e1rm)} {unit} 1RM
          </span>
        ) : null}
      </button>
      {showHistory && history && (
        <div className="mx-4 mb-2 rounded-xl bg-muted/50 p-3 text-xs">
          {!history.sessions?.length ? (
            <p className="text-muted-foreground">No earlier sessions.</p>
          ) : (
            <>
              <div className="flex flex-wrap gap-x-4 gap-y-1 text-muted-foreground">
                {history.heaviest && <span>Heaviest: {history.heaviest}</span>}
                {history.most_reps && <span>Most reps: {history.most_reps}</span>}
              </div>
              <ul className="mt-2 space-y-1">
                {(history.sessions ?? []).map((s) => (
                  <li key={s.workout_id} className="flex gap-3">
                    <span className="w-20 shrink-0 text-muted-foreground">{dayLabel(s.date)}</span>
                    <span className="truncate">{(s.sets ?? []).join(", ")}</span>
                  </li>
                ))}
              </ul>
            </>
          )}
          <Link
            to="/health"
            search={{ exercise: exerciseId || name }}
            className="mt-2 inline-flex items-center gap-1 font-medium text-foreground hover:underline"
          >
            Progress and muscles <ChevronRight className="size-3.5" />
          </Link>
        </div>
      )}
      <div className="grid grid-cols-[2rem_1fr_5rem_4.5rem_2.5rem] items-center gap-x-2 px-3 pb-1 text-[11px] text-muted-foreground max-md:grid-cols-[1.5rem_1fr_4.5rem_4rem_2.5rem]">
        <span className="text-center">Set</span>
        <span>Previous</span>
        <span className="text-center">{timed ? "" : unit}</span>
        <span className="text-center">{timed ? "Time" : "Reps"}</span>
        <span />
      </div>
      {rows.map((r, k) => {
        const done = r.done !== false
        return (
          <div
            key={k}
            className={cn(
              "group grid grid-cols-[2rem_1fr_5rem_4.5rem_2.5rem] items-center gap-x-2 px-3 py-1 max-md:grid-cols-[1.5rem_1fr_4.5rem_4rem_2.5rem]",
              active && done && "bg-emerald-500/10",
            )}
          >
            <button
              className={cn("text-center text-sm tabular-nums", r.warmup ? "text-amber-600" : "text-muted-foreground")}
              title={r.warmup ? "Warm-up (tap to make it a working set)" : "Tap to mark as a warm-up"}
              onClick={() => onChange(k, { warmup: !r.warmup || undefined })}
            >
              {r.warmup ? "W" : rows.slice(0, k + 1).filter((x) => !x.warmup).length}
            </button>
            <span className="truncate text-xs text-muted-foreground tabular-nums">{prev(k)}</span>
            {timed ? (
              <span />
            ) : (
              <NumberCell
                value={toUnit(r.weight, unit)}
                onChange={(v) => onChange(k, { weight: v === undefined ? undefined : toKg(v, unit) })}
              />
            )}
            {timed ? (
              <NumberCell value={r.seconds} placeholder="sec" onChange={(v) => onChange(k, { seconds: v })} />
            ) : (
              <NumberCell value={r.reps} integer onChange={(v) => onChange(k, { reps: v })} />
            )}
            {active ? (
              <button
                aria-label={done ? "Not done" : "Done"}
                onClick={() => onToggle(k)}
                className={cn(
                  "mx-auto flex size-8 items-center justify-center rounded-md border transition-colors",
                  done ? "border-emerald-600 bg-emerald-600 text-white" : "text-muted-foreground hover:bg-muted",
                )}
              >
                <Check className="size-4" />
              </button>
            ) : (
              <button
                aria-label="Remove set"
                onClick={() => onRemove(k)}
                className="mx-auto flex size-8 items-center justify-center rounded-md text-muted-foreground opacity-0 group-hover:opacity-100 hover:bg-muted max-md:opacity-100"
              >
                <X className="size-4" />
              </button>
            )}
          </div>
        )
      })}
      <div className="flex gap-2 px-3 pt-1 pb-3">
        <Button size="sm" variant="ghost" className="h-8 flex-1 text-muted-foreground" onClick={onAdd}>
          <Plus className="size-3.5" />
          Add set
        </Button>
        {active && rows.length > 0 && (
          <Button size="sm" variant="ghost" className="h-8 text-muted-foreground" onClick={() => onRemove(rows.length - 1)}>
            Remove last
          </Button>
        )}
      </div>
    </section>
  )
}

function NumberCell({
  value,
  onChange,
  integer,
  placeholder,
}: {
  value: number | undefined
  onChange: (v: number | undefined) => void
  integer?: boolean
  placeholder?: string
}) {
  const [text, setText] = useState(value === undefined ? "" : String(value))
  useEffect(() => setText(value === undefined ? "" : String(value)), [value])
  return (
    <input
      inputMode={integer ? "numeric" : "decimal"}
      value={text}
      placeholder={placeholder ?? "–"}
      onChange={(e) => {
        const t = e.target.value.replace(integer ? /[^\d]/g : /[^\d.,]/g, "").replace(",", ".")
        setText(t)
        const n = Number(t)
        onChange(t === "" || Number.isNaN(n) ? undefined : n)
      }}
      onFocus={(e) => e.target.select()}
      className="h-9 w-full min-w-0 rounded-md bg-muted/60 px-2 text-center text-sm font-medium tabular-nums outline-none focus:ring-2 focus:ring-ring"
    />
  )
}

function RestBar({ rest, onDone, onAdd }: { rest: { until: number; total: number }; onDone: () => void; onAdd: (s: number) => void }) {
  const [now, setNow] = useState(Date.now())
  useEffect(() => {
    const t = setInterval(() => setNow(Date.now()), 250)
    return () => clearInterval(t)
  }, [])
  const left = (rest.until - now) / 1000
  useEffect(() => {
    if (left <= 0) {
      navigator.vibrate?.(300)
      onDone()
    }
  }, [left, onDone])
  return (
    <div className="fixed inset-x-0 bottom-0 z-40 border-t bg-background/95 backdrop-blur max-md:pb-[env(safe-area-inset-bottom)]">
      <div className="h-1 bg-muted">
        <div
          className="h-full bg-sky-500 transition-[width] duration-200"
          style={{ width: `${Math.max(0, (left / rest.total) * 100)}%` }}
        />
      </div>
      <div className="mx-auto flex max-w-2xl items-center gap-3 px-4 py-3">
        <Timer className="size-4 text-muted-foreground" />
        <span className="text-sm text-muted-foreground">Rest</span>
        <span className="text-xl font-semibold tabular-nums">{mmss(left)}</span>
        <Button size="sm" variant="outline" className="ml-auto h-8" onClick={() => onAdd(15)}>
          +15s
        </Button>
        <Button size="sm" variant="ghost" className="h-8" onClick={onDone}>
          Skip
        </Button>
      </div>
    </div>
  )
}

function ExercisePicker({ onPick, onClose }: { onPick: (e: Exercise | { name: string; id?: string }) => void; onClose: () => void }) {
  const [q, setQ] = useState("")
  const { data: found } = useQuery({
    queryKey: ["exercises", q.trim()],
    queryFn: () => unwrap(api.GET("/api/v1/training/exercises", { params: { query: { q: q.trim(), limit: 20 } } })),
    enabled: q.trim().length > 1,
  })
  const list = (q.trim().length > 1 ? found : []) ?? []
  return (
    <div className="mt-5 rounded-xl border">
      <div className="flex items-center gap-2 border-b px-3">
        <Search className="size-4 text-muted-foreground" />
        <input
          autoFocus
          value={q}
          onChange={(e) => setQ(e.target.value)}
          placeholder="Find an exercise, e.g. bench, rdl, pull-up"
          className="h-11 min-w-0 flex-1 bg-transparent text-sm outline-none"
        />
        <Button size="icon" variant="ghost" className="size-8" aria-label="Close" onClick={onClose}>
          <X className="size-4" />
        </Button>
      </div>
      <ul className="max-h-80 overflow-y-auto py-1">
        {list.map((e) => (
          <li key={e.id}>
            <button className="flex w-full items-center gap-3 px-3 py-1.5 text-left hover:bg-muted" onClick={() => onPick(e)}>
              <ExerciseDrawing id={e.id} name={e.name} className="size-10 rounded-md bg-muted" />
              <span className="text-sm">{e.name}</span>
              <span className="ml-auto text-xs text-muted-foreground">
                {[e.muscles?.[0], e.equipment].filter(Boolean).join(" · ").replace(/_/g, " ")}
              </span>
            </button>
          </li>
        ))}
        {q.trim().length > 1 && (
          <li>
            <button
              className="flex w-full items-center gap-2 px-3 py-2 text-left text-sm hover:bg-muted"
              onClick={() => onPick({ name: q.trim() })}
            >
              <Plus className="size-3.5" />
              Add “{q.trim()}” as it is
            </button>
          </li>
        )}
      </ul>
    </div>
  )
}

export function RoutineView({ id }: { id: string }) {
  const { data: entity, isLoading, error } = useEntity(id)
  const { data: summary } = useTraining()
  if (isLoading || !summary)
    return (
      <Page bar={<Bar />}>
        <div className="mt-16 flex justify-center text-muted-foreground">
          <Loader2 className="size-5 animate-spin" />
        </div>
      </Page>
    )
  if (error || !entity)
    return (
      <Page bar={<Bar />}>
        <p className="text-sm text-muted-foreground">This routine isn't there anymore.</p>
      </Page>
    )
  return <RoutineEditor key={entity.id} entity={entity} summary={summary} />
}

export const WEEKDAYS = [
  ["mon", "Monday"],
  ["tue", "Tuesday"],
  ["wed", "Wednesday"],
  ["thu", "Thursday"],
  ["fri", "Friday"],
  ["sat", "Saturday"],
  ["sun", "Sunday"],
] as const

// The days of the week a routine is done on, toggled with a tap.
function RoutineDays({ value, onChange }: { value: string; onChange: (days: string) => void }) {
  const [days, setDays] = useState(() => value.split(",").filter(Boolean))
  const toggle = (d: string) => {
    const next = WEEKDAYS.map(([k]) => k).filter((k) => (k === d ? !days.includes(k) : days.includes(k)))
    setDays(next)
    onChange(next.join(","))
  }
  return (
    <div className="mt-3 flex flex-wrap items-center gap-1.5">
      {WEEKDAYS.map(([k, name]) => (
        <button
          key={k}
          type="button"
          onClick={() => toggle(k)}
          aria-pressed={days.includes(k)}
          title={name}
          className={cn(
            "flex size-9 items-center justify-center rounded-full border text-xs font-medium",
            days.includes(k) ? "border-foreground bg-foreground text-background" : "text-muted-foreground hover:bg-accent",
          )}
        >
          {name.slice(0, 2)}
        </button>
      ))}
      <span className="ml-1 text-xs text-muted-foreground">
        {days.length ? `Every ${days.map((d) => WEEKDAYS.find(([k]) => k === d)![1]).join(", ")}` : "No set days"}
      </span>
    </div>
  )
}

function RoutineEditor({ entity, summary }: { entity: Entity; summary: Summary }) {
  const qc = useQueryClient()
  const navigate = useNavigate()
  const unit = summary.settings.unit
  const [rows, setRows] = useState<PlanRow[]>(
    () => ((entity.properties as Record<string, unknown>).exercises as PlanRow[] | undefined) ?? [],
  )
  const [title, setTitle] = useState(entity.title)
  const [picking, setPicking] = useState(false)
  const pending = useRef<ReturnType<typeof setTimeout> | null>(null)
  const activeWorkout = useMemo(() => (summary.workouts ?? []).find((w) => w.active), [summary])

  const patch = useMutation({
    mutationFn: (body: components["schemas"]["UpdateEntityInput"]) =>
      unwrap(api.PATCH("/api/v1/entities/{id}", { params: { path: { id: entity.id } }, body })),
    onSuccess: (e) => {
      qc.setQueryData(["entity", entity.id], e)
      qc.invalidateQueries({ queryKey: trainingKey })
    },
    onError: (e) => toast.error(e.message),
  })
  const save = (next: PlanRow[]) => {
    setRows(next)
    if (pending.current) clearTimeout(pending.current)
    pending.current = setTimeout(() => patch.mutate({ properties: { exercises: next } }), 600)
  }
  const start = useMutation({
    mutationFn: () => startWorkout(qc, entity.id),
    onSuccess: (w) => {
      qc.invalidateQueries({ queryKey: trainingKey })
      navigate({ to: "/health", search: { workout: w.id } })
    },
    onError: (e) => toast.error(e.message),
  })
  const remove = async () => {
    if (!(await confirmAction("Delete this routine?", { action: "Delete", destructive: true }))) return
    await unwrap(api.DELETE("/api/v1/entities/{id}", { params: { path: { id: entity.id } } }))
    qc.invalidateQueries({ queryKey: trainingKey })
    navigate({ to: "/health", search: {} })
  }
  const move = (i: number, by: number) => {
    const j = i + by
    if (j < 0 || j >= rows.length) return
    const next = [...rows]
    ;[next[i], next[j]] = [next[j], next[i]]
    save(next)
  }

  return (
    <Page
      bar={
        <Bar>
          <Button size="sm" variant="ghost" className="h-8 text-muted-foreground" onClick={remove}>
            <Trash2 className="size-3.5" />
            Delete
          </Button>
          <Button
            size="sm"
            className="h-8"
            onClick={() => start.mutate()}
            disabled={start.isPending || rows.length === 0 || !!activeWorkout}
          >
            <Play className="size-3.5" />
            Start
          </Button>
        </Bar>
      }
    >
      <input
        value={title}
        onChange={(e) => setTitle(e.target.value)}
        onBlur={() => title.trim() && title !== entity.title && patch.mutate({ title: title.trim() })}
        aria-label="Routine name"
        className="w-full bg-transparent text-2xl font-semibold tracking-tight outline-none max-md:text-xl"
      />
      {activeWorkout && <p className="mt-1 text-xs text-muted-foreground">Finish the workout in progress to start another.</p>}
      <RoutineDays
        value={String((entity.properties as Record<string, unknown>).days ?? "")}
        onChange={(days) => patch.mutate({ properties: { days } })}
      />

      <div className="mt-6 flex flex-col gap-3">
        {rows.map((r, i) => (
          <div key={i} className="rounded-xl border p-3">
            <div className="flex items-center gap-3">
              <ExerciseDrawing id={r.exercise_id} name={r.exercise} className="size-10 rounded-md bg-muted" />
              <span className="font-medium">{r.exercise}</span>
              <div className="ml-auto flex items-center">
                <Button size="icon" variant="ghost" className="size-7" aria-label="Move up" disabled={i === 0} onClick={() => move(i, -1)}>
                  <ChevronLeft className="size-4 rotate-90" />
                </Button>
                <Button
                  size="icon"
                  variant="ghost"
                  className="size-7"
                  aria-label="Move down"
                  disabled={i === rows.length - 1}
                  onClick={() => move(i, 1)}
                >
                  <ChevronLeft className="size-4 -rotate-90" />
                </Button>
                <Button
                  size="icon"
                  variant="ghost"
                  className="size-7"
                  aria-label="Remove"
                  onClick={() => save(rows.filter((_, j) => j !== i))}
                >
                  <X className="size-4" />
                </Button>
              </div>
            </div>
            <div className="mt-2 grid grid-cols-4 gap-2 text-xs text-muted-foreground">
              <label className="flex flex-col gap-1">
                Sets
                <NumberCell value={r.sets} integer onChange={(v) => save(rows.map((x, j) => (j === i ? { ...x, sets: v } : x)))} />
              </label>
              <label className="flex flex-col gap-1">
                Reps
                <input
                  value={r.reps ?? ""}
                  placeholder="8-12"
                  onChange={(e) => save(rows.map((x, j) => (j === i ? { ...x, reps: e.target.value || undefined } : x)))}
                  className="h-9 w-full min-w-0 rounded-md bg-muted/60 px-2 text-center text-sm font-medium text-foreground tabular-nums outline-none focus:ring-2 focus:ring-ring"
                />
              </label>
              <label className="flex flex-col gap-1">
                {unit}
                <NumberCell
                  value={toUnit(r.weight, unit)}
                  onChange={(v) => save(rows.map((x, j) => (j === i ? { ...x, weight: v === undefined ? undefined : toKg(v, unit) } : x)))}
                />
              </label>
              <label className="flex flex-col gap-1">
                Rest (s)
                <NumberCell
                  value={r.rest_seconds}
                  integer
                  onChange={(v) => save(rows.map((x, j) => (j === i ? { ...x, rest_seconds: v } : x)))}
                />
              </label>
            </div>
          </div>
        ))}
      </div>
      {picking ? (
        <ExercisePicker
          onPick={(e) => {
            save([...rows, { exercise: e.name, exercise_id: e.id || undefined, sets: 3, reps: "8-12" }])
            setPicking(false)
          }}
          onClose={() => setPicking(false)}
        />
      ) : (
        <Button variant="outline" className="mt-4 h-11 w-full" onClick={() => setPicking(true)}>
          <Plus className="size-4" />
          Add an exercise
        </Button>
      )}
      {entity.body && <p className="mt-6 text-sm whitespace-pre-wrap text-muted-foreground">{entity.body}</p>}
    </Page>
  )
}

export function LogActivityForm({ onDone }: { onDone: () => void }) {
  const qc = useQueryClient()
  const [kind, setKind] = useState("")
  const [minutes, setMinutes] = useState("")
  const [km, setKm] = useState("")
  const log = useMutation({
    mutationFn: async () => {
      const k = kind.trim().toLowerCase()
      const distance = Number(km.replace(",", ".")) || undefined
      const name = k.charAt(0).toUpperCase() + k.slice(1)
      const activity = await unwrap(
        api.POST("/api/v1/entities", {
          body: {
            type: "activity",
            title: distance ? `${name}, ${Math.round(distance * 10) / 10} km` : name,
            properties: { kind: k, date: today(), duration_minutes: Number(minutes) || undefined, distance },
          },
        }),
      )
      return { activity }
    },
    onSuccess: (r) => {
      toast.success(r.activity.title + (r.activity.properties.kcal ? `: ${fmt(r.activity.properties.kcal as number)} kcal` : ""))
      qc.invalidateQueries({ queryKey: trainingKey })
      qc.invalidateQueries({ queryKey: ["nutrition"] })
      onDone()
    },
    onError: (e) => toast.error(e.message),
  })
  const field = "h-9 min-w-0 rounded-md border bg-transparent px-3 text-sm"
  return (
    <form
      className="flex flex-wrap items-center gap-2"
      onSubmit={(e) => {
        e.preventDefault()
        if (kind.trim()) log.mutate()
      }}
    >
      <input
        autoFocus
        className={cn(field, "w-40")}
        placeholder="Running, football…"
        value={kind}
        onChange={(e) => setKind(e.target.value)}
      />
      <input
        inputMode="numeric"
        className={cn(field, "w-24")}
        placeholder="Minutes"
        value={minutes}
        onChange={(e) => setMinutes(e.target.value.replace(/\D/g, ""))}
      />
      <input
        inputMode="decimal"
        className={cn(field, "w-24")}
        placeholder="km"
        value={km}
        onChange={(e) => setKm(e.target.value.replace(/[^\d.,]/g, ""))}
      />
      <Button size="sm" type="submit" disabled={!kind.trim() || log.isPending}>
        Log
      </Button>
    </form>
  )
}

const muscleLabel = (m: string) => (m.charAt(0).toUpperCase() + m.slice(1)).replaceAll("_", " ")

/** One exercise: the muscles it works on the body, its estimated one-rep max over time, its bests and every session. */
export function ExerciseView({ exercise }: { exercise: string }) {
  const byId = exercise.startsWith("ex:")
  const qc = useQueryClient()
  const { data: h } = useQuery({
    queryKey: ["exercise-history", exercise, "all"],
    queryFn: () => exerciseHistory(qc, byId ? { id: exercise, limit: 200 } : { name: exercise, limit: 200 }),
  })
  if (!h) return null
  const sessions = [...(h.sessions ?? [])].reverse()
  const withE1 = sessions.filter((s) => s.e1rm)
  const info = h.info
  const load: Record<string, number> = {}
  for (const m of info?.secondary ?? []) load[m] = 0.45
  for (const m of info?.muscles ?? []) load[m] = 1
  return (
    <Page bar={<Bar />}>
      <div className="grid grid-cols-1 items-start gap-6 lg:grid-cols-[minmax(0,1fr)_18rem]">
        <div className="min-w-0">
          <h1 className="text-2xl font-semibold tracking-tight max-md:text-xl">{h.exercise || info?.name || exercise}</h1>
          <div className="mt-2 flex flex-wrap gap-1.5">
            {info?.equipment && (
              <span className="rounded-full bg-muted px-2.5 py-0.5 text-xs text-muted-foreground">{muscleLabel(info.equipment)}</span>
            )}
            {(info?.muscles ?? []).map((m) => (
              <span key={m} className="rounded-full bg-chart-5/15 px-2.5 py-0.5 text-xs font-medium text-chart-5">
                {muscleLabel(m)}
              </span>
            ))}
            {(info?.secondary ?? []).map((m) => (
              <span key={m} className="rounded-full border px-2.5 py-0.5 text-xs text-muted-foreground">
                {muscleLabel(m)}
              </span>
            ))}
          </div>
          <dl className="mt-6 grid grid-cols-2 gap-3 sm:grid-cols-4">
            {[
              ["Best 1RM", h.best_e1rm ? `${fmt(h.best_e1rm)} ${h.unit}` : "–"],
              ["Heaviest", h.heaviest || "–"],
              ["Most reps", h.most_reps || "–"],
              ["Sessions", String(sessions.length)],
            ].map(([k, v]) => (
              <div key={k} className="rounded-2xl border bg-card p-3">
                <dt className="text-xs text-muted-foreground">{k}</dt>
                <dd className="mt-0.5 truncate font-semibold tabular-nums">{v}</dd>
              </div>
            ))}
          </dl>
          {withE1.length >= 2 && (
            <section className="mt-6 rounded-2xl border bg-card p-5">
              <h2 className="mb-3 text-sm font-semibold">Estimated one-rep max</h2>
              <LineChart
                series={[{ name: "1RM", values: withE1.map((s) => s.e1rm ?? null), color: "var(--chart-5)", wash: true }]}
                labels={withE1.map((s) => dayLabel(s.date))}
                format={(n) => `${fmt(n)} ${h.unit}`}
                zeroBased={false}
                height={200}
              />
            </section>
          )}
          <section className="mt-6 rounded-2xl border bg-card p-5">
            <h2 className="mb-2 text-sm font-semibold">Sessions</h2>
            {sessions.length === 0 ? (
              <p className="text-sm text-muted-foreground">Not done yet.</p>
            ) : (
              <ul className="divide-y">
                {[...sessions].reverse().map((s) => (
                  <li key={s.workout_id} className="flex items-baseline gap-3 py-2 text-sm">
                    <Link
                      to="/health"
                      search={{ workout: s.workout_id }}
                      className="w-24 shrink-0 text-muted-foreground hover:text-foreground"
                    >
                      {dayLabel(s.date)}
                    </Link>
                    <span className="min-w-0 flex-1 truncate">{(s.sets ?? []).join(", ")}</span>
                    {s.e1rm ? (
                      <span className="shrink-0 text-xs text-muted-foreground tabular-nums">
                        {fmt(s.e1rm)} {h.unit}
                      </span>
                    ) : null}
                  </li>
                ))}
              </ul>
            )}
          </section>
        </div>
        {info && (
          <aside className="flex flex-col gap-4 lg:sticky lg:top-6">
            {drawingOf(info.id) && (
              <figure className="rounded-2xl border bg-card p-4">
                <ExerciseDrawing id={info.id} name={info.name} animate className="mx-auto w-full max-w-64 rounded-xl bg-muted" />
                <figcaption className="mt-3 text-[11px] text-muted-foreground">
                  Drawing:{" "}
                  <a
                    href="https://github.com/bryllim/workout-guide"
                    target="_blank"
                    rel="noreferrer"
                    className="underline underline-offset-2"
                  >
                    Workout Guide
                  </a>{" "}
                  from{" "}
                  <a href="https://github.com/everkinetic/data" target="_blank" rel="noreferrer" className="underline underline-offset-2">
                    Everkinetic
                  </a>
                  ,{" "}
                  <a
                    href="https://creativecommons.org/licenses/by-sa/4.0/"
                    target="_blank"
                    rel="noreferrer"
                    className="underline underline-offset-2"
                  >
                    CC BY-SA 4.0
                  </a>
                </figcaption>
              </figure>
            )}
            <div className="rounded-2xl border bg-card p-5">
              <h2 className="mb-3 text-sm font-semibold">What it works</h2>
              <BodyMap load={load} />
              <p className="mt-3 text-xs text-muted-foreground">Darker: the main muscles. Lighter: the ones that help.</p>
            </div>
          </aside>
        )}
      </div>
    </Page>
  )
}
