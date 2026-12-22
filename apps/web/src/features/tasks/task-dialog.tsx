import { parseISO } from "date-fns"
import type { ReactNode } from "react"
import { useEntity, useUpdateEntity } from "@/api/hooks"
import type { Priority, TaskChange, TaskEntity } from "@/api/schema"
import { TitleField } from "@/components/saving"
import { Button } from "@/components/ui/button"
import { Dialog, DialogContent, DialogTitle } from "@/components/ui/dialog"
import { Field } from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { SegmentedControl, Select } from "@/components/ui/select"
import { REPEATS, repeatUnit } from "@/features/calendar/events"
import { EntityNotes } from "@/features/editor/entity-notes"
import { momentInWords, plusDays, ymd } from "@/lib/dates"
import { useRemove } from "@/lib/remove"
import { deviceTimeZone } from "@/lib/settings"
import { useToday } from "@/lib/today"
import { cn } from "@/lib/utils"
import { isDone } from "./api"
import { nextWeek } from "./quick-add"
import { TaskCheck } from "./task-row"

const priorities: { value: Priority | "none"; label: string }[] = [
  { value: "none", label: "None" },
  { value: "low", label: "Low" },
  { value: "medium", label: "Medium" },
  { value: "high", label: "High" },
]

export function TaskDialog({ id, onClose }: { id: string; onClose: () => void }) {
  const { data: task } = useEntity(id)
  if (task?.type !== "task") return null
  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="sm:max-w-lg" onOpenAutoFocus={(e) => e.preventDefault()}>
        <DialogTitle className="sr-only">{task.title || "Task"}</DialogTitle>
        <Task task={task} onClose={onClose} />
      </DialogContent>
    </Dialog>
  )
}

function Task({ task, onClose }: { task: TaskEntity; onClose: () => void }) {
  const update = useUpdateEntity()
  const remove = useRemove()
  const p = task.properties
  const set = (properties: TaskChange) => update.mutate({ id: task.id, properties })
  const today = useToday()
  const days = [
    ["Today", today],
    ["Tomorrow", plusDays(today, 1)],
    ["Next week", ymd(nextWeek(parseISO(today)))],
  ] as const

  return (
    <div className="flex min-w-0 flex-col gap-5">
      <div className="flex items-start gap-3 pr-8">
        <div className="flex h-8 items-center">
          <TaskCheck task={task} />
        </div>
        <TitleField
          item={task}
          required
          className={cn("font-serif text-[24px] leading-8 font-medium", isDone(task) && "text-muted-foreground line-through")}
        />
      </div>

      <div className="flex flex-col gap-3 text-sm">
        <Field label="When">
          <Input
            type="date"
            aria-label="Due date"
            className="w-auto max-md:px-2"
            value={p.due_date ?? ""}
            onChange={(e) => set(e.target.value ? { due_date: e.target.value } : { due_date: null, due_time: null, repeat: null })}
          />
          {p.due_date && (
            <Input
              type="time"
              aria-label="Due time"
              title="You're reminded at this time"
              className="w-auto max-md:px-2"
              value={p.due_time ?? ""}
              onChange={(e) =>
                set(e.target.value ? { due_time: e.target.value, time_zone: deviceTimeZone } : { due_time: null, time_zone: null })
              }
            />
          )}
          <div className="-ml-2 flex w-full flex-wrap">
            {days
              .filter(([, day]) => day !== p.due_date)
              .map(([label, day]) => (
                <Quick key={label} onClick={() => set({ due_date: day })}>
                  {label}
                </Quick>
              ))}
            {p.due_date && <Quick onClick={() => set({ due_date: null, due_time: null, repeat: null })}>Someday</Quick>}
          </div>
        </Field>

        {p.due_date && (
          <Field label="Repeat">
            <Select
              value={p.repeat ?? ""}
              onChange={(v) => set({ repeat: v || null })}
              placeholder="Never"
              emptyIsChoice
              clearLabel="Never"
              aria-label="Repeat"
              options={REPEATS}
            />
            {p.repeat && (
              <>
                <span className="text-muted-foreground">every</span>
                <Input
                  type="number"
                  min={1}
                  max={366}
                  aria-label="Every how many"
                  value={p.repeat_every ?? 1}
                  onChange={(e) => Number(e.target.value) >= 1 && set({ repeat_every: Number(e.target.value) })}
                  className="w-16"
                />
                <span className="text-muted-foreground">
                  {repeatUnit[p.repeat]}
                  {p.repeat_every === 1 || !p.repeat_every ? "" : "s"} until
                </span>
                <Input
                  type="date"
                  aria-label="Until"
                  value={p.repeat_until ?? ""}
                  min={p.due_date}
                  onChange={(e) => set({ repeat_until: e.target.value || null })}
                  className="w-auto max-md:px-2"
                />
              </>
            )}
          </Field>
        )}

        <Field label="Priority">
          <SegmentedControl
            value={p.priority ?? "none"}
            onChange={(v) => set({ priority: v === "none" ? null : v })}
            options={priorities}
            aria-label="Priority"
          />
        </Field>
      </div>

      <div className="border-t pt-4">
        <EntityNotes entity={task} placeholder="Details, links…" />
      </div>

      <div className="flex items-center gap-3 text-[13px] text-muted-foreground">
        <Button
          variant="ghost"
          size="sm"
          className="-ml-3 text-destructive hover:text-destructive"
          onClick={() => void remove(task, onClose)}
        >
          Delete
        </Button>
        {isDone(task) && p.completed_at && <span className="ml-auto">Done {momentInWords(p.completed_at)}</span>}
      </div>
    </div>
  )
}

const Quick = ({ children, onClick }: { children: ReactNode; onClick: () => void }) => (
  <button
    onClick={onClick}
    className="h-8 rounded-md px-2 text-[13px] text-muted-foreground hover:bg-accent hover:text-foreground max-md:h-11 max-md:px-3"
  >
    {children}
  </button>
)
