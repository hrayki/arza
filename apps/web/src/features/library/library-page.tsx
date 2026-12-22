import { Link, useNavigate } from "@tanstack/react-router"
import { Layers, Library, Plus } from "lucide-react"
import { useMemo, useState } from "react"
import { FilterChips, Page, PageHeader, PageTools } from "@/components/page"
import type { TitleStatus } from "@/api/schema"
import { mediaDoors, type PagePath } from "@/components/places"
import { Teach } from "@/components/teach"
import { Button } from "@/components/ui/button"
import { Select } from "@/components/ui/select"
import { cn } from "@/lib/utils"
import { AddTitleDialog } from "./add-title-dialog"
import { statusesFor, useLibraries, type MediaKind } from "./api"
import { Attribution } from "./bits"
import { CollectionSkeleton, CollectionView } from "./collection-view"
import { kindInfo, type StatusOption } from "./kinds"
import { useSeriesList } from "./series-api"
import { CreateSeriesDialog } from "./series-page"
import { buildShelf, seriesOnShelf, type Sort } from "./shelf"
import { UpNext } from "./up-next"

const sorts: { id: Sort; label: string }[] = [
  { id: "added", label: "Recently added" },
  { id: "title", label: "Title" },
  { id: "year", label: "Year" },
]

function stored<T extends string>(key: string, fallback: T, allowed: readonly T[]): T {
  try {
    const v = localStorage.getItem(key) as T | null
    return v && allowed.includes(v) ? v : fallback
  } catch {
    return fallback
  }
}

function remember(key: string, value: string) {
  try {
    localStorage.setItem(key, value)
  } catch {
    /* storage unavailable */
  }
}

const teach: Record<MediaKind, { body: string }> = {
  movie: {
    body: "The movies you've seen and the ones you want to.",
  },
  show: {
    body: "The shows you watch, episode by episode.",
  },
  book: {
    body: "What you've read, what you're reading and what's next.",
  },
  game: {
    body: "The games you've played and the ones you want to.",
  },
  podcast: {
    body: "The podcasts you follow, and the episodes you've heard.",
  },
  article: {
    body: "Articles to read later. Arza keeps a clean copy, even if the page changes or goes away.",
  },
}

const mixedStatuses: StatusOption[] = [
  { id: "want", label: "Want" },
  { id: "in_progress", label: "In progress" },
  { id: "done", label: "Done" },
  { id: "dropped", label: "Stopped" },
]

/** A list of the library: one kind of title, or every kind kept as media together. Those kinds share one page: its
 * title shows them all, and a tab shows each. */
