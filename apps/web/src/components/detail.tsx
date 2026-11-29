import { Children, useLayoutEffect, useRef, useState, type CSSProperties, type ReactNode } from "react"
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
