import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Link, Navigate, useNavigate, useSearch } from "@tanstack/react-router"
import { addDays, format, formatDistanceToNowStrict, parseISO, startOfWeek } from "date-fns"
import {
  Activity,
  Check,
  ChevronRight,
  Dumbbell,
  Footprints,
  HeartPulse,
  Loader2,
  Moon,
  Play,
  Plus,
  Ruler,
  Scale,
  Timer,
  TrendingDown,
  TrendingUp,
} from "lucide-react"
import { useState, type ComponentType, type ReactNode } from "react"
import { toast } from "sonner"
import { BodyMap } from "@/components/body-map"
import { ColumnChart } from "@/components/charts"
import { ExerciseDrawing } from "@/components/exercise-drawing"
import { Card, CardLink, IconChip, Page, PageActions, PageHeader, PageTools } from "@/components/page"
import { WeekStrip } from "@/components/week-strip"
import { Button } from "@/components/ui/button"
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { bodyKey, logWeight, Measurements, useBody, WeightCard } from "@/features/body/body-page"
import { dayLabel, num, today, useNutrition } from "@/features/food/food-page"
import {
  WEEKDAYS,
  Elapsed,
  ExerciseView,
  exerciseProgress,
  LogActivityForm,
  RoutineView,
  useNewRoutine,
  useStartWorkout,
  useTraining,
  WorkoutView,
} from "@/features/training/training-page"
import { drawingOf } from "@/features/training/drawings"
import { cn, plural } from "@/lib/utils"

export type HealthSearch = {
  date?: string
  workout?: string
  routine?: string
  exercise?: string
  recipe?: string
  view?: "body" | "workouts"
}
// recipe: an old link to a recipe, which lives in Food now.

export function HealthPage() {
  const search = useSearch({ strict: false }) as HealthSearch
  if (search.workout) return <WorkoutView key={search.workout} id={search.workout} />
  if (search.routine) return <RoutineView key={search.routine} id={search.routine} />
  if (search.exercise) return <ExerciseView key={search.exercise} exercise={search.exercise} />
  if (search.recipe) return <Navigate to="/food" search={{ recipe: search.recipe }} replace />
  return <Health search={search} />
}

const views = [
  ["today", "Today"],
  ["workouts", "Workouts"],
] as const

// Each of the body's numbers wears one colour and icon, in its tile, its chart and its row.
const METRIC = {
  training: { icon: Dumbbell, color: "var(--chart-5)" },
  active: { icon: Timer, color: "var(--chart-2)" },
  weight: { icon: Scale, color: "var(--chart-1)" },
  steps: { icon: Footprints, color: "var(--chart-4)" },
  sleep: { icon: Moon, color: "var(--chart-3)" },
  heart: { icon: HeartPulse, color: "var(--status-critical)" },
}

const hourOf = (at?: string) => {
  if (!at) return undefined
  const d = new Date(at)
  return d.getHours() + d.getMinutes() / 60
}
const LB = 0.45359237
const shown = (kg: number | undefined, unit: string) =>
  kg === undefined ? undefined : Math.round((unit === "lb" ? kg / LB : kg) * 10) / 10

