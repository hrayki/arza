import { addDays, format, parseISO } from "date-fns"
import { ChevronLeft, ChevronRight } from "lucide-react"
import type { ReactNode } from "react"
import { Button } from "@/components/ui/button"
import { cn } from "@/lib/utils"

const iso = (d: Date) => format(d, "yyyy-MM-dd")
const todayIso = () => iso(new Date())

/** A week as seven days to tap, each with a ring for how the day went (its calories, whether you trained). */
export function WeekStrip({
  monday,
  date,
  onDate,
  mark,
}: {
  monday: Date
  date: string
  onDate: (d: string) => void
  mark: (d: string) => { share: number; color: string; label?: string }
}) {
  const now = todayIso()
  const week = Array.from({ length: 7 }, (_, i) => iso(addDays(monday, i)))
  const next = iso(addDays(monday, 7))
  return (
    <div className="flex items-center gap-1 max-md:w-full">
      <Button
        size="icon"
        variant="ghost"
        className="size-8 shrink-0"
        aria-label="Week before"
        onClick={() => onDate(iso(addDays(monday, -7)))}
      >
        <ChevronLeft className="size-4" />
      </Button>
      <div className="flex gap-1 max-md:flex-1 max-md:justify-between">
        {week.map((d) => {
          const future = d > now
          const m = future ? { share: 0, color: "" } : mark(d)
          const on = d === date
          return (
            <button
              key={d}
              disabled={future}
              onClick={() => onDate(d)}
              aria-current={on ? "date" : undefined}
              aria-label={`${format(parseISO(d), "EEEE d MMMM")}${m.label ? `, ${m.label}` : ""}`}
              className={cn(
                "flex w-11 flex-col items-center gap-1 rounded-xl py-1.5 text-xs disabled:opacity-35 max-md:w-auto max-md:flex-1",
                on ? "bg-foreground text-background" : "hover:bg-accent",
              )}
            >
              <span className={on ? "text-background/70" : "text-muted-foreground"}>{format(parseISO(d), "EEEEE")}</span>
              <Ring
                share={m.share}
                size={28}
                stroke={2.5}
                color={m.color}
                track={on ? "color-mix(in oklab, var(--background) 25%, transparent)" : undefined}
              >
                <span className={cn("font-medium tabular-nums", d === now && !on && "text-today")}>{format(parseISO(d), "d")}</span>
              </Ring>
            </button>
          )
        })}
      </div>
      <Button
        size="icon"
        variant="ghost"
        className="size-8 shrink-0"
        aria-label="Week after"
        disabled={next > now}
        onClick={() => onDate(next)}
      >
        <ChevronRight className="size-4" />
      </Button>
    </div>
  )
}

/** A share of a whole as a ring, with what's inside it in the middle. */
function Ring({
  share,
  size,
  stroke,
  color,
  track,
  children,
}: {
  share: number
  size: number
  stroke: number
  color: string
  track?: string
  children?: ReactNode
}) {
  const r = (size - stroke) / 2
  const c = 2 * Math.PI * r
  return (
    <span className="relative inline-flex shrink-0 items-center justify-center" style={{ width: size, height: size }}>
      <svg width={size} height={size} className="absolute inset-0 -rotate-90">
        <circle cx={size / 2} cy={size / 2} r={r} fill="none" strokeWidth={stroke} stroke={track ?? "var(--muted)"} />
        {share > 0 && (
          <circle
            cx={size / 2}
            cy={size / 2}
            r={r}
            fill="none"
            strokeWidth={stroke}
            strokeLinecap="round"
            strokeDasharray={c}
            strokeDashoffset={c * (1 - Math.min(1, share))}
            stroke={color}
            className="transition-[stroke-dashoffset]"
          />
        )}
      </svg>
      {children && <span className="relative flex flex-col items-center leading-tight">{children}</span>}
    </span>
  )
}
