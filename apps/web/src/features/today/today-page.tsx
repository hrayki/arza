import { useMutation, useQueries, useQuery, useQueryClient } from "@tanstack/react-query"
import { Link, useNavigate, useSearch } from "@tanstack/react-router"
import { addDays, differenceInMinutes, format, parseISO, startOfDay, startOfWeek } from "date-fns"
import { CalendarDays, Check, ChevronLeft, ChevronRight, Dumbbell, Footprints, MapPin, Receipt, Utensils, Wallet } from "lucide-react"
import { useEffect, useState, type ReactNode } from "react"
import { toast } from "sonner"
import { api, unwrap, type Activity, type EntitySummary } from "@/api/client"
import { useCalendar } from "@/api/hooks"
import type { components } from "@/api/schema"
import { Page } from "@/components/page"
import { dayKey, onDay, toCalEvent, WEEK_STARTS_ON, type CalEvent } from "@/features/calendar/events"
import {
  asMeal,
  spentByDay,
  useFoodDay,
  useMoneySummary,
  useRecentNotes,
  useTrainingLog,
  useTransactions,
  type Meal,
  type Transaction,
} from "@/features/calendar/lived"
import { MEALS } from "@/features/food/food-page"
import { mediaMeta } from "@/features/library/api"
import { Poster } from "@/features/library/bits"
import { look } from "@/features/money/categories"
import { useTasks, ymd, type TaskItem } from "@/features/tasks/api"
import { TaskRow } from "@/features/tasks/task-row"
import { useOpenEntity } from "@/lib/open-entity"
import { cn, plural } from "@/lib/utils"

type ScheduleItem = components["schemas"]["ScheduleItem"]

type UpNext = { show: EntitySummary; next: EntitySummary & { season: number; number: number } }

type Today = {
  events: CalEvent[]
  tasks: TaskItem[]
  up_next: UpNext[]
  reading: EntitySummary[]
  recent_notes: EntitySummary[]
  resurface: EntitySummary[]
  by_others: (Activity & { entity_title: string })[]
}

type Bill = { id: string; title: string; cost: number; currency?: string; due: string; status: "paid" | "due" | "missed" | "coming" }

type Money = {
  currency: string
  spent: number
  monthly_budget: number
  left?: number
  daily: number[]
  transactions: Transaction[]
  bills: Bill[]
}

export type TodaySearch = { date?: string }

const prop = (e: { properties: Record<string, unknown> }, k: string) => e.properties[k]

function useLibrary(type: "movie" | "show" | "book") {
  return useQuery({
    queryKey: ["library", "entities", type],
    queryFn: async () => (await unwrap(api.GET("/api/v1/entities", { params: { query: { type, limit: 500 } } }))) ?? [],
    throwOnError: false,
  })
}

function useUpNext(): UpNext[] {
  const { data: shows = [] } = useLibrary("show")
  const { data: recent = [] } = useQuery({
    queryKey: ["library", "entities", "episode"],
    queryFn: async () => (await unwrap(api.GET("/api/v1/entities", { params: { query: { type: "episode", limit: 500 } } }))) ?? [],
    throwOnError: false,
  })
  const watched = new Set(recent.filter((e) => prop(e, "done") === true).map((e) => e.parent_id))
  const going = shows.filter((s) => {
    const status = prop(s, "status")
    return status === "in_progress" || (status !== "done" && status !== "dropped" && watched.has(s.id))
  })
  const episodes = useQueries({
    queries: going.map((s) => ({
      queryKey: ["library", "episodes", s.id],
      queryFn: async () =>
        (await unwrap(api.GET("/api/v1/entities", { params: { query: { type: "episode", parent_id: s.id, limit: 500 } } }))) ?? [],
      throwOnError: false,
    })),
  })
  const today = ymd(new Date())
  const out: (UpNext & { last: string })[] = []
  going.forEach((show, n) => {
    const regular = (episodes[n]?.data ?? [])
      .map((e) => ({ ...e, season: Number(prop(e, "season") ?? 0), number: Number(prop(e, "number") ?? 0) }))
      .filter((e) => e.season !== 0)
      .sort((a, b) => a.season - b.season || a.number - b.number)
    const seen = regular.filter((e) => prop(e, "done") === true)
    const furthest = regular.findLastIndex((e) => prop(e, "done") === true)
    const pick = (from: number) =>
      regular.slice(from).find((e) => {
        const aired = e.metadata?.aired
        return prop(e, "done") !== true && typeof aired === "string" && aired !== "" && aired <= today
      })
    const next = pick(furthest + 1) ?? pick(0)
    if (next) out.push({ show, next, last: seen.reduce((m, e) => (e.updated_at > m ? e.updated_at : m), "") })
  })
  return out.sort((a, b) => (a.last < b.last ? 1 : a.last > b.last ? -1 : 0))
}

