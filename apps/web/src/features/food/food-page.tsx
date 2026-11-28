import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import { Apple, ChevronLeft, Coffee, Loader2, Plus, Sandwich, Search, Soup, Target, Trash2, X, type LucideIcon } from "lucide-react"
import { useEffect, useMemo, useState } from "react"
import { toast } from "sonner"
import { api, unwrap, type EntitySummary } from "@/api/client"
import type { components } from "@/api/schema"
import { useEntity } from "@/api/hooks"
import { confirmAction } from "@/components/confirm"
import { IconChip } from "@/components/page"
import { Button } from "@/components/ui/button"
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover"
import { Select } from "@/components/ui/select"
import { listAll, useCollection } from "@/features/people/api"
import { NewFood } from "./my-foods"

const NUTRIENTS = ["kcal", "protein", "carbs", "fat", "fiber", "sugar", "sat_fat", "sodium"] as const
type Nutrients = Record<string, number>
export type ItemInput = { name: string; amount?: string; grams?: number; food?: string } & Partial<
  Record<(typeof NUTRIENTS)[number], number>
>
type Row = { name: string; amount?: string; grams?: number; food?: string; nutrients: Nutrients }
export type Meal = { id: string; title: string; meal?: string; eaten_at?: string; photo?: string; totals: Nutrients; items?: Row[] }
export type Day = { date: string; totals: Nutrients; meals: Meal[]; burned?: number; steps?: number; sleep_minutes?: number }
export type Goals = { kcal?: number; protein?: number; carbs?: number; fat?: number }
type Found = components["schemas"]["FoodSearchResult"]
type Match = {
  id: string
  name: string
  mine: boolean
  recipe: boolean
  serving?: string
  grams?: number
  per_100g?: Nutrients
  per_serving?: Nutrients
  portions?: { label: string; grams: number }[]
}
export type MealKind = "breakfast" | "lunch" | "dinner" | "snack"

const USDA = "U.S. Department of Agriculture, Agricultural Research Service. FoodData Central."
const OFF = "Open Food Facts (openfoodfacts.org), under the Open Database License."

const round = (v: number) => (Math.abs(v) >= 10 ? Math.round(v) : Math.round(v * 10) / 10)
const str = (v: unknown) => (typeof v === "string" && v !== "" ? v : undefined)
const numOf = (v: unknown) => (typeof v === "number" ? v : undefined)
export const nutrientsOf = (p: Record<string, unknown>) => {
  const out: Nutrients = {}
  for (const k of NUTRIENTS) if (typeof p[k] === "number") out[k] = p[k] as number
  return out
}
const scaled = (values: Nutrients | undefined, f: number) => {
  const out: Nutrients = {}
  for (const [k, v] of Object.entries(values ?? {})) out[k] = round(v * f)
  return out
}
const rowsOf = (v: unknown): Row[] =>
  (Array.isArray(v) ? v : []).map((r: Record<string, unknown>) => ({
    name: str(r.name) ?? "",
    amount: str(r.amount),
    grams: numOf(r.grams),
    food: str(r.food),
    nutrients: nutrientsOf(r),
  }))
const servingsLabel = (n: number, serving: string) => {
  const s = serving || "serving"
  if (n === 1) return /^1 /.test(s) ? s : `1 ${s}`
  return `${round(n)} × ${s.replace(/^1 /, "")}`
}

export function servingItem(f: { name: string; food: string; serving?: string; grams?: number; values?: Nutrients }, n: number): ItemInput {
  return {
    name: f.name,
    food: f.food,
    amount: servingsLabel(n, f.serving ?? ""),
    ...(f.grams ? { grams: round(f.grams * n) } : {}),
    ...scaled(f.values, n),
  }
}

export const MEALS: { kind: MealKind; label: string; icon: LucideIcon; color: string }[] = [
  { kind: "breakfast", label: "Breakfast", icon: Coffee, color: "var(--chart-3)" },
  { kind: "lunch", label: "Lunch", icon: Sandwich, color: "var(--chart-2)" },
  { kind: "dinner", label: "Dinner", icon: Soup, color: "var(--chart-1)" },
  { kind: "snack", label: "Snacks", icon: Apple, color: "var(--chart-5)" },
]

