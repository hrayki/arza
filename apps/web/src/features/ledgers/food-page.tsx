import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Plus, Search } from "lucide-react"
import { useState } from "react"
import { toast } from "sonner"
import { api, unwrap, unwrapList } from "@/api/client"
import { Card, Page, PageHeader, PageTools, Stepper } from "@/components/page"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { fmtNumber, todayISO } from "@/lib/format"

function shiftDay(ymd: string, delta: number): string {
  const d = new Date(`${ymd}T00:00:00Z`)
  d.setUTCDate(d.getUTCDate() + delta)
  return d.toISOString().slice(0, 10)
}

export function FoodPage() {
  const qc = useQueryClient()
  const [tab, setTab] = useState<"day" | "recipes">("day")
  const [date, setDate] = useState(todayISO)
  const [mealName, setMealName] = useState("")
  const [kcal, setKcal] = useState("")
  const [protein, setProtein] = useState("")
  const [lookup, setLookup] = useState("")
  const [recipeURL, setRecipeURL] = useState("")

  const { data: day } = useQuery({
    queryKey: ["food-day", date],
    queryFn: () => unwrap(api.GET("/api/v1/food/day", { params: { query: { date } } })),
  })

  const { data: recipes = [] } = useQuery({
    queryKey: ["entities", "recipe"],
    enabled: tab === "recipes",
    queryFn: () => unwrapList(api.GET("/api/v1/entities", { params: { query: { type: "recipe", limit: 200 } } })),
  })

  const lookupQuery = useQuery({
    queryKey: ["food-lookup", lookup],
    enabled: lookup.trim().length >= 2,
    queryFn: () => unwrapList(api.GET("/api/v1/food/lookup", { params: { query: { q: lookup.trim() } } })),
  })

  const logMeal = useMutation({
    mutationFn: () =>
      unwrap(
        api.POST("/api/v1/entities", {
          body: {
            type: "meal",
            title: mealName.trim(),
            properties: {
              date,
              meal: "lunch",
              kcal: Number(kcal) || 0,
              protein: Number(protein) || 0,
            },
          },
        }),
      ),
    onSuccess: () => {
      setMealName("")
      setKcal("")
      setProtein("")
      toast.success("Meal logged")
      void qc.invalidateQueries({ queryKey: ["food-day", date] })
    },
  })

  const importRecipe = useMutation({
    mutationFn: () => unwrap(api.POST("/api/v1/recipes/import", { body: { url: recipeURL.trim() } })),
    onSuccess: (r) => {
      setRecipeURL("")
      toast.success(`Imported ${r.title}`)
      void qc.invalidateQueries({ queryKey: ["entities", "recipe"] })
    },
    onError: (err) => toast.error(err instanceof Error ? err.message : "Could not import recipe"),
  })

  const left = Math.max(0, (day?.calorie_target ?? 2000) - (day?.kcal ?? 0))

  return (
    <Page>
      <PageHeader
        title="Food"
        tabs={{
          value: tab,
          options: [
            ["day", "Today"],
            ["recipes", "Recipes"],
          ],
          onChange: setTab,
        }}
      />

      {tab === "day" ? (
        <>
          <PageTools
            left={<Stepper label={date} onPrev={() => setDate((d) => shiftDay(d, -1))} onNext={() => setDate((d) => shiftDay(d, 1))} />}
          />

          <div className="mb-6 grid gap-4 sm:grid-cols-3">
            <Card>
              <p className="text-xs text-muted-foreground">Calories left</p>
              <p className="mt-1 font-serif text-[40px] leading-none font-medium text-ochre tabular-nums">{fmtNumber(left, 0)}</p>
              <p className="mt-1 text-xs text-muted-foreground tabular-nums">
                {fmtNumber(day?.kcal, 0)} / {fmtNumber(day?.calorie_target, 0)} kcal
              </p>
            </Card>
            <Card>
              <p className="text-xs text-muted-foreground">Protein</p>
              <p className="mt-1 font-serif text-[40px] leading-none font-medium tabular-nums">{fmtNumber(day?.protein, 0)} g</p>
              <p className="mt-1 text-xs text-muted-foreground tabular-nums">Target {fmtNumber(day?.protein_target, 0)} g</p>
            </Card>
            <Card>
              <p className="text-xs text-muted-foreground">Carbs / Fat</p>
              <p className="mt-1 font-serif text-[24px] font-medium tabular-nums">
                {fmtNumber(day?.carbs, 0)} g · {fmtNumber(day?.fat, 0)} g
              </p>
            </Card>
          </div>

          <Card title="Log a meal" className="mb-6">
            <div className="mb-3 flex items-center gap-2">
              <Search className="size-4 text-muted-foreground" />
              <Input value={lookup} onChange={(e) => setLookup(e.target.value)} placeholder="Search USDA or saved foods..." />
            </div>
            {(lookupQuery.data?.length ?? 0) > 0 && (
              <div className="mb-4 max-h-48 divide-y overflow-y-auto rounded-md border">
                {lookupQuery.data!.map((f) => (
                  <button
                    key={`${f.source}:${f.id}`}
                    type="button"
                    onClick={() => {
                      setMealName(f.name)
                      setKcal(String(Math.round(f.kcal)))
                      setProtein(String(Math.round(f.protein)))
                      setLookup("")
                    }}
                    className="flex w-full items-center justify-between px-3 py-2 text-left text-sm hover:bg-accent"
                  >
                    <span className="truncate">{f.name}</span>
                    <span className="shrink-0 text-xs text-muted-foreground tabular-nums">
                      {fmtNumber(f.kcal, 0)} kcal · {fmtNumber(f.protein, 0)}g P
                    </span>
                  </button>
                ))}
              </div>
            )}
            <form
              onSubmit={(e) => {
                e.preventDefault()
                if (mealName.trim()) logMeal.mutate()
              }}
              className="flex flex-wrap items-center gap-2"
            >
              <Input value={mealName} onChange={(e) => setMealName(e.target.value)} placeholder="Meal name" className="min-w-44 flex-1" />
              <Input type="number" value={kcal} onChange={(e) => setKcal(e.target.value)} placeholder="kcal" className="w-24" />
              <Input type="number" value={protein} onChange={(e) => setProtein(e.target.value)} placeholder="protein g" className="w-28" />
              <Button type="submit" disabled={!mealName.trim() || logMeal.isPending}>
                <Plus className="size-4" />
                Log
              </Button>
            </form>
          </Card>

          <Card title="Meals">
            {(day?.meals?.length ?? 0) === 0 ? (
              <p className="text-sm text-muted-foreground">No meals logged on {date}.</p>
            ) : (
              <div className="divide-y">
                {day!.meals!.map((m) => (
                  <div key={m.id} className="flex items-center justify-between py-2.5 text-sm">
                    <span className="font-medium">{m.title}</span>
                    <span className="text-muted-foreground tabular-nums">
                      {fmtNumber(Number(m.properties?.kcal ?? 0), 0)} kcal · {fmtNumber(Number(m.properties?.protein ?? 0), 0)}g P
                    </span>
                  </div>
                ))}
              </div>
            )}
          </Card>
        </>
      ) : (
        <>
          <Card title="Import recipe from URL" className="mb-6">
            <form
              onSubmit={(e) => {
                e.preventDefault()
                if (recipeURL.trim()) importRecipe.mutate()
              }}
              className="flex items-center gap-2"
            >
              <Input value={recipeURL} onChange={(e) => setRecipeURL(e.target.value)} placeholder="https://..." className="flex-1" />
              <Button type="submit" disabled={!recipeURL.trim() || importRecipe.isPending}>
                Import
              </Button>
            </form>
          </Card>
          <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
            {recipes.map((r) => (
              <Card key={r.id}>
                <p className="font-serif text-[20px] font-medium">{r.title}</p>
                {typeof r.properties?.servings === "string" && <p className="text-xs text-muted-foreground">{r.properties.servings}</p>}
              </Card>
            ))}
          </div>
        </>
      )}
    </Page>
  )
}