function Health({ search }: { search: HealthSearch }) {
  const navigate = useNavigate()
  // "body" is the old Body tab: Today, with the details open.
  const view = search.view === "workouts" ? "workouts" : "today"
  const [sheet, setSheet] = useState<"measurements" | null>(null)
  const date = search.date && /^\d{4}-\d{2}-\d{2}$/.test(search.date) ? search.date : today()
  const go = (patch: HealthSearch) => navigate({ to: "/health", search: { ...search, ...patch } })
  const { data: training } = useTraining()
  const { data: body } = useBody()
  const start = useStartWorkout()
  const [logging, setLogging] = useState<"weight" | "activity" | null>(null)
  const active = (training?.workouts ?? []).find((w) => w.active)
  const unit = body?.unit ?? "kg"

  return (
    <Page>
      <PageHeader
        title="Health"
        tabs={{
          value: view,
          options: views,
          onChange: (v) => go({ view: v === "today" ? undefined : v, date: v === "today" ? search.date : undefined }),
        }}
      />
      {active && (
        <Link
          to="/health"
          search={{ workout: active.id }}
          className="mb-6 flex items-center gap-3 rounded-2xl bg-foreground p-4 text-background"
        >
          <Dumbbell className="size-5" />
          <div className="min-w-0 flex-1">
            <div className="truncate font-medium">{active.title}</div>
            <div className="text-sm opacity-70">
              In progress · <Elapsed since={active.started_at} />
            </div>
          </div>
          <span className="text-sm font-medium">Continue</span>
        </Link>
      )}
      {view === "today" && (
        <Today
          date={date}
          onDate={(d) => go({ date: d === today() ? undefined : d })}
          logMenu={
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button size="sm" className="h-8">
                  <Plus className="size-3.5" /> Log
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end" className="w-48">
                <DropdownMenuItem
                  onSelect={() => (active ? navigate({ to: "/health", search: { workout: active.id } }) : start.mutate(undefined))}
                >
                  <Dumbbell className="size-4" /> {active ? "Back to your workout" : "Workout"}
                </DropdownMenuItem>
                <DropdownMenuItem onSelect={() => setLogging("activity")}>
                  <Footprints className="size-4" /> Activity
                </DropdownMenuItem>
                <DropdownMenuSeparator />
                <DropdownMenuItem onSelect={() => setLogging("weight")}>
                  <Scale className="size-4" /> Weight
                </DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          }
          onWorkouts={() => go({ view: "workouts", date: undefined })}
          onSheet={setSheet}
        />
      )}
      {view === "workouts" && <Workouts />}
      {body && (
        <Dialog open={sheet !== null} onOpenChange={(o) => !o && setSheet(null)}>
          <DialogContent className="max-h-[85vh] overflow-y-auto sm:max-w-xl">
            <DialogHeader>
              <DialogTitle>Measurements</DialogTitle>
            </DialogHeader>
            <Measurements body={body} />
          </DialogContent>
        </Dialog>
      )}
      <Dialog open={logging !== null} onOpenChange={(o) => !o && setLogging(null)}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>{logging === "weight" ? "Log your weight" : "Log an activity"}</DialogTitle>
          </DialogHeader>
          {logging === "weight" ? (
            <LogWeight unit={unit} onDone={() => setLogging(null)} />
          ) : (
            <LogActivityForm onDone={() => setLogging(null)} />
          )}
        </DialogContent>
      </Dialog>
    </Page>
  )
}

const iso = (d: Date) => format(d, "yyyy-MM-dd")

function Today({
  date,
  onDate,
  logMenu,
  onWorkouts,
  onSheet,
}: {
  date: string
  onDate: (d: string) => void
  logMenu: ReactNode
  onWorkouts: () => void
  onSheet: (s: "measurements") => void
}) {
  const { data: nutrition, isLoading } = useNutrition(date)
  const { data: training } = useTraining()
  const { data: body } = useBody()
  const unit = body?.unit ?? "kg"
  const day = (nutrition?.days ?? []).at(-1)
  const monday = startOfWeek(parseISO(date), { weekStartsOn: 1 })
  const workouts = (training?.workouts ?? []).filter((w) => !w.active)
  const activities = training?.activities ?? []
  const trained = (d: string) => workouts.some((w) => w.date === d) || activities.some((a) => a.date === d)

  const entries: { at: number; key: string; node: ReactNode }[] = []
  for (const w of workouts.filter((w) => w.date === date)) {
    entries.push({
      at: hourOf(w.started_at) ?? 12,
      key: w.id,
      node: (
        <Moment
          look={METRIC.training}
          title={w.title}
          detail={[w.minutes ? `${w.minutes} min` : "", plural(w.set_count, "set")].filter(Boolean).join(" · ")}
          to={{ workout: w.id }}
        />
      ),
    })
  }
  for (const a of activities.filter((a) => a.date === date)) {
    entries.push({
      at: 17,
      key: a.id,
      node: (
        <Moment
          look={{ icon: Activity, color: METRIC.active.color }}
          title={a.title}
          detail={[a.minutes ? `${a.minutes} min` : "", a.kcal ? `${num(a.kcal)} kcal` : ""].filter(Boolean).join(" · ")}
        />
      ),
    })
  }
  for (const p of (body?.measurements ?? []).filter((p) => p.date === date && p.weight)) {
    entries.push({
      at: 7,
      key: p.id,
      node: <Moment look={METRIC.weight} title={`Weight ${shown(p.weight, unit)} ${unit}`} />,
    })
  }
  entries.sort((a, b) => a.at - b.at)

  return (
    <div>
      <PageTools>
        <WeekStrip
          monday={monday}
          date={date}
          onDate={onDate}
          mark={(d) => (trained(d) ? { share: 1, color: METRIC.training.color, label: "trained" } : { share: 0, color: "" })}
        />
      </PageTools>
      <PageActions>{logMenu}</PageActions>
      {isLoading && !nutrition ? (
        <div className="mt-16 flex justify-center text-muted-foreground">
          <Loader2 className="size-5 animate-spin" />
        </div>
      ) : (
        <div className="flex flex-col gap-6">
          <Tiles date={date} day={day} />
          <div className="grid grid-cols-1 items-start gap-6 lg:grid-cols-[minmax(0,1.4fr)_minmax(0,1fr)]">
            <div className="flex min-w-0 flex-col gap-6">
              <Card title={date === today() ? "Today" : dayLabel(date)}>
                {entries.length === 0 ? (
                  <p className="text-sm text-muted-foreground">Nothing logged{date === today() ? " yet" : ""}.</p>
                ) : (
                  <ul className="-my-1.5">
                    {entries.map((e) => (
                      <li key={e.key}>{e.node}</li>
                    ))}
                  </ul>
                )}
              </Card>
              {body && (
                <WeightCard
                  body={body}
                  actions={
                    <Button size="sm" variant="ghost" className="h-7 text-xs text-muted-foreground" onClick={() => onSheet("measurements")}>
                      <Ruler className="size-3.5" /> Measurements
                    </Button>
                  }
                />
              )}
            </div>
            <WeekPlan monday={monday} onWorkouts={onWorkouts} />
          </div>
        </div>
      )}
    </div>
  )
}

