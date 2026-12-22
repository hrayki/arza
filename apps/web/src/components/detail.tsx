import { Children, useLayoutEffect, useRef, useState, type CSSProperties, type ReactNode } from "react"
import { cn } from "@/lib/utils"

export function Detail({
  picture,
  title,
  next,
  rail,
  children,
}: {
  picture?: ReactNode
  title: ReactNode
  next?: ReactNode
  rail?: ReactNode
  children: ReactNode
}) {
  return (
    <div className="@container">
      <div className="mx-auto flex max-w-5xl flex-col gap-5 @3xl:grid @3xl:grid-cols-[14rem_minmax(0,1fr)] @3xl:items-start @3xl:gap-x-10 @3xl:gap-y-0">
        <div className="flex flex-col gap-4 @max-3xl:contents">
          {picture && <div className="@max-3xl:order-1">{picture}</div>}
          {rail && <div className="flex flex-col gap-3 @max-3xl:order-4 @max-3xl:flex-row @max-3xl:flex-wrap">{rail}</div>}
        </div>
        <div className="min-w-0 @max-3xl:contents">
          <div className="min-w-0 @max-3xl:order-2">{title}</div>
          {next && <div className="mt-6 min-w-0 empty:hidden @max-3xl:order-3 @max-3xl:mt-0">{next}</div>}
          <div className="@container mt-6 min-w-0 @max-3xl:order-5 @max-3xl:mt-1">{children}</div>
        </div>
      </div>
    </div>
  )
}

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
        <button
          onClick={() => setOpen(!open)}
          className="relative mt-1 text-[13px] leading-5 font-medium text-muted-foreground before:absolute before:-inset-x-2 before:-inset-y-1 hover:text-foreground max-md:before:-inset-y-3"
        >
          {open ? "Show less" : "Read more"}
        </button>
      )}
    </div>
  )
}
