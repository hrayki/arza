import { ChevronLeft, ChevronRight } from "lucide-react"
import type { ReactNode } from "react"
import { Button } from "@/components/ui/button"
import { cn } from "@/lib/utils"

export function Page({ bar, className, children }: { bar?: ReactNode; className?: string; children: ReactNode }) {
  return (
    <div className="flex h-full flex-col">
      {bar}
      <div className="min-h-0 flex-1 overflow-y-auto">
        <div className={cn("w-full px-10 pt-5 pb-16 max-md:px-4 max-md:pt-3 max-md:pb-24", className)}>{children}</div>
      </div>
    </div>
  )
}

type HeaderTabs<T extends string> = { value: T; options: readonly (readonly [T, ReactNode])[]; onChange: (v: T) => void }

export function PageHeader<T extends string = string>({
  title,
  count,
  tabs,
  description,
  actions,
  className,
}: {
  title: ReactNode
  count?: number
  tabs?: HeaderTabs<T>
  description?: ReactNode
  actions?: ReactNode
  className?: string
}) {
  return (
    <header className={cn("mb-6 max-md:mb-4", className)}>
      <div className="flex min-h-13 items-end gap-x-7 border-b max-md:min-h-11 max-md:gap-x-4">
        <h1 className="flex shrink-0 items-baseline gap-2.5 pb-3 font-serif text-[32px] leading-none font-medium tracking-tight whitespace-nowrap max-md:sr-only">
          {title}
          {count !== undefined && (
            <span className="font-sans text-sm font-normal tracking-normal text-muted-foreground tabular-nums">{count}</span>
          )}
        </h1>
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
        <div className="ml-auto flex shrink-0 items-center gap-2 pb-2 empty:hidden max-md:pb-1.5">{actions}</div>
      </div>
      {description && <p className="mt-3 max-w-2xl text-sm text-muted-foreground">{description}</p>}
    </header>
  )
}

export function PageTools({ left, right, className }: { left?: ReactNode; right?: ReactNode; className?: string }) {
  return (
    <div className={cn("mb-5 flex flex-wrap items-center gap-2", className)}>
      <div className="flex flex-wrap items-center gap-2">{left}</div>
      {right && <div className="ml-auto flex items-center gap-2">{right}</div>}
    </div>
  )
}

export function FilterChips<T extends string>({
  value,
  options,
  onChange,
}: {
  value: T
  options: readonly (readonly [T, string])[]
  onChange: (v: T) => void
}) {
  return (
    <div className="flex flex-wrap items-center gap-1.5">
      {options.map(([k, label]) => (
        <button
          key={k}
          type="button"
          onClick={() => onChange(k)}
          className={cn(
            "rounded-full px-3 py-1 text-xs transition-colors",
            value === k ? "bg-foreground text-background" : "bg-secondary text-muted-foreground hover:text-foreground",
          )}
        >
          {label}
        </button>
      ))}
    </div>
  )
}

export function Stepper({ label, onPrev, onNext }: { label: string; onPrev: () => void; onNext: () => void }) {
  return (
    <div className="inline-flex items-center gap-1 rounded-md border bg-card px-1 py-0.5">
      <Button variant="ghost" size="icon-xs" onClick={onPrev} aria-label="Previous">
        <ChevronLeft className="size-4" />
      </Button>
      <span className="min-w-28 text-center text-sm font-medium tabular-nums">{label}</span>
      <Button variant="ghost" size="icon-xs" onClick={onNext} aria-label="Next">
        <ChevronRight className="size-4" />
      </Button>
    </div>
  )
}

export function Card({
  title,
  actions,
  className,
  children,
}: {
  title?: ReactNode
  actions?: ReactNode
  className?: string
  children: ReactNode
}) {
  return (
    <section className={cn("rounded-xl border bg-card p-5 max-md:p-4", className)}>
      {(title || actions) && (
        <div className="mb-3 flex items-center justify-between gap-2">
          {title && <h2 className="font-serif text-[20px] font-medium tracking-tight">{title}</h2>}
          {actions}
        </div>
      )}
      {children}
    </section>
  )
}

export function EmptyState({ title, body, action }: { title: string; body?: string; action?: ReactNode }) {
  return (
    <div className="flex flex-col items-center justify-center rounded-xl border border-dashed py-14 text-center">
      <p className="font-serif text-[20px] text-foreground">{title}</p>
      {body && <p className="mt-1 max-w-md text-sm text-muted-foreground">{body}</p>}
      {action && <div className="mt-4">{action}</div>}
    </div>
  )
}