// The week's routines on their days: done, today's to start, and what's next; routines without days below them.
function WeekPlan({ monday, onWorkouts }: { monday: Date; onWorkouts: () => void }) {
  const { data: training } = useTraining()
  const start = useStartWorkout()
  const routines = training?.routines ?? []
  const workouts = (training?.workouts ?? []).filter((w) => !w.active)
  const busy = (training?.workouts ?? []).some((w) => w.active)
  const now = today()
  const rows = WEEKDAYS.flatMap(([k], i) => {
    const date = iso(addDays(monday, i))
    return routines
      .filter((r) => (r.days ?? []).includes(k))
      .map((r) => ({ r, date, done: r.last_done === date || workouts.some((w) => w.date === date && w.title === r.title) }))
  })
  const next = rows.find((x) => !x.done && x.date >= now)
  const loose = routines.filter((r) => !(r.days ?? []).length)
  const startButton = (id: string, primary: boolean, disabled: boolean) => (
    <Button
      size="sm"
      variant={primary ? "default" : "outline"}
      className="h-8 shrink-0 rounded-full"
      disabled={busy || start.isPending || disabled}
      onClick={() => start.mutate(id)}
    >
      <Play className="size-3" /> Start
    </Button>
  )
  return (
    <Card title="This week" action={<CardLink onClick={onWorkouts}>Workouts</CardLink>}>
      {routines.length === 0 && <p className="text-sm text-muted-foreground">No routines yet.</p>}
      {rows.length > 0 && (
        <ul className="-my-1">
          {rows.map(({ r, date, done }) => {
            const d = parseISO(date)
            const isNext = next?.r.id === r.id && next.date === date
            return (
              <li key={r.id + date} className={cn("flex items-center gap-3 py-1.5", done && "opacity-60")}>
                <div
                  className={cn(
                    "flex w-10 shrink-0 flex-col items-center rounded-md py-1 leading-tight",
                    date === now ? "bg-foreground text-background" : "bg-muted",
                  )}
                >
                  <span className={cn("text-[10px] uppercase", date !== now && "text-muted-foreground")}>{format(d, "EEE")}</span>
                  <span className="text-sm font-semibold tabular-nums">{format(d, "d")}</span>
                </div>
                <Link to="/health" search={{ routine: r.id }} className="min-w-0 flex-1">
                  <div className="truncate text-sm font-medium">{r.title}</div>
                  <div className="truncate text-xs text-muted-foreground">
                    {done
                      ? "Done"
                      : date < now
                        ? "Skipped"
                        : isNext
                          ? date === now
                            ? "Today"
                            : "Up next"
                          : (r.exercises ?? []).join(", ")}
                  </div>
                </Link>
                {done ? (
                  <Check className="size-4 shrink-0 text-status-good" />
                ) : date >= now ? (
                  startButton(r.id, isNext && date === now, !r.exercises?.length)
                ) : null}
              </li>
            )
          })}
        </ul>
      )}
      {loose.length > 0 && (
        <div className={cn(rows.length > 0 && "mt-3 border-t pt-3")}>
          {rows.length > 0 && <div className="mb-1 text-xs text-muted-foreground">Any day</div>}
          <ul className="-my-1">
            {loose.slice(0, 4).map((r) => (
              <li key={r.id} className="flex items-center gap-3 py-1.5">
                <Link to="/health" search={{ routine: r.id }} className="min-w-0 flex-1">
                  <div className="truncate text-sm font-medium">{r.title}</div>
                  <div className="truncate text-xs text-muted-foreground">
                    {r.exercises?.length ? (r.exercises ?? []).join(", ") : "No exercises yet"}
                  </div>
                </Link>
                {startButton(r.id, false, !r.exercises?.length)}
              </li>
            ))}
          </ul>
          {rows.length === 0 && <p className="mt-2 text-xs text-muted-foreground">Give a routine its days to see the week here.</p>}
        </div>
      )}
    </Card>
  )
}

