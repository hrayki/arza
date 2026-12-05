import { useNavigate } from "@tanstack/react-router"
import { Check, Loader2, Plus, Search } from "lucide-react"
import { useEffect, useState } from "react"
import { toast } from "sonner"
import { Dialog, DialogContent, DialogHeader, DialogTitle, dialogTop } from "@/components/ui/dialog"
import { cn } from "@/lib/utils"
import { useAddTitle, useCatalogSearch, useLibrary, type MediaKind } from "./api"
import { KINDS, MEDIA_KINDS } from "./kinds"
import { Attribution, Poster } from "./bits"

export function AddTitleDialog({
  open,
  onOpenChange,
  initialKind = "movie",
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  initialKind?: MediaKind
}) {
  const [kind, setKind] = useState<MediaKind>(initialKind)
  const [query, setQuery] = useState("")
  const info = KINDS[kind]
  const [debounced, setDebounced] = useState("")
  const { data: results = [], isFetching, error } = useCatalogSearch(debounced, kind)
  const { data: kept = [] } = useLibrary(kind)
  const inLibrary = (id: string) => kept.find((e) => (e.metadata as Record<string, unknown> | undefined)?.provider_id === id)?.id
  const add = useAddTitle()
  const [adding, setAdding] = useState<string | null>(null)
  const navigate = useNavigate()
  const articles = initialKind === "article"
  const kinds = articles ? [] : MEDIA_KINDS.filter((k) => k !== "article")

  useEffect(() => {
    const t = setTimeout(() => setDebounced(query), 300)
    return () => clearTimeout(t)
  }, [query])
  useEffect(() => {
    if (open) setKind(initialKind)
    else setQuery("")
  }, [open, initialKind])

  const open_ = (id: string) => {
    onOpenChange(false)
    navigate({ to: "/library/$id", params: { id } })
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className={cn(dialogTop, "gap-0 p-0 sm:max-w-xl")}>
        <DialogHeader className="border-b p-4 pb-3">
          <DialogTitle className="text-base">{articles ? "Save an article" : "Add to your library"}</DialogTitle>
          <div className="mt-2 flex flex-wrap gap-1 empty:hidden">
            {kinds.map((k) => {
              const K = KINDS[k]
              return (
                <button
                  key={k}
                  onClick={() => setKind(k)}
                  className={cn(
                    "flex items-center gap-1.5 rounded-md border px-2 py-1 text-xs",
                    kind === k ? "border-foreground bg-accent font-medium" : "text-muted-foreground hover:text-foreground",
                  )}
                >
                  <K.icon className="size-3.5" />
                  {K.label}
                </button>
              )
            })}
          </div>
          <div className="mt-2 flex items-center gap-2">
            <div className="relative flex-1">
              <Search className="absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 opacity-50" />
              <input
                autoFocus
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                aria-label={info.search}
                placeholder={info.search}
                className="h-8 w-full rounded-md border bg-transparent pr-8 pl-8 text-sm outline-none focus:ring-1 focus:ring-ring"
              />
              {isFetching && <Loader2 className="absolute top-1/2 right-2.5 size-3.5 -translate-y-1/2 animate-spin opacity-50" />}
            </div>
          </div>
        </DialogHeader>

        <div className={cn("overflow-y-auto p-2", articles ? "min-h-32" : "h-[min(60vh,32rem)]")}>
          {error && <p className="p-4 text-sm text-destructive">{error.message}</p>}
          {!error && debounced.trim().length < 2 && (
            <p className="p-4 text-sm text-muted-foreground">
              {kind === "article"
                ? "Paste the article's link; Arza reads its title, image and length."
                : `Type a title to search ${info.sourceName}.`}
            </p>
          )}
          {!error && debounced.trim().length >= 2 && !isFetching && results.length === 0 && (
            <p className="p-4 text-sm text-muted-foreground">No matches.</p>
          )}
          {results.map((r) => {
            const had = inLibrary(r.id)
            return (
              <div key={r.id} className="flex gap-3 rounded-md p-2 hover:bg-accent/50">
                <Poster src={r.image} title={r.title} kind={kind} className="w-12 shrink-0" />
                <div className="min-w-0 flex-1">
                  <div className="flex items-baseline gap-2">
                    <span className="truncate font-medium">{r.title}</span>
                    {r.year && <span className="shrink-0 text-xs text-muted-foreground">{r.year}</span>}
                  </div>
                  {(r.byline || r.subtitle || r.series) && (
                    <p className="truncate text-xs text-muted-foreground">
                      {[
                        r.byline,
                        r.subtitle,
                        r.series && [r.series.name, r.series.position && `#${r.series.position}`].filter(Boolean).join(" "),
                      ]
                        .filter(Boolean)
                        .join(" · ")}
                    </p>
                  )}
                  {r.overview && <p className="mt-0.5 line-clamp-2 text-xs text-muted-foreground">{r.overview}</p>}
                </div>
                <div className="flex shrink-0 items-center">
                  {had ? (
                    <button
                      onClick={() => open_(had)}
                      className="flex items-center gap-1 rounded-md px-2 py-1 text-xs text-muted-foreground hover:bg-background hover:text-foreground"
                    >
                      <Check className="size-3.5" /> In library
                    </button>
                  ) : (
                    <button
                      disabled={adding !== null}
                      onClick={async () => {
                        setAdding(r.id)
                        try {
                          const e = await add.mutateAsync({ kind, providerId: r.id })
                          toast.success(`Added “${e.title}”`)
                          open_(e.id)
                        } catch (err) {
                          toast.error(err instanceof Error ? err.message : "Could not add")
                        } finally {
                          setAdding(null)
                        }
                      }}
                      className="flex items-center gap-1 rounded-md border px-2 py-1 text-xs hover:bg-background disabled:opacity-50"
                    >
                      {adding === r.id ? <Loader2 className="size-3.5 animate-spin" /> : <Plus className="size-3.5" />}
                      Add
                    </button>
                  )}
                </div>
              </div>
            )
          })}
        </div>
        <Attribution className="border-t px-4 py-2.5" source={info.source} kind={kind} />
      </DialogContent>
    </Dialog>
  )
}
