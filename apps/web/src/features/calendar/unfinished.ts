import { useEffect, useEffectEvent } from "react"
import { toast } from "sonner"
import type { Repeat } from "@/api/schema"
import { stored } from "@/lib/stored"

export type Form = {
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
  remind: number | null
}

export type Unfinished = { event?: string; before: Form; form: Form }

const isObject = (kept: unknown): kept is object => typeof kept === "object" && kept !== null

const isUnfinished = (kept: unknown): kept is Unfinished =>
  isObject(kept) && "before" in kept && "form" in kept && isObject(kept.before) && isObject(kept.form)

const kept = stored("arza.events.unfinished", (kept): Record<string, Unfinished> =>
  isObject(kept) ? Object.fromEntries(Object.entries(kept).filter((entry): entry is [string, Unfinished] => isUnfinished(entry[1]))) : {},
)

let held: Record<string, Unfinished> = {}

const stay = (e: BeforeUnloadEvent) => e.preventDefault()

export const unfinishedEvents = {
  get: kept.get,
  put: (key: string, unfinished: Unfinished) => void kept.set({ ...kept.get(), [key]: unfinished }),
  drop: (key: string) => {
    const { [key]: dropped, ...others } = kept.get()
    if (dropped) kept.set(Object.keys(others).length > 0 ? others : undefined)
  },
  held: () => Object.values(held),
  hold: () => {
    held = { ...held, ...kept.get() }
    if (Object.keys(held).length > 0) window.addEventListener("beforeunload", stay)
  },
  resume: () => {
    if (Object.keys(held).length > 0) kept.set({ ...held, ...kept.get() })
    held = {}
    window.removeEventListener("beforeunload", stay)
  },
}

export function useUnfinishedOffers(busy: boolean, open: (key: string, unfinished: Unfinished) => void) {
  const offer = useEffectEvent((key: string, unfinished: Unfinished) => {
    const { title } = unfinished.form
    return toast(title ? `“${title}” wasn't saved` : "An event wasn't saved", {
      duration: Infinity,
      action: { label: "Open it", onClick: () => open(key, unfinished) },
      cancel: { label: "Drop it", onClick: () => unfinishedEvents.drop(key) },
    })
  })
  useEffect(() => {
    if (busy) return
    const offers = Object.entries(unfinishedEvents.get()).map(([key, unfinished]) => ({ key, shown: offer(key, unfinished) }))
    const stop = kept.watch(() => {
      for (const { key, shown } of offers) if (!(key in kept.get())) toast.dismiss(shown)
    })
    return () => {
      stop()
      for (const { shown } of offers) toast.dismiss(shown)
    }
  }, [busy])
}