type Look = { icon: ComponentType<{ className?: string }>; color: string }

// The numbers that say how the body is doing, each a tile with its colour, its value and a line of the last days.
function Tiles({ date, day }: { date: string; day?: { steps?: number; sleep_minutes?: number; burned?: number } }) {
  const { data: training } = useTraining()
  const { data: body } = useBody()
  const unit = body?.unit ?? "kg"
  const week = training?.week
  const last7 = Array.from({ length: 7 }, (_, i) => iso(addDays(parseISO(date), i - 6)))
  const minutesOn = (d: string) =>
    (training?.workouts ?? []).filter((w) => w.date === d).reduce((n, w) => n + (w.minutes ?? 0), 0) +
    (training?.activities ?? []).filter((a) => a.date === d).reduce((n, a) => n + (a.minutes ?? 0), 0)
  const days = body?.days ?? []
  const series = (f: (d: (typeof days)[number]) => number | undefined) =>
    last7.map((d) => f(days.find((x) => x.date === d) ?? { date: d }) ?? null)
  const weights = (body?.measurements ?? []).filter((m) => m.weight).slice(-12)
  const trend = body?.trend
  const lastWorkout = (training?.workouts ?? [])
    .filter((w) => !w.active)
    .sort((a, b) => (b.started_at ?? b.date).localeCompare(a.started_at ?? a.date))[0]
  const steps = day?.steps ?? days.find((d) => d.date === date)?.steps
  const sleep = day?.sleep_minutes ?? days.find((d) => d.date === date)?.sleep_minutes
  const heart = days.find((d) => d.date === date)?.resting_heart_rate
  const active = last7.reduce((n, d) => n + minutesOn(d), 0)
  const sessions = week?.workouts ?? 0
  return (
    <>
      <p className="mb-7 max-w-3xl font-serif text-[24px] leading-[1.3] text-pretty text-ink-2 max-md:text-[20px]">
        <b className="font-medium text-foreground">
          {sessions === 0 ? "No workouts" : `${num(sessions)} ${sessions === 1 ? "workout" : "workouts"}`}
        </b>{" "}
        {active > 0 ? <>and {num(active)} active minutes </> : null}in the last seven days.
        {trend?.latest ? (
          <>
            {" "}
            <b className="font-medium text-foreground">
              {shown(trend.latest, unit)} {unit}
            </b>
            {trend.weekly_change
              ? `, ${trend.weekly_change < 0 ? "down" : "up"} ${shown(Math.abs(trend.weekly_change), unit)} a week.`
              : ", steady."}
          </>
        ) : null}
      </p>
      <div className="grid grid-cols-2 gap-x-8 gap-y-6 max-sm:gap-x-5 xl:grid-cols-4">
        <Tile look={METRIC.training} label="Training" spark={last7.map(minutesOn)} bars>
          <Value v={String(week?.workouts ?? 0)} unit={(week?.workouts ?? 0) === 1 ? "workout" : "workouts"} />
          <Sub>
            {lastWorkout?.started_at
              ? `Last one ${formatDistanceToNowStrict(parseISO(lastWorkout.started_at), { addSuffix: true })}`
              : "In the last 7 days"}
          </Sub>
        </Tile>
        <Tile look={METRIC.active} label="Active time" spark={last7.map(minutesOn)} bars>
          <Value v={num(active)} unit="min" />
          <Sub>{week?.burned ? `${num(week.burned)} kcal burned this week` : "In the last 7 days"}</Sub>
        </Tile>
        <Tile look={METRIC.weight} label="Weight" spark={weights.map((m) => shown(m.weight, unit) ?? null)}>
          {trend?.latest ? (
            <>
              <Value v={String(shown(trend.latest, unit))} unit={unit} />
              <Sub>
                {trend.weekly_change
                  ? `${trend.weekly_change < 0 ? "↓" : "↑"} ${shown(Math.abs(trend.weekly_change), unit)} ${unit} a week`
                  : "Steady"}
              </Sub>
            </>
          ) : (
            <>
              <Value v="–" unit={unit} />
              <Sub>Not weighed yet</Sub>
            </>
          )}
        </Tile>
        {steps ? (
          <Tile look={METRIC.steps} label="Steps" spark={series((d) => d.steps)} bars>
            <Value v={num(steps)} unit="steps" />
            <Sub>From your phone</Sub>
          </Tile>
        ) : sleep ? (
          <Tile look={METRIC.sleep} label="Sleep" spark={series((d) => d.sleep_minutes)}>
            <Value v={`${Math.floor(sleep / 60)}h ${String(Math.round(sleep % 60)).padStart(2, "0")}`} unit="" />
            <Sub>From your phone</Sub>
          </Tile>
        ) : heart ? (
          <Tile look={METRIC.heart} label="Resting heart rate" spark={series((d) => d.resting_heart_rate)}>
            <Value v={num(heart)} unit="bpm" />
            <Sub>From your phone</Sub>
          </Tile>
        ) : (
          <Tile look={METRIC.steps} label="Steps">
            <Value v="–" unit="steps" />
            <Sub>From the phone app</Sub>
          </Tile>
        )}
      </div>
    </>
  )
}

