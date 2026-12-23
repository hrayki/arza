import { addDays, addHours, format, formatISO, isValid, parseISO } from "date-fns"
import { useEffect, useEffectEvent, useRef, useState } from "react"
import { useCreateEntity, useEntity, useUpdateEntity } from "@/api/hooks"
import type { Entity, EventChange, EventEntity, EventProperties } from "@/api/schema"
import { Button } from "@/components/ui/button"
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import { Field } from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Switch } from "@/components/ui/switch"
import { Textarea } from "@/components/ui/textarea"
import { Select } from "@/components/ui/select"
import { confirmAction } from "@/components/confirm"
import { newId } from "@/lib/new-id"
import { useRemove } from "@/lib/remove"
import { REPEATS, repeatUnit, toCalEvent } from "./events"
import { unfinishedEvents, type Form, type Unfinished } from "./unfinished"

export type EventTarget = { kind: "new"; day: Date; start?: Date; typed?: Partial<Form>; key?: string } | { kind: "edit"; id: string }

const short = "w-auto max-md:flex-1 max-md:px-2"

const d = (x: Date) => format(x, "yyyy-MM-dd")
const t = (x: Date) => format(x, "HH:mm")

const reminders = {
  timed: {
    usual: 30,
    choices: new Map([
      [0, "At the start"],
      [10, "10 minutes before"],
      [30, "30 minutes before"],
      [60, "1 hour before"],
      [1440, "1 day before"],
    ]),
  },
  allDay: {
    usual: 0,
    choices: new Map([
      [0, "On the day at 09:00"],
      [1440, "The day before at 09:00"],
    ]),
  },
}

const remindersOf = (allDay: boolean) => (allDay ? reminders.allDay : reminders.timed)

function movedReminder(remind: number | null, allDay: boolean) {
  const from = remindersOf(!allDay)
  const to = remindersOf(allDay)
  if (remind === null) return null
  if (remind === from.usual) return to.usual
  return from.choices.has(remind) && !to.choices.has(remind) ? to.usual : remind
}

function howLongBefore(minutes: number) {
  const [count, unit] = minutes % 1440 === 0 ? [minutes / 1440, "day"] : minutes % 60 === 0 ? [minutes / 60, "hour"] : [minutes, "minute"]
  return `${count} ${unit}${count === 1 ? "" : "s"} before`
}

const ownReminder = (minutes: number | null) =>
  minutes !== null && !reminders.timed.choices.has(minutes) && !reminders.allDay.choices.has(minutes)

function reminderOptions(allDay: boolean, chosen: number | null, saved: number | null) {
  const { choices } = remindersOf(allDay)
  const offered = new Set([...choices.keys(), ...[chosen, ownReminder(saved) ? saved : null].filter((m) => m !== null)])
  return [...offered].sort((a, b) => a - b).map((m) => ({ value: String(m), label: choices.get(m) ?? howLongBefore(m) }))
}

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
    remind: remindersOf(!start).usual,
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
    remind: p.remind_minutes_before ?? null,
  }
}

const iso = (x: Date) => (isValid(x) ? formatISO(x) : undefined)

function toProperties(f: Form): EventProperties {
  const location = f.location.trim()
  const details: EventProperties = {
    ...(location && { location }),
    ...(f.repeat && { repeat: f.repeat, repeat_every: Math.max(1, Math.round(f.repeatEvery || 1)) }),
    ...(f.repeat && f.repeatUntil && { repeat_until: f.repeatUntil }),
    ...(f.remind !== null && { remind_minutes_before: f.remind }),
  }
  if (f.allDay) return { all_day: true, start_date: f.startDate, end_date: f.endDate < f.startDate ? f.startDate : f.endDate, ...details }
  const start = parseISO(`${f.startDate}T${f.startTime}`)
  let end = parseISO(`${f.endDate}T${f.endTime}`)
  if (end < start) end = addHours(start, 1)
  return { all_day: false, start: iso(start), end: iso(end), ...details }
}

const cleared: EventChange = { location: null, repeat: null, repeat_every: null, repeat_until: null, remind_minutes_before: null }

function changesTo(before: Form, after: Form) {
  const was: Record<string, unknown> = { ...cleared, ...toProperties(before) }
  const now: EventChange = { ...cleared, ...toProperties(after) }
  const properties = Object.fromEntries(Object.entries(now).filter(([key, value]) => value !== was[key]))
  return {
    ...(after.title.trim() !== before.title.trim() && { title: after.title.trim() }),
    ...(after.notes !== before.notes && { body: after.notes }),
    ...(Object.keys(properties).length > 0 && { properties }),
  }
}

