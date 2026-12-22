import { useState } from "react"
import { Section } from "@/components/page"
import { Button } from "@/components/ui/button"
import { useTaskActs } from "@/features/tasks/acts"
import { DayRow, EventDot, Row, ShowMore } from "@/features/calendar/rows"
import { repeatLabel } from "@/features/tasks/api"
import { QuickAdd } from "@/features/tasks/quick-add-field"
import { TaskCheck } from "@/features/tasks/task-row"
import type { Coming, Late, Line, Plan } from "./day"

const most = 20
const mostOverdue = 5
const mostAtFirst = 2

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

export function DaySection({ plan }: { plan: Plan }) {
  const [all, setAll] = useState(false)
  const { lines, overdue, day } = plan
  const { earlier, shown, more } = useShortened(lines, all)
  const first = lines.filter((l) => l.state === "now" || l.state === "next").slice(0, mostAtFirst)
  const finished = lines.length > 0 && lines.every((l) => l.state === "over")
  return (
    <section aria-label="Today">
      {earlier > 0 && <ShowMore onClick={() => setAll(true)}>{earlier} earlier today</ShowMore>}
      {shown.length > 0 && (
        <ul>
          {shown.map((line) => (
            <DayRow key={line.key} line={line} first={first.includes(line)} />
          ))}
        </ul>
      )}
      {more > 0 && <ShowMore onClick={() => setAll(true)}>Show {more} more</ShowMore>}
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
  const { move } = useTaskActs()
  const [all, setAll] = useState(false)
  if (late.length === 0) return null
  const shown = all ? late : late.slice(0, mostOverdue)
  return (
    <Section
      title={<span className="text-rubric">Overdue</span>}
      to="/calendar"
      search={{ view: "tasks" }}
      className="mt-8"
      action={
        late.length > 1 && (
          <Button
            size="sm"
            variant="ghost"
            className="-mr-2 h-7 px-2 text-[13px] max-md:h-9"
            onClick={() =>
              move(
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
                onClick={() => move([task], today)}
              >
                Today
              </Button>
            }
          />
        ))}
      </ul>
      {late.length > shown.length && <ShowMore onClick={() => setAll(true)}>Show {late.length - shown.length} more</ShowMore>}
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