function Tile({
  look,
  label,
  spark,
  bars,
  to,
  children,
}: {
  look: Look
  label: string
  spark?: (number | null | undefined)[]
  bars?: boolean
  to?: HealthSearch
  children: ReactNode
}) {
  const inner = (
    <>
      <div className="flex items-center gap-2.5">
        <IconChip icon={look.icon} color={look.color} className="size-7 rounded-md [&_svg]:size-3.5" />
        <span className="text-sm font-medium">{label}</span>
        {to && <ChevronRight className="ml-auto size-4 text-muted-foreground" />}
      </div>
      <div className="mt-4 flex items-end justify-between gap-3">
        <div className="min-w-0">{children}</div>
        {spark && spark.some((v) => v) ? (
          <span className="max-sm:hidden">
            <Spark values={spark} color={look.color} bars={bars} />
          </span>
        ) : null}
      </div>
    </>
  )
  const style = "block min-w-0 border-t pt-4"
  return to ? (
    <Link to="/health" search={to} className={cn(style, "hover:bg-accent/40")}>
      {inner}
    </Link>
  ) : (
    <section className={style}>{inner}</section>
  )
}

const Value = ({ v, unit }: { v: string; unit: string }) => (
  <div className="flex items-baseline gap-1">
    <span className="font-serif text-[2.6rem] leading-none font-medium tracking-tight [font-variant-numeric:lining-nums] max-sm:text-[32px]">
      {v}
    </span>
    {unit && <span className="text-sm text-muted-foreground">{unit}</span>}
  </div>
)
const Sub = ({ children }: { children: ReactNode }) => <div className="mt-0.5 truncate text-xs text-muted-foreground">{children}</div>

