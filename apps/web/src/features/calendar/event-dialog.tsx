import { addDays, addHours, format, formatISO, parseISO } from "date-fns"
import { useState } from "react"
import { useQueryClient } from "@tanstack/react-query"
import { toast } from "sonner"
import { restoreDeleted, useCreateEntity, useDeleteEntity, useEntity, useUpdateEntity } from "@/api/hooks"
import type { EventEntity, EventProperties, Repeat } from "@/api/schema"
import { Button } from "@/components/ui/button"
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Switch } from "@/components/ui/switch"
import { Textarea } from "@/components/ui/textarea"
import { Select } from "@/components/ui/select"
import { REPEATS, repeatUnit, toCalEvent } from "./events"

export type EventTarget = { kind: "new"; day: Date; start?: Date } | { kind: "edit"; id: string }

type Form = {
  title: string
  allDay: boolean
  startDate: string
  startTime: string
  endDate: string
  endTime: string
  location: string
  notes: string
  repeat: Repeat | ""
  repeatEvery: number
  repeatUntil: string
}

const d = (x: Date) => format(x, "yyyy-MM-dd")
const t = (x: Date) => format(x, "HH:mm")

function blankForm(day: Date, start?: Date): Form {
  const s = start ?? new Date(day.getFullYear(), day.getMonth(), day.getDate(), 9)
  const e = addHours(s, 1)
  return {
    title: "",
    allDay: !start,
    startDate: d(s),
    startTime: t(s),
    endDate: d(e),
    endTime: t(e),
    location: "",
    notes: "",
    repeat: "",
    repeatEvery: 1,
    repeatUntil: "",
  }
}

function formFromEntity(entity: EventEntity): Form {
  const p = entity.properties
  const ev = toCalEvent(entity)
  const start = ev?.start ?? new Date()
  const end = ev ? (ev.allDay ? addDays(ev.end, -1) : ev.end) : addHours(start, 1)
  return {
    title: entity.title,
    allDay: ev?.allDay ?? false,
    startDate: d(start),
    startTime: ev?.allDay ? "09:00" : t(start),
    endDate: d(end),
    endTime: ev?.allDay ? "10:00" : t(end),
    location: p.location ?? "",
    notes: entity.body ?? "",
    repeat: p.repeat ?? "",
    repeatEvery: p.repeat_every ?? 1,
    repeatUntil: p.repeat_until ?? "",
  }
}

function toProperties(f: Form): EventProperties {
  const location = f.location.trim()
  const details: EventProperties = {
    ...(location && { location }),
    ...(f.repeat && { repeat: f.repeat, repeat_every: Math.max(1, Math.round(f.repeatEvery || 1)) }),
    ...(f.repeat && f.repeatUntil && { repeat_until: f.repeatUntil }),
  }
  if (f.allDay) return { all_day: true, start_date: f.startDate, end_date: f.endDate < f.startDate ? f.startDate : f.endDate, ...details }
  const start = parseISO(`${f.startDate}T${f.startTime}`)
  let end = parseISO(`${f.endDate}T${f.endTime}`)
  if (end < start) end = addHours(start, 1)
  return { all_day: false, start: formatISO(start), end: formatISO(end), ...details }
}

export function EventDialog({ target, onClose }: { target: EventTarget | null; onClose: () => void }) {
  return (
    <Dialog open={!!target} onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="sm:max-w-md">
        {target?.kind === "edit" ? (
          <EditEvent key={target.id} id={target.id} onClose={onClose} />
        ) : target ? (
          <EventForm
            key={target.day.toISOString() + (target.start?.toISOString() ?? "")}
            initial={blankForm(target.day, target.start)}
            onClose={onClose}
          />
        ) : null}
      </DialogContent>
    </Dialog>
  )
}

function EditEvent({ id, onClose }: { id: string; onClose: () => void }) {
  const { data, error } = useEntity(id)
  if (error) return <p className="text-sm text-muted-foreground">This event no longer exists.</p>
  if (data?.type !== "event") return <div className="h-64" />
  return <EventForm entity={data} initial={formFromEntity(data)} onClose={onClose} />
}

