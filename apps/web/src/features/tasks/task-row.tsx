import { parseISO } from "date-fns"
import { Check, Repeat } from "lucide-react"
import { useActedTask } from "@/features/home/acting"
import { useToday } from "@/lib/today"
import { cn } from "@/lib/utils"
import type { Priority, TaskEntity } from "@/api/schema"
import { useTaskActs } from "./acts"
import { dueLabel, isDone, repeatLabel, ymd } from "./api"

const ring: Record<Priority, string> = {
  high: "border-rubric hover:bg-rubric-soft",
  medium: "border-ochre hover:bg-ochre-soft",
  low: "border-azurite hover:bg-azurite-soft",
}

export function TaskCheck({ task: kept }: { task: TaskEntity }) {
  const { complete } = useTaskActs()
  const task = useActedTask(kept)
  const p = task.properties
  const done = isDone(task)
  const label = done ? "Mark not done" : p.repeat ? "Complete (moves to next date)" : "Complete"
  return (
    <button
      title={label}
      aria-label={`${label}: ${task.title || "Untitled task"}`}
      onClick={(e) => {
        e.stopPropagation()
        complete(task)
      }}
      className={cn(
        "group/check relative flex size-[18px] shrink-0 items-center justify-center rounded-full border-[1.5px] transition-colors before:absolute before:-inset-2 max-md:before:-inset-3",
        done
          ? "border-foreground/40 bg-foreground/40 text-background"
          : p.priority
            ? ring[p.priority]
            : "border-foreground/40 hover:bg-accent",
      )}
    >
      <Check className={cn("size-3", done ? "opacity-100" : "opacity-0 group-hover/check:opacity-50")} strokeWidth={3} />
    </button>
  )
}

export function TaskRow({
  task: kept,
  selected,
  onOpen,
  showDue = true,
}: {
  task: TaskEntity
  selected?: boolean
  onOpen?: (id: string) => void
  showDue?: boolean
}) {
  const task = useActedTask(kept)
  const p = task.properties
  const done = isDone(task)
  const today = useToday()
  const overdue = !done && p.due_date !== undefined && p.due_date < today
  return (
    <div
      role="button"
      tabIndex={0}
      onClick={() => onOpen?.(task.id)}
      onKeyDown={(e) => e.key === "Enter" && e.target === e.currentTarget && onOpen?.(task.id)}
      className={cn("group flex cursor-pointer items-start gap-3 rounded-md px-2 py-2 hover:bg-accent/50", selected && "bg-accent")}
    >
      <div className="pt-0.5">
        <TaskCheck task={task} />
      </div>
      <div className="min-w-0 flex-1">
        <div className={cn("text-sm leading-snug", done && "text-muted-foreground line-through")}>{task.title || "Untitled task"}</div>
        <div className="mt-0.5 flex flex-wrap items-center gap-x-2.5 gap-y-0.5 text-xs text-muted-foreground empty:hidden">
          {showDue && p.due_date && <span className={cn(overdue && "font-medium text-rubric")}>{dueLabel(p.due_date, p.due_time)}</span>}
          {!showDue && p.due_time && <span>{p.due_time}</span>}
          {p.repeat && (
            <span className="flex items-center gap-1" title={repeatLabel(p)}>
              <Repeat className="size-3" />
              {repeatLabel(p)}
            </span>
          )}
          {done && p.completed_at && <span>Done {dueLabel(ymd(parseISO(p.completed_at)))}</span>}
        </div>
      </div>
    </div>
  )
}