/** The last days of a number, as small columns or a line, in its colour. */
function Spark({ values, color, bars }: { values: (number | null | undefined)[]; color: string; bars?: boolean }) {
  const w = 84
  const h = 32
  const nums = values.map((v) => v ?? 0)
  const real = values.filter((v): v is number => v != null && v > 0)
  if (bars) {
    const max = Math.max(...nums, 1)
    const bw = w / values.length
    return (
      <svg width={w} height={h} className="shrink-0" aria-hidden>
        {nums.map((v, i) => (
          <rect
            key={i}
            x={i * bw + 1.5}
            width={bw - 3}
            y={h - Math.max(2, (v / max) * h)}
            height={Math.max(2, (v / max) * h)}
            rx={2}
            fill={v ? color : "var(--muted)"}
          />
        ))}
      </svg>
    )
  }
  if (real.length < 2) return null
  const lo = Math.min(...real)
  const hi = Math.max(...real)
  const pts = values
    .map((v, i) => (v == null || v <= 0 ? null : [(i / (values.length - 1)) * (w - 4) + 2, h - 3 - ((v - lo) / (hi - lo || 1)) * (h - 6)]))
    .filter((p): p is number[] => p != null)
  return (
    <svg width={w} height={h} className="shrink-0" aria-hidden>
      <polyline
        points={pts.map((p) => p.join(",")).join(" ")}
        fill="none"
        stroke={color}
        strokeWidth={2}
        strokeLinejoin="round"
        strokeLinecap="round"
      />
      <circle cx={pts.at(-1)![0]} cy={pts.at(-1)![1]} r={3} fill={color} />
    </svg>
  )
}

function Moment({ look, title, detail, to }: { look: Look; title: string; detail?: string; to?: HealthSearch }) {
  const inner = (
    <>
      <IconChip icon={look.icon} color={look.color} />
      <span className="flex min-w-0 flex-1 items-baseline gap-3 max-sm:flex-col max-sm:gap-0">
        <span className="min-w-0 max-w-full flex-1 truncate text-sm font-medium">{title}</span>
        {detail && <span className="max-w-full shrink-0 truncate text-xs text-muted-foreground tabular-nums">{detail}</span>}
      </span>
      {to && <ChevronRight className="size-4 shrink-0 text-muted-foreground" />}
    </>
  )
  const style = "-mx-2 flex items-center gap-3 rounded-xl px-2 py-1.5"
  return to ? (
    <Link to="/health" search={to} className={cn(style, "hover:bg-accent/50")}>
      {inner}
    </Link>
  ) : (
    <div className={style}>{inner}</div>
  )
}

function LogWeight({ unit, onDone }: { unit: string; onDone: () => void }) {
  const qc = useQueryClient()
  const [value, setValue] = useState("")
  const log = useMutation({
    mutationFn: () => logWeight(Number(value.replace(",", ".")), unit),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: bodyKey })
      qc.invalidateQueries({ queryKey: ["nutrition"] })
      onDone()
    },
    onError: (e) => toast.error(e.message),
  })
  return (
    <form
      className="flex items-center gap-2"
      onSubmit={(e) => {
        e.preventDefault()
        if (Number(value.replace(",", ".")) > 0) log.mutate()
      }}
    >
      <input
        autoFocus
        inputMode="decimal"
        className="h-9 w-32 rounded-md border bg-transparent px-3 text-sm tabular-nums"
        placeholder="0.0"
        value={value}
        onChange={(e) => setValue(e.target.value.replace(/[^\d.,]/g, ""))}
      />
      <span className="text-sm text-muted-foreground">{unit}</span>
      <Button size="sm" type="submit" className="ml-auto" disabled={log.isPending || !(Number(value.replace(",", ".")) > 0)}>
        Log
      </Button>
    </form>
  )
}

