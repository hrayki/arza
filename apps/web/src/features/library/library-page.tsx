import { useNavigate } from "@tanstack/react-router"
import { Layers, Library, Plus } from "lucide-react"
import { useMemo, useState } from "react"
import type { TitleStatus } from "@/api/schema"
import type { PageAct } from "@/components/page-acts"
import { FilterChips, Page, PageHeader, PageTools, SectionTitle, SortBy } from "@/components/page"
import { mediaDoors, type PagePath } from "@/components/places"
import { Teach } from "@/components/teach"
import { Button } from "@/components/ui/button"
import { useKeptScroll } from "@/lib/kept-scroll"
import { oneOf, stored } from "@/lib/stored"
import { plural } from "@/lib/utils"
import { AddTitleDialog } from "./add-title-dialog"
import { statusesFor, useLibraries, type LibraryItem } from "./api"
import { Attribution } from "./bits"
import { CreateSeriesDialog } from "./create-series"
import { kindInfo, MEDIA_KINDS, type MediaKind, type StatusOption } from "./kinds"
import { useSeriesList } from "./series-api"
import { allSeries, buildShelf, byYearFinished, type ShelfEntry, type Sort } from "./shelf"
import { Shelf, ShelfSkeleton } from "./shelf-cards"
import { UpNext } from "./up-next"

type OnShelf = Exclude<MediaKind, "article">

const sortOrders = ["added", "title", "year"] as const
const doneOrders = ["finished", ...sortOrders] as const

const sortOf = Object.fromEntries(
  ["all", ...MEDIA_KINDS].map((kind) => [kind, stored(`arza.library.${kind}.sort`, oneOf(sortOrders, "added"))]),
)
const doneSort = stored("arza.library.done.sort", oneOf(doneOrders, "finished"))

const sorts: { value: Sort; label: string }[] = [
  { value: "added", label: "Recently added" },
  { value: "title", label: "Title" },
  { value: "year", label: "Year" },
]

const teach: Record<OnShelf, string> = {
  movie: "The movies you've seen and the ones you want to.",
  show: "The shows you watch, episode by episode.",
  book: "What you've read, what you're reading and what's next.",
  game: "The games you've played and the ones you want to.",
  podcast: "The podcasts you follow, and the episodes you've heard.",
}

const mixedStatuses: StatusOption[] = [
  { id: "want", label: "Want" },
  { id: "in_progress", label: "In progress" },
  { id: "done", label: "Done" },
  { id: "dropped", label: "Stopped" },
]

type View = "all" | TitleStatus | "series"

function LibraryPage({ kinds }: { kinds: readonly OnShelf[] }) {
  const { data: items, isLoading } = useLibraries(kinds)
  const navigate = useNavigate()
  const scroller = useKeptScroll()
  const kind = kinds.length === 1 ? kinds[0] : undefined
  const { data: series = [], isLoading: seriesLoading } = useSeriesList(kind)
  const [view, setView] = useState<View>("all")
  const [adding, setAdding] = useState(false)
  const [creatingSeries, setCreatingSeries] = useState(false)
  const info = kind && kindInfo(kind)
  const loading = isLoading || seriesLoading

  const counts = useMemo(() => {
    const c: Partial<Record<TitleStatus, number>> = {}
    for (const { properties } of items) if (properties.status) c[properties.status] = (c[properties.status] ?? 0) + 1
    return c
  }, [items])
  const chips = [
    { id: "all" as const, label: "All", count: items.length },
    ...(kind ? statusesFor(kind) : mixedStatuses).map(({ id, label }) => ({ id, label, count: counts[id] ?? 0 })),
    { id: "series" as const, label: "Series", count: series.length },
  ].filter((o) => o.id === "all" || o.count > 0)
  const shown = chips.some((c) => c.id === view) ? view : "all"

  const add = `Add ${info ? info.noun : "a title"}`
  const title: PageAct = {
    key: "title",
    label: info ? add : "Add",
    icon: info?.icon ?? Plus,
    color: "var(--indigo)",
    run: () => setAdding(true),
  }
  const sources = kind ? [kind] : [...new Map(items.map((it) => [kindInfo(it.type).source + it.type, it.type])).values()]

  return (
    <Page scroller={scroller}>
      <PageHeader
        title="Media"
        repeats
        tabs={{
          value: info?.path ?? "/library",
          onChange: (to: PagePath) => void navigate({ to }),
          options: [["/library", "All"], ...mediaDoors.map((d) => [d.to, d.label] as const)],
        }}
        acts={[
          title,
          { key: "series", label: "New series", icon: Layers, color: "var(--indigo)", run: () => setCreatingSeries(true), placed: true },
        ]}
      />
      {loading ? (
        <ShelfSkeleton kind={kind} />
      ) : items.length === 0 ? (
        <Teach
          icon={info?.icon ?? Library}
          title={info ? `No ${info.plural.toLowerCase()} yet` : "Nothing here yet"}
          act={{ ...title, label: add }}
        >
          {kind ? teach[kind] : "The movies, shows, books, games and podcasts you keep track of."}
        </Teach>
      ) : (
        <>
          <UpNext kind={kind} />
          <OnTheShelf
            view={shown}
            chips={<FilterChips value={shown} onChange={setView} options={chips} />}
            items={items}
            series={series}
            kind={kind}
            order={sortOf[kind ?? "all"]}
            onNewSeries={() => setCreatingSeries(true)}
          />
          {sources.map((k, i) => (
            <Attribution key={k} className={i === 0 ? "mt-10" : "mt-1"} source={kindInfo(k).source} kind={k} />
          ))}
        </>
      )}
      {adding && <AddTitleDialog onClose={() => setAdding(false)} kind={kind ?? "movie"} />}
      {creatingSeries && (
        <CreateSeriesDialog
          onClose={() => setCreatingSeries(false)}
          defaultKind={kind ?? "book"}
          onCreated={(id) => void navigate({ to: "/library/series/$id", params: { id } })}
        />
      )}
    </Page>
  )
}

