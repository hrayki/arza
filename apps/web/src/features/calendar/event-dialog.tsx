import { addDays, addHours, format, formatISO, parseISO } from "date-fns"
import { useState } from "react"
import { useQueryClient } from "@tanstack/react-query"
import { toast } from "sonner"
import { keys, useCreateEntity, useDeleteEntity, useEntity, useUpdateEntity } from "@/api/hooks"
import type { Entity } from "@/api/client"
import { Button } from "@/components/ui/button"
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Switch } from "@/components/ui/switch"
import { Textarea } from "@/components/ui/textarea"
import { Select } from "@/components/ui/select"
import { restoreDeleted } from "@/features/tasks/api"
import { toCalEvent } from "./events"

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
  repeat: "" | "daily" | "weekly" | "monthly" | "yearly"
  repeatEvery: number
  repeatUntil: string
  cost: string
  currency: string
  subscription: boolean
}

const unit = { daily: "day", weekly: "week", monthly: "month", yearly: "year" } as const

const CURRENCY_KEY = "arza.currency"

function defaultCurrency(): string {
  try {
    const saved = localStorage.getItem(CURRENCY_KEY)
    if (saved) return saved
  } catch {
    /* storage unavailable */
  }
  const region = new Intl.Locale(navigator.language).maximize().region ?? ""
  const euro = ["AT", "BE", "CY", "DE", "EE", "ES", "FI", "FR", "GR", "HR", "IE", "IT", "LT", "LU", "LV", "MT", "NL", "PT", "SI", "SK"]
  const byRegion: Record<string, string> = {
    GB: "GBP",
    CA: "CAD",
    AU: "AUD",
    JP: "JPY",
    CH: "CHF",
    IN: "INR",
    BR: "BRL",
    MX: "MXN",
    SE: "SEK",
    NO: "NOK",
    DK: "DKK",
    PL: "PLN",
  }
  return euro.includes(region) ? "EUR" : (byRegion[region] ?? "USD")
}

function rememberCurrency(c: string) {
  try {
    localStorage.setItem(CURRENCY_KEY, c)
  } catch {
    /* storage unavailable */
  }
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
    cost: "",
    currency: defaultCurrency(),
    subscription: false,
  }
}

function formFromEntity(entity: Entity): Form {
  const ev = toCalEvent({ ...entity, properties: entity.properties })
  const start = ev?.start ?? new Date()
  const end = ev ? (ev.allDay ? addDays(ev.end, -1) : ev.end) : addHours(start, 1)
  return {
    title: entity.title,
    allDay: ev?.allDay ?? false,
    startDate: d(start),
    startTime: ev?.allDay ? "09:00" : t(start),
    endDate: d(end),
    endTime: ev?.allDay ? "10:00" : t(end),
    location: (entity.properties.location as string) ?? "",
    notes: entity.body ?? "",
    repeat: (entity.properties.repeat as Form["repeat"]) ?? "",
    repeatEvery: (entity.properties.repeat_every as number) ?? 1,
    repeatUntil: (entity.properties.repeat_until as string) ?? "",
    cost: typeof entity.properties.cost === "number" ? String(entity.properties.cost) : "",
    currency: (entity.properties.currency as string) ?? defaultCurrency(),
    subscription: entity.properties.subscription === true,
  }
}

function toProperties(f: Form): Record<string, unknown> {
  const cost = f.cost.trim() === "" ? null : Number(f.cost.replace(",", "."))
  if (cost !== null && (!Number.isFinite(cost) || cost < 0)) throw new Error("The cost should be a number")
  const money = {
    cost,
    currency: cost !== null ? f.currency.trim().toUpperCase() || null : null,
    subscription: f.subscription || null,
  }
  const location = f.location.trim() || null
  const repeat = f.repeat
    ? { repeat: f.repeat, repeat_every: Math.max(1, Math.round(f.repeatEvery || 1)), repeat_until: f.repeatUntil || null }
    : { repeat: null }
  if (f.allDay) {
    return {
      all_day: true,
      start_date: f.startDate,
      end_date: f.endDate < f.startDate ? f.startDate : f.endDate,
      location,
      ...repeat,
      ...money,
    }
  }
  const start = parseISO(`${f.startDate}T${f.startTime}`)
  let end = parseISO(`${f.endDate}T${f.endTime}`)
  if (end < start) end = addHours(start, 1)
  return { all_day: false, start: formatISO(start), end: formatISO(end), location, ...repeat, ...money }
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
  if (!data) return <div className="h-64" />
  return <EventForm entity={data} initial={formFromEntity(data)} onClose={onClose} />
}

function EventForm({ entity, initial, onClose }: { entity?: Entity; initial: Form; onClose: () => void }) {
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
      if (properties.currency) rememberCurrency(properties.currency as string)
      if (entity) {
        await update.mutateAsync({ id: entity.id, title: f.title, body: f.notes, properties })
      } else {
        await create.mutateAsync({
          type: "event",
          title: f.title,
          body: f.notes,
          properties: Object.fromEntries(Object.entries(properties).filter(([, v]) => v !== null)),
        })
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
        save()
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
          onChange={(v) => set("repeat", v as Form["repeat"])}
          placeholder="Does not repeat"
          emptyIsChoice
          clearLabel="Does not repeat"
          options={[
            { value: "daily", label: "Daily" },
            { value: "weekly", label: "Weekly" },
            { value: "monthly", label: "Monthly" },
            { value: "yearly", label: "Yearly" },
          ]}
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
              {unit[f.repeat]}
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

      <div className="flex flex-wrap items-center gap-2 text-sm">
        <span className="w-12 text-muted-foreground">Cost</span>
        <Input inputMode="decimal" placeholder="—" className="w-24" value={f.cost} onChange={(e) => set("cost", e.target.value)} />
        <Input
          aria-label="Currency"
          maxLength={3}
          className="w-16 uppercase"
          value={f.currency}
          onChange={(e) => set("currency", e.target.value.toUpperCase())}
        />
        <div className="ml-auto flex items-center gap-2">
          <Switch
            id="subscription"
            checked={f.subscription}
            onCheckedChange={(v) =>
              setF((p) => ({
                ...p,
                subscription: v,
                repeat: v && !p.repeat ? "monthly" : p.repeat,
                allDay: v && !entity ? true : p.allDay,
              }))
            }
          />
          <Label htmlFor="subscription" className="font-normal">
            Subscription
          </Label>
        </div>
      </div>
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
              toast(`Moved “${entity.title || "Untitled"}” to the trash`, {
                action: {
                  label: "Undo",
                  onClick: async () => {
                    await restoreDeleted(entity.id)
                    qc.invalidateQueries({ queryKey: keys.calendarAll })
                  },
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