function shuffleKey(id: string, day: string) {
  let h = 2166136261
  for (const c of id + day) h = Math.imul(h ^ c.charCodeAt(0), 16777619)
  return h >>> 0
}

function useToday(): Omit<Today, "events"> | undefined {
  const { data: tasks } = useTasks("today")
  const upNext = useUpNext()
  const { data: movies = [] } = useLibrary("movie")
  const { data: shows = [] } = useLibrary("show")
  const { data: books = [] } = useLibrary("book")
  const { data: notes = [] } = useRecentNotes()
  const { data: activity = [] } = useQuery({
    queryKey: ["activity", "recent"],
    queryFn: async () => (await unwrap(api.GET("/api/v1/activity", { params: { query: { limit: 200 } } }))) ?? [],
    throwOnError: false,
  })
  if (!tasks) return undefined
  const day = ymd(new Date())
  const fortnight = addDays(new Date(), -14).getTime()
  const week = addDays(new Date(), -7).getTime()
  return {
    tasks,
    up_next: upNext.slice(0, 6),
    reading: books.filter((b) => prop(b, "status") === "in_progress"),
    recent_notes: notes.slice(0, 6),
    resurface: [...movies, ...shows, ...books]
      .filter((e) => prop(e, "status") === "want" && new Date(e.updated_at).getTime() < fortnight)
      .sort((a, b) => shuffleKey(a.id, day) - shuffleKey(b.id, day))
      .slice(0, 3),
    by_others: activity
      .filter((a) => a.actor_kind !== "user" && new Date(a.created_at).getTime() > week)
      .slice(0, 8)
      .map((a) => ({ ...a, entity_title: typeof a.changes?.title === "string" ? a.changes.title : "" })),
  }
}

const billWords = (s: string) => [...new Set(s.toLowerCase().match(/\p{L}{3,}/gu) ?? [])]
const shareWord = (a: string[], b: string[]) => a.some((w) => w.length >= 4 && b.includes(w))

function billsDue(items: ScheduleItem[], tx: Transaction[]): Bill[] {
  const today = startOfDay(new Date())
  const used = new Set<string>()
  const out: Bill[] = []
  for (const i of items) {
    if (i.kind !== "event" || prop(i, "subscription") !== true) continue
    const e = toCalEvent(i)
    if (!e) continue
    const cost = typeof prop(i, "cost") === "number" ? (prop(i, "cost") as number) : 0
    const currency = typeof prop(i, "currency") === "string" ? (prop(i, "currency") as string) : undefined
    const named = billWords(i.title)
    const from = dayKey(addDays(e.start, -6))
    const to = dayKey(addDays(e.start, 10))
    const like = tx.filter((t) => {
      if (cost <= 0 || used.has(t.id) || t.kind !== "spending" || t.date < from || t.date > to) return false
      const diff = Math.abs(t.amount - cost)
      return (shareWord(named, billWords(t.title)) && diff <= 0.5 * cost) || diff <= 0.02 * cost
    })
    const paid = like.find((t) => shareWord(named, billWords(t.title))) ?? like[0]
    if (paid) used.add(paid.id)
    const status = paid ? "paid" : e.start < addDays(today, -3) ? "missed" : e.start < addDays(today, 8) ? "due" : "coming"
    out.push({ id: i.id, title: i.title, cost, currency, due: dayKey(e.start), status })
  }
  return out
}

function useMoney(month: string, items: ScheduleItem[]): Money | undefined {
  const { data: summary } = useMoneySummary(month)
  const transactions = useTransactions()
  if (!summary) return undefined
  return {
    currency: summary.currency,
    spent: summary.spent,
    monthly_budget: summary.total_budget,
    left: summary.total_budget > 0 ? summary.left_to_spend : undefined,
    daily: spentByDay(transactions, month),
    transactions: transactions.filter((t) => t.date.startsWith(month)),
    bills: billsDue(items, transactions),
  }
}

function useMarkWatched() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ ids }: { ids: string[] }) =>
      Promise.all(ids.map((id) => unwrap(api.POST("/api/v1/episodes/{id}/done", { params: { path: { id } }, body: { done: true } })))),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["library"] }),
  })
}

