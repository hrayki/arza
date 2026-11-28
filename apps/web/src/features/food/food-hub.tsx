import { useMutation } from "@tanstack/react-query"
import { useNavigate, useSearch } from "@tanstack/react-router"
import { addDays, format, parseISO, startOfWeek } from "date-fns"
import { Apple, ChefHat, Link2, Loader2, Plus } from "lucide-react"
import { useEffect, useState } from "react"
import { toast } from "sonner"
import { api, unwrap } from "@/api/client"
import { FilterChips, Page, PageActions, PageHeader, PageTools } from "@/components/page"
import { WeekStrip } from "@/components/week-strip"
import { Button } from "@/components/ui/button"
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu"
import { useCollection } from "@/features/people/api"
import { ImportRecipe, RecipeCard } from "@/features/people/collection-page"
import { CollectionEntity } from "@/features/people/item-page"
import { COLLECTIONS } from "@/features/people/kinds"
import { cn } from "@/lib/utils"
import {
  GoalsButton,
  KCAL_COLOR,
  MACROS,
  MEALS,
  MealSection,
  num,
  today,
  useNutrition,
  type Day,
  type Goals,
  type MealKind,
} from "./food-page"
import { FoodCard, NewFood, useMyFoods } from "./my-foods"

export type FoodSearch = { tab?: "recipes"; date?: string; recipe?: string }

const tabs = [
  ["today", "Today"],
  ["recipes", "Recipes & foods"],
] as const

/** Food: what was eaten today, and the person's recipes and own foods, all of which can be logged. */
export function FoodPage() {
  const search = useSearch({ strict: false }) as FoodSearch
  const navigate = useNavigate()
  if (search.recipe) return <CollectionEntity key={search.recipe} id={search.recipe} />
  const tab = search.tab ?? "today"
  const go = (patch: FoodSearch) => navigate({ to: "/food", search: { ...search, ...patch } })
  return (
    <Page>
      <PageHeader title="Food" tabs={{ value: tab, options: tabs, onChange: (t) => go({ tab: t === "today" ? undefined : t }) }} />
      {tab === "today" && <Today date={search.date} onDate={(d) => go({ date: d === today() ? undefined : d })} />}
      {tab === "recipes" && <Recipes />}
    </Page>
  )
}

const nowMeal = (): MealKind => {
  const h = new Date().getHours()
  return h < 11 ? "breakfast" : h < 15 ? "lunch" : h < 18 ? "snack" : "dinner"
}

const iso = (d: Date) => format(d, "yyyy-MM-dd")

/** The day's food: what's left of the goals, the week at a glance, and each meal to add to. */
function Today({ date: raw, onDate }: { date?: string; onDate: (d: string) => void }) {
  const date = raw && /^\d{4}-\d{2}-\d{2}$/.test(raw) ? raw : today()
  const monday = startOfWeek(parseISO(date), { weekStartsOn: 1 })
  const sunday = iso(addDays(monday, 6))
  const { data: nutrition, isLoading } = useNutrition(sunday < today() ? sunday : today())
  const [adding, setAdding] = useState<MealKind | null>(null)
  const days = nutrition?.days ?? []
  const day = days.find((d) => d.date === date)
  const goals = nutrition?.goals ?? {}
  const meals = day?.meals ?? []
  useEffect(() => {
    if (adding) document.getElementById(`meal-${adding}`)?.scrollIntoView({ behavior: "smooth", block: "center" })
  }, [adding])
  return (
    <div>
      <PageTools>
        <WeekStrip
          monday={monday}
          date={date}
          onDate={onDate}
          mark={(d) => {
            const k = days.find((x) => x.date === d)?.totals.kcal ?? 0
            const g = goals.kcal
            return {
              share: g ? Math.min(1, k / g) : k > 0 ? 1 : 0,
              color: g && k > g ? "var(--status-critical)" : KCAL_COLOR,
              label: k ? `${Math.round(k)} kcal` : undefined,
            }
          }}
        />
      </PageTools>
      <PageActions>
        <GoalsButton goals={goals} />
        <Button size="sm" className="h-8" onClick={() => setAdding(date === today() ? nowMeal() : "lunch")}>
          <Plus className="size-3.5" /> Log<span className="max-sm:hidden"> food</span>
        </Button>
      </PageActions>
      {isLoading && !nutrition ? (
        <div className="mt-16 flex justify-center text-muted-foreground">
          <Loader2 className="size-5 animate-spin" />
        </div>
      ) : (
        <>
          <DayCard day={day} goals={goals} />
          <div className="mt-6 grid grid-cols-1 items-start gap-4 lg:grid-cols-2">
            {MEALS.map((m) => (
              <div key={m.kind} id={`meal-${m.kind}`} className="min-w-0">
                <MealSection
                  kind={m.kind}
                  label={m.label}
                  icon={m.icon}
                  color={m.color}
                  date={date}
                  meals={meals.filter((x) => x.meal === m.kind)}
                  open={adding === m.kind}
                  onOpen={(o) => setAdding(o ? m.kind : null)}
                />
              </div>
            ))}
          </div>
        </>
      )}
      {nutrition && <p className="mt-12 text-xs text-muted-foreground">Nutrients: {nutrition.attribution}</p>}
    </div>
  )
}

