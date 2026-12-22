import { Link } from "@tanstack/react-router"
import { Repeat } from "lucide-react"
import { useState, type ReactNode } from "react"
import { Section } from "@/components/page"
import { Button } from "@/components/ui/button"
import { useTaskActs } from "@/features/tasks/acts"
import { repeatLabel } from "@/features/tasks/api"
import { QuickAdd } from "@/features/tasks/quick-add-field"
import { TaskCheck } from "@/features/tasks/task-row"
import { cn } from "@/lib/utils"
import type { Coming, Late, Line, Plan } from "./day"

const most = 20
const mostOverdue = 5
const mostAtFirst = 2

function Row({
  time,
  timeClass,
  mark,
  open,
  title,
  about,
  end,
  className,
}: {
  time: string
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
      <span className={cn("w-19 shrink-0 pr-2 text-[13px] leading-6 text-muted-foreground tabular-nums", timeClass)}>{time}</span>
      <span className="relative z-10 flex h-6 w-8 shrink-0 items-center">{mark}</span>
      <span className="min-w-0 flex-1">
        {open ? (
          <Link to="/" search={open} className="block break-words after:absolute after:inset-0 after:rounded-md">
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

const EventDot = ({ faint, over }: { faint?: boolean; over?: boolean }) => (
  <span className="flex w-[18px] justify-center">
    <span className={cn("size-2 rounded-full", over ? "border-[1.5px] border-faint" : faint ? "bg-event/40" : "bg-event")} />
  </span>
)

function DayRow({ line, first }: { line: Line; first: boolean }) {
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

function useShortened(lines: Line[], all: boolean) {
  const [todo] = useState(() => new Set<string>())
  for (const l of lines) if (l.item.type === "task" && l.state !== "over") todo.add(l.key)
  if (all || lines.length <= most) return { earlier: 0, shown: lines, more: 0 }
  const ticked = (l: Line) => l.state === "over" && todo.has(l.key)
  const left = lines.filter((l) => l.state !== "over" || ticked(l))
  const kept = left.length > 0 ? left : lines
  const room = most + kept.filter(ticked).length
  return { earlier: lines.length - kept.length, shown: kept.slice(0, room), more: Math.max(0, kept.length - room) }
}

const More = ({ children, onClick }: { children: ReactNode; onClick: () => void }) => (
  <button onClick={onClick} className="flex h-9 items-center text-[13px] text-muted-foreground hover:text-foreground max-md:h-11">
    <span className="w-19 shrink-0" />
    <span className="w-8 shrink-0" />
    {children}
  </button>
)

export function DaySection({ plan }: { plan: Plan }) {
  const [all, setAll] = useState(false)
  const { lines, overdue, day } = plan
  const { earlier, shown, more } = useShortened(lines, all)
  const first = lines.filter((l) => l.state === "now" || l.state === "next").slice(0, mostAtFirst)
  const finished = lines.length > 0 && lines.every((l) => l.state === "over")
  return (
    <section aria-label="Today">
      {earlier > 0 && <More onClick={() => setAll(true)}>{earlier} earlier today</More>}
      {shown.length > 0 && (
        <ul>
          {shown.map((line) => (
            <DayRow key={line.key} line={line} first={first.includes(line)} />
          ))}
        </ul>
      )}
      {more > 0 && <More onClick={() => setAll(true)}>Show {more} more</More>}
      {lines.length === 0 && (
        <p className="py-1 font-serif text-[20px] leading-7">
          Nothing planned today. {overdue.length === 0 && <span className="inline-block text-muted-foreground">The day is yours.</span>}
        </p>
      )}
      {finished && overdue.length === 0 && (
        <p className="mt-2 font-serif text-[20px] leading-7 text-muted-foreground">That’s everything for today.</p>
      )}
      <QuickAdd day={day} placeholder="Add to today, like “Call Anna at 15:00”" className="mt-3" />
    </section>
  )
}

export function OverdueSection({ late, today }: { late: Late[]; today: string }) {
  const { moveToToday } = useTaskActs()
  const [all, setAll] = useState(false)
  if (late.length === 0) return null
  const shown = all ? late : late.slice(0, mostOverdue)
  return (
    <Section
      title={<span className="text-rubric">Overdue</span>}
      to="/calendar"
      search={{ tasks: "upcoming" }}
      className="mt-8"
      action={
        late.length > 1 && (
          <Button
            size="sm"
            variant="ghost"
            className="-mr-2 h-7 px-2 text-[13px] max-md:h-9"
            onClick={() =>
              moveToToday(
                late.map(({ task }) => task),
                today,
              )
            }
          >
            Move all to today
          </Button>
        )
      }
    >
      <ul>
        {shown.map(({ task, due }) => (
          <Row
            key={task.id}
            time={due}
            timeClass="text-rubric"
            mark={<TaskCheck task={task} />}
            open={{ task: task.id }}
            title={<span className="text-[15px] leading-6">{task.title || "Untitled"}</span>}
            about={task.properties.repeat && repeatLabel(task.properties)}
            end={
              <Button
                size="sm"
                variant="outline"
                className="h-6 px-2 text-[13px] shadow-none max-md:-my-1.5 max-md:h-9 max-md:px-3"
                onClick={() => moveToToday([task], today)}
              >
                Today
              </Button>
            }
          />
        ))}
      </ul>
      {late.length > shown.length && <More onClick={() => setAll(true)}>Show {late.length - shown.length} more</More>}
    </Section>
  )
}

export function ComingSection({ coming }: { coming: Coming[] }) {
  if (coming.length === 0) return null
  return (
    <Section title="Coming up" to="/calendar">
      <ul>
        {coming.map(({ key, item, day, time }, i) => (
          <Row
            key={key}
            time={coming[i - 1]?.day === day ? "" : day}
            mark={<EventDot faint={!time} />}
            open={{ event: item.id }}
            title={<span className="text-[15px] leading-6">{item.title || "Untitled"}</span>}
            about={item.properties.location && <span className="min-w-0 truncate">{item.properties.location}</span>}
            end={time || "All day"}
          />
        ))}
      </ul>
    </Section>
  )
}