function useNow() {
  const [now, setNow] = useState(() => new Date())
  useEffect(() => {
    const t = setInterval(() => setNow(new Date()), 30_000)
    return () => clearInterval(t)
  }, [])
  return now
}

function cash(v: number, currency: string) {
  try {
    return new Intl.NumberFormat(undefined, { style: "currency", currency, maximumFractionDigits: v % 1 === 0 ? 0 : 2 }).format(v)
  } catch {
    return `${v} ${currency}`
  }
}

/**
 * Home: a day as one page. What the day holds in a sentence, then everything with a time on it and everything logged
 * (what was eaten, spent and trained), then what's open. Any day can be turned to: a past one is what happened.
 */
export function TodayPage() {
  const search = useSearch({ strict: false }) as TodaySearch
  const navigate = useNavigate()
  const now = useNow()
  const todayDate = dayKey(now)
  const date = search.date ?? todayDate
  const day = parseISO(date)
  const current = date === todayDate
  const past = date < todayDate
  const go = (d: string) => navigate({ to: "/today", search: d === todayDate ? {} : { date: d } })

  const today = useToday()
  const weekStart = startOfWeek(day, { weekStartsOn: WEEK_STARTS_ON })
  const week = Array.from({ length: 7 }, (_, i) => addDays(weekStart, i))
  const { data: items = [] } = useCalendar(dayKey(weekStart), dayKey(addDays(weekStart, 6)))
  const { data: nutrition } = useFoodDay(date)
  const money = useMoney(date.slice(0, 7), items)
  const training = useTrainingLog()

  const weekEvents = items
    .filter((i) => i.kind === "event")
    .map(toCalEvent)
    .filter((e): e is CalEvent => !!e)
  const data: Today | undefined = today && { ...today, events: weekEvents.filter((e) => onDay(e, now)) }
  const events = weekEvents.filter((e) => onDay(e, day))
  const allDay = events.filter((e) => e.allDay)
  const timed = events.filter((e) => !e.allDay).sort((a, b) => a.start.getTime() - b.start.getTime())
  const meals = (nutrition?.meals ?? []).map(asMeal)
  const spent = (money?.transactions ?? []).filter((t) => t.date === date)
  const bills = (money?.bills ?? []).filter((b) => b.due === date && b.status !== "paid")
  const workouts = training.workouts.filter((w) => w.date === date)
  const activities = training.activities.filter((a) => a.date === date)
  const tasks = current ? (data?.tasks ?? []) : []
  const dueThen = current ? [] : items.filter((i) => i.kind === "task" && (i.properties as Record<string, unknown>).due_date === date)
  const upNext = current ? (data?.up_next ?? []).slice(0, 3) : []
  const reading = current ? (data?.reading ?? []).slice(0, 3) : []
  const currency = money?.currency ?? "USD"

  // Everything with a time on it, in the order it happens; then what has only a day.
  const clocked: { at: Date; key: string; node: ReactNode }[] = [
    ...timed.map((e) => ({ at: e.start, key: e.key, node: <EventRow key={e.key} e={e} now={now} live={current} /> })),
    ...meals
      .filter((m) => m.eaten_at)
      .map((m) => ({ at: new Date(m.eaten_at!), key: m.id, node: <MealRow key={m.id} meal={m} date={date} timed /> })),
    ...workouts
      .filter((w) => w.started_at)
      .map((w) => ({
        at: new Date(w.started_at!),
        key: w.id,
        node: (
          <Row
            key={w.id}
            onClick={() => navigate({ to: "/health", search: { workout: w.id } })}
            time={format(new Date(w.started_at!), "HH:mm")}
            mark={<Mark className="bg-madder-soft text-madder" icon={<Dumbbell />} />}
            title={w.title || "Workout"}
            detail={[w.set_count ? plural(w.set_count, "set") : "", (w.exercises ?? []).slice(0, 3).join(", ")].filter(Boolean).join(" · ")}
            right={w.active ? <span className="font-semibold text-rubric">Going</span> : w.minutes ? `${Math.round(w.minutes)} min` : null}
          />
        ),
      })),
  ].sort((a, b) => a.at.getTime() - b.at.getTime())
  const before = current ? clocked.filter((c) => c.at <= now) : clocked
  const after = current ? clocked.filter((c) => c.at > now) : []

  return (
    <Page className="max-md:pt-4">
      <div className="mx-auto grid max-w-[66rem] grid-cols-[minmax(0,1fr)_18.5rem] gap-x-16 gap-y-10 max-lg:grid-cols-1">
        <div className="min-w-0">
          <header className="flex flex-wrap items-end justify-between gap-x-6 gap-y-4">
            <div>
              <div className="small-caps text-[17px] leading-none font-semibold text-rubric">
                {format(day, "EEEE")}
                {!current && <span className="text-muted-foreground"> · {relative(date, todayDate)}</span>}
              </div>
              <h1 className="mt-1.5 font-serif text-[52px] leading-none font-medium tracking-tight max-md:text-[40px]">
                {format(day, "d MMMM")}
              </h1>
            </div>
            <nav aria-label="Days" className="flex items-center gap-0.5 pb-0.5 max-md:w-full max-md:justify-between">
              <button
                onClick={() => go(dayKey(addDays(day, -7)))}
                aria-label="The week before"
                className="flex size-8 items-center justify-center rounded-full text-muted-foreground hover:bg-accent hover:text-foreground"
              >
                <ChevronLeft className="size-4" />
              </button>
              {week.map((d) => {
                const k = dayKey(d)
                const has = weekEvents.some((e) => onDay(e, d))
                return (
                  <button
                    key={k}
                    onClick={() => go(k)}
                    aria-label={format(d, "EEEE d MMMM")}
                    aria-current={k === date ? "date" : undefined}
                    className="group flex w-9 flex-col items-center gap-1.5 text-[11px] font-medium tracking-wide text-faint max-md:w-10"
                  >
                    {format(d, "EEEEE")}
                    <span
                      className={cn(
                        "flex size-8 items-center justify-center rounded-full font-serif text-[17px] leading-none",
                        k === todayDate
                          ? "bg-rubric text-white"
                          : k === date
                            ? "bg-foreground text-background"
                            : "text-ink-2 group-hover:bg-accent",
                        k === todayDate && k !== date && "bg-transparent text-rubric ring-1 ring-rubric",
                        k < todayDate && k !== date && "text-faint",
                      )}
                    >
                      {format(d, "d")}
                    </span>
                    <span className={cn("size-1 rounded-full", has ? "bg-ink-2" : "bg-transparent")} />
                  </button>
                )
              })}
              <button
                onClick={() => go(dayKey(addDays(day, 7)))}
                aria-label="The week after"
                className="flex size-8 items-center justify-center rounded-full text-muted-foreground hover:bg-accent hover:text-foreground"
              >
                <ChevronRight className="size-4" />
              </button>
            </nav>
          </header>

          <p className="brief mt-6 border-b pb-6 font-serif text-[24px] leading-[1.42] text-pretty text-ink-2 max-md:text-[20px]">
            {current && data ? (
              <Brief data={data} now={now} />
            ) : (
              <Recap
                past={past}
                events={events.length}
                meals={meals}
                spent={spent}
                currency={currency}
                workouts={workouts.length + activities.length}
                due={dueThen.length + bills.length}
              />
            )}
          </p>

          <div>
            {allDay.map((e) => (
              <EventRow key={e.key} e={e} now={now} live={current} />
            ))}
            {before.map((c) => c.node)}
            {current && clocked.length > 0 && <NowLine now={now} />}
            {after.map((c) => c.node)}
            {meals
              .filter((m) => !m.eaten_at)
              .map((m) => (
                <MealRow key={m.id} meal={m} date={date} />
              ))}
            {activities.map((a) => (
              <Row
                key={a.id}
                onClick={() => navigate({ to: "/health", search: current ? {} : { date } })}
                mark={<Mark className="bg-madder-soft text-madder" icon={<Footprints />} />}
                title={a.title || a.kind}
                detail={[a.distance ? `${a.distance} km` : "", a.kcal ? `${Math.round(a.kcal)} kcal` : ""].filter(Boolean).join(" · ")}
                right={a.minutes ? `${Math.round(a.minutes)} min` : null}
              />
            ))}
            {bills.map((b) => (
              <Row
                key={b.id}
                onClick={() => navigate({ to: "/money", search: {} })}
                mark={<Mark className="bg-rubric-soft text-rubric" icon={<Receipt />} />}
                title={b.title}
                detail={
                  <span className="font-semibold text-rubric">{b.status === "missed" ? "Missed" : current ? "Due today" : "Due"}</span>
                }
                right={cash(b.cost, b.currency ?? currency)}
              />
            ))}
            {tasks.map((t) => (
              <div key={t.id} className="border-b py-0.5 pl-[3.25rem] max-md:pl-0">
                <TaskRow
                  task={t}
                  depth={t.parent_id ? 1 : 0}
                  showDue={t.overdue || Boolean(t.parent_id)}
                  onOpen={(id) => navigate({ to: "/calendar", search: { task: id } })}
                />
              </div>
            ))}
            {dueThen.map((t) => {
              const done = (t.properties as Record<string, unknown>).done === true
              return (
                <Row
                  key={t.id}
                  onClick={() => navigate({ to: "/calendar", search: { task: t.id } })}
                  mark={
                    <span className="flex size-[1.875rem] items-center justify-center">
                      <span
                        className={cn(
                          "flex size-[18px] items-center justify-center rounded-full border-[1.5px]",
                          done ? "border-foreground/40 bg-foreground/40 text-background" : "border-foreground/40",
                        )}
                      >
                        {done && <Check className="size-3" strokeWidth={3} />}
                      </span>
                    </span>
                  }
                  title={
                    <span className={cn("font-normal", done && "text-muted-foreground line-through")}>{t.title || "Untitled task"}</span>
                  }
                />
              )
            })}
            {spent.map((t) => {
              const L = look(t.category, t.kind)
              return (
                <Row
                  key={t.id}
                  onClick={() => navigate({ to: "/money", search: { view: "transactions" } })}
                  mark={<Mark className="bg-earth-soft text-earth" icon={t.kind === "spending" ? <L.icon /> : <Wallet />} />}
                  title={t.title || t.category || "Money"}
                  detail={[t.kind === "transfer" ? "Transfer" : t.category, t.account].filter(Boolean).join(" · ")}
                  right={
                    <span className={cn(t.kind === "income" && "text-earth")}>
                      {t.kind === "income" ? "+" : t.kind === "spending" ? "−" : ""}
                      {cash(t.amount, t.currency || currency)}
                    </span>
                  }
                />
              )
            })}
          </div>

          {(upNext.length > 0 || reading.length > 0) && (
            <section className="mt-10">
              <h2 className="font-serif text-2xl font-medium">Carry on</h2>
              <div className="mt-3 grid grid-cols-[repeat(auto-fill,minmax(15rem,1fr))] gap-x-8">
                {upNext.map((u) => (
                  <Continuing
                    key={u.show.id}
                    id={u.show.id}
                    kind="show"
                    title={u.show.title}
                    thumb={mediaMeta(u.show, "thumb")}
                    detail={`S${u.next.season}E${u.next.number}${u.next.title ? ` · ${u.next.title}` : ""}`}
                    episode={{ id: u.next.id, label: `S${u.next.season}E${u.next.number}` }}
                  />
                ))}
                {reading.map((b) => {
                  const page = (b.properties as Record<string, unknown>).current_page
                  const pages = mediaMeta(b, "pages")
                  return (
                    <Continuing
                      key={b.id}
                      id={b.id}
                      kind={b.type}
                      title={b.title}
                      thumb={mediaMeta(b, "thumb")}
                      detail={typeof page === "number" && typeof pages === "number" ? `Page ${page} of ${pages}` : "Reading"}
                    />
                  )
                })}
              </div>
            </section>
          )}
        </div>

        <Margin
          data={current ? data : undefined}
          money={money}
          kcal={meals.reduce((n, m) => n + (m.totals?.kcal ?? 0), 0)}
          goal={nutrition?.calorie_target}
          sessions={training.loaded ? training.week.workouts : undefined}
          current={current}
          date={date}
        />
      </div>
    </Page>
  )
}

