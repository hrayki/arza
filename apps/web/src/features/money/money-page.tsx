import { useMutation, useQueries, useQuery, useQueryClient } from "@tanstack/react-query"
import { useNavigate, useSearch } from "@tanstack/react-router"
import { addDays, addMonths, differenceInCalendarDays, endOfMonth, format, getDaysInMonth, parseISO } from "date-fns"
import { Check, ChevronDown, Paperclip, Pencil, Plus, Wallet } from "lucide-react"
import { useState } from "react"
import { toast } from "sonner"
import { api, unwrap, type EntitySummary } from "@/api/client"
import type { components } from "@/api/schema"
import { keys, useCalendar, useUpdateEntity } from "@/api/hooks"
import { Card, CardLink, IconChip, Page, PageHeader, PageTools, Stepper } from "@/components/page"
import { Teach } from "@/components/teach"
import { Button } from "@/components/ui/button"
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { Input } from "@/components/ui/input"
import { SegmentedControl, Select } from "@/components/ui/select"
import { ColumnChart, LineChart } from "@/components/charts"
import { cn } from "@/lib/utils"
import { look } from "./categories"

export type MoneySearch = { month?: string; view?: "transactions" }
type Raw = components["schemas"]["MoneySummary"]
type Occurrence = components["schemas"]["ScheduleItem"]
type Tx = {
  id: string
  title: string
  amount: number
  currency: string
  kind: string
  date: string
  category?: string
  account?: string
  receipt?: string
}
type Bill = {
  id: string
  title: string
  cost: number
  currency?: string
  due: string
  status: "paid" | "due" | "missed" | "coming"
  paid_on?: string
}
type Summary = {
  currency: string
  month: string
  spent: number
  received: number
  monthly_budget?: number
  left?: number
  daily: number[]
  categories: { name: string; spent: number; budget?: number; budget_id?: string; usual?: number }[]
  transactions: Tx[]
  accounts: { id: string; name: string; currency: string; closed?: boolean }[]
  known_categories: string[]
  bills: Bill[]
  suggested_bills: { key: string; title: string; amount: number; currency: string; day: number; months: number; last: string }[]
  months: { month: string; spent: number; received: number }[]
}
type Kind = "spending" | "income" | "transfer"

const moneyKey = (month: string) => ["money", "summary", month] as const
const ledgerKey = ["money", "ledger"] as const

const spendingCategories = [
  "Groceries",
  "Eating out",
  "Housing",
  "Bills",
  "Transport",
  "Shopping",
  "Health",
  "Fun",
  "Subscriptions",
  "Travel",
  "Education",
  "Gifts",
  "Other",
]
const incomeCategories = ["Salary", "Other income"]

const str = (v: unknown) => (typeof v === "string" ? v : "")
const num = (v: unknown) => (typeof v === "number" ? v : 0)
const round2 = (v: number) => Math.round(v * 100) / 100
const shift = (month: string, n: number) => format(addMonths(parseISO(`${month}-01`), n), "yyyy-MM")
const dayOf = (d: Date) => format(d, "yyyy-MM-dd")

async function ledger() {
  const out = new Map<string, EntitySummary>()
  for (let offset = 0; ; offset += 500) {
    const page =
      (await unwrap(api.GET("/api/v1/entities", { params: { query: { type: "transaction,budget", limit: 500, offset } } }))) ?? []
    for (const e of page) out.set(e.id, e)
    if (page.length < 500) return [...out.values()]
  }
}

function billWords(s: string) {
  return [...new Set(s.toLowerCase().match(/\p{L}{3,}/gu) ?? [])]
}

function shareWord(a: string[], b: string[]) {
  return a.some((w) => w.length >= 4 && b.includes(w))
}

function spentBy(r?: Raw) {
  const out = new Map<string, { name: string; spent: number; budget: number }>()
  for (const c of r?.categories ?? []) {
    const name = c.category === "Uncategorised" ? "Other" : c.category
    const row = out.get(name.toLowerCase())
    if (row) {
      row.spent += c.spent
      row.budget += c.budget
    } else out.set(name.toLowerCase(), { name, spent: c.spent, budget: c.budget })
  }
  return out
}

function billsDue(occurrences: Occurrence[], txs: Tx[], main: string): Bill[] {
  const now = new Date()
  const used = new Set<string>()
  const out: Bill[] = []
  for (const o of occurrences) {
    if (o.kind !== "event" || o.properties.subscription !== true || !o.date) continue
    const cost = num(o.properties.cost)
    const currency = str(o.properties.currency) || undefined
    const words = billWords(o.title)
    const from = dayOf(addDays(parseISO(o.date), -6))
    const to = dayOf(addDays(parseISO(o.date), 10))
    let best: Tx | undefined
    for (const p of txs) {
      if (p.kind !== "spending" || used.has(p.id) || p.date < from || p.date > to || p.currency !== (currency ?? main)) continue
      const named = shareWord(words, billWords(p.title))
      const diff = Math.abs(p.amount - cost)
      if (cost <= 0 || !((named && diff <= 0.5 * cost) || diff <= 0.02 * cost)) continue
      if (!best || (named && !shareWord(words, billWords(best.title)))) best = p
    }
    const bill = { id: o.id, title: o.title, cost, currency, due: o.date }
    if (best) {
      used.add(best.id)
      out.push({ ...bill, status: "paid", paid_on: best.date })
    } else
      out.push({
        ...bill,
        status: o.date < dayOf(addDays(now, -3)) ? "missed" : o.date < dayOf(addDays(now, 8)) ? "due" : "coming",
      })
  }
  return out.sort((a, b) => a.due.localeCompare(b.due))
}

