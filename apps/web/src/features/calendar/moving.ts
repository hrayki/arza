import { addDays, differenceInCalendarDays, parseISO } from "date-fns"
import { useMemo } from "react"
import { api, unwrap } from "@/api/client"
import type { EventEntity } from "@/api/schema"
import { useAct, type Act } from "@/features/home/acting"
import { useTaskActs } from "@/features/tasks/acts"
import { dayInWords, timeOf, ymd } from "@/lib/dates"
import { saveFirst } from "@/lib/editing"
import { shifted, type CalEvent, type Times } from "./events"

const named = ({ title }: { title: string }) => `“${title || "Untitled"}”`

const timesOf = ({ properties: p }: EventEntity): Times =>
  p.all_day ? { start_date: p.start_date, end_date: p.end_date } : { start: p.start, end: p.end }

const whenOf = ({ start, start_date }: Times) => {
  const words = start ? `${dayInWords(start)}, ${timeOf(start)}` : dayInWords(start_date ?? "")
  return words.replace(/^To/, "to")
}

const shifting = (event: EventEntity, to: Times, back?: Times): Act => ({
  guess: [{ ...event, properties: { ...event.properties, ...to } }],
  ask: async (signal) => {
    await saveFirst(event.id)
    return [await unwrap(api.PATCH("/api/v1/entities/{id}", { params: { path: { id: event.id } }, body: { properties: to }, signal }))]
  },
  failed: `${named(event)} wasn't moved`,
  said: back && (() => `Moved ${named(event)} to ${whenOf(to)}`),
  undo: back && (() => shifting(event, back)),
})

export const canMove = (e: CalEvent) => !e.recurring || !!e.task

export function useMoving() {
  const act = useAct()
  const { move } = useTaskActs()
  return useMemo(
    () =>
      (e: CalEvent, days: number, minutes = 0) => {
        if (e.task) {
          const to = ymd(addDays(e.start, days))
          if (days !== 0) move([e.task], to)
        } else if (e.event && (days !== 0 || minutes !== 0)) act(shifting(e.event, shifted(e.event, days, minutes), timesOf(e.event)))
      },
    [act, move],
  )
}

export const daysBetween = (from: string, to: string) => differenceInCalendarDays(parseISO(to), parseISO(from))
