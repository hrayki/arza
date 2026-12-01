import { Link } from "@tanstack/react-router"
import { ChevronLeft, ChevronRight } from "lucide-react"
import { createContext, useContext, useMemo, useState, type ComponentProps, type ComponentType, type ReactNode } from "react"
import { createPortal } from "react-dom"
import { usePageName, usePageNames } from "@/components/places"
import { Button } from "@/components/ui/button"
import { useCameFrom } from "@/lib/back"
import { cn } from "@/lib/utils"

const ActionsSlot = createContext<{ slot: HTMLElement | null; set: (el: HTMLElement | null) => void } | null>(null)

/** A page: it fills the space beside the list, the same padding on every page. */
export function Page({ bar, className, children }: { bar?: ReactNode; className?: string; children: ReactNode }) {
  const [slot, set] = useState<HTMLElement | null>(null)
  return (
    <ActionsSlot value={useMemo(() => ({ slot, set }), [slot])}>
      <div className="flex h-full flex-col print:block print:h-auto">
        {bar}
        <div className="min-h-0 flex-1 overflow-y-auto print:overflow-visible">
          <div className={cn("w-full px-10 pt-5 pb-16 max-md:px-4 max-md:pt-2 max-md:pb-10", className)}>{children}</div>
        </div>
      </div>
    </ActionsSlot>
  )
}

/** What can be done on the page, from wherever in it the buttons' state lives: they're drawn in the header's right. */
export function PageActions({ children }: { children: ReactNode }) {
  const slot = useContext(ActionsSlot)?.slot
  return slot ? createPortal(children, slot) : null
}

export function TopBar({ back, children }: { back?: ReactNode; children?: ReactNode }) {
  return (
    <header className="flex h-11 shrink-0 items-center gap-2 px-4 text-xs text-muted-foreground max-md:px-2">
      {back}
      <div className="ml-auto flex items-center gap-0.5">{children}</div>
    </header>
  )
}

export function BackLink({
  to,
  params,
  search,
  label,
  className,
  iconOnly,
}: {
  to: string
  params?: Record<string, string>
  search?: Record<string, string>
  label: string
  className?: string
  iconOnly?: boolean
}) {
  const from = useCameFrom()
  const named = usePageNames()
  const style =
    className ?? "flex h-7 items-center gap-1 rounded-md pr-2 pl-1 hover:bg-accent hover:text-foreground max-md:h-9 max-md:text-sm"
  const name = from ? (named(new URL(from.href, window.location.origin).pathname) ?? from.label) : (named(to) ?? label)
  const body = iconOnly ? (
    <ChevronLeft className="size-5" />
  ) : (
    <>
      <ChevronLeft className="size-3.5 max-md:size-4" />
      {name}
    </>
  )
  if (from)
    return (
      <a
        href={from.href}
        aria-label={iconOnly ? `Back to ${name}` : undefined}
        onClick={(e) => {
          if (e.metaKey || e.ctrlKey || e.shiftKey || e.button !== 0) return
          e.preventDefault()
          from.go()
        }}
        className={style}
      >
        {body}
      </a>
    )
  return (
    <Link
      to={to as "/"}
      params={params as never}
      search={search as never}
      aria-label={iconOnly ? `Back to ${name}` : undefined}
      className={style}
    >
      {body}
    </Link>
  )
}

export const barButton =
  "flex h-7 items-center gap-1.5 rounded-md px-2 text-xs text-muted-foreground hover:bg-accent hover:text-foreground disabled:pointer-events-none disabled:opacity-50 max-md:h-9 max-md:px-2.5 [&_svg]:size-3.5 max-md:[&_svg]:size-4"

export function BarButton({
  icon,
  label,
  showLabel = true,
  className,
  ...props
}: ComponentProps<"button"> & { icon: ReactNode; label: string; showLabel?: boolean }) {
  return (
    <button title={label} aria-label={label} className={cn(barButton, className)} {...props}>
      {icon}
      {showLabel && <span className="max-md:hidden">{label}</span>}
    </button>
  )
}

type HeaderTabs<T extends string> = { value: T; options: readonly (readonly [T, ReactNode])[]; onChange: (v: T) => void }