function suggestBills(txs: Tx[], subscriptions: Raw["subscriptions"], month: string, main: string): Summary["suggested_bills"] {
  const now = new Date()
  const since = dayOf(addMonths(now, -6))
  const groups = new Map<string, Tx[]>()
  for (const p of txs) {
    if (p.kind !== "spending" || p.currency !== main || p.date < since || p.date.slice(0, 7) > month) continue
    const key = billWords(p.title).slice(0, 3).join(" ")
    if (key) groups.set(key, [...(groups.get(key) ?? []), p])
  }
  const bills = (subscriptions ?? []).map((b) => ({ ...b, words: billWords(b.title) }))
  const out: Summary["suggested_bills"] = []
  for (const [key, list] of groups) {
    const byMonth = new Map<string, Tx>()
    for (const p of list) {
      const cur = byMonth.get(p.date.slice(0, 7))
      if (!cur || p.date > cur.date) byMonth.set(p.date.slice(0, 7), p)
    }
    if (byMonth.size < 3) continue
    const picked = [...byMonth.values()]
    const amounts = picked.map((p) => p.amount).sort((a, b) => a - b)
    const days = picked.map((p) => Number(p.date.slice(8, 10))).sort((a, b) => a - b)
    const last = picked.reduce((a, b) => (b.date > a.date ? b : a))
    const median = amounts[Math.floor(amounts.length / 2)]
    if (median <= 0 || amounts[0] < 0.8 * median || amounts[amounts.length - 1] > 1.2 * median) continue
    if (days[days.length - 1] - days[0] > 7 || last.date < dayOf(addDays(now, -45))) continue
    const words = billWords(last.title)
    const known = bills.some(
      (b) => shareWord(words, b.words) || ((!b.currency || b.currency === main) && Math.abs(b.cost - median) <= 0.02 * median),
    )
    if (known) continue
    out.push({
      key,
      title: last.title,
      amount: round2(median),
      currency: main,
      day: days[Math.floor(days.length / 2)],
      months: byMonth.size,
      last: last.date,
    })
  }
  return out.sort((a, b) => b.amount - a.amount).slice(0, 5)
}

function build(month: string, raw: Map<string, Raw>, items: EntitySummary[], occurrences?: Occurrence[]): Summary | undefined {
  const r = raw.get(month)
  if (!r) return undefined
  const main = r.currency
  const accounts = (r.accounts ?? []).map((a) => ({ id: a.id, name: a.title, currency: a.currency, closed: a.closed }))
  const names = new Map(accounts.map((a) => [a.id, a.name]))
  const budgets = items.filter((e) => e.type === "budget")
  const all: Tx[] = items
    .filter((e) => e.type === "transaction")
    .map((e) => ({
      id: e.id,
      title: e.title,
      amount: num(e.properties.amount),
      currency: str(e.properties.currency) || main,
      kind: str(e.properties.kind) || "spending",
      date: str(e.properties.date),
      category: str(e.properties.category) || undefined,
      account: names.get(str(e.properties.account)),
      receipt: str(e.properties.receipt) || undefined,
    }))
  const transactions = all.filter((t) => t.date.startsWith(month)).sort((a, b) => b.date.localeCompare(a.date))
  const daily = Array.from({ length: getDaysInMonth(parseISO(`${month}-01`)) }, () => 0)
  for (const t of transactions) {
    const d = Number(t.date.slice(8, 10))
    if (t.kind === "spending" && t.currency === main && d >= 1 && d <= daily.length) daily[d - 1] = round2(daily[d - 1] + t.amount)
  }
  const before = [1, 2, 3].map((i) => spentBy(raw.get(shift(month, -i))))
  const categories = [...spentBy(r).values()]
    .map((c) => {
      const b = budgets.find((e) => str(e.properties.category).toLowerCase() === c.name.toLowerCase())
      const usual = before.reduce((n, m) => n + (m.get(c.name.toLowerCase())?.spent ?? 0), 0)
      return {
        name: c.name,
        spent: round2(c.spent),
        ...(b ? { budget: round2(c.budget), budget_id: b.id } : {}),
        ...(usual > 0 ? { usual: round2(usual / 3) } : {}),
      }
    })
    .sort((a, b) => b.spent - a.spent || a.name.localeCompare(b.name))
  const known = [...spendingCategories, ...incomeCategories]
  for (const c of [...all.map((t) => t.category ?? ""), ...budgets.map((b) => str(b.properties.category))])
    if (c && !known.some((k) => k.toLowerCase() === c.toLowerCase())) known.push(c)
  const budget = r.total_budget > 0 ? r.total_budget : undefined
  return {
    currency: main,
    month,
    spent: r.spent,
    received: r.income,
    monthly_budget: budget,
    left: budget != null ? r.left_to_spend : undefined,
    daily,
    categories,
    transactions,
    accounts,
    known_categories: known,
    bills: occurrences ? billsDue(occurrences, all, main) : [],
    suggested_bills: occurrences && month === format(new Date(), "yyyy-MM") ? suggestBills(all, r.subscriptions, month, main) : [],
    months: Array.from({ length: 12 }, (_, i) => {
      const m = shift(month, i - 11)
      return { month: m, spent: raw.get(m)?.spent ?? 0, received: raw.get(m)?.income ?? 0 }
    }),
  }
}

function amount(v: number, currency: string) {
  try {
    return new Intl.NumberFormat(undefined, { style: "currency", currency, maximumFractionDigits: v % 1 === 0 ? 0 : 2 }).format(v)
  } catch {
    return `${v.toFixed(2)} ${currency}`
  }
}

const views = [
  ["overview", "Overview"],
  ["transactions", "Transactions"],
] as const

