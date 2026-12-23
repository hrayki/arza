import { useCallback, useMemo, useState } from "react"
import type { TaskEntity } from "@/api/schema"
import { Section } from "@/components/page"
import { Teach } from "@/components/teach"
import { Button } from "@/components/ui/button"
import { Rows } from "@/components/virtual"
import { Row, ShowMore } from "@/features/calendar/rows"
import { useActedTask } from "@/features/home/acting"
import { dayName, daysAgo, fullDay, moment, shortDay } from "@/lib/dates"
import { useToday } from "@/lib/today"
import { cn, counted } from "@/lib/utils"
import { mostMoved, useTaskActs } from "./acts"
import { isDone, repeatLabel, useTasks } from "./api"
import { QuickAdd } from "./quick-add-field"
import { TaskCheck } from "./task-row"

const overdueAtFirst = 6
const rowHeight = 36

export function TasksView({ show, onShow }: { show?: "done"; onShow: (show?: "done") => void }) {
  if (show === "done") return <Done onBack={() => onShow(undefined)} />
  return <Open onDone={() => onShow("done")} />
}

function Open({ onDone }: { onDone: () => void }) {
  const overdue = useTasks("overdue")
  const planned = useTasks("planned")
  const someday = useTasks("someday")
  const waiting = [overdue, planned, someday].some((t) => t.total === undefined)
  const none = !waiting && !overdue.total && !planned.total && !someday.total
  return (
    <div className="@container">
      <QuickAdd className="max-w-2xl" />
      {none && (
        <Teach title="Nothing to do" className="mt-8">
          Type a task above. A date, a time or “every monday” in it is understood.
        </Teach>
      )}
      {!waiting && !none && (
        <div className="mt-6 grid gap-x-14 @4xl:grid-cols-[minmax(0,1.25fr)_minmax(0,1fr)]">
          <div>
            <Overdue {...overdue} />
            <Planned {...planned} />
          </div>
          <Someday {...someday} />
        </div>
      )}
      {!waiting && (
        <button
          onClick={onDone}
          className="mt-8 flex h-9 items-center text-[13px] text-muted-foreground hover:text-foreground hover:underline max-md:h-11"
        >
          Show what’s done
        </button>
      )}
    </div>
  )
}

type Tasks = ReturnType<typeof useTasks>

function TaskLine({ task: kept, time, timeClass, end }: { task: TaskEntity; time?: string; timeClass?: string; end?: React.ReactNode }) {
  const task = useActedTask(kept)
  const done = isDone(task)
  return (
    <Row
      time={time}
      timeClass={timeClass}
      mark={<TaskCheck task={task} />}
      open={{ task: task.id }}
      title={<span className={cn("text-[15px] leading-6", done && "text-muted-foreground line-through")}>{task.title || "Untitled"}</span>}
      about={task.properties.repeat && repeatLabel(task.properties)}
      end={end}
    />
  )
}

function Overdue({ tasks, total = 0, loadMore }: Tasks) {
  const { move } = useTaskActs()
  const today = useToday()
  const [all, setAll] = useState(false)
  if (total === 0) return null
  const shown = all ? tasks : tasks.slice(0, overdueAtFirst)
  const moved = tasks.slice(0, mostMoved)
  return (
    <Section
      title={<span className="text-rubric">Overdue</span>}
      note={counted(total)}
      className="mb-8"
      action={
        tasks.length > 1 && (
          <Button size="sm" variant="ghost" className="-mr-2" onClick={() => move(moved, today)}>
            Move {moved.length === total ? "all" : `these ${counted(moved.length)}`} to today
          </Button>
        )
      }
    >
      <ul>
        {shown.map((task) => (
          <TaskLine
            key={task.id}
            task={task}
            time={daysAgo(task.properties.due_date ?? today)}
            timeClass="text-rubric whitespace-nowrap"
            end={
              <Button
                size="sm"
                variant="outline"
                className="h-6 px-2 shadow-none max-md:-my-1.5 max-md:h-9 max-md:px-3"
                onClick={() => move([task], today)}
              >
                Today
              </Button>
            }
          />
        ))}
      </ul>
      {total > shown.length && (
        <ShowMore
          onClick={() => {
            setAll(true)
            loadMore()
          }}
        >
          Show {all ? "more" : `${counted(total - shown.length)} more`}
        </ShowMore>
      )}
    </Section>
  )
}

