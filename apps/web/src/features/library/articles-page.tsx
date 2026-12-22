import type { PageAct } from "@/components/page-acts"
import { useQuery } from "@tanstack/react-query"
import { Link, useNavigate, useSearch } from "@tanstack/react-router"
import { Archive, BookmarkPlus, Check, Copy, Highlighter, MoreHorizontal, Newspaper, Search } from "lucide-react"
import { useMemo, useState } from "react"
import { toast } from "sonner"
import { api, unwrap } from "@/api/client"
import { keys } from "@/api/keys"
import type { ArticleEntity, ArticleHighlights } from "@/api/schema"
import { HideOrDelete } from "@/components/item-menu"
import { FilterChips, Page, PageHeader, PageTools, Section, SortBy } from "@/components/page"
import { Teach } from "@/components/teach"
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu"
import { Input } from "@/components/ui/input"
import { dropdownParts } from "@/components/ui/menu-parts"
import { moment, shortDay } from "@/lib/dates"
import { useKeptScroll } from "@/lib/kept-scroll"
import { usePicture } from "@/lib/picture"
import { oneOf, stored } from "@/lib/stored"
import { cn, plural } from "@/lib/utils"
import { useTitleActs } from "./acts"
import { AddTitleDialog } from "./add-title-dialog"
import { coverOf, useLibrary } from "./api"
import { isBegun, isLength, isOver, minutesIn, minutesOf, sayLength, sayTime, type Length } from "./articles"
import { Progress } from "./bits"
import { byYearFinished } from "./shelf"
import { MarkButton } from "./up-next"

type View = "list" | "read" | "highlights"

const sorts = ["newest", "oldest", "shortest", "title"] as const
type Sort = (typeof sorts)[number]

const order = stored("arza.library.article.sort", oneOf(sorts, "newest"))

const sortNames: Record<Sort, string> = {
  newest: "Last saved first",
  oldest: "First saved first",
  shortest: "Shortest first",
  title: "Title",
}

const compare: Record<Sort, (a: ArticleEntity, b: ArticleEntity) => number> = {
  newest: (a, b) => b.created_at.localeCompare(a.created_at),
  oldest: (a, b) => a.created_at.localeCompare(b.created_at),
  shortest: (a, b) => (minutesOf(a) || Infinity) - (minutesOf(b) || Infinity),
  title: (a, b) => a.title.localeCompare(b.title, undefined, { numeric: true }),
}

export function ArticlesPage() {
  const { show = "list" } = useSearch({ from: "/app/library/articles" })
  const navigate = useNavigate()
  const scroller = useKeptScroll()
  const { data: items } = useLibrary("article")
  const articles = useMemo(() => items?.filter((it) => it.type === "article") ?? [], [items])
  const [adding, setAdding] = useState(false)
  const save: PageAct = {
    key: "article",
    label: "Save an article",
    icon: Newspaper,
    color: "var(--slate)",
    run: () => setAdding(true),
  }

  return (
    <Page scroller={scroller}>
      <PageHeader
        title="Articles"
        tabs={{
          value: show,
          onChange: (to: View) => void navigate({ to: "/library/articles", search: to === "list" ? {} : { show: to } }),
          options: [
            ["list", "To read"],
            ["read", "Read"],
            ["highlights", "Highlights"],
          ],
        }}
        acts={[save]}
      />
      {show === "highlights" ? (
        <Highlights />
      ) : !items ? (
        <RowsSkeleton />
      ) : articles.length === 0 ? (
        <Teach icon={Newspaper} title="No articles yet" act={save}>
          Paste the link of something you want to read. Arza keeps a clean copy, which stays when the page changes or goes away.
        </Teach>
      ) : show === "read" ? (
        <Read articles={articles} />
      ) : (
        <ToRead articles={articles} />
      )}
      {adding && <AddTitleDialog onClose={() => setAdding(false)} kind="article" />}
    </Page>
  )
}

const lengthNames: [Length, string][] = [
  ["any", "All"],
  ["short", "5 min or less"],
  ["middling", "Up to 15 min"],
  ["long", "Longer"],
]