export function MoneyPage() {
  const search = useSearch({ from: "/app/money" })
  const navigate = useNavigate({ from: "/money" })
  const month = search.month ?? format(new Date(), "yyyy-MM")
  const view = search.view ?? "overview"
  const prevMonth = format(addMonths(parseISO(`${month}-01`), -1), "yyyy-MM")
  const span = Array.from({ length: 12 }, (_, i) => shift(month, i - 11))
  const summaries = useQueries({
    queries: span.map((m) => ({
      queryKey: moneyKey(m),
      queryFn: () => unwrap(api.GET("/api/v1/money/summary", { params: { query: { month: m } } })),
    })),
  })
  const items = useQuery({ queryKey: ledgerKey, queryFn: ledger })
  const calendar = useCalendar(`${month}-01`, dayOf(endOfMonth(parseISO(`${month}-01`))))
  const raw = new Map(summaries.flatMap((q, i) => (q.data ? [[span[i], q.data] as const] : [])))
  const ready = raw.size === span.length && items.data && calendar.data && !calendar.isPlaceholderData
  const data = ready ? build(month, raw, items.data, calendar.data) : undefined
  const prev = ready ? build(prevMonth, raw, items.data) : undefined
  const [logging, setLogging] = useState(false)
  const step = (n: number) => navigate({ search: (s) => ({ ...s, month: format(addMonths(parseISO(`${month}-01`), n), "yyyy-MM") }) })
  const show = (v: (typeof views)[number][0]) => navigate({ search: (s) => ({ ...s, view: v === "overview" ? undefined : v }) })

  return (
    <Page>
      <PageHeader
        title="Money"
        tabs={{ value: view, options: views, onChange: show }}
        actions={
          <>
            {data && <CurrencyPick current={data.currency} used={data.transactions.map((t) => t.currency)} />}
            <Button size="sm" className="h-8 max-sm:w-8 max-sm:px-0" onClick={() => setLogging(true)} aria-label="Log money">
              <Plus className="size-3.5" /> <span className="max-sm:hidden">Log</span>
            </Button>
          </>
        }
      />
      <PageTools>
        <Stepper
          onStep={step}
          label={
            <>
              <span className="max-sm:hidden">{format(parseISO(`${month}-01`), "MMMM yyyy")}</span>
              <span className="sm:hidden">{format(parseISO(`${month}-01`), "MMM yyyy")}</span>
            </>
          }
        />
      </PageTools>
      {data && view === "overview" && <Overview data={data} prev={prev} month={month} onAll={() => show("transactions")} />}
      {data && view === "transactions" && <AllTransactions data={data} />}
      {logging && data && <LogDialog data={data} onClose={() => setLogging(false)} />}
    </Page>
  )
}

function Overview({ data, prev, month, onAll }: { data: Summary; prev?: Summary; month: string; onAll: () => void }) {
  const hasBills = data.bills.length > 0 || data.suggested_bills.length > 0
  return (
    <div className="flex flex-col gap-6">
      <Hero data={data} prev={prev} />
      <div className={cn("grid grid-cols-1 items-start gap-6", (hasBills || data.transactions.length > 0) && "lg:grid-cols-2")}>
        <Card title="Spending by category">
          <Categories data={data} month={month} />
        </Card>
        {(hasBills || data.transactions.length > 0) && (
          <div className="flex flex-col gap-6">
            {data.transactions.length > 0 && (
              <Card title="Recent" action={<CardLink onClick={onAll}>All {data.transactions.length}</CardLink>}>
                <ul className="-my-1.5">
                  {data.transactions.slice(0, 6).map((t) => (
                    <TxRow key={t.id} t={t} day />
                  ))}
                </ul>
              </Card>
            )}
            {hasBills && <Bills data={data} month={month} />}
          </div>
        )}
      </div>
      {data.transactions.length === 0 && <TeachMoney />}
    </div>
  )
}

// Where the month stands: what's left of what there is to spend, how fast it's going against an even pace and last
// month, and the month's totals.
function Hero({ data, prev }: { data: Summary; prev?: Summary }) {
  const cur = data.currency
  const now = new Date()
  const days = data.daily?.length ?? 30
  const current = data.month === format(now, "yyyy-MM")
  const past = data.month < format(now, "yyyy-MM")
  const elapsed = current ? now.getDate() : past ? days : 0
  const lastByNow = prev ? (prev.daily ?? []).slice(0, elapsed).reduce((a, b) => a + b, 0) : 0
  const diff = data.spent - lastByNow
  const budget = data.monthly_budget
  const left = data.left ?? null
  const daysLeft = current ? days - now.getDate() + 1 : 0
  const chart = data.spent > 0 || (prev?.spent ?? 0) > 0
  const perDay = left != null && daysLeft > 0 ? Math.floor((left / daysLeft) * 100) / 100 : 0
  return (
    <section className={cn("grid items-end gap-x-12 gap-y-6", chart && "lg:grid-cols-[minmax(0,1fr)_minmax(0,1.15fr)]")}>
      <div className="min-w-0">
        {budget != null && left != null ? (
          <>
            <div className="flex flex-wrap items-baseline gap-x-3.5 gap-y-1">
              <span
                className={cn(
                  "font-serif text-[5.25rem] leading-[0.9] font-medium tracking-tight [font-variant-numeric:lining-nums] max-md:text-[3.5rem]",
                  left < 0 && "text-rubric",
                )}
              >
                {amount(Math.abs(Math.round(left)), cur)}
              </span>
              <span className="font-serif text-[24px] leading-none text-muted-foreground max-md:text-2xl">
                {left >= 0 ? (current ? "left this month" : "was left") : "over"}
              </span>
            </div>
            <p className="mt-4 max-w-xl font-serif text-[20px] leading-[1.42] text-pretty text-ink-2 max-md:text-[18px]">
              <b className="font-medium text-foreground">{amount(data.spent, cur)}</b> spent of{" "}
              <b className="font-medium text-foreground">{amount(budget, cur)}</b>.{" "}
              {current && left > 0 && daysLeft > 0 && (
                <>
                  That leaves <b className="font-medium text-foreground">{amount(perDay, cur)} a day</b> for the {daysLeft}{" "}
                  {daysLeft === 1 ? "day" : "days"} left.{" "}
                </>
              )}
              {prev && prev.spent > 0 && (current || past) && Math.abs(diff) >= 1 && (
                <>
                  {amount(Math.abs(Math.round(diff)), cur)} {diff > 0 ? "more" : "less"} than {format(parseISO(`${prev.month}-01`), "MMMM")}
                  {current ? " had taken by now" : ""}.{" "}
                </>
              )}
              {data.received > 0 && <>{amount(data.received, cur)} came in.</>}
            </p>
          </>
        ) : (
          <>
            <p className="mt-4 font-serif text-[20px] text-ink-2">
              <b className="font-medium text-foreground">{amount(data.spent, cur)}</b> spent this month
              {data.received > 0 ? `, ${amount(data.received, cur)} came in` : ""}.
            </p>
          </>
        )}
      </div>
      {chart && <Pace data={data} prev={prev} />}
    </section>
  )
}

