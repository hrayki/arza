import { Link } from "@tanstack/react-router"
import { Fragment, useState } from "react"
import type { TitleKind } from "@/api/schema"
import { cn } from "@/lib/utils"
import type { LibraryItem } from "./api"
import { coverOf, statusLabel } from "./api"
import { Poster, Progress, StatusDot } from "./bits"
import { kindInfo } from "./kinds"
import { SeriesCard, SeriesPanel } from "./series-shelf"
import type { ShelfEntry } from "./shelf"

type Article = Extract<LibraryItem, { type: "article" }>

// Saved articles: the page's picture across the top, the title, then the site and how long it takes to read.
function ArticleCards({ items }: { items: Article[] }) {
  return (
    <div className="grid grid-cols-[repeat(auto-fill,minmax(250px,1fr))] gap-x-5 gap-y-7">
      {items.map((it) => {
        const { site, reading_minutes: minutes } = it.metadata
        const { status } = it.properties
        return (
          <Link key={it.id} to="/library/$id" params={{ id: it.id }} className="group flex flex-col gap-2">
            <Poster
              src={coverOf(it)}
              title={it.title}
              kind="article"
              site={site || it.title}
              className="shadow-sm transition-transform group-hover:-translate-y-0.5 group-hover:shadow-md"
            />
            <div className="min-w-0">
              <div className="line-clamp-2 text-sm leading-snug font-medium">{it.title}</div>
              <div className="mt-1 flex items-center gap-1.5 text-xs text-muted-foreground">
                <StatusDot status={status} />
                <span className="truncate">
                  {[site, minutes ? `${minutes} min read` : "", statusLabel(status, it.type)].filter(Boolean).join(" · ")}
                </span>
              </div>
            </div>
          </Link>
        )
      })}
    </div>
  )
}

export function CollectionSkeleton({ kind }: { kind: TitleKind }) {
  const wide = kind === "article"
  return (
    <div
      className={cn(
        "grid gap-x-4 gap-y-6",
        wide ? "grid-cols-[repeat(auto-fill,minmax(250px,1fr))]" : "grid-cols-[repeat(auto-fill,minmax(140px,1fr))]",
      )}
    >
      {Array.from({ length: 12 }, (_, i) => (
        <div key={i} className="flex flex-col gap-2">
          <div className={cn("animate-pulse rounded-md bg-muted", wide ? "aspect-video" : kindInfo(kind).shape)} />
          <div className="h-3 w-3/4 animate-pulse rounded-[3px] bg-muted" />
          <div className="h-2.5 w-1/2 animate-pulse rounded-[3px] bg-muted" />
        </div>
      ))}
    </div>
  )
}

function TitleCard({ it }: { it: LibraryItem }) {
  const { status } = it.properties
  return (
    <Link to="/library/$id" params={{ id: it.id }} className="group flex flex-col gap-2">
      <Poster
        src={coverOf(it)}
        title={it.title}
        kind={it.type}
        className="shadow-sm transition-transform group-hover:-translate-y-0.5 group-hover:shadow-md"
      />
      {it.type === "show" && it.episodes_aired > 0 && <Progress done={it.episodes_watched} total={it.episodes_aired} />}
      {it.type === "book" && it.properties.current_page !== undefined && it.metadata.pages !== undefined && (
        <Progress done={it.properties.current_page} total={it.metadata.pages} />
      )}
      <div className="min-w-0">
        <div className="truncate text-sm font-medium">{it.title}</div>
        {it.type === "book" && it.metadata.authors && (
          <div className="truncate text-xs text-muted-foreground">{it.metadata.authors.join(", ")}</div>
        )}
        <div className="flex items-center gap-1.5 text-xs text-muted-foreground">
          {status && <StatusDot status={status} />}
          <span className="truncate">{[status && statusLabel(status, it.type), it.metadata.year].filter(Boolean).join(" · ")}</span>
        </div>
      </div>
    </Link>
  )
}

export function CollectionView({ entries, filtered }: { entries: ShelfEntry[]; filtered: boolean }) {
  const [openId, setOpenId] = useState<string>()
  if (openId && !entries.some((e) => e.type === "series" && e.series.view.series.id === openId)) setOpenId(undefined)
  const titles = entries.flatMap((e) => (e.type === "title" ? [e.item] : []))
  if (titles.length > 0 && titles.length === entries.length && titles.every((it): it is Article => it.type === "article"))
    return <ArticleCards items={titles} />
  return (
    <div className="grid grid-flow-row-dense grid-cols-[repeat(auto-fill,minmax(140px,1fr))] gap-x-4 gap-y-6">
      {entries.map((e) => {
        if (e.type === "title") return <TitleCard key={e.item.id} it={e.item} />
        const id = e.series.view.series.id
        const open = openId === id
        return (
          <Fragment key={id}>
            <SeriesCard series={e.series} filtered={filtered} open={open} onToggle={() => setOpenId(open ? undefined : id)} />
            {open && <SeriesPanel series={e.series} filtered={filtered} onClose={() => setOpenId(undefined)} />}
          </Fragment>
        )
      })}
    </div>
  )
}
