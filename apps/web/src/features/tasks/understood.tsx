import { CalendarDays, Flag, Repeat } from "lucide-react"
import type { ReactNode } from "react"
import { dueLabel, repeatLabel } from "./api"
import type { NewTask } from "./quick-add"

function Part({ children }: { children: ReactNode }) {
  return <span className="flex items-center gap-1 rounded-[3px] bg-muted px-1.5 py-0.5 [&_svg]:size-3">{children}</span>
}

export const aboutTask = ({ properties: p }: NewTask) =>
  [p.due_date && dueLabel(p.due_date, p.due_time), repeatLabel(p)].filter(Boolean).join(" · ") || undefined

export const readsMore = ({ properties: p }: NewTask) => Boolean(p.due_date || p.priority || p.repeat)

export function Understood({ task }: { task: NewTask }) {
  const p = task.properties
  return (
    <>
      {p.due_date && (
        <Part>
          <CalendarDays />
          {dueLabel(p.due_date, p.due_time)}
        </Part>
      )}
      {p.repeat && (
        <Part>
          <Repeat />
          {repeatLabel(p)}
        </Part>
      )}
      {p.priority && (
        <Part>
          <Flag />
          {p.priority[0].toUpperCase() + p.priority.slice(1)}
        </Part>
      )}
    </>
  )
}