/** The colour each of the day's numbers wears, in its ring, its bar and its chart. */
export const KCAL_COLOR = "var(--chart-4)"
export const MACROS = [
  { key: "protein", label: "Protein", color: "var(--chart-5)" },
  { key: "carbs", label: "Carbs", color: "var(--chart-1)" },
  { key: "fat", label: "Fat", color: "var(--chart-3)" },
] as const

const zone = () => Intl.DateTimeFormat().resolvedOptions().timeZone
export const today = () => new Intl.DateTimeFormat("en-CA", { timeZone: zone() }).format(new Date())
const shift = (date: string, days: number) => {
  const d = new Date(`${date}T12:00:00Z`)
  d.setUTCDate(d.getUTCDate() + days)
  return d.toISOString().slice(0, 10)
}
export const dayLabel = (date: string) => {
  if (date === today()) return "Today"
  if (date === shift(today(), -1)) return "Yesterday"
  return new Date(`${date}T12:00:00Z`).toLocaleDateString(undefined, { weekday: "short", month: "short", day: "numeric", timeZone: "UTC" })
}
export const num = (v: number | undefined) => (v === undefined ? "–" : Math.round(v).toLocaleString())
const clock = (at?: string) => (at ? new Date(at).toLocaleTimeString(undefined, { hour: "numeric", minute: "2-digit" }) : "")

const nutritionKey = (date: string) => ["nutrition", date] as const

const toMeal = (e: EntitySummary): Meal => {
  const p = e.properties as Record<string, unknown>
  return {
    id: e.id,
    title: e.title,
    meal: str(p.meal),
    eaten_at: str(p.eaten_at),
    photo: str(p.photo),
    totals: nutrientsOf(p),
    items: rowsOf(p.items),
  }
}

async function fetchNutrition(date: string, days: number) {
  const [meals, activities, health, settings] = await Promise.all([
    listAll("meal"),
    listAll("activity"),
    listAll("health_day"),
    unwrap(api.GET("/api/v1/settings")),
  ])
  const list: Day[] = []
  const index = new Map<string, Day>()
  for (let d = shift(date, -(days - 1)); d <= date; d = shift(d, 1)) {
    const day: Day = { date: d, totals: {}, meals: [] }
    list.push(day)
    index.set(d, day)
  }
  for (const a of activities) {
    const day = index.get(String(a.properties.date))
    const kcal = numOf(a.properties.kcal)
    if (day && kcal !== undefined) day.burned = (day.burned ?? 0) + kcal
  }
  for (const h of health) {
    const day = index.get(String(h.properties.date))
    if (day) ((day.steps = numOf(h.properties.steps)), (day.sleep_minutes = numOf(h.properties.sleep_minutes)))
  }
  for (const m of [...meals].sort((a, b) => a.id.localeCompare(b.id))) {
    const day = index.get(String(m.properties.date))
    if (!day) continue
    const meal = toMeal(m)
    for (const [k, v] of Object.entries(meal.totals)) day.totals[k] = round((day.totals[k] ?? 0) + v)
    day.meals.push(meal)
  }
  const goal = (v: unknown) => (typeof v === "number" && v > 0 ? v : undefined)
  const goals: Goals = { kcal: goal(settings.calorie_target), protein: goal(settings.protein_target) }
  const off = list.some((d) => d.meals.some((m) => (m.items ?? []).some((i) => i.food?.startsWith("off:"))))
  return { days: list, goals, attribution: off ? `${USDA} ${OFF}` : USDA }
}

export function useNutrition(date: string) {
  return useQuery({
    queryKey: nutritionKey(date),
    queryFn: () => fetchNutrition(date, 7),
    placeholderData: keepPreviousData,
  })
}

const mealAt = (h: number): MealKind =>
  h >= 4 && h < 11 ? "breakfast" : h >= 11 && h < 15 ? "lunch" : h >= 17 && h < 22 ? "dinner" : "snack"

function joinNames(names: string[]) {
  const cap = (s: string) => s.charAt(0).toUpperCase() + s.slice(1)
  if (names.length === 0) return ""
  if (names.length === 1) return cap(names[0])
  if (names.length === 2) return `${cap(names[0])} and ${names[1]}`
  return `${cap(names[0])}, ${names[1]} and ${names.length > 3 ? "more" : names[2]}`
}

