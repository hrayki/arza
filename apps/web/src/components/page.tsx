import { Link, useRouterState, type LinkProps } from "@tanstack/react-router"
import { ArrowDownWideNarrow, Bot, ChevronLeft, ChevronRight, Search } from "lucide-react"
import type { ComponentProps, ReactNode } from "react"
import { find } from "@/components/finding"
import { useInvited, useOffered, type PageAct } from "@/components/page-acts"
import { usePageName, usePageNames } from "@/components/places"
import { Sideways } from "@/components/sideways"
import { Button } from "@/components/ui/button"
import { Select } from "@/components/ui/select"
import { useCameFrom } from "@/lib/back"
import { counted, cn } from "@/lib/utils"

type Opens = Pick<LinkProps, "to" | "params" | "search">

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
    <header className="flex h-11 shrink-0 items-center gap-2 px-4 text-xs text-muted-foreground max-md:h-12 max-md:border-b max-md:pr-1 max-md:pl-1.5 print:hidden">
      {back}
      <div className="ml-auto flex shrink-0 items-center gap-0.5 max-md:gap-0">
        {children}
        <button onClick={() => find({ words: "" })} aria-label="Search or add" title="Search or add" className={cn(barButton, "md:hidden")}>
          <Search />
        </button>
      </div>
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
    className ??
    "flex h-7 min-w-0 items-center gap-1 rounded-md pr-2 pl-1 hover:bg-accent hover:text-foreground max-md:h-11 max-md:text-[15px] max-md:text-foreground"
  const name = from ? (named(new URL(from.href, window.location.origin).pathname) ?? from.label) : ((to && named(to)) ?? label)
  const body = iconOnly ? (
    <ChevronLeft className="size-5" />
  ) : (
    <>
      <ChevronLeft className="size-3.5 shrink-0 max-md:size-5" />
      <span className="truncate">{name}</span>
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
  "flex h-7 items-center gap-1.5 rounded-md px-2 text-xs text-muted-foreground hover:bg-accent hover:text-foreground disabled:pointer-events-none disabled:opacity-50 max-md:h-11 max-md:min-w-11 max-md:justify-center max-md:px-2 max-md:text-[13px] [&_svg]:size-3.5 max-md:[&_svg]:size-5"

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
  level = 1,
  repeats,
  count,
  tabs,
  acts = [],
  tools,
  className,
}: {
  title: ReactNode
  level?: 1 | 2
  repeats?: boolean
  count?: number
  tabs?: HeaderTabs<T>
  acts?: PageAct[]
  tools?: ReactNode
  className?: string
}) {
  const named = usePageName()
  useOffered(acts)
  const invited = useInvited()
  const drawn = acts.filter((act) => !act.placed && act.key !== invited)
  const said = repeats ?? (typeof title === "string" && named.toLowerCase() === title.toLowerCase())
  const Title = level === 2 ? "h2" : "h1"
  return (
    <header
      data-lead=""
      className={cn(
        "mb-6 flex min-h-13 items-end gap-x-7 border-b max-md:mb-4 max-md:min-h-[45px]",
        said && !tabs && "max-md:mb-0 max-md:min-h-0 max-md:border-b-0",
        className,
      )}
    >
      <Title
        className={cn(
          "flex items-baseline gap-2.5 pb-3 font-serif text-[32px] leading-none font-medium tracking-tight whitespace-nowrap max-md:pb-2.5 max-md:text-[24px]",
          typeof title === "string" ? "shrink-0" : "min-w-0",
          said && "max-md:sr-only",
        )}
      >
        {title}
        {count !== undefined && (
          <span className="font-sans text-sm font-normal tracking-normal text-muted-foreground tabular-nums">{counted(count)}</span>
        )}
      </Title>
      {tabs && (
        <Sideways role="tablist" className="items-stretch gap-5 self-stretch max-md:-mx-4 max-md:flex-1 max-md:gap-0 max-md:px-2">
          {tabs.options.map(([k, label]) => (
            <button
              key={k}
              ref={tabs.value === k ? inView : undefined}
              role="tab"
              aria-selected={tabs.value === k}
              onClick={() => tabs.onChange(k)}
              className={cn(
                "flex shrink-0 items-end text-[15px] whitespace-nowrap max-md:px-2",
                tabs.value === k ? "font-medium text-foreground" : "text-muted-foreground hover:text-foreground",
              )}
            >
              <span className={cn("border-b-2 pb-2.5", tabs.value === k ? "border-rubric" : "border-transparent")}>{label}</span>
            </button>
          ))}
        </Sideways>
      )}
      {tools && <div className="ml-auto flex shrink-0 items-center gap-1 self-center md:not-last:-ml-5">{tools}</div>}
      {drawn.length > 0 && (
        <div className="ml-auto flex shrink-0 flex-row-reverse items-center gap-2 pb-2 max-md:hidden">
          {drawn.map(({ key, label, icon: Icon, run, title: about }, i) => (
            <Button key={key} size="sm" variant={i === 0 && !invited ? "default" : "outline"} title={about} onClick={run}>
              <Icon className="size-3.5" />
              {label}
            </Button>
          ))}
        </div>
      )}
    </header>
  )
}

export type Crumb = { key: string; title: string; className?: string } & Opens & DropProps

type DropProps = Pick<ComponentProps<"a">, "onDragOver" | "onDragLeave" | "onDrop">

