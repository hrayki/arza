import { Link, useNavigate, useSearch } from "@tanstack/react-router"
import { Check, LayoutGrid, List, MoreHorizontal, Plus, Table2 } from "lucide-react"
import { useMemo, useState } from "react"
import { toast } from "sonner"
import { FilterChips, Page, PageHeader, PageTools } from "@/components/page"
import { Teach } from "@/components/teach"
import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { SegmentedControl, Select } from "@/components/ui/select"
import { useIsMobile } from "@/lib/use-mobile"
import { cn } from "@/lib/utils"
import { AddTitleDialog } from "./add-title-dialog"
import { mediaMeta, statusesFor, useLibrary, useLogViewings, useUpNext, type LibraryItem, type MediaKind } from "./api"
import { Attribution, Poster, Progress } from "./bits"
import { CollectionSkeleton, CollectionView, type ViewMode } from "./collection-view"
import { kindInfo } from "./kinds"
import { useShownTypes } from "./library-types"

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
  album: {
    body: "The albums you've listened to and want to hear. Your own music files go in Music.",
  },
  podcast: {
    body: "The podcasts you follow, and the episodes you've heard.",
  },
  article: {
    body: "Articles to read later. Arza keeps a clean copy, even if the page changes or goes away.",
  },
}

/** A list of the library: one kind of title, or two that are browsed together (movies and shows), each a tab. */
export function LibraryPage({ kinds, only, onOnly }: { kinds: readonly MediaKind[]; only?: MediaKind; onOnly?: (k?: MediaKind) => void }) {
  const first = useLibrary(kinds[0])
  const second = useLibrary(kinds[1] ?? kinds[0])
  const kind = only && kinds.includes(only) ? only : kinds[0]
  const both = kinds.length > 1 && !(only && kinds.includes(only))
  const all = useMemo(
    () =>
      kinds.length > 1
        ? [...(first.data ?? []), ...(second.data ?? [])].sort((a, b) => b.created_at.localeCompare(a.created_at))
        : (first.data ?? []),
    [kinds.length, first.data, second.data],
  )
  const items = useMemo(() => (both || kinds.length === 1 ? all : all.filter((it) => it.type === kind)), [all, both, kinds.length, kind])
  const isLoading = first.isLoading || second.isLoading
  const [mode, setMode] = useState<ViewMode>(() => stored(`arza.library.${kind}.view`, "gallery", ["gallery", "list", "table"]))
  const [sort, setSort] = useState<Sort>(() => stored(`arza.library.${kind}.sort`, "added", ["added", "title", "year"]))
  const [status, setStatus] = useState<string>("all")
  const [adding, setAdding] = useState(false)
  const mobile = useIsMobile()

  const shown = useMemo(() => {
    const filtered = status === "all" ? items : items.filter((it) => (it.properties as Record<string, unknown>).status === status)
    return sortItems(filtered, sort)
  }, [items, status, sort])
  const entries = useMemo(() => shown.map((item) => ({ kind: "item" as const, item })), [shown])

  const counts = useMemo(() => {
    const c: Record<string, number> = {}
    for (const it of items) {
      const s = String((it.properties as Record<string, unknown>).status ?? "")
      c[s] = (c[s] ?? 0) + 1
    }
    return c
  }, [items])

  const info = kindInfo(kind)
  const title =
    kinds.length > 1 ? kinds.map((k, i) => (i ? kindInfo(k).plural.toLowerCase() : kindInfo(k).plural)).join(" & ") : info.plural
  const noun = both ? "" : info.noun
  const sortOptions = sorts.map((s) => ({ value: s.id, label: s.label }))
  const pickSort = (v: Sort) => {
    setSort(v)
    remember(`arza.library.${kind}.sort`, v)
  }
  const pickMode = (m: ViewMode) => {
    setMode(m)
    remember(`arza.library.${kind}.view`, m)
  }

  return (
    <Page>
      <PageHeader
        title={title}
        count={kinds.length > 1 ? undefined : items.length}
        tabs={
          kinds.length > 1 && onOnly
            ? {
                value: both ? "all" : kind,
                onChange: (v: string) => onOnly(v === "all" ? undefined : (v as MediaKind)),
                options: [["all", "All"], ...kinds.map((k) => [k, kindInfo(k).plural] as [string, string])],
              }
            : undefined
        }
        actions={
          <>
            {mobile && (
              <DropdownMenu>
                <DropdownMenuTrigger asChild>
                  <button
                    title="More"
                    aria-label="More"
                    className="flex size-8 items-center justify-center rounded-md text-muted-foreground hover:bg-accent hover:text-foreground max-md:size-9"
                  >
                    <MoreHorizontal className="size-4" />
                  </button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end">
                  <DropdownMenuLabel>Sort</DropdownMenuLabel>
                  <DropdownMenuRadioGroup value={sort} onValueChange={(v) => pickSort(v as Sort)}>
                    {sortOptions.map((o) => (
                      <DropdownMenuRadioItem key={o.value} value={o.value}>
                        {o.label}
                      </DropdownMenuRadioItem>
                    ))}
                  </DropdownMenuRadioGroup>
                  <DropdownMenuSeparator />
                  <DropdownMenuLabel>Show as</DropdownMenuLabel>
                  <DropdownMenuRadioGroup value={mode} onValueChange={(v) => pickMode(v as ViewMode)}>
                    <DropdownMenuRadioItem value="gallery">Gallery</DropdownMenuRadioItem>
                    <DropdownMenuRadioItem value="list">List</DropdownMenuRadioItem>
                    <DropdownMenuRadioItem value="table">Table</DropdownMenuRadioItem>
                  </DropdownMenuRadioGroup>
                </DropdownMenuContent>
              </DropdownMenu>
            )}
            <Button size="sm" className="h-8" onClick={() => setAdding(true)}>
              <Plus className="size-3.5" />
              {noun ? `Add ${noun}` : "Add"}
            </Button>
          </>
        }
      />
      <PageTools
        className={cn(items.length === 0 && "hidden")}
        right={
          <>
            <Select
              value={sort}
              onChange={(v) => pickSort(v as Sort)}
              size="sm"
              align="end"
              aria-label="Sort"
              className="max-md:hidden"
              options={sortOptions}
            />
            <SegmentedControl
              className="max-md:hidden"
              value={mode}
              onChange={pickMode}
              options={[
                { value: "gallery", label: <LayoutGrid />, title: "Gallery" },
                { value: "list", label: <List />, title: "List" },
                { value: "table", label: <Table2 />, title: "Table" },
              ]}
            />
          </>
        }
      >
        <FilterChips
          value={status}
          onChange={setStatus}
          options={[
            { id: "all", label: "All", count: items.length },
            ...statusesFor(kind).map((x) => ({ id: x.id, label: x.label, count: counts[x.id] ?? 0 })),
          ].filter((o) => o.id === "all" || o.count > 0)}
        />
      </PageTools>

      {(kind === "show" || (both && kinds.includes("show"))) && <UpNext />}

      <div className="mt-6">
        {isLoading ? (
          <CollectionSkeleton kind={kind} mode={mode} />
        ) : items.length === 0 ? (
          <Teach icon={info.icon} title={`No ${(both ? title : info.plural).toLowerCase()} yet`}>
            {teach[kind].body}
          </Teach>
        ) : shown.length === 0 ? (
          <p className="text-sm text-muted-foreground">Nothing with this status.</p>
        ) : (
          <CollectionView entries={entries} mode={mode} />
        )}
      </div>

      <Attribution className="mt-10" source={both && kinds.includes("movie") && kinds.includes("show") ? "watch" : info.source} />
      <AddTitleDialog open={adding} onOpenChange={setAdding} initialKind={kind} />
    </Page>
  )
}