// The day in a line: what's left to eat as the one big number, what was eaten and burned said beside it, and the
// three macros against their goals.
function DayCard({ day, goals }: { day?: Day; goals: Goals }) {
  const kcal = day?.totals.kcal ?? 0
  const goal = goals.kcal
  const left = goal ? goal - kcal : null
  return (
    <section className="grid items-end gap-x-12 gap-y-6 lg:grid-cols-[minmax(0,1fr)_minmax(0,1.1fr)]">
      <div className="min-w-0">
        <div className="flex flex-wrap items-baseline gap-x-3.5 gap-y-1">
          <span
            className={cn(
              "font-serif text-[5.25rem] leading-[0.9] font-medium tracking-tight [font-variant-numeric:lining-nums] max-md:text-[3.5rem]",
              left != null && left < 0 && "text-rubric",
            )}
          >
            {left != null ? num(Math.abs(left)) : num(kcal)}
          </span>
          <span className="font-serif text-[24px] leading-none text-muted-foreground max-md:text-2xl">
            {left == null ? "kcal eaten" : left >= 0 ? "kcal left" : "kcal over"}
          </span>
        </div>
        <p className="mt-4 max-w-xl font-serif text-[20px] leading-[1.42] text-pretty text-ink-2 max-md:text-[18px]">
          {goal ? (
            <>
              <b className="font-medium text-foreground">{num(kcal)}</b> eaten of {num(goal)}.{" "}
            </>
          ) : (
            <>Set your goals to see what's left of the day. </>
          )}
          {day?.burned ? <>{num(day.burned)} burned.</> : null}
        </p>
      </div>
      <div className="flex flex-col gap-3.5 pb-1">
        {MACROS.map((m) => {
          const v = day?.totals[m.key] ?? 0
          const g = goals[m.key]
          // With no goal, the bar is the share of the day's calories that came from it.
          const share = g ? v / g : kcal > 0 ? (v * (m.key === "fat" ? 9 : 4)) / kcal : 0
          return (
            <div key={m.key}>
              <div className="flex items-baseline justify-between text-sm">
                <span className="font-medium">{m.label}</span>
                <span className="tabular-nums">
                  {num(v)}
                  <span className="text-muted-foreground">{g ? ` / ${num(g)} g` : ` g · ${Math.round(share * 100)}%`}</span>
                </span>
              </div>
              <div className="mt-1.5 h-1 overflow-hidden rounded-full bg-muted">
                <div
                  className="h-full rounded-full transition-[width]"
                  style={{ width: `${Math.min(100, share * 100)}%`, backgroundColor: m.color }}
                />
              </div>
            </div>
          )
        })}
      </div>
    </section>
  )
}

/** Your recipes and your own foods together: each can be logged, and a recipe's nutrients come from its ingredients. */
function Recipes() {
  const navigate = useNavigate()
  const [show, setShow] = useState<"all" | "recipes" | "foods">("all")
  const [adding, setAdding] = useState<"link" | "food" | null>(null)
  const { data: recipes = [], isLoading } = useCollection("recipe")
  const { data: mine } = useMyFoods()
  const foods = mine?.foods ?? []
  const newRecipe = useMutation({
    mutationFn: () =>
      unwrap(api.POST("/api/v1/entities", { body: { type: "recipe", title: "New recipe", properties: { status: "want_to_try" } } })),
    onSuccess: (r) => navigate({ to: "/food", search: { recipe: r.id } }),
    onError: (e) => toast.error(e.message),
  })
  const empty = !isLoading && mine && recipes.length === 0 && foods.length === 0
  return (
    <div>
      <PageTools>
        <FilterChips
          value={show}
          onChange={setShow}
          options={[
            { id: "all", label: "All", count: recipes.length + foods.length },
            { id: "recipes", label: "Recipes", count: recipes.length },
            { id: "foods", label: "Foods", count: foods.length },
          ]}
        />
      </PageTools>
      <PageActions>
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button size="sm" className="h-8">
              <Plus className="size-3.5" /> New
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            <DropdownMenuItem onSelect={() => newRecipe.mutate()} disabled={newRecipe.isPending}>
              <ChefHat /> Recipe
            </DropdownMenuItem>
            <DropdownMenuItem onSelect={() => setAdding("link")}>
              <Link2 /> Recipe from a link
            </DropdownMenuItem>
            <DropdownMenuItem onSelect={() => setAdding("food")}>
              <Apple /> Food, from its label
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </PageActions>
      {adding === "link" && (
        <div className="mb-5">
          <ImportRecipe onDone={(id) => (setAdding(null), navigate({ to: "/food", search: { recipe: id } }))} />
        </div>
      )}
      {adding === "food" && (
        <div className="mb-5 max-w-xl rounded-xl border p-4">
          <NewFood onDone={() => setAdding(null)} />
        </div>
      )}
      {empty ? (
        <p className="max-w-prose text-sm text-muted-foreground">
          Recipes you save and foods you eat often. Logging a meal looks here first.
        </p>
      ) : (
        <div className="grid grid-cols-[repeat(auto-fill,minmax(200px,1fr))] gap-5 max-sm:grid-cols-2 max-sm:gap-3">
          {show !== "foods" &&
            recipes.map((e) => {
              const p = e.properties as Record<string, unknown>
              const kcal = typeof p.kcal === "number" ? `${Math.round(p.kcal)} kcal a serving` : ""
              return (
                <RecipeCard
                  key={e.id}
                  e={e}
                  subtitle={[COLLECTIONS.recipe.subtitle(p, () => undefined), kcal].filter(Boolean).join(" · ")}
                />
              )
            })}
          {show !== "recipes" && foods.map((f) => <FoodCard key={f.id} food={f} />)}
        </div>
      )}
    </div>
  )
}
