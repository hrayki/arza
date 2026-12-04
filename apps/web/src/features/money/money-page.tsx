import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { useNavigate, useSearch } from "@tanstack/react-router"
import { addDays, addMonths, differenceInCalendarDays, endOfMonth, format, getDaysInMonth, parseISO } from "date-fns"
import { Banknote, Check, ChevronDown, CreditCard, Landmark, Paperclip, Pencil, PiggyBank, Plus, Wallet } from "lucide-react"
import { useEffect, useState } from "react"
import { toast } from "sonner"
import { api, unwrap, type EntitySummary } from "@/api/client"
import type { components } from "@/api/schema"
import { useCalendar, useDeleteEntity, useUpdateEntity } from "@/api/hooks"
import { Card, CardLink, FilterChips, IconChip, Page, PageHeader, PageTools, Stepper } from "@/components/page"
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
import { Switch } from "@/components/ui/switch"
import { restoreDeleted } from "@/features/tasks/api"
import { LineChart } from "@/components/charts"
import { cn } from "@/lib/utils"
import { look } from "./categories"

export type MoneySearch = { month?: string; view?: "transactions"; tx?: string; account?: string }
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
  accountId?: string
  toAccountId?: string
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
  categories: { name: string; spent: number; budget?: number; budget_id?: string }[]
  transactions: Tx[]
  accounts: Account[]
  known_categories: string[]
  bills: Bill[]
}
type Kind = "spending" | "income" | "transfer"
type Account = {
  id: string
  name: string
  kind: string
  currency: string
  balance: number
  closed?: boolean
  opening_balance?: number
  opening_date?: string
}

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
const dayOf = (d: Date) => format(d, "yyyy-MM-dd")

async function ledger() {
  const out = new Map<string, EntitySummary>()
  for (let offset = 0; ; offset += 500) {
    const page =
      (await unwrap(
        api.GET("/api/v1/entities", { params: { query: { type: "transaction,budget,money_account", limit: 500, offset } } }),
      )) ?? []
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

function build(month: string, r: Raw, items: EntitySummary[], occurrences: Occurrence[]): Summary {
  const main = r.currency
  const accounts: Account[] = (r.accounts ?? []).map((a) => {
    const e = items.find((i) => i.id === a.id)
    return {
      id: a.id,
      name: a.title,
      kind: a.kind,
      currency: a.currency,
      balance: a.balance,
      closed: a.closed,
      opening_balance: typeof e?.properties.opening_balance === "number" ? e.properties.opening_balance : undefined,
      opening_date: str(e?.properties.opening_date) || undefined,
    }
  })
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
      accountId: str(e.properties.account) || undefined,
      toAccountId: str(e.properties.to_account) || undefined,
      receipt: str(e.properties.receipt) || undefined,
    }))
  const transactions = all.filter((t) => t.date.startsWith(month)).sort((a, b) => b.date.localeCompare(a.date))
  const daily = Array.from({ length: getDaysInMonth(parseISO(`${month}-01`)) }, () => 0)
  for (const t of transactions) {
    const d = Number(t.date.slice(8, 10))
    if (t.kind === "spending" && t.currency === main && d >= 1 && d <= daily.length) daily[d - 1] = round2(daily[d - 1] + t.amount)
  }
  const categories = [...spentBy(r).values()]
    .map((c) => {
      const b = budgets.find((e) => str(e.properties.category).toLowerCase() === c.name.toLowerCase())
      return { name: c.name, spent: round2(c.spent), ...(b ? { budget: round2(c.budget), budget_id: b.id } : {}) }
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
    bills: billsDue(occurrences, all, main),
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
  const summary = useQuery({
    queryKey: moneyKey(month),
    queryFn: () => unwrap(api.GET("/api/v1/money/summary", { params: { query: { month } } })),
  })
  const items = useQuery({ queryKey: ledgerKey, queryFn: ledger })
  const calendar = useCalendar(`${month}-01`, dayOf(endOfMonth(parseISO(`${month}-01`))))
  const data =
    summary.data && items.data && calendar.data && !calendar.isPlaceholderData
      ? build(month, summary.data, items.data, calendar.data)
      : undefined
  const [logging, setLogging] = useState<Tx | "new" | null>(null)
  const [account, setAccount] = useState<Account | "new" | null>(null)
  const loaded = !!data
  useEffect(() => {
    if (!data || (!search.tx && !search.account)) return
    const tx = search.tx && data.transactions.find((t) => t.id === search.tx)
    const acc = search.account && data.accounts.find((a) => a.id === search.account)
    if (tx) setLogging(tx)
    if (acc) setAccount(acc)
    void navigate({ search: (s) => ({ ...s, tx: undefined, account: undefined }), replace: true })
  }, [loaded, search.tx, search.account])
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
            <Button size="sm" className="h-8 max-sm:w-8 max-sm:px-0" onClick={() => setLogging("new")} aria-label="Log money">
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
      {data && view === "overview" && <Overview data={data} onAll={() => show("transactions")} onLog={setLogging} onAccount={setAccount} />}
      {data && view === "transactions" && <AllTransactions data={data} onLog={setLogging} />}
      {logging && data && (
        <LogDialog
          data={data}
          editing={logging === "new" ? undefined : logging}
          onAccount={() => setAccount("new")}
          onClose={() => setLogging(null)}
        />
      )}
      {account && data && <AccountDialog data={data} editing={account === "new" ? undefined : account} onClose={() => setAccount(null)} />}
    </Page>
  )
}

