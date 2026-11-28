import { ChevronRight } from "lucide-react"
import { useState } from "react"
import { cn } from "@/lib/utils"

export function SectionHeader({
  title,
  open,
  onToggle,
  children,
}: {
  title: string
  open: boolean
  onToggle: () => void
  children?: React.ReactNode
}) {
  return (
    <div className="group mt-2 mb-0.5 flex h-7 items-center gap-1 text-[11px] font-medium tracking-wide text-muted-foreground uppercase">
      <button
        onClick={onToggle}
        className="flex h-full flex-1 items-center gap-1 rounded-md pl-2 text-left hover:bg-sidebar-accent/60 hover:text-foreground"
      >
        <ChevronRight className={cn("size-3 transition-transform", open && "rotate-90")} />
        {title}
      </button>
      {children}
    </div>
  )
}

export function useSectionOpen(key: string): [boolean, (open: boolean) => void] {
  const [open, setOpen] = useState(() => {
    try {
      return localStorage.getItem(`arza.sidebar.${key}`) !== "closed"
    } catch {
      return true
    }
  })
  return [
    open,
    (next: boolean) => {
      setOpen(next)
      try {
        localStorage.setItem(`arza.sidebar.${key}`, next ? "open" : "closed")
      } catch {
        /* storage unavailable */
      }
    },
  ]
}