function relative(date: string, today: string) {
  const days = Math.round((parseISO(date).getTime() - parseISO(today).getTime()) / 86_400_000)
  if (days === -1) return "yesterday"
  if (days === 1) return "tomorrow"
  return days < 0 ? `${-days} days ago` : `in ${days} days`
}

// Today in a sentence, from what the day holds: no model writes it.
function Brief({ data, now }: { data: Today; now: Date }) {
  const events = data.events.filter((e) => !e.allDay)
  const on = events.find((e) => e.start <= now && e.end > now)
  const next = events.filter((e) => e.start > now).sort((a, b) => a.start.getTime() - b.start.getTime())[0]
  const tasks = (data.tasks ?? []).filter((t) => !t.parent_id)
  const late = tasks.filter((t) => t.overdue).length
  const parts: ReactNode[] = []
  if (on)
    parts.push(
      <span key="on">
        <b className="font-medium text-foreground">{on.title || "An event"}</b> is on until {format(on.end, "HH:mm")}.{" "}
      </span>,
    )
  if (next)
    parts.push(
      <span key="next">
        {on ? "Then " : ""}
        <b className="font-medium text-foreground">{next.title || "An event"}</b> at {format(next.start, "HH:mm")}
        {next.location ? `, at ${next.location}` : ""}.{" "}
      </span>,
    )
  if (!on && !next)
    parts.push(<span key="none">{events.length ? "Nothing more on the calendar today. " : "Nothing on the calendar today. "}</span>)
  if (tasks.length)
    parts.push(
      <span key="tasks">
        {count(tasks.length)} {tasks.length === 1 ? "thing" : "things"} to do
        {late ? (
          <>
            ,{" "}
            <b className="font-medium text-foreground">
              {late === tasks.length ? (late === 1 ? "and it is late" : "all of them late") : `${count(late).toLowerCase()} of them late`}
            </b>
          </>
        ) : null}
        .{" "}
      </span>,
    )
  return <>{parts}</>
}

