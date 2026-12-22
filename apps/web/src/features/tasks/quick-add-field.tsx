import { Plus } from "lucide-react"
import { useState } from "react"
import { useToday } from "@/lib/today"
import { cn } from "@/lib/utils"
import { useTaskActs } from "./acts"
import { parseQuickAdd } from "./quick-add"
import { readsMore, Understood } from "./understood"

function read(text: string, day?: string) {
  const task = parseQuickAdd(text)
  return { ...task, properties: day ? { due_date: day, ...task.properties } : task.properties }
}

export function QuickAdd({
  day,
  placeholder = "Add a task, like “Pay rent tomorrow”",
  className,
}: {
  day?: string
  placeholder?: string
  className?: string
}) {
  const [text, setText] = useState("")
  const { add } = useTaskActs()
  useToday()
  const task = text.trim() ? read(text, day) : null

  return (
    <div className={cn("mt-1", className)}>
      <div className="flex items-center gap-2 rounded-md border px-3 focus-within:ring-1 focus-within:ring-ring">
        <Plus className="size-4 shrink-0 text-muted-foreground" />
        <input
          value={text}
          onChange={(e) => setText(e.target.value)}
          onKeyDown={(e) => {
            if (e.key !== "Enter" || e.nativeEvent.isComposing || !task) return
            setText("")
            add(task, day)
          }}
          enterKeyHint="done"
          aria-label="New task"
          placeholder={placeholder}
          className="h-8 w-full bg-transparent text-sm outline-none max-md:h-11 max-md:text-base"
        />
      </div>
      {task && readsMore(task) && (
        <div className="mt-1.5 flex flex-wrap gap-1.5 px-1 text-xs text-muted-foreground">
          <Understood task={task} />
          <span className="py-0.5">→ “{task.title}”</span>
        </div>
      )}
    </div>
  )
}