function Figure({ label, value, tone }: { label: string; value: string; tone?: string }) {
  return (
    <div className="min-w-0">
      <dt className="truncate text-xs text-muted-foreground">{label}</dt>
      <dd className={cn("mt-0.5 truncate font-semibold tabular-nums", tone)}>{value}</dd>
    </div>
  )
}

// Spending added up through the month, beside an even pace to the budget and last month's.
function Pace({ data, prev }: { data: Summary; prev?: Summary }) {
  const days = data.daily?.length ?? 0
  if (!days) return null
  const now = new Date()
  const current = data.month === format(now, "yyyy-MM")
  const upTo = current ? now.getDate() : data.month < format(now, "yyyy-MM") ? days : 0
  const sum = (list: number[], until: number) => {
    let t = 0
    return Array.from({ length: days }, (_, i) => (i < until && i < list.length ? (t += list[i]) : i < until ? t : null))
  }
  const lastDaily = prev?.daily ?? []
  const name = (m: string) => format(parseISO(`${m}-01`), "MMMM")
  const budget = data.monthly_budget
  const series = [
    ...(budget
      ? [
          {
            name: "Even pace",
            values: Array.from({ length: days }, (_, i) => (budget * (i + 1)) / days),
            color: "var(--faint)",
            dashed: true,
          },
        ]
      : []),
    ...(prev && prev.spent > 0 ? [{ name: name(prev.month), values: sum(lastDaily, lastDaily.length), color: "var(--chart-muted)" }] : []),
    { name: name(data.month), values: sum(data.daily ?? [], upTo), color: "var(--foreground)", wash: true },
  ]
  return (
    <div className="min-w-0">
      <LineChart
        series={series}
        labels={Array.from({ length: days }, (_, i) => format(parseISO(`${data.month}-${String(i + 1).padStart(2, "0")}`), "d MMM"))}
        format={(n) => amount(Math.round(n), data.currency)}
        xTicks={[0, 7, 14, 21, days - 1]}
        height={190}
      />
      <div className="mt-2 flex flex-wrap justify-end gap-x-4 gap-y-1 text-xs text-muted-foreground">
        {[...series].reverse().map((s) => (
          <span key={s.name} className="flex items-center gap-1.5">
            <span
              className="w-3.5 border-t-2"
              style={{ borderColor: s.color, borderStyle: "dashed" in s && s.dashed ? "dashed" : "solid" }}
            />
            {s.name}
          </span>
        ))}
      </div>
    </div>
  )
}

// How a category compares with its usual month (the three before), only when it's well off; a month still under way
// is only compared once it's past the usual.
function Usual({ spent, usual, currency, partial }: { spent: number; usual: number; currency: string; partial: boolean }) {
  const change = (spent - usual) / usual
  if (Math.abs(change) < 0.15 || (partial && change < 0)) return null
  return (
    <div className={cn("mt-1 text-xs", change > 0 ? "text-status-critical" : "text-muted-foreground")}>
      {change > 0 ? "↑" : "↓"} {Math.round(Math.abs(change) * 100)}% on the usual {amount(Math.round(usual), currency)}
    </div>
  )
}