function Overview({
  data,
  onAll,
  onLog,
  onAccount,
}: {
  data: Summary
  onAll: () => void
  onLog: (t: Tx | "new") => void
  onAccount: (a: Account | "new") => void
}) {
  const hasBills = data.bills.length > 0
  const hasTx = data.transactions.length > 0
  return (
    <div className="flex flex-col gap-6">
      {hasTx || data.monthly_budget != null ? <Hero data={data} /> : <TeachMoney onLog={() => onLog("new")} />}
      <div className="grid grid-cols-1 items-start gap-6 lg:grid-cols-2">
        <div className="flex flex-col gap-6">
          <Card title="Spending by category">
            <Categories data={data} />
          </Card>
          <Accounts data={data} onAccount={onAccount} />
        </div>
        {(hasBills || hasTx) && (
          <div className="flex flex-col gap-6">
            {hasTx && (
              <Card title="Recent" action={<CardLink onClick={onAll}>All {data.transactions.length}</CardLink>}>
                <ul className="-my-1.5">
                  {data.transactions.slice(0, 6).map((t) => (
                    <TxRow key={t.id} t={t} day onOpen={() => onLog(t)} />
                  ))}
                </ul>
              </Card>
            )}
            {hasBills && <Bills data={data} />}
          </div>
        )}
      </div>
    </div>
  )
}

function Hero({ data }: { data: Summary }) {
  const cur = data.currency
  const now = new Date()
  const days = data.daily.length
  const current = data.month === format(now, "yyyy-MM")
  const budget = data.monthly_budget
  const left = data.left ?? null
  const daysLeft = current ? days - now.getDate() + 1 : 0
  const shownDays = current ? now.getDate() : data.month < format(now, "yyyy-MM") ? days : 0
  const chart = data.spent > 0 && shownDays >= 2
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
            <p className="mt-4 max-w-xl font-serif text-[20px] leading-[1.42] text-pretty text-ink-2 lining-nums max-md:text-[18px]">
              <b className="font-medium text-foreground">{amount(data.spent, cur)}</b> spent of{" "}
              <b className="font-medium text-foreground">{amount(budget, cur)}</b>.{" "}
              {current && left > 0 && daysLeft > 0 && (
                <>
                  That leaves <b className="font-medium text-foreground">{amount(perDay, cur)} a day</b> for the {daysLeft}{" "}
                  {daysLeft === 1 ? "day" : "days"} left.{" "}
                </>
              )}
              {data.received > 0 && <>{amount(data.received, cur)} came in.</>}
            </p>
          </>
        ) : (
          <p className="mt-4 font-serif text-[20px] text-ink-2 lining-nums">
            <b className="font-medium text-foreground">{amount(data.spent, cur)}</b> spent this month
            {data.received > 0 ? `, ${amount(data.received, cur)} came in` : ""}.
          </p>
        )}
      </div>
      {chart && <Pace data={data} />}
    </section>
  )
}

