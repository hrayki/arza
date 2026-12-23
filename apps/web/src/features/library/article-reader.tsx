import { useQuery } from "@tanstack/react-query"
import { Link, useNavigate, useParams, useSearch } from "@tanstack/react-router"
import { ALargeSmall, ArrowRight, Check, CircleCheck, ExternalLink, Highlighter, Loader2, MoreHorizontal, Pencil, X } from "lucide-react"
import {
  useCallback,
  useEffect,
  useEffectEvent,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type CSSProperties,
  type RefObject,
} from "react"
import { toast } from "sonner"
import { api, ApiError, unwrap } from "@/api/client"
import { useEntity } from "@/api/hooks"
import type { ArticleEntity } from "@/api/schema"
import { EntityLinks } from "@/components/entity-links"
import { HideOrDelete } from "@/components/item-menu"
import { BackLink, BarButton, barButton, Page, Section, TopBar } from "@/components/page"
import { useBelongsTo } from "@/components/places"
import { Missing } from "@/components/route-error"
import { SaveNotice, TitleField } from "@/components/saving"
import { Button } from "@/components/ui/button"
import { DropdownMenu, DropdownMenuContent, DropdownMenuTrigger } from "@/components/ui/dropdown-menu"
import { dropdownParts } from "@/components/ui/menu-parts"
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover"
import { SegmentedControl } from "@/components/ui/select"
import { WhenSeen } from "@/components/when-seen"
import { BodyEditor } from "@/features/editor/lazy-editor"
import { fullDay } from "@/lib/dates"
import { useDocumentTitle } from "@/lib/document-title"
import { save, useEdits } from "@/lib/editing"
import type { Edits } from "@/lib/edits"
import { oneOf, stored } from "@/lib/stored"
import { useTitleActs } from "./acts"
import { useLibrary } from "./api"
import { goTo, markQuotes, prepare, quotesIn, readTo, withoutQuote, withQuote } from "./article-text"
import { WhereTo } from "./articles-page"
import { isOver, minutesLeft, sayLength } from "./articles"

const back = <BackLink to="/library/articles" label="Articles" />

export function ArticleReader() {
  const { id } = useParams({ from: "/app/library/$id/read" })
  useBelongsTo("/library/articles")
  const { data: entity, error } = useEntity(id)
  useDocumentTitle(entity?.title)
  if ((error instanceof ApiError && error.status === 404) || (entity && entity.type !== "article"))
    return (
      <Page bar={<TopBar back={back} />}>
        <Missing what="article" to="/library/articles" place="Articles" />
      </Page>
    )
  if (!entity) return <Page bar={<TopBar back={back} />}>{null}</Page>
  return <Reader key={entity.id} entity={entity} />
}

const useCopy = (id: string) =>
  useQuery({
    queryKey: ["article-copy", id],
    queryFn: () =>
      unwrap(api.GET("/api/v1/articles/{id}/copy", { params: { path: { id } } })).catch((err) => {
        if (err instanceof ApiError && err.status === 404) return null
        throw err
      }),
    retry: false,
  })

const sizes = ["16", "18", "20", "23"] as const
const widths = ["34", "42", "54"] as const
const size = stored("arza.reader.size", oneOf(sizes, "18"))
const width = stored("arza.reader.width", oneOf(widths, "42"))