/**
 * The top of every page, the same on each: its title, the views it has as tabs beside the title, what can be done on
 * the right (or the page's answer in a sentence), and a rule under them. A phone's top bar already names the page, so
 * the title isn't drawn twice there.
 */
export function PageHeader<T extends string = string>({
  title,
  plain,
  level = 1,
  repeats,
  count,
  counted = "kept",
  tabs,
  note,
  description,
  actions,
  className,
}: {
  title: ReactNode
  plain?: boolean
  level?: 1 | 2
  repeats?: boolean
  count?: number
  counted?: string
  tabs?: HeaderTabs<T>
  note?: ReactNode
  description?: ReactNode
  actions?: ReactNode
  className?: string
}) {
  const named = usePageName()
  const slots = useContext(ActionsSlot)
  const said = repeats ?? (typeof title === "string" && named.toLowerCase() === title.toLowerCase())
  const Title = plain ? "div" : level === 2 ? "h2" : "h1"
  return (
    <header className={cn("mb-6 max-md:mb-4", className)}>
      <div className="flex min-h-13 items-end gap-x-7 border-b max-md:min-h-11 max-md:gap-x-4">
        <Title
          className={cn(
            "flex items-baseline gap-2.5 pb-3 font-serif text-[32px] leading-none font-medium tracking-tight whitespace-nowrap max-md:pb-2.5 max-md:text-[24px]",
            typeof title === "string" ? "shrink-0" : "min-w-0",
            said && "max-md:sr-only",
          )}
        >
          {title}
          {count !== undefined && (
            <span className="font-sans text-sm font-normal tracking-normal text-muted-foreground tabular-nums max-md:hidden">{count}</span>
          )}
        </Title>
        {tabs && (
          <div role="tablist" className="flex min-w-0 items-stretch gap-5 self-stretch overflow-x-auto [scrollbar-width:none] max-md:gap-4">
            {tabs.options.map(([k, label]) => (
              <button
                key={k}
                role="tab"
                aria-selected={tabs.value === k}
                onClick={() => tabs.onChange(k)}
                className={cn(
                  "relative flex shrink-0 items-end pb-3 text-[15px] whitespace-nowrap max-md:pb-2.5",
                  tabs.value === k ? "font-medium text-foreground" : "text-muted-foreground hover:text-foreground",
                )}
              >
                {label}
                {tabs.value === k && <span className="absolute inset-x-0 -bottom-px h-0.5 bg-rubric" />}
              </button>
            ))}
          </div>
        )}
        {said && !tabs && count !== undefined && count > 0 && (
          <span className="pb-2.5 text-sm text-muted-foreground tabular-nums md:hidden">
            {count} {counted}
          </span>
        )}
        {note && <p className="ml-auto min-w-0 pb-2.5 font-serif text-[20px] leading-tight text-muted-foreground max-md:hidden">{note}</p>}
        <div
          ref={slots?.set}
          className={cn("flex shrink-0 items-center gap-2 pb-2 empty:hidden max-md:pb-1.5", note ? "md:ml-2" : "ml-auto", "max-md:ml-auto")}
        >
          {actions}
        </div>
      </div>
      {note && <p className="mt-2.5 font-serif text-[18px] leading-snug text-muted-foreground md:hidden">{note}</p>}
      {description && <p className="mt-3 max-w-2xl text-sm text-muted-foreground">{description}</p>}
    </header>
  )
}

/** The row under a page's header that shapes what's shown: its filters or its place in time on the left, how it's
 * sorted and laid out on the right. */
export function PageTools({ right, className, children }: { right?: ReactNode; className?: string; children?: ReactNode }) {
  return (
    <div className={cn("mb-6 flex min-h-8 flex-wrap items-center gap-x-3 gap-y-2 max-md:mb-4", className)}>
      {children}
      {right && <div className="ml-auto flex items-center gap-2">{right}</div>}
    </div>
  )
}