export function targetOf(key: string, { event, form }: Unfinished): EventTarget {
  if (event) return { kind: "edit", id: event }
  return { kind: "new", day: parseISO(form.startDate), typed: form, key }
}

function changedIn({ before, form }: Unfinished): Partial<Form> {
  const was: Record<string, unknown> = before
  return Object.fromEntries(Object.entries(form).filter(([key, value]) => value !== was[key]))
}

export function EventDialog({
  target,
  onClose,
  onAdded,
}: {
  target: EventTarget | null
  onClose: () => void
  onAdded?: (event: Entity) => void
}) {
  if (!target) return null
  return <OpenEvent key={target.kind === "edit" ? target.id : target.key} target={target} onClose={onClose} onAdded={onAdded} />
}

function OpenEvent({ target, onClose, onAdded }: { target: EventTarget; onClose: () => void; onAdded?: (event: Entity) => void }) {
  const [key] = useState(() => (target.kind === "edit" ? target.id : (target.key ?? newId())))
  const dirty = useRef<string | null>(null)
  const done = () => {
    dirty.current = null
    unfinishedEvents.drop(key)
    onClose()
  }
  const close = async () => {
    if (dirty.current !== null) {
      const sure = await confirmAction("Leave without saving?", {
        body: `What you changed in ${dirty.current ? `“${dirty.current}”` : "this event"} is dropped.`,
        action: "Leave",
        destructive: true,
      })
      if (!sure) return
    }
    done()
  }
  const form: FormProps = {
    onTyped: (before, form) => {
      dirty.current = form && form.title
      if (form) unfinishedEvents.put(key, { event: target.kind === "edit" ? key : undefined, before, form })
      else unfinishedEvents.drop(key)
    },
    onClose: () => void close(),
    onDone: done,
    onAdded,
  }
  return (
    <Dialog open onOpenChange={() => void close()}>
      <DialogContent className="sm:max-w-lg">
        {target.kind === "edit" ? <EditEvent id={key} {...form} /> : <NewEvent id={key} target={target} {...form} />}
      </DialogContent>
    </Dialog>
  )
}

type FormProps = {
  onTyped: (before: Form, form: Form | null) => void
  onClose: () => void
  onDone: () => void
  onAdded?: (event: Entity) => void
}

function NewEvent({ id, target, ...form }: { id: string; target: Extract<EventTarget, { kind: "new" }> } & FormProps) {
  const [blank] = useState(() => blankForm(isValid(target.day) ? target.day : new Date(), target.start))
  const remind = remindersOf(target.typed?.allDay ?? blank.allDay).usual
  return <EventForm newKey={id} before={blank} typed={{ remind, ...target.typed }} {...form} />
}

function EditEvent({ id, ...form }: { id: string } & FormProps) {
  const { data, error } = useEntity(id)
  const [unfinished] = useState(() => unfinishedEvents.get()[id])
  if (error && !data) return <p className="text-sm text-muted-foreground">This event no longer exists.</p>
  if (data?.type !== "event") return <div className="h-64" />
  return <EventForm entity={data} before={formFromEntity(data)} typed={unfinished ? changedIn(unfinished) : {}} {...form} />
}