function Pace({ data }: { data: Summary }) {
  const days = data.daily.length
  if (!days) return null
  const now = new Date()
  const current = data.month === format(now, "yyyy-MM")
  const upTo = current ? now.getDate() : data.month < format(now, "yyyy-MM") ? days : 0
  let total = 0
  const spent = data.daily.map((v, i) => (i < upTo ? (total += v) : null))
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
    { name: format(parseISO(`${data.month}-01`), "MMMM"), values: spent, color: "var(--foreground)", wash: true },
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

function Categories({ data }: { data: Summary }) {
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

function Bills({ data }: { data: Summary }) {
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
    </Card>
  )
}

function TxRow({ t, day, onOpen }: { t: Tx; day?: boolean; onOpen: () => void }) {
  const { icon, color } = look(t.category, t.kind)
  return (
    <li>
      <button
        onClick={onOpen}
        title="Change or delete"
        className="-mx-2 flex w-[calc(100%+1rem)] items-center gap-3 rounded-md px-2 py-1.5 text-left hover:bg-accent/60"
      >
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
      </button>
    </li>
  )
}

function AllTransactions({ data, onLog }: { data: Summary; onLog: (t: Tx | "new") => void }) {
  const [only, setOnly] = useState("")
  if (!data.transactions.length) return <TeachMoney onLog={() => onLog("new")} />
  const key = (t: Tx) => (t.kind === "transfer" ? "Transfers" : t.category || "Other")
  const counts = new Map<string, number>()
  for (const t of data.transactions) counts.set(key(t), (counts.get(key(t)) ?? 0) + 1)
  const shown = only && counts.has(only) ? data.transactions.filter((t) => key(t) === only) : data.transactions
  const days = new Map<string, Tx[]>()
  for (const t of shown) days.set(t.date, [...(days.get(t.date) ?? []), t])
  return (
    <div>
      <div className="mb-6">
        <FilterChips
          value={only && counts.has(only) ? only : ""}
          onChange={setOnly}
          options={[
            { id: "", label: "All", count: data.transactions.length },
            ...[...counts.entries()].map(([name, n]) => ({ id: name, label: name, count: n })),
          ]}
        />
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
                  <TxRow key={t.id} t={t} onOpen={() => onLog(t)} />
                ))}
              </ul>
            </section>
          )
        })}
      </div>
    </div>
  )
}

function TeachMoney({ onLog }: { onLog: () => void }) {
  return (
    <Teach
      icon={Wallet}
      title="Nothing logged this month"
      actions={
        <Button size="sm" variant="outline" onClick={onLog}>
          <Plus className="size-3.5" /> Log money
        </Button>
      }
    >
      Log what you spend and what comes in, like 12.50 on groceries, and the month adds up here.
    </Teach>
  )
}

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

