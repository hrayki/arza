import { Link } from "@tanstack/react-router"
import { Layers } from "lucide-react"
import type { ReactNode } from "react"
import { fitting, Tiles, type TileSection } from "@/components/virtual"
import { shortDay } from "@/lib/dates"
import { useIsMobile } from "@/lib/use-mobile"
import { cn } from "@/lib/utils"
import { coverOf, statusLabel, type LibraryItem } from "./api"
import { Poster, Progress, Standing } from "./bits"
import { kindInfo, type MediaKind } from "./kinds"
import { underway, type ShelfEntry, type ShelfSeries } from "./shelf"

const wordsHeight = 66

const frames = { tall: { shape: "aspect-2/3", ratio: 1.5 }, square: { shape: "aspect-square", ratio: 1 } }

type Frame = (typeof frames)[keyof typeof frames]

const frameOf = (kind?: MediaKind) => (kind === "podcast" ? frames.square : frames.tall)

function OnPoster({ frame, children, progress }: { frame: Frame; children: ReactNode; progress?: { done: number; total: number } }) {
  return (
    <span className={cn("relative flex items-end", frame.shape)}>
      <span className="relative block w-full overflow-hidden rounded-[3px] shadow-sm transition-transform group-hover:-translate-y-0.5 group-hover:shadow-md">
        {children}
        {progress && progress.total > 0 && (
          <Progress
            done={progress.done}
            total={progress.total}
            className="absolute inset-x-0 bottom-0 rounded-none bg-black/35 [&>div]:rounded-none [&>div]:bg-white"
          />
        )}
      </span>
    </span>
  )
}

function Words({ title, by, below }: { title: string; by?: string; below: ReactNode }) {
  return (
    <span className="mt-2 block h-14 min-w-0 text-[13px] leading-4.5">
      <span className="block truncate text-[14px] leading-5 font-medium group-hover:underline">{title}</span>
      {by && <span className="block truncate text-muted-foreground">{by}</span>}
      <span className="flex items-center gap-1.5 text-muted-foreground">{below}</span>
    </span>
  )
}

const progressOf = (it: LibraryItem) => {
  if (it.type === "show") return { done: it.episodes_watched, total: it.episodes_aired }
  if (it.type === "book" && it.properties.status === "in_progress")
    return { done: it.properties.current_page ?? 0, total: it.metadata.pages ?? 0 }
}

function TitleCard({ it, frame, finished }: { it: LibraryItem; frame: Frame; finished?: boolean }) {
  const { status, finished_on: day } = it.properties
  const by = it.type === "book" ? it.metadata.authors?.join(", ") : undefined
  const progress = progressOf(it)
  return (
    <Link to="/library/$id" params={{ id: it.id }} className="group block">
      <OnPoster frame={frame} progress={status === "done" || !progress?.done ? undefined : progress}>
        <Poster src={coverOf(it)} title={it.title} kind={it.type} />
      </OnPoster>
      <Words
        title={it.title}
        by={by}
        below={
          finished ? (
            <span className="truncate">{day ? shortDay(day) : (it.metadata.year ?? "")}</span>
          ) : (
            <Standing status={status} type={it.type} year={it.metadata.year} />
          )
        }
      />
    </Link>
  )
}

function standing({ view: { kind }, current, done, members }: ShelfSeries) {
  if (current) return `${underway(current.item) ? statusLabel("in_progress", kind) : "Next"}: ${current.item.title}`
  return done === members.length ? `All ${statusLabel("done", kind).toLowerCase()}` : statusLabel("dropped", kind)
}

function SeriesCard({ series: s, frame }: { series: ShelfSeries; frame: Frame }) {
  const { series, kind } = s.view
  const cover = s.current && s.matching.includes(s.current) ? s.current : s.matching[0]
  const at = s.members.indexOf(cover)
  const behind = [...s.members.slice(at + 1), ...s.members.slice(0, at)].slice(0, 2)
  const words = kindInfo(kind)
  return (
    <Link to="/library/series/$id" params={{ id: series.id }} className="group block">
      <span className={cn("relative flex items-end", frame.shape)}>
        {cover ? (
          <span className="relative block w-full">
            {behind
              .map((m, i) => (
                <Poster
                  key={m.item.id}
                  src={coverOf(m.item)}
                  title=""
                  kind={kind}
                  className={cn("absolute shadow-sm", i === 0 ? "inset-x-1.5 -top-1.5 brightness-90" : "inset-x-3 -top-3 brightness-75")}
                />
              ))
              .reverse()}
            <Poster
              src={coverOf(cover.item)}
              title={cover.item.title}
              kind={kind}
              className="shadow-sm transition-transform group-hover:-translate-y-0.5 group-hover:shadow-md"
            />
          </span>
        ) : (
          <span className="flex size-full items-center justify-center rounded-[3px] border border-dashed text-muted-foreground">
            <Layers className="size-6" />
          </span>
        )}
      </span>
      <Words
        title={series.title || "Untitled"}
        by={`${s.done} of ${s.members.length} ${words.doneVerb.toLowerCase()}`}
        below={<span className="truncate">{s.members.length > 0 ? standing(s) : `No ${words.plural.toLowerCase()} in it yet`}</span>}
      />
    </Link>
  )
}

const keyOf = (e: ShelfEntry) => (e.type === "title" ? e.item.id : e.series.view.series.id)

export function Shelf({
  entries,
  sections = [{ key: "all", count: entries.length }],
  kind,
  finished,
}: {
  entries: ShelfEntry[]
  sections?: TileSection[]
  kind?: MediaKind
  finished?: boolean
}) {
  const frame = frameOf(kind)
  const phone = useIsMobile()
  return (
    <Tiles
      sections={sections}
      across={fitting(phone ? 100 : 136, phone ? 12 : 20)}
      gap={phone ? 12 : 20}
      rowGap={phone ? 18 : 24}
      height={(width) => width * frame.ratio + wordsHeight}
      headingHeight={52}
      keyOf={(i) => keyOf(entries[i])}
    >
      {(i) => {
        const e = entries[i]
        return e.type === "title" ? (
          <TitleCard it={e.item} frame={frame} finished={finished} />
        ) : (
          <SeriesCard series={e.series} frame={frame} />
        )
      }}
    </Tiles>
  )
}

export function ShelfSkeleton({ kind }: { kind?: MediaKind }) {
  return (
    <div aria-label="Loading" className="grid grid-cols-[repeat(auto-fill,minmax(136px,1fr))] gap-5 max-md:grid-cols-3 max-md:gap-3">
      {Array.from({ length: 12 }, (_, i) => (
        <div key={i} className={cn("flex items-end", frameOf(kind).shape)}>
          <div className={cn("w-full animate-pulse rounded-[3px] bg-muted", kind ? kindInfo(kind).shape : "aspect-2/3")} />
        </div>
      ))}
    </div>
  )
}