function Categories({ data, month }: { data: Summary; month: string }) {
  const qc = useQueryClient()
  const update = useUpdateEntity()
  const create = useMutation({
    mutationFn: (properties: Record<string, unknown>) =>
      unwrap(
        api.POST("/api/v1/entities", {
          body: { type: "budget", title: String(properties.category), properties },
        }),
      ),
  })
  const [editing, setEditing] = useState<string | null>(null)
  const [adding, setAdding] = useState(false)
  const [newCat, setNewCat] = useState("")
  const [value, setValue] = useState("")
  const save = (c: Summary["categories"][number]) => {
    const n = Number(value.replace(",", "."))
    const done = () => {
      setEditing(null)
      qc.invalidateQueries({ queryKey: ["money"] })
    }
    if (!(n >= 0)) return toast.error("A number")
    if (c.budget_id) update.mutate({ id: c.budget_id, properties: { amount: n, currency: data.currency } }, { onSuccess: done })
    else create.mutate({ category: c.name, amount: n, currency: data.currency }, { onSuccess: done })
  }
  const rows = data.categories
  const partial = month === format(new Date(), "yyyy-MM")
  return (
    <>
      {rows.length === 0 && <p className="text-sm text-muted-foreground">Nothing spent yet this month.</p>}
      <ul className="flex flex-col gap-4">
        {rows.map((c) => {
          const over = c.budget != null && c.spent > c.budget
          const pct = c.budget ? Math.min(100, (c.spent / c.budget) * 100) : 0
          const { icon, color } = look(c.name)
          return (
            <li key={c.name} className="group flex items-center gap-3">
              <IconChip icon={icon} color={color} />
              <div className="min-w-0 flex-1">
                <div className="flex items-baseline gap-2 text-sm">
                  <span className="truncate font-medium">{c.name}</span>
                  <span className="ml-auto font-medium tabular-nums">{amount(c.spent, data.currency)}</span>
                  {editing === c.name ? (
                    <form
                      className="flex items-center gap-1 self-center"
                      onSubmit={(e) => {
                        e.preventDefault()
                        save(c)
                      }}
                    >
                      <Input autoFocus inputMode="decimal" className="h-7 w-24" value={value} onChange={(e) => setValue(e.target.value)} />
                      <Button size="sm" className="h-7" type="submit">
                        Set
                      </Button>
                    </form>
                  ) : c.budget != null ? (
                    <button
                      className="text-xs text-muted-foreground tabular-nums hover:text-foreground"
                      onClick={() => (setEditing(c.name), setValue(String(c.budget)))}
                      title="Change this budget"
                    >
                      of {amount(c.budget, data.currency)}
                    </button>
                  ) : (
                    <button
                      className="self-center text-muted-foreground opacity-0 group-hover:opacity-100 hover:text-foreground focus-visible:opacity-100 max-md:opacity-100"
                      onClick={() => (setEditing(c.name), setValue(""))}
                      title="Give it a monthly budget"
                      aria-label={`Give ${c.name} a monthly budget`}
                    >
                      <Pencil className="size-3.5" />
                    </button>
                  )}
                </div>
                {c.budget != null && (
                  <div className="mt-2 h-1.5 overflow-hidden rounded-full bg-muted">
                    <div
                      className="h-full rounded-full"
                      style={{ width: `${over ? 100 : pct}%`, backgroundColor: over ? "var(--status-critical)" : color }}
                    />
                  </div>
                )}
                {c.usual != null && <Usual spent={c.spent} usual={c.usual} currency={data.currency} partial={partial} />}
              </div>
            </li>
          )
        })}
      </ul>
      {adding ? (
        <form
          className="mt-4 flex flex-wrap items-center gap-1.5"
          onSubmit={(e) => {
            e.preventDefault()
            const n = Number(value.replace(",", "."))
            if (!newCat.trim() || !(n > 0)) return
            create.mutate(
              { category: newCat.trim(), amount: n, currency: data.currency },
              {
                onSuccess: () => {
                  setAdding(false)
                  setNewCat("")
                  setValue("")
                  qc.invalidateQueries({ queryKey: ["money"] })
                },
              },
            )
          }}
        >
          <Input
            autoFocus
            list="money-categories"
            className="h-8 w-44"
            value={newCat}
            onChange={(e) => setNewCat(e.target.value)}
            placeholder="Category"
            aria-label="Category"
          />
          <datalist id="money-categories">
            {data.known_categories.map((c) => (
              <option key={c} value={c} />
            ))}
          </datalist>
          <Input
            inputMode="decimal"
            className="h-8 w-28"
            value={value}
            onChange={(e) => setValue(e.target.value)}
            placeholder="A month"
            aria-label="Budget a month"
          />
          <Button size="sm" className="h-8" type="submit">
            Set
          </Button>
        </form>
      ) : (
        <Button
          variant="ghost"
          size="sm"
          className="mt-4 h-7 px-1 text-xs text-muted-foreground"
          onClick={() => (setAdding(true), setValue(""))}
        >
          <Plus className="size-3.5" /> Budget for a category
        </Button>
      )}
    </>
  )
}

