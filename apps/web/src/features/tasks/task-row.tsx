import { Check, ListTree, Repeat } from "lucide-react"
import { toast } from "sonner"
import { cn } from "@/lib/utils"
import { dueLabel, isDone, repeatLabel, tp, useCompleteTask, type TaskItem } from "./api"

const ring: Record<string, string> = {
  high: "border-rose-500 hover:bg-rose-500/15",
  medium: "border-amber-500 hover:bg-amber-500/15",
  low: "border-sky-500 hover:bg-sky-500/15",
}

export function TaskCheck({ task, size = "md" }: { task: TaskItem; size?: "sm" | "md" }) {
  const complete = useCompleteTask()
  const p = tp(task)
  const done = isDone(task)
  const toggle = () =>
    complete.mutate(
      { id: task.id, done: !done },
      {
        onSuccess: (e) => {
          if (done) return
          const np = e.properties as Record<string, unknown>
          if (np.done !== true && typeof np.due_date === "string") toast.success(`Done. Next: ${dueLabel(np.due_date)}`)
        },
      },
    )
  return (
    <button
      title={done ? "Mark not done" : p.repeat ? "Complete (moves to next date)" : "Complete"}
      disabled={complete.isPending}
      onClick={(e) => {
        e.stopPropagation()
        toggle()
      }}
      className={cn(
        "flex shrink-0 items-center justify-center rounded-full border-[1.5px] transition-colors",
        size === "sm" ? "size-4" : "size-[18px]",
        done
          ? "border-foreground/40 bg-foreground/40 text-background"
          : (ring[p.priority as string] ?? "border-foreground/40 hover:bg-accent"),
      )}
    >
      <Check className={cn("size-3", done ? "opacity-100" : "opacity-0 hover:opacity-50")} strokeWidth={3} />
    </button>
  )
}

export function TaskRow({
  task,
  depth = 0,
  selected,
  onOpen,
  showDue = true,
}: {
  task: TaskItem
  depth?: number
  selected?: boolean
  onOpen?: (id: string) => void
  showDue?: boolean
}) {
  const p = tp(task)
  const done = isDone(task)
  return (
    <div
      role="button"
      tabIndex={0}
      onClick={() => onOpen?.(task.id)}
      onKeyDown={(e) => e.key === "Enter" && onOpen?.(task.id)}
      className={cn("group flex cursor-pointer items-start gap-3 rounded-md px-2 py-2 hover:bg-accent/50", selected && "bg-accent")}
      style={{ paddingLeft: 8 + depth * 26 }}
    >
      <div className="pt-0.5">
        <TaskCheck task={task} size={depth > 0 ? "sm" : "md"} />
      </div>
      <div className="min-w-0 flex-1">
        <div className={cn("text-sm leading-snug", done && "text-muted-foreground line-through")}>{task.title || "Untitled task"}</div>
        <div className="mt-0.5 flex flex-wrap items-center gap-x-2.5 gap-y-0.5 text-xs text-muted-foreground empty:hidden">
          {showDue && typeof p.due_date === "string" && (
            <span className={cn(task.overdue && "font-medium text-rose-500")}>{dueLabel(p.due_date, p.due_time)}</span>
          )}
          {!showDue && typeof p.due_time === "string" && <span>{p.due_time}</span>}
          {typeof p.repeat === "string" && (
            <span className="flex items-center gap-1" title={repeatLabel(p)}>
              <Repeat className="size-3" />
              {repeatLabel(p)}
            </span>
          )}
          {task.subtasks_total > 0 && (
            <span className="flex items-center gap-1">
              <ListTree className="size-3" />
              {task.subtasks_done}/{task.subtasks_total}
            </span>
          )}
          {done && typeof p.completed_at === "string" && <span>Done {dueLabel(p.completed_at.slice(0, 10))}</span>}
        </div>
      </div>
    </div>
  )
}