type Line = { key: string; day?: string; first?: boolean; task?: TaskEntity }

function byDay(tasks: TaskEntity[]): Line[] {
  const days = new Map<string, TaskEntity[]>()
  for (const task of tasks) {
    const day = task.properties.due_date ?? ""
    days.set(day, [...(days.get(day) ?? []), task])
  }
  return [...days].flatMap(([day, on], i) => {
    const [timed, loose] = [on.filter((t) => t.properties.due_time), on.filter((t) => !t.properties.due_time)]
    return [{ key: `day ${day}`, day, first: i === 0 }, ...[...loose, ...timed].map((task) => ({ key: task.id, task }))]
  })
}

function useNear(lines: number, loadMore: () => void) {
  const near = lines - 30
  return useCallback((_: number, to: number) => to >= near && loadMore(), [near, loadMore])
}

function Planned({ tasks, loadMore }: Tasks) {
  const lines = useMemo(() => byDay(tasks), [tasks])
  const onRange = useNear(lines.length, loadMore)
  if (lines.length === 0) return null
  return (
    <Section title="Planned">
      <Rows count={lines.length} height={(i) => (lines[i].task ? rowHeight : 40)} keyOf={(i) => lines[i].key} onRange={onRange}>
        {(i) => {
          const { day, first, task } = lines[i]
          if (task)
            return (
              <ul>
                <TaskLine task={task} time={task.properties.due_time ?? ""} />
              </ul>
            )
          return day ? <DayHeading day={day} first={first} /> : null
        }}
      </Rows>
    </Section>
  )
}

function DayHeading({ day, first }: { day: string; first?: boolean }) {
  const name = dayName(day)
  return (
    <h3 className={cn("pb-0.5 text-[13px] text-muted-foreground", !first && "pt-4")}>
      {name}
      {name !== fullDay(day) && <span className="ml-1.5 font-normal text-muted-foreground">{shortDay(day)}</span>}
    </h3>
  )
}

function Someday({ tasks, total = 0, loadMore }: Tasks) {
  const onRange = useNear(tasks.length, loadMore)
  if (total === 0) return null
  return (
    <Section title="Someday" note={counted(total)} className="mt-0 max-md:mt-0 @max-4xl:mt-8!">
      <Rows count={tasks.length} height={rowHeight} keyOf={(i) => tasks[i].id} onRange={onRange}>
        {(i) => (
          <ul>
            <TaskLine task={tasks[i]} />
          </ul>
        )}
      </Rows>
    </Section>
  )
}

function Done({ onBack }: { onBack: () => void }) {
  const { tasks, total, loadMore } = useTasks("done")
  const onRange = useNear(tasks.length, loadMore)
  return (
    <Section
      title="Done"
      note={total ? counted(total) : undefined}
      className="max-w-2xl"
      action={
        <Button size="sm" variant="ghost" className="-mr-2" onClick={onBack}>
          Back to what’s left
        </Button>
      }
    >
      {total === 0 && <p className="text-[15px] text-muted-foreground">Nothing yet. What you tick off is kept here.</p>}
      <Rows count={tasks.length} height={rowHeight} keyOf={(i) => tasks[i].id} onRange={onRange}>
        {(i) => (
          <ul>
            <TaskLine task={tasks[i]} time={moment(tasks[i].properties.completed_at ?? tasks[i].updated_at)} />
          </ul>
        )}
      </Rows>
    </Section>
  )
}