function OnTheShelf({
  view,
  chips,
  items,
  series,
  kind,
  order,
  onNewSeries,
}: {
  view: View
  chips: React.ReactNode
  items: LibraryItem[]
  series: Parameters<typeof allSeries>[0]
  kind?: MediaKind
  order: (typeof sortOf)[string]
  onNewSeries: () => void
}) {
  const sort = order.use()
  const sortDone = doneSort.use()
  const sorting = view === "done" ? sortDone : sort
  const byYear = view === "done" && sorting === "finished"

  const { entries, sections } = useMemo((): { entries: ShelfEntry[]; sections?: React.ComponentProps<typeof Shelf>["sections"] } => {
    if (view === "series") return { entries: allSeries(series, items, sort).map((s) => ({ type: "series", series: s })) }
    if (sorting !== "finished") return { entries: buildShelf(items, series, view, sorting) }
    const years = byYearFinished(items)
    return {
      entries: years.flatMap((y) => y.items.map((item) => ({ type: "title" as const, item }))),
      sections: years.map(({ year, items: on }) => ({
        key: year || "undated",
        heading: (
          <SectionTitle note={howMany(on)} className="mb-0 pt-3">
            {year || "Some other time"}
          </SectionTitle>
        ),
        count: on.length,
      })),
    }
  }, [view, sort, sorting, items, series])

  return (
    <>
      <PageTools
        right={
          view === "series" ? (
            <Button size="sm" variant="outline" className="max-md:hidden" onClick={onNewSeries}>
              <Plus className="size-3.5" /> New series
            </Button>
          ) : view === "done" ? (
            <SortBy value={sortDone} onChange={doneSort.set} options={[{ value: "finished", label: "Day finished" }, ...sorts]} />
          ) : (
            <SortBy value={sort} onChange={order.set} options={sorts} />
          )
        }
      >
        {chips}
      </PageTools>
      <Shelf key={view} kind={kind} entries={entries} sections={sections} finished={byYear} />
    </>
  )
}

function howMany(items: LibraryItem[]) {
  const counts = new Map<MediaKind, number>()
  for (const { type } of items) counts.set(type, (counts.get(type) ?? 0) + 1)
  return [...counts]
    .sort(([, a], [, b]) => b - a)
    .map(([kind, n]) => plural(n, kindInfo(kind).noun))
    .join(", ")
}

export const MediaPage = () => <LibraryPage key="all" kinds={["movie", "show", "book", "game", "podcast"]} />
export const MoviesPage = () => <LibraryPage key="movie" kinds={["movie"]} />
export const ShowsPage = () => <LibraryPage key="show" kinds={["show"]} />
export const BooksPage = () => <LibraryPage key="book" kinds={["book"]} />
export const GamesPage = () => <LibraryPage key="game" kinds={["game"]} />
export const PodcastsPage = () => <LibraryPage key="podcast" kinds={["podcast"]} />