/** The one way through time, in a page's tools row: back, where you are, forward. */
export function Stepper({ label, onStep, children }: { label: ReactNode; onStep: (dir: 1 | -1) => void; children?: ReactNode }) {
  return (
    <div className="-ml-2 flex items-center">
      <Button variant="ghost" size="icon" className="size-8 max-md:size-9" onClick={() => onStep(-1)} aria-label="Previous">
        <ChevronLeft className="size-4" />
      </Button>
      <span className="min-w-32 text-center font-medium whitespace-nowrap max-sm:min-w-20">{label}</span>
      <Button variant="ghost" size="icon" className="size-8 max-md:size-9" onClick={() => onStep(1)} aria-label="Next">
        <ChevronRight className="size-4" />
      </Button>
      {children}
    </div>
  )
}

/** The filters of a list, one of them on. */
export function FilterChips<T extends string>({
  value,
  options,
  onChange,
}: {
  value: T
  options: readonly { id: T; label: ReactNode; count?: number }[]
  onChange: (v: T) => void
}) {
  return (
    <div className="flex flex-wrap gap-1.5">
      {options.map((o) => (
        <button
          key={o.id}
          onClick={() => onChange(o.id)}
          aria-pressed={value === o.id}
          className={cn(
            "rounded-full px-3 py-1 text-xs",
            value === o.id ? "bg-foreground text-background" : "bg-muted text-muted-foreground hover:text-foreground",
          )}
        >
          {o.label}
          {o.count !== undefined && <span className="ml-1 opacity-60 tabular-nums">{o.count}</span>}
        </button>
      ))}
    </div>
  )
}

/** A word that describes a thing, like a genre: not pressed, only read. */
export function Tag({ children }: { children: ReactNode }) {
  return <span className="rounded-full border px-2 py-0.5 text-xs text-muted-foreground">{children}</span>
}

export function Section({
  title,
  action,
  className,
  children,
}: {
  title: ReactNode
  action?: ReactNode
  className?: string
  children: ReactNode
}) {
  return (
    <section className={cn("mt-10 first:mt-0", className)}>
      <SectionTitle action={action}>{title}</SectionTitle>
      {children}
    </section>
  )
}

function SectionTitle({ action, className, children }: { action?: ReactNode; className?: string; children: ReactNode }) {
  return (
    <div className={cn("mb-3 flex min-h-7 items-center gap-2", className)}>
      <h2 className="font-serif text-xl leading-none font-medium">{children}</h2>
      {action && <div className="ml-auto flex items-center gap-1 text-xs text-muted-foreground">{action}</div>}
    </div>
  )
}

export const inlineField =
  "h-8 w-full rounded-md bg-transparent px-2 text-sm outline-none placeholder:text-muted-foreground/50 hover:bg-accent/60 focus:bg-accent/60 max-md:text-base"

/** A part of a ledger's page: a rule, a title with at most one link or action beside it, and what it shows. */
export function Card({
  title,
  action,
  className,
  children,
}: {
  title?: ReactNode
  action?: ReactNode
  className?: string
  children: ReactNode
}) {
  return (
    <section className={cn("border-t pt-5", className)}>
      {(title || action) && (
        <div className="mb-4 flex min-h-6 items-center gap-2">
          {title && <h2 className="font-serif text-[20px] leading-none font-medium">{title}</h2>}
          {action && <div className="ml-auto flex items-center gap-1 text-xs text-muted-foreground">{action}</div>}
        </div>
      )}
      {children}
    </section>
  )
}

/** A small link in a card's title row that opens the whole of what the card previews. */
export function CardLink({ onClick, children }: { onClick: () => void; children: ReactNode }) {
  return (
    <button onClick={onClick} className="flex items-center gap-0.5 rounded-[3px] px-1 hover:text-foreground">
      {children}
      <ChevronRight className="size-3.5" />
    </button>
  )
}

/** A thing's icon on a soft wash of its colour, so a category or a metric is known by sight in every list. */
export function IconChip({
  icon: Icon,
  color,
  className,
}: {
  icon: ComponentType<{ className?: string }>
  color: string
  className?: string
}) {
  return (
    <span
      className={cn("flex size-9 shrink-0 items-center justify-center rounded-xl [&_svg]:size-4", className)}
      style={{ color, backgroundColor: `color-mix(in oklab, ${color} 14%, transparent)` }}
    >
      <Icon />
    </span>
  )
}
