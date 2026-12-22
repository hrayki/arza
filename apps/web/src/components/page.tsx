import { Link, useRouterState, type LinkProps } from "@tanstack/react-router"
import { ChevronLeft, ChevronRight } from "lucide-react"
import type { ComponentProps, ComponentType, ReactNode } from "react"
import { usePageName, usePageNames } from "@/components/places"
import { Button } from "@/components/ui/button"
import { useCameFrom } from "@/lib/back"
import { cn } from "@/lib/utils"

export function Page({
  bar,
  className,
  children,
  scroller,
}: {
  bar?: ReactNode
  className?: string
  children: ReactNode
  scroller?: Pick<ComponentProps<"div">, "ref" | "onScroll">
}) {
  return (
    <div className="flex h-full flex-col print:block print:h-auto">
      {bar}
      <div data-page="" className="min-h-0 flex-1 overflow-y-auto print:overflow-visible" {...scroller}>
        <div className={cn("w-full px-10 pt-5 pb-16 max-md:px-4 max-md:pt-2 max-md:pb-10", className)}>{children}</div>
      </div>
    </div>
  )
}

export function useToTop() {
  const path = useRouterState({ select: (s) => s.location.pathname })
  return (to: string) => {
    if (path === to) document.querySelector("[data-page]")?.scrollTo({ top: 0 })
  }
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
  label: string
  className?: string
  iconOnly?: boolean
} & Pick<LinkProps, "to" | "params" | "search">) {
  const from = useCameFrom()
  const named = usePageNames()
  const style =
    className ?? "flex h-7 items-center gap-1 rounded-md pr-2 pl-1 hover:bg-accent hover:text-foreground max-md:h-9 max-md:text-sm"
  const name = from ? (named(new URL(from.href, window.location.origin).pathname) ?? from.label) : ((to && named(to)) ?? label)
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
    <Link to={to} params={params} search={search} aria-label={iconOnly ? `Back to ${name}` : undefined} className={style}>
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

const inView = (tab: HTMLElement | null) => tab?.scrollIntoView({ block: "nearest", inline: "nearest" })

type HeaderTabs<T extends string> = { value: T | undefined; options: readonly (readonly [T, ReactNode])[]; onChange: (v: T) => void }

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
                ref={tabs.value === k ? inView : undefined}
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

export function Masthead({ title, beside, actions }: { title: string; beside?: ReactNode; actions?: ReactNode }) {
  return (
    <header className="mb-6 flex items-end gap-x-4 border-b pb-4 max-md:mb-3 max-md:gap-x-1 max-md:pt-2 max-md:pb-2.5">
      <h1 className="flex min-w-0 flex-wrap items-baseline gap-x-4 gap-y-3 font-serif leading-none font-medium tracking-tight">
        <span className="text-[44px] max-md:text-[40px]">{title}</span>
        {beside && <span className="text-[24px] text-muted-foreground max-md:w-full max-md:text-[20px]">{beside}</span>}
      </h1>
      {actions && <div className="ml-auto flex shrink-0 items-center gap-1 max-md:-mb-1.5 max-md:gap-0">{actions}</div>}
    </header>
  )
}

export function PageTools({ right, className, children }: { right?: ReactNode; className?: string; children?: ReactNode }) {
  return (
    <div className={cn("mb-6 flex min-h-8 flex-wrap items-center gap-x-3 gap-y-2 max-md:mb-4", className)}>
      {children}
      {right && <div className="ml-auto flex items-center gap-2">{right}</div>}
    </div>
  )
}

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

export function Tag({ children }: { children: ReactNode }) {
  return <span className="rounded-full border px-2 py-0.5 text-xs text-muted-foreground">{children}</span>
}

export function Section({
  title,
  to,
  search,
  action,
  className,
  children,
}: {
  title: ReactNode
  action?: ReactNode
  className?: string
  children: ReactNode
} & Pick<LinkProps, "to" | "search">) {
  return (
    <section className={cn("mt-10 first:mt-0", className)}>
      <SectionTitle action={action}>
        {to ? (
          <Link to={to} search={search} className="group/title -my-2 flex items-center gap-1 py-2">
            {title}
            <ChevronRight className="mt-0.5 size-4 text-faint group-hover/title:text-foreground" />
          </Link>
        ) : (
          title
        )}
      </SectionTitle>
      {children}
    </section>
  )
}

function SectionTitle({ action, children }: { action?: ReactNode; children: ReactNode }) {
  return (
    <div className="mb-3 flex min-h-7 items-center gap-2">
      <h2 className="font-serif text-xl leading-none font-medium">{children}</h2>
      {action && <div className="ml-auto flex items-center gap-1 text-xs text-muted-foreground">{action}</div>}
    </div>
  )
}

export const inlineField =
  "h-8 w-full rounded-md bg-transparent px-2 text-sm outline-none placeholder:text-muted-foreground/50 hover:bg-accent/60 focus:bg-accent/60 max-md:text-base"

export function Card({ title, children }: { title: ReactNode; children: ReactNode }) {
  return (
    <section className="border-t pt-5">
      <h2 className="mb-4 flex min-h-6 items-center font-serif text-[20px] leading-none font-medium">{title}</h2>
      {children}
    </section>
  )
}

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
