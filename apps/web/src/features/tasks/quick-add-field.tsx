import { Plus } from "lucide-react"
import { useState } from "react"
import { create } from "@/lib/editing"
import { useToday } from "@/lib/today"
import { parseQuickAdd } from "./quick-add"
import { readsMore, Understood } from "./understood"

export function QuickAdd() {
  const [text, setText] = useState("")
  useToday()
  const task = text.trim() ? parseQuickAdd(text) : null

  return (
    <div className="mt-1">
      <div className="flex items-center gap-2 rounded-md border px-3 focus-within:ring-1 focus-within:ring-ring">
        <Plus className="size-4 shrink-0 text-muted-foreground" />
        <input
          value={text}
          onChange={(e) => setText(e.target.value)}
          onKeyDown={(e) => {
            if (e.key !== "Enter" || e.nativeEvent.isComposing || !task) return
            setText("")
            void create({ type: "task", ...task })
          }}
          enterKeyHint="done"
          aria-label="New task"
          placeholder="Add a task, like “Pay rent tomorrow”"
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