// Another day in a sentence: what happened on it, or what's planned for it.
function Recap({
  past,
  events,
  meals,
  spent,
  currency,
  workouts,
  due,
}: {
  past: boolean
  events: number
  meals: Meal[]
  spent: Transaction[]
  currency: string
  workouts: number
  due: number
}) {
  const parts: string[] = []
  if (events) parts.push(`${count(events)} ${events === 1 ? "event" : "events"} on the calendar.`)
  if (due) parts.push(`${count(due)} ${due === 1 ? "thing is" : "things are"} due.`)
  const kcal = Math.round(meals.reduce((n, m) => n + (m.totals?.kcal ?? 0), 0))
  if (meals.length)
    parts.push(`${count(meals.length)} ${meals.length === 1 ? "meal" : "meals"}${kcal ? `, ${kcal.toLocaleString()} kcal` : ""}.`)
  const out = spent.filter((t) => t.kind === "spending").reduce((n, t) => n + t.amount, 0)
  if (out) parts.push(`${cash(out, currency)} spent.`)
  if (workouts) parts.push(`${count(workouts)} ${workouts === 1 ? "session" : "sessions"} of training.`)
  if (!parts.length) return <>{past ? "Nothing was written down for this day." : "Nothing is planned for this day yet."}</>
  return <>{parts.join(" ")}</>
}