// Workouts: the routines to start from, and what was done.
function Workouts() {
  const { data: training } = useTraining()
  const start = useStartWorkout()
  const newRoutine = useNewRoutine()
  const active = (training?.workouts ?? []).some((w) => w.active)
  const routines = training?.routines ?? []
  const done = (training?.workouts ?? []).filter((w) => !w.active)
  const [allHistory, setAllHistory] = useState(false)
  return (
    <div className="flex flex-col gap-8">
      {training && (
        <div className="grid grid-cols-1 items-start gap-6 lg:grid-cols-[minmax(0,1.3fr)_minmax(0,1fr)]">
          <div className="flex min-w-0 flex-col gap-6 max-lg:contents">
            <Weeks workouts={done} plan={routines.reduce((n, r) => n + (r.days?.length ?? 0), 0)} />
            <Card
              title="Routines"
              action={
                <Button size="sm" variant="outline" className="h-8" onClick={() => newRoutine.mutate()}>
                  <Plus className="size-3.5" /> New routine
                </Button>
              }
            >
              {routines.length === 0 ? (
                <p className="text-sm text-muted-foreground">Make a routine to start a workout from it.</p>
              ) : (
                <ul className="-my-1.5">
                  {routines.map((r) => (
                    <li key={r.id} className="flex items-center gap-3">
                      <Link
                        to="/health"
                        search={{ routine: r.id }}
                        className="-mx-2 flex min-w-0 flex-1 items-center gap-3 rounded-xl px-2 py-1.5 hover:bg-accent/50"
                      >
                        <IconChip icon={METRIC.training.icon} color={METRIC.training.color} />
                        <span className="min-w-0 flex-1">
                          <span className="block truncate text-sm font-medium">{r.title}</span>
                          <span className="block truncate text-xs text-muted-foreground">
                            {[
                              r.days?.length === 7
                                ? "Every day"
                                : WEEKDAYS.filter(([k]) => r.days?.includes(k))
                                    .map(([, d]) => d.slice(0, 3))
                                    .join(", "),
                              r.exercises?.length ? r.exercises.join(", ") : "No exercises yet",
                            ]
                              .filter(Boolean)
                              .join(" · ")}
                          </span>
                        </span>
                      </Link>
                      <Button
                        size="sm"
                        variant="outline"
                        className="h-8 shrink-0 rounded-full"
                        disabled={active || start.isPending || !r.exercises?.length}
                        onClick={() => start.mutate(r.id)}
                      >
                        <Play className="size-3" /> Start
                      </Button>
                    </li>
                  ))}
                </ul>
              )}
            </Card>
            <Card title="History" className="max-lg:order-last">
              {done.length === 0 ? (
                <p className="text-sm text-muted-foreground">No workouts yet.</p>
              ) : (
                <ul className="-my-1.5">
                  {(allHistory ? done : done.slice(0, 8)).map((w) => (
                    <li key={w.id}>
                      <Moment
                        look={METRIC.training}
                        title={w.title}
                        detail={[
                          dayLabel(w.date),
                          w.minutes ? `${w.minutes} min` : "",
                          plural(w.set_count, "set"),
                          w.volume ? `${num(w.volume)} kg` : "",
                        ]
                          .filter(Boolean)
                          .join(" · ")}
                        to={{ workout: w.id }}
                      />
                    </li>
                  ))}
                </ul>
              )}
              {done.length > 8 && (
                <button className="mt-3 text-xs text-muted-foreground hover:text-foreground" onClick={() => setAllHistory((v) => !v)}>
                  {allHistory ? "Show fewer" : `Show all ${done.length}`}
                </button>
              )}
            </Card>
          </div>
          <div className="flex min-w-0 flex-col gap-6 max-lg:contents">
            <Muscles muscles={training.muscles ?? []} />
            <Progress unit={training.settings.unit} />
          </div>
        </div>
      )}
    </div>
  )
}

type Done = { date: string; minutes?: number; set_count?: number; volume?: number; title: string }

// Workouts each week over the last 8, against the plan the routines' days make.
function Weeks({ workouts, plan }: { workouts: Done[]; plan: number }) {
  const first = addDays(startOfWeek(new Date(), { weekStartsOn: 1 }), -7 * 7)
  const weeks = Array.from({ length: 8 }, (_, w) => addDays(first, w * 7))
  const counts = weeks.map((start) => {
    const from = iso(start)
    const to = iso(addDays(start, 6))
    return workouts.filter((x) => x.date >= from && x.date <= to).length
  })
  return (
    <Card title="Workouts per week" action="Last 8 weeks">
      {counts.some(Boolean) ? (
        <ColumnChart
          values={counts}
          labels={weeks.map((w, i) => (i === weeks.length - 1 ? "This week" : `Week of ${format(w, "d MMM")}`))}
          tick={(i) => format(weeks[i], "d MMM")}
          xTicks={[1, 3, 5, 7]}
          format={(n) => plural(n, "workout")}
          color={METRIC.training.color}
          reference={plan > 0 ? { value: plan, label: `Plan ${plan}` } : undefined}
          whole
          height={170}
        />
      ) : (
        <p className="text-sm text-muted-foreground">No workouts in the last 8 weeks.</p>
      )}
    </Card>
  )
}