export function Crumbs({ above, title }: { above: Crumb[]; title: ReactNode }) {
  const parent = above.at(-1)
  return (
    <span className="flex min-w-0 items-center gap-1.5">
      {parent && (
        <Link
          {...opens(parent)}
          aria-label={`Back to ${parent.title}`}
          className="-ml-3 flex size-11 shrink-0 items-center justify-center text-muted-foreground md:hidden"
        >
          <ChevronLeft className="size-5" />
        </Link>
      )}
      <nav aria-label="Folders above" className="flex min-w-0 items-center gap-1.5 text-muted-foreground max-md:hidden">
        {above.map(({ key, title, className, to, params, search, ...drop }) => (
          <span key={key} className="flex min-w-0 items-center gap-1.5">
            <Link {...{ to, params, search }} {...drop} className={cn("-my-1 truncate rounded-md py-1 hover:text-foreground", className)}>
              {title}
            </Link>
            <ChevronRight className="size-5 shrink-0" />
          </span>
        ))}
      </nav>
      <span className="-my-2 truncate py-2">{title}</span>
    </span>
  )
}

const opens = ({ to, params, search }: Opens): Opens => ({ to, params, search })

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
    <div data-lead="" className={cn("mb-6 flex min-h-9 items-center gap-3 max-md:mb-4 max-md:min-h-11", className)}>
      {children}
      {right && <div className="ml-auto flex shrink-0 items-center gap-2">{right}</div>}
    </div>
  )
}

const stepping = "size-8 max-md:size-11"

export function Stepper({ label, onStep, children }: { label: ReactNode; onStep: (dir: 1 | -1) => void; children?: ReactNode }) {
  return (
    <div className="-ml-2 flex items-center max-md:-ml-3">
      <Button variant="ghost" size="icon" className={stepping} onClick={() => onStep(-1)} aria-label="Previous">
        <ChevronLeft className="size-4" />
      </Button>
      <span className="min-w-32 text-center font-medium whitespace-nowrap max-sm:min-w-20">{label}</span>
      <Button variant="ghost" size="icon" className={stepping} onClick={() => onStep(1)} aria-label="Next">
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
  label = "Show",
}: {
  value: T
  options: readonly { id: T; label: ReactNode; count?: number }[]
  onChange: (v: T) => void
  label?: string
}) {
  return (
    <Sideways role="group" aria-label={label} className="-my-1.5 flex-1 gap-1.5 py-1.5 max-md:-ml-4 max-md:pl-4">
      {options.map((o) => (
        <button
          key={o.id}
          ref={value === o.id ? inView : undefined}
          onClick={() => onChange(o.id)}
          aria-pressed={value === o.id}
          className={cn(
            "relative h-7 shrink-0 rounded-full px-3 text-[13px] whitespace-nowrap max-md:h-8 max-md:before:absolute max-md:before:inset-x-0 max-md:before:-inset-y-1.5",
            value === o.id ? "bg-foreground text-background" : "bg-muted text-muted-foreground hover:text-foreground",
          )}
        >
          {o.label}
          {o.count !== undefined && <span className={cn("ml-1.5 tabular-nums", value === o.id && "opacity-75")}>{counted(o.count)}</span>}
        </button>
      ))}
    </Sideways>
  )
}

export function SortBy<T extends string>({
  value,
  options,
  onChange,
}: {
  value: T
  options: { value: T; label: string }[]
  onChange: (v: T) => void
}) {
  return (
    <Select
      value={value}
      onChange={(v) => v && onChange(v)}
      size="sm"
      align="end"
      aria-label="Sort by"
      phoneIcon={<ArrowDownWideNarrow className="size-4.5" />}
      options={options}
    />
  )
}

export function Tag({ children }: { children: ReactNode }) {
  return <span className="rounded-full border px-2 py-0.5 text-xs text-muted-foreground">{children}</span>
}

export function ByAI({ children }: { children: ReactNode }) {
  return (
    <span className="flex shrink-0 items-center gap-1 rounded-full bg-verdigris/12 px-2 py-px text-xs text-verdigris">
      <Bot className="size-3.5" />
      {children}
    </span>
  )
}

export function SectionTitle({
  note,
  action,
  className,
  children,
  to,
  params,
  search,
}: { note?: ReactNode; action?: ReactNode; className?: string; children: ReactNode } & Opens) {
  return (
    <div className={cn("mb-3 flex min-h-7 items-baseline gap-2.5", className)}>
      <h2 className="min-w-0 font-serif text-[20px] leading-7 font-medium lining-nums">
        {to ? (
          <Link
            to={to}
            params={params}
            search={search}
            className="group/title relative -my-2 flex items-center gap-1 py-2 max-md:before:absolute max-md:before:-inset-y-1 max-md:before:inset-x-0"
          >
            {children}
            <ChevronRight className="mt-0.5 size-4 shrink-0 text-muted-foreground group-hover/title:text-foreground" />
          </Link>
        ) : (
          children
        )}
      </h2>
      {note && <span className="truncate text-[13px] text-muted-foreground tabular-nums">{note}</span>}
      {action && <div className="ml-auto flex shrink-0 items-center gap-1 self-center text-[13px] text-muted-foreground">{action}</div>}
    </div>
  )
}

export function Section({
  title,
  className,
  children,
  ...heading
}: { title: ReactNode; note?: ReactNode; action?: ReactNode; className?: string; children: ReactNode } & Opens) {
  return (
    <section className={cn("mt-10 first:mt-0 max-md:mt-8 [[data-lead]+&]:mt-0", className)}>
      {title && <SectionTitle {...heading}>{title}</SectionTitle>}
      {children}
    </section>
  )
}

export const listed = "-mx-2 flex min-h-9 items-center gap-3 rounded-md px-2 hover:bg-accent/50 max-md:min-h-11"
