import { Link } from "@tanstack/react-router"
import { Repeat } from "lucide-react"
import type { ReactNode } from "react"
import type { Line } from "@/features/home/day"
import { repeatLabel } from "@/features/tasks/api"
import { TaskCheck } from "@/features/tasks/task-row"
import { cn } from "@/lib/utils"

export function Row({
  time,
  timeClass,
  mark,
  open,
  title,
  about,
  end,
  className,
}: {
  time?: string
  timeClass?: string
  mark: ReactNode
  open?: { task: string } | { event: string }
  title: ReactNode
  about?: ReactNode
  end?: ReactNode
  className?: string
}) {
  return (
    <li
      className={cn(
        "relative -mx-2 flex min-h-9 items-start rounded-md px-2 py-1.5 hover:bg-accent/50 max-md:min-h-11 max-md:py-2.5",
        className,
      )}
    >
      {time !== undefined && (
        <span className={cn("w-19 shrink-0 pr-2 text-[13px] leading-6 text-muted-foreground tabular-nums", timeClass)}>{time}</span>
      )}
      <span className="relative z-10 flex h-6 w-8 shrink-0 items-center">{mark}</span>
      <span className="min-w-0 flex-1">
        {open ? (
          <Link
            to="."
            replace
            search={(s) => ({ ...s, ...open })}
            className="block break-words after:absolute after:inset-0 after:rounded-md"
          >
            {title}
          </Link>
        ) : (
          <span className="block break-words">{title}</span>
        )}
        {about && <span className="flex flex-wrap items-center gap-x-2.5 text-[13px] leading-5 text-muted-foreground">{about}</span>}
      </span>
      {end && <span className="relative z-10 ml-3 shrink-0 text-[13px] leading-6 text-muted-foreground tabular-nums">{end}</span>}
    </li>
  )
}

export const EventDot = ({ faint, over }: { faint?: boolean; over?: boolean }) => (
  <span className="flex w-[18px] justify-center">
    <span className={cn("size-2 rounded-full", over ? "border-[1.5px] border-faint" : faint ? "bg-event/40" : "bg-event")} />
  </span>
)

export function DayRow({ line, first = false }: { line: Line; first?: boolean }) {
  const { item, state, time, until, hint } = line
  const over = state === "over"
  const event = item.type === "event"
  const { repeat } = item.properties
  return (
    <Row
      time={time}
      timeClass={cn(state === "late" && "font-medium text-rubric", first && "font-medium text-foreground")}
      mark={item.type === "task" ? <TaskCheck task={item} /> : <EventDot faint={!hint && time === "All day"} over={over} />}
      open={item.version === 0 ? undefined : event ? { event: item.id } : { task: item.id }}
      title={
        <span
          className={cn(
            "leading-6",
            first ? "font-serif text-[20px] font-medium" : "text-[15px]",
            over && "text-muted-foreground",
            over && !event && "line-through",
          )}
        >
          {item.title || "Untitled"}
        </span>
      }
      about={
        !over &&
        (until || (event && item.properties.location) || (!event && repeat)) && (
          <>
            {until && <span className="tabular-nums">{until}</span>}
            {event && item.properties.location && <span className="min-w-0 truncate">{item.properties.location}</span>}
            {!event && repeat && (
              <span className="flex items-center gap-1">
                <Repeat className="size-3" />
                {repeatLabel(item.properties)}
              </span>
            )}
          </>
        )
      }
      end={hint && <span className={cn(state === "now" && "font-medium text-event")}>{hint}</span>}
    />
  )
}

export const ShowMore = ({ children, onClick, indent = true }: { children: ReactNode; onClick: () => void; indent?: boolean }) => (
  <button onClick={onClick} className="flex h-9 items-center text-[13px] text-muted-foreground hover:text-foreground max-md:h-11">
    {indent && <span className="w-19 shrink-0" />}
    <span className="w-8 shrink-0" />
    {children}
  </button>
)
