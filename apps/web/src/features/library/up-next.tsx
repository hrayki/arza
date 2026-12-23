import { Link } from "@tanstack/react-router"
import { Check } from "lucide-react"
import { useState, type ReactNode } from "react"
import type { BookEntity, UpNextItem, UpNextSeries } from "@/api/schema"
import { Section } from "@/components/page"
import { Button } from "@/components/ui/button"
import { useActedShelf } from "@/features/home/acting"
import { upNext } from "@/features/home/shown"
import { useSteady } from "@/lib/steady"
import { cn } from "@/lib/utils"
import { episodeCode, useTitleActs } from "./acts"
import { coverOf, statusLabel, useUpNext, type MediaKind } from "./api"
import { Poster, Progress } from "./bits"
import { kindInfo } from "./kinds"

const numberOf = (s: UpNextSeries) => (s.label ? (/^\d+$/.test(s.label) ? `#${s.label}` : s.label) : `#${s.position}`)

export function MarkButton({ label, done, onClick }: { label: string; done?: boolean; onClick: () => void }) {
  return (
    <button
      title={label}
      aria-label={label}
      disabled={done}
      onClick={onClick}
      className={cn(
        "relative flex size-8 shrink-0 items-center justify-center rounded-full border text-muted-foreground transition-colors before:absolute before:-inset-[7px]",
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
    <label className="relative flex items-baseline gap-1 max-md:before:absolute max-md:before:-inset-y-2 max-md:before:inset-x-0">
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

type Told = {
  name: ReactNode
  about: ReactNode
  done: number
  total: number
  counted?: boolean
  mark?: { label: string; done?: boolean; run: () => void }
}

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
      counted: true,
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

const atFirst = 6
const onPhone = 3

export function UpNext({ kind }: { kind?: MediaKind }) {
  const { data } = useUpNext()
  const acted = useActedShelf(data)
  const steady = useSteady(upNext(acted ?? []), (u) => u.item.id)
  const [all, setAll] = useState(false)
  const every = steady.filter((u) => !kind || u.item.type === kind)
  if (!every.length) return null
  const shown = all ? every : every.slice(0, atFirst)
  const more = every.length > atFirst ? "" : "md:hidden"
  return (
    <Section
      title="Up next"
      className="mb-9"
      action={
        every.length > onPhone && (
          <Button size="sm" variant="ghost" className={cn("-mr-2", more)} onClick={() => setAll(!all)}>
            {all ? "Show fewer" : `Show all ${every.length}`}
          </Button>
        )
      }
    >
      <ul className="grid grid-cols-[repeat(auto-fill,minmax(290px,1fr))] gap-3 max-md:grid-cols-1 max-md:gap-0 max-md:divide-y">
        {shown.map((u, i) => (
          <Next key={u.item.id} u={u} className={cn(!all && i >= onPhone && "max-md:hidden")} />
        ))}
      </ul>
    </Section>
  )
}

function Next({ u, className }: { u: UpNextItem; className?: string }) {
  const { name, about, done, total, counted, mark } = useTold(u)
  const { doneVerb } = kindInfo(u.item.type)
  return (
    <li
      className={cn(
        "flex min-w-0 gap-4 rounded-xl border bg-card p-3 max-md:rounded-none max-md:border-0 max-md:bg-transparent max-md:px-0 max-md:py-3.5",
        className,
      )}
    >
      <Link to="/library/$id" params={{ id: u.item.id }} className="flex w-20 shrink-0 items-center" tabIndex={-1} aria-hidden>
        <Poster src={coverOf(u.item)} title={u.item.title} kind={u.item.type} className="w-full shadow-sm" />
      </Link>
      <div className="flex min-h-30 min-w-0 flex-1 flex-col">
        <div className="line-clamp-2 font-serif text-[18px] leading-6 font-medium">{name}</div>
        <div className="mt-0.5 line-clamp-2 text-[13px] leading-5 text-muted-foreground">{about}</div>
        <div className="mt-auto flex items-center gap-3 pt-2">
          {mark && (
            <Button size="sm" variant="outline" disabled={mark.done} aria-label={mark.label} title={mark.label} onClick={mark.run}>
              <Check className="size-3.5" /> {doneVerb}
            </Button>
          )}
          {total > 0 && !counted && (
            <span className="ml-auto text-xs text-muted-foreground tabular-nums">
              {done} of {total}
            </span>
          )}
        </div>
        {total > 0 && <Progress done={done} total={total} className="mt-2.5" />}
      </div>
    </li>
  )
}