function LogDialog({ data, editing, onAccount, onClose }: { data: Summary; editing?: Tx; onAccount: () => void; onClose: () => void }) {
  const qc = useQueryClient()
  const remove = useDeleteEntity()
  const [kind, setKind] = useState<Kind>((editing?.kind as Kind) ?? "spending")
  const [sum, setSum] = useState(editing ? String(editing.amount) : "")
  const [title, setTitle] = useState(editing?.title ?? "")
  const [category, setCategory] = useState(editing?.category ?? "")
  const [account, setAccount] = useState(editing?.accountId ?? "")
  const [toAccount, setToAccount] = useState(editing?.toAccountId ?? "")
  const [date, setDate] = useState(editing?.date ?? format(new Date(), "yyyy-MM-dd"))
  const accounts = data.accounts.filter((a) => !a.closed || a.id === account || a.id === toAccount)
  const log = useMutation({
    mutationFn: async () => {
      if (kind === "transfer" && (!account || !toAccount)) throw new Error("A transfer needs both accounts")
      const cat = kind === "transfer" ? "" : category || (kind === "spending" ? "Other" : "")
      const name = (title.trim() || cat || "Transfer").slice(0, 200)
      const currency = accounts.find((a) => a.id === account)?.currency || editing?.currency || data.currency
      const properties = {
        amount: Number(sum.replace(",", ".")),
        currency,
        kind,
        date: date || format(new Date(), "yyyy-MM-dd"),
        category: cat || null,
        account: account || null,
        to_account: kind === "transfer" ? toAccount : null,
      }
      if (editing)
        return unwrap(api.PATCH("/api/v1/entities/{id}", { params: { path: { id: editing.id } }, body: { title: name, properties } }))
      return unwrap(
        api.POST("/api/v1/entities", {
          body: {
            type: "transaction",
            title: name,
            properties: Object.fromEntries(Object.entries(properties).filter(([, v]) => v !== null)),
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
  const del = async () => {
    if (!editing) return
    await remove.mutateAsync({ id: editing.id, type: "transaction" })
    qc.invalidateQueries({ queryKey: ["money"] })
    onClose()
    toast(`Deleted “${editing.title}”`, {
      action: {
        label: "Undo",
        onClick: async () => {
          await restoreDeleted(editing.id)
          qc.invalidateQueries({ queryKey: ["money"] })
        },
      },
    })
  }
  const known = data.known_categories.filter((c) => (kind === "income" ? /income|salary/i.test(c) : !/^(salary|other income)$/i.test(c)))
  if (category && !known.includes(category)) known.push(category)
  const options = accounts.map((a) => ({ value: a.id, label: a.name }))
  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>{editing ? "Change transaction" : "Log money"}</DialogTitle>
        </DialogHeader>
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
        <form
          className="space-y-3"
          onSubmit={(e) => {
            e.preventDefault()
            if (Number(sum.replace(",", ".")) > 0) log.mutate()
          }}
        >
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
          {accounts.length > 0 ? (
            <div className="grid grid-cols-2 gap-2">
              <Select
                className="w-full"
                value={account}
                onChange={setAccount}
                aria-label="Account"
                placeholder={kind === "transfer" ? "From…" : "Account (optional)"}
                clearLabel={kind === "transfer" ? undefined : "No account"}
                options={options}
              />
              {kind === "transfer" && (
                <Select
                  className="w-full"
                  value={toAccount}
                  onChange={setToAccount}
                  aria-label="To account"
                  placeholder="To…"
                  options={options}
                />
              )}
            </div>
          ) : (
            kind === "transfer" && (
              <p className="text-sm text-muted-foreground">
                Moving money needs two accounts.{" "}
                <button type="button" className="text-foreground underline underline-offset-2" onClick={onAccount}>
                  Add an account
                </button>
              </p>
            )
          )}
          <Input type="date" value={date} onChange={(e) => setDate(e.target.value)} aria-label="Day" className="w-40" />
          <div className="flex items-center justify-end gap-2">
            {editing && (
              <Button
                type="button"
                variant="ghost"
                className="mr-auto text-destructive hover:text-destructive"
                onClick={del}
                disabled={remove.isPending}
              >
                Delete
              </Button>
            )}
            <Button type="button" variant="ghost" onClick={onClose}>
              Cancel
            </Button>
            <Button type="submit" disabled={!(Number(sum.replace(",", ".")) > 0) || log.isPending}>
              {editing ? "Save" : "Log it"}
            </Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  )
}

const accountKinds = [
  { value: "current", label: "Current" },
  { value: "savings", label: "Savings" },
  { value: "cash", label: "Cash" },
  { value: "card", label: "Card" },
  { value: "other", label: "Other" },
]

const accountIcon = (kind: string) =>
  ({ savings: PiggyBank, cash: Banknote, card: CreditCard })[kind as "savings" | "cash" | "card"] ?? Landmark

function Accounts({ data, onAccount }: { data: Summary; onAccount: (a: Account | "new") => void }) {
  const add = (
    <Button variant="ghost" size="sm" className="h-7 px-1 text-xs text-muted-foreground" onClick={() => onAccount("new")}>
      <Plus className="size-3.5" /> Add an account
    </Button>
  )
  if (!data.accounts.length)
    return (
      <Card title="Accounts">
        <p className="text-sm text-muted-foreground">Add the accounts you pay from to see what’s in each.</p>
        <div className="mt-4">{add}</div>
      </Card>
    )
  return (
    <Card title="Accounts">
      <ul className="-my-1.5">
        {data.accounts.map((a) => (
          <li key={a.id}>
            <button
              onClick={() => onAccount(a)}
              title="Change this account"
              className={cn(
                "-mx-2 flex w-[calc(100%+1rem)] items-center gap-3 rounded-md px-2 py-1.5 text-left hover:bg-accent/60",
                a.closed && "opacity-55",
              )}
            >
              <IconChip icon={accountIcon(a.kind)} color="var(--earth)" />
              <div className="min-w-0 flex-1">
                <div className="truncate text-sm">{a.name}</div>
                <div className="truncate text-xs text-muted-foreground">
                  {[accountKinds.find((k) => k.value === a.kind)?.label, a.closed && "Closed"].filter(Boolean).join(" · ")}
                </div>
              </div>
              <span className="shrink-0 text-sm tabular-nums">{amount(a.balance, a.currency)}</span>
            </button>
          </li>
        ))}
      </ul>
      <div className="mt-3">{add}</div>
    </Card>
  )
}

function AccountDialog({ data, editing, onClose }: { data: Summary; editing?: Account; onClose: () => void }) {
  const qc = useQueryClient()
  const remove = useDeleteEntity()
  const [name, setName] = useState(editing?.name ?? "")
  const [kind, setKind] = useState(editing?.kind || "current")
  const [currency, setCurrency] = useState(editing?.currency || data.currency)
  const [opening, setOpening] = useState(editing?.opening_balance != null ? String(editing.opening_balance) : "")
  const [since, setSince] = useState(editing?.opening_date ?? "")
  const [closed, setClosed] = useState(!!editing?.closed)
  const currencies = [...new Set([currency, data.currency, ...CURRENCIES])]
  const save = useMutation({
    mutationFn: async () => {
      const n = opening.trim() ? Number(opening.replace(",", ".")) : null
      if (n !== null && !Number.isFinite(n)) throw new Error("The opening balance is a number, like 1200.50")
      const properties = {
        kind,
        currency,
        opening_balance: n,
        opening_date: since || null,
        closed: editing ? closed : null,
      }
      if (editing)
        return unwrap(
          api.PATCH("/api/v1/entities/{id}", { params: { path: { id: editing.id } }, body: { title: name.trim(), properties } }),
        )
      return unwrap(
        api.POST("/api/v1/entities", {
          body: {
            type: "money_account",
            title: name.trim(),
            properties: Object.fromEntries(Object.entries(properties).filter(([, v]) => v !== null)),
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
  const del = async () => {
    if (!editing) return
    await remove.mutateAsync({ id: editing.id, type: "money_account" })
    qc.invalidateQueries({ queryKey: ["money"] })
    onClose()
    toast(`Deleted “${editing.name}”`, {
      action: {
        label: "Undo",
        onClick: async () => {
          await restoreDeleted(editing.id)
          qc.invalidateQueries({ queryKey: ["money"] })
        },
      },
    })
  }
  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>{editing ? "Change account" : "Add an account"}</DialogTitle>
        </DialogHeader>
        <form
          className="space-y-3"
          onSubmit={(e) => {
            e.preventDefault()
            if (name.trim()) save.mutate()
          }}
        >
          <Input autoFocus value={name} onChange={(e) => setName(e.target.value)} placeholder="Name, like Main account" aria-label="Name" />
          <div className="grid grid-cols-2 gap-2">
            <Select className="w-full" value={kind} onChange={setKind} aria-label="Kind" options={accountKinds} />
            <Select
              className="w-full"
              value={currency}
              onChange={setCurrency}
              aria-label="Currency"
              options={currencies.map((c) => ({ value: c, label: c }))}
            />
          </div>
          <div className="grid grid-cols-2 gap-2">
            <label className="space-y-1 text-xs text-muted-foreground">
              <span>Balance</span>
              <Input inputMode="decimal" value={opening} onChange={(e) => setOpening(e.target.value)} placeholder="0.00" />
            </label>
            <label className="space-y-1 text-xs text-muted-foreground">
              <span>As of</span>
              <Input type="date" value={since} onChange={(e) => setSince(e.target.value)} />
            </label>
          </div>
          {editing && (
            <label className="flex items-center gap-2 text-sm">
              <Switch checked={closed} onCheckedChange={setClosed} />
              Closed
            </label>
          )}
          <div className="flex items-center justify-end gap-2">
            {editing && (
              <Button
                type="button"
                variant="ghost"
                className="mr-auto text-destructive hover:text-destructive"
                onClick={del}
                disabled={remove.isPending}
              >
                Delete
              </Button>
            )}
            <Button type="button" variant="ghost" onClick={onClose}>
              Cancel
            </Button>
            <Button type="submit" disabled={!name.trim() || save.isPending}>
              {editing ? "Save" : "Add"}
            </Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  )
}