export function LibraryPage({ kinds }: { kinds: readonly MediaKind[] }) {
  const { data: items, isLoading } = useLibraries(kinds)
  const navigate = useNavigate()
  const mixed = kinds.length > 1
  const kind = kinds[0]
  const sortKey = `arza.library.${mixed ? "all" : kind}.sort`
  const [sort, setSort] = useState<Sort>(() => stored(sortKey, "added", ["added", "title", "year"]))
  const [status, setStatus] = useState<TitleStatus | "all">("all")
  const [adding, setAdding] = useState(false)
  const [creatingSeries, setCreatingSeries] = useState(false)
  const info = kindInfo(kind)
  const media = kind !== "article"
  const { data: seriesList = [], isLoading: seriesLoading } = useSeriesList(mixed || kind === "article" ? undefined : kind, media)
  const loading = isLoading || seriesLoading
  const series = useMemo(() => (media ? seriesList : []), [media, seriesList])
  const shelf = useMemo(() => buildShelf(items, series, status, sort), [items, series, status, sort])
  const stripSeries = useMemo(() => {
    const carded = seriesOnShelf(series, items)
    return series.filter((s) => !carded.has(s.series.id))
  }, [series, items])

  const counts = useMemo(() => {
    const c: Partial<Record<TitleStatus, number>> = {}
    for (const { properties } of items) if (properties.status) c[properties.status] = (c[properties.status] ?? 0) + 1
    return c
  }, [items])

  const noun = mixed ? "" : info.noun
  const sortOptions = sorts.map((s) => ({ value: s.id, label: s.label }))
  const pickSort = (v: Sort) => {
    setSort(v)
    remember(sortKey, v)
  }
  const sources = mixed ? [...new Map(items.map((it) => [kindInfo(it.type).source + it.type, it.type])).values()] : [kind]

  return (
    <Page>
      <PageHeader
        title={
          !media ? (
            info.plural
          ) : mixed ? (
            "Media"
          ) : (
            <Link to="/library" className="text-muted-foreground hover:text-foreground">
              Media
            </Link>
          )
        }
        repeats
        count={media || !items.length ? undefined : items.length}
        tabs={
          media
            ? {
                value: mixed ? undefined : info.path,
                onChange: (to: PagePath) => navigate({ to }),
                options: mediaDoors.map((d) => [d.to, d.label] as const),
              }
            : undefined
        }
        actions={
          <>
            {media && (
              <Button
                size="sm"
                variant="outline"
                className="h-8 max-sm:w-8 max-sm:px-0"
                onClick={() => setCreatingSeries(true)}
                aria-label="New series"
              >
                <Layers className="size-3.5" />
                <span className="max-sm:hidden">New series</span>
              </Button>
            )}
            <Button
              size="sm"
              className="h-8 max-sm:w-8 max-sm:px-0"
              onClick={() => setAdding(true)}
              aria-label={noun ? `Add ${noun}` : "Add"}
            >
              <Plus className="size-3.5" />
              <span className="max-sm:hidden">{noun ? `Add ${noun}` : "Add"}</span>
            </Button>
          </>
        }
      />
      <PageTools
        className={cn(items.length === 0 && "hidden")}
        right={<Select value={sort} onChange={(v) => v && pickSort(v)} size="sm" align="end" aria-label="Sort" options={sortOptions} />}
      >
        <FilterChips
          value={status}
          onChange={setStatus}
          options={[
            { id: "all" as const, label: "All", count: items.length },
            ...(mixed ? mixedStatuses : statusesFor(kind)).map((x) => ({ id: x.id, label: x.label, count: counts[x.id] ?? 0 })),
          ].filter((o) => o.id === "all" || o.count > 0)}
        />
      </PageTools>

      {media && !loading && <UpNext kind={mixed ? undefined : kind} />}

      {stripSeries.length > 0 && (
        <section className="mt-6">
          <h2 className="mb-2 text-sm font-semibold">Series</h2>
          <div className="flex flex-wrap gap-2">
            {stripSeries.map((s) => (
              <Link
                key={s.series.id}
                to="/library/series/$id"
                params={{ id: s.series.id }}
                className="inline-flex items-center gap-2 rounded-xl border bg-card px-3 py-1.5 text-sm hover:bg-accent"
              >
                <Layers className="size-3.5 text-muted-foreground" />
                <span className="font-medium">{s.series.title}</span>
                <span className="text-xs text-muted-foreground tabular-nums">
                  {s.done}/{s.total}
                </span>
              </Link>
            ))}
          </div>
        </section>
      )}

      <div className="mt-6">
        {loading ? (
          <CollectionSkeleton kind={kind} />
        ) : items.length === 0 ? (
          mixed ? (
            <Teach
              icon={Library}
              title="Nothing here yet"
              actions={
                <Button size="sm" variant="outline" onClick={() => setAdding(true)}>
                  <Plus className="size-3.5" /> {noun ? `Add ${noun}` : "Add"}
                </Button>
              }
            >
              The movies, shows, books, games and podcasts you keep track of.
            </Teach>
          ) : (
            <Teach
              icon={info.icon}
              title={`No ${info.plural.toLowerCase()} yet`}
              actions={
                <Button size="sm" variant="outline" onClick={() => setAdding(true)}>
                  <Plus className="size-3.5" /> {noun ? `Add ${noun}` : "Add"}
                </Button>
              }
            >
              {teach[kind].body}
            </Teach>
          )
        ) : shelf.length === 0 ? (
          <p className="text-sm text-muted-foreground">Nothing with this status.</p>
        ) : (
          <CollectionView entries={shelf} filtered={status !== "all"} />
        )}
      </div>

      {sources.map((k, i) => (
        <Attribution key={k} className={i === 0 ? "mt-10" : "mt-1 text-xs text-muted-foreground"} source={kindInfo(k).source} kind={k} />
      ))}
      <AddTitleDialog open={adding} onOpenChange={setAdding} initialKind={kind} />
      {media && (
        <CreateSeriesDialog
          open={creatingSeries}
          onOpenChange={setCreatingSeries}
          defaultKind={mixed ? "book" : kind}
          onCreated={(id) => navigate({ to: "/library/series/$id", params: { id } })}
        />
      )}
    </Page>
  )
}

const everything = ["movie", "show", "book", "game", "podcast"] as const

export const MediaPage = () => <LibraryPage key="all" kinds={everything} />
export const MoviesPage = () => <LibraryPage key="movie" kinds={["movie"]} />
export const ShowsPage = () => <LibraryPage key="show" kinds={["show"]} />
export const BooksPage = () => <LibraryPage key="book" kinds={["book"]} />
export const GamesPage = () => <LibraryPage key="game" kinds={["game"]} />
export const PodcastsPage = () => <LibraryPage key="podcast" kinds={["podcast"]} />
export const ArticlesPage = () => <LibraryPage key="article" kinds={["article"]} />
