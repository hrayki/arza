import { useMutation, useQueryClient } from "@tanstack/react-query"
import { Link2, Plus, Utensils, X } from "lucide-react"
import { useEffect, useState } from "react"
import { toast } from "sonner"
import { api, unwrap } from "@/api/client"
import type { components } from "@/api/schema"
import { keys } from "@/api/hooks"
import { Button } from "@/components/ui/button"
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import { Select } from "@/components/ui/select"
import { AddFood, logMeal, MEALS, num, nutrientsOf, servingItem, today, type ItemInput, type MealKind } from "@/features/food/food-page"
import { cn } from "@/lib/utils"

type Entity = components["schemas"]["Entity"]
type Row = ItemInput

const nowMeal = (): MealKind => {
  const h = new Date().getHours()
  return h < 11 ? "breakfast" : h < 15 ? "lunch" : h < 18 ? "snack" : "dinner"
}

export function RecipeFood({ e }: { e: Entity }) {
  const qc = useQueryClient()
  const p = e.properties as Record<string, unknown>
  const rows = (Array.isArray(p.ingredients) ? p.ingredients : []) as Row[]
  const makes = typeof p.servings_count === "number" ? p.servings_count : undefined
  const cooked = typeof p.cooked_grams === "number" ? p.cooked_grams : undefined
  const kcal = typeof p.kcal === "number" ? p.kcal : undefined
  const [adding, setAdding] = useState(false)
  const [matching, setMatching] = useState<number | null>(null)
  const [makesText, setMakesText] = useState(makes?.toString() ?? "")
  const [cookedText, setCookedText] = useState(cooked?.toString() ?? "")
  useEffect(() => setMakesText(makes?.toString() ?? ""), [makes])
  useEffect(() => setCookedText(cooked?.toString() ?? ""), [cooked])
  const save = useMutation({
    mutationFn: ({ items, servings_count, cooked_grams }: { items: ItemInput[]; servings_count?: number; cooked_grams?: number }) =>
      unwrap(
        api.PATCH("/api/v1/entities/{id}", {
          params: { path: { id: e.id } },
          body: {
            properties: {
              ingredients: items,
              ...(servings_count !== undefined ? { servings_count: servings_count > 0 ? servings_count : null } : {}),
              ...(cooked_grams !== undefined ? { cooked_grams: cooked_grams > 0 ? cooked_grams : null } : {}),
            },
          },
        }),
      ),
    onSuccess: (r) => {
      qc.setQueryData(keys.entity(r.id), r)
      qc.invalidateQueries({ queryKey: ["library"] })
      setAdding(false)
      setMatching(null)
    },
    onError: (err) => toast.error(err.message),
  })
  const items = rows
  const unmatched = rows.filter((r) => !r.food).length
  const number = (t: string) => (t.trim() === "" ? 0 : Number(t.replace(",", ".")))

  return (
    <section className="mt-10">
      <div className="flex flex-wrap items-center gap-x-4 gap-y-2 border-b pb-2">
        <h2 className="mr-auto text-sm font-semibold">Nutrition</h2>
        <label className="flex items-center gap-1.5 text-xs text-muted-foreground">
          Makes
          <input
            inputMode="decimal"
            className="h-7 w-14 rounded-md border bg-transparent px-2 text-right text-sm tabular-nums"
            value={makesText}
            placeholder="1"
            onChange={(ev) => setMakesText(ev.target.value.replace(/[^\d.,]/g, ""))}
            onBlur={() => number(makesText) !== (makes ?? 0) && save.mutate({ items, servings_count: number(makesText) })}
          />
          servings
        </label>
        <label
          className="flex items-center gap-1.5 text-xs text-muted-foreground"
          title="Weigh the whole cooked dish to log portions by weight"
        >
          Cooked weight
          <input
            inputMode="decimal"
            className="h-7 w-16 rounded-md border bg-transparent px-2 text-right text-sm tabular-nums"
            value={cookedText}
            placeholder="—"
            onChange={(ev) => setCookedText(ev.target.value.replace(/[^\d.,]/g, ""))}
            onBlur={() => number(cookedText) !== (cooked ?? 0) && save.mutate({ items, cooked_grams: number(cookedText) })}
          />
          g
        </label>
      </div>

      {kcal !== undefined ? (
        <div className="mt-3 flex flex-wrap items-baseline gap-x-5 gap-y-1 text-sm">
          <span>
            <span className="text-xl font-semibold tabular-nums">{num(kcal)}</span>
            <span className="text-muted-foreground"> kcal a serving</span>
          </span>
          {(["protein", "carbs", "fat"] as const).map((k) =>
            typeof p[k] === "number" ? (
              <span key={k} className="text-muted-foreground tabular-nums">
                {k[0].toUpperCase() + k.slice(1)} <span className="text-foreground">{num(p[k] as number)} g</span>
              </span>
            ) : null,
          )}
          {cooked && makes ? <span className="text-muted-foreground">· a serving is {num(cooked / makes)} g</span> : null}
          {unmatched > 0 && (
            <span className="text-xs text-amber-700 dark:text-amber-400">
              without {unmatched} unmatched {unmatched === 1 ? "ingredient" : "ingredients"}
            </span>
          )}
        </div>
      ) : (
        <p className="mt-3 text-sm text-muted-foreground">Match the ingredients to foods to see what a serving holds.</p>
      )}

      <ul className="mt-3 divide-y">
        {rows.map((r, i) => (
          <li key={i} className="py-2">
            <div className="flex items-center gap-3 text-sm">
              <span className={cn("size-1.5 shrink-0 rounded-full", r.food ? "bg-emerald-500" : "bg-amber-500")} />
              <span className="min-w-0 flex-1 truncate">
                {r.name}
                {(r.amount || r.grams) && (
                  <span className="text-muted-foreground">
                    {" "}
                    ·{" "}
                    {[r.amount && !r.name.includes(r.amount) ? r.amount : "", r.grams ? `${num(r.grams)} g` : ""]
                      .filter(Boolean)
                      .join(", ")}
                  </span>
                )}
              </span>
              {r.food ? (
                <span className="shrink-0 text-xs text-muted-foreground tabular-nums">{num(r.kcal)} kcal</span>
              ) : (
                <Button size="sm" variant="outline" className="h-7 shrink-0" onClick={() => setMatching(matching === i ? null : i)}>
                  <Link2 className="size-3.5" /> Match
                </Button>
              )}
              {r.food && (
                <button
                  title="Match it to another food"
                  className="rounded-[3px] p-1 text-muted-foreground hover:bg-accent hover:text-foreground"
                  onClick={() => setMatching(matching === i ? null : i)}
                >
                  <Link2 className="size-3.5" />
                </button>
              )}
              <button
                title="Remove"
                className="rounded-[3px] p-1 text-muted-foreground hover:bg-accent hover:text-foreground"
                onClick={() => save.mutate({ items: items.filter((_, j) => j !== i) })}
              >
                <X className="size-3.5" />
              </button>
            </div>
            {matching === i && (
              <AddFood
                busy={save.isPending}
                initial={r.name}
                onAdd={(item) => save.mutate({ items: items.map((x, j) => (j === i ? { ...item, name: item.name || r.name } : x)) })}
              />
            )}
          </li>
        ))}
      </ul>
      <Button size="sm" variant="ghost" className="mt-2 h-7 text-xs text-muted-foreground" onClick={() => setAdding((v) => !v)}>
        {adding ? <X className="size-3.5" /> : <Plus className="size-3.5" />}
        {adding ? "Close" : "Add an ingredient"}
      </Button>
      {adding && <AddFood busy={save.isPending} onAdd={(item) => save.mutate({ items: [...items, item] })} />}
    </section>
  )
}

