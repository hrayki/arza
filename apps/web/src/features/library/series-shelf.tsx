import { Link } from "@tanstack/react-router"
import { ChevronDown, ChevronRight, X } from "lucide-react"
import { useLayoutEffect, useRef, useState } from "react"
import { cn } from "@/lib/utils"
import type { TitleStatus } from "@/api/schema"
import { coverOf, statusLabel } from "./api"
import { Poster, Progress, StatusDot } from "./bits"
import { kindInfo } from "./kinds"
import { underway, type ShelfSeries } from "./shelf"

const cardId = (id: string) => `series-${id}`
const panelId = (id: string) => `series-${id}-members`

function countLine(s: ShelfSeries, filtered: boolean) {
  const kind = s.view.kind
  const plural = kindInfo(kind).plural.toLowerCase()
  if (filtered) return `${s.matching.length} of ${s.members.length} ${plural}`
  return `${s.members.length} ${plural} · ${s.done} ${statusLabel("done", kind).toLowerCase()}`
}

function NextLine({ s }: { s: ShelfSeries }) {
  const kind = s.view.kind
  const cur = s.current
  const [status, text]: [TitleStatus | undefined, string] = cur
    ? underway(cur.item)
      ? ["in_progress", `${statusLabel("in_progress", kind)}: ${cur.item.title}`]
      : [cur.item.properties.status, `Next: ${cur.item.title}`]
    : s.done === s.members.length
      ? ["done", `All ${statusLabel("done", kind).toLowerCase()}`]
      : ["dropped", statusLabel("dropped", kind)]
  return (
    <span className="flex items-center gap-1.5 text-xs text-muted-foreground">
      <StatusDot status={status} />
      <span className="truncate">{text}</span>
    </span>
  )
}

export function SeriesCard({
  series: s,
  filtered,
  open,
  onToggle,
}: {
  series: ShelfSeries
  filtered: boolean
  open: boolean
  onToggle: () => void
}) {
  const cover = s.current && s.matching.includes(s.current) ? s.current : s.matching[0]
  const at = s.members.indexOf(cover)
  const behind = [...s.members.slice(at + 1), ...s.members.slice(0, at)].slice(0, 2)
  return (
    <button
      type="button"
      id={cardId(s.view.series.id)}
      aria-expanded={open}
      aria-controls={open ? panelId(s.view.series.id) : undefined}
      onClick={onToggle}
      onKeyDown={(e) => {
        if (e.key === "Escape" && open) {
          e.stopPropagation()
          onToggle()
        }
      }}
      className="group flex flex-col gap-2 text-left"
    >
      <span className="relative block">
        {behind
          .map((m, i) => (
            <Poster
              key={m.item.id}
              src={coverOf(m.item)}
              title={m.item.title}
              kind={s.view.kind}
              className={cn("absolute shadow-sm brightness-90", i === 0 ? "inset-x-1.5 -top-1.5" : "inset-x-3 -top-3 brightness-75")}
            />
          ))
          .reverse()}
        <Poster
          src={coverOf(cover.item)}
          title={cover.item.title}
          kind={s.view.kind}
          className={cn(
            "shadow-sm transition-transform group-hover:-translate-y-0.5 group-hover:shadow-md",
            open && "-translate-y-0.5 shadow-md",
          )}
        />
      </span>
      <Progress done={s.done} total={s.members.length} />
      <span className="block min-w-0">
        <span className="flex items-center gap-1 text-sm font-medium">
          <span className="truncate">{s.view.series.title}</span>
          <ChevronDown
            className={cn("size-3.5 shrink-0 text-muted-foreground transition-transform group-hover:text-foreground", open && "rotate-180")}
          />
        </span>
        <span className="block truncate text-xs text-muted-foreground">{countLine(s, filtered)}</span>
        <NextLine s={s} />
      </span>
    </button>
  )
}

