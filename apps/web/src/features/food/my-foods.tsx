import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Apple, Loader2 } from "lucide-react"
import { useState } from "react"
import { toast } from "sonner"
import { api, unwrap, type EntitySummary } from "@/api/client"
import { Button } from "@/components/ui/button"
import { listAll } from "@/features/people/api"
import { cn } from "@/lib/utils"

type MyFood = { id: string; name: string; brand?: string; barcode?: string; serving?: string; per_serving: Record<string, number> }

const num = (v: number | undefined) => (v === undefined ? "–" : Math.round(v).toLocaleString())
const myFoodsKey = ["my-foods"] as const

const text = (v: unknown) => (typeof v === "string" && v !== "" ? v : undefined)

function myFood(e: EntitySummary): MyFood {
  const p = e.properties as Record<string, unknown>
  const per: Record<string, number> = {}
  for (const k of ["kcal", "protein", "carbs", "fat", "fiber", "sugar", "sat_fat", "sodium"])
    if (typeof p[k] === "number") per[k] = p[k] as number
  return { id: e.id, name: e.title, brand: text(p.brand), barcode: text(p.barcode), serving: text(p.serving), per_serving: per }
}

export const useMyFoods = () => useQuery({ queryKey: myFoodsKey, queryFn: async () => ({ foods: (await listAll("food")).map(myFood) }) })

/** One of the user's own foods as a card beside their recipes: its calories a serving. */
export function FoodCard({ food }: { food: MyFood }) {
  const per = food.per_serving ?? {}
  return (
    <div className="flex flex-col gap-2">
      <div
        className="flex aspect-[4/3] flex-col rounded-xl p-4"
        style={{ background: "color-mix(in oklab, var(--chart-4) 16%, var(--muted))" }}
      >
        <Apple className="size-6 text-foreground/40" />
        <div className="mt-auto text-2xl font-semibold tabular-nums">
          {num(per.kcal)} <span className="text-sm font-normal text-muted-foreground">kcal</span>
        </div>
        <div className="text-xs text-muted-foreground tabular-nums">
          P {num(per.protein)} · C {num(per.carbs)} · F {num(per.fat)}
        </div>
      </div>
      <div className="min-w-0">
        <div className="line-clamp-2 font-medium">{food.name}</div>
        <div className="truncate text-xs text-muted-foreground">
          {[food.brand, food.serving || "1 serving"].filter(Boolean).join(" · ")}
        </div>
      </div>
    </div>
  )
}

const FIELDS = [
  { key: "kcal", label: "Calories", unit: "kcal" },
  { key: "protein", label: "Protein", unit: "g" },
  { key: "carbs", label: "Carbs", unit: "g" },
  { key: "fat", label: "Fat", unit: "g" },
  { key: "sugar", label: "Sugar", unit: "g" },
  { key: "fiber", label: "Fiber", unit: "g" },
  { key: "sat_fat", label: "Saturated fat", unit: "g" },
  { key: "sodium", label: "Sodium", unit: "mg" },
] as const

/** A food from its label: per 100 g or per serving, with its barcode. */
export function NewFood({ barcode, onDone }: { barcode?: string; onDone: (id?: string) => void }) {
  const qc = useQueryClient()
  const [name, setName] = useState("")
  const [brand, setBrand] = useState("")
  const [code, setCode] = useState(barcode ?? "")
  const [serving, setServing] = useState("")
  const [grams, setGrams] = useState("")
  const [per, setPer] = useState<"100g" | "serving">("100g")
  const [vals, setVals] = useState<Record<string, string>>({})
  const hasCode = /^\d{8,14}$/.test(code.replace(/[\s-]/g, ""))
  const save = useMutation({
    mutationFn: async () => {
      const g = Number(grams.replace(",", "."))
      if (per === "100g" && !(g > 0)) throw new Error("Give the serving's weight in grams, to work out its values from 100 g")
      const props: Record<string, unknown> = {}
      if (brand.trim()) props.brand = brand.trim()
      if (hasCode) props.barcode = code.replace(/[\s-]/g, "")
      props.serving = serving.trim() || (g > 0 ? `${g} g` : "1 serving")
      if (g > 0) props.serving_grams = g
      for (const f of FIELDS) {
        const v = Number((vals[f.key] ?? "").replace(",", "."))
        if ((vals[f.key] ?? "").trim() !== "" && !Number.isNaN(v)) props[f.key] = Math.round((per === "100g" ? (v * g) / 100 : v) * 10) / 10
      }
      if (props.kcal === undefined) throw new Error("Give its calories")
      const e = await unwrap(api.POST("/api/v1/entities", { body: { type: "food", title: name.trim(), properties: props } }))
      return e
    },
    onSuccess: (e) => {
      qc.invalidateQueries({ queryKey: myFoodsKey })
      toast.success("Saved")
      onDone(e.id)
    },
    onError: (e) => toast.error(e.message),
  })
  const field = "h-9 w-full min-w-0 rounded-md border bg-transparent px-3 text-sm"
  return (
    <form
      className="mt-3 rounded-xl border p-4"
      onSubmit={(e) => {
        e.preventDefault()
        if (name.trim()) save.mutate()
      }}
    >
      <div className="grid grid-cols-2 gap-3 max-md:grid-cols-1">
        <label className="flex flex-col gap-1 text-xs text-muted-foreground">
          Name
          <input autoFocus className={field} value={name} onChange={(e) => setName(e.target.value)} placeholder="e.g. Oat drink, barista" />
        </label>
        <label className="flex flex-col gap-1 text-xs text-muted-foreground">
          Brand
          <input className={field} value={brand} onChange={(e) => setBrand(e.target.value)} />
        </label>
        <label className="flex flex-col gap-1 text-xs text-muted-foreground">
          Barcode
          <input
            inputMode="numeric"
            className={field}
            value={code}
            onChange={(e) => setCode(e.target.value)}
            placeholder="the digits under it"
          />
        </label>
        <div className="grid grid-cols-2 gap-2">
          <label className="flex flex-col gap-1 text-xs text-muted-foreground">
            A serving
            <input className={field} value={serving} onChange={(e) => setServing(e.target.value)} placeholder="1 glass" />
          </label>
          <label className="flex flex-col gap-1 text-xs text-muted-foreground">
            Its weight (g)
            <input inputMode="decimal" className={field} value={grams} onChange={(e) => setGrams(e.target.value.replace(/[^\d.,]/g, ""))} />
          </label>
        </div>
      </div>
      <div className="mt-4 flex items-center gap-2 text-xs text-muted-foreground">
        The label's values are
        {(["100g", "serving"] as const).map((p) => (
          <Button key={p} type="button" size="sm" variant={per === p ? "default" : "outline"} className="h-7" onClick={() => setPer(p)}>
            {p === "100g" ? "per 100 g" : "per serving"}
          </Button>
        ))}
      </div>
      <div className="mt-3 grid grid-cols-4 gap-2 max-md:grid-cols-2">
        {FIELDS.map((f) => (
          <label key={f.key} className="flex flex-col gap-1 text-xs text-muted-foreground">
            {f.label} ({f.unit})
            <input
              inputMode="decimal"
              className={cn(field, "text-right tabular-nums")}
              value={vals[f.key] ?? ""}
              onChange={(e) => setVals((v) => ({ ...v, [f.key]: e.target.value.replace(/[^\d.,]/g, "") }))}
            />
          </label>
        ))}
      </div>
      <Button size="sm" type="submit" className="mt-4" disabled={!name.trim() || save.isPending}>
        {save.isPending && <Loader2 className="size-3.5 animate-spin" />}
        Save
      </Button>
    </form>
  )
}
