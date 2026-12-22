import type { ReactNode } from "react"

export const Field = ({ label, children }: { label: string; children: ReactNode }) => (
  <div className="flex gap-3">
    <span className="w-18 shrink-0 text-[13px] leading-9 text-muted-foreground max-md:leading-11">{label}</span>
    <div className="flex min-w-0 flex-1 flex-wrap items-center gap-2">{children}</div>
  </div>
)