// The month's bills, the ones still to pay first, and payments that look like bills not kept as one yet.
function Bills({ data, month }: { data: Summary; month: string }) {
  const qc = useQueryClient()
  const refresh = () => {
    qc.invalidateQueries({ queryKey: ["money"] })
    qc.invalidateQueries({ queryKey: keys.calendarAll })
  }
  const keep = useMutation({
    mutationFn: (b: Summary["suggested_bills"][number]) =>
      unwrap(
        api.POST("/api/v1/entities", {
          body: {
            type: "event",
            title: b.title,
            properties: {
              all_day: true,
              start_date: b.last,
              end_date: b.last,
              repeat: "monthly",
              cost: b.amount,
              currency: b.currency,
              subscription: true,
            },
          },
        }),
      ),
    onSuccess: (_, b) => {
      toast.success(`${b.title} is kept as a monthly bill`)
      refresh()
    },
    onError: (e) => toast.error(e.message),
  })
  const thisMonth = month === format(new Date(), "yyyy-MM")
  const total = data.bills.reduce((n, b) => n + (b.currency && b.currency !== data.currency ? 0 : b.cost), 0)
  const order = { missed: 0, due: 1, coming: 2, paid: 3 } as Record<string, number>
  const bills = [...data.bills].sort((a, b) => (order[a.status] ?? 2) - (order[b.status] ?? 2) || a.due.localeCompare(b.due))
  const today = new Date()
  return (
    <Card title="Bills" action={data.bills.length > 0 && <span className="tabular-nums">{amount(total, data.currency)} this month</span>}>
      {bills.length > 0 && (
        <ul className="-my-1.5">
          {bills.map((b) => {
            const due = parseISO(b.due)
            const inDays = differenceInCalendarDays(due, today)
            const note =
              b.status === "paid"
                ? `Paid${b.paid_on ? ` ${format(parseISO(b.paid_on), "d MMM")}` : ""}`
                : b.status === "missed"
                  ? "Missed"
                  : inDays === 0
                    ? "Due today"
                    : inDays === 1
                      ? "Due tomorrow"
                      : inDays > 1
                        ? `In ${inDays} days`
                        : "Due"
            return (
              <li key={b.id + b.due} className={cn("flex items-center gap-3 py-1.5", b.status === "paid" && "opacity-55")}>
                <div className="flex w-10 shrink-0 flex-col items-center rounded-md bg-muted py-1 leading-tight">
                  <span className="text-[10px] text-muted-foreground uppercase">{format(due, "MMM")}</span>
                  <span className="text-sm font-semibold tabular-nums">{format(due, "d")}</span>
                </div>
                <div className="min-w-0 flex-1">
                  <div className="truncate text-sm">{b.title}</div>
                  <div
                    className={cn(
                      "flex items-center gap-1 text-xs text-muted-foreground",
                      b.status === "missed" && "text-status-critical",
                      b.status === "due" && "text-foreground",
                    )}
                  >
                    {b.status === "paid" && <Check className="size-3 text-status-good" />}
                    {note}
                  </div>
                </div>
                <span className="shrink-0 text-sm tabular-nums">{amount(b.cost, b.currency || data.currency)}</span>
              </li>
            )
          })}
        </ul>
      )}
      {thisMonth && data.suggested_bills.length > 0 && (
        <div className={cn(data.bills.length > 0 && "mt-3 border-t pt-3")}>
          <div className="mb-1 text-xs font-medium text-muted-foreground">Look like bills</div>
          <ul>
            {data.suggested_bills.map((b) => (
              <li key={b.key} className="flex flex-wrap items-center gap-x-2 gap-y-1 py-1.5 text-sm">
                <span className="min-w-0 flex-1">
                  <span className="block truncate">{b.title}</span>
                  <span className="block text-xs text-muted-foreground">
                    {amount(b.amount, b.currency)} around the {ordinal(b.day)}, {b.months} months running
                  </span>
                </span>
                <Button size="sm" variant="outline" className="h-7" disabled={keep.isPending} onClick={() => keep.mutate(b)}>
                  Keep
                </Button>
              </li>
            ))}
          </ul>
        </div>
      )}
    </Card>
  )
}

function TxRow({ t, day }: { t: Tx; day?: boolean }) {
  const { icon, color } = look(t.category, t.kind)
  return (
    <li className="flex items-center gap-3 py-1.5">
      <IconChip icon={icon} color={color} />
      <div className="min-w-0 flex-1">
        <div className="flex items-center gap-1.5 truncate text-sm">
          {t.title}
          {t.receipt && <Paperclip className="size-3 shrink-0 text-muted-foreground" aria-label="Has a receipt" />}
        </div>
        <div className="truncate text-xs text-muted-foreground">
          {[t.kind === "transfer" ? "Transfer" : t.category, t.account, day && format(parseISO(t.date), "d MMM")]
            .filter(Boolean)
            .join(" · ")}
        </div>
      </div>
      <div className="text-right text-sm tabular-nums">
        <div className={cn(t.kind === "income" && "text-status-good")}>
          {t.kind === "income" ? "+" : t.kind === "spending" ? "−" : ""}
          {amount(t.amount, t.currency)}
        </div>
      </div>
    </li>
  )
}

// The month's transactions by day, narrowed to a category with a tap.
// The month's transactions by day, filtered by category, beside where the money went, each day, and the year.
function AllTransactions({ data }: { data: Summary }) {
  const [only, setOnly] = useState<string | null>(null)
  if (!data.transactions.length)
    return (
      <div className="flex flex-col gap-6">
        <TeachMoney />
        <Year data={data} />
      </div>
    )
  const key = (t: Tx) => (t.kind === "transfer" ? "Transfers" : t.category || "Other")
  const counts = new Map<string, number>()
  for (const t of data.transactions) counts.set(key(t), (counts.get(key(t)) ?? 0) + 1)
  const shown = only ? data.transactions.filter((t) => key(t) === only) : data.transactions
  const days = new Map<string, Tx[]>()
  for (const t of shown) days.set(t.date, [...(days.get(t.date) ?? []), t])
  const chip = (on: boolean) =>
    cn("rounded-full border px-3 py-1 text-xs", on ? "border-foreground bg-foreground text-background" : "hover:bg-accent")
  return (
    <div className="grid grid-cols-1 items-start gap-6 lg:grid-cols-[minmax(0,1.3fr)_minmax(0,1fr)]">
      <div>
        <div className="mb-6 flex flex-wrap gap-1.5">
          <button className={chip(only === null)} onClick={() => setOnly(null)}>
            All <span className="opacity-60">{data.transactions.length}</span>
          </button>
          {[...counts.entries()].map(([name, n]) => (
            <button key={name} className={chip(only === name)} onClick={() => setOnly(only === name ? null : name)}>
              {name} <span className="opacity-60">{n}</span>
            </button>
          ))}
        </div>
        <div className="flex flex-col gap-6">
          {[...days.entries()].map(([d, list]) => {
            const out = list.filter((t) => t.kind === "spending" && t.currency === data.currency).reduce((n, t) => n + t.amount, 0)
            return (
              <section key={d}>
                <div className="mb-1 flex items-baseline justify-between border-b pb-1.5 text-xs text-muted-foreground">
                  <span className="font-medium">{format(parseISO(d), "EEEE d MMMM")}</span>
                  {out > 0 && <span className="tabular-nums">−{amount(out, data.currency)}</span>}
                </div>
                <ul>
                  {list.map((t) => (
                    <TxRow key={t.id} t={t} />
                  ))}
                </ul>
              </section>
            )
          })}
        </div>
      </div>
      <div className="flex flex-col gap-6">
        <WhereItWent data={data} only={only} onPick={(name) => setOnly(only === name ? null : name)} />
        <EachDay data={data} />
        <Year data={data} />
      </div>
    </div>
  )
}