export async function logMeal({ id, date, meal, items }: { id?: string; date?: string; meal?: MealKind; items: ItemInput[] }) {
  const title = joinNames(items.map((i) => i.name.trim()))
  if (id) {
    const { entity } = await unwrap(api.GET("/api/v1/entities/{id}", { params: { path: { id } } }))
    const named = entity.title === joinNames(rowsOf(entity.properties.items).map((r) => r.name))
    return unwrap(
      api.PATCH("/api/v1/entities/{id}", {
        params: { path: { id } },
        body: { ...(named && title ? { title } : {}), properties: { items } },
      }),
    )
  }
  const day = date ?? today()
  const logged = await unwrap(
    api.POST("/api/v1/entities", {
      body: { type: "meal", title, properties: { date: day, meal: meal ?? mealAt(new Date().getHours()), items } },
    }),
  )
  await Promise.all(items.flatMap((i) => (i.food && /^[0-9a-f-]{36}$/i.test(i.food) ? [countEaten(i.food, day)] : [])))
  return logged
}

async function countEaten(id: string, date: string) {
  try {
    const { entity } = await unwrap(api.GET("/api/v1/entities/{id}", { params: { path: { id } } }))
    if (entity.type !== "food") return
    const p = entity.properties
    await unwrap(
      api.PATCH("/api/v1/entities/{id}", {
        params: { path: { id } },
        body: {
          properties: { times_eaten: (numOf(p.times_eaten) ?? 0) + 1, ...(date > String(p.last_eaten ?? "") ? { last_eaten: date } : {}) },
        },
      }),
    )
  } catch {
    return
  }
}

function useLogMeal() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: logMeal,
    onSuccess: () => qc.invalidateQueries({ queryKey: ["nutrition"] }),
    onError: (e) => toast.error(e.message),
  })
}

const asInput = (r: Row): ItemInput => ({ name: r.name, amount: r.amount, grams: r.grams, food: r.food, ...r.nutrients })

export function GoalsButton({ goals }: { goals: Goals }) {
  const qc = useQueryClient()
  const [open, setOpen] = useState(false)
  const [draft, setDraft] = useState<Record<string, string>>({})
  useEffect(() => {
    if (open) setDraft(Object.fromEntries(["kcal", "protein"].map((k) => [k, goals[k as keyof Goals]?.toString() ?? ""])))
  }, [open, goals])
  const save = useMutation({
    mutationFn: async () => {
      for (const [key, k] of [
        ["calorie_target", "kcal"],
        ["protein_target", "protein"],
      ] as const) {
        const v = (draft[k] ?? "").trim()
        await unwrap(api.PATCH("/api/v1/settings", { body: { key, value: v !== "" && Number(v) > 0 ? Number(v) : null } }))
      }
    },
    onSuccess: () => (qc.invalidateQueries({ queryKey: ["nutrition"] }), setOpen(false)),
    onError: (e) => toast.error(e.message),
  })
  const fields = [
    { key: "kcal", label: "Calories", unit: "kcal" },
    { key: "protein", label: "Protein", unit: "g" },
  ]
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <Button size="sm" variant="outline" className="h-8 max-sm:w-8 max-sm:px-0" aria-label="Goals" title="Goals">
          <Target className="size-3.5" />
          <span className="max-sm:hidden">Goals</span>
        </Button>
      </PopoverTrigger>
      <PopoverContent align="end" className="w-64">
        <form
          onSubmit={(e) => {
            e.preventDefault()
            save.mutate()
          }}
          className="flex flex-col gap-2.5"
        >
          <p className="text-sm font-medium">Daily goals</p>
          {fields.map((f) => (
            <label key={f.key} className="flex items-center gap-2 text-sm">
              <span className="w-16 text-muted-foreground">{f.label}</span>
              <input
                inputMode="numeric"
                value={draft[f.key] ?? ""}
                onChange={(e) => setDraft((d) => ({ ...d, [f.key]: e.target.value.replace(/[^\d.]/g, "") }))}
                placeholder="—"
                className="h-8 w-full min-w-0 rounded-md border bg-transparent px-2 text-right tabular-nums"
              />
              <span className="w-8 text-xs text-muted-foreground">{f.unit}</span>
            </label>
          ))}
          <p className="text-xs text-muted-foreground">Leave one empty to have no goal for it.</p>
          <Button size="sm" type="submit" disabled={save.isPending}>
            Save
          </Button>
        </form>
      </PopoverContent>
    </Popover>
  )
}

