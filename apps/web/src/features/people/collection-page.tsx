import { useMutation, useQueryClient } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import { Link2, Loader2, Star } from "lucide-react"
import { useState } from "react"
import { toast } from "sonner"
import { api, unwrap, type EntitySummary } from "@/api/client"
import { keys } from "@/api/hooks"
import { Button } from "@/components/ui/button"
import { tint } from "@/features/library/bits"
import { cn } from "@/lib/utils"
import { collectionQuery } from "./api"
import { COLLECTIONS } from "./kinds"

export function ImportRecipe({ onDone }: { onDone: (id: string) => void }) {
  const qc = useQueryClient()
  const [url, setUrl] = useState("")
  const run = useMutation({
    mutationFn: async () => {
      const link = url.trim()
      const saved = (await qc.fetchQuery(collectionQuery("recipe"))).find((r) => r.properties.source_url === link)
      if (saved) return { id: saved.id, duplicate: true }
      const recipe = await unwrap(api.POST("/api/v1/recipes/import", { body: { url: link } }))
      const makes = Number(/\d+(\.\d+)?/.exec(String(recipe.properties.servings ?? ""))?.[0])
      const res =
        makes > 0
          ? await unwrap(
              api.PATCH("/api/v1/entities/{id}", { params: { path: { id: recipe.id } }, body: { properties: { servings_count: makes } } }),
            )
          : recipe
      qc.setQueryData(keys.entity(res.id), res)
      return { id: res.id, duplicate: false }
    },
    onSuccess: (res) => {
      qc.invalidateQueries({ queryKey: ["library"] })
      if (res.duplicate) toast("You saved this recipe before")
      onDone(res.id)
    },
  })
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault()
        if (url.trim()) run.mutate()
      }}
      className="mt-5 flex items-center gap-2 rounded-xl border p-2"
    >
      <Link2 className="ml-1 size-4 shrink-0 text-muted-foreground" />
      <input
        autoFocus
        value={url}
        onChange={(e) => setUrl(e.target.value)}
        placeholder="Paste a link to a recipe"
        className="h-8 min-w-0 flex-1 bg-transparent text-sm outline-none"
      />
      <Button size="sm" className="h-8" disabled={!url.trim() || run.isPending}>
        {run.isPending && <Loader2 className="size-3.5 animate-spin" />}
        Save recipe
      </Button>
    </form>
  )
}

function RatingBadge({ rating }: { rating: unknown }) {
  if (typeof rating !== "number") return null
  return (
    <span className="flex items-center gap-1 text-xs text-muted-foreground tabular-nums">
      <Star className="size-3 fill-amber-400 text-amber-400" />
      {rating}
    </span>
  )
}

/** A recipe's photo, or a cover made from its name in the colour the name picks. */
export function RecipeCover({ image, title, className }: { image?: string; title: string; className?: string }) {
  const [failed, setFailed] = useState(false)
  if (image && !failed)
    return (
      <img
        src={image}
        alt=""
        loading="lazy"
        referrerPolicy="no-referrer"
        onError={() => setFailed(true)}
        className={cn("object-cover", className)}
      />
    )
  return (
    <div className={cn("@container", className)} style={{ background: tint(title) }}>
      <div className="flex size-full flex-col justify-between p-[7cqw] text-foreground/70">
        <COLLECTIONS.recipe.icon className="size-[13cqw] opacity-50" />
        <span className="line-clamp-3 font-serif text-[clamp(11px,9cqw,22px)] leading-tight font-semibold text-balance">{title}</span>
      </div>
    </div>
  )
}

export function RecipeCard({ e, subtitle }: { e: EntitySummary; subtitle: string }) {
  const p = e.properties as Record<string, unknown>
  const image = typeof p.image === "string" ? p.image : undefined
  return (
    <Link to="/food" search={{ recipe: e.id }} className="group flex flex-col gap-2">
      <div className="aspect-[4/3] overflow-hidden rounded-xl">
        <RecipeCover image={image} title={e.title} className="size-full transition-transform duration-300 group-hover:scale-[1.03]" />
      </div>
      <div className="min-w-0">
        <div className="flex items-start gap-2">
          <span className="line-clamp-2 flex-1 font-medium group-hover:underline">{e.title || "Untitled"}</span>
          <RatingBadge rating={p.rating} />
        </div>
        {subtitle && <div className="truncate text-xs text-muted-foreground">{subtitle}</div>}
      </div>
    </Link>
  )
}
