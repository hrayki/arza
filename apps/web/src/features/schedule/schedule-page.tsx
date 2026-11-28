import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Calendar, CheckSquare, Plus, Square, Trash2 } from "lucide-react"
import { useState } from "react"
import { toast } from "sonner"
import { api, unwrap, unwrapList } from "@/api/client"
import { Card, EmptyState, Page, PageHeader, PageTools, Stepper } from "@/components/page"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Select } from "@/components/ui/select"
import { currentMonthISO, todayISO } from "@/lib/format"
import { cn } from "@/lib/utils"

function shiftMonth(ym: string, delta: number): string {
  const [y, m] = ym.split("-").map(Number)
  const d = new Date(Date.UTC(y, m - 1 + delta, 1))
  return d.toISOString().slice(0, 7)
}

function monthBounds(ym: string): [string, string] {
  const [y, m] = ym.split("-").map(Number)
  const start = new Date(Date.UTC(y, m - 1, 1)).toISOString().slice(0, 10)
  const end = new Date(Date.UTC(y, m, 0)).toISOString().slice(0, 10)
  return [start, end]
}

export function SchedulePage() {
  const qc = useQueryClient()
  const [month, setMonth] = useState(currentMonthISO)
  const [kind, setKind] = useState<"task" | "event">("task")
  const [title, setTitle] = useState("")
  const [date, setDate] = useState(todayISO)
  const [time, setTime] = useState("")
  const [repeat, setRepeat] = useState("none")
  const [from, to] = monthBounds(month)

  const { data = [] } = useQuery({
    queryKey: ["schedule", from, to],
    queryFn: () => unwrapList(api.GET("/api/v1/schedule", { params: { query: { from, to } } })),
  })

  const create = useMutation({
    mutationFn: async () => {
      if (kind === "task") {
        const props: Record<string, unknown> = {}
        if (date) props.due_date = date
        if (date && time) props.due_time = time
        if (repeat !== "none") props.repeat = repeat
        return unwrap(api.POST("/api/v1/entities", { body: { type: "task", title: title.trim(), properties: props } }))
      }
      const props: Record<string, unknown> = time ? { start: `${date}T${time}:00Z` } : { all_day: true, start_date: date, end_date: date }
      if (repeat !== "none") props.repeat = repeat
      return unwrap(api.POST("/api/v1/entities", { body: { type: "event", title: title.trim(), properties: props } }))
    },
    onSuccess: () => {
      setTitle("")
      setTime("")
      setRepeat("none")
      toast.success(kind === "task" ? "Task added" : "Event added")
      void qc.invalidateQueries({ queryKey: ["schedule"] })
    },
    onError: (err) => toast.error(err instanceof Error ? err.message : "Could not add item"),
  })

  const toggleTask = useMutation({
    mutationFn: ({ id, done }: { id: string; done: boolean }) =>
      unwrap(api.POST("/api/v1/tasks/{id}/complete", { params: { path: { id } }, body: { done } })),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ["schedule"] }),
  })

  const remove = useMutation({
    mutationFn: (id: string) => unwrap(api.DELETE("/api/v1/entities/{id}", { params: { path: { id } } })),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ["schedule"] }),
  })

  const scheduled = data.filter((i) => i.date)
  const undatedTasks = data.filter((i) => i.kind === "task" && !i.date)

  return (
    <Page>
      <PageHeader title="Schedule" count={data.length} description="Calendar events, tasks and reminders together." />
      <PageTools
        left={
          <Stepper
            label={new Date(`${month}-01T00:00:00Z`).toLocaleDateString(undefined, { month: "long", year: "numeric", timeZone: "UTC" })}
            onPrev={() => setMonth((m) => shiftMonth(m, -1))}
            onNext={() => setMonth((m) => shiftMonth(m, 1))}
          />
        }
      />

      <Card className="mb-6">
        <form
          onSubmit={(e) => {
            e.preventDefault()
            if (title.trim()) create.mutate()
          }}
          className="flex flex-wrap items-center gap-2"
        >
          <Select
            value={kind}
            onChange={(v) => setKind(v as "task" | "event")}
            className="w-28"
            options={[
              { value: "task", label: "Task" },
              { value: "event", label: "Event" },
            ]}
          />
          <Input
            value={title}
            onChange={(e) => setTitle(e.target.value)}
            placeholder={kind === "task" ? "Add a task or reminder..." : "Add a calendar event..."}
            className="min-w-48 flex-1"
          />
          <Input type="date" value={date} onChange={(e) => setDate(e.target.value)} className="w-38" />
          <Input type="time" value={time} onChange={(e) => setTime(e.target.value)} className="w-28" />
          <Select
            value={repeat}
            onChange={setRepeat}
            className="w-28"
            options={[
              { value: "none", label: "Once" },
              { value: "daily", label: "Daily" },
              { value: "weekly", label: "Weekly" },
              { value: "monthly", label: "Monthly" },
              { value: "yearly", label: "Yearly" },
            ]}
          />
          <Button type="submit" disabled={!title.trim() || create.isPending}>
            <Plus className="size-4" />
            Add
          </Button>
        </form>
      </Card>

      <div className="grid gap-6 lg:grid-cols-3">
        <Card title="Agenda" className="lg:col-span-2">
          {scheduled.length === 0 ? (
            <EmptyState title="Clear schedule" body="No events or dated tasks in this month." />
          ) : (
            <div className="divide-y">
              {scheduled.map((item, idx) => (
                <div key={`${item.id}-${idx}`} className="flex items-center justify-between gap-3 py-2.5">
                  <div className="flex min-w-0 items-center gap-2.5">
                    {item.kind === "task" ? (
                      <button
                        type="button"
                        onClick={() => toggleTask.mutate({ id: item.id, done: !item.done })}
                        className="text-azurite hover:text-foreground"
                        aria-label="Toggle task"
                      >
                        {item.done ? <CheckSquare className="size-4" /> : <Square className="size-4" />}
                      </button>
                    ) : (
                      <Calendar className="size-4 shrink-0 text-azurite" />
                    )}
                    <div className="min-w-0">
                      <p className={cn("truncate text-sm font-medium", item.done && "text-muted-foreground line-through")}>{item.title}</p>
                      <p className="text-xs text-muted-foreground tabular-nums">
                        {item.date}
                        {item.due_time ? ` · ${item.due_time}` : item.start ? ` · ${item.start.slice(11, 16)}` : ""}
                        {item.repeat ? ` · ${item.repeat}` : ""}
                      </p>
                    </div>
                  </div>
                  {!item.occurrence && (
                    <Button variant="ghost" size="icon-xs" onClick={() => remove.mutate(item.id)} aria-label="Delete">
                      <Trash2 className="size-3.5 text-muted-foreground" />
                    </Button>
                  )}
                </div>
              ))}
            </div>
          )}
        </Card>

        <Card title="Someday tasks">
          {undatedTasks.length === 0 ? (
            <p className="text-sm text-muted-foreground">No undated tasks.</p>
          ) : (
            <div className="divide-y">
              {undatedTasks.map((item) => (
                <div key={item.id} className="flex items-center justify-between gap-2 py-2">
                  <button
                    type="button"
                    onClick={() => toggleTask.mutate({ id: item.id, done: !item.done })}
                    className="flex min-w-0 items-center gap-2 text-left"
                  >
                    {item.done ? <CheckSquare className="size-4 text-azurite" /> : <Square className="size-4 text-azurite" />}
                    <span className={cn("truncate text-sm", item.done && "text-muted-foreground line-through")}>{item.title}</span>
                  </button>
                  <Button variant="ghost" size="icon-xs" onClick={() => remove.mutate(item.id)} aria-label="Delete">
                    <Trash2 className="size-3.5 text-muted-foreground" />
                  </Button>
                </div>
              ))}
            </div>
          )}
        </Card>
      </div>
    </Page>
  )
}
