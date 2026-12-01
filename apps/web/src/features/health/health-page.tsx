import { useMutation, useQueryClient } from "@tanstack/react-query"
import { Link, useNavigate, useSearch } from "@tanstack/react-router"
import { addDays, format, formatDistanceToNowStrict, parseISO, startOfWeek } from "date-fns"
import { ChevronRight, Dumbbell, Footprints, Loader2, Play, Plus, Scale } from "lucide-react"
import { useState, type ComponentType, type ReactNode } from "react"
import { toast } from "sonner"
import { Card, IconChip, Page, PageActions, PageHeader, PageTools } from "@/components/page"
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
import { bodyKey, logWeight, useBody, WeightCard } from "@/features/body/body-page"
import {
  WEEKDAYS,
  dayLabel,
  Elapsed,
  RoutineView,
  today,
  toUnit,
  UnitButton,
  useStartWorkout,
  useTraining,
  useWeightUnit,
  WorkoutView,
  type Unit,
} from "@/features/training/training-page"
import { cn, plural } from "@/lib/utils"

export type HealthSearch = {
  date?: string
  workout?: string
  routine?: string
  view?: "workouts"
}

export function HealthPage() {
  const search = useSearch({ strict: false }) as HealthSearch
  if (search.workout) return <WorkoutView key={search.workout} id={search.workout} />
  if (search.routine) return <RoutineView key={search.routine} id={search.routine} />
  return <Health search={search} />
}

const views = [
  ["today", "Today"],
  ["workouts", "Workouts"],
] as const

const METRIC = {
  training: { icon: Dumbbell, color: "var(--chart-5)" },
  weight: { icon: Scale, color: "var(--chart-1)" },
  steps: { icon: Footprints, color: "var(--chart-4)" },
}

const hourOf = (at?: string) => {
  if (!at) return undefined
  const d = new Date(at)
  return d.getHours() + d.getMinutes() / 60
}
const num = (v: number) => Math.round(v).toLocaleString()

function Health({ search }: { search: HealthSearch }) {
  const navigate = useNavigate()
  const view = search.view === "workouts" ? "workouts" : "today"
  const date = search.date && /^\d{4}-\d{2}-\d{2}$/.test(search.date) ? search.date : today()
  const go = (patch: HealthSearch) => navigate({ to: "/health", search: { ...search, ...patch } })
  const { data: training } = useTraining()
  const start = useStartWorkout()
  const [logging, setLogging] = useState(false)
  const active = (training?.workouts ?? []).find((w) => w.active)
  const unit = useWeightUnit()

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
          className="mb-6 flex items-center gap-3 rounded-xl bg-foreground p-4 text-background"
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
                <DropdownMenuSeparator />
                <DropdownMenuItem onSelect={() => setLogging(true)}>
                  <Scale className="size-4" /> Weight
                </DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          }
        />
      )}
      {view === "workouts" && <Workouts />}
      <Dialog open={logging} onOpenChange={setLogging}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>Log your weight</DialogTitle>
          </DialogHeader>
          <LogWeight unit={unit} onDone={() => setLogging(false)} />
        </DialogContent>
      </Dialog>
    </Page>
  )
}

const iso = (d: Date) => format(d, "yyyy-MM-dd")

