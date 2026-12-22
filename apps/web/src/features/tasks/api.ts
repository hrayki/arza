import { useInfiniteQuery, useMutation, useQueryClient } from "@tanstack/react-query"
import { differenceInCalendarDays, format, isToday, isTomorrow, parseISO } from "date-fns"
import { useMemo } from "react"
import { api, unwrap } from "@/api/client"
import { keepItem, keys, refresh } from "@/api/keys"
import type { TaskEntity, TaskProperties } from "@/api/schema"
import { repeatUnit } from "@/features/calendar/events"

export type TaskView = "upcoming" | "done"

const page = 100

export const isDone = (t: Pick<TaskEntity, "properties">) => t.properties.done === true

export const ymd = (d: Date) => format(d, "yyyy-MM-dd")

export function useTasks(view: TaskView) {
  const { data, hasNextPage, isFetchingNextPage, fetchNextPage } = useInfiniteQuery({
    queryKey: [...keys.tasks, view],
    initialPageParam: 0,
    queryFn: ({ pageParam }) =>
      unwrap(api.GET("/api/v1/tasks", { params: { query: { done: view === "done", limit: page, offset: pageParam } } })),
    getNextPageParam: (last, pages) => {
      const loaded = pages.reduce((n, p) => n + p.tasks.length, 0)
      return last.tasks.length > 0 && loaded < last.total ? loaded : undefined
    },
  })
  const tasks = useMemo(() => [...new Map(data?.pages.flatMap((p) => p.tasks).map((t) => [t.id, t])).values()], [data])
  return {
    tasks,
    total: data?.pages.at(-1)?.total,
    more: hasNextPage,
    loadMore: () => {
      if (hasNextPage && !isFetchingNextPage) void fetchNextPage()
    },
  }
}

export function useCompleteTask() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, done, due }: { id: string; done: boolean; due?: string }) =>
      unwrap(api.POST("/api/v1/tasks/{id}/complete", { params: { path: { id } }, body: { done, due_date: due } })),
    onSuccess: (task) => {
      keepItem(qc, task)
      refresh(qc, "task")
    },
  })
}

export function dueLabel(due: string, time?: string) {
  const d = parseISO(due)
  const diff = differenceInCalendarDays(d, new Date())
  let s: string
  if (isToday(d)) s = "Today"
  else if (isTomorrow(d)) s = "Tomorrow"
  else if (diff === -1) s = "Yesterday"
  else if (diff < -1 && diff > -7) s = `${-diff} days ago`
  else if (diff > 1 && diff < 7) s = format(d, "EEEE")
  else if (d.getFullYear() === new Date().getFullYear()) s = format(d, "MMM d")
  else s = format(d, "MMM d, yyyy")
  return time ? `${s} ${time}` : s
}

export const repeatLabel = ({ repeat, repeat_every: every = 1 }: TaskProperties) => {
  if (!repeat) return ""
  return every === 1 ? `Every ${repeatUnit[repeat]}` : `Every ${every} ${repeatUnit[repeat]}s`
}