function EventForm({
  entity,
  newKey,
  before: initial,
  typed,
  onTyped,
  onClose,
  onDone,
  onAdded,
}: { entity?: EventEntity; newKey?: string; before: Form; typed: Partial<Form> } & FormProps) {
  const [before] = useState(initial)
  const [f, setF] = useState<Form>({ ...initial, ...typed })
  const [error, setError] = useState<string | null>(null)
  const create = useCreateEntity({ quiet: true })
  const update = useUpdateEntity({ quiet: true })
  const remove = useRemove()
  const set = <K extends keyof Form>(k: K, v: Form[K]) => setF((prev) => ({ ...prev, [k]: v }))
  const changes = changesTo(before, f)
  const dirty = Object.keys(changes).length > 0

  const tell = useEffectEvent((form: Form | null) => onTyped(before, form))
  useEffect(() => {
    tell(dirty ? f : null)
  }, [dirty, f])

  const save = async () => {
    setError(null)
    try {
      if (entity) {
        if (dirty) await update.mutateAsync({ id: entity.id, ...changes })
      } else {
        const now = { ...f, title: f.title.trim() }
        const made = await create.mutateAsync({ id: newKey, type: "event", title: now.title, body: f.notes, properties: toProperties(f) })
        const later = made.type === "event" ? changesTo(formFromEntity(made), now) : {}
        const added = Object.keys(later).length > 0 ? await update.mutateAsync({ id: made.id, ...later }) : made
        onAdded?.(added)
      }
      onDone()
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
      className="flex min-w-0 flex-col gap-4"
    >
      <DialogHeader>
        <DialogTitle className="sr-only">{entity ? "Edit event" : "New event"}</DialogTitle>
        <input
          autoFocus
          aria-label="Title"
          value={f.title}
          onChange={(e) => set("title", e.target.value)}
          placeholder={entity ? "Untitled" : "New event"}
          className="w-full bg-transparent pr-8 font-serif text-[24px] leading-8 font-medium outline-none placeholder:text-muted-foreground/80"
        />
      </DialogHeader>

      <div className="flex flex-col gap-3 text-sm">
        <Field label="From">
          <Input
            type="date"
            required
            aria-label="First day"
            className={short}
            value={f.startDate}
            onChange={(e) => {
              const v = e.target.value
              setF((p) => ({ ...p, startDate: v, endDate: p.endDate < v ? v : p.endDate }))
            }}
          />
          {!f.allDay && (
            <Input
              type="time"
              required
              aria-label="Starts at"
              className={short}
              value={f.startTime}
              onChange={(e) => set("startTime", e.target.value)}
            />
          )}
          <span className="ml-auto flex h-9 items-center gap-2 max-md:h-11">
            <Switch
              id="all-day"
              checked={f.allDay}
              onCheckedChange={(v) => setF((p) => ({ ...p, allDay: v, remind: movedReminder(p.remind, v) }))}
            />
            <Label htmlFor="all-day" className="font-normal">
              All day
            </Label>
          </span>
        </Field>
        <Field label="To">
          <Input
            type="date"
            required
            aria-label="Last day"
            className={short}
            value={f.endDate}
            min={f.startDate}
            onChange={(e) => set("endDate", e.target.value)}
          />
          {!f.allDay && (
            <Input
              type="time"
              required
              aria-label="Ends at"
              className={short}
              value={f.endTime}
              onChange={(e) => set("endTime", e.target.value)}
            />
          )}
        </Field>
        <Field label="Where">
          <Input aria-label="Location" value={f.location} onChange={(e) => set("location", e.target.value)} />
        </Field>
        <Field label="Reminder">
          <Select
            value={f.remind === null ? "" : String(f.remind)}
            onChange={(v) => set("remind", v === "" ? null : Number(v))}
            placeholder="No reminder"
            emptyIsChoice
            clearLabel="No reminder"
            options={reminderOptions(f.allDay, f.remind, before.remind)}
            aria-label="Reminder"
          />
        </Field>
        <Field label="Repeat">
          <Select
            value={f.repeat}
            onChange={(v) => set("repeat", v)}
            placeholder="Never"
            emptyIsChoice
            clearLabel="Never"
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
                aria-label="Every how many"
                className="w-16"
                value={f.repeatEvery}
                onChange={(e) => set("repeatEvery", Number(e.target.value))}
              />
              <span className="text-muted-foreground">
                {repeatUnit[f.repeat]}
                {f.repeatEvery === 1 ? "" : "s"} until
              </span>
              <Input
                type="date"
                aria-label="Until"
                className={short}
                min={f.startDate}
                value={f.repeatUntil}
                onChange={(e) => set("repeatUntil", e.target.value)}
              />
            </>
          )}
          {entity && f.repeat && (
            <p className="w-full text-[13px] text-muted-foreground">What you change applies to every time it repeats.</p>
          )}
        </Field>
        <Field label="Notes">
          <Textarea aria-label="Notes" rows={3} value={f.notes} onChange={(e) => set("notes", e.target.value)} />
        </Field>
      </div>

      {error && (
        <p role="alert" className="text-sm text-destructive">
          Not saved: {error}
        </p>
      )}

      <DialogFooter className="items-center">
        {entity && (
          <Button
            type="button"
            variant="ghost"
            className="mr-auto text-destructive hover:text-destructive"
            onClick={() => void remove(entity, onDone)}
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