export function MealSection({
  kind,
  label,
  icon,
  color,
  date,
  meals,
  open = false,
  onOpen,
}: {
  kind: MealKind
  label: string
  icon: LucideIcon
  color: string
  date: string
  meals: Meal[]
  open?: boolean
  onOpen?: (open: boolean) => void
}) {
  const [own, setOwn] = useState(false)
  const adding = onOpen ? open : own
  const setAdding = (v: boolean | ((v: boolean) => boolean)) => {
    const next = typeof v === "function" ? v(adding) : v
    if (onOpen) onOpen(next)
    else setOwn(next)
  }
  const log = useLogMeal()
  const kcal = meals.reduce((s, m) => s + (m.totals.kcal ?? 0), 0)
  const add = (item: ItemInput) => {
    const target = meals[0]
    const body = target ? { id: target.id, items: [...(target.items ?? []).map(asInput), item] } : { date, meal: kind, items: [item] }
    log.mutate(body, { onSuccess: () => setAdding(false) })
  }
  return (
    <section className="border-t pt-4 pb-1">
      <div className="flex items-center gap-3">
        <IconChip icon={icon} color={color} />
        <div className="min-w-0 flex-1">
          <h2 className="text-sm font-semibold">{label}</h2>
          <div className="text-xs text-muted-foreground tabular-nums">{meals.length > 0 ? `${num(kcal)} kcal` : "Nothing yet"}</div>
        </div>
        <Button
          size="icon"
          variant={adding ? "secondary" : "outline"}
          className="size-8 rounded-full"
          onClick={() => setAdding((v) => !v)}
          aria-label={adding ? "Close" : `Add food to ${label.toLowerCase()}`}
          title={adding ? "Close" : "Add food"}
        >
          {adding ? <X className="size-4" /> : <Plus className="size-4" />}
        </Button>
      </div>
      {adding && <AddFood busy={log.isPending} onAdd={add} />}
      {meals.length > 0 && (
        <div className="mt-2 divide-y">
          {meals.map((m) => (
            <MealCard key={m.id} meal={m} />
          ))}
        </div>
      )}
    </section>
  )
}

function MealCard({ meal }: { meal: Meal }) {
  const qc = useQueryClient()
  const log = useLogMeal()
  const rows = meal.items ?? []
  const { data: full } = useEntity(meal.id)
  const remove = useMutation({
    mutationFn: () => unwrap(api.DELETE("/api/v1/entities/{id}", { params: { path: { id: meal.id } } })),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["nutrition"] }),
    onError: (e) => toast.error(e.message),
  })
  const save = (next: Row[]) => {
    if (next.length === 0) return remove.mutate()
    log.mutate({ id: meal.id, items: next.map(asInput) })
  }
  const setGrams = (i: number, grams: number) => {
    const r = rows[i]
    const old = r.grams ?? 0
    const next = rows.map((x, j) => {
      if (j !== i) return x
      const f = old > 0 ? grams / old : 1
      return { ...x, grams, amount: `${grams} g`, nutrients: scaled(x.nutrients, f) }
    })
    save(next)
  }
  return (
    <div className="group/meal flex gap-3 py-3 max-md:block">
      {meal.photo && (
        <Link
          to="/files/$id"
          params={{ id: meal.photo }}
          className="shrink-0 max-md:float-left max-md:mr-3 max-md:mb-1"
          aria-label="Photo of the meal"
        >
          <img src={`/api/v1/files/${meal.photo}/thumb`} alt="" className="size-16 rounded-md object-cover max-md:size-12" />
        </Link>
      )}
      <div className="min-w-0 flex-1 max-md:contents">
        <div className="flex items-baseline gap-x-2 max-md:flex-wrap">
          <span className="min-w-0 truncate text-sm font-medium max-md:flex-1 max-md:whitespace-normal">{meal.title}</span>
          {meal.eaten_at && <span className="shrink-0 text-xs text-muted-foreground">{clock(meal.eaten_at)}</span>}
          <span className="ml-auto shrink-0 text-xs text-muted-foreground tabular-nums max-md:order-last max-md:ml-0 max-md:basis-full">
            {num(meal.totals.kcal)} kcal · {num(meal.totals.protein)} g protein
          </span>
          <button
            aria-label="Delete meal"
            className="shrink-0 rounded-[3px] p-1 text-muted-foreground opacity-0 group-hover/meal:opacity-100 hover:bg-accent hover:text-foreground focus:opacity-100 max-md:opacity-100"
            onClick={async () => {
              if (await confirmAction(`Delete “${meal.title}”?`, { body: "It goes to the trash.", action: "Delete", destructive: true }))
                remove.mutate()
            }}
          >
            <Trash2 className="size-3.5" />
          </button>
        </div>
        {rows.length > 0 && (
          <ul className="mt-1.5 flex flex-col max-md:clear-both">
            {rows.map((r, i) => (
              <FoodLine key={i} row={r} onGrams={(g) => setGrams(i, g)} onRemove={() => save(rows.filter((_, j) => j !== i))} />
            ))}
          </ul>
        )}
        {full?.body && <p className="mt-1.5 text-xs text-muted-foreground">{full.body}</p>}
      </div>
    </div>
  )
}

