import { Check, Loader2, Plus, Search } from "lucide-react"
import { useEffect, useRef, useState } from "react"
import { toast } from "sonner"
import type { CatalogTitle } from "@/api/schema"
import { FilterChips } from "@/components/page"
import { Button } from "@/components/ui/button"
import { Dialog, DialogContent, DialogHeader, DialogTitle, dialogTop } from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { useOpenEntity } from "@/lib/open-entity"
import { cn } from "@/lib/utils"
import { useAddTitle, useCatalogSearch, useLibrary, type MediaKind } from "./api"
import { Attribution, Poster } from "./bits"
import { KINDS, MEDIA_KINDS } from "./kinds"
import { Unanswered } from "./unanswered"

const pause = 300
const shortest = 2

export function AddTitleDialog({ kind: asked, words = "", onClose }: { kind: MediaKind; words?: string; onClose: () => void }) {
  const [kind, setKind] = useState(asked)
  const [query, setQuery] = useState(words)
  const [searched, setSearched] = useState(words)
  const info = KINDS[kind]
  const { data: results = [], isFetching, error, refetch } = useCatalogSearch(searched, kind)
  const { data: kept = [] } = useLibrary(kind)
  const add = useAddTitle()
  const openEntity = useOpenEntity()
  const list = useRef<HTMLDivElement>(null)
  const articles = asked === "article"
  const enough = searched.trim().length >= shortest

  useEffect(() => {
    const t = setTimeout(() => setSearched(query), pause)
    return () => clearTimeout(t)
  }, [query])

  const go = (id: string) => {
    onClose()
    void openEntity(id)
  }

  const keep = (title: CatalogTitle) =>
    add.mutate(
      { kind, providerId: title.id },
      {
        onSuccess: ({ id, title }) => {
          onClose()
          toast.success(`Added “${title}”`, { action: { label: "Open", onClick: () => void openEntity(id) } })
        },
      },
    )

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent className={cn(dialogTop, "gap-0 p-0 sm:max-w-xl")}>
        <DialogHeader className="border-b p-4 pb-3">
          <DialogTitle>{articles ? "Save an article" : "Add to your library"}</DialogTitle>
          {!articles && (
            <div className="mt-1">
              <FilterChips
                label="What to look for"
                value={kind}
                onChange={setKind}
                options={MEDIA_KINDS.filter((k) => k !== "article").map((k) => ({ id: k, label: KINDS[k].label }))}
              />
            </div>
          )}
          <div className="relative mt-2">
            <Search className="absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground" />
            <Input
              autoFocus
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              onKeyDown={(e) => {
                if ((e.key !== "Enter" && e.key !== "ArrowDown") || e.nativeEvent.isComposing) return
                e.preventDefault()
                list.current?.querySelector("button")?.focus()
              }}
              aria-label={info.search}
              placeholder={info.search}
              className="px-9"
            />
            {isFetching && <Loader2 className="absolute top-1/2 right-3 size-4 -translate-y-1/2 animate-spin text-muted-foreground" />}
          </div>
        </DialogHeader>

        <div ref={list} className={cn("overflow-y-auto p-2", articles ? "min-h-32" : "h-[min(60vh,32rem)]")}>
          {!enough ? (
            <p className="p-4 text-sm text-muted-foreground">
              {articles
                ? "Paste the article's link; Arza reads its title, image and length."
                : `Type a title to search ${info.sourceName}.`}
            </p>
          ) : error ? (
            <Unanswered
              error={error}
              source={articles ? "That page" : info.sourceName}
              trying={isFetching}
              onAgain={() => void refetch()}
            />
          ) : results.length === 0 ? (
            <p className="p-4 text-sm text-muted-foreground">
              {isFetching
                ? "Looking…"
                : articles
                  ? "That isn't a link to a page."
                  : `${info.sourceName} knows no ${info.noun} by that name.`}
            </p>
          ) : (
            results.map((r) => (
              <Result
                key={r.id}
                title={r}
                kind={kind}
                had={kept.find((e) => e.metadata.provider_id === r.id)?.id}
                adding={add.isPending && add.variables.providerId === r.id}
                busy={add.isPending}
                onAdd={() => keep(r)}
                onOpen={go}
              />
            ))
          )}
        </div>
        <Attribution className="border-t px-4 py-2.5" source={info.source} kind={kind} />
      </DialogContent>
    </Dialog>
  )
}

function Result({
  title: r,
  kind,
  had,
  adding,
  busy,
  onAdd,
  onOpen,
}: {
  title: CatalogTitle
  kind: MediaKind
  had?: string
  adding: boolean
  busy: boolean
  onAdd: () => void
  onOpen: (id: string) => void
}) {
  const series = r.series && [r.series.name, r.series.position && `#${r.series.position}`].filter(Boolean).join(" ")
  const about = [r.byline, r.subtitle, series].filter(Boolean).join(" · ")
  return (
    <div className="flex gap-3 rounded-md p-2 hover:bg-accent/50">
      <Poster src={r.image} title={r.title} kind={kind} className="w-12 shrink-0" />
      <div className="min-w-0 flex-1">
        <p className="line-clamp-2 text-[15px] leading-5 font-medium">
          {r.title}
          {r.year && <span className="ml-2 text-[13px] font-normal text-muted-foreground">{r.year}</span>}
        </p>
        {about && <p className="mt-0.5 truncate text-[13px] text-muted-foreground">{about}</p>}
        {r.overview && <p className="mt-0.5 line-clamp-2 text-[13px] text-muted-foreground">{r.overview}</p>}
      </div>
      <div className="flex shrink-0 items-center">
        {had ? (
          <Button size="sm" variant="ghost" onClick={() => onOpen(had)} aria-label={`Open ${r.title}, already in your library`}>
            <Check className="size-3.5" /> In your library
          </Button>
        ) : (
          <Button size="sm" variant="outline" disabled={busy} onClick={onAdd} aria-label={`Add ${r.title}`}>
            {adding ? <Loader2 className="size-3.5 animate-spin" /> : <Plus className="size-3.5" />}
            Add
          </Button>
        )}
      </div>
    </div>
  )
}