function EventForm({ entity, initial, onClose }: { entity?: EventEntity; initial: Form; onClose: () => void }) {
  const [f, setF] = useState(initial)
  const [error, setError] = useState<string | null>(null)
  const create = useCreateEntity()
  const update = useUpdateEntity()
  const remove = useDeleteEntity()
  const qc = useQueryClient()
  const set = <K extends keyof Form>(k: K, v: Form[K]) => setF((prev) => ({ ...prev, [k]: v }))

  const save = async () => {
    setError(null)
    try {
      const properties = toProperties(f)
      if (entity) {
        const emptied = { location: null, repeat: null, repeat_until: null }
        await update.mutateAsync({ id: entity.id, title: f.title, body: f.notes, properties: { ...emptied, ...properties } })
      } else {
        await create.mutateAsync({ type: "event", title: f.title, body: f.notes, properties })
      }
      onClose()
    } catch (err) {
      setError(err instanceof Error ? err.message : "Could not save")
    }
  }

  return (
    <form
      onSubmit={(e) => {
        e.preventDefault()
        void save()
      }}
      className="flex flex-col gap-4"
    >
      <DialogHeader>
        <DialogTitle className="sr-only">{entity ? "Edit event" : "New event"}</DialogTitle>
        <input
          autoFocus
          value={f.title}
          onChange={(e) => set("title", e.target.value)}
          placeholder={entity ? "Untitled" : "New event"}
          className="w-full bg-transparent pr-6 text-xl font-semibold outline-none placeholder:text-muted-foreground/60"
        />
      </DialogHeader>

      <div className="flex items-center gap-2">
        <Switch id="all-day" checked={f.allDay} onCheckedChange={(v) => set("allDay", v)} />
        <Label htmlFor="all-day" className="font-normal">
          All day
        </Label>
      </div>

      <div className="grid grid-cols-[3rem_1fr_auto] items-center gap-2 text-sm">
        <span className="text-muted-foreground">From</span>
        <Input
          type="date"
          value={f.startDate}
          onChange={(e) => {
            const v = e.target.value
            setF((p) => ({ ...p, startDate: v, endDate: p.endDate < v ? v : p.endDate }))
          }}
        />
        {!f.allDay ? (
          <Input type="time" className="w-28" value={f.startTime} onChange={(e) => set("startTime", e.target.value)} />
        ) : (
          <span />
        )}
        <span className="text-muted-foreground">To</span>
        <Input type="date" value={f.endDate} min={f.startDate} onChange={(e) => set("endDate", e.target.value)} />
        {!f.allDay ? <Input type="time" className="w-28" value={f.endTime} onChange={(e) => set("endTime", e.target.value)} /> : <span />}
      </div>

      <div className="flex flex-wrap items-center gap-2 text-sm">
        <span className="w-12 text-muted-foreground">Repeat</span>
        <Select
          value={f.repeat}
          onChange={(v) => set("repeat", v)}
          placeholder="Does not repeat"
          emptyIsChoice
          clearLabel="Does not repeat"
          options={REPEATS}
          aria-label="Repeat"
        />
        {f.repeat && (
          <>
            <span className="text-muted-foreground">every</span>
            <Input
              type="number"
              min={1}
              max={366}
              className="w-16"
              value={f.repeatEvery}
              onChange={(e) => set("repeatEvery", Number(e.target.value))}
            />
            <span className="text-muted-foreground">
              {repeatUnit[f.repeat]}
              {f.repeatEvery === 1 ? "" : "s"}
            </span>
            <span className="text-muted-foreground">until</span>
            <Input
              type="date"
              className="w-auto"
              min={f.startDate}
              value={f.repeatUntil}
              onChange={(e) => set("repeatUntil", e.target.value)}
            />
          </>
        )}
      </div>
      {entity && f.repeat && (
        <p className="-mt-2 text-xs text-muted-foreground">This is a repeating event; changes apply to every occurrence.</p>
      )}

      <Input placeholder="Location" value={f.location} onChange={(e) => set("location", e.target.value)} />

      <Textarea placeholder="Notes" rows={4} value={f.notes} onChange={(e) => set("notes", e.target.value)} />

      {error && <p className="text-sm text-destructive">{error}</p>}

      <DialogFooter className="items-center">
        {entity && (
          <Button
            type="button"
            variant="ghost"
            className="mr-auto text-destructive hover:text-destructive"
            onClick={async () => {
              await remove.mutateAsync(entity)
              onClose()
              toast(`Deleted “${entity.title || "Untitled"}”`, {
                action: {
                  label: "Undo",
                  onClick: () => void restoreDeleted(qc, entity),
                },
              })
            }}
          >
            Delete
          </Button>
        )}
        <Button type="button" variant="outline" onClick={onClose}>
          Cancel
        </Button>
        <Button type="submit" disabled={create.isPending || update.isPending}>
          {entity ? "Save" : "Create"}
        </Button>
      </DialogFooter>
    </form>
  )
}