const words = ["No", "One", "Two", "Three", "Four", "Five", "Six", "Seven", "Eight", "Nine", "Ten", "Eleven", "Twelve"]
const count = (n: number) => words[n] ?? String(n)

function Row({
  time,
  mark,
  title,
  detail,
  right,
  onClick,
}: {
  time?: string
  mark: ReactNode
  title: ReactNode
  detail?: ReactNode
  right?: ReactNode
  onClick?: () => void
}) {
  const Tag = onClick ? "button" : "div"
  return (
    <Tag
      onClick={onClick}
      className={cn(
        "grid w-full grid-cols-[2.5rem_1.875rem_minmax(0,1fr)_auto] items-center gap-x-3 border-b py-2.5 text-left max-md:grid-cols-[1.875rem_minmax(0,1fr)_auto]",
        onClick && "hover:bg-accent/40",
      )}
    >
      <span className="text-right text-[13px] font-medium text-muted-foreground tabular-nums max-md:hidden">{time}</span>
      {mark}
      <span className="min-w-0">
        <span className="block truncate text-[15px] leading-snug font-semibold">{title}</span>
        {detail && <span className="mt-0.5 flex items-center gap-2 truncate text-[13px] text-muted-foreground">{detail}</span>}
      </span>
      {right && <span className="text-sm text-ink-2 tabular-nums">{right}</span>}
    </Tag>
  )
}

function Mark({ icon, className }: { icon: ReactNode; className?: string }) {
  return (
    <span className={cn("flex size-[1.875rem] shrink-0 items-center justify-center rounded-full [&_svg]:size-4", className)}>{icon}</span>
  )
}

