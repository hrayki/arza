import { Link } from "@tanstack/react-router"
import { Check } from "lucide-react"
import { useState, type ReactNode } from "react"
import type { BookEntity, UpNextItem, UpNextSeries } from "@/api/schema"
import { useActedShelf } from "@/features/home/acting"
import { upNext } from "@/features/home/shown"
import { useSteady } from "@/lib/steady"
import { cn } from "@/lib/utils"
import { episodeCode, useTitleActs } from "./acts"
import { coverOf, statusLabel, useUpNext, type MediaKind } from "./api"
import { Poster, Progress } from "./bits"

const numberOf = (s: UpNextSeries) => (s.label ? (/^\d+$/.test(s.label) ? `#${s.label}` : s.label) : `#${s.position}`)

export function MarkButton({ label, done, onClick }: { label: string; done?: boolean; onClick: () => void }) {
  return (
    <button
      title={label}
      aria-label={label}
      disabled={done}
      onClick={onClick}
      className={cn(
        "relative flex size-8 shrink-0 items-center justify-center rounded-full border text-muted-foreground transition-colors before:absolute before:-inset-1.5",
        done ? "border-foreground/40 bg-foreground/40 text-background" : "hover:bg-accent hover:text-foreground active:bg-accent",
      )}
    >
      <Check className="size-4" />
    </button>
  )
}

function BookPage({ book }: { book: BookEntity }) {
  const { turnTo } = useTitleActs()
  const [typed, setTyped] = useState<string | null>(null)
  const { current_page: page = 0 } = book.properties
  const { pages } = book.metadata
  const draft = typed ?? String(page || "")
  const commit = () => {
    if (typed === null) return
    const n = Math.max(0, Math.round(Number(typed) || 0))
    if (n !== page) turnTo(book, n)
    setTyped(null)
  }
  return (
    <label className="flex items-baseline gap-1">
      Page
      <input
        type="number"
        inputMode="numeric"
        enterKeyHint="done"
        min={0}
        max={pages}
        value={draft}
        placeholder="0"
        aria-label={`Page of ${book.title}`}
        onChange={(e) => setTyped(e.target.value)}
        onFocus={(e) => e.target.select()}
        onBlur={commit}
        onKeyDown={(e) => {
          if (e.key === "Enter") e.currentTarget.blur()
          if (e.key === "Escape") setTyped(null)
        }}
        style={{ width: `calc(${Math.max(draft.length, 2)}ch + 0.75rem)` }}
        className="[appearance:textfield] rounded-md bg-muted px-1.5 py-0.5 text-center text-foreground tabular-nums outline-none hover:bg-accent focus:bg-accent focus:ring-1 focus:ring-ring max-md:text-base [&::-webkit-inner-spin-button]:appearance-none"
      />
      {pages ? <span className="tabular-nums">of {pages}</span> : null}
    </label>
  )
}

type Told = { name: ReactNode; about: ReactNode; done: number; total: number; mark?: { label: string; done?: boolean; run: () => void } }

export function useTold(u: UpNextItem): Told {
  const { watched, finish } = useTitleActs()
  const { item, series, next_episode: episode } = u
  const page = (children: ReactNode, className?: string) => (
    <Link to="/library/$id" params={{ id: item.id }} className={cn("hover:underline", className)}>
      {children}
    </Link>
  )
  if (episode) {
    const heard = item.type === "podcast"
    const code = episodeCode(u, episode)
    return {
      name: page(item.title),
      about: [code, episode.title].filter(Boolean).join(" · "),
      done: u.watched,
      total: u.total,
      mark: {
        label: `Mark ${code || episode.title} ${heard ? "listened" : "watched"}`,
        done: episode.properties.done,
        run: () => watched(u, episode),
      },
    }
  }
  const mark = item.type === "show" || item.type === "podcast" ? undefined : { label: markLabel(item), run: () => finish(item, u) }
  if (item.type === "book" && item.properties.status === "in_progress")
    return {
      name: page(item.title),
      about: <BookPage book={item} />,
      done: item.properties.current_page ?? 0,
      total: item.metadata.pages ?? 0,
      mark,
    }
  if (!series) return { name: page(item.title), about: statusLabel(item.properties.status, item.type), done: 0, total: 0, mark }
  return {
    name: (
      <Link to="/library/series/$id" params={{ id: series.id }} className="hover:underline">
        {series.title}
      </Link>
    ),
    about: page(
      <>
        <span className="tabular-nums">{numberOf(series)}</span> {item.title}
      </>,
    ),
    done: series.done,
    total: series.total,
    mark,
  }
}

const markLabel = (item: UpNextItem["item"]) => `Mark ${item.title} ${statusLabel("done", item.type).toLowerCase()}`

export function UpNext({ kind }: { kind?: MediaKind }) {
  const { data } = useUpNext()
  const acted = useActedShelf(data)
  const steady = useSteady(upNext(acted ?? []), (u) => u.item.id)
  const shown = steady.filter((u) => !kind || u.item.type === kind)
  if (!shown.length) return null
  return (
    <section className="mt-6">
      <h2 className="mb-2 text-sm font-semibold">Up next</h2>
      <div className="flex gap-3 overflow-x-auto pb-2">
        {shown.map((u) => (
          <Shelved key={u.item.id} u={u} />
        ))}
      </div>
    </section>
  )
}

function Shelved({ u }: { u: UpNextItem }) {
  const { name, about, done, total, mark } = useTold(u)
  return (
    <div className="flex w-72 shrink-0 gap-3 rounded-xl border p-2.5">
      <Link to="/library/$id" params={{ id: u.item.id }} className="w-14 shrink-0" tabIndex={-1}>
        <Poster src={coverOf(u.item)} title={u.item.title} kind={u.item.type} />
      </Link>
      <div className="flex min-w-0 flex-1 flex-col">
        <div className="truncate text-sm font-medium">{name}</div>
        <div className="truncate text-xs text-muted-foreground">{about}</div>
        {total > 0 && <Progress done={done} total={total} className="mt-auto" />}
      </div>
      {mark && (
        <div className="self-center">
          <MarkButton label={mark.label} done={mark.done} onClick={mark.run} />
        </div>
      )}
    </div>
  )
}