function Reader({ entity }: { entity: ArticleEntity }) {
  const copy = useCopy(entity.id)
  const edits = useEdits(entity)
  const scroller = useRef<HTMLDivElement>(null)
  const root = useRef<HTMLDivElement>(null)
  const [at, setAt] = useState(entity.properties.read_to ?? 0)
  const look = { "--reading-size": `${size.use()}px`, "--reading-width": `${width.use()}rem` } as CSSProperties
  const { url, site, authors } = entity.metadata
  const { status, finished_on } = entity.properties
  const now = { ...entity, properties: { ...entity.properties, read_to: at } }
  const facts = [
    site,
    authors?.join(", "),
    sayLength({ ...entity, properties: {} }),
    status === "done" && finished_on && `read on ${fullDay(finished_on)}`,
  ].filter(Boolean)
  const progress = useReadingPlace({ entity, edits, scroller, root, ready: !!copy.data, onMove: setAt })

  return (
    <Page
      className="px-5 pt-8 pb-24 max-md:px-5 max-md:pt-5"
      scroller={{ ref: scroller, onScroll: progress }}
      bar={
        <div className="relative print:hidden">
          <Bar entity={entity} left={!isOver(entity) && copy.data && at < 100 ? minutesLeft(now) : 0} />
          <div
            role="progressbar"
            aria-label="Read"
            aria-valuenow={at}
            className="absolute inset-x-0 bottom-0 h-0.5 origin-left bg-rubric transition-transform duration-150 max-md:-bottom-px"
            style={{ transform: `scaleX(${at / 100})` }}
          />
        </div>
      }
    >
      <article className="mx-auto max-w-(--reading-width)" style={look}>
        <TitleField
          item={entity}
          required
          className="block font-serif text-[40px] leading-[1.2] font-medium tracking-tight text-pretty max-md:text-[32px]"
        />
        {facts.length > 0 && <p className="mt-2 text-[15px] text-muted-foreground">{facts.join(" · ")}</p>}
        <SaveNotice edits={edits} className="mt-6" />
        {copy.data ? (
          <Copy edits={edits} html={copy.data.html} root={root} scroller={scroller} />
        ) : copy.isLoading ? (
          <p className="mt-10 flex items-center gap-2 text-[15px] text-muted-foreground">
            <Loader2 className="size-4 animate-spin" /> Opening the article…
          </p>
        ) : (
          <NoCopy entity={entity} why={copy.error?.message} url={url} />
        )}
        {(copy.data !== undefined || copy.error) && <AtTheEnd entity={entity} edits={edits} />}
      </article>
    </Page>
  )
}

function useReadingPlace({
  entity,
  edits,
  scroller,
  root,
  ready,
  onMove,
}: {
  entity: ArticleEntity
  edits: Edits
  scroller: RefObject<HTMLDivElement | null>
  root: RefObject<HTMLDivElement | null>
  ready: boolean
  onMove: (percent: number) => void
}) {
  const { quote } = useSearch({ from: "/app/library/$id/read" })
  const waiting = useRef<number>(undefined)
  const moved = useRef(false)
  const own = useRef(false)
  const top = useRef(0)
  const wrote = useRef<number>(undefined)
  const { read_to = 0, status } = entity.properties
  const over = isOver(entity)

  const soon = useRef(() => {})
  const keep = useEffectEvent(() => {
    window.clearTimeout(waiting.current)
    if (over || !moved.current || !scroller.current || !root.current) return
    const place = readTo(scroller.current, root.current)
    if (status !== "in_progress" && place < begun) return
    moved.current = false
    if (place === read_to) return
    wrote.current = place
    save(edits, { properties: { read_to: place, ...(status !== "in_progress" && { status: "in_progress" as const }) } })
  })

  const settle = useEffectEvent(() => void (top.current = scroller.current?.scrollTop ?? 0))
  const goThere = useEffectEvent(() => {
    if (!over && read_to > 0 && read_to < 100 && scroller.current && root.current) goTo(scroller.current, root.current, read_to)
    settle()
  })

  const changedElsewhere = useEffectEvent(() => read_to !== wrote.current || status !== "in_progress")
  useEffect(() => {
    if (!changedElsewhere()) return
    moved.current = false
    if (!own.current) goThere()
  }, [read_to, status])

  const start = useEffectEvent(() => {
    const mark = quote === undefined ? null : root.current?.querySelector(`mark[data-hl="${quote}"]`)
    if (!mark) return goThere()
    own.current = true
    mark.scrollIntoView({ block: "center" })
    settle()
  })

  useLayoutEffect(() => {
    const article = root.current?.closest("article")
    if (!ready || !article) return
    start()
    const layout = new ResizeObserver(() => settle())
    layout.observe(article)
    return () => layout.disconnect()
  }, [ready, root, scroller])

  useEffect(() => {
    const leave = () => keep()
    soon.current = () => {
      window.clearTimeout(waiting.current)
      waiting.current = window.setTimeout(leave, stillFor)
    }
    window.addEventListener("pagehide", leave)
    return () => {
      window.removeEventListener("pagehide", leave)
      window.clearTimeout(waiting.current)
    }
  }, [])
  useLayoutEffect(() => () => keep(), [])

  return () => {
    if (!scroller.current || !root.current) return
    if (scroller.current.scrollTop !== top.current) {
      own.current = true
      moved.current = !over
    }
    top.current = scroller.current.scrollTop
    onMove(readTo(scroller.current, root.current))
    soon.current()
  }
}

const begun = 3
const stillFor = 3000