function FoodLine({ row, onGrams, onRemove }: { row: Row; onGrams: (g: number) => void; onRemove: () => void }) {
  const [grams, setGrams] = useState(row.grams?.toString() ?? "")
  useEffect(() => setGrams(row.grams?.toString() ?? ""), [row.grams])
  const commit = () => {
    const g = Number(grams)
    if (grams.trim() === "" || !(g > 0)) return setGrams(row.grams?.toString() ?? "")
    if (g !== row.grams) onGrams(g)
  }
  return (
    <li className="group/line flex items-center gap-2 py-1 text-sm">
      <span className="min-w-0 flex-1 truncate">
        {row.name}
        {row.amount && !/^\d+(\.\d+)? g$/.test(row.amount) && <span className="text-muted-foreground"> · {row.amount}</span>}
        {!row.food && <span className="text-muted-foreground"> · estimate</span>}
      </span>
      <label className="flex shrink-0 items-center gap-1 text-xs text-muted-foreground">
        <input
          inputMode="decimal"
          value={grams}
          onChange={(e) => setGrams(e.target.value.replace(/[^\d.]/g, ""))}
          onBlur={commit}
          onKeyDown={(e) => e.key === "Enter" && (e.currentTarget as HTMLInputElement).blur()}
          placeholder="?"
          aria-label={`Grams of ${row.name}`}
          className="h-7 w-14 rounded-md border border-transparent bg-transparent px-1.5 text-right text-sm text-foreground tabular-nums hover:border-border focus:border-border"
        />
        g
      </label>
      <span className="w-16 shrink-0 text-right text-xs text-muted-foreground tabular-nums">{num(row.nutrients.kcal)} kcal</span>
      <button
        aria-label={`Remove ${row.name}`}
        onClick={onRemove}
        className="shrink-0 rounded-[3px] p-1 text-muted-foreground opacity-0 group-hover/line:opacity-100 hover:bg-accent hover:text-foreground focus:opacity-100 max-md:opacity-100"
      >
        <X className="size-3.5" />
      </button>
    </li>
  )
}

async function searchFoods(term: string) {
  const code = term.replace(/[\s-]/g, "")
  const barcode = /^\d{8,14}$/.test(code)
  const found = (await unwrap(api.GET("/api/v1/food/lookup", { params: { query: barcode ? { barcode: code } : { q: term } } }))) ?? []
  const own = (r: Found) => r.source === "food" || r.source === "recipe"
  const mine = found.filter((r) => own(r) && (r.source !== "recipe" || r.kcal > 0))
  const shared = found.filter((r) => !own(r))
  const matches = barcode ? (mine.length ? mine : shared) : [...mine.slice(0, 4), ...shared.slice(0, 12)]
  return { matches, attribution: matches.some((r) => r.source === "openfoodfacts") ? OFF : undefined }
}

