import { format, parseISO } from "date-fns"
import { X } from "lucide-react"
import { Children, useLayoutEffect, useRef, useState, type ComponentType, type CSSProperties, type ReactNode } from "react"
import { cn } from "@/lib/utils"

/**
 * One thing's page: its picture, state and action in a narrow rail, what the page is for beside it, and in the margin
 * what Arza remembers about it and who changed it. Where there is no room the columns dissolve (contents) and their
 * parts are ordered picture, title, rail, page, margin.
 */
export function Detail({
  picture,
  title,
  rail,
  margin,
  children,
}: {
  picture?: ReactNode
  title: ReactNode
  rail?: ReactNode
  margin?: ReactNode
  children: ReactNode
}) {
  return (
    <div className="@container">
      <div
        className={cn(
          "mx-auto flex flex-col gap-5 @3xl:grid @3xl:grid-cols-[14rem_minmax(0,1fr)] @3xl:items-start @3xl:gap-x-10 @3xl:gap-y-0",
          margin ? "max-w-[76rem] @6xl:grid-cols-[14rem_minmax(0,1fr)_16.5rem]" : "max-w-5xl",
        )}
      >
        <div className="flex flex-col gap-4 @max-3xl:contents">
          {picture && <div className="@max-3xl:order-1">{picture}</div>}
          {rail && <div className="flex flex-col gap-3 @max-3xl:order-3 @max-3xl:mx-auto @max-3xl:w-full @max-3xl:max-w-md">{rail}</div>}
        </div>
        <div className="min-w-0 @max-3xl:contents">
          <div className="min-w-0 @max-3xl:order-2">{title}</div>
          <div className="@container mt-6 min-w-0 @max-3xl:order-4 @max-3xl:mt-1">{children}</div>
        </div>
        {margin && (
          <aside className="min-w-0 empty:hidden @max-6xl:col-start-2 @max-6xl:mt-10 @max-3xl:order-5 @max-3xl:mt-4 @6xl:mt-2 @6xl:border-l @6xl:pl-6">
            {margin}
          </aside>
        )}
      </div>
    </div>
  )
}

/** A few facts side by side, each a small label over its value. */
export function Facts({ className, children }: { className?: string; children: ReactNode }) {
  const cells = Children.toArray(children).length
  if (cells === 0) return null
  return (
    <dl
      style={{ "--cols": Math.min(cells, 4) } as CSSProperties}
      className={cn(
        "grid grid-cols-2 gap-px overflow-hidden border-y bg-border sm:grid-cols-[repeat(var(--cols),minmax(0,1fr))]",
        className,
      )}
    >
      {children}
    </dl>
  )
}

export function Fact({ label, children }: { label: ReactNode; children: ReactNode }) {
  return (
    <div className="min-w-0 bg-background px-3 py-2.5 max-sm:odd:pl-0 max-sm:last:odd:col-span-2 sm:[&:nth-child(4n+1)]:pl-0">
      <dt className="text-xs text-muted-foreground">{label}</dt>
      <dd className="mt-0.5 min-w-0 text-sm font-medium">{children}</dd>
    </div>
  )
}

/** Long text cut to a few lines, with More to read the rest. */
export function Clamp({ text, className }: { text: string; className?: string }) {
  const ref = useRef<HTMLParagraphElement>(null)
  const [open, setOpen] = useState(false)
  const [long, setLong] = useState(false)
  useLayoutEffect(() => {
    const el = ref.current
    if (el && !open) setLong(el.scrollHeight > el.clientHeight + 1)
  }, [text, open])
  return (
    <div className={className}>
      <p ref={ref} className={cn("max-w-prose text-sm leading-relaxed whitespace-pre-line text-muted-foreground", !open && "line-clamp-3")}>
        {open ? text : text.replace(/\s*\n+\s*/g, " ")}
      </p>
      {(long || open) && (
        <button onClick={() => setOpen(!open)} className="mt-1 text-xs font-medium text-muted-foreground hover:text-foreground">
          {open ? "Show less" : "Read more"}
        </button>
      )}
    </div>
  )
}

export type HistoryRow = {
  key: string
  date: string
  at?: string
  icon: ComponentType<{ className?: string }>
  text: ReactNode
  note?: ReactNode
  onOpen?: () => void
  onRemove?: () => void
}

/** What happened with a thing, newest first: each time it was read or watched, what quotes it and what mentions it. */
export function History({ rows, className }: { rows: HistoryRow[]; className?: string }) {
  if (rows.length === 0) return null
  const day = (r: HistoryRow) => format(parseISO(r.date), "yyyy-MM-dd")
  const sorted = [...rows].sort((a, b) => day(b).localeCompare(day(a)) || (b.at ?? b.date).localeCompare(a.at ?? a.date))
  return (
    <section className={className}>
      <h2 className="mb-2 font-serif text-xl leading-none font-medium">History</h2>
      <ul className="divide-y border-y">
        {sorted.map((r) => {
          const body = (
            <>
              <span className="min-w-0">{r.text}</span>
              {r.note && <span className="ml-2 text-xs text-muted-foreground">{r.note}</span>}
            </>
          )
          return (
            <li key={r.key} className="group flex items-start gap-3 py-2.5 text-sm">
              <time dateTime={r.date} className="w-22 shrink-0 pt-0.5 text-xs text-muted-foreground tabular-nums">
                {format(parseISO(r.date), "d MMM yyyy")}
              </time>
              <r.icon className="mt-0.5 size-3.5 shrink-0 text-muted-foreground" />
              {r.onOpen ? (
                <button onClick={r.onOpen} className="min-w-0 flex-1 text-left hover:underline">
                  {body}
                </button>
              ) : (
                <div className="min-w-0 flex-1">{body}</div>
              )}
              {r.onRemove && (
                <button
                  aria-label="Remove"
                  title="Remove"
                  onClick={r.onRemove}
                  className="-my-1 shrink-0 rounded-[3px] p-1.5 text-muted-foreground opacity-0 group-hover:opacity-100 hover:bg-accent hover:text-foreground"
                >
                  <X className="size-3.5" />
                </button>
              )}
            </li>
          )
        })}
      </ul>
    </section>
  )
}