const muscleName = (m: string) => (m.charAt(0).toUpperCase() + m.slice(1)).replaceAll("_", " ")

function Muscles({ muscles }: { muscles: { muscle: string; sets: number }[] }) {
  const max = Math.max(...muscles.map((m) => m.sets), 1)
  return (
    <Card title="Muscles worked" action="Last 7 days">
      <BodyMap load={Object.fromEntries(muscles.map((m) => [m.muscle, m.sets / max]))} color={METRIC.training.color} className="mb-5" />
      {muscles.length === 0 ? (
        <p className="text-sm text-muted-foreground">No sets in the last 7 days.</p>
      ) : (
        <ul className="flex flex-col gap-2.5">
          {muscles.slice(0, 10).map((m) => (
            <li key={m.muscle} className="grid grid-cols-[6rem_minmax(0,1fr)_2.5rem] items-center gap-3 text-sm">
              <span className="truncate">{muscleName(m.muscle)}</span>
              <span className="h-2 overflow-hidden rounded-full bg-muted">
                <span
                  className="block h-full rounded-full"
                  style={{ width: `${(m.sets / max) * 100}%`, backgroundColor: METRIC.training.color }}
                />
              </span>
              <span className="text-right text-xs text-muted-foreground tabular-nums">{Math.max(1, Math.round(m.sets))}</span>
            </li>
          ))}
        </ul>
      )}
    </Card>
  )
}

// Every exercise done in the last weeks, most often first, each opening its progress.
// Each exercise done lately: its best set of the last 4 weeks and how its estimated one-rep max moved.
function Progress({ unit }: { unit: string }) {
  const [all, setAll] = useState(false)
  const qc = useQueryClient()
  const { data } = useQuery({
    queryKey: ["training", "progress"],
    queryFn: () => exerciseProgress(qc),
  })
  if (!data?.length) return null
  return (
    <Card title="Progress" action="Best of the last 4 weeks">
      <ul className="-my-1.5">
        {(all ? data : data.slice(0, 6)).map((x) => (
          <li key={x.exercise_id || x.exercise}>
            <Link
              to="/health"
              search={{ exercise: x.exercise_id || x.exercise }}
              className="-mx-2 flex items-center gap-3 rounded-xl px-2 py-1.5 hover:bg-accent/50"
            >
              {drawingOf(x.exercise_id) ? (
                <ExerciseDrawing id={x.exercise_id} name={x.exercise} className="size-10 rounded-md bg-muted" />
              ) : (
                <IconChip icon={METRIC.training.icon} color={METRIC.training.color} className="size-10" />
              )}
              <span className="min-w-0 flex-1">
                <span className="block truncate text-sm font-medium">{x.exercise}</span>
                <span className="block truncate text-xs text-muted-foreground">
                  {[(x.muscles ?? []).slice(0, 2).map(muscleName).join(", "), plural(x.workouts, "workout")].filter(Boolean).join(" · ")}
                </span>
              </span>
              <span className="shrink-0 text-right">
                <span className="block text-sm tabular-nums">{x.best}</span>
                {x.change !== undefined && <Change value={x.change} unit={unit} />}
              </span>
            </Link>
          </li>
        ))}
      </ul>
      {data.length > 6 && (
        <button className="mt-3 text-xs text-muted-foreground hover:text-foreground" onClick={() => setAll((v) => !v)}>
          {all ? "Show fewer" : `Show all ${data.length}`}
        </button>
      )}
    </Card>
  )
}

function Change({ value, unit }: { value: number; unit: string }) {
  const title = "Estimated one-rep max, against the 4 weeks before"
  if (Math.abs(value) < 0.5)
    return (
      <span className="block text-xs text-muted-foreground" title={title}>
        Same as before
      </span>
    )
  const Icon = value > 0 ? TrendingUp : TrendingDown
  return (
    <span
      className={cn("flex items-center justify-end gap-1 text-xs tabular-nums", value > 0 ? "text-status-good" : "text-muted-foreground")}
      title={title}
    >
      <Icon className="size-3.5" />
      {value > 0 ? "+" : "−"}
      {num(Math.abs(value))} {unit}
    </span>
  )
}