// Logs servings of a recipe; with cooked, it also counts cooking it (and 0 servings eaten logs nothing).
export function LogRecipeDialog({
  e,
  cooked,
  open,
  onOpenChange,
}: {
  e: Entity
  cooked: boolean
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const qc = useQueryClient()
  const hasFood = typeof (e.properties as Record<string, unknown>).kcal === "number"
  const [servings, setServings] = useState("1")
  const [meal, setMeal] = useState<MealKind>(nowMeal())
  useEffect(() => {
    if (open) {
      setServings("1")
      setMeal(nowMeal())
    }
  }, [open])
  const done = (msg: string) => {
    qc.invalidateQueries({ queryKey: ["library"] })
    qc.invalidateQueries({ queryKey: ["nutrition"] })
    qc.invalidateQueries({ queryKey: keys.entity(e.id) })
    toast.success(msg)
    onOpenChange(false)
  }
  const n = Number(servings.replace(",", ".")) || 0
  const go = useMutation({
    mutationFn: async (eaten: number) => {
      const p = e.properties as Record<string, unknown>
      if (cooked) {
        const date = today()
        await unwrap(
          api.PATCH("/api/v1/entities/{id}", {
            params: { path: { id: e.id } },
            body: {
              properties: {
                times_made: (typeof p.times_made === "number" ? p.times_made : 0) + 1,
                status: "made",
                ...(date > String(p.last_made ?? "") ? { last_made: date } : {}),
              },
            },
          }),
        )
        if (eaten <= 0) return
      }
      const makes = typeof p.servings_count === "number" && p.servings_count > 0 ? p.servings_count : 1
      const whole = typeof p.cooked_grams === "number" ? p.cooked_grams : 0
      await logMeal({
        meal,
        items: [
          servingItem(
            { name: e.title, food: e.id, serving: "serving", grams: whole > 0 ? whole / makes : undefined, values: nutrientsOf(p) },
            eaten,
          ),
        ],
      })
    },
    onSuccess: (_, eaten) => done(eaten > 0 ? "Logged to today's food" : "Noted. Enjoy!"),
    onError: (err) => toast.error(err.message),
  })
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-sm">
        <DialogHeader>
          <DialogTitle>{cooked ? "You made it" : "Log a serving"}</DialogTitle>
          <DialogDescription>
            {hasFood
              ? cooked
                ? "How much did you eat? It goes into today's food."
                : "How much did you eat?"
              : "Match its ingredients to foods first to log what you ate."}
          </DialogDescription>
        </DialogHeader>
        {hasFood && (
          <div className="flex items-center gap-2">
            <input
              autoFocus
              inputMode="decimal"
              className="h-9 w-20 rounded-md border bg-transparent px-3 text-sm tabular-nums"
              value={servings}
              onChange={(ev) => setServings(ev.target.value.replace(/[^\d.,]/g, ""))}
            />
            <span className="text-sm text-muted-foreground">{n === 1 ? "serving" : "servings"} at</span>
            <Select
              value={meal}
              onChange={(v) => setMeal(v as MealKind)}
              size="sm"
              aria-label="Meal"
              options={MEALS.map((m) => ({ value: m.kind, label: m.label.toLowerCase() }))}
            />
          </div>
        )}
        <div className="mt-2 flex justify-end gap-2">
          {cooked && (
            <Button variant="ghost" size="sm" disabled={go.isPending} onClick={() => go.mutate(0)}>
              I didn't eat any
            </Button>
          )}
          {hasFood ? (
            <Button size="sm" disabled={go.isPending || n <= 0} onClick={() => go.mutate(n)}>
              <Utensils className="size-3.5" /> Log it
            </Button>
          ) : (
            !cooked && (
              <Button size="sm" variant="outline" onClick={() => onOpenChange(false)}>
                Close
              </Button>
            )
          )}
        </div>
      </DialogContent>
    </Dialog>
  )
}