function ToRead({ articles }: { articles: ArticleEntity[] }) {
  const sort = order.use()
  const [length, setLength] = useState<Length>("any")
  const waiting = useMemo(() => articles.filter((a) => !isOver(a)), [articles])
  const chips = lengthNames
    .map(([id, label]) => ({ id, label, count: waiting.filter((a) => isLength(a, id)).length }))
    .filter((o) => o.id === "any" || o.count > 0)
  const shown = chips.some((c) => c.id === length) ? length : "any"
  const list = waiting.filter((a) => isLength(a, shown)).sort(compare[sort])
  const begun = list.filter(isBegun).sort((a, b) => b.updated_at.localeCompare(a.updated_at))
  const later = list.filter((a) => !isBegun(a))
  if (!waiting.length) return <p className="text-[15px] text-muted-foreground">You've read everything you saved.</p>
  return (
    <>
      <PageTools right={<SortBy value={sort} onChange={order.set} options={sorts.map((value) => ({ value, label: sortNames[value] }))} />}>
        {chips.length > 1 ? (
          <FilterChips value={shown} onChange={setLength} options={chips} label="How long" />
        ) : (
          <span className="text-[13px] text-muted-foreground tabular-nums">{plural(waiting.length, "article")}</span>
        )}
      </PageTools>
      {begun.length > 0 && (
        <Section title="Reading">
          <Rows articles={begun} />
        </Section>
      )}
      {later.length > 0 && (
        <Section title="Read later" note={sayTime(minutesIn(later))}>
          <Rows articles={later} />
        </Section>
      )}
    </>
  )
}

function Read({ articles }: { articles: ArticleEntity[] }) {
  const years = useMemo(() => byYearFinished(articles), [articles])
  const archived = articles.filter((a) => a.properties.status === "dropped")
  if (!years.length && !archived.length)
    return <p className="text-[15px] text-muted-foreground">What you've read ends up here, by year. Nothing yet.</p>
  return (
    <>
      {years.map(({ year, items }) => (
        <Section
          key={year}
          title={year || "Some other time"}
          note={[plural(items.length, "article"), sayTime(minutesIn(items))].filter(Boolean).join(", ")}
        >
          <Rows articles={items} />
        </Section>
      ))}
      {archived.length > 0 && (
        <Section title="Archived" note={plural(archived.length, "article")}>
          <Rows articles={archived} />
        </Section>
      )}
    </>
  )
}

const columns = "grid grid-cols-[repeat(auto-fill,minmax(min(100%,27rem),1fr))] gap-x-12"

const Rows = ({ articles }: { articles: ArticleEntity[] }) => (
  <ul className={columns}>
    {articles.map((a) => (
      <Row key={a.id} article={a} />
    ))}
  </ul>
)

const RowsSkeleton = () => (
  <ul className={columns} aria-busy="true">
    {Array.from({ length: 8 }, (_, i) => (
      <li key={i} className="flex h-31 animate-pulse gap-4 border-b py-4">
        <div className="flex-1 space-y-2.5">
          <div className="h-5 w-3/4 rounded-md bg-muted" />
          <div className="h-4 w-full rounded-md bg-muted" />
          <div className="h-3 w-32 rounded-md bg-muted" />
        </div>
        <div className="h-18 w-24 rounded-md bg-muted" />
      </li>
    ))}
  </ul>
)

function Row({ article: a }: { article: ArticleEntity }) {
  const { finish } = useTitleActs()
  const { site, overview } = a.metadata
  const { status, read_to = 0, finished_on } = a.properties
  const when = status === "done" ? finished_on && `Read ${shortDay(finished_on)}` : `Saved ${moment(a.created_at)}`
  const about = [site, sayLength(a), when].filter(Boolean)
  return (
    <li className="group relative flex min-w-0 gap-4 border-b py-4 max-md:py-3.5">
      <div className="flex min-w-0 flex-1 flex-col">
        <Link
          to="/library/$id/read"
          params={{ id: a.id }}
          className="line-clamp-2 font-serif text-[20px] leading-6.5 font-medium text-pretty before:absolute before:inset-0 group-hover:underline max-md:text-[18px] max-md:leading-6"
        >
          {a.title}
        </Link>
        {overview && <p className="mt-1 line-clamp-2 text-[13px] leading-5 text-muted-foreground max-md:hidden">{overview}</p>}
        <div className="mt-auto flex min-h-8 items-end gap-3 pt-1.5">
          <p className="min-w-0 truncate text-[13px] text-muted-foreground tabular-nums">{about.join(" · ")}</p>
        </div>
        {isBegun(a) && read_to > 0 && <Progress done={read_to} total={100} className="mt-2 max-w-60" />}
      </div>
      <Thumb src={coverOf(a)} />
      <div className="relative -my-1 -mr-1 flex shrink-0 flex-col items-center gap-1 max-md:justify-between">
        {status !== "done" && <MarkButton label={`Mark ${a.title} read`} onClick={() => finish(a)} />}
        <Menu article={a} />
      </div>
    </li>
  )
}

function Thumb({ src }: { src?: string }) {
  const picture = usePicture(src)
  if (!picture.src) return null
  return (
    <img
      {...picture}
      alt=""
      loading="lazy"
      referrerPolicy="no-referrer"
      className="h-20 w-28 shrink-0 rounded-md object-cover outline-1 -outline-offset-1 outline-black/10 max-md:h-18 max-md:w-18 dark:outline-white/10"
    />
  )
}