function UpNext() {
  const { data = [] } = useUpNext()
  const log = useLogViewings()
  if (!data.length) return null
  return (
    <section className="mt-6">
      <h2 className="mb-2 text-sm font-semibold">Up next</h2>
      <div className="flex gap-3 overflow-x-auto pb-2">
        {data.map((u) => (
          <div key={u.show.id} className="flex w-72 shrink-0 gap-3 rounded-xl border p-2.5">
            <Link to="/library/$id" params={{ id: u.show.id }} className="w-14 shrink-0">
              <Poster src={mediaMeta(u.show, "thumb")} title={u.show.title} kind="show" />
            </Link>
            <div className="flex min-w-0 flex-1 flex-col">
              <Link to="/library/$id" params={{ id: u.show.id }} className="truncate text-sm font-medium hover:underline">
                {u.show.title}
              </Link>
              <div className="truncate text-xs text-muted-foreground">
                S{u.next.season}E{u.next.number} · {u.next.title}
              </div>
              <Progress done={u.episodes_watched} total={u.episodes_aired} className="mt-auto" />
            </div>
            <button
              title="Mark watched today"
              disabled={log.isPending}
              onClick={() =>
                log.mutate({ ids: [u.next.id] }, { onSuccess: () => toast.success(`Watched S${u.next.season}E${u.next.number}`) })
              }
              className="flex size-8 shrink-0 items-center justify-center self-center rounded-full border hover:bg-accent"
            >
              <Check className="size-4" />
            </button>
          </div>
        ))}
      </div>
    </section>
  )
}

const watched = ["movie", "show"] as const

/** Movies and shows together: what's kept of either, with a tab for each. Hidden from the library, a kind is left out. */
export function WatchPage() {
  const search = useSearch({ strict: false }) as { only?: MediaKind }
  const navigate = useNavigate()
  const shown = useShownTypes().map((t) => t.kind)
  const kinds = watched.filter((k) => shown.includes(k))
  return (
    <LibraryPage
      key={kinds.join()}
      kinds={kinds.length ? kinds : watched}
      only={search.only}
      onOnly={(k) => navigate({ to: "/library/watch", search: k === "movie" || k === "show" ? { only: k } : {} })}
    />
  )
}

export const BooksPage = () => <LibraryPage key="book" kinds={["book"]} />
export const PodcastsPage = () => <LibraryPage key="podcast" kinds={["podcast"]} />
export const ArticlesPage = () => <LibraryPage key="article" kinds={["article"]} />