function MealRow({ meal, date, timed }: { meal: Meal; date: string; timed?: boolean }) {
  const navigate = useNavigate()
  const kind = MEALS.find((m) => m.kind === meal.meal)
  const Icon = kind?.icon ?? Utensils
  const at = meal.eaten_at ? format(new Date(meal.eaten_at), "HH:mm") : ""
  return (
    <Row
      onClick={() => navigate({ to: "/food", search: { date } })}
      time={timed ? at : ""}
      mark={<Mark className="bg-ochre-soft text-ochre" icon={<Icon />} />}
      title={meal.title || kind?.label || "Meal"}
      detail={
        <>
          {timed && <span className="md:hidden">{at}</span>}
          {meal.title && kind ? kind.label : null}
        </>
      }
      right={meal.totals?.kcal ? `${Math.round(meal.totals.kcal).toLocaleString()} kcal` : null}
    />
  )
}

function EventRow({ e, now, live }: { e: CalEvent; now: Date; live: boolean }) {
  const openEntity = useOpenEntity()
  const mins = differenceInMinutes(e.start, now)
  const on = live && !e.allDay && e.start <= now && e.end > now
  const over = live && !e.allDay && e.end <= now
  return (
    <div className={cn(over && "opacity-55")}>
      <Row
        onClick={() => openEntity(e.id)}
        time={e.allDay ? "" : format(e.start, "HH:mm")}
        mark={<Mark className="bg-event-soft text-event" icon={<CalendarDays />} />}
        title={
          <span className="flex items-center gap-2">
            <span className="truncate">{e.title || "Untitled"}</span>
          </span>
        }
        detail={
          <>
            <span className="md:hidden">{e.allDay ? "All day" : format(e.start, "HH:mm")}</span>
            {e.allDay ? <span className="max-md:hidden">All day</span> : <span>until {format(e.end, "HH:mm")}</span>}
            {e.location && (
              <span className="flex min-w-0 items-center gap-1">
                <MapPin className="size-3 shrink-0" />
                <span className="truncate">{e.location}</span>
              </span>
            )}
          </>
        }
        right={
          on ? (
            <span className="font-semibold text-rubric">Now</span>
          ) : live && !e.allDay && mins > 0 && mins <= 90 ? (
            <span className="font-semibold text-rubric">in {mins} min</span>
          ) : null
        }
      />
    </div>
  )
}

function NowLine({ now }: { now: Date }) {
  return (
    <div className="relative grid h-0 grid-cols-[2.5rem_minmax(0,1fr)] items-center gap-x-3 max-md:grid-cols-1" aria-hidden="true">
      <span className="bg-background text-right text-[13px] font-bold text-rubric tabular-nums max-md:hidden">{format(now, "HH:mm")}</span>
      <span className="relative h-[1.5px] bg-rubric before:absolute before:-top-[3px] before:-left-1 before:size-2 before:rounded-full before:bg-rubric" />
    </div>
  )
}

function Continuing({
  id,
  kind,
  title,
  thumb,
  detail,
  episode,
}: {
  id: string
  kind: string
  title: string
  thumb: unknown
  detail: string
  episode?: { id: string; label: string }
}) {
  const log = useMarkWatched()
  return (
    <div className="flex items-center gap-3 border-b py-2.5">
      <Link to="/library/$id" params={{ id }} className="flex min-w-0 flex-1 items-center gap-3">
        <Poster src={thumb} title={title} kind={kind} className="w-9 shrink-0" />
        <span className="min-w-0">
          <span className="block truncate font-serif text-[17px] leading-tight font-medium italic">{title}</span>
          <span className="block truncate text-[13px] text-muted-foreground">{detail}</span>
        </span>
      </Link>
      {episode && (
        <button
          title={`Mark ${episode.label} watched`}
          aria-label={`Mark ${episode.label} watched`}
          disabled={log.isPending}
          onClick={() => log.mutate({ ids: [episode.id] }, { onSuccess: () => toast.success(`Watched ${episode.label}`) })}
          className="flex size-8 shrink-0 items-center justify-center rounded-full border hover:bg-accent"
        >
          <Check className="size-4" />
        </button>
      )}
    </div>
  )
}