function Menu({ article: a }: { article: ArticleEntity }) {
  const { mark } = useTitleActs()
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <button
          aria-label={`More for ${a.title}`}
          title="More"
          className="flex size-8 items-center justify-center rounded-full text-muted-foreground opacity-0 group-hover:opacity-100 hover:bg-accent hover:text-foreground focus-visible:opacity-100 data-[state=open]:opacity-100 max-md:size-11 max-md:opacity-100"
        >
          <MoreHorizontal className="size-4" />
        </button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        <WhereTo article={a} mark={mark} />
        <HideOrDelete parts={dropdownParts} item={a} />
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

export function WhereTo({ article: a, mark }: { article: ArticleEntity; mark: ReturnType<typeof useTitleActs>["mark"] }) {
  const { status } = a.properties
  return (
    <>
      {isOver(a) ? (
        <DropdownMenuItem onSelect={() => mark(a, "want")}>
          <BookmarkPlus /> Put back to read
        </DropdownMenuItem>
      ) : (
        <DropdownMenuItem onSelect={() => mark(a, "dropped")}>
          <Archive /> Archive without reading
        </DropdownMenuItem>
      )}
      {status === "dropped" && (
        <DropdownMenuItem onSelect={() => mark(a, "done")}>
          <Check /> Mark read
        </DropdownMenuItem>
      )}
    </>
  )
}

const useHighlights = () => useQuery({ queryKey: keys.highlights, queryFn: () => unwrap(api.GET("/api/v1/articles/highlights")) })

const has = (text: string | undefined, words: string) => !!text?.toLowerCase().includes(words)

function finding(all: ArticleHighlights[], words: string) {
  const wanted = words.trim().toLowerCase()
  return all.flatMap(({ article, quotes }) => {
    const numbered = quotes.map((words, at) => ({ words, at }))
    if (!wanted || has(article.title, wanted)) return [{ article, quotes: numbered }]
    const found = numbered.filter((q) => has(q.words, wanted))
    return found.length ? [{ article, quotes: found }] : []
  })
}

function Highlights() {
  const { data } = useHighlights()
  const [words, setWords] = useState("")
  const shown = useMemo(() => finding(data ?? [], words), [data, words])
  if (!data) return null
  if (!data.length)
    return (
      <Teach icon={Highlighter} title="No highlights yet">
        Select a passage while you read an article and press Highlight. All of them are gathered here, by article.
      </Teach>
    )
  return (
    <>
      <PageTools>
        <div className="relative w-full max-w-sm">
          <Search className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground" />
          <Input
            type="search"
            value={words}
            onChange={(e) => setWords(e.target.value)}
            aria-label="Find in your highlights"
            placeholder="Find in your highlights"
            className="pl-9"
          />
        </div>
      </PageTools>
      {shown.length === 0 && <p className="text-[15px] text-muted-foreground">No highlight says that.</p>}
      {shown.map(({ article: a, quotes }) => (
        <section key={a.id} className="grid gap-x-12 gap-y-4 border-b py-7 first-of-type:pt-1 lg:grid-cols-[15rem_minmax(0,44rem)]">
          <div className="min-w-0 self-start lg:sticky lg:top-4">
            <h2 className="font-serif text-[20px] leading-6.5 font-medium text-pretty">
              <Link to="/library/$id/read" params={{ id: a.id }} className="hover:underline">
                {a.title}
              </Link>
            </h2>
            <p className="mt-1 text-[13px] text-muted-foreground">
              {[a.type === "article" && a.metadata.site, plural(quotes.length, "highlight")].filter(Boolean).join(" · ")}
            </p>
          </div>
          <ul className="space-y-5">
            {quotes.map(({ words: quote, at }) => (
              <li key={at} className="group flex items-start gap-2 border-l-2 border-ochre pl-4">
                <Link
                  to="/library/$id/read"
                  params={{ id: a.id }}
                  search={{ quote: at }}
                  title="Open the article here"
                  className="font-reading min-w-0 flex-1 text-[18px] leading-7 text-pretty hover:underline hover:decoration-border"
                >
                  {quote}
                </Link>
                <CopyQuote words={quote} from={a.title} />
              </li>
            ))}
          </ul>
        </section>
      ))}
    </>
  )
}

function CopyQuote({ words, from }: { words: string; from: string }) {
  return (
    <button
      aria-label="Copy"
      title="Copy"
      onClick={() =>
        void navigator.clipboard.writeText(`“${words}” (${from})`).then(
          () => toast.success("Copied"),
          () => toast.error("Your browser didn't allow copying"),
        )
      }
      className={cn(
        "flex size-8 shrink-0 items-center justify-center rounded-md text-muted-foreground opacity-0 group-hover:opacity-100 hover:bg-accent hover:text-foreground focus-visible:opacity-100",
        "max-md:-mt-2 max-md:size-11 max-md:opacity-100",
      )}
    >
      <Copy className="size-4" />
    </button>
  )
}
