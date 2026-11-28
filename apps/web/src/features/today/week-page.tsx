import { Link, useNavigate, useSearch } from "@tanstack/react-router"
import { addDays, format, parseISO, startOfWeek } from "date-fns"
import { ChevronLeft, ChevronRight, Printer } from "lucide-react"
import type { ReactNode } from "react"
import { useCalendar } from "@/api/hooks"
import { Page } from "@/components/page"
import { Button } from "@/components/ui/button"
import { dayKey, onDay, toCalEvent, WEEK_STARTS_ON, type CalEvent } from "@/features/calendar/events"
import { useMeals, useMoneySummary, useRecentNotes, useTrainingLog, useTransactions } from "@/features/calendar/lived"
import { useTasks } from "@/features/tasks/api"
import { cn } from "@/lib/utils"

const words = ["No", "One", "Two", "Three", "Four", "Five", "Six", "Seven", "Eight", "Nine", "Ten", "Eleven", "Twelve"]
const count = (n: number) => words[n] ?? String(n)
const many = (n: number, one: string, more: string) => `${count(n)} ${n === 1 ? one : more}`

function cash(v: number, currency: string) {
  try {
    return new Intl.NumberFormat(undefined, { style: "currency", currency, maximumFractionDigits: 0 }).format(v)
  } catch {
    return `${Math.round(v)} ${currency}`
  }
}

/**
 * A week set out as a letter, from what was written down in it: what was watched and read, spent, eaten and trained,
 * what was on and what got done. Nothing writes it but the week itself, and it prints.
 */