// Beside the day: what waits for you, what Arza is doing, the ledgers in a line each, and what's worth picking up again.
function Margin({
  data,
  money,
  kcal,
  goal,
  sessions,
  current,
  date,
}: {
  data?: Today
  money?: Money
  kcal: number
  goal?: number
  sessions?: number
  current: boolean
  date: string
}) {
  const openEntity = useOpenEntity()
  const notes = (data?.recent_notes ?? []).slice(0, 4)
  const again = (data?.resurface ?? []).slice(0, 3)
  const others = (data?.by_others ?? []).slice(0, 4)
  const month = date.slice(0, 7)
  const upto = Number(date.slice(8, 10))
  const daily = (money?.daily ?? []).slice(Math.max(0, upto - 7), upto)
  const top = Math.max(1, ...daily)
  return (
    <aside className="min-w-0 space-y-7 lg:pt-2">
      <MarginSection title={current ? "The ledgers" : "That day"}>
        {current && money && (money.monthly_budget || money.spent > 0) && (
          <Link
            to="/money"
            search={month === dayKey(new Date()).slice(0, 7) ? {} : { month }}
            className="mt-3 grid grid-cols-[1.25rem_minmax(0,1fr)_auto] items-center gap-2.5 text-sm text-ink-2 hover:text-foreground"
          >
            <Wallet className="size-4 text-earth" />
            <span className="truncate">
              {money.left !== undefined ? (
                <>
                  <b className="font-semibold text-foreground">{cash(Math.round(money.left), money.currency)}</b> left this month
                </>
              ) : (
                <>
                  <b className="font-semibold text-foreground">{cash(Math.round(money.spent), money.currency)}</b> spent this month
                </>
              )}
            </span>
            <span className="flex h-4.5 items-end gap-0.5" aria-hidden="true">
              {daily.map((v, i) => (
                <span
                  key={i}
                  className={cn("w-1 rounded-[1px]", v > 0 ? "bg-earth" : "bg-rule-2")}
                  style={{ height: v > 0 ? `${Math.max(18, (v / top) * 100)}%` : "2px" }}
                />
              ))}
            </span>
          </Link>
        )}
        <Link
          to="/food"
          search={current ? {} : { date }}
          className="mt-3 grid grid-cols-[1.25rem_minmax(0,1fr)] items-center gap-2.5 text-sm text-ink-2 hover:text-foreground"
        >
          <Utensils className="size-4 text-ochre" />
          <span className="truncate">
            <b className="font-semibold text-foreground">{Math.round(kcal).toLocaleString()}</b>
            {goal ? ` of ${Math.round(goal).toLocaleString()} kcal` : " kcal"} {current ? "today" : "eaten"}
          </span>
        </Link>
        {current && sessions !== undefined && (
          <Link
            to="/health"
            search={{}}
            className="mt-3 grid grid-cols-[1.25rem_minmax(0,1fr)] items-center gap-2.5 text-sm text-ink-2 hover:text-foreground"
          >
            <Dumbbell className="size-4 text-madder" />
            <span className="truncate">
              <b className="font-semibold text-foreground">{sessions}</b> {sessions === 1 ? "session" : "sessions"} this week
            </span>
          </Link>
        )}
      </MarginSection>
      {others.length > 0 && (
        <MarginSection title="Done for you">
          {others.map((o) => (
            <button
              key={o.id}
              onClick={() => o.entity_id && openEntity(o.entity_id)}
              className="mt-2.5 grid w-full grid-cols-[0.75rem_minmax(0,1fr)] gap-2.5 text-left"
            >
              <span className={cn("mt-[0.45rem] size-2 rounded-full", o.actor_kind === "user" ? "bg-ink-2" : "bg-gold")} />
              <span className="min-w-0">
                <span className="block truncate font-serif text-[17px] leading-snug text-ink-2">{o.entity_title || "Something"}</span>
                <span className="block truncate text-[13px] text-faint">{o.actor_label}</span>
              </span>
            </button>
          ))}
        </MarginSection>
      )}
      {notes.length > 0 && (
        <MarginSection title="Lately written">
          {notes.map((n) => (
            <Link
              key={n.id}
              to="/notes/$noteId"
              params={{ noteId: n.id }}
              className="mt-2 block truncate font-serif text-[17px] leading-snug text-ink-2 hover:text-foreground"
            >
              {n.title || "Untitled"}
            </Link>
          ))}
        </MarginSection>
      )}
      {again.length > 0 && (
        <MarginSection title="Back to mind">
          {again.map((n) => (
            <button
              key={n.id}
              onClick={() => void openEntity(n)}
              className="mt-2 block w-full truncate text-left font-serif text-[17px] leading-snug text-ink-2 italic hover:text-foreground"
            >
              {n.title || "Untitled"}
            </button>
          ))}
        </MarginSection>
      )}
    </aside>
  )
}

function MarginSection({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="border-t pt-5 first:border-t-0 first:pt-0">
      <h2 className="text-[12px] font-semibold tracking-[0.09em] text-muted-foreground uppercase">{title}</h2>
      {children}
    </section>
  )
}
