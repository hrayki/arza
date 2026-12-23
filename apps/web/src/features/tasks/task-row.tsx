import { Check } from "lucide-react"
import { useActedTask } from "@/features/home/acting"
import { cn } from "@/lib/utils"
import type { Priority, TaskEntity } from "@/api/schema"
import { useTaskActs } from "./acts"
import { isDone } from "./api"

const ring: Record<Priority, string> = {
  high: "border-rubric hover:bg-rubric-soft",
  medium: "border-ochre hover:bg-ochre-soft",
  low: "border-azurite hover:bg-azurite-soft",
}

export function TaskCheck({ task: kept, small }: { task: TaskEntity; small?: boolean }) {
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
        "group/check relative flex shrink-0 items-center justify-center rounded-full border-[1.5px] transition-colors before:absolute",
        small ? "size-3.5 before:-inset-1" : "size-[18px] before:-inset-2 max-md:before:-inset-[15px]",
        done
          ? "border-foreground/40 bg-foreground/40 text-background"
          : p.priority
            ? ring[p.priority]
            : "border-foreground/40 hover:bg-accent",
      )}
    >
      <Check
        className={cn(small ? "size-2.5" : "size-3", done ? "opacity-100" : "opacity-0 group-hover/check:opacity-50")}
        strokeWidth={3}
      />
    </button>
  )
}