function toMatch(r: Found, recipes: EntitySummary[]): Match {
  const values = nutrientsOf(r as Record<string, unknown>)
  if (r.source === "recipe") {
    const p = (recipes.find((x) => x.id === r.id)?.properties ?? {}) as Record<string, unknown>
    const cooked = numOf(p.cooked_grams) ?? 0
    const each = cooked > 0 ? cooked / Math.max(numOf(p.servings_count) ?? 0, 1) : undefined
    return {
      id: r.id,
      name: r.name,
      mine: true,
      recipe: true,
      serving: each ? `1 serving (${round(each)} g of the cooked dish)` : "1 serving",
      grams: each,
      per_serving: values,
    }
  }
  if (r.source === "food")
    return { id: r.id, name: r.name, mine: true, recipe: false, serving: r.serving, grams: r.grams || undefined, per_serving: values }
  const branded = r.brand && !r.name.toLowerCase().includes(r.brand.toLowerCase())
  return { id: r.id, name: branded ? `${r.name} (${r.brand})` : r.name, mine: false, recipe: false, per_100g: values }
}

export function AddFood({ busy, onAdd, initial = "" }: { busy: boolean; onAdd: (item: ItemInput) => void; initial?: string }) {
  const [q, setQ] = useState(initial)
  const [term, setTerm] = useState("")
  const [picked, setPicked] = useState<Match | null>(null)
  const [labelFor, setLabelFor] = useState<string | null>(null)
  const qc = useQueryClient()
  useEffect(() => {
    const t = window.setTimeout(() => setTerm(q.trim()), 250)
    return () => window.clearTimeout(t)
  }, [q])
  const { data, isFetching } = useQuery({
    queryKey: ["food-search", term],
    queryFn: () => searchFoods(term),
    enabled: term.length >= 2,
    placeholderData: keepPreviousData,
  })
  const { data: recipes } = useCollection("recipe")
  const matches = (data?.matches ?? []).map((r) => toMatch(r, recipes ?? []))
  if (picked) return <PickAmount food={picked} busy={busy} onBack={() => setPicked(null)} onAdd={onAdd} />
  if (labelFor !== null)
    return (
      <NewFood
        barcode={labelFor}
        onDone={() => {
          setLabelFor(null)
          qc.invalidateQueries({ queryKey: ["food-search"] })
        }}
      />
    )
  return (
    <div className="mt-3 rounded-md border p-2">
      <label className="flex h-9 items-center gap-2 px-1.5 text-sm">
        <Search className="size-4 shrink-0 text-muted-foreground" />
        <input
          autoFocus
          value={q}
          onChange={(e) => setQ(e.target.value)}
          placeholder="Search foods, or a barcode's digits"
          className="min-w-0 flex-1 bg-transparent outline-none"
        />
        {isFetching && <Loader2 className="size-3.5 animate-spin text-muted-foreground" />}
      </label>
      {term.length >= 2 && data && (
        <ul className="mt-1 max-h-72 overflow-y-auto">
          {matches.length === 0 && (
            <li className="px-2 py-2 text-sm text-muted-foreground">
              {/^\d{8,14}$/.test(term.replace(/[\s-]/g, "")) ? (
                <>
                  No product with this barcode yet.{" "}
                  <button
                    className="text-sky-700 hover:underline dark:text-sky-400"
                    onClick={() => setLabelFor(term.replace(/[\s-]/g, ""))}
                  >
                    Add it from its label
                  </button>
                </>
              ) : (
                "Nothing found. Try simpler words."
              )}
            </li>
          )}
          {matches.map((m) => (
            <li key={m.id}>
              <button
                onClick={() => setPicked(m)}
                className="flex w-full items-baseline gap-2 rounded-md px-2 py-1.5 text-left text-sm hover:bg-accent"
              >
                <span className="min-w-0 flex-1 truncate">
                  {m.name}
                  {m.mine && <span className="text-muted-foreground"> · {m.recipe ? "your recipe" : "yours"}</span>}
                </span>
                <span className="shrink-0 text-xs text-muted-foreground tabular-nums">
                  {m.mine ? `${num(m.per_serving?.kcal)} kcal / serving` : `${num(m.per_100g?.kcal)} kcal / 100 g`}
                </span>
              </button>
            </li>
          ))}
          {data.attribution && <li className="px-2 pt-2 text-[11px] text-muted-foreground">Product data: {data.attribution}</li>}
        </ul>
      )}
    </div>
  )
}

