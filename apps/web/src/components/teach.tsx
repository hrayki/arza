import type { LucideIcon } from "lucide-react"
import type { ReactNode } from "react"
import { cn } from "@/lib/utils"

/**
 * What an empty page shows: one line on what goes here and the page's own way to add something.
 */
export function Teach({
  icon: Icon,
  title,
  children,
  actions,
  className,
}: {
  icon?: LucideIcon
  title: string
  children?: ReactNode
  actions?: ReactNode
  className?: string
}) {
  return (
    <section className={cn("border-t pt-5", className)}>
      <div className="flex items-start gap-3">
        {Icon && (
          <div className="flex size-9 shrink-0 items-center justify-center rounded-full bg-muted max-sm:hidden">
            <Icon className="size-4 text-muted-foreground" />
          </div>
        )}
        <div className="min-w-0 flex-1">
          <h2 className="font-serif text-[20px] leading-tight font-medium">{title}</h2>
          {children && <div className="mt-1 max-w-2xl text-sm text-muted-foreground">{children}</div>}
          {actions && <div className="mt-4 flex flex-wrap gap-2">{actions}</div>}
        </div>
      </div>
    </section>
  )
}