function WhereItWent({ data, only, onPick }: { data: Summary; only: string | null; onPick: (name: string) => void }) {
  const cats = data.categories.filter((c) => c.spent > 0)
  const total = cats.reduce((n, c) => n + c.spent, 0)
  return (
    <Card title="Where it went">
      {total > 0 ? (
        <>
          <div className="flex h-3 gap-0.5 overflow-hidden rounded-full">
            {cats.map((c) => (
              <div key={c.name} title={c.name} style={{ flexGrow: c.spent, backgroundColor: look(c.name).color }} />
            ))}
          </div>
          <ul className="mt-4 flex flex-col gap-1">
            {cats.map((c) => {
              const { icon, color } = look(c.name)
              return (
                <li key={c.name}>
                  <button
                    onClick={() => onPick(c.name)}
                    className={cn(
                      "-mx-2 flex w-[calc(100%+1rem)] items-center gap-3 rounded-md px-2 py-1 text-left text-sm hover:bg-accent",
                      only === c.name && "bg-accent",
                    )}
                  >
                    <IconChip icon={icon} color={color} className="size-7 rounded-md [&_svg]:size-3.5" />
                    <span className="min-w-0 flex-1 truncate">{c.name}</span>
                    <span className="w-12 text-right text-xs text-muted-foreground tabular-nums">
                      {Math.round((c.spent / total) * 100)}%
                    </span>
                    <span className="w-24 text-right tabular-nums">{amount(c.spent, data.currency)}</span>
                  </button>
                </li>
              )
            })}
          </ul>
        </>
      ) : (
        <p className="text-sm text-muted-foreground">Nothing spent this month.</p>
      )}
    </Card>
  )
}

function EachDay({ data }: { data: Summary }) {
  const days = data.daily ?? []
  if (!(data.spent > 0)) return null
  return (
    <Card title="Each day">
      <ColumnChart
        values={days}
        labels={days.map((_, i) => format(parseISO(`${data.month}-${String(i + 1).padStart(2, "0")}`), "EEE d MMM"))}
        tick={(i) => format(parseISO(`${data.month}-${String(i + 1).padStart(2, "0")}`), "d MMM")}
        format={(n) => amount(n, data.currency)}
        xTicks={[0, 7, 14, 21, days.length - 1]}
        height={200}
      />
    </Card>
  )
}

// The twelve months up to this one: spending each month against the monthly budget, and the averages of the finished
// months with anything logged.
function Year({ data }: { data: Summary }) {
  const months = data.months
  const current = format(new Date(), "yyyy-MM")
  const logged = months.filter((m) => m.month !== current && (m.spent > 0 || m.received > 0))
  if (logged.length < 2) return null
  const avg = (f: (m: (typeof months)[number]) => number) => logged.reduce((n, m) => n + f(m), 0) / logged.length
  const spent = avg((m) => m.spent)
  const received = avg((m) => m.received)
  return (
    <Card title="Over the year" action="A month on average">
      <dl className="mb-5 grid max-w-xl grid-cols-3 gap-4">
        <Figure label="Spent" value={amount(Math.round(spent), data.currency)} />
        <Figure label="Came in" value={amount(Math.round(received), data.currency)} />
        <Figure
          label="Kept"
          value={amount(Math.round(received - spent), data.currency)}
          tone={received - spent < 0 ? "text-status-critical" : undefined}
        />
      </dl>
      <ColumnChart
        values={months.map((m) => m.spent)}
        labels={months.map((m) => format(parseISO(`${m.month}-01`), "MMMM yyyy"))}
        tick={(i) => format(parseISO(`${months[i].month}-01`), "MMM")}
        xTicks={months.map((_, i) => i).filter((i) => i % 2 === months.length % 2)}
        format={(n) => amount(Math.round(n), data.currency)}
        reference={
          data.monthly_budget ? { value: data.monthly_budget, label: `Budget ${amount(data.monthly_budget, data.currency)}` } : undefined
        }
        height={200}
      />
    </Card>
  )
}

function ordinal(n: number) {
  const s = n % 100 >= 11 && n % 100 <= 13 ? "th" : ({ 1: "st", 2: "nd", 3: "rd" } as Record<number, string>)[n % 10] || "th"
  return `${n}${s}`
}

// What to do when the month is empty: an example of what to say, and a way to log by hand.
function TeachMoney() {
  return (
    <Teach icon={Wallet} title="Nothing logged this month">
      Log what you spend and receive.
    </Teach>
  )
}

// The currencies with a daily rate in the ECB's reference rates, which totals are converted with.
const CURRENCIES = [
  "EUR",
  "USD",
  "GBP",
  "CHF",
  "JPY",
  "CAD",
  "AUD",
  "NZD",
  "SEK",
  "NOK",
  "DKK",
  "PLN",
  "CZK",
  "HUF",
  "RON",
  "BGN",
  "ISK",
  "TRY",
  "ILS",
  "INR",
  "CNY",
  "HKD",
  "SGD",
  "KRW",
  "MXN",
  "BRL",
  "ZAR",
  "THB",
  "IDR",
  "MYR",
  "PHP",
]