function PickAmount({ food, busy, onBack, onAdd }: { food: Match; busy: boolean; onBack: () => void; onAdd: (item: ItemInput) => void }) {
  const portions = useMemo(() => food.portions ?? [], [food])
  // The user's own foods, and shared ones known only per serving, are counted in servings.
  const perServing = food.mine || (!food.per_100g && !!food.per_serving)
  const natural = useMemo(() => {
    const head = food.name.split(",")[0].toLowerCase().replace(/e?s$/, "")
    const i = portions.findIndex((p) => /^(1 medium|typical portion|1 serving)/.test(p.label) || p.label.toLowerCase() === `1 ${head}`)
    // A packaged product without a serving size starts in grams, not the whole package.
    if (i < 0 && portions[0]?.label.startsWith("1 package")) return -1
    return i >= 0 ? i : 0
  }, [food, portions])
  const [unit, setUnit] = useState(perServing ? "serving" : portions.length && natural >= 0 ? String(natural) : "g")
  const [count, setCount] = useState(perServing ? "1" : portions[0] && natural >= 0 ? "1" : "100")
  const n = Number(count) || 0
  const portion = unit !== "g" && unit !== "serving" ? portions[Number(unit)] : undefined
  const grams = unit === "g" ? n : portion ? portion.grams * n : undefined
  const kcal = perServing ? (food.per_serving?.kcal ?? 0) * n : grams !== undefined ? ((food.per_100g?.kcal ?? 0) * grams) / 100 : undefined
  const options = food.mine
    ? [{ value: "serving", label: food.serving || "serving" }]
    : [...portions.map((p, i) => ({ value: String(i), label: `${p.label} (${p.grams} g)` })), { value: "g", label: "grams" }]
  const submit = () => {
    if (!(n > 0)) return
    const head = food.name.split(",")[0]
    const name = /^[A-Z][a-z]/.test(head) ? head[0].toLowerCase() + head.slice(1) : head
    if (perServing)
      return onAdd(
        servingItem(
          { name: food.name, food: food.id, serving: food.recipe ? "serving" : food.serving, grams: food.grams, values: food.per_serving },
          n,
        ),
      )
    const amount = unit === "g" ? `${n} g` : n === 1 ? portion!.label : `${n} × ${portion!.label.replace(/^1 /, "")}`
    const g = round(Math.round((grams ?? 0) * 10) / 10)
    onAdd({ name, food: food.id, grams: g, amount, ...scaled(food.per_100g, g / 100) })
  }
  return (
    <div className="mt-3 rounded-xl border p-3">
      <div className="flex items-center gap-2">
        <button
          aria-label="Back to search"
          onClick={onBack}
          className="rounded-[3px] p-1 text-muted-foreground hover:bg-accent hover:text-foreground"
        >
          <ChevronLeft className="size-4" />
        </button>
        <span className="min-w-0 flex-1 truncate text-sm font-medium">{food.name}</span>
      </div>
      <div className="mt-3 flex flex-wrap items-center gap-2">
        <input
          autoFocus
          inputMode="decimal"
          value={count}
          onChange={(e) => setCount(e.target.value.replace(/[^\d.]/g, ""))}
          onKeyDown={(e) => e.key === "Enter" && submit()}
          aria-label="How many"
          className="h-9 w-20 rounded-md border bg-transparent px-2 text-right text-sm tabular-nums"
        />
        <Select value={unit} onChange={setUnit} options={options} className="h-9 min-w-0 max-w-full flex-1" aria-label="Portion" />
        <span className="w-20 text-right text-sm text-muted-foreground tabular-nums">{kcal !== undefined ? `${num(kcal)} kcal` : ""}</span>
        <Button size="sm" className="h-9" disabled={busy || !(n > 0)} onClick={submit}>
          {busy ? <Loader2 className="size-3.5 animate-spin" /> : <Plus className="size-3.5" />}
          Add
        </Button>
      </div>
    </div>
  )
}
