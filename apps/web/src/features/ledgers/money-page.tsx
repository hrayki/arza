import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Plus } from "lucide-react"
import { useState } from "react"
import { toast } from "sonner"
import { api, unwrap } from "@/api/client"
import { Card, Page, PageHeader, PageTools, Stepper } from "@/components/page"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Select } from "@/components/ui/select"
import { currentMonthISO, fmtMoney, todayISO } from "@/lib/format"

function shiftMonth(ym: string, delta: number): string {
  const [y, m] = ym.split("-").map(Number)
  return new Date(Date.UTC(y, m - 1 + delta, 1)).toISOString().slice(0, 7)
}

export function MoneyPage() {
  const qc = useQueryClient()
  const [month, setMonth] = useState(currentMonthISO)
  const [title, setTitle] = useState("")
  const [amount, setAmount] = useState("")
  const [kind, setKind] = useState<"spending" | "income">("spending")
  const [category, setCategory] = useState("Groceries")

  const { data } = useQuery({
    queryKey: ["money-summary", month],
    queryFn: () => unwrap(api.GET("/api/v1/money/summary", { params: { query: { month } } })),
  })

  const addTx = useMutation({
    mutationFn: () =>
      unwrap(
        api.POST("/api/v1/entities", {
          body: {
            type: "transaction",
            title: title.trim() || category,
            properties: {
              amount: Number(amount),
              currency: data?.currency || "USD",
              kind,
              date: todayISO(),
              category: category.trim() || "General",
            },
          },
        }),
      ),
    onSuccess: () => {
      setTitle("")
      setAmount("")
      toast.success("Transaction logged")
      void qc.invalidateQueries({ queryKey: ["money-summary"] })
    },
    onError: (err) => toast.error(err instanceof Error ? err.message : "Could not log transaction"),
  })

  const cur = data?.currency || "USD"

  return (
    <Page>
      <PageHeader title="Money" description="Spending, budgets, accounts and recurring bills." />
      <PageTools
        left={
          <Stepper
            label={new Date(`${month}-01T00:00:00Z`).toLocaleDateString(undefined, { month: "long", year: "numeric", timeZone: "UTC" })}
            onPrev={() => setMonth((m) => shiftMonth(m, -1))}
            onNext={() => setMonth((m) => shiftMonth(m, 1))}
          />
        }
      />

      <div className="mb-6 grid gap-4 sm:grid-cols-3">
        <Card>
          <p className="text-xs text-muted-foreground">Spent this month</p>
          <p className="mt-1 font-serif text-[40px] leading-none font-medium text-earth tabular-nums">{fmtMoney(data?.spent, cur)}</p>
        </Card>
        <Card>
          <p className="text-xs text-muted-foreground">Income</p>
          <p className="mt-1 font-serif text-[40px] leading-none font-medium tabular-nums">{fmtMoney(data?.income, cur)}</p>
        </Card>
        <Card>
          <p className="text-xs text-muted-foreground">Recurring bills / mo</p>
          <p className="mt-1 font-serif text-[40px] leading-none font-medium tabular-nums">{fmtMoney(data?.monthly_bills, cur)}</p>
        </Card>
      </div>

      <Card title="Log transaction" className="mb-6">
        <form
          onSubmit={(e) => {
            e.preventDefault()
            if (Number(amount) > 0) addTx.mutate()
          }}
          className="flex flex-wrap items-center gap-2"
        >
          <Select
            value={kind}
            onChange={(v) => setKind(v as "spending" | "income")}
            className="w-32"
            options={[
              { value: "spending", label: "Spending" },
              { value: "income", label: "Income" },
            ]}
          />
          <Input value={title} onChange={(e) => setTitle(e.target.value)} placeholder="Description" className="min-w-44 flex-1" />
          <Input value={category} onChange={(e) => setCategory(e.target.value)} placeholder="Category" className="w-36" />
          <Input
            type="number"
            step="0.01"
            min="0"
            value={amount}
            onChange={(e) => setAmount(e.target.value)}
            placeholder="0.00"
            className="w-28"
          />
          <Button type="submit" disabled={!amount || addTx.isPending}>
            <Plus className="size-4" />
            Log
          </Button>
        </form>
      </Card>

      <div className="grid gap-6 lg:grid-cols-2">
        <Card title="Categories">
          {(data?.categories?.length ?? 0) === 0 ? (
            <p className="text-sm text-muted-foreground">No spending recorded this month.</p>
          ) : (
            <div className="divide-y">
              {data!.categories!.map((c) => (
                <div key={c.category} className="flex items-center justify-between py-2.5 text-sm">
                  <span className="font-medium">{c.category}</span>
                  <span className="tabular-nums">
                    {fmtMoney(c.spent, cur)}
                    {c.budget > 0 ? <span className="text-muted-foreground"> / {fmtMoney(c.budget, cur)}</span> : null}
                  </span>
                </div>
              ))}
            </div>
          )}
        </Card>

        <Card title="Accounts">
          {(data?.accounts?.length ?? 0) === 0 ? (
            <p className="text-sm text-muted-foreground">No accounts yet.</p>
          ) : (
            <div className="divide-y">
              {data!.accounts!.map((a) => (
                <div key={a.id} className="flex items-center justify-between py-2.5 text-sm">
                  <span className="font-medium">{a.title}</span>
                  <span className="tabular-nums">{fmtMoney(a.balance, a.currency)}</span>
                </div>
              ))}
            </div>
          )}
        </Card>
      </div>
    </Page>
  )
}
