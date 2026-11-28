import { useQuery } from "@tanstack/react-query"
import { addYears, format, parseISO } from "date-fns"
import { Repeat } from "lucide-react"
import { api, unwrap } from "@/api/client"
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import { cn } from "@/lib/utils"
import { dayKey } from "./events"

const subscriptionsKey = ["calendar", "subscriptions"] as const

type Subscription = {
  id: string
  title: string
  cost: number
  currency?: string
  repeat?: string
  repeat_every?: number
  next?: string
  monthly: number
  ended?: boolean
}

type Total = { currency: string; monthly: number; yearly: number; this_year: number }

const perMonth = (repeat?: string, every = 1) => {
  const n = Math.max(1, every)
  return { daily: 365.25 / 12 / n, weekly: 365.25 / 12 / 7 / n, monthly: 1 / n, yearly: 1 / 12 / n }[repeat ?? ""] ?? 0
}

const round2 = (n: number) => Math.round(n * 100) / 100

async function subscriptions() {
  const now = new Date()
  const today = dayKey(now)
  const schedule = (from: string, to: string) =>
    unwrap(api.GET("/api/v1/schedule", { params: { query: { from, to } } })).then((r) => (r ?? []).filter((i) => i.kind === "event"))
  const [events, ahead, past] = await Promise.all([
    unwrap(api.GET("/api/v1/entities", { params: { query: { type: "event", limit: 500 } } })).then((r) => r ?? []),
    schedule(today, dayKey(addYears(now, 1))),
    schedule(`${now.getFullYear()}-01-01`, today),
  ])
  const items: Subscription[] = []
  const totals = new Map<string, Total>()
  for (const e of events) {
    const p = e.properties
    if (p.subscription !== true) continue
    const cost = typeof p.cost === "number" ? p.cost : 0
    const currency = typeof p.currency === "string" ? p.currency : undefined
    const repeat = typeof p.repeat === "string" ? p.repeat : undefined
    const every = typeof p.repeat_every === "number" ? p.repeat_every : undefined
    const ended = typeof p.repeat_until === "string" && p.repeat_until < today
    const next = ahead.find((i) => i.id === e.id && (i.date ?? "") >= today)?.date
    const paid = past.filter((i) => i.id === e.id).length * cost
    const monthly = ended ? 0 : round2(cost * perMonth(repeat, every))
    items.push({ id: e.id, title: e.title, cost, currency, repeat, repeat_every: every, next, monthly, ended: ended || undefined })
    const key = currency ?? ""
    const t = totals.get(key) ?? { currency: key, monthly: 0, yearly: 0, this_year: 0 }
    t.monthly += monthly
    t.this_year += paid
    totals.set(key, t)
  }
  items.sort((a, b) => {
    if (!!a.ended !== !!b.ended) return a.ended ? 1 : -1
    if (!a.next !== !b.next) return a.next ? -1 : 1
    return (a.next ?? "") < (b.next ?? "") ? -1 : (a.next ?? "") > (b.next ?? "") ? 1 : 0
  })
  return {
    items,
    totals: [...totals.values()]
      .map((t) => ({ ...t, monthly: round2(t.monthly), yearly: round2(t.monthly * 12), this_year: round2(t.this_year) }))
      .sort((a, b) => b.yearly - a.yearly),
  }
}

const CURRENCY_KEY = "arza.currency"

export function defaultCurrency(): string {
  try {
    const saved = localStorage.getItem(CURRENCY_KEY)
    if (saved) return saved
  } catch {
    /* storage unavailable */
  }
  const region = new Intl.Locale(navigator.language).maximize().region ?? ""
  const euro = ["AT", "BE", "CY", "DE", "EE", "ES", "FI", "FR", "GR", "HR", "IE", "IT", "LT", "LU", "LV", "MT", "NL", "PT", "SI", "SK"]
  const byRegion: Record<string, string> = {
    GB: "GBP",
    CA: "CAD",
    AU: "AUD",
    JP: "JPY",
    CH: "CHF",
    IN: "INR",
    BR: "BRL",
    MX: "MXN",
    SE: "SEK",
    NO: "NOK",
    DK: "DKK",
    PL: "PLN",
  }
  return euro.includes(region) ? "EUR" : (byRegion[region] ?? "USD")
}

export function rememberCurrency(c: string) {
  try {
    localStorage.setItem(CURRENCY_KEY, c)
  } catch {
    /* storage unavailable */
  }
}

function formatMoney(n: number, currency?: string) {
  if (!currency) return n.toLocaleString(undefined, { maximumFractionDigits: 2 })
  try {
    return n.toLocaleString(undefined, { style: "currency", currency })
  } catch {
    return `${n.toLocaleString(undefined, { maximumFractionDigits: 2 })} ${currency}`
  }
}

const every = (repeat?: string, n = 1) => {
  if (!repeat) return "once"
  const unit = { daily: "day", weekly: "week", monthly: "month", yearly: "year" }[repeat] ?? repeat
  return n > 1 ? `every ${n} ${unit}s` : `a ${unit}`
}

export function SubscriptionsDialog({
  open,
  onOpenChange,
  onOpen,
}: {
  open: boolean
  onOpenChange: (o: boolean) => void
  onOpen: (id: string) => void
}) {
  const { data, isLoading } = useQuery({
    queryKey: subscriptionsKey,
    enabled: open,
    queryFn: subscriptions,
  })
  const items = data?.items ?? []
  const totals = data?.totals ?? []

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Subscriptions</DialogTitle>
        </DialogHeader>
        {!isLoading && items.length === 0 && (
          <p className="text-sm text-muted-foreground">
            None yet. Give a repeating event a cost and turn on “Subscription”, or tell Arza what you pay for.
          </p>
        )}
        {totals.length > 0 && (
          <div className="grid gap-2">
            {totals.map((t) => (
              <div key={t.currency} className="grid grid-cols-3 gap-2 rounded-xl bg-muted/50 p-3 text-center">
                <Stat label="a month" value={formatMoney(t.monthly, t.currency)} />
                <Stat label="a year" value={formatMoney(t.yearly, t.currency)} />
                <Stat label={`paid in ${new Date().getFullYear()}`} value={formatMoney(t.this_year, t.currency)} />
              </div>
            ))}
          </div>
        )}
        {items.length > 0 && (
          <div className="-mx-2 flex max-h-[50vh] flex-col overflow-y-auto">
            {items.map((s) => (
              <button
                key={s.id}
                onClick={() => onOpen(s.id)}
                className={cn("flex items-center gap-3 rounded-md px-2 py-2 text-left hover:bg-accent", s.ended && "opacity-50")}
              >
                <Repeat className="size-3.5 shrink-0 text-muted-foreground" />
                <div className="min-w-0 flex-1">
                  <div className="truncate text-sm font-medium">{s.title || "Untitled"}</div>
                  <div className="text-xs text-muted-foreground">
                    {s.ended ? "Ended" : s.next ? `Next ${format(parseISO(s.next), "d MMM")}` : "No upcoming payment"}
                  </div>
                </div>
                <div className="text-right text-sm tabular-nums">
                  {formatMoney(s.cost, s.currency)}
                  <span className="text-xs text-muted-foreground"> {every(s.repeat, s.repeat_every)}</span>
                </div>
              </button>
            ))}
          </div>
        )}
      </DialogContent>
    </Dialog>
  )
}

function Stat({ label, value }: { label: string; value: string }) {
  return (
    <div>
      <div className="text-base font-semibold tabular-nums">{value}</div>
      <div className="text-[11px] text-muted-foreground">{label}</div>
    </div>
  )
}