export function SeriesPanel({ series: s, filtered, onClose }: { series: ShelfSeries; filtered: boolean; onClose: () => void }) {
  const ref = useRef<HTMLElement>(null)
  const [notch, setNotch] = useState<number>()
  const title = s.view.series.title
  const id = s.view.series.id

  useLayoutEffect(() => {
    const panel = ref.current
    const card = document.getElementById(cardId(id))
    if (!panel || !card) return
    const place = () => {
      const p = panel.getBoundingClientRect()
      const c = card.getBoundingClientRect()
      setNotch(c.left + c.width / 2 - p.left)
    }
    place()
    const watch = new ResizeObserver(place)
    watch.observe(panel)
    return () => watch.disconnect()
  })

  useLayoutEffect(() => {
    const still = window.matchMedia("(prefers-reduced-motion: reduce)").matches
    ref.current?.scrollIntoView({ block: "nearest", behavior: still ? "auto" : "smooth" })
  }, [])

  const close = () => {
    onClose()
    document.getElementById(cardId(id))?.focus()
  }

  return (
    <section
      ref={ref}
      id={panelId(id)}
      aria-label={title}
      onKeyDown={(e) => {
        if (e.key !== "Escape") return
        e.stopPropagation()
        close()
      }}
      className="relative col-span-full scroll-mt-4 scroll-mb-24 rounded-xl border bg-card p-4 shadow-sm motion-safe:animate-in motion-safe:fade-in motion-safe:slide-in-from-top-1 sm:p-5"
    >
      {notch !== undefined && (
        <span
          aria-hidden
          className="absolute -top-[7px] size-3 -translate-x-1/2 rotate-45 border-t border-l bg-card"
          style={{ left: notch }}
        />
      )}
      <div className="mb-4 flex items-start gap-2">
        <div className="min-w-0 flex-1">
          <h3 className="truncate font-serif text-[20px] leading-tight font-medium">{title}</h3>
          <div className="mt-1 text-xs text-muted-foreground">{countLine(s, filtered)}</div>
        </div>
        <Link
          to="/library/series/$id"
          params={{ id: s.view.series.id }}
          className="flex h-8 shrink-0 items-center gap-0.5 rounded-md px-2 text-xs text-muted-foreground hover:bg-accent hover:text-foreground"
        >
          Series page
          <ChevronRight className="size-3.5" />
        </Link>
        <button
          type="button"
          onClick={close}
          aria-label={`Close ${title}`}
          className="flex size-8 shrink-0 items-center justify-center rounded-md text-muted-foreground hover:bg-accent hover:text-foreground"
        >
          <X className="size-4" />
        </button>
      </div>
      <ol className="grid grid-cols-[repeat(auto-fill,minmax(96px,1fr))] gap-x-3 gap-y-4 max-sm:grid-cols-3">
        {s.members.map((m) => {
          const { status } = m.item.properties
          const dim = filtered && !s.matching.includes(m)
          return (
            <li key={m.item.id} className={cn("min-w-0", dim && "opacity-50 hover:opacity-100 focus-within:opacity-100")}>
              <Link to="/library/$id" params={{ id: m.item.id }} className="group flex flex-col gap-1.5">
                <Poster
                  src={coverOf(m.item)}
                  title={m.item.title}
                  kind={m.item.type}
                  className="shadow-sm transition-transform group-hover:-translate-y-0.5 group-hover:shadow-md"
                />
                <span className="block min-w-0">
                  <span className="flex gap-1.5 text-xs font-medium">
                    <span className="shrink-0 text-muted-foreground tabular-nums">{m.number}</span>
                    <span className="truncate">{m.item.title}</span>
                  </span>
                  <span className="flex items-center gap-1.5 text-[11px] text-muted-foreground">
                    <StatusDot status={status} />
                    <span className="truncate">{statusLabel(status, m.item.type)}</span>
                  </span>
                </span>
              </Link>
            </li>
          )
        })}
      </ol>
    </section>
  )
}
