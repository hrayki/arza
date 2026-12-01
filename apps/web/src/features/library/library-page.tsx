import { Link, useNavigate } from "@tanstack/react-router"
import { Check, Layers, Library, Plus } from "lucide-react"
import { useMemo, useState } from "react"
import { toast } from "sonner"
import { FilterChips, Page, PageHeader, PageTools } from "@/components/page"
import { mediaDoors } from "@/components/places"
import { Teach } from "@/components/teach"
import { Button } from "@/components/ui/button"
import { Select } from "@/components/ui/select"
import { cn } from "@/lib/utils"
import { AddTitleDialog } from "./add-title-dialog"
import { mediaMeta, statusesFor, useLibraries, useLogViewings, useUpNext, type LibraryItem, type MediaKind } from "./api"
import { Attribution, Poster, Progress } from "./bits"
import { CollectionSkeleton, CollectionView } from "./collection-view"
import { kindInfo } from "./kinds"
import { useSeriesList, type SeriesKind } from "./series-api"
import { CreateSeriesDialog } from "./series-page"

type Sort = "added" | "title" | "year"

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

const num = (v: unknown) => (typeof v === "number" ? v : -1)

function sortItems(items: LibraryItem[], sort: Sort) {
  const out = [...items]
  const m = (it: LibraryItem, k: string) => ((it.metadata ?? {}) as Record<string, unknown>)[k]
  switch (sort) {
    case "title":
      return out.sort((a, b) => a.title.localeCompare(b.title, undefined, { numeric: true }))
    case "year":
      return out.sort((a, b) => num(m(b, "year")) - num(m(a, "year")))
    default:
      return out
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

const mixedStatuses = [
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
  const [status, setStatus] = useState<string>("all")
  const [adding, setAdding] = useState(false)
  const [creatingSeries, setCreatingSeries] = useState(false)
  const info = kindInfo(kind)
  const media = kind !== "article"
  const { data: seriesList = [] } = useSeriesList(mixed || !media ? undefined : (kind as SeriesKind), media)

  const collapsedSeries = useMemo(
    () => (media && status === "all" ? seriesList.filter((s) => s.collapse && s.items.length > 0) : []),
    [media, seriesList, status],
  )
  const collapsedIds = useMemo(() => {
    const ids = new Set<string>()
    for (const s of collapsedSeries) {
      for (const entry of s.items) ids.add(entry.item.id)
    }
    return ids
  }, [collapsedSeries])
  const stripSeries = useMemo(() => (media ? seriesList.filter((s) => !s.collapse || s.items.length === 0) : []), [media, seriesList])

  const shown = useMemo(() => {
    const filtered =
      status === "all"
        ? items.filter((it) => !collapsedIds.has(it.id))
        : items.filter((it) => (it.properties as Record<string, unknown>).status === status)
    return sortItems(filtered, sort)
  }, [items, status, sort, collapsedIds])

  const counts = useMemo(() => {
    const c: Record<string, number> = {}
    for (const it of items) {
      const s = String((it.properties as Record<string, unknown>).status ?? "")
      c[s] = (c[s] ?? 0) + 1
    }
    return c
  }, [items])

  const noun = mixed ? "" : info.noun
  const sortOptions = sorts.map((s) => ({ value: s.id, label: s.label }))
  const pickSort = (v: Sort) => {
    setSort(v)
    remember(sortKey, v)
  }
  const sources = mixed ? [...new Map(items.map((it) => [kindInfo(it.type).source + it.type, it.type as MediaKind])).values()] : [kind]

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
                value: mixed ? "" : info.path,
                onChange: (to: string) => navigate({ to }),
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
        right={<Select value={sort} onChange={(v) => pickSort(v as Sort)} size="sm" align="end" aria-label="Sort" options={sortOptions} />}
      >
        <FilterChips
          value={status}
          onChange={setStatus}
          options={[
            { id: "all", label: "All", count: items.length },
            ...(mixed ? mixedStatuses : statusesFor(kind)).map((x) => ({ id: x.id, label: x.label, count: counts[x.id] ?? 0 })),
          ].filter((o) => o.id === "all" || o.count > 0)}
        />
      </PageTools>

      {(mixed || kind === "show" || kind === "podcast") && (
        <UpNext kind={mixed ? undefined : kind === "show" || kind === "podcast" ? kind : undefined} />
      )}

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
        {isLoading ? (
          <CollectionSkeleton kind={kind} />
        ) : items.length === 0 && collapsedSeries.length === 0 ? (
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
        ) : shown.length === 0 && collapsedSeries.length === 0 ? (
          <p className="text-sm text-muted-foreground">Nothing with this status.</p>
        ) : (
          <CollectionView items={shown} collapsedSeries={collapsedSeries} />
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
          defaultKind={mixed ? "book" : (kind as SeriesKind)}
          onCreated={(id) => navigate({ to: "/library/series/$id", params: { id } })}
        />
      )}
    </Page>
  )
}

function UpNext({ kind }: { kind?: "show" | "podcast" }) {
  const { data = [] } = useUpNext()
  const log = useLogViewings()
  const rows = kind ? data.filter((u) => u.item.type === kind) : data
  if (!rows.length) return null
  return (
    <section className="mt-6">
      <h2 className="mb-2 text-sm font-semibold">Up next</h2>
      <div className="flex gap-3 overflow-x-auto pb-2">
        {rows.map((u) => {
          const ep = u.next_episode
          const season = Number((ep.properties as Record<string, unknown>)?.season ?? 0)
          const num = Number((ep.properties as Record<string, unknown>)?.number ?? 0)
          const epLabel = u.item.type === "show" && season > 0 ? `S${season}E${num} · ${ep.title}` : ep.title
          return (
            <div key={u.item.id} className="flex w-72 shrink-0 gap-3 rounded-xl border p-2.5">
              <Link to="/library/$id" params={{ id: u.item.id }} className="w-14 shrink-0">
                <Poster src={mediaMeta(u.item, "thumb")} title={u.item.title} kind={u.item.type} />
              </Link>
              <div className="flex min-w-0 flex-1 flex-col">
                <Link to="/library/$id" params={{ id: u.item.id }} className="truncate text-sm font-medium hover:underline">
                  {u.item.title}
                </Link>
                <div className="truncate text-xs text-muted-foreground">{epLabel}</div>
                <Progress done={u.watched} total={u.total} className="mt-auto" />
              </div>
              <button
                title={u.item.type === "podcast" ? "Mark listened" : "Mark watched today"}
                aria-label={`Mark ${ep.title} done`}
                disabled={log.isPending}
                onClick={() =>
                  log.mutate(
                    { ids: [ep.id] },
                    { onSuccess: () => toast.success(u.item.type === "podcast" ? `Listened: ${ep.title}` : `Watched S${season}E${num}`) },
                  )
                }
                className="flex size-8 shrink-0 items-center justify-center self-center rounded-full border hover:bg-accent"
              >
                <Check className="size-4" />
              </button>
            </div>
          )
        })}
      </div>
    </section>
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