function Today({ date, onDate, logMenu }: { date: string; onDate: (d: string) => void; logMenu: ReactNode }) {
  const { data: training, isLoading } = useTraining()
  const { data: body } = useBody()
  const unit = useWeightUnit()
  const monday = startOfWeek(parseISO(date), { weekStartsOn: 1 })
  const workouts = (training?.workouts ?? []).filter((w) => !w.active)
  const trained = (d: string) => workouts.some((w) => w.date === d)
  const weighed = (body?.measurements ?? []).filter((m) => m.weight).length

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
  for (const p of (body?.measurements ?? []).filter((p) => p.date === date && p.weight)) {
    entries.push({
      at: 7,
      key: p.id,
      node: <Moment look={METRIC.weight} title={`Weight ${toUnit(p.weight, unit)} ${unit}`} />,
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
      {isLoading && !training ? (
        <div className="mt-16 flex justify-center text-muted-foreground">
          <Loader2 className="size-5 animate-spin" />
        </div>
      ) : (
        <div className="flex flex-col gap-6">
          <Tiles date={date} />
          <div className={cn("grid grid-cols-1 items-start gap-6", weighed >= 2 && "lg:grid-cols-2")}>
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
            {body && weighed >= 2 && <WeightCard body={body} />}
          </div>
        </div>
      )}
    </div>
  )
}

type Look = { icon: ComponentType<{ className?: string }>; color: string }

function Tiles({ date }: { date: string }) {
  const { data: training } = useTraining()
  const { data: body } = useBody()
  const unit = useWeightUnit()
  const sessions = training?.week.workouts ?? 0
  const last7 = Array.from({ length: 7 }, (_, i) => iso(addDays(parseISO(date), i - 6)))
  const minutesOn = (d: string) => (training?.workouts ?? []).filter((w) => w.date === d).reduce((n, w) => n + (w.minutes ?? 0), 0)
  const days = body?.days ?? []
  const weights = (body?.measurements ?? []).filter((m) => m.weight).slice(-12)
  const trend = body?.trend
  const lastWeighed = weights.at(-1)?.date
  const lastWorkout = (training?.workouts ?? [])
    .filter((w) => !w.active)
    .sort((a, b) => (b.started_at ?? b.date).localeCompare(a.started_at ?? a.date))[0]
  const steps = days.find((d) => d.date === date)?.steps
  return (
    <>
      <p className="mb-7 max-w-3xl font-serif text-[24px] leading-[1.3] text-pretty text-ink-2 lining-nums max-md:text-[20px]">
        <b className="font-medium text-foreground">
          {sessions === 0 ? "No workouts" : `${num(sessions)} ${sessions === 1 ? "workout" : "workouts"}`}
        </b>{" "}
        in the last seven days.
        {trend?.latest && trend.weekly_change !== undefined ? (
          <>
            {" "}
            <b className="font-medium text-foreground">
              {toUnit(trend.latest, unit)} {unit}
            </b>
            {trend.weekly_change
              ? `, ${trend.weekly_change < 0 ? "down" : "up"} ${toUnit(Math.abs(trend.weekly_change), unit)} ${unit} a week.`
              : ", steady."}
          </>
        ) : null}
      </p>
      <div className="grid grid-cols-3 gap-x-8 gap-y-6 max-md:grid-cols-2 max-sm:gap-x-5">
        <Tile look={METRIC.training} label="Training" spark={last7.map(minutesOn)} bars>
          <Value v={String(sessions)} unit={sessions === 1 ? "workout" : "workouts"} />
          <Sub>
            {lastWorkout?.started_at
              ? `Last one ${formatDistanceToNowStrict(parseISO(lastWorkout.started_at), { addSuffix: true })}`
              : "In the last 7 days"}
          </Sub>
        </Tile>
        <Tile look={METRIC.weight} label="Weight" spark={weights.map((m) => toUnit(m.weight, unit) ?? null)}>
          {trend?.latest ? (
            <>
              <Value v={String(toUnit(trend.latest, unit))} unit={unit} />
              <Sub>
                {trend.weekly_change === undefined
                  ? lastWeighed && weighedOn(lastWeighed)
                  : trend.weekly_change
                    ? `${trend.weekly_change < 0 ? "↓" : "↑"} ${toUnit(Math.abs(trend.weekly_change), unit)} ${unit} a week`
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
        <Tile
          look={METRIC.steps}
          label="Steps"
          spark={last7.map((d) => days.find((x) => x.date === d)?.steps ?? null)}
          bars
          className="max-md:col-span-2"
        >
          <Value v={steps ? num(steps) : "–"} unit="steps" />
          <Sub>{steps ? "From your phone" : "From the phone app"}</Sub>
        </Tile>
      </div>
    </>
  )
}

function Tile({
  look,
  label,
  spark,
  bars,
  className,
  children,
}: {
  look: Look
  label: string
  spark?: (number | null | undefined)[]
  bars?: boolean
  className?: string
  children: ReactNode
}) {
  return (
    <section className={cn("block min-w-0 border-t pt-4", className)}>
      <div className="flex items-center gap-2.5">
        <IconChip icon={look.icon} color={look.color} className="size-7 rounded-md [&_svg]:size-3.5" />
        <span className="text-sm font-medium">{label}</span>
      </div>
      <div className="mt-4 flex items-end justify-between gap-3">
        <div className="min-w-0">{children}</div>
        {spark && spark.some((v) => v) ? (
          <span className="max-sm:hidden">
            <Spark values={spark} color={look.color} bars={bars} />
          </span>
        ) : null}
      </div>
    </section>
  )
}

const weighedOn = (date: string) => {
  const d = dayLabel(date)
  return d === "Today" || d === "Yesterday" ? `Weighed ${d.toLowerCase()}` : `Weighed on ${d}`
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

function LogWeight({ unit, onDone }: { unit: Unit; onDone: () => void }) {
  const qc = useQueryClient()
  const [value, setValue] = useState("")
  const log = useMutation({
    mutationFn: () => logWeight(Number(value.replace(",", ".")), unit),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: bodyKey })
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
        aria-label={`Weight in ${unit}`}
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

function Workouts() {
  const { data: training } = useTraining()
  const start = useStartWorkout()
  const navigate = useNavigate()
  const active = (training?.workouts ?? []).some((w) => w.active)
  const routines = training?.routines ?? []
  const done = (training?.workouts ?? []).filter((w) => !w.active)
  const unit = useWeightUnit()
  const [allHistory, setAllHistory] = useState(false)
  if (!training) return null
  return (
    <div className="grid grid-cols-1 items-start gap-6 lg:grid-cols-2">
      <Card
        title="Routines"
        action={
          <>
            <UnitButton />
            <Button size="sm" variant="outline" className="h-8" onClick={() => navigate({ to: "/health", search: { routine: "new" } })}>
              <Plus className="size-3.5" /> New routine
            </Button>
          </>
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
      <Card title="History">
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
                    w.volume ? `${num(toUnit(w.volume, unit)!)} ${unit}` : "",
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
  )
}
