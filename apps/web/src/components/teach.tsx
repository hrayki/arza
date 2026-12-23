import type { LucideIcon } from "lucide-react"
import type { ReactNode } from "react"
import { useInvites, type PageAct } from "@/components/page-acts"
import { Button } from "@/components/ui/button"

export function Teach({
  icon: Icon,
  title,
  children,
  act,
  actions,
  className,
}: {
  icon?: LucideIcon
  title: string
  children?: ReactNode
  act?: PageAct
  actions?: ReactNode
  className?: string
}) {
  useInvites(act?.key)
  return (
    <section className={className}>
      <div className="flex items-start gap-3">
        {Icon && (
          <div className="flex size-9 shrink-0 items-center justify-center rounded-full bg-muted max-sm:hidden">
            <Icon className="size-4 text-muted-foreground" />
          </div>
        )}
        <div className="min-w-0 flex-1">
          <h2 className="font-serif text-[20px] leading-tight font-medium">{title}</h2>
          {children && <div className="mt-1 max-w-2xl text-sm text-muted-foreground">{children}</div>}
          {(act || actions) && (
            <div className="mt-4 flex flex-wrap gap-2">
              {act && (
                <Button size="sm" onClick={act.run}>
                  <act.icon className="size-3.5" /> {act.label}
                </Button>
              )}
              {actions}
            </div>
          )}
        </div>
      </div>
    </section>
  )
}