/** What the totals are shown in: the main currency, picked from the ones with a rate, those used this month first. */
function CurrencyPick({ current, used }: { current: string; used: string[] }) {
  const qc = useQueryClient()
  const set = useMutation({
    mutationFn: (currency: string) => unwrap(api.PATCH("/api/v1/settings", { body: { key: "currency", value: currency } })),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["money"] }),
    onError: (err) => toast.error(err.message),
  })
  const names = new Intl.DisplayNames(undefined, { type: "currency" })
  const mine = [...new Set(used.map((c) => c.toUpperCase()))].filter((c) => c !== current && CURRENCIES.includes(c))
  const rest = CURRENCIES.filter((c) => c !== current && !mine.includes(c))
  const item = (c: string) => (
    <DropdownMenuItem key={c} onSelect={() => set.mutate(c)} className="gap-3">
      <span className="w-9 font-medium tabular-nums">{c}</span>
      <span className="truncate text-muted-foreground">{names.of(c)}</span>
      {c === current && <Check className="ml-auto size-4" />}
    </DropdownMenuItem>
  )
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          size="sm"
          variant="outline"
          className="ml-auto h-8 gap-1 px-2.5"
          title="The currency totals are shown in"
          disabled={set.isPending}
        >
          {current}
          <ChevronDown className="size-3.5 text-muted-foreground" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="max-h-80 w-64 overflow-y-auto">
        <DropdownMenuLabel className="text-xs font-normal text-muted-foreground">Show totals in</DropdownMenuLabel>
        {item(current)}
        {mine.length > 0 && <DropdownMenuSeparator />}
        {mine.map(item)}
        <DropdownMenuSeparator />
        {rest.map(item)}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

function LogDialog({ data, onClose }: { data: Summary; onClose: () => void }) {
  const qc = useQueryClient()
  const [kind, setKind] = useState<Kind>("spending")
  const [sum, setSum] = useState("")
  const [title, setTitle] = useState("")
  const [category, setCategory] = useState("")
  const [account, setAccount] = useState("")
  const [toAccount, setToAccount] = useState("")
  const [date, setDate] = useState(format(new Date(), "yyyy-MM-dd"))
  const accounts = data.accounts.filter((a) => !a.closed)
  const log = useMutation({
    mutationFn: async () => {
      if (kind === "transfer" && (!account || !toAccount)) throw new Error("A transfer needs both accounts")
      const cat = kind === "transfer" ? "" : category || (kind === "spending" ? "Other" : "")
      return unwrap(
        api.POST("/api/v1/entities", {
          body: {
            type: "transaction",
            title: (title.trim() || cat).slice(0, 200),
            properties: {
              amount: Number(sum.replace(",", ".")),
              currency: accounts.find((a) => a.id === account)?.currency || data.currency,
              kind,
              date: date || format(new Date(), "yyyy-MM-dd"),
              ...(cat ? { category: cat } : {}),
              ...(account ? { account } : {}),
              ...(kind === "transfer" ? { to_account: toAccount } : {}),
            },
          },
        }),
      )
    },
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["money"] })
      onClose()
    },
    onError: (err) => toast.error(err.message),
  })
  const known = data.known_categories.filter((c) => (kind === "income" ? /income|salary/i.test(c) : !/^(salary|other income)$/i.test(c)))
  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Log money</DialogTitle>
        </DialogHeader>
        <form
          className="space-y-3"
          onSubmit={(e) => {
            e.preventDefault()
            if (Number(sum.replace(",", ".")) > 0) log.mutate()
          }}
        >
          <SegmentedControl
            className="w-full"
            value={kind}
            onChange={(v) => setKind(v as Kind)}
            options={[
              { value: "spending", label: "Spent" },
              { value: "income", label: "Received" },
              { value: "transfer", label: "Moved" },
            ]}
          />
          <div className="flex gap-2">
            <Input
              autoFocus
              inputMode="decimal"
              value={sum}
              onChange={(e) => setSum(e.target.value)}
              placeholder="0.00"
              aria-label="Amount"
              className="w-32"
            />
            <Input
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              placeholder={kind === "income" ? "From, like Salary" : kind === "transfer" ? "What for" : "Where, like Carrefour"}
              aria-label="What"
            />
          </div>
          {kind !== "transfer" && (
            <div className="flex flex-wrap gap-1.5">
              {known.map((c) => {
                const { icon: Icon, color } = look(c)
                const on = category === c
                return (
                  <button
                    key={c}
                    type="button"
                    aria-pressed={on}
                    onClick={() => setCategory(on ? "" : c)}
                    className={cn(
                      "flex items-center gap-1.5 rounded-full border py-1 pr-2.5 pl-2 text-xs max-md:py-1.5",
                      on ? "border-primary bg-primary text-primary-foreground" : "hover:bg-accent",
                    )}
                  >
                    <Icon className="size-3.5" style={on ? undefined : { color }} />
                    {c}
                  </button>
                )
              })}
            </div>
          )}
          {accounts.length > 0 && (
            <div className="grid grid-cols-2 gap-2">
              <Select
                className="w-full"
                value={account}
                onChange={setAccount}
                aria-label="Account"
                placeholder={kind === "transfer" ? "From…" : "Account (optional)"}
                clearLabel={kind === "transfer" ? undefined : "No account"}
                options={accounts.map((a) => ({ value: a.id, label: a.name }))}
              />
              {kind === "transfer" && (
                <Select
                  className="w-full"
                  value={toAccount}
                  onChange={setToAccount}
                  aria-label="To account"
                  placeholder="To…"
                  options={accounts.map((a) => ({ value: a.id, label: a.name }))}
                />
              )}
            </div>
          )}
          <div className="flex items-center gap-3">
            <Input type="date" value={date} onChange={(e) => setDate(e.target.value)} aria-label="Day" className="w-40" />
          </div>
          <div className="flex justify-end gap-2">
            <Button type="button" variant="ghost" onClick={onClose}>
              Cancel
            </Button>
            <Button type="submit" disabled={!(Number(sum.replace(",", ".")) > 0) || log.isPending}>
              Log it
            </Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  )
}
