import { Link } from "@tanstack/react-router"
import { cn } from "@/lib/utils"
import type { LibraryItem } from "./api"
import { mediaMeta, statusLabel } from "./api"
import { Poster, Progress, StatusDot } from "./bits"
import { kindInfo } from "./kinds"

export type ViewMode = "gallery" | "list" | "table"

export type Entry = { kind: "item"; item: LibraryItem }

const meta = mediaMeta
const prop = (it: LibraryItem, key: string) => (it.properties as Record<string, unknown>)[key]

function progressText(it: LibraryItem) {
  if (it.type === "show") return `${it.episodes_watched}/${it.episodes_aired} episodes`
  const page = prop(it, "current_page"),
    pages = meta(it, "pages")
  if (it.type === "book" && typeof page === "number")
    return typeof pages === "number" && pages > 0 ? `p. ${page} of ${pages}` : `p. ${page}`
  return null
}

const authors = (it: LibraryItem) => ((meta(it, "authors") as string[] | undefined) ?? []).join(", ")

// Saved articles: the page's picture across the top, the title, then the site and how long it takes to read.
function ArticleCards({ entries }: { entries: Entry[] }) {
  return (
    <div className="grid grid-cols-[repeat(auto-fill,minmax(250px,1fr))] gap-x-5 gap-y-7">
      {entries.map((en) => {
        if (en.kind !== "item") return null
        const it = en.item
        const site = typeof meta(it, "site") === "string" ? String(meta(it, "site")) : ""
        const minutes = meta(it, "reading_minutes")
        return (
          <Link key={it.id} to="/library/$id" params={{ id: it.id }} className="group flex flex-col gap-2">
            <Poster
              src={meta(it, "thumb")}
              title={it.title}
              kind="article"
              site={site || it.title}
              className="shadow-sm transition-transform group-hover:-translate-y-0.5 group-hover:shadow-md"
            />
            <div className="min-w-0">
              <div className="line-clamp-2 text-sm leading-snug font-medium">{it.title}</div>
              <div className="mt-1 flex items-center gap-1.5 text-xs text-muted-foreground">
                <StatusDot status={prop(it, "status")} />
                <span className="truncate">
                  {[site, typeof minutes === "number" ? `${minutes} min read` : "", statusLabel(prop(it, "status"), it.type)]
                    .filter(Boolean)
                    .join(" · ")}
                </span>
              </div>
            </div>
          </Link>
        )
      })}
    </div>
  )
}

export function CollectionSkeleton({ kind, mode }: { kind: string; mode: ViewMode }) {
  if (mode !== "gallery")
    return (
      <div className="divide-y rounded-xl border">
        {Array.from({ length: 8 }, (_, i) => (
          <div key={i} className="flex items-center gap-3 px-3 py-2.5">
            <div className="h-9 w-6 animate-pulse rounded-[3px] bg-muted" />
            <div className="h-3 w-1/3 animate-pulse rounded-[3px] bg-muted" />
          </div>
        ))}
      </div>
    )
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

export function CollectionView({ entries, mode }: { entries: Entry[]; mode: ViewMode }) {
  if (mode === "gallery" && entries.length > 0 && entries.every((en) => en.kind === "item" && en.item.type === "article")) {
    return <ArticleCards entries={entries} />
  }
  if (mode === "gallery") {
    return (
      <div className="grid grid-cols-[repeat(auto-fill,minmax(140px,1fr))] gap-x-4 gap-y-6">
        {entries.map((en) => {
          const it = en.item
          return (
            <Link key={it.id} to="/library/$id" params={{ id: it.id }} className="group flex flex-col gap-2">
              <div className="relative">
                <Poster
                  src={meta(it, "thumb")}
                  title={it.title}
                  kind={it.type}
                  className="shadow-sm transition-transform group-hover:-translate-y-0.5 group-hover:shadow-md"
                />
              </div>
              {it.type === "show" && it.episodes_aired > 0 && <Progress done={it.episodes_watched} total={it.episodes_aired} />}
              {it.type === "book" && typeof prop(it, "current_page") === "number" && typeof meta(it, "pages") === "number" && (
                <Progress done={prop(it, "current_page") as number} total={meta(it, "pages") as number} />
              )}
              <div className="min-w-0">
                <div className="truncate text-sm font-medium">{it.title}</div>
                {it.type === "book" && authors(it) && <div className="truncate text-xs text-muted-foreground">{authors(it)}</div>}
                <div className="flex items-center gap-1.5 text-xs text-muted-foreground">
                  {prop(it, "status") ? <StatusDot status={prop(it, "status")} /> : null}
                  <span className="truncate">
                    {[prop(it, "status") ? statusLabel(prop(it, "status"), it.type) : "", meta(it, "year")].filter(Boolean).join(" · ")}
                  </span>
                </div>
              </div>
            </Link>
          )
        })}
      </div>
    )
  }

  if (mode === "list") {
    return (
      <div className="divide-y rounded-xl border">
        {entries.map((en) => {
          const it = en.item
          return (
            <Link key={it.id} to="/library/$id" params={{ id: it.id }} className="flex items-center gap-3 px-3 py-2 hover:bg-accent/40">
              <Poster src={meta(it, "thumb")} title={it.title} kind={it.type} className="w-9 shrink-0" />
              <div className="min-w-0 flex-1">
                <div className="flex items-baseline gap-2">
                  <span className="truncate font-medium">{it.title}</span>
                  {Boolean(meta(it, "year")) && <span className="text-xs text-muted-foreground">{String(meta(it, "year"))}</span>}
                  {it.type === "book" && authors(it) && <span className="truncate text-xs text-muted-foreground">{authors(it)}</span>}
                </div>
                <div className="flex items-center gap-1.5 text-xs text-muted-foreground">
                  <StatusDot status={prop(it, "status")} />
                  {statusLabel(prop(it, "status"), it.type)}
                  {progressText(it) && ` · ${progressText(it)}`}
                </div>
              </div>
            </Link>
          )
        })}
      </div>
    )
  }

  const progress = entries.some((en) => en.item.type === "show" || en.item.type === "book")
  return (
    <div className="overflow-x-auto rounded-xl border">
      <table className="w-full text-sm">
        <thead className="bg-muted/40 text-left text-xs text-muted-foreground">
          <tr>
            <th className="px-3 py-2 font-medium">Title</th>
            <th className="px-3 py-2 font-medium">Year</th>
            <th className="px-3 py-2 font-medium">Status</th>
            {progress && <th className="px-3 py-2 font-medium">Progress</th>}
          </tr>
        </thead>
        <tbody className="divide-y">
          {entries.map((en) => {
            const it = en.item
            return (
              <tr key={it.id} className="hover:bg-accent/40">
                <td className="max-w-72 truncate px-3 py-2 font-medium">
                  <Link to="/library/$id" params={{ id: it.id }} className="hover:underline">
                    {it.title}
                  </Link>
                </td>
                <td className="px-3 py-2 text-muted-foreground tabular-nums">{String(meta(it, "year") || "")}</td>
                <td className="px-3 py-2">
                  <span className="flex items-center gap-1.5">
                    <StatusDot status={prop(it, "status")} />
                    {statusLabel(prop(it, "status"), it.type)}
                  </span>
                </td>
                {progress && <td className="px-3 py-2 text-muted-foreground tabular-nums">{progressText(it) ?? ""}</td>}
              </tr>
            )
          })}
        </tbody>
      </table>
    </div>
  )
}