export function WeekPage() {
  const search = useSearch({ strict: false }) as { date?: string }
  const navigate = useNavigate()
  const start = startOfWeek(search.date ? parseISO(search.date) : new Date(), { weekStartsOn: WEEK_STARTS_ON })
  const days = Array.from({ length: 7 }, (_, i) => addDays(start, i))
  const keys = days.map(dayKey)
  const first = keys[0],
    last = keys[6]
  const inWeek = (d?: string) => !!d && d.slice(0, 10) >= first && d.slice(0, 10) <= last
  const go = (n: number) => navigate({ to: "/week", search: { date: dayKey(addDays(start, n * 7)) } })

  const { data: items = [] } = useCalendar(first, last)
  const meals = useMeals()
  const { data: money } = useMoneySummary(last.slice(0, 7))
  const transactions = useTransactions()
  const training = useTrainingLog()
  const { data: done = [] } = useTasks("done")
  const { data: notes = [] } = useRecentNotes()

  const events = items
    .filter((i) => i.kind === "event")
    .map(toCalEvent)
    .filter((e): e is CalEvent => !!e)
  const currency = money?.currency ?? "USD"
  const tx = transactions.filter((t) => inWeek(t.date) && t.kind === "spending")
  const spent = tx.reduce((n, t) => n + t.amount, 0)
  const perDay = keys.map((k) => tx.filter((t) => t.date === k).reduce((n, t) => n + t.amount, 0))
  const byCategory = [
    ...tx.reduce((m, t) => m.set(t.category || "Other", (m.get(t.category || "Other") ?? 0) + t.amount), new Map<string, number>()),
  ].sort((a, b) => b[1] - a[1])
  const eaten = keys.map((k) => meals.filter((m) => m.date === k)).filter((d) => d.length > 0)
  const kcal = eaten.length ? eaten.flat().reduce((n, m) => n + (m.totals.kcal ?? 0), 0) / eaten.length : 0
  const workouts = training.workouts.filter((w) => inWeek(w.date) && !w.active)
  const activities = training.activities.filter((a) => inWeek(a.date))
  const minutes = [...workouts, ...activities].reduce((n, w) => n + (w.minutes ?? 0), 0)
  const finished = done.filter((t) => inWeek((t.properties as Record<string, unknown>).completed_at as string | undefined))
  const written = notes.filter((n) => inWeek(n.updated_at))
  const top = Math.max(1, ...perDay)
  const nothing =
    !events.length && !tx.length && !eaten.length && !workouts.length && !activities.length && !finished.length && !written.length

  const opening = [
    events.length ? `${many(events.length, "thing", "things")} on the calendar` : "",
    finished.length ? `${many(finished.length, "task", "tasks").toLowerCase()} done` : "",
    spent > 0 ? `${cash(spent, currency)} spent` : "",
    workouts.length + activities.length
      ? `${many(workouts.length + activities.length, "session", "sessions").toLowerCase()} of training`
      : "",
  ].filter(Boolean)

  return (
    <Page className="print:p-0">
      <article className="mx-auto max-w-[44rem]">
        <header className="flex items-end justify-between gap-4">
          <div>
            <div className="small-caps text-[17px] leading-none font-semibold text-rubric">The week</div>
            <h1 className="mt-1.5 font-serif text-[52px] leading-none font-medium tracking-tight max-md:text-[40px]">
              {format(days[0], "d")}
              {days[0].getMonth() !== days[6].getMonth() ? ` ${format(days[0], "MMMM")}` : ""} to {format(days[6], "d MMMM")}
            </h1>
          </div>
          <div className="flex items-center gap-1 pb-1 print:hidden">
            <button
              onClick={() => go(-1)}
              aria-label="The week before"
              className="flex size-8 items-center justify-center rounded-full text-muted-foreground hover:bg-accent hover:text-foreground"
            >
              <ChevronLeft className="size-4" />
            </button>
            <button
              onClick={() => go(1)}
              aria-label="The week after"
              className="flex size-8 items-center justify-center rounded-full text-muted-foreground hover:bg-accent hover:text-foreground"
            >
              <ChevronRight className="size-4" />
            </button>
            <Button variant="outline" size="sm" className="ml-1" onClick={() => window.print()}>
              <Printer className="size-3.5" /> Print
            </Button>
          </div>
        </header>

        <p className="brief mt-6 border-b pb-6 font-serif text-[24px] leading-[1.42] text-pretty text-ink-2 max-md:text-[20px]">
          {nothing
            ? "Nothing was written down this week."
            : opening.length
              ? sentence(opening)
              : "A quiet week on the calendar and in the ledgers."}
        </p>

        {tx.length > 0 && (
          <Part title="Money">
            <div className="flex items-end justify-between gap-6">
              <p>
                <b className="font-medium text-foreground">{cash(spent, currency)}</b> went out
                {byCategory.length > 0 && (
                  <>
                    , most of it on {byCategory[0][0].toLowerCase()} ({cash(byCategory[0][1], currency)})
                    {byCategory[1] ? ` and ${byCategory[1][0].toLowerCase()} (${cash(byCategory[1][1], currency)})` : ""}
                  </>
                )}
                .
              </p>
              <span className="flex h-10 shrink-0 items-end gap-1" aria-hidden="true">
                {perDay.map((v, i) => (
                  <span
                    key={i}
                    className={cn("w-2 rounded-[1px]", v > 0 ? "bg-earth" : "bg-rule-2")}
                    style={{ height: v > 0 ? `${Math.max(12, (v / top) * 100)}%` : "2px" }}
                  />
                ))}
              </span>
            </div>
          </Part>
        )}

        {eaten.length > 0 && (
          <Part title="Food">
            <p>
              Written down on <b className="font-medium text-foreground">{count(eaten.length).toLowerCase()} of the seven days</b>, about{" "}
              {Math.round(kcal).toLocaleString()} kcal on each.
            </p>
          </Part>
        )}

        {workouts.length + activities.length > 0 && (
          <Part title="Body">
            <p>
              <b className="font-medium text-foreground">{many(workouts.length + activities.length, "session", "sessions")}</b>
              {minutes ? `, ${Math.round(minutes)} minutes in all` : ""}
              {workouts.length ? `: ${[...new Set(workouts.map((w) => w.title || "a workout"))].join(", ")}` : ""}.
            </p>
          </Part>
        )}

        {events.length > 0 && (
          <Part title="What was on">
            {days.map((d) => {
              const on = events.filter((e) => onDay(e, d))
              if (!on.length) return null
              return (
                <p key={dayKey(d)} className="grid grid-cols-[6.5rem_minmax(0,1fr)] gap-x-3 py-0.5">
                  <span className="text-muted-foreground">{format(d, "EEEE")}</span>
                  <span>{on.map((e) => e.title || "Untitled").join(", ")}</span>
                </p>
              )
            })}
          </Part>
        )}

        {finished.length > 0 && (
          <Part title="Done">
            <p>{finished.map((t) => t.title || "Untitled").join(", ")}.</p>
          </Part>
        )}

        {written.length > 0 && (
          <Part title="Written">
            <p>
              {written.map((n, i) => (
                <span key={n.id}>
                  {i > 0 && ", "}
                  <Link
                    to="/notes/$noteId"
                    params={{ noteId: n.id }}
                    className="underline decoration-rule-2 underline-offset-4 hover:decoration-foreground"
                  >
                    {n.title || "Untitled"}
                  </Link>
                </span>
              ))}
              .
            </p>
          </Part>
        )}
      </article>
    </Page>
  )
}

function sentence(parts: string[]) {
  const s = parts.length > 1 ? `${parts.slice(0, -1).join(", ")} and ${parts[parts.length - 1]}` : parts[0]
  return (/^[a-z]/i.test(s) ? s[0].toUpperCase() + s.slice(1) : `This week, ${s}`) + "."
}

function Part({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="break-inside-avoid border-b py-6 last:border-b-0">
      <h2 className="small-caps mb-2.5 text-[15px] font-semibold text-muted-foreground">{title}</h2>
      <div className="font-serif text-[20px] leading-[1.45] text-pretty text-ink-2">{children}</div>
    </section>
  )
}