function Bar({ entity, left }: { entity: ArticleEntity; left: number }) {
  const { finish, mark } = useTitleActs()
  const navigate = useNavigate()
  const { url } = entity.metadata
  const done = entity.properties.status === "done"
  return (
    <TopBar back={back}>
      {left > 0 && <span className="mr-2 text-[13px] text-muted-foreground tabular-nums max-md:mr-0">{left} min left</span>}
      <BarButton
        icon={done ? <CircleCheck className="text-(--indigo)" /> : <Check />}
        label={done ? "Read" : "Mark read"}
        aria-pressed={done}
        title={done ? "Read. Press to put it back" : "Mark read"}
        onClick={() => (done ? mark(entity, "want") : finish(entity))}
      />
      <Look />
      {url && (
        <a
          href={url}
          target="_blank"
          rel="noreferrer"
          className={barButton}
          title="Open the original page"
          aria-label="Open the original page"
        >
          <ExternalLink /> <span className="max-md:hidden">Original</span>
        </a>
      )}
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <button className={barButton} title="More" aria-label="More">
            <MoreHorizontal />
          </button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end">
          <WhereTo article={entity} mark={mark} />
          <HideOrDelete parts={dropdownParts} item={entity} gone={() => void navigate({ to: "/library/articles" })} />
        </DropdownMenuContent>
      </DropdownMenu>
    </TopBar>
  )
}

const sizeNames = ["Small", "Normal", "Large", "Largest"]
const widthNames = ["Narrow", "Normal", "Wide"]

function Look() {
  return (
    <Popover>
      <PopoverTrigger asChild>
        <button className={barButton} title="Size of the text" aria-label="Size of the text">
          <ALargeSmall />
        </button>
      </PopoverTrigger>
      <PopoverContent align="end" className="w-64 space-y-4">
        <div>
          <p className="mb-1.5 text-[13px] text-muted-foreground">Text</p>
          <SegmentedControl
            aria-label="Size of the text"
            className="flex w-full [&>button]:flex-1"
            value={size.use()}
            onChange={size.set}
            options={sizes.map((value, i) => ({
              value,
              title: sizeNames[i],
              label: (
                <span className="font-serif leading-none" style={{ fontSize: 13 + i * 3 }}>
                  A
                </span>
              ),
            }))}
          />
        </div>
        <div className="max-md:hidden">
          <p className="mb-1.5 text-[13px] text-muted-foreground">Lines</p>
          <SegmentedControl
            aria-label="Length of the lines"
            className="flex w-full [&>button]:flex-1"
            value={width.use()}
            onChange={width.set}
            options={widths.map((value, i) => ({ value, label: widthNames[i] }))}
          />
        </div>
      </PopoverContent>
    </Popover>
  )
}

function NoCopy({ entity, why, url }: { entity: ArticleEntity; why?: string; url?: string }) {
  const { overview } = entity.metadata
  return (
    <div className="mt-8">
      {overview && <p className="font-reading mb-6 text-[18px] leading-7">{overview}</p>}
      <p className="text-[15px] text-muted-foreground">
        {why ?? "There's no copy of this article to read here."} Some sites don't let Arza read them, or show the article only after you
        sign in.
      </p>
      {url && (
        <Button className="mt-4" asChild>
          <a href={url} target="_blank" rel="noreferrer">
            <ExternalLink className="size-4" /> Read it at {entity.metadata.site || "its site"}
          </a>
        </Button>
      )}
    </div>
  )
}

function AtTheEnd({ entity, edits }: { entity: ArticleEntity; edits: Edits }) {
  const { finish } = useTitleActs()
  const { data: items = [] } = useLibrary("article")
  const [writing, setWriting] = useState(false)
  const next = useMemo(() => {
    const waiting = items.filter((it) => it.type === "article" && it.id !== entity.id && !isOver(it))
    return waiting.find((it) => it.properties.status === "in_progress") ?? waiting[0]
  }, [items, entity.id])
  const words = edits.text("body")
  return (
    <div className="print:hidden">
      <div className="mt-14 flex flex-wrap items-center gap-x-4 gap-y-3 border-t pt-6">
        {!isOver(entity) && (
          <Button onClick={() => finish(entity)}>
            <Check className="size-4" /> Mark read
          </Button>
        )}
        {next?.type === "article" && (
          <Link
            to="/library/$id/read"
            params={{ id: next.id }}
            className="group flex min-h-11 min-w-0 flex-1 items-center gap-2 text-[15px] text-muted-foreground"
          >
            <span className="shrink-0">Next:</span>
            <span className="truncate font-serif text-[18px] font-medium text-foreground group-hover:underline">{next.title}</span>
            <span className="shrink-0 text-[13px] tabular-nums">{sayLength(next)}</span>
            <ArrowRight className="size-4 shrink-0" />
          </Link>
        )}
      </div>
      {words.trim() || writing ? (
        <Section title="Your notes" className="mt-10">
          <WhenSeen className="min-h-24">
            <BodyEditor edits={edits} autoFocus={writing} placeholder="What you make of it. Type [[ to link something." />
          </WhenSeen>
        </Section>
      ) : (
        <button
          onClick={() => setWriting(true)}
          className="mt-6 -ml-2 flex h-8 items-center gap-2 rounded-md px-2 text-[13px] text-muted-foreground hover:bg-accent hover:text-foreground max-md:h-11"
        >
          <Pencil className="size-4" /> Write a note
        </button>
      )}
      <EntityLinks entityId={entity.id} className="mt-2" />
    </div>
  )
}

