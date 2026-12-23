import { useIsMutating, useMutation, useMutationState, useQueryClient, type InfiniteData, type QueryClient } from "@tanstack/react-query"
import { useMemo } from "react"
import { toast } from "sonner"
import { keepItem, keys, refresh } from "@/api/keys"
import type { Day, Entity, Home, ScheduleItem, TaskEntity, UpNextItem } from "@/api/schema"
import { onDay, onSchedule, withItem, withTitle } from "./shown"

export type Act = {
  ask: (signal: AbortSignal) => Promise<Entity[]>
  guess?: Entity[]
  upNext?: (list: UpNextItem[]) => UpNextItem[]
  failed: string
  said?: (now: Entity[]) => string
  undo?: (now: Entity[]) => Act
}

const acting = ["acting"]
const patience = 30_000
const undoFor = 8_000

const onHome = (home: Home, items: Entity[], upNext?: Act["upNext"]): Home => {
  const next = items.reduce(withItem, home)
  return upNext ? { ...next, up_next: upNext(next.up_next) } : next
}

const onShelf = (list: UpNextItem[], items: Entity[], upNext?: Act["upNext"]) => {
  const next = items.reduce((l, item) => (isTitle(item) ? withTitle(l, item) : l), list)
  return upNext ? upNext(next) : next
}

const isTitle = (item: Entity): item is UpNextItem["item"] =>
  item.type === "movie" || item.type === "show" || item.type === "book" || item.type === "game" || item.type === "podcast"

type TaskPages = InfiniteData<{ tasks: TaskEntity[]; total: number }>

async function settle(qc: QueryClient, { guess = [], upNext }: Act, now: Entity[]) {
  if (now.length === 0) {
    refresh(qc, ...guess.map((item) => item.type))
    return
  }
  const items = [...guess, ...now]
  await Promise.all([keys.home, keys.upNext, keys.tasks, keys.calendar, keys.days].map((queryKey) => qc.cancelQueries({ queryKey })))
  qc.setQueryData<Home>(keys.home, (home) => home && onHome(home, items, upNext))
  qc.setQueryData<UpNextItem[]>(keys.upNext, (list) => list && onShelf(list, items, upNext))
  qc.setQueriesData<ScheduleItem[]>({ queryKey: keys.calendar }, (list) => list && items.reduce(onSchedule, list))
  qc.setQueriesData<Day>({ queryKey: keys.days }, (day) => day && items.reduce(onDay, day))
  const tasks = new Map(items.flatMap((item) => (item.type === "task" ? [[item.id, item] as const] : [])))
  if (tasks.size > 0)
    qc.setQueriesData<TaskPages>(
      { queryKey: keys.tasks },
      (kept) => kept && { ...kept, pages: kept.pages.map((p) => ({ ...p, tasks: p.tasks.map((t) => tasks.get(t.id) ?? t) })) },
    )
  for (const item of now) {
    keepItem(qc, item)
    if (item.parent_id) void qc.invalidateQueries({ queryKey: keys.entity(item.parent_id) })
  }
  refresh(qc, ...now.map((item) => item.type))
}

export function useAct({ inTurn = true } = {}) {
  const qc = useQueryClient()
  const { mutate } = useMutation({
    mutationKey: acting,
    scope: inTurn ? { id: "acting" } : undefined,
    mutationFn: ({ ask }: Act) => ask(AbortSignal.timeout(patience)),
    onSuccess: async (now, act) => {
      await settle(qc, act, now)
      const undo = act.undo?.(now)
      if (act.said && now.length > 0)
        toast.success(act.said(now), {
          duration: undoFor,
          action: undo && { label: "Undo", onClick: () => mutate(undo) },
        })
    },
    onError: (err, { failed }) => void toast.error(failed, { description: err instanceof Error ? err.message : undefined }),
  })
  return mutate
}

export const useActing = () => useIsMutating({ mutationKey: acting }) > 0

const usePending = () =>
  useMutationState<Act>({
    filters: { mutationKey: acting, status: "pending" },
    select: (mutation) => mutation.state.variables as Act,
  })

export function useActedHome(home: Home | undefined): Home | undefined {
  const pending = usePending()
  return useMemo(() => home && pending.reduce((h, act) => onHome(h, act.guess ?? [], act.upNext), home), [home, pending])
}

export function useActedShelf(list: UpNextItem[] | undefined): UpNextItem[] | undefined {
  const pending = usePending()
  return useMemo(() => list && pending.reduce((l, act) => onShelf(l, act.guess ?? [], act.upNext), list), [list, pending])
}

export function useActedSchedule(list: ScheduleItem[] | undefined): ScheduleItem[] | undefined {
  const pending = usePending()
  return useMemo(() => list && pending.flatMap((act) => act.guess ?? []).reduce(onSchedule, list), [list, pending])
}

export function useActedDay(day: Day | undefined): Day | undefined {
  const pending = usePending()
  return useMemo(() => day && pending.flatMap((act) => act.guess ?? []).reduce(onDay, day), [day, pending])
}

export function useActedTask(task: TaskEntity): TaskEntity {
  const pending = usePending()
  return useMemo(
    () =>
      pending
        .flatMap((act) => act.guess ?? [])
        .filter((item) => item.type === "task")
        .findLast((item) => item.id === task.id) ?? task,
    [task, pending],
  )
}
