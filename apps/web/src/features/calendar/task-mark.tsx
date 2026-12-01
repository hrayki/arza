import { cn } from "@/lib/utils"

export function TaskMark({ className }: { className?: string }) {
  return <span aria-label="Task" className={cn("size-2 shrink-0 rounded-full border-[1.5px] border-event", className)} />
}