const floating =
  "absolute z-10 flex h-8 -translate-x-1/2 -translate-y-[calc(100%+8px)] items-center gap-1.5 rounded-md border bg-popover px-2.5 text-[13px] font-medium whitespace-nowrap shadow-md hover:bg-accent max-md:h-11 max-md:px-4"

function Copy({
  edits,
  html,
  root,
  scroller,
}: {
  edits: Edits
  html: string
  root: RefObject<HTMLDivElement | null>
  scroller: RefObject<HTMLDivElement | null>
}) {
  const body = edits.text("body")
  const quotes = useMemo(() => quotesIn(body), [body])
  const [pick, setPick] = useState<{ text: string; x: number; y: number } | null>(null)
  const [picked, setPicked] = useState<{ q: number; x: number; y: number } | null>(null)
  const prepared = useMemo(() => ({ __html: prepare(html) }), [html])

  useLayoutEffect(() => {
    if (root.current) markQuotes(root.current, quotes)
  }, [quotes, prepared, root])

  const above = useCallback(
    (at: DOMRect) => {
      const box = root.current?.getBoundingClientRect()
      if (!box) return { x: 0, y: 0 }
      const half = 70
      const x = Math.min(Math.max(at.left + at.width / 2 - box.left, half), box.width - half)
      const top = scroller.current?.getBoundingClientRect().top ?? 0
      return { x, y: at.top - top < 56 ? at.bottom - box.top + 56 : at.top - box.top }
    },
    [root, scroller],
  )

  const onSelect = useCallback(() => {
    const sel = window.getSelection()
    const el = root.current
    if (!sel || sel.isCollapsed || !el || !sel.rangeCount) return setPick(null)
    const range = sel.getRangeAt(0)
    if (!el.contains(range.commonAncestorContainer)) return setPick(null)
    const text = sel.toString().replace(/\s+\n/g, "\n").trim()
    if (text.length < 3) return setPick(null)
    setPick({ text, ...above(range.getBoundingClientRect()) })
  }, [root, above])

  useEffect(() => {
    const up = () => setTimeout(onSelect, 0)
    document.addEventListener("selectionchange", up)
    return () => document.removeEventListener("selectionchange", up)
  }, [onSelect])

  const highlight = () => {
    if (!pick) return
    save(edits, { body: withQuote(edits.text("body"), pick.text) })
    toast.success("Highlighted")
    window.getSelection()?.removeAllRanges()
    setPick(null)
  }

  return (
    <div className="relative mt-8">
      <div
        ref={root}
        className="article-copy font-reading"
        dangerouslySetInnerHTML={prepared}
        onClick={(e) => {
          const mark = e.target instanceof Element ? e.target.closest<HTMLElement>("mark[data-hl]") : null
          setPicked(mark && { q: Number(mark.dataset.hl), ...above(mark.getBoundingClientRect()) })
        }}
      />
      {pick && (
        <button onMouseDown={(e) => e.preventDefault()} onClick={highlight} style={{ left: pick.x, top: pick.y }} className={floating}>
          <Highlighter className="size-4" /> Highlight
        </button>
      )}
      {picked && quotes[picked.q] && (
        <button
          onClick={() => {
            save(edits, { body: withoutQuote(edits.text("body"), quotes[picked.q]) })
            setPicked(null)
          }}
          style={{ left: picked.x, top: picked.y }}
          className={floating}
        >
          <X className="size-4" /> Remove highlight
        </button>
      )}
      {quotes.length === 0 && <p className="mt-10 text-[13px] text-muted-foreground print:hidden">Select a passage to highlight it.</p>}
    </div>
  )
}
